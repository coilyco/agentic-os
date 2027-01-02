use std::marker::PhantomData;

use tauri::{AppHandle, Runtime, plugin::PluginApi};

use crate::error::{Error, Result};
use crate::models::Assertion;

pub fn init<R: Runtime, C: serde::de::DeserializeOwned>(
  _app: &AppHandle<R>,
  _api: PluginApi<R, C>,
) -> Result<Passkey<R>> {
  Ok(Passkey(PhantomData))
}

/// A Mac or Windows app has no Credential Manager, so the page keeps its device key.
/// `fn() -> R` keeps it Send and Sync.
pub struct Passkey<R: Runtime>(PhantomData<fn() -> R>);

impl<R: Runtime> Passkey<R> {
  pub fn get(&self, _request_json: String) -> Result<Assertion> {
    Err(Error { code: "unsupported".into(), message: "Only the Android app asserts a passkey natively.".into() })
  }
}
