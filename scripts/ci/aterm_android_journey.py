#!/usr/bin/env python3
"""Drive the debug aterm app on the CI emulator through the image journeys (COI-3485).

A: the picker opens, a PNG goes in by the file input, Send. B: fire a SEND with a
MediaStore URI, cold and warm. Both end with the daemon's file hashing equal to the PNG
(aterm_android_seat.py). D: observe Open in browser. E: the relay stub refuses a send.
Picker: a real pick, warning only (COI-3580). C: stop the daemon. The page is driven
over scripts/aterm_devtools.py, the picker through uiautomator. Standard library only.
Design: tooling-aterm-client references/android.md.
"""
from __future__ import annotations

import argparse
import base64
import importlib.util
import json
import os
import re
import subprocess
import sys
import time
import urllib.request
from datetime import datetime
from zoneinfo import ZoneInfo
import xml.etree.ElementTree as ET
from pathlib import Path

APP = "dev.coilyco.treehouse"
ZONE = "America/Los_Angeles"
HERE = Path(__file__).resolve().parent
PNG_NAME = "ci-seed.png"
# The composer's chip for the first picked image, and its Send button (frontend-eng).
CHIP = 'button[aria-label="Remove image 1"]'
SEND = "form.composer button.primary"
# Fragments of imageRefusal() in aterm-client/src/lib/images.ts, which frontend-eng owns.
REFUSAL_WORDS = {"too_large": r"over 3 MB", "not_an_image": r"PNG, JPEG, GIF or WebP"}


def _shared(name: str):
    """A module the seat verb shares, loaded by path because `python3 -I` drops this directory from sys.path."""
    spec = importlib.util.spec_from_file_location(name, HERE.parent / f"{name}.py")
    assert spec and spec.loader
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


devtools = _shared("aterm_devtools")
media = _shared("aterm_android_media")
Page = devtools.Page
# One error type for the job and the shared client, so a step catches either the same way.
Fail = devtools.DevToolsError


def adb(*args: str, check: bool = True, timeout: int = 60) -> str:
    try:
        done = subprocess.run(["adb", *args], capture_output=True, text=True, timeout=timeout, check=False)
    except subprocess.TimeoutExpired:
        # A dead emulator hangs adb. Evidence must not mask the first failure.
        if check:
            raise
        return ""
    if check and done.returncode != 0:
        raise Fail(f"adb {' '.join(args)} failed: {done.stderr.strip() or done.stdout.strip()}")
    return done.stdout


def adb_all(*args: str, stdin: Path | None = None, timeout: int = 60) -> str:
    """Stdout and stderr of an adb call, for diagnosis, never raising on a failed command."""
    with (stdin.open("rb") if stdin else open(os.devnull, "rb")) as feed:
        done = subprocess.run(["adb", *args], stdin=feed, capture_output=True, text=True, timeout=timeout, check=False)
    return (done.stdout + done.stderr).strip()


def seed_png(path: Path, red: int = 220) -> None:
    path.write_bytes(media.png(red))


def by_text(text: str, selector: str = "button,[role=tab],[role=button],a,li,[aria-label]") -> str:
    """Finder for the first element whose text or aria-label holds text."""
    return f"()=>[...document.querySelectorAll({json.dumps(selector)})].find(e=>(e.textContent+' '+(e.getAttribute('aria-label')||'')).includes({json.dumps(text)}))"


# The row's label opens with the seat's identity. Its role reads as a display name once
# the catalog knows it, so the role slug is not a stable thing to find the row by.
SEAT_ROW = by_text("emulator-seat", ".overview button.open, nav button")
# Seats lists pinned seats until All is tapped (COI-6385), and the lane's seat is not
# pinned. The DOM beds store that choice, a device taps it as a person does.
SHOW_ALL = "(()=>{const b=[...document.querySelectorAll('[aria-label=\"Seats to list\"] button')].find(e=>e.textContent.trim().startsWith('All'));if(!b||b.getAttribute('aria-pressed')==='true')return false;b.click();return true})()"


