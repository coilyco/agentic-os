//! The typing key in the Mac's Secure Enclave, once switched on. The private half never
//! leaves the chip, which asks Touch ID or the password at each signature.

use std::path::PathBuf;

use base64::{Engine as _, engine::general_purpose::URL_SAFE_NO_PAD as B64};

use crate::core::{APPROVE_PREFIX, ASSERT_PREFIX, ENROLL_PREFIX, SOFTWARE_KIND};
use crate::core::{account, check_prompt, decode_challenge, key_id, message, spki_of};
use crate::error::{Code, Error, Result};
use crate::files;
use crate::models::{Biometric, Enrolled, Signed, Status};

/// The chip. A key is held outside it only as a blob this Mac's chip alone can open.
pub trait Chip: Send + Sync {
  fn readiness(&self) -> Biometric;
  fn create(&self) -> Result<Vec<u8>>;
  /// The uncompressed public point. Shows no prompt.
  fn public_point(&self, blob: &[u8]) -> Result<Vec<u8>>;
  /// DER ECDSA over SHA-256 of `message`, after the person answers the chip's prompt.
  fn sign(&self, blob: &[u8], message: &[u8], reason: &str) -> Result<Vec<u8>>;
}

pub struct EnclaveKeys {
  chip: Box<dyn Chip>,
  dir: PathBuf,
}

impl EnclaveKeys {
  pub fn new(chip: Box<dyn Chip>, dir: PathBuf) -> Self {
    Self { chip, dir }
  }

  // Encoded, so no label can name a path.
  fn path(&self, label: &Option<String>) -> PathBuf {
    self.dir.join(B64.encode(account(label)))
  }

  pub fn status(&self, label: Option<String>) -> Result<Status> {
    let biometric = self.chip.readiness();
    let Some(blob) = files::read(&self.path(&label))? else {
      return Ok(Status { enrolled: false, key_id: None, biometric });
    };
    Ok(match self.chip.public_point(&blob) {
      Ok(point) => Status { enrolled: true, key_id: Some(key_id(&spki_of(&point))), biometric },
      // Another Mac's file, or a reset chip: only a new enrollment helps.
      Err(_) => Status { enrolled: true, key_id: None, biometric: Biometric::Invalidated },
    })
  }

  /// Unlike the software key, proving possession takes one prompt.
  pub fn enroll(&self, challenge: String, label: Option<String>) -> Result<Enrolled> {
    let challenge = decode_challenge(&challenge)?;
    let blob = self.chip.create()?;
    let spki = spki_of(&self.chip.public_point(&blob)?);
    let proof = self.chip.sign(&blob, &message(ENROLL_PREFIX, &challenge), "set up this Mac's key")?;
    // Written last, so a dismissed prompt leaves the key that was there.
    files::write(&self.path(&label), &blob)?;
    Ok(Enrolled {
      key_id: key_id(&spki),
      public_key: B64.encode(&spki),
      attestation: Vec::new(),
      // The daemon and page take no other kind, and nothing attests the chip to them.
      attestation_kind: Some(SOFTWARE_KIND.into()),
      signature: Some(B64.encode(proof)),
    })
  }

  fn sign_under(&self, prefix: &[u8], challenge: String, reason: &str, label: Option<String>) -> Result<Signed> {
    let challenge = decode_challenge(&challenge)?;
    let Some(blob) = files::read(&self.path(&label))? else {
      return Err(Error::new(Code::Invalidated, "this Mac holds no device key for that host, enroll again"));
    };
    let spki = spki_of(&self.chip.public_point(&blob)?);
    let signed = self.chip.sign(&blob, &message(prefix, &challenge), reason)?;
    Ok(Signed { key_id: key_id(&spki), signature: B64.encode(signed) })
  }

  pub fn sign(&self, challenge: String, prompt: Option<String>, label: Option<String>) -> Result<Signed> {
    check_prompt(&prompt)?;
    self.sign_under(ASSERT_PREFIX, challenge, prompt.as_deref().unwrap_or("Unlock Treehouse"), label)
  }

  pub fn sign_approval(&self, challenge: String, prompt: Option<String>, label: Option<String>) -> Result<Signed> {
    check_prompt(&prompt)?;
    self.sign_under(APPROVE_PREFIX, challenge, prompt.as_deref().unwrap_or("Approve on Treehouse"), label)
  }

  pub fn forget(&self, label: Option<String>) -> Result<()> {
    files::remove(&self.path(&label))
  }
}

#[cfg(test)]
mod tests {
  use super::*;
  use p256::ecdsa::{Signature, SigningKey, VerifyingKey, signature::Signer, signature::Verifier};
  use p256::elliptic_curve::Generate;
  use std::sync::{Arc, Mutex};

