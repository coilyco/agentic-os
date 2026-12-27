"""COI-4764 watcher. One subscription to the ser8 treehouse daemon's sessions channel,
the push channel Kai's client uses, logs every held-prompt entry and exit for local seats
and every ask card and notify frame. A second connection reads linked hosts' seats with a
mesh list every MESH_EVERY s. Read-only: subscribe, list, status. Nothing is typed."""

import json
import socket
import sys
import time
import datetime
import threading

HELD = {"choice", "permission", "mcp_menu", "resume_picker", "login", "update_prompt"}
END, MESH_EVERY, path = float(sys.argv[1]), float(sys.argv[2]), sys.argv[3]
out = open(path, "a", buffering=1)
lock = threading.Lock()


def now():
    return datetime.datetime.now(datetime.timezone.utc).isoformat(timespec="seconds")


def log(**o):
    with lock:
        out.write(json.dumps({"t": now(), **o}) + "\n")


def conn(timeout):
    s = socket.socket(socket.AF_UNIX)
    s.settimeout(timeout)
    s.connect("/tmp/aterm-1000/daemon.sock")
    f = s.makefile("rw")
    f.write(json.dumps({"type": "hello", "format": "aterm.daemon.v1"}) + "\n")
    f.flush()
    f.readline()
    return s, f


def status(f, target, rid):
    f.write(
        json.dumps({"type": "status", "id": rid, "target": target, "lines": 14}) + "\n"
    )
    f.flush()
    while True:
        r = json.loads(f.readline())
        if r.get("id") == rid:
            return r.get("status") or r


def excerpt(st):
    return {
        "tui": st.get("tui"),
        "prompt": st.get("prompt"),
        "screen_tail": [ln.strip() for ln in (st.get("screen") or []) if ln.strip()][-8:],
    }


def local():
    open_ = {}
    seen = {}
    while time.time() < END:
        try:
            s, f = conn(60)
            f.write(
                json.dumps({"type": "subscribe", "id": "sub", "channel": "sessions"})
                + "\n"
            )
            f.flush()
            log(ev="subscribed")
            while time.time() < END:
                try:
                    line = f.readline()
                except socket.timeout:
                    continue
                if not line:
                    raise EOFError("daemon closed")
                m = json.loads(line)
                ty = m.get("type")
                if ty == "sessions":
                    views = m.get("sessions") or []
                    for v in views:
                        seen[v["name"]] = v
                    live = (
                        {v["name"] for v in views} if not m.get("delta") else set(seen)
                    )
                    held = {
                        n
                        for n in live
                        if seen.get(n, {}).get("state") == "prompt"
                        or seen.get(n, {}).get("tui") in HELD
                    }
                    for n in held - open_.keys():
                        v = seen[n]
                        open_[n] = now()
                        log(
                            ev="enter",
                            host="ser8",
                            seat=n,
                            role=v.get("role"),
                            state=v.get("state"),
                            tui=v.get("tui"),
                            mode=(v.get("harness") or {}).get("mode"),
                            origin=v.get("origin"),
                        )
                    for n in open_.keys() - held:
                        log(
                            ev="exit",
                            host="ser8",
                            seat=n,
                            since=open_.pop(n),
                            gone=n not in live,
                        )
                    if m.get("id") == "sub":
                        log(ev="roster", host="ser8", live=len(live), held=len(held))
                elif ty == "ask":
                    a = m.get("ask") or {}
                    log(
                        ev="ask",
                        id=a.get("id"),
                        session=a.get("session"),
                        frm=a.get("from"),
                        relay=a.get("relay"),
                        card_seat=a.get("card_seat"),
                        asked=a.get("asked"),
                        header=a.get("header"),
                        n_options=len(a.get("options") or []),
                        position=a.get("position"),
                        total=a.get("total"),
                    )
                elif ty in ("asked", "ask_answered", "withdraw_ask", "ask_done"):
                    log(ev=ty, raw=json.dumps(m)[:400])
                elif ty == "notify":
                    n = m.get("notify") or {}
                    log(
                        ev="notify",
                        session=n.get("session"),
                        role=n.get("role"),
                        title=n.get("title"),
                        page=n.get("page"),
                    )
                elif ty not in (
                    "output",
                    "pins",
                    "notes",
                    "page_dismissals",
                    "widget",
                    "widgets",
                    "terminals",
                ):
                    log(ev="other", type=ty)
        except Exception as e:
            log(ev="error", where="local", err=repr(e)[:300])
            time.sleep(10)


def mesh():
    open_ = {}
    n = 0
    while time.time() < END:
        t0 = time.time()
        n += 1
        try:
            s, f = conn(120)
            f.write(json.dumps({"type": "list", "id": f"m{n}", "mesh": True}) + "\n")
            f.flush()
            while True:
                r = json.loads(f.readline())
                if r.get("id") == f"m{n}":
                    break
            remote = r.get("remote") or []
            held = {}
            for x in remote:
                k = x.get("to") or f"{x['name']}@{x.get('host')}"
                if x.get("state") == "prompt":
                    held[k] = x
            for k in held.keys() - open_.keys():
                st = status(f, k, f"s{n}")
                open_[k] = now()
                log(
                    ev="enter",
                    host=held[k].get("host"),
                    seat=k,
                    role=held[k].get("role"),
                    state="prompt",
                    **excerpt(st),
                )
            for k in open_.keys() - held.keys():
                log(ev="exit", host=k.split("@")[-1], seat=k, since=open_.pop(k))
            log(
                ev="mesh_tick",
                local=len(r.get("sessions") or []),
                remote=len(remote),
                remote_held=len(held),
                took=round(time.time() - t0, 1),
            )
            s.close()
        except Exception as e:
            log(ev="error", where="mesh", err=repr(e)[:300])
        time.sleep(max(5, MESH_EVERY - (time.time() - t0)))


threading.Thread(target=mesh, daemon=True).start()
local()
log(ev="end")
