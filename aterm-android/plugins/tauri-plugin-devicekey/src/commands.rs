use tauri::{AppHandle, Runtime, command};

use crate::DeviceKeyExt;
use crate::error::Result;
use crate::models::{Enrolled, Session, Signed, Status};

// Each command blocks until the person answers, so it runs off the main thread.
#[command]
pub(crate) async fn status<R: Runtime>(app: AppHandle<R>, label: Option<String>, read: Option<bool>) -> Result<Status> {
  // Android answers without reading a secret, so only the desktop takes `read`.
  #[cfg(desktop)]
  {
    app.devicekey().status(label, read.unwrap_or(false))
  }
  #[cfg(mobile)]
  {
    let _ = read;
    app.devicekey().status(label)
  }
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

// An approval's challenge, signed under the approval prefix the plugin fixes.
#[command]
pub(crate) async fn sign_approval<R: Runtime>(
  app: AppHandle<R>,
  challenge: String,
  prompt: Option<String>,
  label: Option<String>,
) -> Result<Signed> {
  app.devicekey().sign_approval(challenge, prompt, label)
}

// The app's stored sign-in (references/kept-session.md). None of these prompts.
#[command]
pub(crate) async fn session_read<R: Runtime>(app: AppHandle<R>) -> Result<Session> {
  app.devicekey().session_read()
}

#[command]
pub(crate) async fn session_write<R: Runtime>(app: AppHandle<R>, value: String) -> Result<()> {
  app.devicekey().session_write(value)
}

#[command]
pub(crate) async fn session_clear<R: Runtime>(app: AppHandle<R>) -> Result<()> {
  app.devicekey().session_clear()
}

// A direct connection's unlock proof (COI-5411). Commands, not a slot argument, so an old
// plugin that ignored one could not read or erase the sign-in.
#[command]
pub(crate) async fn resume_read<R: Runtime>(app: AppHandle<R>) -> Result<Session> {
  app.devicekey().resume_read()
}

#[command]
pub(crate) async fn resume_write<R: Runtime>(app: AppHandle<R>, value: String) -> Result<()> {
  app.devicekey().resume_write(value)
}

#[command]
pub(crate) async fn resume_clear<R: Runtime>(app: AppHandle<R>) -> Result<()> {
  app.devicekey().resume_clear()
}
