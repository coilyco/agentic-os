use std::process::Command;

use tauri::Url;

use crate::error::{Error, Result};

/// The default browser, with no shell in between to read the address's `&`.
pub fn open(url: &Url) -> Result<()> {
  Command::new("rundll32")
    .args(["url.dll,FileProtocolHandler", url.as_str()])
    .spawn()
    .map(drop)
    .map_err(|_| Error::failed("the browser did not start"))
}
