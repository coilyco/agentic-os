use serde::Serialize;
use tauri::{
  AppHandle, Runtime,
  plugin::{PluginApi, PluginHandle},
};

use crate::error::Result;
use crate::models::{Picked, Piece, ShareRequest, Shared};

const ANDROID_PACKAGE: &str = "dev.coilyco.treehouse.sharetarget";

pub fn init<R: Runtime, C: serde::de::DeserializeOwned>(
  _app: &AppHandle<R>,
  api: PluginApi<R, C>,
) -> Result<ShareTarget<R>> {
  let handle = api.register_android_plugin(ANDROID_PACKAGE, "ShareTargetPlugin")?;
  Ok(ShareTarget(handle))
}

#[derive(Serialize)]
struct ReadArgs<'a> {
  id: &'a str,
  offset: u64,
  length: u32,
}

#[derive(Serialize)]
struct ReleaseArgs<'a> {
  ids: &'a [String],
}

/// The Kotlin `ShareTargetPlugin`, called through Tauri's mobile plugin bridge.
pub struct ShareTarget<R: Runtime>(PluginHandle<R>);

impl<R: Runtime> ShareTarget<R> {
  pub fn take(&self) -> Result<Shared> {
    Ok(self.0.run_mobile_plugin("take", ())?)
  }

  pub fn read(&self, id: &str, offset: u64, length: u32) -> Result<Piece> {
    Ok(self.0.run_mobile_plugin("read", ReadArgs { id, offset, length })?)
  }

  pub fn release(&self, ids: &[String]) -> Result<()> {
    Ok(self.0.run_mobile_plugin("release", ReleaseArgs { ids })?)
  }

  pub fn share(&self, request: ShareRequest) -> Result<()> {
    Ok(self.0.run_mobile_plugin("share", request)?)
  }

  pub fn pick_images(&self) -> Result<Picked> {
    Ok(self.0.run_mobile_plugin("pickImages", ())?)
  }
}
