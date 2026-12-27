"""The two replaced tools against a fake ComfyUI, and the loopback forwarder."""

import base64
import io
import json
import socket
import threading
import urllib.request
from email.parser import BytesParser
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

import anyio
import pytest
from PIL import Image as Picture

from comfyui_mcp import comfy, server
from comfyui_mcp.forward import Forwarder


def _png(width: int, height: int) -> bytes:
    # Noise, so it does not compress and the size cap has work to do.
    out = io.BytesIO()
    Picture.effect_noise((width, height), 100).convert("RGB").save(out, "PNG")
    return out.getvalue()


class FakeComfy(BaseHTTPRequestHandler):
    png = _png(1536, 1536)
    finished = True
    submitted: list[dict] = []
    inputs = ["face.png"]
    loaded: dict[str, int] = {}

    def log_message(self, *args):
        pass

    def _send(self, body: bytes, kind: str = "application/json"):
        self.send_response(200)
        self.send_header("Content-Type", kind)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        if self.path == "/object_info/LoadImage":
            spec = {"image": [self.inputs, {"image_upload": True}]}
            self._send(json.dumps({"LoadImage": {"input": {"required": spec}}}).encode())
        elif self.path == "/api/ps":
            models = [{"name": n, "size_vram": v} for n, v in self.loaded.items()]
            self._send(json.dumps({"models": models}).encode())
        elif self.path == "/system_stats":
            device = {"vram_total": 24e9, "vram_free": 8e9, "torch_vram_total": 2e9}
            self._send(json.dumps({"devices": [device]}).encode())
        elif self.path == "/models/checkpoints":
            self._send(json.dumps(["base.safetensors"]).encode())
        elif self.path.startswith("/history/"):
            prompt_id = self.path.rsplit("/", 1)[1]
            record = {
                "status": {"status_str": "success"},
                "outputs": {"save": {"images": [{"filename": "a.png", "type": "output"}]}},
            }
            self._send(json.dumps({prompt_id: record} if self.finished else {}).encode())
        elif self.path == "/queue":
            running = [] if self.finished else [[0, "11111111-2222-3333-4444-555555555555"]]
            self._send(json.dumps({"queue_running": running, "queue_pending": []}).encode())
        elif self.path.startswith("/view?"):
            self._send(self.png, "image/png")
        else:
            self.send_error(404)

    def do_POST(self):
        raw = self.rfile.read(int(self.headers["Content-Length"]))
        if self.path == "/upload/image":
            header = f"Content-Type: {self.headers['Content-Type']}\r\n\r\n".encode()
            form = {
                part.get_param("name", header="content-disposition"): part
                for part in BytesParser().parsebytes(header + raw).get_payload()
            }
            type(self).uploaded = {
                name: part.get_payload(decode=True) for name, part in form.items()
            } | {"filename": form["image"].get_filename()}
            self._send(json.dumps({"name": form["image"].get_filename()}).encode())
            return
        body = json.loads(raw)
        type(self).submitted.append(body["prompt"])
        self._send(json.dumps({"prompt_id": "11111111-2222-3333-4444-555555555555"}).encode())


@pytest.fixture(scope="module")
def fake():
    httpd = ThreadingHTTPServer(("127.0.0.1", 0), FakeComfy)
    threading.Thread(target=httpd.serve_forever, daemon=True).start()
    yield httpd.server_address[1]
    httpd.shutdown()


@pytest.fixture
def mcp(fake):
    return server.build(comfy.Comfy(f"http://127.0.0.1:{fake}", poll=0.01))


def call(mcp, name, **arguments):
    result = anyio.run(mcp.call_tool, name, arguments)
    return getattr(result, "content", result)


def test_generate_returns_the_picture_under_the_reply_cap(mcp):
    FakeComfy.finished = True
    content = call(mcp, "generate_image", prompt="a lighthouse", seed=7)
    images = [part for part in content if part.type == "image"]
    assert [image.mime_type for image in images] == ["image/jpeg"]
    assert len(base64.b64decode(images[0].data)) <= comfy.REPLY_IMAGE_BYTES
    graph = FakeComfy.submitted[-1]
    assert graph["load"]["inputs"]["ckpt_name"] == "base.safetensors"
    assert graph["sample"]["inputs"]["seed"] == 7


def test_a_run_that_outlasts_the_call_hands_back_its_prompt_id(mcp, monkeypatch):
    FakeComfy.finished = False
    monkeypatch.setattr(server, "WAIT_SECONDS", 0.05)
    content = call(mcp, "generate_image", prompt="slow")
    assert [part.type for part in content] == ["text"]
    assert "11111111-2222-3333-4444-555555555555" in content[0].text
    assert "fetch_outputs" in content[0].text


def test_fetching_an_unfinished_run_says_it_is_still_running(mcp, monkeypatch):
    FakeComfy.finished = False
    monkeypatch.setattr(server, "WAIT_SECONDS", 0.05)
    content = call(mcp, "fetch_outputs", prompt_id="11111111-2222-3333-4444-555555555555")
    assert [part.type for part in content] == ["text"]
    assert "still running" in content[0].text
    with pytest.raises(Exception, match="no run is known"):
        call(mcp, "fetch_outputs", prompt_id="99999999-2222-3333-4444-555555555555")


