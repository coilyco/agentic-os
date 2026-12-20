use std::marker::PhantomData;
#[cfg(target_os = "macos")]
use std::path::Path;

#[cfg(target_os = "macos")]
use tauri::Manager;
use tauri::{AppHandle, Runtime, plugin::PluginApi};

use crate::error::Result;
use crate::models::{Enrolled, Session, Signed, Status};

#[cfg(not(target_os = "macos"))]
use crate::error::{Code, Error};
#[cfg(not(target_os = "macos"))]
use crate::models::Biometric;
#[cfg(target_os = "macos")]
use crate::{
  chip,
  core::Core,
  enclave::EnclaveKeys,
  error::{Code, Error},
  mac,
  session::{RESUME_ACCOUNT, SignIn},
};
#[cfg(windows)]
use crate::windows;

/// The file in the app's data folder whose presence switches on the sign-in file and
/// the Secure Enclave key. Off without it (COI-5009).
#[cfg(target_os = "macos")]
const SWITCH: &str = "enclave-sign-in";

pub fn init<R: Runtime, C: serde::de::DeserializeOwned>(
  app: &AppHandle<R>,
  _api: PluginApi<R, C>,
) -> Result<DeviceKey<R>> {
  #[cfg(target_os = "macos")]
  {
    let dir = app.path().app_data_dir().map_err(|error| Error::new(Code::Other, format!("no data folder: {error}")))?;
    Ok(DeviceKey::new(&dir))
  }
  #[cfg(not(target_os = "macos"))]
  {
    let _ = app;
    Ok(DeviceKey::new())
  }
}

/// A Mac holds a software key behind Touch ID (`core.rs`), other desktops answer
/// unsupported. Windows still keeps the sign-in. `fn() -> R` keeps it Send and Sync.
pub struct DeviceKey<R: Runtime> {
  #[cfg(target_os = "macos")]
  core: Core,
  #[cfg(target_os = "macos")]
  enclave: EnclaveKeys,
  #[cfg(target_os = "macos")]
  switched_on: bool,
  #[cfg(target_os = "macos")]
  sign_in: SignIn,
  #[cfg(target_os = "macos")]
  resume: SignIn,
  _runtime: PhantomData<fn() -> R>,
}

#[cfg(target_os = "macos")]
impl<R: Runtime> DeviceKey<R> {
  // The switch is read once, so flipping it waits for the next launch.
  fn new(dir: &Path) -> Self {
    let switched_on = dir.join(SWITCH).exists();
    Self {
      core: Core::new(Box::new(mac::Keychain::login()), Box::new(mac::TouchId)),
      enclave: EnclaveKeys::new(Box::new(chip::Enclave::asking()), dir.join("enclave-keys")),
      switched_on,
      sign_in: SignIn::new(Box::new(mac::Keychain::login_session()), dir.join("session-token"), switched_on),
      resume: SignIn::named(Box::new(mac::Keychain::login_session()), RESUME_ACCOUNT, dir.join("resume-proof"), switched_on),
      _runtime: PhantomData,
    }
  }

  pub fn status(&self, label: Option<String>, for_use: bool) -> Result<Status> {
    if self.switched_on { self.enclave.status(label) } else { self.core.status(label, for_use) }
  }

  pub fn enroll(&self, challenge: String, label: Option<String>) -> Result<Enrolled> {
    if self.switched_on { self.enclave.enroll(challenge, label) } else { self.core.enroll(challenge, label) }
  }

  pub fn sign(&self, challenge: String, prompt: Option<String>, label: Option<String>) -> Result<Signed> {
    if self.switched_on { self.enclave.sign(challenge, prompt, label) } else { self.core.sign(challenge, prompt, label) }
  }

  pub fn sign_approval(&self, challenge: String, prompt: Option<String>, label: Option<String>) -> Result<Signed> {
    if self.switched_on {
      self.enclave.sign_approval(challenge, prompt, label)
    } else {
      self.core.sign_approval(challenge, prompt, label)
    }
  }

  /// Drops both kinds of key, so none lingers on the side that is switched out.
  pub fn forget(&self, label: Option<String>) -> Result<()> {
    self.enclave.forget(label.clone())?;
    self.core.forget(label)
  }

  pub fn session_read(&self) -> Result<Session> {
    Ok(Session { value: self.sign_in.read()? })
  }

  pub fn session_write(&self, value: String) -> Result<()> {
    self.sign_in.write(&value)
  }

  pub fn session_clear(&self) -> Result<()> {
    self.sign_in.clear()
  }

  pub fn resume_read(&self) -> Result<Session> {
    Ok(Session { value: self.resume.read()? })
  }

  pub fn resume_write(&self, value: String) -> Result<()> {
    self.resume.write(&value)
  }

  pub fn resume_clear(&self) -> Result<()> {
    self.resume.clear()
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

  pub fn resume_read(&self) -> Result<Session> {
    Ok(Session { value: windows::read(windows::RESUME_TARGET)? })
  }

  pub fn resume_write(&self, value: String) -> Result<()> {
    windows::write(windows::RESUME_TARGET, &value)
  }

  pub fn resume_clear(&self) -> Result<()> {
    windows::delete(windows::RESUME_TARGET)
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

  pub fn resume_read(&self) -> Result<Session> {
    Ok(Session { value: None })
  }

  pub fn resume_write(&self, _value: String) -> Result<()> {
    Ok(())
  }

  pub fn resume_clear(&self) -> Result<()> {
    Ok(())
  }
}
