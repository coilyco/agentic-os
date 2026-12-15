// A hosted page for the dev Mock host, shown with localStorage "aterm.mock-page" = "1"
// (COI-5270).
export const MOCK_PAGE_ID = "pg_mockquote0000000000";
export const MOCK_PAGE_SEAT = "frontend-eng-imp-dragonfly-dj99";

export function mockPageOn(): boolean {
  try {
    return localStorage.getItem("aterm.mock-page") === "1";
  } catch {
    return false;
  }
}

export const MOCK_PAGE_HTML = `<!doctype html><html><head><meta charset="utf-8"><style>
body{font:16px/1.55 system-ui,sans-serif;margin:0;padding:18px;color:#1d2a24;background:#f6f3ea}
h1{font-size:22px;margin:0 0 6px}h2{font-size:17px;margin:22px 0 4px}p{margin:0 0 10px}
</style></head><body>
<h1>Pothos wall plan</h1>
<p>Three options for the long wall in the sunroom, ranked by how much light each one gets.</p>
<h2>Option A: the trellis</h2>
<p>A cedar trellis sits two inches off the wall, so the aerial roots find wood first and the plaster stays clean. It costs the most and takes a weekend to hang.</p>
<h2>Option B: wire and hooks</h2>
<p>Stainless wire strung between hooks, spaced a hand apart. It is cheap and quick, and the vines wrap it without help. It looks sparse for the first season.</p>
<h2>Option C: moss poles</h2>
<p>Four moss poles along the floor. Leaves grow larger on a pole than on a wall, but the poles take floor space the cat already uses.</p>
<h2>Decision needed</h2>
<p>Pick one option, and say whether the hanging weekend is this month or after the move.</p>
</body></html>`;
