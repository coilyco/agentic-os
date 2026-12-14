//! The Mac's device key. It is a P-256 key held as bytes in a vault and signed with in
//! this process, so it is software: a Touch ID or login password prompt gates each use
//! and nothing in hardware binds the key. The daemon admits it as `software` on the
//! strength of the terminal-minted code alone (COI-4187). Shapes: tooling-aterm-client/
//! references/mac-devicekey.md, pinned by the tests below.

use std::collections::HashMap;
use std::sync::{Mutex, MutexGuard, PoisonError};
use std::time::{Duration, Instant};

use base64::{Engine as _, engine::general_purpose::URL_SAFE_NO_PAD as B64};
use p256::ecdsa::{Signature, SigningKey, signature::Signer};
use p256::elliptic_curve::Generate;
use sha2::{Digest, Sha256};

use crate::error::{Code, Error, Result};
use crate::models::{Biometric, Enrolled, Signed, Status};

/// What the daemon admits a key without an attestation chain as.
pub const SOFTWARE_KIND: &str = "macos-software";

// Each message is a prefix, a zero byte and the challenge, so a page script that can
// choose only the challenge can sign nothing else. The daemon checks the same bytes.
pub(crate) const ASSERT_PREFIX: &[u8] = b"aterm-device-assert-v1";
pub(crate) const APPROVE_PREFIX: &[u8] = b"treehouse-approve-v1";
pub(crate) const ENROLL_PREFIX: &[u8] = b"aterm-device-enroll-v1";

/// SubjectPublicKeyInfo header for an uncompressed P-256 point, which follows it.
const SPKI_P256: [u8; 26] = [
  0x30, 0x59, 0x30, 0x13, 0x06, 0x07, 0x2a, 0x86, 0x48, 0xce, 0x3d, 0x02, 0x01, 0x06, 0x08, 0x2a, 0x86, 0x48,
  0xce, 0x3d, 0x03, 0x01, 0x07, 0x03, 0x42, 0x00,
];

/// How long a keychain password stands as proof for the signature it was typed for.
const PROVEN_FOR: Duration = Duration::from_secs(60);

/// What a read that may show no dialog found.
#[derive(Debug, PartialEq)]
pub enum Quiet {
  Missing,
  Held(Vec<u8>),
  WouldPrompt,
}

/// Where the key bytes rest, one entry per label. After an app update macOS asks for the
/// login password before this build may read an older one (COI-4784).
pub trait Vault: Send + Sync {
  fn quiet(&self, account: &str) -> Result<Quiet>;
  /// Reads, and lets macOS show that dialog.
  fn get(&self, account: &str) -> Result<Option<Vec<u8>>>;
  fn put(&self, account: &str, key: &[u8]) -> Result<()>;
  fn delete(&self, account: &str) -> Result<()>;
}

/// The person's answer to a prompt, one per signature.
pub trait Gate: Send + Sync {
  fn readiness(&self) -> Biometric;
  fn confirm(&self, reason: &str) -> Result<()>;
}

/// The keys read this run, and a password typed for a signature not yet made.
#[derive(Default)]
struct Run {
  keys: HashMap<String, SigningKey>,
  proven: Option<(String, Instant)>,
}

enum Found {
  Missing,
  Locked,
  Key(SigningKey),
}

pub struct Core {
  vault: Box<dyn Vault>,
  gate: Box<dyn Gate>,
  run: Mutex<Run>,
}

fn other(message: impl Into<String>) -> Error {
  Error::new(Code::Other, message)
}

/// The vault entry for a label, with one name for a call that sends none.
pub(crate) fn account(label: &Option<String>) -> &str {
  label.as_deref().filter(|each| !each.is_empty()).unwrap_or("default")
}

pub(crate) fn decode_challenge(challenge: &str) -> Result<Vec<u8>> {
  match B64.decode(challenge) {
    Ok(bytes) if (16..=64).contains(&bytes.len()) => Ok(bytes),
    _ => Err(other("challenge must be base64url, 16 to 64 bytes")),
  }
}

