//! The Mac's device key. It is a P-256 key held as bytes in a vault and signed with in
//! this process, so it is software: a Touch ID or login password prompt gates each use
//! and nothing in hardware binds the key. The daemon admits it as `software` on the
//! strength of the terminal-minted code alone (COI-4187). Shapes: tooling-aterm-client/
//! references/mac-devicekey.md, pinned by the tests below.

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
const ASSERT_PREFIX: &[u8] = b"aterm-device-assert-v1";
const APPROVE_PREFIX: &[u8] = b"treehouse-approve-v1";
const ENROLL_PREFIX: &[u8] = b"aterm-device-enroll-v1";

/// SubjectPublicKeyInfo header for an uncompressed P-256 point, which follows it.
const SPKI_P256: [u8; 26] = [
  0x30, 0x59, 0x30, 0x13, 0x06, 0x07, 0x2a, 0x86, 0x48, 0xce, 0x3d, 0x02, 0x01, 0x06, 0x08, 0x2a, 0x86, 0x48,
  0xce, 0x3d, 0x03, 0x01, 0x07, 0x03, 0x42, 0x00,
];

/// Where the key bytes rest, one entry per label. Reading one never prompts.
pub trait Vault: Send + Sync {
  fn get(&self, account: &str) -> Result<Option<Vec<u8>>>;
  fn put(&self, account: &str, key: &[u8]) -> Result<()>;
  fn delete(&self, account: &str) -> Result<()>;
}

/// The person's answer to a prompt, one per signature.
pub trait Gate: Send + Sync {
  fn readiness(&self) -> Biometric;
  fn confirm(&self, reason: &str) -> Result<()>;
}

pub struct Core {
  vault: Box<dyn Vault>,
  gate: Box<dyn Gate>,
}

fn other(message: impl Into<String>) -> Error {
  Error::new(Code::Other, message)
}

/// The vault entry for a label, with one name for a call that sends none.
fn account(label: &Option<String>) -> &str {
  label.as_deref().filter(|each| !each.is_empty()).unwrap_or("default")
}

fn decode_challenge(challenge: &str) -> Result<Vec<u8>> {
  match B64.decode(challenge) {
    Ok(bytes) if (16..=64).contains(&bytes.len()) => Ok(bytes),
    _ => Err(other("challenge must be base64url, 16 to 64 bytes")),
  }
}

fn message(prefix: &[u8], challenge: &[u8]) -> Vec<u8> {
  [prefix, &[0], challenge].concat()
}

fn spki(key: &SigningKey) -> Vec<u8> {
  [&SPKI_P256[..], key.verifying_key().to_sec1_point(false).as_bytes()].concat()
}

fn key_id(spki: &[u8]) -> String {
  B64.encode(Sha256::digest(spki))
}

fn signature(key: &SigningKey, message: &[u8]) -> String {
  let signed: Signature = key.sign(message);
  B64.encode(signed.to_der().as_bytes())
}

impl Core {
  pub fn new(vault: Box<dyn Vault>, gate: Box<dyn Gate>) -> Self {
    Self { vault, gate }
  }

  fn load(&self, label: &Option<String>) -> Result<Option<SigningKey>> {
    let Some(bytes) = self.vault.get(account(label))? else { return Ok(None) };
    SigningKey::from_slice(&bytes).map(Some).map_err(|_| other("the stored key is unreadable, enroll again"))
  }

  pub fn status(&self, label: Option<String>) -> Result<Status> {
    let key = self.load(&label)?;
    Ok(Status { enrolled: key.is_some(), key_id: key.map(|each| key_id(&spki(&each))), biometric: self.gate.readiness() })
  }

  /// Makes the key, replacing the label's, and signs the challenge under the enroll
  /// prefix as proof of possession. No prompt: the terminal's code gates enrollment.
  pub fn enroll(&self, challenge: String, label: Option<String>) -> Result<Enrolled> {
    let challenge = decode_challenge(&challenge)?;
    let key = SigningKey::generate();
    self.vault.put(account(&label), &key.to_bytes())?;
    let spki = spki(&key);
    Ok(Enrolled {
      key_id: key_id(&spki),
      public_key: B64.encode(&spki),
      attestation: Vec::new(),
      attestation_kind: Some(SOFTWARE_KIND.into()),
      signature: Some(signature(&key, &message(ENROLL_PREFIX, &challenge))),
    })
  }

  fn sign_under(&self, prefix: &[u8], challenge: String, prompt: Option<String>, label: Option<String>) -> Result<Signed> {
    let challenge = decode_challenge(&challenge)?;
    if prompt.as_ref().is_some_and(|each| each.chars().count() > 64) {
      return Err(other("prompt is 64 characters at most"));
    }
    // A missing key reads as invalidated: the cure is the same, enroll again.
    let Some(key) = self.load(&label)? else {
      return Err(Error::new(Code::Invalidated, "this Mac holds no device key for that host, enroll again"));
    };
    self.gate.confirm(prompt.as_deref().unwrap_or("Unlock Treehouse"))?;
    Ok(Signed { key_id: key_id(&spki(&key)), signature: signature(&key, &message(prefix, &challenge)) })
  }

  pub fn sign(&self, challenge: String, prompt: Option<String>, label: Option<String>) -> Result<Signed> {
    self.sign_under(ASSERT_PREFIX, challenge, prompt, label)
  }

  pub fn sign_approval(&self, challenge: String, prompt: Option<String>, label: Option<String>) -> Result<Signed> {
    self.sign_under(APPROVE_PREFIX, challenge, Some(prompt.unwrap_or_else(|| "Approve on Treehouse".into())), label)
  }

  pub fn forget(&self, label: Option<String>) -> Result<()> {
    self.vault.delete(account(&label))
  }
}

#[cfg(test)]
mod tests {
  use super::*;
  use p256::ecdsa::{VerifyingKey, signature::Verifier};
  use std::collections::HashMap;
  use std::sync::{Arc, Mutex};

  #[derive(Clone, Default)]
  struct Memory(Arc<Mutex<HashMap<String, Vec<u8>>>>);

  impl Vault for Memory {
    fn get(&self, account: &str) -> Result<Option<Vec<u8>>> {
      Ok(self.0.lock().unwrap().get(account).cloned())
    }
    fn put(&self, account: &str, key: &[u8]) -> Result<()> {
      self.0.lock().unwrap().insert(account.into(), key.to_vec());
      Ok(())
    }
    fn delete(&self, account: &str) -> Result<()> {
      self.0.lock().unwrap().remove(account);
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
    assert_eq!(core.status(Some("domain:a".into())).unwrap().key_id.as_deref(), Some(one.key_id.as_str()));
    core.forget(Some("domain:a".into())).unwrap();
    assert!(!core.status(Some("domain:a".into())).unwrap().enrolled);
    assert!(core.status(Some("domain:b".into())).unwrap().enrolled);
    // Enrolling again replaces the label's key.
    let again = core.enroll(challenge(), Some("domain:b".into())).unwrap();
    assert_ne!(again.key_id, two.key_id);
  }

  #[test]
  fn a_missing_key_reads_as_invalidated_and_a_status_never_prompts() {
    let (core, _, finger) = rig();
    assert_eq!(core.sign(challenge(), None, None).unwrap_err().code, Code::Invalidated);
    let status = core.status(None).unwrap();
    assert!(!status.enrolled && status.key_id.is_none());
    core.enroll(challenge(), None).unwrap();
    assert!(core.status(None).unwrap().enrolled);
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
    assert_eq!(core.status(None).unwrap_err().code, Code::Other);
  }
}
