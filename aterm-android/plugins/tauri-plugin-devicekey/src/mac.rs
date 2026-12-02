//! The two Mac pieces under [`Core`](crate::core::Core): key bytes in a keychain
//! password item, and Touch ID or the login password as the prompt.

use std::sync::mpsc;

use block2::RcBlock;
use objc2::runtime::Bool;
use objc2_foundation::{NSError, NSString};
use objc2_local_authentication::{LAContext, LAPolicy};
use security_framework::os::macos::keychain::SecKeychain;

use crate::core::{Gate, Vault};
use crate::error::{Code, Error, Result};
use crate::models::Biometric;

const SERVICE: &str = "dev.coilyco.treehouse.devicekey";
const ITEM_NOT_FOUND: i32 = -25300;

// LAError codes the page switches on. The rest read as `other`.
const LA_PASSCODE_NOT_SET: isize = -5;
const LA_BIOMETRY_LOCKOUT: isize = -8;
const LA_CANCELLED: [isize; 3] = [-2, -4, -9];

/// The login keychain, or a keychain of a test's own so no test touches the person's.
pub struct Keychain(Option<SecKeychain>);

impl Keychain {
  pub fn login() -> Self {
    Self(None)
  }

  #[cfg(test)]
  pub fn at(keychain: SecKeychain) -> Self {
    Self(Some(keychain))
  }

  fn open(&self) -> Result<SecKeychain> {
    match &self.0 {
      Some(keychain) => Ok(keychain.clone()),
      None => SecKeychain::default().map_err(keychain_error),
    }
  }
}

fn keychain_error(error: security_framework::base::Error) -> Error {
  Error::new(Code::Other, format!("keychain: {error}"))
}

impl Vault for Keychain {
  fn get(&self, account: &str) -> Result<Option<Vec<u8>>> {
    match self.open()?.find_generic_password(SERVICE, account) {
      Ok((password, _)) => Ok(Some(password.to_vec())),
      Err(error) if error.code() == ITEM_NOT_FOUND => Ok(None),
      Err(error) => Err(keychain_error(error)),
    }
  }

  fn put(&self, account: &str, key: &[u8]) -> Result<()> {
    self.open()?.set_generic_password(SERVICE, account, key).map_err(keychain_error)
  }

  fn delete(&self, account: &str) -> Result<()> {
    match self.open()?.find_generic_password(SERVICE, account) {
      Ok((_, item)) => { item.delete(); Ok(()) },
      Err(error) if error.code() == ITEM_NOT_FOUND => Ok(()),
      Err(error) => Err(keychain_error(error)),
    }
  }
}

/// Touch ID, falling back to the login password, per `LAPolicyDeviceOwnerAuthentication`.
pub struct TouchId;

fn failure(error: &NSError) -> Error {
  let code = error.code();
  match code {
    LA_PASSCODE_NOT_SET => Error::new(Code::NoneEnrolled, "this Mac has no login password"),
    LA_BIOMETRY_LOCKOUT => Error::new(Code::Lockout, "Touch ID is locked out"),
    other if LA_CANCELLED.contains(&other) => Error::new(Code::Cancelled, "the prompt was dismissed"),
    other => Error::new(Code::Other, format!("local authentication failed ({other})")),
  }
}

impl Gate for TouchId {
  fn readiness(&self) -> Biometric {
    let context = unsafe { LAContext::new() };
    match unsafe { context.canEvaluatePolicy_error(LAPolicy::DeviceOwnerAuthentication) } {
      Ok(()) => Biometric::Ready,
      Err(error) if error.code() == LA_PASSCODE_NOT_SET => Biometric::NoneEnrolled,
      Err(_) => Biometric::Unsupported,
    }
  }

  fn confirm(&self, reason: &str) -> Result<()> {
    let context = unsafe { LAContext::new() };
    let (sender, receiver) = mpsc::channel();
    let reply = RcBlock::new(move |ok: Bool, error: *mut NSError| {
      let answer = match unsafe { error.as_ref() } {
        _ if ok.as_bool() => Ok(()),
        Some(error) => Err(failure(error)),
        None => Err(Error::new(Code::Other, "local authentication gave no answer")),
      };
      let _ = sender.send(answer);
    });
    unsafe {
      context.evaluatePolicy_localizedReason_reply(
        LAPolicy::DeviceOwnerAuthentication,
        &NSString::from_str(reason),
        &reply,
      );
    }
    receiver.recv().unwrap_or_else(|_| Err(Error::new(Code::Other, "the prompt never answered")))
  }
}

#[cfg(test)]
mod tests {
  use super::*;
  use security_framework::os::macos::keychain::CreateOptions;

  // A keychain of its own under the temp directory, never the person's login keychain.
  fn throwaway() -> (Keychain, std::path::PathBuf) {
    let dir = std::env::temp_dir().join(format!("devicekey-test-{}", std::process::id()));
    std::fs::create_dir_all(&dir).unwrap();
    let path = dir.join("test.keychain-db");
    let keychain = CreateOptions::new().password("test").create(&path).unwrap();
    (Keychain::at(keychain), dir)
  }

  #[test]
  fn a_key_rests_in_a_keychain_item_and_reads_back_whole() {
    let (vault, dir) = throwaway();
    assert_eq!(vault.get("default").unwrap(), None);
    vault.put("default", &[9u8; 32]).unwrap();
    vault.put("domain:x", &[8u8; 32]).unwrap();
    assert_eq!(vault.get("default").unwrap(), Some(vec![9u8; 32]));
    vault.put("default", &[7u8; 32]).unwrap();
    assert_eq!(vault.get("default").unwrap(), Some(vec![7u8; 32]));
    vault.delete("default").unwrap();
    vault.delete("default").unwrap();
    assert_eq!(vault.get("default").unwrap(), None);
    assert_eq!(vault.get("domain:x").unwrap(), Some(vec![8u8; 32]));
    let _ = std::fs::remove_dir_all(dir);
  }
}