pub(crate) fn message(prefix: &[u8], challenge: &[u8]) -> Vec<u8> {
  [prefix, &[0], challenge].concat()
}

/// The uncompressed point under its SubjectPublicKeyInfo header.
pub(crate) fn spki_of(point: &[u8]) -> Vec<u8> {
  [&SPKI_P256[..], point].concat()
}

fn spki(key: &SigningKey) -> Vec<u8> {
  spki_of(key.verifying_key().to_sec1_point(false).as_bytes())
}

pub(crate) fn check_prompt(prompt: &Option<String>) -> Result<()> {
  match prompt {
    Some(each) if each.chars().count() > 64 => Err(other("prompt is 64 characters at most")),
    _ => Ok(()),
  }
}

pub(crate) fn key_id(spki: &[u8]) -> String {
  B64.encode(Sha256::digest(spki))
}

fn signature(key: &SigningKey, message: &[u8]) -> String {
  let signed: Signature = key.sign(message);
  B64.encode(signed.to_der().as_bytes())
}

fn parse(bytes: &[u8]) -> Result<SigningKey> {
  SigningKey::from_slice(bytes).map_err(|_| other("the stored key is unreadable, enroll again"))
}

impl Core {
  pub fn new(vault: Box<dyn Vault>, gate: Box<dyn Gate>) -> Self {
    Self { vault, gate, run: Mutex::default() }
  }

  fn run(&self) -> MutexGuard<'_, Run> {
    self.run.lock().unwrap_or_else(PoisonError::into_inner)
  }

  /// The key if it can be had with no dialog, held for the rest of the run.
  fn quietly(&self, account: &str) -> Result<Found> {
    if let Some(key) = self.run().keys.get(account) {
      return Ok(Found::Key(key.clone()));
    }
    Ok(match self.vault.quiet(account)? {
      Quiet::Missing => Found::Missing,
      Quiet::WouldPrompt => Found::Locked,
      Quiet::Held(bytes) => {
        let key = parse(&bytes)?;
        self.run().keys.insert(account.into(), key.clone());
        Found::Key(key)
      }
    })
  }

  /// Reads through the password dialog, then rewrites the item so it is asked only once
  /// per build. A failed rewrite costs one more dialog on the next launch.
  fn ask(&self, account: &str) -> Result<Option<SigningKey>> {
    let Some(bytes) = self.vault.get(account)? else { return Ok(None) };
    let key = parse(&bytes)?;
    let _ = self.vault.put(account, &bytes);
    self.run().keys.insert(account.into(), key.clone());
    Ok(Some(key))
  }

  /// `for_use` says a signature follows, so a locked key is worth a dialog. Without it
  /// this never shows one, and a locked key reads as enrolled with no id.
  pub fn status(&self, label: Option<String>, for_use: bool) -> Result<Status> {
    let account = account(&label);
    if !for_use {
      self.run().proven = None;
    }
    let (enrolled, key) = match self.quietly(account)? {
      Found::Missing => (false, None),
      Found::Key(key) => (true, Some(key)),
      Found::Locked if for_use => {
        let key = self.ask(account)?;
        if key.is_some() {
          self.run().proven = Some((account.into(), Instant::now()));
        }
        (key.is_some(), key)
      }
      Found::Locked => (true, None),
    };
    Ok(Status { enrolled, key_id: key.map(|each| key_id(&spki(&each))), biometric: self.gate.readiness() })
  }

  /// Makes the key, replacing the label's, and signs the challenge under the enroll
  /// prefix as proof of possession. No prompt: the terminal's code gates enrollment.
  pub fn enroll(&self, challenge: String, label: Option<String>) -> Result<Enrolled> {
    let challenge = decode_challenge(&challenge)?;
    let key = SigningKey::generate();
    self.vault.put(account(&label), &key.to_bytes())?;
    self.run().keys.insert(account(&label).into(), key.clone());
    let spki = spki(&key);
    Ok(Enrolled {
      key_id: key_id(&spki),
      public_key: B64.encode(&spki),
      attestation: Vec::new(),
      attestation_kind: Some(SOFTWARE_KIND.into()),
      signature: Some(signature(&key, &message(ENROLL_PREFIX, &challenge))),
    })
  }

  // `password_counts` lets the keychain's own password stand for the prompt, so one click
  // shows one. An approval never does: its prompt is what names the thing approved.
  fn sign_under(&self, prefix: &[u8], challenge: String, prompt: Option<String>, label: Option<String>, password_counts: bool) -> Result<Signed> {
    let challenge = decode_challenge(&challenge)?;
    check_prompt(&prompt)?;
    let account = account(&label);
    let proven = self.run().proven.take().is_some_and(|(for_account, at)| for_account == account && at.elapsed() < PROVEN_FOR);
    let (key, asked) = match self.quietly(account)? {
      Found::Key(key) => (Some(key), false),
      Found::Locked => (self.ask(account)?, true),
      Found::Missing => (None, false),
    };
    // A missing key reads as invalidated: the cure is the same, enroll again.
    let Some(key) = key else {
      return Err(Error::new(Code::Invalidated, "this Mac holds no device key for that host, enroll again"));
    };
    if !(password_counts && (asked || proven)) {
      self.gate.confirm(prompt.as_deref().unwrap_or("Unlock Treehouse"))?;
    }
    Ok(Signed { key_id: key_id(&spki(&key)), signature: signature(&key, &message(prefix, &challenge)) })
  }

  pub fn sign(&self, challenge: String, prompt: Option<String>, label: Option<String>) -> Result<Signed> {
    self.sign_under(ASSERT_PREFIX, challenge, prompt, label, true)
  }

  pub fn sign_approval(&self, challenge: String, prompt: Option<String>, label: Option<String>) -> Result<Signed> {
    self.sign_under(APPROVE_PREFIX, challenge, Some(prompt.unwrap_or_else(|| "Approve on Treehouse".into())), label, false)
  }

  pub fn forget(&self, label: Option<String>) -> Result<()> {
    self.run().keys.remove(account(&label));
    self.vault.delete(account(&label))
  }
}

