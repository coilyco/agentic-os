use tauri::{AppHandle, Runtime, command};

use crate::ShareTargetExt;
use crate::error::Result;
use crate::models::{Picked, Piece, ShareRequest, Shared};

// The Kotlin side waits for the files to be copied, so this runs off the main thread.
#[command]
pub(crate) async fn take<R: Runtime>(app: AppHandle<R>) -> Result<Shared> {
  app.sharetarget().take()
}

#[command]
pub(crate) async fn read<R: Runtime>(app: AppHandle<R>, id: String, offset: u64, length: u32) -> Result<Piece> {
  app.sharetarget().read(&id, offset, length)
}

#[command]
pub(crate) async fn release<R: Runtime>(app: AppHandle<R>, ids: Vec<String>) -> Result<()> {
  app.sharetarget().release(&ids)
}

#[command]
pub(crate) async fn share<R: Runtime>(app: AppHandle<R>, url: String, title: String) -> Result<()> {
  app.sharetarget().share(ShareRequest { url, title })
}

// The pick waits on the person, and the Kotlin side reads each picture before it answers.
#[command]
pub(crate) async fn pick_images<R: Runtime>(app: AppHandle<R>) -> Result<Picked> {
  app.sharetarget().pick_images()
}
