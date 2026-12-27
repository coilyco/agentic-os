"""The few ComfyUI HTTP calls behind the tools this server adds or replaces."""

from __future__ import annotations

import base64
import io
import json
import re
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
UPLOAD_NAME = re.compile(r"[A-Za-z0-9][A-Za-z0-9_.-]{0,99}\.(?i:png|jpg|jpeg|webp)")
# Base64 of this fits the MCP SDK's 4 MiB request body. Past that a call is a bare 413.
MAX_UPLOAD_BYTES = 3_000_000
MAX_UPLOAD_PIXELS = 40_000_000


class ComfyError(RuntimeError):
    pass


@dataclass(frozen=True)
class Comfy:
    base: str
    poll: float = 1.0

    def _open(
        self,
        path: str,
        body: dict | bytes | None = None,
        timeout: float = 60,
        content_type: str = "application/json",
    ) -> bytes:
        data = json.dumps(body).encode() if isinstance(body, dict) else body
        headers = {"Content-Type": content_type} if data else {}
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

    def system_stats(self) -> dict:
        return json.loads(self._open("/system_stats"))

    def input_images(self) -> list[str]:
        """The image names LoadImage accepts, which is ComfyUI's input directory."""
        spec = json.loads(self._open("/object_info/LoadImage"))["LoadImage"]["input"]["required"]
        first, *rest = spec["image"]
        return first if isinstance(first, list) else rest[0].get("options", [])

    def upload(self, name: str, data: bytes, overwrite: bool) -> str:
        """Put data in ComfyUI's input directory, and return the name it was stored under.

        name goes into a header unescaped, so the caller has to have checked it.
        """
        boundary = uuid.uuid4().hex
        parts = [
            f'--{boundary}\r\nContent-Disposition: form-data; name="{field}"\r\n\r\n{value}\r\n'
            for field, value in (("type", "input"), ("overwrite", str(overwrite).lower()))
        ]
        parts.append(
            f'--{boundary}\r\nContent-Disposition: form-data; name="image"; filename="{name}"\r\n'
            "Content-Type: application/octet-stream\r\n\r\n"
        )
        body = "".join(parts).encode() + data + f"\r\n--{boundary}--\r\n".encode()
        kind = f"multipart/form-data; boundary={boundary}"
        return json.loads(self._open("/upload/image", body, content_type=kind))["name"]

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


def decode_picture(name: str, encoded: str) -> tuple[bytes, int, int]:
    """encoded as image bytes that match name's extension, with their width and height.

    No refusal quotes the payload, since a refusal can reach logs and it may be a photo.
    """
    if not UPLOAD_NAME.fullmatch(name):
        raise ComfyError(
            "filename is letters, digits, '_', '-' or '.', starts with a letter or digit, "
            "and ends in .png, .jpg, .jpeg or .webp"
        )
    if encoded.startswith("data:"):
        encoded = encoded.partition(",")[2]
    encoded = "".join(encoded.split())
    if len(encoded) > MAX_UPLOAD_BYTES * 4 // 3 + 4:
        raise ComfyError(f"the image is over {MAX_UPLOAD_BYTES} bytes. Send a smaller copy")
    try:
        data = base64.b64decode(encoded, validate=True)
    except ValueError:
        raise ComfyError("image_base64 is not valid base64") from None
    wanted = {"png": "PNG", "webp": "WEBP"}.get(name.rsplit(".", 1)[1].lower(), "JPEG")
    try:
        with Picture.open(io.BytesIO(data)) as picture:
            found, (width, height) = picture.format, picture.size
            if width * height > MAX_UPLOAD_PIXELS:
                raise ComfyError(f"the image is over {MAX_UPLOAD_PIXELS} pixels")
            # A full decode, so a cut-off payload is refused here and not in a later run.
            picture.load()
    except ComfyError:
        raise
    except Exception:
        raise ComfyError("image_base64 does not decode to a whole image") from None
    if found != wanted:
        raise ComfyError(f"{name!r} says {wanted} and the bytes are {found}")
    return data, width, height


def _node(kind: str, **inputs: object) -> dict:
    return {"class_type": kind, "inputs": inputs}


def face_graph(
    face_image: str,
    prompt: str,
    lora: str,
    lora_strength: float,
    face_weight: float,
    width: int,
    height: int,
    steps: int,
    seed: int,
) -> dict:
    """FLUX.1-dev with PuLID-Flux holding the face of face_image, and an optional LoRA."""
    graph = {
        "unet": _node("UNETLoader", unet_name="flux1-dev.safetensors", weight_dtype="fp8_e4m3fn"),
        "clip": _node(
            "DualCLIPLoader",
            clip_name1="clip_l.safetensors",
            clip_name2="t5xxl_fp16.safetensors",
            type="flux",
        ),
        "vae": _node("VAELoader", vae_name="ae.safetensors"),
    }
    model, clip = ["unet", 0], ["clip", 0]
    if lora:
        graph["lora"] = _node(
            "LoraLoader",
            model=model,
            clip=clip,
            lora_name=lora,
            strength_model=lora_strength,
            strength_clip=lora_strength,
        )
        model, clip = ["lora", 0], ["lora", 1]
    graph |= {
        "pulid": _node("PulidFluxModelLoader", pulid_file="pulid_flux_v0.9.1.safetensors"),
        "eva": _node("PulidFluxEvaClipLoader"),
        "faces": _node("PulidFluxInsightFaceLoader", provider="CPU"),
        "reference": _node("LoadImage", image=face_image),
        "identity": _node(
            "ApplyPulidFlux",
            model=model,
            pulid_flux=["pulid", 0],
            eva_clip=["eva", 0],
            face_analysis=["faces", 0],
            image=["reference", 0],
            weight=face_weight,
            start_at=0.0,
            end_at=1.0,
        ),
        "positive": _node("CLIPTextEncode", text=prompt, clip=clip),
        "negative": _node("CLIPTextEncode", text="", clip=clip),
        "guided": _node("FluxGuidance", conditioning=["positive", 0], guidance=3.5),
        "latent": _node("EmptySD3LatentImage", width=width, height=height, batch_size=1),
        "sample": _node(
            "KSampler",
            model=["identity", 0],
            positive=["guided", 0],
            negative=["negative", 0],
            latent_image=["latent", 0],
            seed=seed,
            steps=steps,
            cfg=1.0,
            sampler_name="euler",
            scheduler="simple",
            denoise=1.0,
        ),
        "decode": _node("VAEDecode", samples=["sample", 0], vae=["vae", 0]),
        "save": _node("SaveImage", images=["decode", 0], filename_prefix="mcp-face"),
    }
    return graph


def text2img_graph(
    checkpoint: str, prompt: str, negative: str, width: int, height: int, steps: int, seed: int
) -> dict:
    """A CheckpointLoaderSimple text-to-image graph, the shape SDXL checkpoints load."""
    node = _node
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
