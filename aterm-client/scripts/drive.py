# /// script
# requires-python = ">=3.12"
# dependencies = ["playwright==1.59.0"]
# ///
"""Drive the real aterm client against the dev mock host, headless, and assert the screen.

Serves its own dev server on a free port, so another seat's server is never tested.
Reference: tooling-aterm-client, "One input at every width".
"""
import base64
import json
import os
import re
import socket
import subprocess
import sys
import time
import urllib.request
from pathlib import Path

from playwright.sync_api import sync_playwright

CLIENT = Path(__file__).resolve().parent.parent
WIDTHS = [(1280, 800), (320, 640)]
# A real 1x1 PNG, so the mock host reads it as an image by its bytes.
PIXEL = base64.b64decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==")
PROBE = """() => {
  const seen = (e) => { const r = e.getBoundingClientRect(); const s = getComputedStyle(e); return r.width > 4 && r.height > 4 && s.visibility !== 'hidden' && s.opacity !== '0'; };
  const screen = document.querySelector('.xterm');
  const clip = screen ? parseFloat((screen.style.clipPath.match(/ ([0-9.]+)px\\)/) || [0, 0])[1]) : 0;
  const host = document.querySelector('.term-host');
  const limit = Math.min(screen ? screen.getBoundingClientRect().bottom - clip : 0, host ? host.getBoundingClientRect().bottom : 0);
  const rows = [...document.querySelectorAll('.xterm-rows > div')];
  const shows = (re) => rows.some((r) => re.test(r.textContent) && r.getBoundingClientRect().bottom <= limit + 1);
  return {
    textBoxes: [...document.querySelectorAll('textarea')].filter(seen).map((e) => e.id || e.className),
    harnessBox: shows(/auto mode on|seat ─/),
    menu: shows(/Run this command/),
    card: !!document.querySelector('.overlay'),
  };
}"""


def free_port() -> int:
    with socket.socket() as probe:
        probe.bind(("127.0.0.1", 0))
        return probe.getsockname()[1]


