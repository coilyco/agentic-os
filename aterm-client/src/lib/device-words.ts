// The words for the device the app runs on, so the Mac app never says "phone" (COI-4111).
// A Mac browser reads `approving` and `verifies` too (COI-4192).

export interface DeviceWords {
  device: "phone" | "Mac";
  /** What the unlock prompt asks for, as a button names it. */
  biometric: string;
  /** "Waiting for ..." while the prompt is up. */
  waiting: string;
  /** The line on an approval while its prompt is up. */
  approving: string;
  /** What a passkey ceremony accepts as proof, mid-sentence. */
  verifies: string;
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
  approving: "Waiting for your fingerprint or passkey.",
  verifies: "a fingerprint, a face, or a PIN",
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
  approving: "Waiting for Touch ID.",
  verifies: "Touch ID or your login password",
  asks: "Your Mac asks for Touch ID or its login password. Right after an app update it asks for the password.",
  unlockWith: "Touch ID or your login password",
  lockout: "Too many tries. Wait a moment, or unlock the Mac with its login password, then try again.",
  // The Mac's key is software, so none of these is a fingerprint (COI-4187).
  noneEnrolled: "This Mac has no login password, so it cannot ask for one. Set a login password in System Settings, then come back.",
  unsupported: "This Mac cannot ask for Touch ID or a login password, so it can watch but not type. The Treehouse app on an Android device can type.",
  invalidated: "This Mac's key is gone from its keychain, so it stopped working. Set it up again with a new code.",
};

/** The Mac's words in the Mac app's WebKit view, the phone's everywhere else. */
export function deviceWords(agent: string = globalThis.navigator?.userAgent ?? ""): DeviceWords {
  return /Macintosh/.test(agent) ? MAC : PHONE;
}