  /// A chip in memory: the blob is the key, and each signature is one prompt.
  #[derive(Clone, Default)]
  struct Fake(Arc<Mutex<(Vec<String>, bool)>>);

  impl Chip for Fake {
    fn readiness(&self) -> Biometric {
      Biometric::Ready
    }
    fn create(&self) -> Result<Vec<u8>> {
      Ok(SigningKey::generate().to_bytes().to_vec())
    }
    fn public_point(&self, blob: &[u8]) -> Result<Vec<u8>> {
      let key = SigningKey::from_slice(blob).map_err(|_| Error::new(Code::Other, "not this chip's"))?;
      Ok(key.verifying_key().to_sec1_point(false).as_bytes().to_vec())
    }
    fn sign(&self, blob: &[u8], message: &[u8], reason: &str) -> Result<Vec<u8>> {
      let mut state = self.0.lock().unwrap();
      state.0.push(reason.into());
      if state.1 {
        return Err(Error::new(Code::Cancelled, "the prompt was dismissed"));
      }
      let signed: Signature = SigningKey::from_slice(blob).unwrap().sign(message);
      Ok(signed.to_der().as_bytes().to_vec())
    }
  }

  fn rig(name: &str) -> (EnclaveKeys, Fake) {
    let dir = std::env::temp_dir().join(format!("devicekey-enclave-{name}-{}", std::process::id()));
    let _ = std::fs::remove_dir_all(&dir);
    let chip = Fake::default();
    (EnclaveKeys::new(Box::new(chip.clone()), dir), chip)
  }

  fn challenge() -> String {
    B64.encode([7u8; 32])
  }

  fn verifies(public_key: &str, prefix: &[u8], signature: &str) -> bool {
    let spki = B64.decode(public_key).unwrap();
    let key = VerifyingKey::from_sec1_bytes(&spki[spki.len() - 65..]).unwrap();
    let der = Signature::from_der(&B64.decode(signature).unwrap()).unwrap();
    key.verify(&message(prefix, &[7u8; 32]), &der).is_ok()
  }

  #[test]
  fn enrolling_and_signing_prompt_once_each_over_the_same_messages() {
    let (keys, chip) = rig("sign");
    assert!(!keys.status(None).unwrap().enrolled);
    let enrolled = keys.enroll(challenge(), None).unwrap();
    assert_eq!(enrolled.attestation_kind.as_deref(), Some("macos-software"));
    assert!(verifies(&enrolled.public_key, ENROLL_PREFIX, enrolled.signature.as_deref().unwrap()));
    let status = keys.status(None).unwrap();
    assert_eq!((status.enrolled, status.key_id), (true, Some(enrolled.key_id.clone())));
    let signed = keys.sign(challenge(), None, None).unwrap();
    assert_eq!(signed.key_id, enrolled.key_id);
    assert!(verifies(&enrolled.public_key, ASSERT_PREFIX, &signed.signature));
    let approved = keys.sign_approval(challenge(), Some("Merge it".into()), None).unwrap();
    assert!(verifies(&enrolled.public_key, APPROVE_PREFIX, &approved.signature));
    assert_eq!(chip.0.lock().unwrap().0, ["set up this Mac's key", "Unlock Treehouse", "Merge it"]);
  }

  #[test]
  fn a_dismissed_enrollment_keeps_the_key_that_was_there() {
    let (keys, chip) = rig("dismissed");
    let first = keys.enroll(challenge(), None).unwrap();
    chip.0.lock().unwrap().1 = true;
    assert_eq!(keys.enroll(challenge(), None).unwrap_err().code, Code::Cancelled);
    assert_eq!(keys.status(None).unwrap().key_id, Some(first.key_id));
  }

  #[test]
  fn each_label_has_its_own_key_and_forget_drops_one() {
    let (keys, _) = rig("labels");
    let one = keys.enroll(challenge(), Some("../a".into())).unwrap();
    let two = keys.enroll(challenge(), Some("b".into())).unwrap();
    assert_ne!(one.key_id, two.key_id);
    keys.forget(Some("b".into())).unwrap();
    keys.forget(Some("b".into())).unwrap();
    assert_eq!(keys.sign(challenge(), None, Some("b".into())).unwrap_err().code, Code::Invalidated);
    assert!(keys.status(Some("../a".into())).unwrap().enrolled);
  }

  #[test]
  fn a_blob_the_chip_cannot_open_reads_as_invalidated() {
    let (keys, _) = rig("foreign");
    files::write(&keys.path(&None), b"another Mac's").unwrap();
    assert_eq!(keys.status(None).unwrap().biometric, Biometric::Invalidated);
  }
}
