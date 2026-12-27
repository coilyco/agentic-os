"""Serve comfy-mcp over streamable HTTP against a ComfyUI on another host.

Its generate_image and fetch_outputs answer with file paths on this server, which a
remote client cannot open, so both are replaced with ones that return the picture.
See docs/web-mcp.md.
"""

from __future__ import annotations

import contextlib
import os
import secrets
import time
from functools import partial

import anyio
from mcp.server.mcpserver.exceptions import ToolError
from mcp.server.mcpserver.utilities.types import Image

from comfyui_mcp import comfy as api
from comfyui_mcp import gpu
from comfyui_mcp.forward import Forwarder

FORWARD_PORT = 8188
# Under the 60s a proxy such as mcp-beaver gives one call. A longer run is fetched later.
WAIT_SECONDS = 45.0


def picture_reply(client: api.Comfy, record: dict, details: dict) -> list:
    """details, then every saved picture of a finished run as inline JPEG."""
    files = api.output_files(record)
    pictures = [f for f in files if f["filename"].lower().endswith(api.PICTURES)]
    shown = pictures[: api.MAX_IMAGES]
    images = [
        Image(data=api.as_jpeg(client.view(f), api.REPLY_IMAGE_BYTES // len(shown)), format="jpeg")
        for f in shown
    ]
    names = [f["filename"] for f in files]
    return [{**details, "files": names, "images_shown": len(images)}, *images]


async def _call(run):
    """run off the event loop, with a ComfyUI refusal reaching the caller in words."""
    try:
        return await anyio.to_thread.run_sync(run)
    except api.ComfyError as refused:
        # The SDK hides any other exception's text behind "Error executing tool".
        raise ToolError(str(refused)) from refused


def _still_running(details: dict) -> list:
    return [{**details, "status": "still running. Call fetch_outputs with this prompt_id shortly."}]


def _check_size(width: int, height: int, steps: int) -> None:
    if not (256 <= width <= 2048 and 256 <= height <= 2048 and width % 8 == height % 8 == 0):
        raise api.ComfyError("width and height are multiples of 8 from 256 to 2048")
    if not 1 <= steps <= 60:
        raise api.ComfyError("steps runs from 1 to 60")


def build(client: api.Comfy, default_checkpoint: str = "", ollama_url: str = ""):
    """comfy-mcp's server with two picture tools replaced, and face, upload and GPU tools."""
    from comfy_mcp import server as upstream

    async def generate_image(
        prompt: str,
        negative_prompt: str = "",
        checkpoint: str = "",
        width: int = 1024,
        height: int = 1024,
        steps: int = 28,
        seed: int | None = None,
    ) -> list:
        def run() -> list:
            _check_size(width, height, steps)
            installed = client.checkpoints()
            chosen = checkpoint or default_checkpoint or next(iter(installed), "")
            if chosen not in installed:
                raise api.ComfyError(f"no checkpoint {chosen!r}. Installed: {', '.join(installed)}")
            used = secrets.randbits(32) if seed is None else seed
            graph = api.text2img_graph(chosen, prompt, negative_prompt, width, height, steps, used)
            prompt_id = client.submit(graph)
            details = {"prompt_id": prompt_id, "checkpoint": chosen, "seed": used}
            record = client.wait(prompt_id, WAIT_SECONDS)
            if record is None:
                return _still_running(details)
            return picture_reply(client, record, details)

        return await _call(run)

    async def generate_with_face(
        prompt: str,
        face_image: str,
        lora: str = "",
        lora_strength: float = 1.0,
        face_weight: float = 1.0,
        width: int = 896,
        height: int = 1152,
        steps: int = 20,
        seed: int | None = None,
    ) -> list:
        def run() -> list:
            _check_size(width, height, steps)
            present = client.input_images()
            if face_image not in present:
                listed = ", ".join(present) or "none"
                raise api.ComfyError(f"no input image {face_image!r}. Present: {listed}")
            started = time.monotonic()
            card = gpu.report(client, ollama_url)
            used = secrets.randbits(32) if seed is None else seed
            graph = api.face_graph(
                face_image, prompt, lora, lora_strength, face_weight, width, height, steps, used
            )
            prompt_id = client.submit(graph)
            details = {"prompt_id": prompt_id, "lora": lora, "seed": used}
            record = client.wait(prompt_id, max(WAIT_SECONDS - (time.monotonic() - started), 0.1))
            if record is None:
                # Slow usually means a crowded card, so say what it had at the start.
                return _still_running(details | {"gpu_before_run": card})
            return picture_reply(client, record, details)

        return await _call(run)

    async def upload_image(filename: str, image_base64: str, overwrite: bool = False) -> list:
        def run() -> list:
            data, width, height = api.decode_picture(filename, image_base64)
            if not overwrite and filename in client.input_images():
                raise api.ComfyError(f"{filename!r} is already there. Pass overwrite=true")
            stored = client.upload(filename, data, overwrite)
            return [{"name": stored, "bytes": len(data), "width": width, "height": height}]

        return await _call(run)

    async def gpu_status() -> list:
        return await _call(lambda: [gpu.report(client, ollama_url)])

    async def fetch_outputs(prompt_id: str) -> list:
        def run() -> list:
            details = {"prompt_id": prompt_id}
            record = client.history(prompt_id)
            if record is None:
                if not client.queued(prompt_id):
                    # Read again, since a run can finish between the two reads.
                    record = client.history(prompt_id)
                    if record is None:
                        raise api.ComfyError(f"no run is known by prompt_id {prompt_id!r}")
                else:
                    record = client.wait(prompt_id, WAIT_SECONDS)
                    if record is None:
                        return _still_running(details)
            return picture_reply(client, record, details)

        return await _call(run)

    descriptions = {
        "generate_image": (
            "Text to image on this ComfyUI, free. Returns the picture itself. `checkpoint` is "
            "a name from search_models(folder='checkpoints'), and SDXL checkpoints work best. "
            "A run that outlasts the call answers with a prompt_id for fetch_outputs."
        ),
        "fetch_outputs": (
            "The pictures a run saved, returned as images. Call it with the prompt_id from "
            "generate_image, generate_with_face, run_workflow or run_template. It waits on an "
            "unfinished run."
        ),
        "generate_with_face": (
            "An image that keeps one person's face, from a reference photo, on FLUX.1-dev with "
            "PuLID-Flux. FLUX.1-dev is licensed for non-commercial use only. `face_image` is a "
            "file name in ComfyUI's input directory, put there by upload_image or already "
            "present (a wrong name lists what is there). `lora` is a name from "
            "search_models(folder='loras'), and "
            "its trigger words belong in `prompt`. Returns the picture, or a prompt_id for "
            "fetch_outputs when the run outlasts the call, with what the card had free."
        ),
        "gpu_status": (
            "The card's free memory and what Ollama has loaded on it. Call before a FLUX or "
            "PuLID run: with little free, a run can take many minutes. It changes nothing."
        ),
        "upload_image": (
            "Put a reference image into ComfyUI's input directory, for generate_with_face or a "
            "LoadImage node. `image_base64` is the file's bytes. You write every byte of it "
            "into this call, so send a downscaled copy (a JPEG about 768px on its long side "
            "is enough for a face). `filename` ends in .png, .jpg, .jpeg or .webp and matches "
            "the bytes. A name already there is refused unless overwrite is true."
        ),
    }
    for tool in (generate_image, fetch_outputs, generate_with_face, upload_image, gpu_status):
        # comfy-mcp's server is one object, so a tool already on it is replaced, not kept.
        with contextlib.suppress(ToolError):
            upstream.mcp.remove_tool(tool.__name__)
        upstream.mcp.add_tool(
            tool, description=descriptions[tool.__name__], structured_output=False
        )
    return upstream.mcp


def main() -> None:
    target = os.environ.get("COMFYUI_MCP_UPSTREAM", "")
    host, _, port = target.rpartition(":")
    if not host or not port.isdigit():
        raise SystemExit("COMFYUI_MCP_UPSTREAM must be host:port of a ComfyUI")
    Forwarder(FORWARD_PORT, (host, int(port))).start()
    local = f"http://127.0.0.1:{FORWARD_PORT}"
    os.environ["COMFY_LOCAL_URL"] = local
    server = build(
        api.Comfy(local),
        os.environ.get("COMFYUI_MCP_CHECKPOINT", ""),
        os.environ.get("COMFYUI_MCP_OLLAMA_URL", ""),
    )
    serve = partial(
        server.run,
        transport="streamable-http",
        host=os.environ.get("COMFYUI_MCP_LISTEN_HOST", "127.0.0.1"),
        # LISTEN_ because Kubernetes injects COMFYUI_MCP_PORT=tcp://... beside a
        # Service named comfyui-mcp.
        port=int(os.environ.get("COMFYUI_MCP_LISTEN_PORT", "8000")),
    )
    serve()


if __name__ == "__main__":
    main()
