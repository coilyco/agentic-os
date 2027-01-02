use serde::Serialize;
use tauri::{
  AppHandle, Runtime,
  plugin::{PluginApi, PluginHandle},
};

use crate::error::Result;
use crate::models::Assertion;

const ANDROID_PACKAGE: &str = "dev.coilyco.treehouse.passkey";

pub fn init<R: Runtime, C: serde::de::DeserializeOwned>(
  _app: &AppHandle<R>,
  api: PluginApi<R, C>,
) -> Result<Passkey<R>> {
  let handle = api.register_android_plugin(ANDROID_PACKAGE, "PasskeyPlugin")?;
  Ok(Passkey(handle))
}

#[derive(Serialize)]
struct GetArgs {
  #[serde(rename = "requestJson")]
  request_json: String,
}

/// The Kotlin `PasskeyPlugin`, called through Tauri's mobile plugin bridge.
pub struct Passkey<R: Runtime>(PluginHandle<R>);

impl<R: Runtime> Passkey<R> {
  pub fn get(&self, request_json: String) -> Result<Assertion> {
    Ok(self.0.run_mobile_plugin("get", GetArgs { request_json })?)
  }
}
