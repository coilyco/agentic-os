use tauri::{AppHandle, Runtime, command};

use crate::PasskeyExt;
use crate::error::Result;
use crate::models::Assertion;

// The prompt waits on the person, so the command runs off the main thread.
#[command]
pub(crate) async fn get<R: Runtime>(app: AppHandle<R>, request_json: String) -> Result<Assertion> {
  app.passkey().get(request_json)
}