#[cfg(test)]
mod tests {
  use super::*;
  use p256::ecdsa::{VerifyingKey, signature::Verifier};
  use std::collections::{HashMap, HashSet};
  use std::sync::{Arc, Mutex};

  #[derive(Clone, Default)]
  struct Memory {
    items: Arc<Mutex<HashMap<String, Vec<u8>>>>,
    /// Items an earlier build made, which read only through the password dialog.
    pinned: Arc<Mutex<HashSet<String>>>,
    /// Password dialogs shown, and whether the next is dismissed.
    dialogs: Arc<Mutex<(u32, bool)>>,
  }

  impl Memory {
    fn update_app(&self) {
      self.pinned.lock().unwrap().extend(self.items.lock().unwrap().keys().cloned());
    }
    fn shown(&self) -> u32 {
      self.dialogs.lock().unwrap().0
    }
  }

  impl Vault for Memory {
    fn quiet(&self, account: &str) -> Result<Quiet> {
      Ok(match self.items.lock().unwrap().get(account) {
        None => Quiet::Missing,
        Some(_) if self.pinned.lock().unwrap().contains(account) => Quiet::WouldPrompt,
        Some(key) => Quiet::Held(key.clone()),
      })
    }
    fn get(&self, account: &str) -> Result<Option<Vec<u8>>> {
      if self.pinned.lock().unwrap().contains(account) {
        let mut dialogs = self.dialogs.lock().unwrap();
        dialogs.0 += 1;
        if dialogs.1 {
          return Err(Error::new(Code::Cancelled, "the prompt was dismissed"));
        }
      }
      Ok(self.items.lock().unwrap().get(account).cloned())
    }
    fn put(&self, account: &str, key: &[u8]) -> Result<()> {
      self.items.lock().unwrap().insert(account.into(), key.to_vec());
      self.pinned.lock().unwrap().remove(account);
      Ok(())
    }
    fn delete(&self, account: &str) -> Result<()> {
      self.items.lock().unwrap().remove(account);
      Ok(())
    }
  }

