//! What only the Windows app does. See tooling-aterm-client/references/windows.md.

use tauri::{AppHandle, Manager};
use tauri_plugin_systembrowser::SystemBrowserExt;
use tauri_plugin_updater::UpdaterExt;

/// Windows starts the app again to deliver a sign-in return, so bring this one forward.
pub fn second_launch(app: &AppHandle, args: &[String]) {
  app.systembrowser().arrived(args);
  if let Some(window) = app.get_webview_window("main") {
    let _ = window.unminimize();
    let _ = window.set_focus();
  }
}

/// Only at launch: an install ends the app, and the sign-in is not kept on Windows yet.
pub fn update_at_launch(app: AppHandle) {
  tauri::async_runtime::spawn(async move {
    if let Err(error) = update(app).await {
      eprintln!("update check failed: {error}");
    }
  });
}

async fn update(app: AppHandle) -> tauri_plugin_updater::Result<()> {
  match app.updater()?.check().await? {
    Some(found) => found.download_and_install(|_, _| {}, || {}).await,
    None => Ok(()),
  }
}
