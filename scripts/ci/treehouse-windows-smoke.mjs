// One-off first-run check of the built installer (COI-4740). Not for main.
import { execFileSync, spawn } from "node:child_process";
import { readdirSync, writeFileSync } from "node:fs";
import { join } from "node:path";

const out = process.argv[2];
const sleep = (ms) => new Promise((done) => setTimeout(done, ms));
const setup = readdirSync(out).find((name) => name.endsWith("-setup.exe"));
execFileSync(join(out, setup), ["/S"]);
const exe = join(process.env.LOCALAPPDATA, "Treehouse", "Treehouse.exe");
console.log("installed", setup);
console.log(execFileSync("reg", ["query", "HKCU\\Software\\Classes\\dev.coilyco.treehouse\\shell\\open\\command"]).toString());

const env = { ...process.env, WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS: "--remote-debugging-port=9222", RUST_BACKTRACE: "1" };
const app = spawn(exe, [], { env, stdio: "inherit" });
let exited = null;
app.on("exit", (code) => (exited = code));
await sleep(30000);
console.log("alive after 30s:", exited === null, exited ?? "");

const pages = await (await fetch("http://127.0.0.1:9222/json")).json();
const page = pages.find((each) => each.type === "page");
console.log("page:", page.url, "//", page.title);
const socket = new WebSocket(page.webSocketDebuggerUrl);
await new Promise((open) => (socket.onopen = open));
let id = 0;
const call = (method, params) =>
  new Promise((done) => {
    const mine = ++id;
    const hear = (event) => {
      const reply = JSON.parse(event.data);
      if (reply.id !== mine) return;
      socket.removeEventListener("message", hear);
      done(reply.result);
    };
    socket.addEventListener("message", hear);
    socket.send(JSON.stringify({ id: mine, method, params }));
  });
const run = async (expression) => (await call("Runtime.evaluate", { expression, awaitPromise: true, returnByValue: true }));
const show = async (label, expression) => {
  const reply = await run(expression);
  console.log(label, JSON.stringify(reply.exceptionDetails?.exception?.description ?? reply.result.value));
};

await show("origin:", "location.origin");
await show("screen text:", "document.body.innerText");
const invoke = (command, args = {}) => `window.__TAURI__.core.invoke(${JSON.stringify(command)}, ${JSON.stringify(args)})`;
await show("write:", invoke("plugin:devicekey|session_write", { value: "smoke-value" }));
await show("read back:", invoke("plugin:devicekey|session_read"));
await show("clear:", invoke("plugin:devicekey|session_clear"));

const second = spawn(exe, ["dev.coilyco.treehouse:/signin?code=smoke&state=smoke"], { env, stdio: "inherit" });
let secondExit = null;
second.on("exit", (code) => (secondExit = code));
await sleep(8000);
console.log("second launch exited:", secondExit, "first alive:", exited === null);
await show("return handed over:", invoke("plugin:systembrowser|take_return"));

const shot = await call("Page.captureScreenshot", { format: "png" });
writeFileSync(join(out, "first-run.png"), Buffer.from(shot.data, "base64"));
socket.close();
app.kill();
process.exit(0);
