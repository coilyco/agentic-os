//! The Secure Enclave behind [`Chip`], through `swift/enclave.swift`.

use std::ffi::{CStr, CString, c_char};

use crate::enclave::Chip;
use crate::error::{Code, Error, Result};
use crate::models::Biometric;

unsafe extern "C" {
  fn treehouse_enclave_readiness() -> i32;
  fn treehouse_enclave_create(presence: bool, out: *mut u8, capacity: usize) -> isize;
  fn treehouse_enclave_public(blob: *const u8, blob_len: usize, out: *mut u8, capacity: usize) -> isize;
  fn treehouse_enclave_sign(blob: *const u8, blob_len: usize, message: *const u8, message_len: usize, reason: *const c_char, out: *mut u8, capacity: usize) -> isize;
}

// A key blob is about 300 bytes, a point 65 and a signature 72.
const ROOM: usize = 1024;

// A negative answer is a closed set. The last one leaves its detail in the buffer.
fn answer(call: impl FnOnce(*mut u8, usize) -> isize) -> Result<Vec<u8>> {
  let mut out = vec![0u8; ROOM];
  let got = call(out.as_mut_ptr(), out.len());
  match usize::try_from(got) {
    Ok(length) => {
      out.truncate(length);
      Ok(out)
    }
    Err(_) => Err(match got {
      -1 => Error::new(Code::Cancelled, "the prompt was dismissed"),
      -2 => Error::new(Code::Lockout, "Touch ID is locked out"),
      _ => {
        let detail = CStr::from_bytes_until_nul(&out).map(|each| each.to_string_lossy().into_owned()).unwrap_or_default();
        Error::new(Code::Other, format!("secure enclave: {detail}"))
      }
    }),
  }
}

pub struct Enclave {
  // Off only in tests, which have nobody to touch the sensor.
  presence: bool,
}

impl Enclave {
  pub fn asking() -> Self {
    Self { presence: true }
  }
}

impl Chip for Enclave {
  fn readiness(&self) -> Biometric {
    match unsafe { treehouse_enclave_readiness() } {
      0 => Biometric::Ready,
      1 => Biometric::NoneEnrolled,
      _ => Biometric::Unsupported,
    }
  }

  fn create(&self) -> Result<Vec<u8>> {
    answer(|out, room| unsafe { treehouse_enclave_create(self.presence, out, room) })
  }

  fn public_point(&self, blob: &[u8]) -> Result<Vec<u8>> {
    answer(|out, room| unsafe { treehouse_enclave_public(blob.as_ptr(), blob.len(), out, room) })
  }

  fn sign(&self, blob: &[u8], message: &[u8], reason: &str) -> Result<Vec<u8>> {
    let reason = CString::new(reason.replace('\0', " ")).unwrap_or_default();
    answer(|out, room| unsafe {
      treehouse_enclave_sign(blob.as_ptr(), blob.len(), message.as_ptr(), message.len(), reason.as_ptr(), out, room)
    })
  }
}

#[cfg(test)]
mod tests {
  use super::*;
  use p256::ecdsa::{Signature, VerifyingKey, signature::Verifier};

  // Shows no dialog. Needs a real Mac, and skips on one with no Enclave.
  #[test]
  fn the_chip_makes_keys_and_its_signature_verifies() {
    let unasked = Enclave { presence: false };
    if unasked.readiness() != Biometric::Ready {
      eprintln!("no Secure Enclave here, skipped");
      return;
    }
    let blob = match unasked.create() {
      Ok(blob) => blob,
      // errSecInteractionNotAllowed: no desktop session, or the screen is locked.
      Err(error) if error.message.ends_with("-25308") => {
        eprintln!("the Secure Enclave is closed to this session, skipped");
        return;
      }
      Err(error) => panic!("{error:?}"),
    };
    let point = unasked.public_point(&blob).unwrap();
    assert_eq!(point.len(), 65);
    let signed = unasked.sign(&blob, b"message", "test").unwrap();
    let key = VerifyingKey::from_sec1_bytes(&point).unwrap();
    key.verify(b"message", &Signature::from_der(&signed).unwrap()).unwrap();
    let guarded = Enclave::asking();
    assert_eq!(guarded.public_point(&guarded.create().unwrap()).unwrap().len(), 65);
    assert!(unasked.public_point(b"not a key").is_err());
    eprintln!("Secure Enclave round trip ran");
  }
}