def serve(port: int, env: dict[str, str] | None = None) -> subprocess.Popen:
    server = subprocess.Popen(["pnpm", "run", "dev", "--port", str(port), "--strictPort"], cwd=CLIENT, env={**os.environ, **(env or {})}, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    for _ in range(100):
        try:
            urllib.request.urlopen(f"http://localhost:{port}/", timeout=1)
            return server
        except OSError:
            time.sleep(0.2)
    server.terminate()
    sys.exit("the dev server never answered")


def open_seat(browser, url: str, size: tuple[int, int], seat: str):
    page = browser.new_page(viewport={"width": size[0], "height": size[1]})
    page.goto(url)
    page.get_by_role("tab", name="Mock host").click()
    # A desktop switches seats by tab, a phone by a row in the seat list.
    # A phone row's name opens with the tab's name, which tells two Beetle-Ox seats apart.
    tab = page.get_by_role("tab", name=seat)
    (tab if tab.count() else page.get_by_role("button", name=re.compile("^" + re.escape(seat)))).first.click()
    page.wait_for_timeout(1800)
    return page


def dismiss_toast(page) -> None:
    """The waiting toast sits over the bar, and over the sidebar button with it."""
    dismiss = page.get_by_role("group", name="Waiting seats").get_by_role("button", name="Dismiss")
    if dismiss.count():
        dismiss.click()
        page.wait_for_timeout(200)


def side_sheet(page, tag: str, expect) -> None:
    """Below 1000px: no strip under the composer, and the one button raises the sheet up to the seat bar."""
    field = page.locator("#composer-input")
    field.click()
    field.type("a draft in progress")
    expect(f"{tag} side sheet: no tab strip under the composer", not page.locator("#side-switch").is_visible(), None)
    field_box = field.bounding_box()
    height = page.viewport_size["height"]
    expect(f"{tag} side sheet: the composer clears the bottom", field_box is not None and field_box["y"] + field_box["height"] <= height, field_box)
    dismiss_toast(page)
    page.locator("#side-toggle").click()
    page.wait_for_timeout(300)
    tops = page.evaluate("() => [document.querySelector('.session .body'), document.querySelector('aside.panel')].map((e) => Math.round(e.getBoundingClientRect().top))")
    expect(f"{tag} side sheet: a raised sheet reaches the seat bar", tops[0] == tops[1], tops)
    page.screenshot(path=str(CLIENT / f"drive-{page.viewport_size['width']}-sheet.png"))
    page.keyboard.press("Escape")
    expect(f"{tag} side sheet: Escape puts it away", page.locator("aside.panel").get_attribute("data-open") == "false", None)
    field.fill("")


def keyboard_up(page, tag: str, expect) -> None:
    """A soft keyboard taking half the screen, as a phone's does: the words typed stay above the strip."""
    size = page.viewport_size
    field = page.locator("#composer-input")
    field.click()
    field.type("my words stay in view")
    page.set_viewport_size({"width": size["width"], "height": size["height"] // 2})
    page.wait_for_timeout(600)
    field_box = field.bounding_box()
    bottom = page.viewport_size["height"]
    expect(f"{tag} keyboard up: the composer stays above the keyboard", field_box is not None and field_box["y"] + field_box["height"] <= bottom, (field_box, bottom))
    page.screenshot(path=str(CLIENT / f"drive-{size['width']}-keyboard.png"))
    field.fill("")
    page.set_viewport_size(size)
    page.wait_for_timeout(300)


def emoji_picker(page, tag: str, expect) -> None:
    """`:` completion (COI-4102): a time and a URL stay quiet, :spark then Tab puts sparkles in, a tap does too, Escape closes."""
    field = page.locator("#composer-input")
    picker = page.locator("#composer-mentions[aria-label='Emoji']")
    field.click()
    field.fill("")
    field.type("at 10:30 see https://example.com")
    expect(f"{tag} emoji: a time and a URL open no picker", picker.count() == 0, field.input_value())
    field.fill("")
    field.type("so :spark")
    first = picker.locator("[role=option]").first
    expect(f"{tag} emoji: :spark opens the picker with sparkles first", picker.count() == 1 and "".join((first.text_content() or "").split()) == "✨:sparkles:", first.text_content() if picker.count() else None)
    page.screenshot(path=str(CLIENT / f"drive-{page.viewport_size['width']}-emoji.png"))
    tree = picker.aria_snapshot() if picker.count() else ""
    expect(f"{tag} emoji: the list is announced as Emoji options by shortcode", 'listbox "Emoji"' in tree and 'option ":sparkles:" [selected]' in tree, tree)
    field.press("Tab")
    expect(f"{tag} emoji: Tab puts sparkles in the draft", field.input_value() == "so ✨ " and picker.count() == 0, field.input_value())
    field.type(":spark")
    picker.locator("[role=option]", has_text=":sparkles:").click()
    expect(f"{tag} emoji: a tap on sparkles puts it in the draft", field.input_value() == "so ✨ ✨ ", field.input_value())
    field.type(":fire")
    field.press("Escape")
    expect(f"{tag} emoji: Escape closes the picker and keeps the words", picker.count() == 0 and field.input_value().endswith(":fire"), field.input_value())
    field.fill("")


def open_entry(page) -> None:
    """Over a seat, Send feedback is in the seat's sidebar on every width (COI-4088)."""
    dismiss_toast(page)
    if page.locator("#side-toggle").get_attribute("aria-expanded") != "true":
        page.locator("#side-toggle").click()
    page.locator("aside.panel button.entry").click()


def seat_sidebar(page, tag: str, expect) -> None:
    """COI-4088: one button at the top right opens every seat setting, by keyboard, and nothing of them shows outside it."""
    width = page.viewport_size["width"]
    dismiss_toast(page)
    toggle = page.locator("#side-toggle")
    box = toggle.bounding_box()
    expect(f"{tag} seat sidebar: one button at the top right", toggle.count() == 1 and box is not None and box["x"] + box["width"] >= width - 32 and box["y"] < 72, box)
    expect(f"{tag} seat sidebar: the button is a 44px target", box is not None and box["width"] >= 44 and box["height"] >= 44, box)
    if toggle.get_attribute("aria-expanded") == "true":
        toggle.click()
        page.wait_for_timeout(200)
    outside = page.evaluate("""() => {
      const seen = (e) => { const r = e.getBoundingClientRect(); return r.width > 0 && r.height > 0 && getComputedStyle(e).visibility !== 'hidden'; };
      const names = /^(View: |Find in output$|Pin to the top$|Reload connectors|Close |Send feedback$)/;
      const strip = [...document.querySelectorAll('[id^="side-tab-"], #side-switch')].filter(seen).map((e) => e.id);
      const controls = [...document.querySelectorAll('button')].filter((b) => !b.closest('aside.panel') && !b.closest('nav ul.dead') && !b.closest('nav [role="tablist"]') && names.test(b.getAttribute('aria-label') || b.textContent.trim())).filter(seen).map((b) => b.getAttribute('aria-label') || b.textContent.trim());
      return [...strip, ...controls];
    }""")
    expect(f"{tag} seat sidebar: no seat setting shows outside it while it is closed", outside == [], outside)
    expect(f"{tag} seat sidebar: the composer is where it was", page.locator("#composer-input").is_visible(), None)
    toggle.focus()
    page.keyboard.press("Enter")
    page.wait_for_timeout(300)
    inside = page.evaluate("() => !!document.activeElement?.closest('aside.panel .settings')")
    expect(f"{tag} seat sidebar: Enter opens it and focus moves into it", toggle.get_attribute("aria-expanded") == "true" and inside, None)
    page.screenshot(path=str(CLIENT / f"drive-{width}-seat-sidebar.png"))
    panel = page.locator("aside.panel")
    for name in ["View", "Find", "Pin", "Send feedback"]:
        expect(f"{tag} seat sidebar: {name} is inside it", panel.get_by_role("button", name=re.compile("^" + name)).first.is_visible(), name)
    # COI-4144: the tabs are one switch inside it, never a row of their own.
    expect(f"{tag} seat sidebar: one switch picks its tab, with no tab row", panel.locator("#side-switch").is_visible() and panel.get_by_role("tab").count() == 0, None)
    expect(f"{tag} seat sidebar: no sideways scroll", page.evaluate("document.documentElement.scrollWidth <= innerWidth + 1"), None)
    # The view choice works from inside it.
    panel.get_by_role("button", name=re.compile("^View: ")).click()
    picker = page.get_by_role("menu", name="View")
    expect(f"{tag} seat sidebar: View opens the picker", picker.is_visible(), None)
    picker.get_by_role("menuitemradio", name=re.compile("^Raw wrapped")).click()
    page.wait_for_timeout(300)
    if width <= 1000:
        # A pick puts the sheet away to show the view, and focus goes to the button.
        expect(f"{tag} seat sidebar: a pick from the sheet puts it away", toggle.get_attribute("aria-expanded") == "false" and page.evaluate("() => document.activeElement?.id") == "side-toggle", None)
        toggle.click()
        page.wait_for_timeout(200)
    label = page.locator("aside.panel").get_by_role("button", name=re.compile("^View: ")).get_attribute("aria-label")
    expect(f"{tag} seat sidebar: a pick from inside it changes the view", (label or "").startswith("View: Raw wrapped"), label)
    # Pin toggles from inside it, and back.
    pin = page.locator("aside.panel").get_by_role("button", name="Pin to the top")
    before = pin.get_attribute("aria-pressed")
    pin.click()
    expect(f"{tag} seat sidebar: Pin toggles from inside it", pin.get_attribute("aria-pressed") != before, before)
    pin.click()
    # Escape from inside closes it and gives focus back to the button.
    page.locator("aside.panel .settings button").first.focus()
    page.keyboard.press("Escape")
    page.wait_for_timeout(300)
    expect(f"{tag} seat sidebar: Escape closes it", toggle.get_attribute("aria-expanded") == "false", None)
    expect(f"{tag} seat sidebar: focus returns to the button", page.evaluate("() => document.activeElement?.id") == "side-toggle", None)
    # Find works from inside it.
    toggle.click()
    page.wait_for_timeout(200)
    page.locator("aside.panel").get_by_role("button", name="Find in output").click()
    page.wait_for_timeout(300)
    found = page.locator("[role='search'] input")
    expect(f"{tag} seat sidebar: Find opens the search on the seat", found.count() == 1 and found.is_visible(), found.count())
    page.keyboard.press("Escape")
    if toggle.get_attribute("aria-expanded") == "true":
        toggle.click()


def feedback(page, tag: str, expect) -> None:
    """The feedback sheet, worst states first: a refused screenshot, an empty note, then a send."""
    open_entry(page)
    expect(f"{tag} feedback: the seat sidebar opens the sheet", page.get_by_role("dialog", name="Send feedback").is_visible(), None)
    # The heading names the dialog and reads Sent after a send, so find it by being open.
    sheet = page.locator("dialog[open]")
    line = sheet.locator(".sent-with").inner_text()
    expect(f"{tag} feedback: the sheet says what goes along", "Imp-Dragonfly" in line and "build" in line, line)
    send = sheet.get_by_role("button", name="Send", exact=True)
    expect(f"{tag} feedback: Send waits for something to send", send.is_disabled(), None)
    note = sheet.get_by_label("What should change on this screen?")
    note.fill("The tab strip sits on the last line")
    expect(f"{tag} feedback: a note enables Send", send.is_enabled(), None)
    sheet.locator("input[type=file]").set_input_files({"name": "fake.png", "mimeType": "image/png", "buffer": b"not an image at all"})
    send.click()
    refusal = sheet.get_by_role("alert").inner_text()
    expect(f"{tag} feedback: a refused screenshot says why and keeps the draft", "Not sent" in refusal and "stay here" in refusal, refusal)
    expect(f"{tag} feedback: the note survives the refusal", note.input_value() != "", None)
    sheet.get_by_role("button", name=re.compile("Remove screenshot 1")).click()
    sheet.locator("input[type=file]").set_input_files({"name": "screen.png", "mimeType": "image/png", "buffer": PIXEL})
    sheet.get_by_role("list", name="Screenshots to send").wait_for()
    box = sheet.bounding_box()
    width = page.viewport_size["width"]
    expect(f"{tag} feedback: the sheet fits the screen", box is not None and box["x"] >= 0 and box["x"] + box["width"] <= width + 1 and box["y"] >= 0, box)
    expect(f"{tag} feedback: no sideways scroll", page.evaluate("document.documentElement.scrollWidth <= innerWidth + 1"), None)
    page.screenshot(path=str(CLIENT / f"drive-{width}-feedback.png"))
    sheet.get_by_role("button", name="Close").click()
    open_entry(page)
    kept = note.input_value()
    expect(f"{tag} feedback: closing keeps the draft", kept == "The tab strip sits on the last line", kept)
    send.click()
    sheet.get_by_role("heading", name="Sent").wait_for()
    done = sheet.get_by_role("status").inner_text()
    expect(f"{tag} feedback: a send names its record", "fb-mock-" in done, done)


def side_terminal(page, tag: str, expect) -> None:
    """COI-4148 and COI-4152: the shell's first row clears the pane header before and after a resize, and every section has the one full-width rule."""
    dismiss_toast(page)
    if page.locator("#side-toggle").get_attribute("aria-expanded") != "true":
        page.locator("#side-toggle").click()
    page.locator("#side-switch").click()
    names =[n.strip() for n in page.locator("#side-menu [role=menuitemradio] > span:first-child").all_inner_texts()]
    page.keyboard.press("Escape")
    rule = """() => { const head = document.querySelector('aside.panel .head'); const panel = document.querySelector('aside.panel');
      const h = head.getBoundingClientRect(), p = panel.getBoundingClientRect(); return { left: Math.round(h.left - p.left), right: Math.round(p.right - h.right), shadow: getComputedStyle(head).boxShadow }; }"""
    for name in names:
        page.locator("#side-switch").click()
        page.get_by_role("menuitemradio", name=re.compile("^" + re.escape(name))).click()
        page.wait_for_timeout(300)
        got = page.evaluate(rule)
        expect(f"{tag} side rule: {name} has the full-width rule", got["left"] <= 1 and got["right"] <= 1 and "rgb" in got["shadow"], got)
    page.locator("#side-switch").click()
    page.get_by_role("menuitemradio", name=re.compile("^Terminal")).click()
    page.wait_for_timeout(1500)
    row = """() => { const bar = document.querySelector('aside.panel .pane .bar').getBoundingClientRect(); const host = document.querySelector('aside.panel .term-host');
      const first = host.querySelector('.xterm-rows').firstElementChild.getBoundingClientRect(); return { gap: Math.round(first.top - bar.bottom), scrollTop: host.scrollTop }; }"""
    for when in ["before a resize", "after a resize"]:
        got = page.evaluate(row)
        expect(f"{tag} side terminal: the first row is clear of the header {when}", 8 <= got["gap"] <= 16 and got["scrollTop"] == 0, got)
        size = page.viewport_size
        page.set_viewport_size({"width": size["width"], "height": size["height"] - 120})
        page.wait_for_timeout(800)
    page.screenshot(path=str(CLIENT / f"drive-{page.viewport_size['width']}-side-terminal.png"))
    page.set_viewport_size({"width": page.viewport_size["width"], "height": page.viewport_size["height"] + 120})


def focus_seat(browser, url: str, size: tuple[int, int], seat: str):
    """A seat on a Mock host that sends transcripts, with no view picked for it yet."""
    page = browser.new_page(viewport={"width": size[0], "height": size[1]})
    page.add_init_script("localStorage.setItem('aterm.mock-transcript', '1')")
    page.goto(url)
    page.get_by_role("tab", name="Mock host").click()
    tab = page.get_by_role("tab", name=seat)
    (tab if tab.count() else page.get_by_role("button", name=re.compile("^" + re.escape(seat)))).first.click()
    page.wait_for_timeout(1500)
    return page


def pick_focus(page, level: str = "Focus") -> None:
    """A view (Focus by default), picked by the person from the seat sidebar."""
    dismiss_toast(page)
    page.locator("#side-toggle").click()
    page.locator("aside.panel").get_by_role("button", name=re.compile("^View: ")).click()
    page.get_by_role("menu", name="View").get_by_role("menuitemradio", name=re.compile("^" + level)).click()
    page.wait_for_timeout(600)
    if page.locator("#side-toggle").get_attribute("aria-expanded") == "true":
        page.locator("#side-toggle").click()


def focus_peers(browser, url: str, size: tuple[int, int], tag: str, expect) -> None:
    """COI-4091: a seat another seat started shows that message and its answer in Focus, each with its author's creature."""
    page = focus_seat(browser, url, size, "Beetle-Ox, Platform Engineer on codex")
    if size[0] > 720:
        pick_focus(page)
    peer = page.locator(".transcript .from-seat")
    expect(f"{tag} focus peers: the other seat's message shows", peer.count() == 1 and peer.is_visible(), peer.count())
    name = peer.locator(".by .name").inner_text() if peer.count() else ""
    art = peer.locator("img.creature").get_attribute("src") if peer.count() else ""
    expect(f"{tag} focus peers: it names the sender, with the sender's creature", name == "Imp-Dragonfly" and "frontend-eng" in (art or ""), (name, art))
    expect(f"{tag} focus peers: the stamp is not in the words", "[from" not in peer.inner_text(), peer.inner_text())
    reply = page.locator(".transcript .turn:not(.from-seat):not(.me)").last
    who = reply.locator(".by .name").inner_text() if reply.count() else ""
    own = reply.locator("img.creature").get_attribute("src") if reply.count() else ""
    expect(f"{tag} focus peers: the answer shows with the seat's own creature", who == "Beetle-Ox" and "eng-platform" in (own or "") and "Rebuilt and pushed" in reply.inner_text(), (who, own))
    ground = peer.evaluate("(e) => getComputedStyle(e).backgroundColor")
    expect(f"{tag} focus peers: the other seat's message has its own ground", ground not in ("rgba(0, 0, 0, 0)", "transparent"), ground)
    expect(f"{tag} focus peers: no sideways scroll", page.evaluate("document.documentElement.scrollWidth <= innerWidth + 1"), None)
    page.screenshot(path=str(CLIENT / f"drive-{size[0]}-focus-peers.png"))
    page.close()


def view_menu(browser, url: str, size: tuple[int, int], tag: str, expect) -> None:
    """COI-4151: View is a dropdown hung from its button, within the screen, closed by Escape or a tap elsewhere."""
    page = focus_seat(browser, url, size, "Beetle-Ox, Platform Engineer on codex")
    dismiss_toast(page)
    if page.locator("#side-toggle").get_attribute("aria-expanded") != "true":
        page.locator("#side-toggle").click()
    button = page.locator("aside.panel").get_by_role("button", name=re.compile("^View: "))
    before = button.get_attribute("aria-label")
    button.click()
    menu = page.get_by_role("menu", name="View")
    expect(f"{tag} view menu: it opens as a menu, not a dialog", menu.is_visible() and page.get_by_role("dialog", name="View").count() == 0, None)
    expect(f"{tag} view menu: all five are there, with their descriptions", menu.get_by_role("menuitemradio").count() == 5 and "Each prompt" in menu.inner_text(), menu.inner_text())
    box, anchor = menu.bounding_box(), button.bounding_box()
    wide, high = page.evaluate("[innerWidth, innerHeight]")
    expect(f"{tag} view menu: it stays inside the screen", box["x"] >= 0 and box["y"] >= 0 and box["x"] + box["width"] <= wide and box["y"] + box["height"] <= high, (box, wide, high))
    hung = box["y"] >= anchor["y"] + anchor["height"] - 1 or box["y"] + box["height"] <= anchor["y"] + 1
    expect(f"{tag} view menu: it hangs from the button, not over it", hung and box["x"] <= anchor["x"] + anchor["width"] and box["x"] + box["width"] >= anchor["x"], (box, anchor))
    expect(f"{tag} view menu: it is not the whole screen", box["height"] < high * 0.9, box)
    expect(f"{tag} view menu: the view on screen is marked", menu.get_by_role("menuitemradio", checked=True).count() == 1, None)
    page.screenshot(path=str(CLIENT / f"drive-{size[0]}-view-menu.png"))
    page.keyboard.press("ArrowDown")
    page.keyboard.press("Escape")
    expect(f"{tag} view menu: Escape closes it with the view unchanged", menu.count() == 0 and button.get_attribute("aria-label") == before, button.get_attribute("aria-label"))
    button.click()
    page.mouse.click(wide - 4, high - 4)
    expect(f"{tag} view menu: a tap elsewhere closes it with the view unchanged", menu.count() == 0 and button.get_attribute("aria-label") == before, None)
    button.click()
    page.keyboard.press("ArrowDown")
    page.keyboard.press("Enter")
    page.wait_for_timeout(300)
    if page.locator("#side-toggle").get_attribute("aria-expanded") != "true":
        page.locator("#side-toggle").click()
    after = page.locator("aside.panel").get_by_role("button", name=re.compile("^View: ")).get_attribute("aria-label")
    expect(f"{tag} view menu: arrows and Enter pick one and close it", menu.count() == 0 and after != before, (before, after))
    page.close()


def shell_line(browser, url: str, size: tuple[int, int], tag: str, expect) -> None:
    """COI-4149: a line Kai ran with ! reads as her shell command and its output, with no tags on screen."""
    page = focus_seat(browser, url, size, "Beetle-Ox, Platform Engineer on codex")
    if size[0] > 720:
        pick_focus(page, "Verbose")
    row = page.locator(".transcript .turn.shell")
    expect(f"{tag} shell line: it shows as one entry", row.count() == 1 and row.is_visible(), row.count())
    words = row.inner_text() if row.count() else ""
    expect(f"{tag} shell line: it names the command and not the tags", "gcloud projects list" in words and "bash-" not in words and "<" not in words, words)
    expect(f"{tag} shell line: it has no sideways scroll", page.evaluate("document.documentElement.scrollWidth <= innerWidth + 1"), None)
    page.screenshot(path=str(CLIENT / f"drive-{size[0]}-shell-line.png"))
    page.close()


def focus_empty(browser, url: str, size: tuple[int, int], tag: str, expect) -> None:
    """COI-4091: a seat with nothing for Focus opens on its screen, and a Focus the person picks says so."""
    page = focus_seat(browser, url, size, "Imp-Dragonfly")
    dismiss_toast(page)
    expect(f"{tag} focus empty: the seat opens on its screen", page.locator(".xterm").first.is_visible() and not page.get_by_text("No messages yet").is_visible(), None)
    page.locator("#side-toggle").click()
    label = page.locator("aside.panel").get_by_role("button", name=re.compile("^View: ")).get_attribute("aria-label") or ""
    expect(f"{tag} focus empty: View names Raw", label.startswith("View: Raw"), label)
    page.locator("#side-toggle").click()
    page.screenshot(path=str(CLIENT / f"drive-{size[0]}-focus-empty.png"))
    pick_focus(page)
    expect(f"{tag} focus empty: a Focus the person picks stays, and says it is empty", page.get_by_text("No messages yet").is_visible(), None)
    page.close()


def sign_in(browser, url: str, size: tuple[int, int], tag: str, expect) -> None:
    """The signed-out seat: the card, the hop to the browser, a refused code, and a code that works (COI-3678, COI-3679)."""
    page = browser.new_page(viewport={"width": size[0], "height": size[1]})
    # Nothing navigates: window.open is replaced by a stub that records the address.
    page.add_init_script("window.__opened = []; window.open = (u) => { window.__opened.push(String(u)); return null; };")
    page.goto(url)
    page.get_by_role("tab", name="Mock host").click()
    # A desktop switches seats by tab, a phone by a row in the seat list.
    tab = page.get_by_role("tab", name="Heron-Ox")
    (tab if tab.count() else page.get_by_role("button", name=re.compile("Heron-Ox"))).first.click()
    page.wait_for_timeout(1800)
    card = page.locator("[data-card='login']")

    def rows() -> str:
        return page.evaluate("() => [...document.querySelectorAll('.xterm-rows > div')].map((r) => r.textContent).join('\\n')")

    expect(f"{tag} signed-out seat: the native sign-in card is up", card.count() == 1 and card.get_by_role("button", name="Sign in with Claude").is_visible(), card.count())
    page.screenshot(path=str(CLIENT / f"drive-{size[0]}-login-method.png"))
    page.get_by_role("button", name="Show terminal").click()
    expect(f"{tag} signed-out seat: the terminal's own menu is reachable under the card", "Select login method" in rows() and page.get_by_role("button", name="Show sign-in").is_visible(), rows()[:200])
    page.get_by_role("button", name="Show sign-in").click()
    page.get_by_role("button", name="Sign in with Claude").click()
    page.wait_for_timeout(900)
    opened = page.evaluate("() => window.__opened")
    expect(f"{tag} one tap opens the sign-in page in the browser, not the streamed one", len(opened) == 1 and opened[0].startswith("https://claude.com/cai/oauth/authorize?"), opened)
    expect(f"{tag} the sign-in card now asks for the code", page.locator("#login-code").is_visible(), card.inner_text()[:120])
    field = page.locator("#login-code")
    box = field.bounding_box() or {"height": 0}
    expect(f"{tag} the code field is a 44px target", box["height"] >= 44, box)
    expect(f"{tag} no sideways scroll", page.evaluate("() => document.documentElement.scrollWidth <= document.documentElement.clientWidth"), size)
    page.screenshot(path=str(CLIENT / f"drive-{size[0]}-login-code.png"))
    field.fill("not-the-code#nope")
    field.press("Enter")
    page.wait_for_timeout(900)
    refused = page.get_by_role("alert").filter(has_text="That code wasn't accepted")
    expect(f"{tag} a wrong code leaves the seat on its login screen with the error on the card", refused.count() == 1 and "OAuth error" in rows(), rows()[:300])
    page.screenshot(path=str(CLIENT / f"drive-{size[0]}-login-error.png"))
    page.get_by_role("button", name="Try again").click()
    page.wait_for_timeout(700)
    page.get_by_role("button", name="Sign in with Claude").click()
    page.wait_for_timeout(900)
    page.locator("#login-code").fill("  demo-code#demo-state ")
    page.get_by_role("button", name="Sign in", exact=True).click()
    page.wait_for_timeout(1200)
    expect(f"{tag} the made-up code reaches the logged-in prompt", card.count() == 0 and "auto mode on" in rows(), rows()[-200:])
    page.close()


def host_kind(browser, url: str, size: tuple[int, int], tag: str, expect) -> None:
    """The host kind (COI-3778), worst state first: a locked device sees it and cannot set it."""
    page = browser.new_page(viewport={"width": size[0], "height": size[1]})
    page.goto(url + "?terminals=locked")
    page.get_by_role("tab", name=re.compile("^Mock host")).click()
    page.wait_for_timeout(600)
    picker = page.locator("#machine-kind")
    expect(f"{tag} host kind locked: the kind shows", picker.count() == 1 and picker.input_value() == "personal", picker.count())
    expect(f"{tag} host kind locked: it cannot be changed", picker.count() == 1 and picker.is_disabled(), None)
    hint = page.locator("#machine-kind-hint").inner_text() if picker.count() else ""
    expect(f"{tag} host kind locked: the hint says why", "read only" in hint, hint)
    page.screenshot(path=str(CLIENT / f"drive-{size[0]}-kind-locked.png"))
    page.close()

    page = browser.new_page(viewport={"width": size[0], "height": size[1]})
    page.goto(url)
    row = page.get_by_role("tab", name=re.compile("^Mock host"))
    row.click()
    page.wait_for_timeout(600)
    # A phone's host rows are chips with no detail, so only a desktop row names the kind.
    chip = size[0] <= 720
    if not chip:
        expect(f"{tag} host kind: the row names the kind", "Personal //" in row.inner_text(), row.inner_text())
    page.get_by_role("button", name="Settings", exact=True).first.click()
    picker = page.get_by_role("combobox", name="Host kind // Mock host")
    expect(f"{tag} host kind: Settings offers the select", picker.count() == 1 and picker.is_enabled(), picker.count())
    picker.select_option("durable")
    page.wait_for_timeout(600)
    expect(f"{tag} host kind: the host keeps the change", picker.input_value() == "durable", picker.input_value())
    if not chip:
        expect(f"{tag} host kind: the row follows it", "Durable //" in row.inner_text(), row.inner_text())
    width = page.evaluate("() => document.documentElement.scrollWidth")
    expect(f"{tag} host kind: no sideways scroll", width <= size[0], width)
    picker.scroll_into_view_if_needed()
    page.screenshot(path=str(CLIENT / f"drive-{size[0]}-kind.png"))
    page.close()


def dead_seats(browser, url: str, size: tuple[int, int], tag: str, expect) -> None:
    """A seat whose holder died (COI-3799): listed under Dead, reopened from the keyboard."""
    page = browser.new_page(viewport={"width": size[0], "height": size[1]})
    page.goto(url + "?dead=1")
    page.get_by_role("tab", name=re.compile("^Mock host")).click()
    page.wait_for_timeout(600)
    heading = page.get_by_role("heading", name=re.compile("^Dead"))
    expect(f"{tag} dead seat: the Dead group shows", heading.count() >= 1 and heading.first.is_visible(), heading.count())
    row = page.locator("ul.dead li").first
    text = row.inner_text() if row.count() else ""
    expect(f"{tag} dead seat: the row names the seat and when it was found", "Sturdy-Imp" in text and "found dead 3h ago" in text, text)
    width = page.evaluate("() => document.documentElement.scrollWidth")
    expect(f"{tag} dead seat: no sideways scroll", width <= size[0], width)
    page.screenshot(path=str(CLIENT / f"drive-{size[0]}-dead.png"))
    reached = False
    for _ in range(80):
        page.keyboard.press("Tab")
        if page.evaluate("() => document.activeElement?.getAttribute('aria-label')") == "Reopen Sturdy-Imp":
            reached = True
            break
    expect(f"{tag} dead seat: Tab reaches Reopen", reached, None)
    if reached:
        page.keyboard.press("Enter")
        page.wait_for_timeout(600)
        expect(f"{tag} dead seat: Reopen takes it off the list", page.get_by_role("heading", name=re.compile("^Dead")).count() == 0, None)
        page.screenshot(path=str(CLIENT / f"drive-{size[0]}-dead-reopened.png"))
    page.close()
    dead_seat_closed(browser, url, size, tag, expect)


def dead_seat_closed(browser, url: str, size: tuple[int, int], tag: str, expect) -> None:
    """Close takes a dead seat off the list from the keyboard, and focus keeps a place (COI-4008)."""
    page = browser.new_page(viewport={"width": size[0], "height": size[1]})
    page.goto(url + "?dead=1")
    page.get_by_role("tab", name=re.compile("^Mock host")).click()
    page.wait_for_timeout(600)
    label = "Close Sturdy-Imp, off the Dead list"
    reached = False
    for _ in range(80):
        page.keyboard.press("Tab")
        if page.evaluate("() => document.activeElement?.getAttribute('aria-label')") == label:
            reached = True
            break
    expect(f"{tag} dead seat: Tab reaches Close", reached, None)
    if reached:
        page.keyboard.press("Enter")
        page.wait_for_timeout(600)
        expect(f"{tag} dead seat: Close takes it off the list", page.get_by_role("heading", name=re.compile("^Dead")).count() == 0, None)
        landed = page.evaluate("() => document.activeElement?.tagName")
        expect(f"{tag} dead seat: focus stays on the page after Close", landed != "BODY", landed)
    page.close()


# Accounts and the broker for the rename scenario, answered by page routes.
ACCOUNTS = "https://accounts.drive.test"
BROKER = "https://broker.drive.test"
DAEMON = "dmn_drive01"


def b64u(raw: bytes) -> str:
    return base64.urlsafe_b64encode(raw).rstrip(b"=").decode()


def host_rename(browser, url: str, size: tuple[int, int], tag: str, expect) -> None:
    """Renaming a machine from the host list (COI-3970): refused first, then saved, then renamed elsewhere."""
    page = browser.new_page(viewport={"width": size[0], "height": size[1]})
    cdp = page.context.new_cdp_session(page)
    cdp.send("WebAuthn.enable")
    cdp.send("WebAuthn.addVirtualAuthenticator", {"options": {"protocol": "ctap2", "transport": "internal", "hasResidentKey": True, "hasUserVerification": True, "isUserVerified": True}})
    held = {"accounts": "drive box", "broker": "drive box"}
    renames: list[object] = []
    cors = {"Access-Control-Allow-Origin": "*", "Access-Control-Allow-Headers": "Authorization, Content-Type", "Access-Control-Allow-Methods": "GET, POST, DELETE"}

    def answer(route, status: int, body: object | None) -> None:
        route.fulfill(status=status, headers={**cors, "Content-Type": "application/json"}, body="" if body is None else json.dumps(body))

    def accounts(route) -> None:
        req = route.request
        path = req.url.removeprefix(ACCOUNTS)
        if req.method == "OPTIONS":
            return route.fulfill(status=204, headers=cors)
        if path == "/v1/auth/register/begin":
            return answer(route, 200, {"ceremony": "c1", "options": {
                "rp": {"id": "localhost", "name": "drive"}, "user": {"id": b64u(b"drive-user"), "name": "drive", "displayName": "drive"},
                "challenge": b64u(b"drive-challenge-0123456789"), "pubKeyCredParams": [{"type": "public-key", "alg": -7}],
                "authenticatorSelection": {"residentKey": "required", "userVerification": "required"}}})
        if path == "/v1/auth/register/finish":
            return answer(route, 200, {"access_token": "a1", "expires_in": 900, "refresh_token": "r1", "account_id": "acct_drive", "name": "drive"})
        if path == "/v1/daemons" and req.method == "GET":
            return answer(route, 200, {"daemons": [{"id": DAEMON, "name": held["accounts"], "substrate": "other", "created": "2026-11-01T00:00:00Z"}]})
        if path == f"/v1/daemons/{DAEMON}/name":
            name = json.loads(req.post_data or "{}").get("name", "")
            renames.append(name)
            if name.startswith("bad"):
                return answer(route, 400, {"error": "bad_request", "message": "accounts refused this name in the drive."})
            held["accounts"] = name
            return answer(route, 204, None)
        answer(route, 404, {"error": "not_found", "message": path})

    def broker(route) -> None:
        req = route.request
        if req.method == "OPTIONS":
            return route.fulfill(status=204, headers=cors)
        if req.url.endswith("/v1/daemons"):
            return answer(route, 200, {"daemons": [{"daemon_id": DAEMON, "name": held["broker"], "substrate": "other", "state": "offline", "channels": 0}]})
        answer(route, 503, {"error": "daemon_offline", "message": "offline in the drive"})

    page.route(f"{ACCOUNTS}/**", accounts)
    page.route(f"{BROKER}/**", broker)
    page.goto(url)
    if size[0] <= 720:
        menu = page.get_by_role("button", name=re.compile("hosts", re.I))
        if menu.count():
            menu.first.click()
    page.get_by_text("No account yet? Create one").click()
    page.locator("#account-name").fill("drive")
    page.get_by_role("button", name="Create account with a passkey").click()
    row = page.get_by_role("tab", name=re.compile("^drive box"))
    row.wait_for(timeout=8000)
    row.click()
    page.get_by_role("heading", name="drive box is offline").wait_for()
    opener = page.get_by_role("button", name="Rename drive box")
    expect(f"{tag} rename: an offline machine offers Rename", opener.is_visible(), opener.count())
    opener.click()
    field = page.locator("#host-name")
    expect(f"{tag} rename: the field opens focused on the current name", field.input_value() == "drive box" and page.evaluate("() => document.activeElement?.id") == "host-name", field.input_value())
    box = field.bounding_box() or {"height": 0}
    expect(f"{tag} rename: the field is a 44px target", box["height"] >= 44, box)
    field.fill("bad name")
    field.press("Enter")
    hint = page.locator("#host-name-hint")
    page.wait_for_function("() => document.querySelector('#host-name-hint')?.getAttribute('role') === 'alert'")
    expect(f"{tag} rename refused: the reason shows and the field goes back", "accounts refused this name" in hint.inner_text() and field.input_value() == "drive box", (hint.inner_text(), field.input_value()))
    expect(f"{tag} rename refused: no sideways scroll", page.evaluate("() => document.documentElement.scrollWidth <= document.documentElement.clientWidth"), size)
    page.screenshot(path=str(CLIENT / f"drive-{size[0]}-rename-refused.png"))
    field.fill("x" * 65)
    field.press("Enter")
    page.wait_for_timeout(200)
    expect(f"{tag} rename: a 65-character name is refused before accounts", renames == ["bad name"] and "at most 64" in hint.inner_text(), (renames, hint.inner_text()))
    field.press("Escape")
    expect(f"{tag} rename: Escape closes and gives focus back to Rename", page.evaluate("() => document.activeElement?.getAttribute('aria-label')") == "Rename drive box", None)
    page.keyboard.press("Enter")
    field.fill("  studio  ")
    field.press("Enter")
    page.get_by_role("heading", name="studio is offline").wait_for()
    row = page.get_by_role("tab", name=re.compile("^studio"))
    expect(f"{tag} rename: the heading and the host list show the new name at once", row.count() == 1, row.count())
    expect(f"{tag} rename: the name is trimmed before it is sent", renames[-1] == "studio", renames)
    note = page.get_by_role("status").filter(has_text="Renamed drive box to studio")
    expect(f"{tag} rename: the status line says what changed", note.count() == 1, note.count())
    page.screenshot(path=str(CLIENT / f"drive-{size[0]}-renamed.png"))
    # Another device renames it. The broker keeps the old name, and accounts' wins.
    held["accounts"] = "named on the phone"
    page.get_by_role("alert").get_by_role("button", name="Check again").click()
    page.get_by_role("heading", name="named on the phone is offline").wait_for(timeout=5000)
    expect(f"{tag} rename elsewhere: accounts' name wins over the broker's", held["broker"] == "drive box", held)
    page.close()


def main() -> int:
    port = free_port()
    server = serve(port)
    failures: list[str] = []

    def expect(label: str, ok: bool, detail: object) -> None:
        print(("pass " if ok else "FAIL ") + label + ("" if ok else f"  {detail}"))
        if not ok:
            failures.append(label)

    try:
        with sync_playwright() as p:
            browser = p.chromium.launch()
            for size in WIDTHS:
                sign_in(browser, f"http://localhost:{port}/", size, f"{size[0]}px", expect)
            for size in WIDTHS:
                host_kind(browser, f"http://localhost:{port}/", size, f"{size[0]}px", expect)
            for size in WIDTHS:
                dead_seats(browser, f"http://localhost:{port}/", size, f"{size[0]}px", expect)
            for size in WIDTHS:
                focus_peers(browser, f"http://localhost:{port}/", size, f"{size[0]}px", expect)
                focus_empty(browser, f"http://localhost:{port}/", size, f"{size[0]}px", expect)
                shell_line(browser, f"http://localhost:{port}/", size, f"{size[0]}px", expect)
                view_menu(browser, f"http://localhost:{port}/", size, f"{size[0]}px", expect)
            account_port = free_port()
            accounted = serve(account_port, {"VITE_TREEHOUSE_ACCOUNTS_URL": ACCOUNTS, "VITE_TREEHOUSE_BROKER_URL": BROKER})
            try:
                for size in WIDTHS:
                    host_rename(browser, f"http://localhost:{account_port}/", size, f"{size[0]}px", expect)
            finally:
                accounted.terminate()
            for size in WIDTHS:
                tag = f"{size[0]}px"
                page = open_seat(browser, f"http://localhost:{port}/", size, "Imp-Dragonfly")
                seen = page.evaluate(PROBE)
                expect(f"{tag} resting seat: the composer is the only text box", seen["textBoxes"] == ["composer-input"], seen["textBoxes"])
                expect(f"{tag} resting seat: the harness's own input box is out of view", not seen["harnessBox"], seen)
                field = page.locator("#composer-input")
                field.click()
                field.type("one")
                field.press("Shift+Enter")
                field.type("two")
                expect(f"{tag} Shift+Enter adds a line", field.input_value() == "one\ntwo", field.input_value())
                field.press("Enter")
                page.wait_for_timeout(400)
                expect(f"{tag} Enter sends and empties the field", field.input_value() == "", field.input_value())
                page.screenshot(path=str(CLIENT / f"drive-{size[0]}-resting.png"))
                emoji_picker(page, tag, expect)
                if size[0] <= 1000:
                    side_sheet(page, tag, expect)
                    keyboard_up(page, tag, expect)
                seat_sidebar(page, tag, expect)
                side_terminal(page, tag, expect)
                feedback(page, tag, expect)
                page.close()
                page = open_seat(browser, f"http://localhost:{port}/", size, "Beetle-Ox, Platform Engineer on claude")
                seen = page.evaluate(PROBE)
                expect(f"{tag} permission menu: the menu stays on screen", seen["menu"], seen)
                expect(f"{tag} permission menu: the native choice card is offered", seen["card"], seen)
                page.screenshot(path=str(CLIENT / f"drive-{size[0]}-menu.png"))
                page.close()
            browser.close()
    finally:
        server.terminate()
    print(json.dumps({"failed": failures}))
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
