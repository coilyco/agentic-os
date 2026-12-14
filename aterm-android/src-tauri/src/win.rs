//! What only the Windows app does. See tooling-aterm-client/references/windows.md.

use std::{thread, time::Duration};

use tauri::{AppHandle, Manager};
use tauri_plugin_systembrowser::SystemBrowserExt;
use tauri_plugin_updater::UpdaterExt;
use windows_sys::Win32::System::SystemInformation::GetTickCount;
use windows_sys::Win32::UI::Input::KeyboardAndMouse::{GetLastInputInfo, LASTINPUTINFO};

/// An open app takes a release once it is left alone this long, as the Mac's does.
const IDLE_AFTER: Duration = Duration::from_secs(600);
const CHECK_EVERY: Duration = Duration::from_secs(900);

/// Windows starts the app again to deliver a sign-in return, so bring this one forward.
pub fn second_launch(app: &AppHandle, args: &[String]) {
  app.systembrowser().arrived(args);
  if let Some(window) = app.get_webview_window("main") {
    let _ = window.unminimize();
    let _ = window.set_focus();
  }
}

/// At launch nothing is open, so a waiting release installs at once. After that it waits
/// until the app is free, because an install ends it and typing then needs a sign-in.
pub fn keep_current(app: AppHandle) {
  thread::spawn(move || {
    let mut free_now = true;
    loop {
      if free_now && let Err(error) = tauri::async_runtime::block_on(update(app.clone())) {
        eprintln!("update check failed: {error}");
      }
      thread::sleep(CHECK_EVERY);
      free_now = free(&app);
    }
  });
}

/// No input for a while, and Treehouse is not the window in front.
fn free(app: &AppHandle) -> bool {
  let in_front = app.get_webview_window("main").and_then(|window| window.is_focused().ok()).unwrap_or(false);
  !in_front && idle_for() >= IDLE_AFTER
}

fn idle_for() -> Duration {
  let mut last = LASTINPUTINFO { cbSize: size_of::<LASTINPUTINFO>() as u32, dwTime: 0 };
  // SAFETY: `last` is a whole LASTINPUTINFO with its size set, as the call asks.
  if unsafe { GetLastInputInfo(&mut last) } == 0 {
    return Duration::ZERO;
  }
  // SAFETY: takes nothing and only reads the tick count.
  let now = unsafe { GetTickCount() };
  Duration::from_millis(now.wrapping_sub(last.dwTime).into())
}

async fn update(app: AppHandle) -> tauri_plugin_updater::Result<()> {
  match app.updater()?.check().await? {
    Some(found) => found.download_and_install(|_, _| {}, || {}).await,
    None => Ok(()),
  }
}