  /// Counts prompts and answers each one as told.
  #[derive(Clone)]
  struct Finger(Arc<Mutex<(u32, Option<Code>)>>);

  impl Gate for Finger {
    fn readiness(&self) -> Biometric {
      Biometric::Ready
    }
    fn confirm(&self, _reason: &str) -> Result<()> {
      let mut state = self.0.lock().unwrap();
      state.0 += 1;
      state.1.map_or(Ok(()), |code| Err(Error::new(code, "no")))
    }
  }

  fn rig() -> (Core, Memory, Finger) {
    let (vault, finger) = (Memory::default(), Finger(Arc::new(Mutex::new((0, None)))));
    (Core::new(Box::new(vault.clone()), Box::new(finger.clone())), vault, finger)
  }

  fn challenge() -> String {
    B64.encode([7u8; 32])
  }

  fn verifies(spki: &[u8], prefix: &[u8], signature: &str) -> bool {
    let key = VerifyingKey::from_sec1_bytes(&spki[SPKI_P256.len()..]).unwrap();
    let der = Signature::from_der(&B64.decode(signature).unwrap()).unwrap();
    key.verify(&message(prefix, &[7u8; 32]), &der).is_ok()
  }

  #[test]
  fn enrolling_proves_possession_under_the_enroll_prefix_and_needs_no_prompt() {
    let (core, _, finger) = rig();
    let enrolled = core.enroll(challenge(), None).unwrap();
    let spki = B64.decode(&enrolled.public_key).unwrap();
    assert_eq!(spki.len(), 91);
    assert_eq!(enrolled.key_id, B64.encode(Sha256::digest(&spki)));
    assert!(enrolled.attestation.is_empty());
    assert_eq!(enrolled.attestation_kind.as_deref(), Some("macos-software"));
    assert!(verifies(&spki, ENROLL_PREFIX, enrolled.signature.as_deref().unwrap()));
    assert!(!verifies(&spki, ASSERT_PREFIX, enrolled.signature.as_deref().unwrap()));
    assert_eq!(finger.0.lock().unwrap().0, 0);
  }

  #[test]
  fn sign_prompts_once_and_signs_only_the_assert_or_approve_message() {
    let (core, _, finger) = rig();
    let enrolled = core.enroll(challenge(), None).unwrap();
    let spki = B64.decode(&enrolled.public_key).unwrap();
    let asserted = core.sign(challenge(), None, None).unwrap();
    let approved = core.sign_approval(challenge(), None, None).unwrap();
    assert_eq!((asserted.key_id.as_str(), approved.key_id.as_str()), (enrolled.key_id.as_str(), enrolled.key_id.as_str()));
    assert!(verifies(&spki, ASSERT_PREFIX, &asserted.signature));
    assert!(verifies(&spki, APPROVE_PREFIX, &approved.signature));
    assert!(!verifies(&spki, ASSERT_PREFIX, &approved.signature));
    assert_eq!(finger.0.lock().unwrap().0, 2);
  }

  #[test]
  fn a_refused_prompt_signs_nothing_and_says_why() {
    let (core, _, finger) = rig();
    core.enroll(challenge(), None).unwrap();
    for code in [Code::Cancelled, Code::Lockout] {
      finger.0.lock().unwrap().1 = Some(code);
      assert_eq!(core.sign(challenge(), None, None).unwrap_err().code, code);
    }
  }

  #[test]
  fn each_label_keeps_its_own_key_and_forget_drops_only_that_one() {
    let (core, _, _) = rig();
    let one = core.enroll(challenge(), Some("domain:a".into())).unwrap();
    let two = core.enroll(challenge(), Some("domain:b".into())).unwrap();
    assert_ne!(one.key_id, two.key_id);
    assert_eq!(core.status(Some("domain:a".into()), false).unwrap().key_id.as_deref(), Some(one.key_id.as_str()));
    core.forget(Some("domain:a".into())).unwrap();
    assert!(!core.status(Some("domain:a".into()), false).unwrap().enrolled);
    assert!(core.status(Some("domain:b".into()), false).unwrap().enrolled);
    // Enrolling again replaces the label's key.
    let again = core.enroll(challenge(), Some("domain:b".into())).unwrap();
    assert_ne!(again.key_id, two.key_id);
  }

