use tauri::{AppHandle, Runtime, command};

use crate::HomeWidgetsExt;
use crate::error::Result;
use crate::models::Pinned;

#[command]
pub(crate) async fn sync<R: Runtime>(app: AppHandle<R>, host: String, tiles: String, read: String) -> Result<()> {
  app.homewidgets().sync(&host, &tiles, &read)
}

#[command]
pub(crate) async fn pin<R: Runtime>(app: AppHandle<R>, host: String, id: String) -> Result<Pinned> {
  app.homewidgets().pin(&host, &id)
}
