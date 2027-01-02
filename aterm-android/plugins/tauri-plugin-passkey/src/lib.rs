//! The coilyco.dev passkey assertion through Android's Credential Manager (COI-6530).
//! Contract: tooling-aterm-client/references/android-passkey.md.

use tauri::{
  Manager, Runtime,
  plugin::{Builder, TauriPlugin},
};

mod commands;
#[cfg(desktop)]
mod desktop;
mod error;
#[cfg(mobile)]
mod mobile;
mod models;

#[cfg(desktop)]
use desktop::Passkey;
#[cfg(mobile)]
use mobile::Passkey;

pub use error::{Error, Result};
pub use models::Assertion;

/// Extensions to [`tauri::App`] and [`tauri::AppHandle`] for the passkey.
pub trait PasskeyExt<R: Runtime> {
  fn passkey(&self) -> &Passkey<R>;
}

impl<R: Runtime, T: Manager<R>> PasskeyExt<R> for T {
  fn passkey(&self) -> &Passkey<R> {
    self.state::<Passkey<R>>().inner()
  }
}

pub fn init<R: Runtime>() -> TauriPlugin<R> {
  Builder::new("passkey")
    .invoke_handler(tauri::generate_handler![commands::get])
    .setup(|app, api| {
      #[cfg(mobile)]
      let passkey = mobile::init(app, api)?;
      #[cfg(desktop)]
      let passkey = desktop::init(app, api)?;
      app.manage(passkey);
      Ok(())
    })
    .build()
}
