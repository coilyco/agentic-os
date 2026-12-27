//! The kept sign-in on Windows: one Credential Manager item this user reads with no
//! prompt (references/kept-session.md).

use std::ptr;

use windows_sys::Win32::Foundation::{ERROR_NOT_FOUND, GetLastError};
use windows_sys::Win32::Security::Credentials::{
  CRED_PERSIST_LOCAL_MACHINE, CRED_TYPE_GENERIC, CREDENTIALW, CredDeleteW, CredFree, CredReadW, CredWriteW,
};

use crate::error::{Code, Error, Result};

pub const SESSION_TARGET: &str = "dev.coilyco.treehouse.session";
pub const RESUME_TARGET: &str = "dev.coilyco.treehouse.resume";

fn wide(text: &str) -> Vec<u16> {
  text.encode_utf16().chain(Some(0)).collect()
}

fn failed() -> Error {
  // SAFETY: reads this thread's last error code, set by the call that just failed.
  Error::new(Code::Other, format!("Credential Manager error {}", unsafe { GetLastError() }))
}

fn missing() -> bool {
  // SAFETY: as above.
  unsafe { GetLastError() == ERROR_NOT_FOUND }
}

pub fn read(target: &str) -> Result<Option<String>> {
  let target = wide(target);
  let mut found: *mut CREDENTIALW = ptr::null_mut();
  // SAFETY: `target` ends in a null and outlives the call, and `found` is freed below.
  if unsafe { CredReadW(target.as_ptr(), CRED_TYPE_GENERIC, 0, &mut found) } == 0 {
    return if missing() { Ok(None) } else { Err(failed()) };
  }
  // SAFETY: a successful read points `found` at one credential with a blob of that size.
  let value = unsafe {
    let item = &*found;
    let blob = if item.CredentialBlobSize == 0 {
      &[][..]
    } else {
      std::slice::from_raw_parts(item.CredentialBlob, item.CredentialBlobSize as usize)
    };
    let value = String::from_utf8(blob.to_vec()).ok();
    CredFree(found.cast());
    value
  };
  Ok(value)
}

pub fn write(target: &str, value: &str) -> Result<()> {
  let mut target = wide(target);
  let mut blob = value.as_bytes().to_vec();
  let item = CREDENTIALW {
    Type: CRED_TYPE_GENERIC,
    TargetName: target.as_mut_ptr(),
    CredentialBlobSize: u32::try_from(blob.len()).map_err(|_| Error::new(Code::Other, "too long to keep"))?,
    CredentialBlob: blob.as_mut_ptr(),
    Persist: CRED_PERSIST_LOCAL_MACHINE,
    // SAFETY: every other field is a null pointer or zero, which the call reads as unset.
    ..unsafe { std::mem::zeroed() }
  };
  // SAFETY: `item` points at `target` and `blob`, which both outlive the call.
  if unsafe { CredWriteW(&item, 0) } == 0 { Err(failed()) } else { Ok(()) }
}

pub fn delete(target: &str) -> Result<()> {
  let target = wide(target);
  // SAFETY: `target` ends in a null and outlives the call.
  if unsafe { CredDeleteW(target.as_ptr(), CRED_TYPE_GENERIC, 0) } == 0 && !missing() {
    return Err(failed());
  }
  Ok(())
}

#[cfg(test)]
mod tests {
  use super::*;

  // A target of its own, so a run never touches the app's sign-in.
  #[test]
  fn a_kept_value_reads_back_is_replaced_and_is_cleared() {
    let target = "dev.coilyco.treehouse.session.test";
    delete(target).unwrap();
    assert_eq!(read(target).unwrap(), None);
    write(target, "first").unwrap();
    write(target, "second").unwrap();
    assert_eq!(read(target).unwrap().as_deref(), Some("second"));
    delete(target).unwrap();
    assert_eq!(read(target).unwrap(), None);
  }
}
