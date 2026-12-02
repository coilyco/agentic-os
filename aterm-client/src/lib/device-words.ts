// The words for the device the app runs on, so the Mac app never says "phone" (COI-4111).
// Only the apps reach these, since only they have a key plugin.

export interface DeviceWords {
  device: "phone" | "Mac";
  /** What the unlock prompt asks for, as a button names it. */
  biometric: string;
  /** "Waiting for ..." while the prompt is up. */
  waiting: string;
  /** The sentence under the Unlock button. */
  asks: string;
  /** How the app types once unlocked, in the locked notice. */
  unlockWith: string;
  /** Too many tries: what unlocks the device itself. */
  lockout: string;
  noneEnrolled: string;
  unsupported: string;
  invalidated: string;
}

export const PHONE: DeviceWords = {
  device: "phone",
  biometric: "fingerprint",
  waiting: "your fingerprint",
  asks: "Your phone asks for a fingerprint or its screen lock.",
  unlockWith: "your fingerprint or screen lock",
  lockout: "Too many tries. Wait a moment, or unlock the phone with its screen lock, then try again.",
  noneEnrolled: "Set up a fingerprint or screen lock in Android settings, then come back.",
  unsupported: "This phone has no fingerprint or screen lock the app can use.",
  invalidated: "A fingerprint was added, so the key stopped working. Set it up again with a new code.",
};

export const MAC: DeviceWords = {
  device: "Mac",
  biometric: "Touch ID",
  waiting: "Touch ID",
  asks: "Your Mac asks for Touch ID or its login password.",
  unlockWith: "Touch ID or your login password",
  lockout: "Too many tries. Wait a moment, or unlock the Mac with its login password, then try again.",
  noneEnrolled: "Set up Touch ID in System Settings, then come back.",
  // The Mac app's key is not built yet (COI-3961), so this is what every Mac reads today.
  unsupported: "Treehouse for the Mac cannot hold a Touch ID key yet, so this Mac can watch but not type. The Treehouse app on an Android device can type for now.",
  invalidated: "A fingerprint was added to Touch ID, so the key stopped working. Set it up again with a new code.",
};

/** The Mac's words in the Mac app's WebKit view, the phone's everywhere else. */
export function deviceWords(agent: string = globalThis.navigator?.userAgent ?? ""): DeviceWords {
  return /Macintosh/.test(agent) ? MAC : PHONE;
}
