use std::marker::PhantomData;

use tauri::{AppHandle, Runtime, plugin::PluginApi};

use crate::error::Result;
use crate::models::{Enrolled, Session, Signed, Status};

#[cfg(not(target_os = "macos"))]
use crate::error::{Code, Error};
#[cfg(not(target_os = "macos"))]
use crate::models::Biometric;
#[cfg(target_os = "macos")]
use crate::{
  core::{Core, Vault},
  mac,
};
#[cfg(windows)]
use crate::windows;

pub fn init<R: Runtime, C: serde::de::DeserializeOwned>(
  _app: &AppHandle<R>,
  _api: PluginApi<R, C>,
) -> Result<DeviceKey<R>> {
  Ok(DeviceKey::new())
}

/// A Mac holds a software key behind Touch ID (`core.rs`), other desktops answer
/// unsupported. Windows still keeps the sign-in. `fn() -> R` keeps it Send and Sync.
pub struct DeviceKey<R: Runtime> {
  #[cfg(target_os = "macos")]
  core: Core,
  #[cfg(target_os = "macos")]
  session: mac::Keychain,
  _runtime: PhantomData<fn() -> R>,
}

#[cfg(target_os = "macos")]
impl<R: Runtime> DeviceKey<R> {
  fn new() -> Self {
    Self { core: Core::new(Box::new(mac::Keychain::login()), Box::new(mac::TouchId)), session: mac::Keychain::login_session(), _runtime: PhantomData }
  }

  pub fn status(&self, label: Option<String>, for_use: bool) -> Result<Status> {
    self.core.status(label, for_use)
  }

  pub fn enroll(&self, challenge: String, label: Option<String>) -> Result<Enrolled> {
    self.core.enroll(challenge, label)
  }

  pub fn sign(&self, challenge: String, prompt: Option<String>, label: Option<String>) -> Result<Signed> {
    self.core.sign(challenge, prompt, label)
  }

  pub fn sign_approval(&self, challenge: String, prompt: Option<String>, label: Option<String>) -> Result<Signed> {
    self.core.sign_approval(challenge, prompt, label)
  }

  pub fn forget(&self, label: Option<String>) -> Result<()> {
    self.core.forget(label)
  }

  pub fn session_read(&self) -> Result<Session> {
    let value = self.session.get(mac::SESSION_ACCOUNT)?.and_then(|bytes| String::from_utf8(bytes).ok());
    Ok(Session { value })
  }

  pub fn session_write(&self, value: String) -> Result<()> {
    self.session.put(mac::SESSION_ACCOUNT, value.as_bytes())
  }

  pub fn session_clear(&self) -> Result<()> {
    self.session.delete(mac::SESSION_ACCOUNT)
  }
}

#[cfg(not(target_os = "macos"))]
fn unsupported() -> Error {
  Error::new(Code::Unsupported, "a device key exists only in the Android app and the Mac app")
}

#[cfg(not(target_os = "macos"))]
impl<R: Runtime> DeviceKey<R> {
  fn new() -> Self {
    Self { _runtime: PhantomData }
  }

  pub fn status(&self, _label: Option<String>, _for_use: bool) -> Result<Status> {
    Ok(Status { enrolled: false, key_id: None, biometric: Biometric::Unsupported })
  }

  pub fn enroll(&self, _challenge: String, _label: Option<String>) -> Result<Enrolled> {
    Err(unsupported())
  }

  pub fn sign(&self, _challenge: String, _prompt: Option<String>, _label: Option<String>) -> Result<Signed> {
    Err(unsupported())
  }

  pub fn sign_approval(&self, _challenge: String, _prompt: Option<String>, _label: Option<String>) -> Result<Signed> {
    Err(unsupported())
  }

  pub fn forget(&self, _label: Option<String>) -> Result<()> {
    Ok(())
  }

}

#[cfg(windows)]
impl<R: Runtime> DeviceKey<R> {
  pub fn session_read(&self) -> Result<Session> {
    Ok(Session { value: windows::read(windows::SESSION_TARGET)? })
  }

  pub fn session_write(&self, value: String) -> Result<()> {
    windows::write(windows::SESSION_TARGET, &value)
  }

  pub fn session_clear(&self) -> Result<()> {
    windows::delete(windows::SESSION_TARGET)
  }
}

// No secure store here, so the app signs in on each launch.
#[cfg(not(any(target_os = "macos", windows)))]
impl<R: Runtime> DeviceKey<R> {
  pub fn session_read(&self) -> Result<Session> {
    Ok(Session { value: None })
  }

  pub fn session_write(&self, _value: String) -> Result<()> {
    Ok(())
  }

  pub fn session_clear(&self) -> Result<()> {
    Ok(())
  }
}