class Journey:
    def __init__(self, args: argparse.Namespace) -> None:
        self.args = args
        self.out = Path(args.out)
        self.out.mkdir(parents=True, exist_ok=True)
        self.shots = 0
        self.page: Page | None = None

    def shot(self, name: str) -> None:
        self.shots += 1
        data = subprocess.run(["adb", "exec-out", "screencap", "-p"], capture_output=True, check=False, timeout=30).stdout
        (self.out / f"{self.shots:02d}-{name}.png").write_bytes(data)

    def step(self, name: str, fn) -> None:
        print(f"== {name}", flush=True)
        try:
            fn()
        except (Fail, OSError, subprocess.TimeoutExpired) as err:
            self.shot(f"FAILED-{name}")
            self.evidence()
            print(f"FAILED {name}: {err}", file=sys.stderr)
            raise SystemExit(1) from err
        self.shot(name)

    def evidence(self) -> None:
        # Named by the shot count, so a later failed step keeps the first one's files.
        tag = f"{self.shots:02d}-"
        (self.out / f"{tag}window.txt").write_text(adb("shell", "dumpsys", "window", check=False))
        (self.out / f"{tag}logcat.txt").write_text(adb("logcat", "-d", "-t", "4000", check=False))
        # Play services fills the tail, so the app's own lines come from the whole buffer.
        whole = adb("logcat", "-d", check=False).splitlines()
        own = re.compile(r"treehouse|chromium|ActivityManager|ActivityTaskManager|AndroidRuntime|lmkd|libprocessgroup")
        (self.out / f"{tag}logcat-app.txt").write_text("\n".join(line for line in whole if own.search(line)) + "\n")
        if self.page:
            try:
                (self.out / f"{tag}page.txt").write_text(self.page.text())
            except (Fail, OSError):
                pass
        (self.out / f"{tag}ui.xml").write_text(self.ui_xml())

    def ui_xml(self) -> str:
        adb("shell", "uiautomator", "dump", "/sdcard/ui.xml", check=False)
        return adb("exec-out", "cat", "/sdcard/ui.xml", check=False)

    def focus(self) -> str:
        """The focused window and the resumed activity, since an error dialog can take focus."""
        window = [line for line in adb("shell", "dumpsys", "window").splitlines() if "mCurrentFocus" in line]
        resumed = [line for line in adb("shell", "dumpsys", "activity", "activities").splitlines() if "ResumedActivity" in line]
        return "\n".join(window + resumed[:2])

    def install_and_launch(self) -> None:
        adb("reverse", "tcp:7419", "tcp:7419")
        adb("install", "-r", "-g", self.args.apk, timeout=180)
        self.seed(PNG_NAME, 220)
        adb("shell", "am", "start", "-n", f"{APP}/.MainActivity")

    def devtools_state(self) -> str:
        """The app's pids beside the DevTools sockets Android lists, which says which one is missing (COI-3600)."""
        pids = adb("shell", "pidof", APP, check=False).strip() or "none"
        sockets = devtools.listed_sockets(adb("shell", "cat", "/proc/net/unix", check=False))
        return f"app pids: {pids}. DevTools sockets: {', '.join(sockets) or 'none'}"

    def attach_page(self) -> None:
        deadline = time.monotonic() + 60
        while time.monotonic() < deadline:
            # By the app's pid, since a Google-APIs image has other WebView hosts.
            socket_name = devtools.app_socket(adb("shell", "pidof", APP, check=False).split(), adb("shell", "cat", "/proc/net/unix", check=False))
            if socket_name:
                adb("forward", "tcp:9222", f"localabstract:{socket_name}")
                try:
                    targets = json.load(urllib.request.urlopen("http://127.0.0.1:9222/json", timeout=5))
                except OSError:
                    targets = []
                url = devtools.choose_page(targets, 9222, app_only=True)
                if url:
                    self.page = Page(url)
                    return
            time.sleep(1)
        raise Fail("no debuggable page at tauri.localhost: the WebView is not debuggable or the app did not start. " + self.devtools_state())

    def add_host_and_open_seat(self) -> None:
        page = self.page
        assert page
        page.wait_text("Add a host")
        page.js("(()=>{const i=document.querySelector('#add-host');i.value='ws://127.0.0.1:7419';i.dispatchEvent(new Event('input',{bubbles:true}))})()")
        page.tap(by_text("Add host", "button"))
        # A phone can already rest on the seat overview, which has no host tab.
        try:
            page.tap("()=>document.querySelector('[id^=tab-host-]')", wait=8)
        except Fail:
            pass
        self.open_seat()

    def composer_visible(self) -> bool:
        """The message box is the top element at its own centre. The overview can cover a mounted one."""
        assert self.page
        script = (
            "(()=>{const e=document.querySelector('#composer-input');if(!e)return false;"
            "const r=e.getBoundingClientRect();if(r.width<=0||r.height<=0)return false;"
            "const hit=document.elementFromPoint(r.left+r.width/2,r.top+r.height/2);"
            "return !!hit&&(hit===e||e.contains(hit)||!!hit.closest('form.composer'))})()"
        )
        return bool(self.page.js(script))

    def seat_view_showing(self) -> bool:
        """The seat's own page is mounted: its message box or its View button exists."""
        assert self.page
        return bool(self.page.js("!!document.querySelector('#composer-input, button.view')"))

    def seat_row_present(self) -> bool:
        assert self.page
        return bool(self.page.js(f"!!({SEAT_ROW})()"))

    def composer_cover(self) -> str:
        """Where the message box sits and the element on top of it, for a failed open (COI-3622)."""
        assert self.page
        script = (
            "(()=>{const e=document.querySelector('#composer-input');"
            "if(!e)return 'no message box is mounted';"
            "const r=e.getBoundingClientRect();"
            "const hit=document.elementFromPoint(r.left+r.width/2,r.top+r.height/2);"
            "const cls=hit&&typeof hit.className==='string'?hit.className.trim().split(/\\s+/).join('.'):'';"
            "const top=hit?hit.tagName.toLowerCase()+(hit.id?'#'+hit.id:'')+(cls?'.'+cls:''):'nothing';"
            "return 'message box at '+Math.round(r.left)+','+Math.round(r.top)+' size '"
            "+Math.round(r.width)+'x'+Math.round(r.height)+' in a '+innerWidth+'x'+innerHeight"
            "+' window, top element '+top+' '+JSON.stringify(hit?hit.textContent.trim().slice(0,40):'')})()"
        )
        return str(self.page.js(script))

    def wait_composer(self, wait: float) -> None:
        deadline = time.monotonic() + wait
        while time.monotonic() < deadline:
            if self.composer_visible():
                return
            time.sleep(0.5)
        raise Fail(f"the seat view is showing but its message box is not on top. {self.composer_cover()}")

    def open_seat(self) -> None:
        """Tap the seat's overview row, or its nav button, until the composer is on screen."""
        page = self.page
        assert page
        # The row moves groups as the seat settles and can swallow a tap, so tap again.
        for attempt in range(4):
            # In the seat already with no row to tap, a covered box is not a missing seat.
            if self.seat_view_showing() and not self.seat_row_present():
                self.wait_composer(20)
                return
            page.js(SHOW_ALL)
            try:
                page.tap(SEAT_ROW)
            except Fail:
                # A slow cold start can rest on the host list with no seat row.
                print(f"open_seat: no seat row, the page says {page.text()[:160]!r}")
                if attempt == 3:
                    raise
                try:
                    page.tap("()=>document.querySelector('[id^=tab-host-]')", wait=3)
                except Fail:
                    pass
                continue
            deadline = time.monotonic() + 6
            while time.monotonic() < deadline:
                if self.composer_visible():
                    return
                time.sleep(0.5)
            print("open_seat: the seat did not open, tapping its row again")
        raise Fail("the seat never opened from its overview row")

    def open_picker(self, tap: bool = True) -> None:
        page = self.page
        assert page
        # "Attach file" on a host that takes any file, "Add image" on an older one.
        # A native command opens the picker itself, so it is only waited for.
        if tap:
            page.tap("()=>document.querySelector('[aria-label=\"Attach file\"], [aria-label=\"Add image\"]')")
        deadline = time.monotonic() + 20
        while time.monotonic() < deadline:
            # Android 13 and later answers GET_CONTENT for images with its Photo Picker.
            if any(name in self.focus() for name in ("documentsui", "photopicker", "providers.media")):
                return
            time.sleep(0.5)
        raise Fail(f"no system picker in front. focus: {self.focus() or 'none'}")

    def dismiss_picker(self) -> None:
        """Back out of the system picker, so the page gets its file input's cancel and the app is in front."""
        adb("shell", "input", "keyevent", "4")
        deadline = time.monotonic() + 10
        while time.monotonic() < deadline:
            if APP in self.focus() and not any(name in self.focus() for name in ("documentsui", "photopicker", "providers.media")):
                return
            time.sleep(0.5)
        raise Fail(f"the picker did not close. focus: {self.focus() or 'none'}")

    def tap_node(self, wanted, wait: float) -> bool:
        """Tap the centre of the first uiautomator node `wanted` accepts, within wait seconds."""
        deadline = time.monotonic() + wait
        while time.monotonic() < deadline:
            # uiautomator's dump from the emulator this job started, not untrusted XML.
            try:
                tree = ET.fromstring(self.ui_xml() or "<hierarchy/>")
            except ET.ParseError:
                time.sleep(1)
                continue
            for node in tree.iter("node"):
                if wanted(node):
                    x0, y0, x1, y1 = map(int, re.findall(r"\d+", node.get("bounds", "0,0,0,0")))
                    adb("shell", "input", "tap", str((x0 + x1) // 2), str((y0 + y1) // 2))
                    return True
            time.sleep(1)
        return False

    def pick_image(self, mode: str = "browse") -> None:
        """Pick the seeded PNG: `browse` goes through the file browser, `thumb` takes the Photo Picker's own."""
        def thumb(node: ET.Element) -> bool:
            named = PNG_NAME in (node.get("text", "") + node.get("content-desc", ""))
            return named or node.get("resource-id", "").endswith(("icon_thumb", "icon_thumbnail", "item_root"))
        if mode == "thumb":
            if not self.tap_node(thumb, 25):
                raise Fail("the Photo Picker listed no image to take")
            # The app's input allows several files, so the picker waits for Add (1).
            self.tap_node(lambda n: n.get("resource-id", "").endswith("button_add"), 8)
            return
        if not self.tap_node(lambda n: n.get("content-desc") == "More options", 10):
            raise Fail("no More options in the picker, ui.xml has what it did show")
        if not self.tap_node(lambda n: n.get("text", "").startswith("Browse"), 10):
            raise Fail("no Browse item in the picker menu, ui.xml has what it did show")
        # A grid item names the file in its content description, not its text.
        if not self.tap_node(lambda n: n.get("content-desc", "").startswith(f"{PNG_NAME},") or n.get("text") == PNG_NAME, 30):
            raise Fail(f"the file browser did not show {PNG_NAME}, ui.xml has what it did show")

    def chip_then_send(self) -> None:
        page = self.page
        assert page
        page.wait_selector(CHIP)
        page.tap(f"()=>document.querySelector({json.dumps(SEND)})")

    def daemon_got_the_bytes(self, name: str = PNG_NAME) -> None:
        png = self.out / name
        done = subprocess.run([sys.executable, "-I", str(HERE / "aterm_android_seat.py"), "expect-image", self.args.socket, self.args.seat, str(png), self.args.seat_log, "--timeout", "30"], capture_output=True, text=True, check=False)
        print(done.stdout + done.stderr, end="")
        if done.returncode != 0:
            raise Fail(f"the daemon did not receive the image: {done.stderr.strip()}")

    def seed(self, name: str, red: int) -> None:
        """Put a distinct PNG in MediaStore, trying three ways until it is listed, so the picker shows it."""
        png = self.out / name
        seed_png(png, red)
        adb("push", str(png), f"/sdcard/Pictures/{name}")
        tried: list[str] = []
        attempts = (
            *media.scan_attempts(name),
            ("insert", ("shell", "content", "insert", "--uri", "content://media/external/images/media", "--bind", f"_display_name:s:{name}", "--bind", "mime_type:s:image/png", "--bind", "relative_path:s:Pictures/ci")),
        )
        for label, command in attempts:
            tried.append(f"{label}: {adb_all(*command)[:160]!r}")
            uri = self.find_media_uri(name, 12)
            if uri:
                if label == "insert":
                    tried.append("write: " + adb_all("shell", "content", "write", "--uri", uri, stdin=png)[:160])
                print(f"indexed {name} by {label}")
                return
        listing = adb_all("shell", "ls", "-l", "/sdcard/Pictures")[:300]
        raise Fail(f"MediaStore never listed {name}. " + " | ".join(tried) + f" | ls: {listing!r}")

    def find_media_uri(self, name: str, wait: float) -> str | None:
        deadline = time.monotonic() + wait
        while time.monotonic() < deadline:
            # adb joins its arguments for the device shell, so quote the SQL here.
            row = adb_all("shell", f"content query --uri content://media/external/images/media --projection _id:_display_name --where \"_display_name='{name}'\"")
            found = re.search(r"_id=(\d+)", row)
            if found:
                return f"content://media/external/images/media/{found.group(1)}"
            time.sleep(1)
        return None

    def media_uri(self, name: str) -> str:
        uri = self.find_media_uri(name, 30)
        if not uri:
            raise Fail(f"MediaStore never listed {name}")
        return uri

    def share_target_present(self) -> bool:
        """Journey B runs when the build registers a SEND target. ATERM_JOURNEY_B=required makes absence a failure."""
        if APP in adb("shell", "cmd", "package", "query-activities", "-a", "android.intent.action.SEND", "-t", "image/png", check=False):
            return True
        if os.environ.get("ATERM_JOURNEY_B") == "required":
            raise SystemExit("journey B: the build has no SEND target and ATERM_JOURNEY_B=required")
        print("::warning::journey B skipped: this build registers no SEND target yet (COI-3485)")
        return False

    def share_target_is_registered(self) -> None:
        for action, mime in (("android.intent.action.SEND", "image/png"), ("android.intent.action.SEND_MULTIPLE", "image/*")):
            listed = adb("shell", "cmd", "package", "query-activities", "-a", action, "-t", mime)
            if APP not in listed:
                raise Fail(f"{APP} is not a target for {action} {mime}. query-activities said: {listed.strip()[:200]!r}")

    def share(self, name: str, cold: bool) -> None:
        """Fire a SEND for the named image, then answer the sheet and Send."""
        if cold:
            adb("shell", "am", "force-stop", APP)
        uri = self.media_uri(name)
        # `am` builds no ClipData, which carries a share's grant, so the URI is data too.
        adb("shell", "am", "start", "-a", "android.intent.action.SEND", "-t", "image/png", "-d", uri, "--eu", "android.intent.extra.STREAM", uri, "--grant-read-uri-permission", "-n", f"{APP}/.MainActivity")
        self.record_grants(name, uri)
        for attempt in (1, 2):
            try:
                if cold or attempt == 2:
                    self.page = None
                    self.attach_page()
                assert self.page
                self.page.wait_text("Send to a seat", 30)
                break
            except Fail as err:
                # The page reloads as the share lands, which can close the first socket.
                if attempt == 2 or "closed the socket" not in str(err):
                    raise
        page = self.page
        assert page
        if "Nothing left to carry up" in page.text():
            raise Fail(f"the sheet took nothing from {uri}. page text: {page.text()[:500]!r}")
        page.js("(()=>{const t=document.querySelector('dialog[open] textarea,dialog[open] input[type=text]');if(t){t.value='look at this';t.dispatchEvent(new Event('input',{bubbles:true}))}})()")
        if "Pick a seat" in page.text():
            page.tap("()=>document.querySelector('dialog[open] input[type=radio]')")
        page.tap(by_text("Send to ", "button"))
        self.shot(f"sheet-sent-{name}")
        self.daemon_got_the_bytes(name)

    def record_grants(self, name: str, uri: str) -> None:
        """Keep what Android says the app may read, so a share that took nothing can be told from one that was refused."""
        dump = adb_all("shell", "dumpsys", "activity", "permissions", timeout=60)
        seen = [line for line in dump.splitlines() if "treehouse" in line or uri.rsplit("/", 1)[-1] in line]
        (self.out / f"share-{name}.grants.txt").write_text("\n".join(seen[:60]) or "no grant mentions the app or the row\n")

    def open_facts(self) -> str:
        """What the daemon offered and did for the open, so a missing card says which half failed (COI-3559)."""
        seat = HERE / "aterm_android_seat.py"
        done = subprocess.run([sys.executable, "-I", str(seat), "features", self.args.socket], capture_output=True, text=True, check=False)
        log = Path(self.args.out).parent / "daemon.log"
        asked = [line for line in log.read_text(errors="replace").splitlines() if "asked to open an address" in line] if log.exists() else []
        return f"welcome features: {done.stdout.strip() or done.stderr.strip()}\ndaemon open log: {asked[-1] if asked else 'no open_url was asked of the daemon'}\n"

    def journey_d_open_in_browser(self) -> None:
        """Observe only: what a tap on an artifact card's Open in browser does on Android (COI-3520)."""
        page = self.page
        assert page
        Path(self.args.seat_log + ".open").write_text("https://claude.ai/artifact/ci-observe")
        card = 'section[aria-label="A seat opened a page"] button'
        deadline = time.monotonic() + 30
        while not page.js(f"!!document.querySelector({json.dumps(card)})"):
            if time.monotonic() > deadline:
                raise Fail(f"no artifact card appeared. {self.open_facts()}page text: {page.text()[:300]!r}")
            time.sleep(0.5)
        self.shot("card-before-tap")
        before = self.focus()
        page.tap(f"()=>document.querySelector({json.dumps(card)})")
        time.sleep(4)
        resumed = [line.strip() for line in adb("shell", "dumpsys", "activity", "activities", check=False).splitlines() if "ResumedActivity" in line][:2]
        try:
            href = page.js("location.href")
        except (Fail, OSError) as err:
            href = f"page not reachable: {err}"
        report = f"{self.open_facts()}focus before: {before}\nfocus after: {self.focus()}\nresumed: {resumed}\npage url after: {href}\n"
        (self.out / "journey-d.txt").write_text(report)
        print("journey D (observation only):\n" + report)
        adb("shell", "am", "start", "-n", f"{APP}/.MainActivity")

    def recover(self) -> None:
        """Bring the app back after a failed step, best effort, so the journeys after it can run."""
        adb("shell", "am", "force-stop", APP, check=False)
        adb("shell", "am", "start", "-n", f"{APP}/.MainActivity", check=False)
        self.page = None
        self.attach_page()
        page = self.page
        assert page
        # The page may already be on a seat view with the nav collapsed, so try briefly.
        for finder in ("()=>document.querySelector('[id^=tab-host-]')", SEAT_ROW):
            try:
                page.tap(finder, wait=5)
            except Fail:
                print("recover: nothing to tap, carrying on with the page as it is")

    def journey_e_refusals(self) -> None:
        """The daemon's too_large and not_an_image refusals reach the person and nothing reaches the seat (COI-3526).

        The real daemon cannot say either to this app, so the relay answers them while the control file names one.
        """
        page = self.page
        assert page
        control = Path(self.args.refuse_file)
        typed_before = Path(self.args.seat_log).read_text(errors="replace")
        self.add_image_without_picker()
        page.wait_selector(CHIP)
        try:
            for reason, words in REFUSAL_WORDS.items():
                control.write_text(reason)
                page.tap(f"()=>document.querySelector({json.dumps(SEND)})")
                self.wait_words(rf"Not sent\..*{words}", 20, reason)
                if not page.js(f"!!document.querySelector({json.dumps(CHIP)})"):
                    raise Fail(f"{reason}: the picture was dropped, the person must keep it")
                self.shot(f"refused-{reason}")
        finally:
            control.unlink(missing_ok=True)
        if Path(self.args.seat_log).read_text(errors="replace") != typed_before:
            raise Fail("a refused upload still typed something into the seat")
        page.tap(f"()=>document.querySelector({json.dumps(CHIP)})")
        print("journey E: both refusals said, picture kept, seat untouched")

    def add_image_without_picker(self) -> None:
        """Hand the composer's file input the seeded PNG. The Photo Picker URI a refusal test would pick is unreadable (run 42896175645)."""
        page = self.page
        assert page
        data = base64.b64encode((self.out / PNG_NAME).read_bytes()).decode()
        page.js(
            "(()=>{const b=Uint8Array.from(atob(" + json.dumps(data) + "),c=>c.charCodeAt(0));"
            "const t=new DataTransfer();t.items.add(new File([b],'ci-refusal.png',{type:'image/png'}));"
            "const i=document.querySelector('form.composer input[type=file]');i.files=t.files;"
            "i.dispatchEvent(new Event('change',{bubbles:true}))})()"
        )

    def wait_words(self, pattern: str, wait: float, label: str) -> None:
        deadline = time.monotonic() + wait
        page = self.page
        assert page
        while time.monotonic() < deadline:
            if re.search(pattern, page.text(), re.IGNORECASE | re.DOTALL):
                return
            time.sleep(0.5)
        raise Fail(f"{label}: the page never matched {pattern!r}. page text: {page.text()[:400]!r}")

    def record_picker(self, label: str) -> None:
        """What Android holds for the app around a pick: grants, activity lifecycle, and related log lines."""
        grants = [line for line in adb_all("shell", "dumpsys", "activity", "permissions", timeout=60).splitlines() if "treehouse" in line or "picker" in line]
        events = [line for line in adb_all("logcat", "-b", "events", "-d", "-v", "time", timeout=60).splitlines() if "treehouse" in line and "wm_" in line]
        log = [line for line in adb_all("logcat", "-d", "-t", "1500", "-v", "time", timeout=60).splitlines() if re.search(r"chromium|FileChooser|Permission Denial|UriGrants|photopicker|NotReadable", line, re.I)]
        body = ["== uri grants", *grants[:60], "== activity events (wm_*)", *events[-40:], "== log", *log[-60:]]
        (self.out / f"picker-{label}.txt").write_text("\n".join(body) + "\n")

    def journey_picker(self, mode: str) -> None:
        """A real pick through the system picker, then Send: does the page read what it hands back (COI-3580)?"""
        page = self.page
        assert page
        before = Path(self.args.seat_log).read_text(errors="replace").count("\n")
        self.open_picker()
        self.pick_image(mode)
        page.wait_selector(CHIP)
        self.record_picker(f"{mode}-after-pick")
        page.tap(f"()=>document.querySelector({json.dumps(SEND)})")
        deadline = time.monotonic() + 20
        said = ""
        while time.monotonic() < deadline:
            found = re.search(r"Not sent\.[^\n]*", page.text())
            said = found.group(0) if found else ""
            if said or Path(self.args.seat_log).read_text(errors="replace").count("\n") > before:
                break
            time.sleep(0.5)
        self.record_picker(f"{mode}-after-send")
        if said:
            if page.js(f"!!document.querySelector({json.dumps(CHIP)})"):
                page.tap(f"()=>document.querySelector({json.dumps(CHIP)})")
            raise Fail(f"the page could not send the {mode} pick: {said!r}")
        if Path(self.args.seat_log).read_text(errors="replace").count("\n") <= before:
            raise Fail("nothing reached the seat and the page said nothing")
        print(f"journey {mode}: the picked image reached the seat")

    def seat_widget(self, count: int) -> None:
        done = subprocess.run([sys.executable, "-I", str(HERE / "aterm_android_seat.py"), "widget", self.args.socket, self.args.seat, self.args.seat_log, str(count)], capture_output=True, text=True, check=False)
        print(done.stdout + done.stderr, end="")
        if done.returncode != 0:
            raise Fail(f"the seat could not keep its widget: {done.stderr.strip()}")

    def home_shows(self, words: str, wait: float) -> None:
        """Wait for the launcher to draw words, which only a placed widget puts there."""
        deadline = time.monotonic() + wait
        while time.monotonic() < deadline:
            if f'text="{words}"' in self.ui_xml():
                return
            time.sleep(1)
        raise Fail(f"the home screen never showed {words!r}, ui.xml has what it did show")

    def widget_reaches_the_app(self) -> None:
        # Not UTC, so a widget worded away from the page shows whether it knows the zone.
        adb("shell", "cmd", "alarm", "set-timezone", ZONE)
        # The change can restart the page, so attach to whatever it is now.
        time.sleep(3)
        self.page = None
        self.attach_page()
        page = self.page
        assert page
        self.seat_widget(3)
        # Back goes up one level, from the open seat to the overview.
        for _ in range(3):
            if page.js("!!document.querySelector('section.widgets article')?.getClientRects().length"):
                break
            adb("shell", "input", "keyevent", "4")
            time.sleep(1)
        page.wait_text("CI pull requests")

    def widget_pins_to_home(self) -> None:
        page = self.page
        assert page
        page.js("document.querySelector('section.widgets').scrollIntoView()")
        page.tap(by_text("Add to home screen", "button"))
        # The launcher words its confirmation "Add", or starts it with that.
        if not self.tap_node(lambda n: n.get("class", "").endswith("Button") and n.get("text", "").lower().startswith("add"), 20):
            raise Fail("Android showed no confirmation, ui.xml has what it did show")
        time.sleep(2)
        adb("shell", "input", "keyevent", "3")
        self.home_shows("CI pull requests", 20)
        self.home_shows("2 of 3", 5)

    def widget_takes_new_data(self) -> None:
        """An observation: whether the app in the background still hands new data over."""
        self.seat_widget(7)
        try:
            self.home_shows("2 of 7", 30)
            print("journey W: the home screen took new data with the app in the background")
        except Fail:
            print("::warning::journey W: no new data with the app in the background, reopening it")
            adb("shell", "am", "start", "-n", f"{APP}/.MainActivity")
            time.sleep(5)
            adb("shell", "input", "keyevent", "3")
            self.home_shows("2 of 7", 20)

    def show_widget(self) -> None:
        """Go home and to the page holding the widget. Home on the home screen goes to page one."""
        adb("shell", "input", "keyevent", "3")
        for _ in range(4):
            time.sleep(2)
            if 'text="CI pull requests"' in self.ui_xml():
                return
            adb("shell", "input", "swipe", "900", "1100", "150", "1100", "250")
        raise Fail("no home screen page shows the widget, ui.xml has the last one")

    def widget_refreshes_with_app_closed(self) -> None:
        self.show_widget()
        # Kills the background process and keeps its jobs, which force-stop would not.
        adb("shell", "am", "kill", APP)
        time.sleep(2)
        if adb("shell", "pidof", APP, check=False).strip():
            raise Fail("the app is still running, so this would not show a closed refresh")
        self.page = None
        before = datetime.now(ZoneInfo(ZONE))
        self.seat_widget(11)
        after = datetime.now(ZoneInfo(ZONE))
        time.sleep(3)
        if 'text="2 of 11"' in self.ui_xml():
            raise Fail("the home screen changed before Refresh, so the app was not closed")
        if not self.tap_node(lambda n: n.get("text") == "Refresh", 10):
            raise Fail("no Refresh on the home widget, ui.xml has what there was")
        self.home_shows("2 of 11", 60)
        stamps = [f"as of {t:%b} {t.day} {t:%H:%M}" for t in (before, after)]
        if not any(f'text="{stamp}"' in self.ui_xml() for stamp in stamps):
            raise Fail(f"the refreshed widget does not say {stamps[0]!r}, so it lost the time zone")

    def widget_says_when_it_cannot_refresh(self) -> None:
        """The daemon is gone by now: the old number stays up and says it is old."""
        self.show_widget()
        if not self.tap_node(lambda n: n.get("text") == "Refresh", 10):
            raise Fail("no Refresh on the home widget, ui.xml has what there was")
        deadline = time.monotonic() + 60
        while "// not refreshed" not in self.ui_xml():
            if time.monotonic() > deadline:
                raise Fail("an unreachable daemon left the widget saying nothing about it")
            time.sleep(2)
        self.home_shows("2 of 11", 5)

    def nodes(self) -> list[ET.Element]:
        try:
            return list(ET.fromstring(self.ui_xml() or "<hierarchy/>").iter("node"))
        except ET.ParseError:
            return []

    def said(self, stage: str) -> None:
        """What the launcher shows at a stage, since its screens are not ours to know."""
        words = [n.get("text") or n.get("content-desc") for n in self.nodes()]
        print(f"picker {stage}: {[w for w in words if w][:40]}")
        ids = [(n.get("resource-id", "").split("/")[-1], n.get("bounds")) for n in self.nodes()]
        print(f"picker {stage} ids: {[i for i in ids if 'widget' in i[0] or 'preview' in i[0]][:20]}")

    def slots(self) -> int:
        return adb("shell", "dumpsys", "appwidget").count("homewidgets.HomeWidgetProvider}")

    def preview_centre(self) -> tuple[int, int]:
        """Where the widget's preview is: by the launcher's id, else above its lowest name."""
        boxes = [(n, list(map(int, re.findall(r"\d+", n.get("bounds", ""))))) for n in self.nodes()]
        for n, (x0, y0, x1, y1) in boxes:
            if n.get("resource-id", "").endswith(("widget_preview", "widget_preview_container")) and x1 > x0 and y1 > y0:
                return (x0 + x1) // 2, (y0 + y1) // 2
        named = [box for n, box in boxes if n.get("text") == "Treehouse widget"]
        if not named:
            raise Fail("the opened row shows no preview")
        x0, y0, x1, _ = max(named, key=lambda box: box[1])
        return (x0 + x1) // 2, y0 - 150

    def widget_from_the_system_picker(self) -> None:
        """Touch and hold the home screen, Widgets, drag ours out, choose a saved copy."""
        adb("shell", "input", "keyevent", "3")
        adb("shell", "input", "keyevent", "3")
        time.sleep(2)
        before = self.slots()
        adb("shell", "input", "swipe", "540", "1300", "540", "1300", "1500")
        if not self.tap_node(lambda n: n.get("text") == "Widgets", 10):
            self.said("menu")
            raise Fail("touch and hold offered no Widgets")
        time.sleep(2)
        if self.tap_node(lambda n: n.get("class", "").endswith("EditText") or n.get("text", "").startswith("Search"), 10):
            adb("shell", "input", "text", "Treehouse")
            time.sleep(2)
        # Back hides the keyboard, which would cover the preview.
        adb("shell", "input", "keyevent", "4")
        time.sleep(1)
        self.said("search")
        # The found row is closed. A tap on its subtitle opens the preview.
        if not self.tap_node(lambda n: n.get("text") == "Treehouse widget", 10):
            self.said("list")
            raise Fail("the picker does not list the Treehouse widget")
        time.sleep(3)
        self.shot("picker-lists-treehouse")
        self.said("expanded")
        x, y = self.preview_centre()
        adb("shell", "input", "tap", str(x), str(y))
        time.sleep(2)
        # Newer launchers answer a tap with an Add button, older ones only take a drag.
        if not self.tap_node(lambda n: n.get("text") == "Add", 5):
            adb("shell", "input", "draganddrop", str(x), str(y), "540", "1300", "2500")
        if not self.tap_node(lambda n: n.get("text") == "CI pull requests" and n.get("resource-id", "").endswith("text1"), 20):
            self.said("after drop")
            raise Fail("dropping the widget opened no list of saved copies")
        time.sleep(3)
        if self.slots() <= before:
            raise Fail("choosing a copy added no widget")

    def journey_c_daemon_down(self) -> None:
        """Evidence only: the failure copy is the client's to specify (COI-3485)."""
        page = self.page
        assert page
        self.add_image_without_picker()
        page.wait_selector(CHIP)
        subprocess.run(["pkill", "-f", f"(aterm|treehouse) daemon --socket {self.args.socket}"], check=False)
        time.sleep(1)
        page.tap(f"()=>document.querySelector({json.dumps(SEND)})")
        time.sleep(3)
        (self.out / "journey-c-page.txt").write_text(page.text())
        if not page.js(f"!!document.querySelector({json.dumps(CHIP)})"):
            raise Fail("the image chip is gone after a failed send, the draft was not kept")
        words = os.environ.get("ATERM_JOURNEY_C_WORDS")
        if words and not re.search(words, page.text(), re.IGNORECASE):
            raise Fail(f"the page did not say {words!r}")
        print("journey C: chip kept; failure words " + ("asserted" if words else "captured in journey-c-page.txt, not asserted"))

    def run(self) -> None:
        self.step("install-and-launch", self.install_and_launch)
        self.step("attach-devtools", self.attach_page)
        self.step("add-host-and-open-seat", self.add_host_and_open_seat)
        self.step("tap-add-image-picker-opens", self.open_picker)
        self.step("dismiss-the-picker", self.dismiss_picker)
        self.step("add-the-seeded-png", self.add_image_without_picker)
        self.step("chip-then-send", self.chip_then_send)
        self.step("daemon-received-the-bytes", self.daemon_got_the_bytes)
        print("journey A: passed")
        if self.share_target_present():
            try:
                self.step("share-target-registered", self.share_target_is_registered)
                self.step("seed-share-images", lambda: (self.seed("ci-share-cold.png", 90), self.seed("ci-share-warm.png", 150)))
                self.step("share-cold-start", lambda: self.share("ci-share-cold.png", cold=True))
                self.step("share-warm-app-open", lambda: self.share("ci-share-warm.png", cold=False))
                print("journey B: passed")
            except SystemExit:
                if os.environ.get("ATERM_JOURNEY_B") != "optional":
                    raise
                print("::warning::journey B failed and is optional (COI-3485), see its FAILED screenshot")
                self.recover()
        try:
            self.step("journey-d-open-in-browser", self.journey_d_open_in_browser)
        except SystemExit:
            # An observation: what it saw is the result, so a failure is a warning.
            print("::warning::journey D saw no artifact card (COI-3520), see its FAILED screenshot")
            self.recover()
        self.step("journey-e-refusals", self.journey_e_refusals)
        for mode in ("thumb", "browse"):
            try:
                self.step(f"journey-picker-{mode}", lambda: self.journey_picker(mode))
            except SystemExit:
                # COI-3580's evidence is in picker-<mode>-*.txt, so this only warns.
                print(f"::warning::journey picker {mode} failed, see picker-{mode}-*.txt (COI-3580)")
                self.recover()
        try:
            self.step("widget-reaches-the-app", self.widget_reaches_the_app)
            self.step("widget-pins-to-home", self.widget_pins_to_home)
            self.step("widget-takes-new-data", self.widget_takes_new_data)
            self.step("widget-refreshes-closed", self.widget_refreshes_with_app_closed)
            print("journey W: passed")
        except SystemExit:
            # Only warns: the launcher's dialog is new ground. Screenshots are kept.
            print("::warning::journey W failed, see its FAILED screenshot (COI-4940)")
        self.recover()
        self.step("journey-c-daemon-down", self.journey_c_daemon_down)
        try:
            self.step("widget-cannot-refresh", self.widget_says_when_it_cannot_refresh)
        except SystemExit:
            print("::warning::journey W could not show the unreachable state (COI-4940)")
        try:
            self.step("widget-from-picker", self.widget_from_the_system_picker)
            print("journey W picker: passed")
        except SystemExit:
            print("::warning::journey W picker failed, see its FAILED screenshot (COI-4940)")
        self.evidence()


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("apk", "out", "socket", "seat", "seat-log", "refuse-file"):
        parser.add_argument(f"--{name}", required=True)
    Journey(parser.parse_args()).run()
    return 0


if __name__ == "__main__":
    sys.exit(main())
