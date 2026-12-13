"""The few ComfyUI HTTP calls behind the two tools that return pictures."""

from __future__ import annotations

import io
import json
import time
import urllib.error
import urllib.parse
import urllib.request
import uuid
from dataclasses import dataclass

from PIL import Image as Picture

# The whole reply stays under the 1 MB an MCP client may cap a tool result at.
REPLY_IMAGE_BYTES = 700_000
MAX_IMAGES = 4
PICTURES = (".png", ".jpg", ".jpeg", ".webp")


class ComfyError(RuntimeError):
    pass


@dataclass(frozen=True)
class Comfy:
    base: str
    poll: float = 1.0

    def _open(self, path: str, body: dict | None = None, timeout: float = 60) -> bytes:
        data = None if body is None else json.dumps(body).encode()
        headers = {"Content-Type": "application/json"} if data else {}
        request = urllib.request.Request(self.base + path, data=data, headers=headers)
        try:
            with urllib.request.urlopen(request, timeout=timeout) as response:
                return response.read()
        except urllib.error.HTTPError as refused:
            detail = refused.read(2000).decode(errors="replace")
            raise ComfyError(f"ComfyUI answered {refused.code}: {detail}") from refused
        except OSError as down:
            raise ComfyError(f"ComfyUI did not answer. Its host may be off: {down}") from down

    def checkpoints(self) -> list[str]:
        return json.loads(self._open("/models/checkpoints"))

    def submit(self, graph: dict) -> str:
        reply = json.loads(self._open("/prompt", {"prompt": graph, "client_id": uuid.uuid4().hex}))
        return reply["prompt_id"]

    def history(self, prompt_id: str) -> dict | None:
        """The finished record of prompt_id, or None while it is queued, running or unknown."""
        try:
            known = str(uuid.UUID(prompt_id))
        except ValueError as bad:
            raise ComfyError(f"badly formed prompt_id {prompt_id!r}") from bad
        return json.loads(self._open(f"/history/{known}")).get(known)

    def queued(self, prompt_id: str) -> bool:
        """Whether prompt_id is running or waiting its turn."""
        queue = json.loads(self._open("/queue"))
        entries = queue.get("queue_running", []) + queue.get("queue_pending", [])
        return any(entry[1] == prompt_id for entry in entries)

    def wait(self, prompt_id: str, timeout: float) -> dict | None:
        """The finished record, or None if it is still going after timeout seconds."""
        deadline = time.monotonic() + timeout
        while time.monotonic() < deadline:
            if record := self.history(prompt_id):
                status = record.get("status", {})
                if status.get("status_str") == "error":
                    raise ComfyError(f"the run failed: {json.dumps(status.get('messages'))[:2000]}")
                return record
            time.sleep(self.poll)
        return None

    def view(self, file: dict) -> bytes:
        query = {key: file.get(key, "") for key in ("filename", "subfolder", "type")}
        return self._open("/view?" + urllib.parse.urlencode(query))


def text2img_graph(
    checkpoint: str, prompt: str, negative: str, width: int, height: int, steps: int, seed: int
) -> dict:
    """A CheckpointLoaderSimple text-to-image graph, the shape SDXL checkpoints load."""

    def node(kind: str, **inputs: object) -> dict:
        return {"class_type": kind, "inputs": inputs}

    return {
        "load": node("CheckpointLoaderSimple", ckpt_name=checkpoint),
        "positive": node("CLIPTextEncode", text=prompt, clip=["load", 1]),
        "negative": node("CLIPTextEncode", text=negative, clip=["load", 1]),
        "latent": node("EmptyLatentImage", width=width, height=height, batch_size=1),
        "sample": node(
            "KSampler",
            model=["load", 0],
            positive=["positive", 0],
            negative=["negative", 0],
            latent_image=["latent", 0],
            seed=seed,
            steps=steps,
            cfg=6.0,
            sampler_name="dpmpp_2m",
            scheduler="karras",
            denoise=1.0,
        ),
        "decode": node("VAEDecode", samples=["sample", 0], vae=["load", 2]),
        "save": node("SaveImage", images=["decode", 0], filename_prefix="mcp"),
    }


def output_files(record: dict) -> list[dict]:
    """Every file a finished run saved, of any kind (images, video, meshes)."""
    found = []
    for node in record.get("outputs", {}).values():
        for value in node.values():
            if isinstance(value, list):
                found.extend(v for v in value if isinstance(v, dict) and "filename" in v)
    return found


def as_jpeg(data: bytes, budget: int) -> bytes:
    """data as a JPEG of at most budget bytes, lowering quality and then size."""
    picture = Picture.open(io.BytesIO(data)).convert("RGB")
    quality = 90
    while True:
        out = io.BytesIO()
        picture.save(out, "JPEG", quality=quality)
        if out.tell() <= budget or min(picture.size) <= 256:
            return out.getvalue()
        if quality > 70:
            quality -= 10
        else:
            picture = picture.resize((picture.width * 3 // 4, picture.height * 3 // 4))
