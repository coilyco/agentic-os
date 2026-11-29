use tauri::{AppHandle, Runtime, command};

use crate::DeviceKeyExt;
use crate::error::Result;
use crate::models::{Enrolled, Signed, Status};

// Each command blocks until the person answers, so it runs off the main thread.
#[command]
pub(crate) async fn status<R: Runtime>(app: AppHandle<R>, label: Option<String>) -> Result<Status> {
  app.devicekey().status(label)
}

#[command]
pub(crate) async fn enroll<R: Runtime>(app: AppHandle<R>, challenge: String, label: Option<String>) -> Result<Enrolled> {
  app.devicekey().enroll(challenge, label)
}

#[command]
pub(crate) async fn sign<R: Runtime>(
  app: AppHandle<R>,
  challenge: String,
  prompt: Option<String>,
  label: Option<String>,
) -> Result<Signed> {
  app.devicekey().sign(challenge, prompt, label)
}

#[command]
pub(crate) async fn forget<R: Runtime>(app: AppHandle<R>, label: Option<String>) -> Result<()> {
  app.devicekey().forget(label)
}

// An approval's challenge, signed under the approval prefix the plugin fixes (COI-3960).
#[command]
pub(crate) async fn sign_approval<R: Runtime>(
  app: AppHandle<R>,
  challenge: String,
  prompt: Option<String>,
  label: Option<String>,
) -> Result<Signed> {
  app.devicekey().sign_approval(challenge, prompt, label)
}
