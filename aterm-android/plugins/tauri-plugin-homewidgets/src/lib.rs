//! Home-screen widgets, called from the aterm page. Android only.
//! Shapes: tooling-aterm-client/references/widgets.md.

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
use desktop::HomeWidgets;
#[cfg(mobile)]
use mobile::HomeWidgets;

pub use error::{Error, Result};
pub use models::Pinned;

/// Extensions to [`tauri::App`] and [`tauri::AppHandle`] for the home screen.
pub trait HomeWidgetsExt<R: Runtime> {
  fn homewidgets(&self) -> &HomeWidgets<R>;
}

impl<R: Runtime, T: Manager<R>> HomeWidgetsExt<R> for T {
  fn homewidgets(&self) -> &HomeWidgets<R> {
    self.state::<HomeWidgets<R>>().inner()
  }
}

pub fn init<R: Runtime>() -> TauriPlugin<R> {
  Builder::new("homewidgets")
    .invoke_handler(tauri::generate_handler![commands::sync, commands::pin])
    .setup(|app, api| {
      #[cfg(mobile)]
      let homewidgets = mobile::init(app, api)?;
      #[cfg(desktop)]
      let homewidgets = desktop::init(app, api)?;
      app.manage(homewidgets);
      Ok(())
    })
    .build()
}
