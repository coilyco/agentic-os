// Opt-in features (COI-6268): off until turned on in Settings, never shown in a seat
// while off. A new unreviewed feature is one more FEATURES entry, so it lands off.
// Kept per device, as every setting here is, since this client syncs none.
const STORE = "aterm.features.v1";

export interface Feature {
  id: string;
  name: string;
  hint: string;
  /** Runs when the feature is turned off, to drop state it kept. */
  off?: () => void;
}

export const FEATURES: readonly Feature[] = [
  {
    id: "read-aloud",
    name: "Read aloud",
    hint: "Android app only. Adds a Read aloud button to a seat that speaks each new reply.",
    off: () => localStorage.removeItem("treehouse.read-aloud"),
  },
  {
    id: "voice-mode",
    name: "Voice mode",
    hint: "Android app only. Adds a Voice mode button to a seat for talking hands-free, listening and speaking in turn.",
  },
];

function read(): Record<string, boolean> {
  try {
    const held = JSON.parse(localStorage.getItem(STORE) ?? "{}") as unknown;
    if (!held || typeof held !== "object") return {};
    return Object.fromEntries(Object.entries(held).filter(([, on]) => on === true));
  } catch {
    return {};
  }
}

export const features = $state<{ on: Record<string, boolean> }>({ on: read() });

export const featureOn = (id: string): boolean => features.on[id] === true;

export function setFeature(id: string, on: boolean): void {
  features.on = { ...features.on, [id]: on };
  try {
    localStorage.setItem(STORE, JSON.stringify(Object.fromEntries(Object.entries(features.on).filter(([, held]) => held))));
    if (!on) FEATURES.find((each) => each.id === id)?.off?.();
  } catch {
    // Storage can be off. The switch then holds for this page only.
  }
}
