// The one script a typed page runs (typed_page_render.go). Each answer is stored as it
// is given, under the unit's data-key. treehouse.store is the client's bridge.
(() => {
  const form = document.getElementById("th-typed");
  const submit = document.getElementById("th-submit");
  const status = document.getElementById("th-status");
  const loading = document.getElementById("th-loading");
  const loadingText = loading.querySelector("p");
  const units = [...form.querySelectorAll("[data-key]")];
  const byKey = new Map(units.map((unit) => [unit.dataset.key, unit]));
  const sleep = (ms) => new Promise((done) => setTimeout(done, ms));
  const dirty = new Map();
  const timers = new Map();
  let draining = null;
  let busy = false;
  // Until saved answers are read the page holds still, or a tick would save over the
  // note it was never shown.
  let restoring = true;

  const read = (unit) => {
    const type = unit.dataset.type;
    const box = unit.querySelector(".th-check");
    const input = unit.querySelector("[data-value]");
    if (type === "item") return { checked: box.checked, note: input.value.trim() };
    if (type === "decision") {
      const picked = unit.querySelector('input[type="radio"]:checked');
      const custom = unit.querySelector("[data-custom]");
      const words = custom ? custom.value.trim() : "";
      const note = input.value.trim();
      // A note on a defaulted item leaves it a default, until the choice changes.
      const value = { by: unit.dataset.by || "person" };
      if (words) value.custom = words;
      else if (picked) value.option = picked.value;
      if (note) value.note = note;
      return value.option || value.custom || note ? value : null;
    }
    if (type === "bool") return box.checked;
    const text = input.value.trim();
    if (!text) return null;
    return type === "number" ? Number(text) : text;
  };

  const showNote = (unit) => {
    unit.querySelector("[data-note-wrap]").hidden = false;
    unit.querySelector("[data-add-note]").hidden = true;
  };

  const defaulted = (unit, yes) => {
    unit.dataset.by = yes ? "default" : "";
    unit.querySelector("[data-defaulted]").hidden = !yes;
  };

  const apply = (unit, value) => {
    const type = unit.dataset.type;
    const box = unit.querySelector(".th-check");
    const input = unit.querySelector("[data-value]");
    if (type === "item") {
      box.checked = !!(value && value.checked);
      input.value = (value && value.note) || "";
      if (input.value) showNote(unit);
    } else if (type === "decision") {
      for (const radio of unit.querySelectorAll('input[type="radio"]')) radio.checked = !!value && value.option === radio.value;
      const custom = unit.querySelector("[data-custom]");
      if (custom) custom.value = (value && value.custom) || "";
      input.value = (value && value.note) || "";
      if (input.value) showNote(unit);
      defaulted(unit, !!value && value.by === "default");
    } else if (type === "bool") {
      box.checked = value === true;
    } else {
      input.value = value === null || value === undefined ? "" : String(value);
    }
  };

  const missing = () => units.filter((unit) => {
    if (!unit.hasAttribute("data-required")) return false;
    const value = read(unit);
    return value === null || value === false;
  }).length;

  const gate = () => {
    const left = missing();
    submit.disabled = busy || restoring || left > 0;
    return left;
  };

  const refresh = (message) => {
    const left = gate();
    status.textContent = left ? left + (left === 1 ? " required field" : " required fields") + " left to fill." : message || "";
  };

  const fail = (error) => {
    gate();
    status.textContent = error.code === "locked" ? "Unlock this device, then press Submit again." : "Not saved: " + (error.message || error.code);
  };

  const write = async (key, payload) => {
    for (;;) {
      try { return await treehouse.store.set(key, payload); }
      catch (error) {
        if (error.code !== "rate_limited") throw error;
        await sleep((error.retryAfter || 1) * 1000);
      }
    }
  };

  // One writer, latest value a key, paced under the store's 10 writes a second. A refused
  // value stays unsent, so Submit fails until it changes, and it holds up no other.
  const drain = async () => {
    const refused = new Map();
    let failure;
    for (;;) {
      const next = [...dirty].find(([key, value]) => !refused.has(key) || refused.get(key) !== value);
      if (!next) break;
      const [key, value] = next;
      try {
        await write(key, value);
        if (dirty.get(key) === value) dirty.delete(key);
      } catch (error) {
        if (error.code !== "bad_value") throw error;
        failure = error;
        refused.set(key, value);
      }
      await sleep(110);
    }
    if (failure) throw failure;
  };
  const flush = () => {
    draining = draining || drain().then(
      () => { draining = null; return dirty.size ? flush() : undefined; },
      (error) => { draining = null; throw error; },
    );
    return draining;
  };

  const queue = (unit) => {
    clearTimeout(timers.get(unit));
    timers.delete(unit);
    dirty.set(unit.dataset.key, read(unit));
  };
  const save = (unit) => {
    queue(unit);
    refresh("Saving.");
    flush().then(() => { if (!busy) refresh("Saved."); }, fail);
  };

  const receipt = (held) => {
    if (!held) return "Saved.";
    if (held.delivered) return "Sent, seat told.";
    return "Saved, seat not running, it reads this when it next looks.";
  };
  const again = " Change an answer and submit again to update it.";

  // A choice and custom words replace each other, and either ends a default.
  const chose = (unit, target) => {
    const custom = unit.querySelector("[data-custom]");
    if (target.type === "radio") {
      if (custom) custom.value = "";
    } else if (target === custom) {
      for (const radio of unit.querySelectorAll('input[type="radio"]')) radio.checked = false;
    } else return;
    defaulted(unit, false);
  };

  for (const unit of units) {
    unit.addEventListener("input", (event) => {
      if (unit.dataset.type === "decision") chose(unit, event.target);
      gate();
      if (event.target.type === "checkbox" || event.target.type === "radio") return;
      clearTimeout(timers.get(unit));
      timers.set(unit, setTimeout(() => save(unit), 600));
    });
    unit.addEventListener("change", () => save(unit));
    const add = unit.querySelector("[data-add-note]");
    if (add) add.addEventListener("click", () => { showNote(unit); unit.querySelector("[data-value]").focus(); });
  }

  // The frame has no allow-forms, so a submit event never fires: Submit is a click.
  form.addEventListener("keydown", (event) => {
    if (event.key === "Enter" && event.target.tagName === "INPUT") event.preventDefault();
  });

  submit.addEventListener("click", async () => {
    event.preventDefault();
    if (busy || submit.disabled) return;
    busy = true;
    submit.disabled = true;
    submit.setAttribute("aria-busy", "true");
    status.textContent = "Sending.";
    try {
      for (const unit of [...timers.keys()]) queue(unit);
      await flush();
      await write("submitted", { at: new Date().toISOString() });
      const held = await treehouse.store.get("receipt");
      busy = false;
      gate();
      status.textContent = receipt(held) + again;
    } catch (error) {
      busy = false;
      fail(error);
    } finally {
      submit.removeAttribute("aria-busy");
    }
  });

  const untouched = (unit) => !dirty.has(unit.dataset.key) && !timers.has(unit);

  treehouse.store.onChange((change) => {
    for (const entry of change.entries) {
      const unit = byKey.get(entry.key);
      if (unit && untouched(unit) && !unit.contains(document.activeElement)) apply(unit, entry.value);
    }
    gate();
  });
  const hold = (yes) => {
    for (const control of form.querySelectorAll("input, select, textarea, button")) {
      if (control !== submit) control.disabled = yes;
    }
    form.setAttribute("aria-busy", String(yes));
    loading.hidden = !yes;
  };

  // The host can be slow after a reload, so a refused read is asked again.
  const restore = async () => {
    for (let attempt = 0; ; attempt++) {
      try {
        const held = await treehouse.store.list();
        restoring = false;
        hold(false);
        for (const unit of units) {
          if (unit.dataset.key in held && untouched(unit)) apply(unit, held[unit.dataset.key]);
        }
        refresh(held.submitted ? receipt(held.receipt) + again : "");
        return;
      } catch {
        loadingText.textContent = "Still loading your saved answers. Trying again.";
        await sleep(Math.min(1000 * 2 ** attempt, 8000));
      }
    }
  };
  hold(true);
  restore();
  gate();
})();
