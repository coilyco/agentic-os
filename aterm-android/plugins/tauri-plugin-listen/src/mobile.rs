use serde::Serialize;
use tauri::{
  AppHandle, Runtime,
  plugin::{PluginApi, PluginHandle},
};

use crate::error::Result;
use crate::models::{Availability, Heard};

const ANDROID_PACKAGE: &str = "dev.coilyco.treehouse.listen";

pub fn init<R: Runtime, C: serde::de::DeserializeOwned>(
  _app: &AppHandle<R>,
  api: PluginApi<R, C>,
) -> Result<Listen<R>> {
  let handle = api.register_android_plugin(ANDROID_PACKAGE, "ListenPlugin")?;
  Ok(Listen(handle))
}

#[derive(Serialize)]
struct StartArgs {
  language: Option<String>,
}

#[derive(Serialize)]
struct PollArgs {
  after: Option<u32>,
}

/// The Kotlin `ListenPlugin`, called through Tauri's mobile plugin bridge.
pub struct Listen<R: Runtime>(PluginHandle<R>);

impl<R: Runtime> Listen<R> {
  pub fn available(&self) -> Result<Availability> {
    Ok(self.0.run_mobile_plugin("available", ())?)
  }

  pub fn start(&self, language: Option<String>) -> Result<()> {
    Ok(self.0.run_mobile_plugin("start", StartArgs { language })?)
  }

  pub fn poll(&self, after: Option<u32>) -> Result<Heard> {
    Ok(self.0.run_mobile_plugin("poll", PollArgs { after })?)
  }

  pub fn stop(&self) -> Result<()> {
    Ok(self.0.run_mobile_plugin("stop", ())?)
  }
}
