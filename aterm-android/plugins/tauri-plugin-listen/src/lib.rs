//! Continuous speech recognition in a microphone foreground service, for the aterm page's
//! voice mode. Shapes: tooling-aterm-client/references/android-listen.md, test-pinned.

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
use desktop::Listen;
#[cfg(mobile)]
use mobile::Listen;

pub use error::{Error, Result};
pub use models::{Availability, Heard, Phrase};

/// Extensions to [`tauri::App`] and [`tauri::AppHandle`] for listening.
pub trait ListenExt<R: Runtime> {
  fn listen(&self) -> &Listen<R>;
}

impl<R: Runtime, T: Manager<R>> ListenExt<R> for T {
  fn listen(&self) -> &Listen<R> {
    self.state::<Listen<R>>().inner()
  }
}

pub fn init<R: Runtime>() -> TauriPlugin<R> {
  Builder::new("listen")
    .invoke_handler(tauri::generate_handler![commands::available, commands::start, commands::poll, commands::stop])
    .setup(|app, api| {
      #[cfg(mobile)]
      let listen = mobile::init(app, api)?;
      #[cfg(desktop)]
      let listen = desktop::init(app, api)?;
      app.manage(listen);
      Ok(())
    })
    .build()
}
