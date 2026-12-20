//! What only the Windows app does. See tooling-aterm-client/references/windows.md.

use std::{thread, time::Duration};

use tauri::{AppHandle, Manager, RunEvent, WindowEvent};
use tauri_plugin_systembrowser::SystemBrowserExt;
use tauri_plugin_updater::UpdaterExt;
use windows_sys::Win32::System::SystemInformation::GetTickCount;
use windows_sys::Win32::UI::Input::KeyboardAndMouse::{GetLastInputInfo, LASTINPUTINFO};

use crate::{exit_log, installers};

/// An open app takes a release once it is left alone this long, as the Mac's does.
const IDLE_AFTER: Duration = Duration::from_secs(600);
const CHECK_EVERY: Duration = Duration::from_secs(900);

fn note(event: &str) {
  if let Some(dir) = exit_log::dir() {
    exit_log::line(&dir, event);
  }
}

pub fn log_panics() {
  let previous = std::panic::take_hook();
  std::panic::set_hook(Box::new(move |panic| {
    if let Some(dir) = exit_log::dir() {
      exit_log::panicked(&dir, &panic.to_string());
    }
    previous(panic);
  }));
}

/// Hands the page the waiting crash report, once. The page decides whether it leaves.
#[tauri::command]
pub fn take_crash_report() -> Option<(String, String)> {
  exit_log::dir().and_then(|dir| exit_log::take_report(&dir))
}

/// The start and every way out the event loop sees. A second launch never gets here.
pub fn run_event(app: &AppHandle, event: &RunEvent) {
  let Some(dir) = exit_log::dir() else { return };
  match event {
    RunEvent::Ready => exit_log::started(&dir, &app.package_info().version.to_string()),
    RunEvent::WindowEvent { label, event: WindowEvent::CloseRequested { .. }, .. } => {
      exit_log::line(&dir, &format!("window {label} asked to close"));
    }
    RunEvent::ExitRequested { code: None, .. } => exit_log::line(&dir, "exit requested, no window left"),
    RunEvent::ExitRequested { code: Some(code), .. } => exit_log::line(&dir, &format!("exit requested, code {code}")),
    RunEvent::Exit => exit_log::ended(&dir, "the event loop finished"),
    _ => {}
  }
}

/// Windows starts the app again to deliver a sign-in return, so bring this one forward.
pub fn second_launch(app: &AppHandle, args: &[String]) {
  // The address carries the sign-in code, so only the fact of it is written.
  let signin = args.iter().any(|arg| arg.starts_with("dev.coilyco.treehouse:"));
  note(if signin { "sign-in return received" } else { "launched again while open" });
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
      sweep_installers(&app);
      if free_now && let Err(error) = tauri::async_runtime::block_on(update(app.clone())) {
        eprintln!("update check failed: {error}");
        note(&format!("update check failed: {error}"));
      }
      thread::sleep(CHECK_EVERY);
      free_now = free(&app);
    }
  });
}

fn sweep_installers(app: &AppHandle) {
  let package = app.package_info();
  let gone = installers::sweep(&std::env::temp_dir(), &package.name, &package.version.to_string());
  if gone > 0 {
    note(&format!("removed {gone} old installer folders"));
  }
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
  // On Windows an install ends the process without reaching the event loop.
  let installing = || {
    if let Some(dir) = exit_log::dir() {
      exit_log::ended(&dir, "installing an update, the installer restarts the app");
    }
  };
  match app.updater_builder().on_before_exit(installing).build()?.check().await? {
    Some(found) => {
      note(&format!("update {} found, downloading", found.version));
      found.download_and_install(|_, _| {}, || {}).await
    }
    None => Ok(()),
  }
}
