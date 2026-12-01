/* vinegen: seeded vines between Kai's pothos and star jasmine (COI-4140 design gate).
   x is across the seam (+x the `end` side), y along it. A rule is the vine turned. */
(function (root) {
  "use strict";

  function random(seed) {
    let s = seed >>> 0;
    return function () {
      s = (s + 0x6d2b79f5) >>> 0;
      let t = s;
      t = Math.imul(t ^ (t >>> 15), t | 1);
      t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
      return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
    };
  }
  const TAU = Math.PI * 2;
  const lerp = (a, b, t) => a + (b - a) * t;
  const clamp = (v, a, b) => Math.max(a, Math.min(b, v));
  const smooth = (a, b, x) => { const t = clamp((x - a) / (b - a), 0, 1); return t * t * (3 - 2 * t); };
  const fmt = (n) => String(Math.round(n * 10) / 10);
  const pick = (next, r) => r[0] + next() * (r[1] - r[0]);
  function gauss(next) { let u = 0; while (u === 0) u = next(); return Math.sqrt(-2 * Math.log(u)) * Math.cos(TAU * next()); }

  /** Mix two species number by number, so "between the two" is a real place. */
  function blend(a, b, t) {
    const out = {};
    for (const k of Object.keys(a)) {
      const x = a[k], y = b[k];
      if (Array.isArray(x)) out[k] = x.map((v, i) => lerp(v, y[i], t));
      else if (typeof x === "number") out[k] = lerp(x, y, t);
      else out[k] = t < 0.5 ? x : y;
    }
    return out;
  }

  // Traits read off the two photos. `cord` is the leaf base, 1 a heart and 0 a wedge.
  const POTHOS = {
    cord: 1, internode: [15, 23], leaf: [9, 13], spread: 0.28, edgeOn: 0.15, marble: 0.85,
    opposite: 0.04, tilt: [38, 72], petiole: 0.38, sway: 3.4, twine: 0, twineWave: 60,
    stemW: 1.7, newGrowth: 0.12, lime: 0.45, tendril: 0, tipTendril: 0, buds: 0, rib: 0.25,
  };
  const JASMINE = {
    cord: 0, internode: [11, 16], leaf: [7, 11], spread: 0.14, edgeOn: 0.05, marble: 0,
    opposite: 0.92, tilt: [22, 48], petiole: 0.1, sway: 1.2, twine: 3.6, twineWave: 42,
    stemW: 1.4, newGrowth: 0.3, lime: 1, tendril: 0.18, tipTendril: 1, buds: 0.85, rib: 0.7,
  };
  const HALF = Object.assign(blend(POTHOS, JASMINE, 0.5), { cord: 0.6, twine: 0, sway: 2.6, opposite: 0.4, marble: 0.45 });
  const JASMINE_LOOSE = Object.assign({}, JASMINE, { twine: 1.4, sway: 2 });

  const RECIPES = {
    trail: { strands: [{ from: "start", reach: 1, species: POTHOS }, { from: "start", reach: 0.7, offset: 1.4, thin: 0.8, species: POTHOS }] },
    half: { strands: [{ from: "start", reach: 1, species: HALF }] },
    twine: { stake: true, strands: [{ from: "end", reach: 1, species: JASMINE }] },
    meet: { strands: [{ from: "start", reach: 0.62, species: POTHOS }, { from: "end", reach: 0.6, species: JASMINE_LOOSE }] },
  };

  /** A leaf from its base at the origin along +x. One command list for both outlines,
      so `cord` morphs a heart into a wedge. `w` is the half-width. */
  function leafPath(l, w, cord, asym) {
    const P = (xj, xp, yj, yp, ww) => [lerp(xj, xp, cord) * l, lerp(yj, yp, cord) * ww];
    const half = (ww) => [P(0.18, -0.16, 0.55, 0.9, ww), P(0.3, 0.05, 1.05, 1.15, ww), P(0.48, 0.34, 0.98, 1.0, ww), P(0.75, 0.66, 0.85, 0.82, ww), P(0.93, 0.9, 0.3, 0.2, ww)];
    const t = half(w * (1 + asym)), b = half(w * (1 - asym));
    const p = (q, s) => `${fmt(q[0])} ${fmt(s * q[1])}`;
    return `M0 0C${p(t[0], -1)} ${p(t[1], -1)} ${p(t[2], -1)}C${p(t[3], -1)} ${p(t[4], -1)} ${fmt(l)} 0C${p(b[4], 1)} ${p(b[3], 1)} ${p(b[2], 1)}C${p(b[1], 1)} ${p(b[0], 1)} 0 0Z`;
  }

  function marbling(next, l, w) {
    const out = [];
    const n = 1 + Math.floor(next() * 3);
    for (let i = 0; i < n; i++) {
      const side = next() < 0.5 ? -1 : 1;
      const k = [0.15 + next() * 0.5, 0.15 + next() * 0.5, 0.15 + next() * 0.4];
      const xs = [l * (0.12 + next() * 0.2), l * (0.42 + next() * 0.15), l * (0.68 + next() * 0.15)];
      const v = (j) => side * w * Math.sin((Math.PI * xs[j]) / l) * k[j];
      out.push({ d: `M${fmt(xs[0])} ${fmt(v(0))}Q${fmt(xs[1])} ${fmt(v(1))} ${fmt(xs[2])} ${fmt(v(2))}`, w: 0.45 + next() * 0.6 });
    }
    return out;
  }

  /** A tendril: a short run that curls tighter as it goes. */
  function curl(x, y, angle, length, turn) {
    let a = angle, px = x, py = y, d = `M${fmt(x)} ${fmt(y)}`;
    const steps = 14, step = length / steps;
    for (let i = 0; i < steps; i++) {
      a += turn * (0.08 + 0.9 * (i / steps) ** 2);
      const s = step * (1 - i / (steps * 1.6));
      px += Math.cos(a) * s;
      py += Math.sin(a) * s;
      d += `L${fmt(px)} ${fmt(py)}`;
    }
    return d;
  }

  function growStrand(next, st, length, sides, scale, rE, rS, parts) {
    const sp = st.species;
    const L = length * (st.reach == null ? 1 : st.reach);
    const g = st.from === "end" ? -1 : 1;
    const y0 = g > 0 ? 0 : length;
    const ph1 = next() * TAU, ph2 = next() * TAU, ph3 = next() * TAU;
    const p1 = 40 + next() * 40, p2 = 110 + next() * 90;
    const wave = sp.twineWave * (0.85 + next() * 0.3);
    const sway = sp.sway * scale, twine = sp.twine * scale, off = (st.offset || 0) * scale;
    const xOf = (u) => off + sway * (0.6 * Math.sin(u / p1 + ph1) + 0.4 * Math.sin(u / p2 + ph2)) + twine * Math.sin((TAU * u) / wave + ph3);
    const front = (u) => !twine || Math.cos((TAU * u) / wave + ph3) >= 0;
    const at = (u) => [xOf(u), y0 + g * u];
    const heading = (u) => { const a = at(Math.max(0, u - 1)), b = at(Math.min(L, u + 1)); return Math.atan2(b[1] - a[1], b[0] - a[0]); };
    const stemW = sp.stemW * scale * (st.thin || 1);

    // The stem, cut behind its stake and every 30px, so it tapers to the tip.
    let seg = null;
    const flush = () => {
      if (!seg || seg.pts.length < 2) return;
      const d = "M" + seg.pts.map((q) => `${fmt(q[0])} ${fmt(q[1])}`).join("L");
      const w = stemW * (1 - (0.55 * (seg.u0 + seg.u1)) / 2 / L);
      (seg.front ? parts.stems : parts.back).push({ d, w, p0: seg.u0 / L, p1: seg.u1 / L });
    };
    let prevU = 0;
    for (let u = 0; ; u = Math.min(L, u + 3)) {
      const f = front(u);
      if (!seg || seg.front !== f || u - seg.u0 >= 30) {
        const last = seg && seg.pts[seg.pts.length - 1];
        flush();
        seg = { front: f, u0: last ? prevU : u, u1: u, pts: last ? [last] : [] };
      }
      seg.pts.push(at(u));
      seg.u1 = u;
      prevU = u;
      if (u >= L) break;
    }
    flush();

    const leaf = (u, s, opts) => {
      const zone = u / L;
      const young = smooth(1 - sp.newGrowth, 1, zone);
      const n = at(u), h = heading(u);
      let out = h + Math.PI / 2;
      if (Math.sign(Math.cos(out)) !== s) out = h - Math.PI / 2;
      const tilt = ((pick(next, sp.tilt) + (opts.lean || 0)) * Math.PI) / 180;
      const dx = Math.cos(out) * Math.cos(tilt) + Math.cos(h) * Math.sin(tilt);
      const dy = Math.sin(out) * Math.cos(tilt) + Math.sin(h) * Math.sin(tilt);
      const ang = Math.atan2(dy, dx);
      let len = (opts.len || pick(next, sp.leaf) * Math.exp(sp.spread * gauss(next)) * (1 - 0.4 * young)) * scale;
      let pet = len * sp.petiole;
      const edgeOn = opts.edgeOn || next() < sp.edgeOn;
      let w = len * lerp(0.26, 0.43, sp.cord) * (0.9 + next() * 0.2) * (edgeOn ? 0.28 : 1);
      // Keep the leaf inside the room on its side, so it never reaches text.
      const reach = s > 0 ? rE : rS;
      const base = s * n[0];
      const extent = base + (pet + len) * s * Math.cos(ang) + w * Math.abs(Math.sin(ang)) * 0.9;
      if (extent > reach) {
        const k = Math.max(0.3, (reach - base) / Math.max(0.1, extent - base));
        len *= k; pet *= k; w *= k;
      }
      const bx = n[0] + Math.cos(ang) * pet, by = n[1] + Math.sin(ang) * pet;
      if (pet > 0.8) {
        const cx = n[0] + Math.cos(out) * pet * 0.7 + Math.cos(h) * pet * 0.25, cy = n[1] + Math.sin(out) * pet * 0.7 + Math.sin(h) * pet * 0.25;
        parts.petioles.push({ d: `M${fmt(n[0])} ${fmt(n[1])}Q${fmt(cx)} ${fmt(cy)} ${fmt(bx)} ${fmt(by)}`, w: Math.max(0.6, stemW * 0.45), p: zone });
      }
      parts.leaves.push({
        x: bx, y: by, rot: (ang * 180) / Math.PI,
        d: leafPath(len, w, sp.cord, (next() - 0.5) * 0.24),
        rib: edgeOn ? null : `M${fmt(len * 0.06)} 0Q${fmt(len * 0.45)} ${fmt((next() - 0.5) * w * 0.25)} ${fmt(len * 0.84)} 0`,
        ribOpacity: sp.rib,
        marble: !edgeOn && next() < sp.marble ? marbling(next, len, w) : [],
        young: opts.young != null ? opts.young : young * sp.lime,
        shade: next(), p: zone,
      });
    };

    let side = next() < 0.5 ? 1 : -1;
    const fixed = sides === "end" ? 1 : sides === "start" ? -1 : 0;
    for (let u = pick(next, sp.internode) * scale * 0.5; u < L - 3; u += pick(next, sp.internode) * scale) {
      const pair = next() < sp.opposite;
      side = next() < 0.85 ? -side : side;
      if (fixed) {
        leaf(u, fixed, {});
        if (pair) leaf(Math.min(L, u + 1.5), fixed, { lean: 22 });
      } else {
        leaf(u, side, {});
        if (pair) leaf(u, -side, {});
      }
      if (next() < sp.tendril) {
        const n = at(u), s = fixed || -side;
        parts.tendrils.push({ d: curl(n[0], n[1], heading(u) - s * 0.9 * g, 7 * scale, s * g), p: u / L });
      }
    }

    // The tip: a curl and buds on the jasmine side, a rolled new leaf on the pothos side.
    const tip = at(L), ht = heading(L);
    if (next() < sp.tipTendril) parts.tendrils.push({ d: curl(tip[0], tip[1], ht, 10 * scale, next() < 0.5 ? 1 : -1), p: 1 });
    if (next() < sp.buds) {
      const count = 2 + Math.floor(next() * 2);
      const n = at(Math.max(0, L - 5 * scale)), s = fixed || (next() < 0.5 ? 1 : -1);
      for (let i = 0; i < count; i++) {
        const a = ht + s * (0.5 + i * 0.45);
        const r = (3 + next() * 2) * scale;
        const cx = n[0] + Math.cos(a) * r, cy = n[1] + Math.sin(a) * r;
        parts.petioles.push({ d: `M${fmt(n[0])} ${fmt(n[1])}L${fmt(cx)} ${fmt(cy)}`, w: 0.6 * scale, p: 0.97 });
        parts.buds.push({ cx, cy, rx: 1.6 * scale, ry: 1 * scale, rot: (a * 180) / Math.PI, p: 1 });
      }
    }
    if (sp.cord > 0.5) leaf(Math.max(0, L - 1), fixed || (next() < 0.5 ? 1 : -1), { len: 6, edgeOn: true, young: sp.lime, lean: 30 });
  }

  const memo = new Map();

  /** Grow a vine once per seed, length, recipe, side and room, and keep it. */
  function grow(opts) {
    const scale = opts.scale || 1;
    const reachEnd = (opts.reach == null ? 14 : opts.reach) * scale;
    const reachStart = (opts.reachStart == null ? 12 : opts.reachStart) * scale;
    const sides = opts.sides || "both";
    const key = [opts.recipeId, opts.seed, Math.round(opts.length), sides, scale, reachEnd, reachStart].join("|");
    if (memo.has(key)) return memo.get(key);
    const recipe = RECIPES[opts.recipeId];
    const next = random(opts.seed);
    const parts = { back: [], stems: [], petioles: [], tendrils: [], leaves: [], buds: [] };
    for (const strand of recipe.strands) growStrand(next, strand, opts.length, sides, scale, reachEnd, reachStart, parts);
    const vine = { length: opts.length, reachEnd, reachStart, stake: !!recipe.stake, parts };
    if (memo.size > 400) memo.clear();
    memo.set(key, vine);
    return vine;
  }

  /** The vine as one SVG string, coloured by CSS custom properties.
      `offset` is how far the box sits before the seam. */
  function toSVG(vine, o) {
    o = o || {};
    const across = o.axis === "h";
    const zoom = o.zoom || 1;
    const T = o.growMs || 1600;
    const rS = vine.reachStart + 3, rE = vine.reachEnd + 3, L = vine.length;
    const vb = across ? `0 ${-rS} ${L} ${rS + rE}` : `${-rS} 0 ${rS + rE} ${L}`;
    const W = (across ? L : rS + rE) * zoom, H = (across ? rS + rE : L) * zoom;
    const time = (p) => Math.round(clamp(p, 0, 1) * T * 0.85);
    const P = vine.parts;
    const stem = (s, cls) => `<path class="${cls}" d="${s.d}" pathLength="1" style="stroke-width:${fmt(s.w)};--d:${time(s.p0)}ms;--t:${Math.max(30, time(s.p1) - time(s.p0))}ms"/>`;
    let svg = `<svg class="vg" width="${fmt(W)}" height="${fmt(H)}" viewBox="${vb}" aria-hidden="true" focusable="false"><g${across ? ' transform="matrix(0 1 1 0 0 0)"' : ""}>`;
    for (const s of P.back) svg += stem(s, "st back");
    if (vine.stake) svg += `<line class="stake" x1="0" y1="0" x2="0" y2="${fmt(L)}"/>`;
    for (const s of P.stems) svg += stem(s, "st");
    for (const s of P.petioles) svg += `<path class="pt" d="${s.d}" style="stroke-width:${fmt(s.w)};--d:${time(s.p)}ms"/>`;
    for (const s of P.tendrils) svg += `<path class="td" d="${s.d}" style="--d:${time(s.p) + 80}ms"/>`;
    for (const f of P.leaves) {
      const fill = `color-mix(in oklab, color-mix(in oklab, var(--vl-deep) ${Math.round(f.shade * 70)}%, var(--vl)) ${Math.round(100 - f.young * 100)}%, var(--vl-new))`;
      svg += `<g class="lf" transform="translate(${fmt(f.x)} ${fmt(f.y)}) rotate(${fmt(f.rot)})" style="--d:${time(f.p) + 60}ms"><path d="${f.d}" style="fill:${fill}"/>`;
      for (const m of f.marble) svg += `<path class="mb" d="${m.d}" style="stroke-width:${fmt(m.w)}"/>`;
      if (f.rib) svg += `<path class="rb" d="${f.rib}" style="opacity:${fmt(f.ribOpacity)}"/>`;
      svg += "</g>";
    }
    for (const b of P.buds) svg += `<ellipse class="bd" cx="${fmt(b.cx)}" cy="${fmt(b.cy)}" rx="${fmt(b.rx)}" ry="${fmt(b.ry)}" transform="rotate(${fmt(b.rot)} ${fmt(b.cx)} ${fmt(b.cy)})" style="--d:${time(b.p) + 120}ms"/>`;
    svg += "</g></svg>";
    return { svg, offset: rS * zoom };
  }

  root.vinegen = { grow, toSVG, blend, random, RECIPES, SPECIES: { POTHOS, JASMINE, HALF } };
})(typeof window !== "undefined" ? window : globalThis);