  #[test]
  fn a_missing_key_reads_as_invalidated_and_a_status_never_prompts() {
    let (core, _, finger) = rig();
    assert_eq!(core.sign(challenge(), None, None).unwrap_err().code, Code::Invalidated);
    let status = core.status(None, false).unwrap();
    assert!(!status.enrolled && status.key_id.is_none());
    core.enroll(challenge(), None).unwrap();
    assert!(core.status(None, false).unwrap().enrolled);
    assert_eq!(finger.0.lock().unwrap().0, 0);
  }

  #[test]
  fn a_bad_challenge_or_prompt_is_refused_before_any_prompt() {
    let (core, _, finger) = rig();
    core.enroll(challenge(), None).unwrap();
    for bad in ["", "%%%", &B64.encode([1u8; 8]), &B64.encode([1u8; 65])] {
      assert_eq!(core.sign(bad.into(), None, None).unwrap_err().code, Code::Other);
      assert_eq!(core.enroll(bad.into(), Some("x".into())).unwrap_err().code, Code::Other);
    }
    assert_eq!(core.sign(challenge(), Some("x".repeat(65)), None).unwrap_err().code, Code::Other);
    assert_eq!(finger.0.lock().unwrap().0, 0);
  }

  #[test]
  fn an_unreadable_stored_key_is_an_error_not_an_empty_status() {
    let (core, vault, _) = rig();
    vault.put("default", &[1, 2, 3]).unwrap();
    assert_eq!(core.status(None, false).unwrap_err().code, Code::Other);
  }

  /// A key enrolled before an app update, in the app that runs after it.
  fn updated() -> (Core, Memory, Finger) {
    let (core, vault, finger) = rig();
    core.enroll(challenge(), None).unwrap();
    vault.update_app();
    let core = Core::new(Box::new(vault.clone()), Box::new(finger.clone()));
    (core, vault, finger)
  }

  fn touches(finger: &Finger) -> u32 {
    finger.0.lock().unwrap().0
  }

  // COI-4784: one click drew the password, the password, Touch ID and the password.
  #[test]
  fn the_first_unlock_after_an_update_shows_one_dialog_and_later_ones_only_touch_id() {
    let (core, vault, finger) = updated();
    let drawn = core.status(None, false).unwrap();
    assert!(drawn.enrolled && drawn.key_id.is_none());
    assert_eq!(vault.shown(), 0, "drawing the page shows no dialog");
    // What one click does: read the id, sign, redraw.
    for click in 1..=2 {
      let id = core.status(None, true).unwrap().key_id.unwrap();
      assert_eq!(core.sign(challenge(), None, None).unwrap().key_id, id);
      assert!(core.status(None, false).unwrap().enrolled);
      assert_eq!((vault.shown(), touches(&finger)), (1, click - 1));
    }
  }

  #[test]
  fn an_approval_asks_touch_id_even_after_the_password() {
    let (core, vault, finger) = updated();
    core.status(None, true).unwrap();
    core.sign_approval(challenge(), None, None).unwrap();
    assert_eq!((vault.shown(), touches(&finger)), (1, 1));
  }

  #[test]
  fn a_password_typed_for_a_signature_that_never_came_does_not_carry_over() {
    let (core, _, finger) = updated();
    core.status(None, true).unwrap();
    core.status(None, false).unwrap();
    core.sign(challenge(), None, None).unwrap();
    assert_eq!(touches(&finger), 1);
  }

  #[test]
  fn a_dismissed_password_dialog_signs_nothing_and_says_so() {
    let (core, vault, finger) = updated();
    vault.dialogs.lock().unwrap().1 = true;
    assert_eq!(core.status(None, true).unwrap_err().code, Code::Cancelled);
    assert_eq!(core.sign(challenge(), None, None).unwrap_err().code, Code::Cancelled);
    assert_eq!(touches(&finger), 0);
  }
}
