use serde::Serialize;
use tauri::{
  AppHandle, Runtime,
  plugin::{PluginApi, PluginHandle},
};

use crate::error::Result;
use crate::models::Pinned;

const ANDROID_PACKAGE: &str = "dev.coilyco.treehouse.homewidgets";

pub fn init<R: Runtime, C: serde::de::DeserializeOwned>(
  _app: &AppHandle<R>,
  api: PluginApi<R, C>,
) -> Result<HomeWidgets<R>> {
  let handle = api.register_android_plugin(ANDROID_PACKAGE, "HomeWidgetsPlugin")?;
  Ok(HomeWidgets(handle))
}

#[derive(Serialize)]
struct SyncArgs<'a> {
  host: &'a str,
  tiles: &'a str,
  read: &'a str,
}

#[derive(Serialize)]
struct PinArgs<'a> {
  host: &'a str,
  id: &'a str,
}

/// The Kotlin `HomeWidgetsPlugin`, called through Tauri's mobile plugin bridge.
pub struct HomeWidgets<R: Runtime>(PluginHandle<R>);

impl<R: Runtime> HomeWidgets<R> {
  pub fn sync(&self, host: &str, tiles: &str, read: &str) -> Result<()> {
    Ok(self.0.run_mobile_plugin("sync", SyncArgs { host, tiles, read })?)
  }

  pub fn pin(&self, host: &str, id: &str) -> Result<Pinned> {
    Ok(self.0.run_mobile_plugin("pin", PinArgs { host, id })?)
  }
}
