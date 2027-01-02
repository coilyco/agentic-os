use std::marker::PhantomData;

use tauri::{AppHandle, Runtime, plugin::PluginApi};

use crate::error::{Error, Result};
use crate::models::{Picked, Piece, ShareRequest, Shared};

pub fn init<R: Runtime, C: serde::de::DeserializeOwned>(
  _app: &AppHandle<R>,
  _api: PluginApi<R, C>,
) -> Result<ShareTarget<R>> {
  Ok(ShareTarget(PhantomData))
}

/// No Share menu on desktop, so nothing waits. `fn() -> R` keeps it Send and Sync.
pub struct ShareTarget<R: Runtime>(PhantomData<fn() -> R>);

impl<R: Runtime> ShareTarget<R> {
  pub fn take(&self) -> Result<Shared> {
    Ok(Shared::default())
  }

  pub fn read(&self, _id: &str, _offset: u64, _length: u32) -> Result<Piece> {
    Ok(Piece::default())
  }

  pub fn release(&self, _ids: &[String]) -> Result<()> {
    Ok(())
  }

  /// The page offers Share only on Android, so this answers a stray call in words.
  pub fn share(&self, _request: ShareRequest) -> Result<()> {
    Err(Error { code: "unsupported".into(), message: "Sharing is only on Android.".into() })
  }

  /// The page uses the file input off Android, so a stray call is answered in words.
  pub fn pick_images(&self) -> Result<Picked> {
    Err(Error { code: "unsupported".into(), message: "The Photo Picker is only on Android.".into() })
  }
}
