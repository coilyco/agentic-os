use std::marker::PhantomData;

use tauri::{AppHandle, Runtime, plugin::PluginApi};

use crate::error::Result;
use crate::models::{Availability, Heard};

pub fn init<R: Runtime, C: serde::de::DeserializeOwned>(
  _app: &AppHandle<R>,
  _api: PluginApi<R, C>,
) -> Result<Listen<R>> {
  Ok(Listen(PhantomData))
}

/// No recognizer bridge on the Mac yet, so the page shows no voice mode.
/// `fn() -> R` keeps it Send and Sync.
pub struct Listen<R: Runtime>(PhantomData<fn() -> R>);

impl<R: Runtime> Listen<R> {
  pub fn available(&self) -> Result<Availability> {
    Ok(Availability { available: false, permission: "denied".into() })
  }

  pub fn start(&self, _language: Option<String>) -> Result<()> {
    Err(crate::Error { code: "unavailable".into(), message: "Listening is not built for this desktop yet.".into() })
  }

  pub fn poll(&self, _after: Option<u32>) -> Result<Heard> {
    Ok(Heard { listening: false, phrases: Vec::new(), seq: 0, error: None })
  }

  pub fn stop(&self) -> Result<()> {
    Ok(())
  }
}
