use std::sync::atomic::AtomicI32;
use std::sync::{Arc, Mutex};

use serde_json::json;
use tauri::{AppHandle, Runtime, plugin::PluginApi};

use crate::error::Result;
use crate::listeners::Listeners;
use crate::rules;

#[cfg(target_os = "macos")]
mod macos;
#[cfg(windows)]
mod windows;

pub fn init<R: Runtime, C: serde::de::DeserializeOwned>(
  app: &AppHandle<R>,
  _api: PluginApi<R, C>,
) -> Result<SystemBrowser<R>> {
  // Only Windows starts an app with its return, as an argument to the registered scheme.
  let waiting = if cfg!(windows) { returned(std::env::args()) } else { None };
  Ok(SystemBrowser { app: app.clone(), listeners: Arc::new(Listeners::default()), waiting: Mutex::new(waiting), shown: Arc::new(AtomicI32::new(0)) })
}

fn returned(args: impl IntoIterator<Item = String>) -> Option<String> {
  args.into_iter().find(|arg| rules::is_return(arg))
}

/// A Mac's authentication session returns in its own completion handler, with no bundle
/// registration. Windows opens the default browser and returns as a second launch.
pub struct SystemBrowser<R: Runtime> {
  app: AppHandle<R>,
  listeners: Arc<Listeners>,
  waiting: Mutex<Option<String>>,
  /// The process the last `shown` event named as opening the sign-in window. 0 for none.
  shown: Arc<AtomicI32>,
}

impl<R: Runtime> SystemBrowser<R> {
  pub fn open(&self, raw: &str) -> Result<()> {
    let url = rules::check_open(raw)?;
    #[cfg(target_os = "macos")]
    return macos::start(&self.app, self.listeners.clone(), self.shown.clone(), &url);
    #[cfg(windows)]
    {
      let _ = &self.app;
      return windows::open(&url);
    }
    #[cfg(not(any(target_os = "macos", windows)))]
    {
      let _ = (&self.app, url);
      Err(crate::error::Error::unsupported())
    }
  }

  /// Brings forward the app that opened the sign-in window, so macOS follows it there.
  pub fn reveal(&self) -> Result<()> {
    #[cfg(target_os = "macos")]
    return macos::reveal(&self.app, &self.shown);
    #[cfg(not(target_os = "macos"))]
    Err(crate::error::Error::refused("nothing to bring forward on this platform"))
  }

  /// The return the app was started with, once. A Mac's session dies with the app.
  pub fn take_return(&self) -> Result<Option<String>> {
    Ok(self.waiting().take())
  }

  /// A second launch handed its arguments to this one. Kept if no page is listening yet.
  pub fn arrived(&self, args: &[String]) {
    let Some(url) = returned(args.iter().cloned()) else { return };
    if self.listeners.emit("return", &json!({ "url": url })) == 0 {
      *self.waiting() = Some(url);
    }
  }

  fn waiting(&self) -> std::sync::MutexGuard<'_, Option<String>> {
    self.waiting.lock().unwrap_or_else(|poisoned| poisoned.into_inner())
  }

  pub fn register_listener(&self, event: String, channel: tauri::ipc::Channel<serde_json::Value>, webview: &str) {
    self.listeners.register(event, channel, webview);
  }

  pub fn remove_listener(&self, event: &str, channel_id: u32) {
    self.listeners.remove(event, channel_id);
  }

  pub fn remove_webview_listeners(&self, webview: &str) {
    self.listeners.remove_webview(webview);
  }
}

#[cfg(test)]
mod tests {
  use super::returned;

  #[test]
  fn only_the_return_is_picked_out_of_a_launch() {
    let args = |all: &[&str]| all.iter().map(|arg| (*arg).to_owned()).collect::<Vec<_>>();
    let back = "dev.coilyco.treehouse:/signin?code=c&state=s";
    assert_eq!(returned(args(&["Treehouse.exe", back])).as_deref(), Some(back));
    assert_eq!(returned(args(&["Treehouse.exe", "--flag", "https://example.com/signin"])), None);
  }
}
