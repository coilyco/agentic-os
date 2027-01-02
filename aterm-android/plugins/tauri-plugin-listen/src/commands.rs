use tauri::{AppHandle, Runtime, command};

use crate::ListenExt;
use crate::error::Result;
use crate::models::{Availability, Heard};

// `start` waits on the microphone prompt, so every command runs off the main thread.
#[command]
pub(crate) async fn available<R: Runtime>(app: AppHandle<R>) -> Result<Availability> {
  app.listen().available()
}

#[command]
pub(crate) async fn start<R: Runtime>(app: AppHandle<R>, language: Option<String>) -> Result<()> {
  app.listen().start(language)
}

#[command]
pub(crate) async fn poll<R: Runtime>(app: AppHandle<R>, after: Option<u32>) -> Result<Heard> {
  app.listen().poll(after)
}

#[command]
pub(crate) async fn stop<R: Runtime>(app: AppHandle<R>) -> Result<()> {
  app.listen().stop()
}