def test_a_face_run_wires_the_reference_and_the_lora_through_pulid(mcp):
    FakeComfy.finished = True
    content = call(
        mcp, "generate_with_face", prompt="a poster", face_image="face.png", lora="s.safetensors"
    )
    assert [part.type for part in content] == ["text", "image"]
    graph = FakeComfy.submitted[-1]
    assert graph["reference"]["inputs"]["image"] == "face.png"
    assert graph["identity"]["inputs"]["model"] == ["lora", 0]
    assert graph["sample"]["inputs"]["model"] == ["identity", 0]
    call(mcp, "generate_with_face", prompt="plain", face_image="face.png")
    graph = FakeComfy.submitted[-1]
    assert "lora" not in graph and graph["identity"]["inputs"]["model"] == ["unet", 0]


def test_an_upload_lands_byte_for_byte_in_the_input_directory(mcp):
    photo = _png(64, 48)
    sent = "data:image/png;base64," + base64.encodebytes(photo).decode()
    content = call(mcp, "upload_image", filename="ref_1.png", image_base64=sent)
    assert json.loads(content[0].text) == {
        "name": "ref_1.png",
        "bytes": len(photo),
        "width": 64,
        "height": 48,
    }
    assert FakeComfy.uploaded == {
        "type": b"input",
        "overwrite": b"false",
        "image": photo,
        "filename": "ref_1.png",
    }
    call(mcp, "upload_image", filename="face.png", image_base64=sent, overwrite=True)
    assert FakeComfy.uploaded["overwrite"] == b"true"


GOOD = base64.b64encode(_png(32, 32)).decode()


@pytest.mark.parametrize(
    "filename, payload, said",
    [
        ("../escape.png", GOOD, "starts with a letter or digit"),
        ('a".png', GOOD, "starts with a letter or digit"),
        ("ref.gif", GOOD, "starts with a letter or digit"),
        ("ref.jpg", GOOD, "says JPEG and the bytes are PNG"),
        ("ref.png", "not base64!", "not valid base64"),
        ("ref.png", GOOD[:80], "does not decode to a whole image"),
        ("face.png", GOOD, "already there"),
    ],
)
def test_a_bad_upload_is_refused_and_never_sent(mcp, filename, payload, said):
    FakeComfy.uploaded = None
    with pytest.raises(Exception, match=said) as refused:
        call(mcp, "upload_image", filename=filename, image_base64=payload)
    assert payload[:40] not in str(refused.value)
    assert FakeComfy.uploaded is None


def test_an_oversized_upload_is_refused_before_it_is_decoded(mcp, monkeypatch):
    monkeypatch.setattr(comfy, "MAX_UPLOAD_BYTES", 16)
    with pytest.raises(Exception, match="over 16 bytes"):
        call(mcp, "upload_image", filename="ref.png", image_base64=GOOD)


def test_gpu_status_reads_the_card_and_ollama_and_unloads_nothing(fake):
    FakeComfy.loaded, FakeComfy.submitted = {"chat:9b": 6_500_000_000}, []
    base = f"http://127.0.0.1:{fake}"
    said = json.loads(call(server.build(comfy.Comfy(base), ollama_url=base), "gpu_status")[0].text)
    assert (said["vram_total_gb"], said["vram_free_gb"]) == (24, 8)
    assert said["ollama_models_gb"] == {"chat:9b": 6.5}
    assert FakeComfy.submitted == [] and FakeComfy.loaded == {"chat:9b": 6_500_000_000}


def test_a_slow_face_run_says_what_the_card_had_even_with_ollama_silent(fake, monkeypatch):
    FakeComfy.finished = False
    monkeypatch.setattr(server, "WAIT_SECONDS", 0.05)
    base = f"http://127.0.0.1:{fake}"
    mcp = server.build(comfy.Comfy(base, poll=0.01), ollama_url="http://127.0.0.1:9")
    content = call(mcp, "generate_with_face", prompt="p", face_image="face.png")
    said = json.loads(content[0].text)["gpu_before_run"]
    assert said["vram_free_gb"] == 8 and said["ollama_models_gb"] == "did not answer"


@pytest.mark.parametrize(
    "name, arguments, said",
    [
        ("generate_image", {"prompt": "x", "checkpoint": "nope"}, "Installed: base.safetensors"),
        ("generate_image", {"prompt": "x", "width": 4096}, "multiples of 8"),
        ("fetch_outputs", {"prompt_id": "../../queue"}, "badly formed"),
        ("generate_with_face", {"prompt": "x", "face_image": "no.png"}, "Present: face.png"),
    ],
)
def test_a_refusal_says_why(mcp, name, arguments, said):
    with pytest.raises(Exception, match=said):
        call(mcp, name, **arguments)


def test_the_forwarder_carries_a_request_to_the_other_host(fake):
    with socket.socket() as probe:
        probe.bind(("127.0.0.1", 0))
        port = probe.getsockname()[1]
    forwarder = Forwarder(port, ("127.0.0.1", fake))
    forwarder.start()
    try:
        with urllib.request.urlopen(f"http://127.0.0.1:{port}/models/checkpoints") as reply:
            assert json.loads(reply.read()) == ["base.safetensors"]
    finally:
        forwarder.shutdown()
        forwarder.server_close()
