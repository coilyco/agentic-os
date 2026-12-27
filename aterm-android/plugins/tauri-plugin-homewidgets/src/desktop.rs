use std::marker::PhantomData;

use tauri::{AppHandle, Runtime, plugin::PluginApi};

use crate::error::{Error, Result};
use crate::models::Pinned;

pub fn init<R: Runtime, C: serde::de::DeserializeOwned>(
  _app: &AppHandle<R>,
  _api: PluginApi<R, C>,
) -> Result<HomeWidgets<R>> {
  Ok(HomeWidgets(PhantomData))
}

/// The desktop apps have no home screen to draw on.
pub struct HomeWidgets<R: Runtime>(PhantomData<fn() -> R>);

fn unsupported() -> Error {
  Error { code: "unsupported".into(), message: "Home-screen widgets are Android only.".into() }
}

impl<R: Runtime> HomeWidgets<R> {
  pub fn sync(&self, _host: &str, _tiles: &str, _read: &str) -> Result<()> {
    Err(unsupported())
  }

  pub fn pin(&self, _host: &str, _id: &str) -> Result<Pinned> {
    Err(unsupported())
  }
}
