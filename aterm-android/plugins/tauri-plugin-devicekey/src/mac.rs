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
const SESSION_SERVICE: &str = "dev.coilyco.treehouse.session";
pub const SESSION_ACCOUNT: &str = "refresh-token";
const ITEM_NOT_FOUND: i32 = -25300;

// LAError codes the page switches on. The rest read as `other`.
const LA_PASSCODE_NOT_SET: isize = -5;
const LA_BIOMETRY_LOCKOUT: isize = -8;
const LA_CANCELLED: [isize; 3] = [-2, -4, -9];

/// The login keychain, or a keychain of a test's own so no test touches the person's.
pub struct Keychain {
  chain: Option<SecKeychain>,
  service: &'static str,
}

impl Keychain {
  pub fn login() -> Self {
    Self { chain: None, service: SERVICE }
  }

  /// The stored sign-in's own items, apart from the keys.
  pub fn login_session() -> Self {
    Self { chain: None, service: SESSION_SERVICE }
  }

  #[cfg(test)]
  pub fn at(keychain: SecKeychain) -> Self {
    Self { chain: Some(keychain), service: SERVICE }
  }

  fn open(&self) -> Result<SecKeychain> {
    match &self.chain {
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
    match self.open()?.find_generic_password(self.service, account) {
      Ok((password, _)) => Ok(Some(password.to_vec())),
      Err(error) if error.code() == ITEM_NOT_FOUND => Ok(None),
      Err(error) => Err(keychain_error(error)),
    }
  }

  fn put(&self, account: &str, key: &[u8]) -> Result<()> {
    self.open()?.set_generic_password(self.service, account, key).map_err(keychain_error)
  }

  fn delete(&self, account: &str) -> Result<()> {
    match self.open()?.find_generic_password(self.service, account) {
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
    throwaway_named("key")
  }

  fn throwaway_named(name: &str) -> (Keychain, std::path::PathBuf) {
    let dir = std::env::temp_dir().join(format!("devicekey-test-{name}-{}", std::process::id()));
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

  // The same account under another service is another item (COI-4667).
  #[test]
  fn the_stored_sign_in_keeps_to_items_of_its_own() {
    let (keys, dir) = throwaway_named("session");
    let session = Keychain { chain: keys.chain.clone(), service: SESSION_SERVICE };
    session.put(SESSION_ACCOUNT, b"sess_token").unwrap();
    assert_eq!(keys.get(SESSION_ACCOUNT).unwrap(), None);
    assert_eq!(session.get(SESSION_ACCOUNT).unwrap(), Some(b"sess_token".to_vec()));
    session.delete(SESSION_ACCOUNT).unwrap();
    assert_eq!(session.get(SESSION_ACCOUNT).unwrap(), None);
    let _ = std::fs::remove_dir_all(dir);
  }
}
