//! An Android Keystore signing key behind BiometricPrompt, called from the aterm page.
//! Shapes: tooling-aterm-client/references/android-devicekey.md, pinned by the tests.

use tauri::{
  Manager, Runtime,
  plugin::{Builder, TauriPlugin},
};

// The pure halves of the Mac code also build under test, so Linux can check them.
#[cfg(target_os = "macos")]
mod chip;
mod commands;
#[cfg(any(target_os = "macos", all(test, unix)))]
mod core;
#[cfg(desktop)]
mod desktop;
#[cfg(any(target_os = "macos", all(test, unix)))]
mod enclave;
mod error;
#[cfg(any(target_os = "macos", all(test, unix)))]
mod files;
#[cfg(target_os = "macos")]
mod mac;
#[cfg(mobile)]
mod mobile;
mod models;
#[cfg(any(target_os = "macos", all(test, unix)))]
mod session;
#[cfg(windows)]
mod windows;

#[cfg(desktop)]
use desktop::DeviceKey;
#[cfg(mobile)]
use mobile::DeviceKey;

pub use error::{Code, Error, Result};
pub use models::{Biometric, Enrolled, Session, Signed, Status};

/// Extensions to [`tauri::App`] and [`tauri::AppHandle`] for the device key.
pub trait DeviceKeyExt<R: Runtime> {
  fn devicekey(&self) -> &DeviceKey<R>;
}

impl<R: Runtime, T: Manager<R>> DeviceKeyExt<R> for T {
  fn devicekey(&self) -> &DeviceKey<R> {
    self.state::<DeviceKey<R>>().inner()
  }
}

pub fn init<R: Runtime>() -> TauriPlugin<R> {
  Builder::new("devicekey")
    .invoke_handler(tauri::generate_handler![
      commands::status,
      commands::enroll,
      commands::sign,
      commands::sign_approval,
      commands::forget,
      commands::session_read,
      commands::session_write,
      commands::session_clear,
      commands::resume_read,
      commands::resume_write,
      commands::resume_clear
    ])
    .setup(|app, api| {
      #[cfg(mobile)]
      let devicekey = mobile::init(app, api)?;
      #[cfg(desktop)]
      let devicekey = desktop::init(app, api)?;
      app.manage(devicekey);
      Ok(())
    })
    .build()
}
