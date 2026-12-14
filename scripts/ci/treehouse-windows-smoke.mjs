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

const app = spawn(exe, [], { env: { ...process.env, RUST_BACKTRACE: "1" }, stdio: "inherit" });
let exited = null;
app.on("exit", (code) => (exited = code));
await sleep(30000);
console.log("alive after 30s:", exited === null, exited ?? "");

const ps = (script) => execFileSync("powershell", ["-NoProfile", "-Command", script]).toString().trim();
console.log("window:", ps("Get-Process Treehouse | ForEach-Object { '' + $_.MainWindowTitle + ' // responding ' + $_.Responding }"));
console.log("webview processes:", ps("(Get-CimInstance Win32_Process -Filter \"Name='msedgewebview2.exe'\" | Where-Object CommandLine -match 'dev.coilyco.treehouse').Count"));
const shot = (name) => {
  const file = join(out, name);
  ps(`Add-Type -AssemblyName System.Windows.Forms,System.Drawing; $b=[System.Windows.Forms.SystemInformation]::VirtualScreen; $i=New-Object System.Drawing.Bitmap $b.Width,$b.Height; [System.Drawing.Graphics]::FromImage($i).CopyFromScreen($b.Location,[System.Drawing.Point]::Empty,$b.Size); $i.Save('${file}')`);
  console.log("screenshot", name);
};
shot("first-run.png");

// Through the registry, as the browser hands the sign-in back.
ps("Start-Process 'dev.coilyco.treehouse:/signin?code=smoke&state=smoke'");
await sleep(8000);
console.log("after the return: first alive", exited === null, "// Treehouse processes", ps("@(Get-Process Treehouse).Count"));
shot("after-return.png");
app.kill();
process.exit(0);
