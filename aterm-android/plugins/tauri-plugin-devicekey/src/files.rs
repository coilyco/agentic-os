//! Small private files in the app's data folder: the sign-in and the chip key blobs.

use std::fs;
use std::io::{ErrorKind, Write};
use std::os::unix::fs::OpenOptionsExt;
use std::path::Path;

use crate::error::{Code, Error, Result};

fn failed(error: std::io::Error) -> Error {
  Error::new(Code::Other, format!("data folder: {error}"))
}

/// The file's bytes, or none when it is absent or empty.
pub fn read(path: &Path) -> Result<Option<Vec<u8>>> {
  match fs::read(path) {
    Ok(bytes) => Ok((!bytes.is_empty()).then_some(bytes)),
    Err(error) if error.kind() == ErrorKind::NotFound => Ok(None),
    Err(error) => Err(failed(error)),
  }
}

/// Replaces the file whole. It is `0600` from the moment it exists.
pub fn write(path: &Path, bytes: &[u8]) -> Result<()> {
  if let Some(dir) = path.parent() {
    fs::create_dir_all(dir).map_err(failed)?;
  }
  let staged = path.with_extension("tmp");
  remove(&staged)?;
  let mut file = fs::OpenOptions::new().write(true).create_new(true).mode(0o600).open(&staged).map_err(failed)?;
  file.write_all(bytes).and_then(|()| file.sync_all()).map_err(failed)?;
  fs::rename(&staged, path).map_err(failed)
}

pub fn remove(path: &Path) -> Result<()> {
  match fs::remove_file(path) {
    Err(error) if error.kind() != ErrorKind::NotFound => Err(failed(error)),
    _ => Ok(()),
  }
}
