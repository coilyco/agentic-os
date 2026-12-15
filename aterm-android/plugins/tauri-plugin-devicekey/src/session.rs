//! Where the kept sign-in rests: a `0600` file, or the keychain item once that is
//! switched off. Shapes: tooling-aterm-client/references/kept-session.md.

use std::path::{Path, PathBuf};
use std::sync::{Mutex, MutexGuard, PoisonError};

use crate::core::Vault;
use crate::error::Result;
use crate::files;

pub const ACCOUNT: &str = "refresh-token";

// Anything but the word `off` is on, so a missing or empty switch file is on.
pub fn switched_on(switch: &Path) -> bool {
  std::fs::read_to_string(switch).map_or(true, |word| word.trim() != "off")
}

pub struct SignIn {
  item: Box<dyn Vault>,
  file: PathBuf,
  in_file: bool,
  // One call at a time, so a launch asks once and an old token never lands last.
  turn: Mutex<()>,
}

impl SignIn {
  pub fn new(item: Box<dyn Vault>, file: PathBuf, in_file: bool) -> Self {
    Self { item, file, in_file, turn: Mutex::default() }
  }

  fn turn(&self) -> MutexGuard<'_, ()> {
    self.turn.lock().unwrap_or_else(PoisonError::into_inner)
  }

  fn from_item(&self) -> Result<Option<String>> {
    Ok(self.item.get(ACCOUNT)?.and_then(|bytes| String::from_utf8(bytes).ok()))
  }

  fn from_file(&self) -> Result<Option<String>> {
    Ok(files::read(&self.file)?.and_then(|bytes| String::from_utf8(bytes).ok()))
  }

  // Switched on: the file wins. The item goes only once the file holds the token.
  fn read_into_file(&self) -> Result<Option<String>> {
    if let Some(token) = self.from_file()? {
      // By search, so removing a leftover item shows no prompt.
      let _ = self.item.delete(ACCOUNT);
      return Ok(Some(token));
    }
    let token = self.from_item()?;
    if let Some(token) = &token
      && files::write(&self.file, token.as_bytes()).is_ok()
    {
      let _ = self.item.delete(ACCOUNT);
    }
    Ok(token)
  }

  // Switched off: the item wins, and a token the file still holds moves back to it.
  fn read_into_item(&self) -> Result<Option<String>> {
    if let Some(token) = self.from_item()? {
      let _ = files::remove(&self.file);
      return Ok(Some(token));
    }
    let token = self.from_file()?;
    if let Some(token) = &token
      && self.item.put(ACCOUNT, token.as_bytes()).is_ok()
    {
      let _ = files::remove(&self.file);
    }
    Ok(token)
  }

  pub fn read(&self) -> Result<Option<String>> {
    let _turn = self.turn();
    if self.in_file { self.read_into_file() } else { self.read_into_item() }
  }

  pub fn write(&self, value: &str) -> Result<()> {
    let _turn = self.turn();
    if self.in_file {
      files::write(&self.file, value.as_bytes())?;
      let _ = self.item.delete(ACCOUNT);
    } else {
      self.item.put(ACCOUNT, value.as_bytes())?;
      let _ = files::remove(&self.file);
    }
    Ok(())
  }

  /// Sign-out leaves neither, whichever way the switch is set.
  pub fn clear(&self) -> Result<()> {
    let _turn = self.turn();
    let file = files::remove(&self.file);
    self.item.delete(ACCOUNT)?;
    file
  }
}

#[cfg(test)]
mod tests {
  use super::*;
  use crate::core::Quiet;
  use crate::error::{Code, Error};
  use std::os::unix::fs::PermissionsExt;
  use std::sync::Arc;

  /// The item: what it holds, how often it was read, and whether a read is refused.
  #[derive(Clone, Default)]
  struct Item(Arc<Mutex<(Option<Vec<u8>>, u32, bool)>>);

  impl Item {
    fn holding(token: &str) -> Self {
      let item = Self::default();
      item.0.lock().unwrap().0 = Some(token.into());
      item
    }
    fn held(&self) -> Option<Vec<u8>> {
      self.0.lock().unwrap().0.clone()
    }
    fn reads(&self) -> u32 {
      self.0.lock().unwrap().1
    }
  }

  impl Vault for Item {
    fn quiet(&self, _account: &str) -> Result<Quiet> {
      unreachable!("the sign-in is never read quietly")
    }
    fn get(&self, _account: &str) -> Result<Option<Vec<u8>>> {
      let mut state = self.0.lock().unwrap();
      state.1 += 1;
      if state.2 {
        return Err(Error::new(Code::Cancelled, "the prompt was dismissed"));
      }
      Ok(state.0.clone())
    }
    fn put(&self, _account: &str, key: &[u8]) -> Result<()> {
      self.0.lock().unwrap().0 = Some(key.into());
      Ok(())
    }
    fn delete(&self, _account: &str) -> Result<()> {
      self.0.lock().unwrap().0 = None;
      Ok(())
    }
  }

  fn file(name: &str) -> PathBuf {
    let dir = std::env::temp_dir().join(format!("devicekey-signin-{name}-{}", std::process::id()));
    let _ = std::fs::remove_dir_all(&dir);
    dir.join("session-token")
  }

  fn some(token: &str) -> Option<String> {
    Some(token.into())
  }

  #[test]
  fn switched_on_the_item_moves_to_a_private_file_with_one_read() {
    let (item, path) = (Item::holding("t1"), file("move"));
    let store = SignIn::new(Box::new(item.clone()), path.clone(), true);
    assert_eq!(store.read().unwrap(), some("t1"));
    assert_eq!(item.held(), None);
    assert_eq!(std::fs::metadata(&path).unwrap().permissions().mode() & 0o777, 0o600);
    assert_eq!(store.read().unwrap(), some("t1"));
    assert_eq!(item.reads(), 1);
    store.write("t2").unwrap();
    assert_eq!(store.read().unwrap(), some("t2"));
    assert_eq!(std::fs::metadata(&path).unwrap().permissions().mode() & 0o777, 0o600);
  }

  #[test]
  fn switched_on_a_file_wins_over_a_leftover_item_without_reading_it() {
    let (item, path) = (Item::holding("old"), file("wins"));
    files::write(&path, b"new").unwrap();
    let store = SignIn::new(Box::new(item.clone()), path, true);
    assert_eq!(store.read().unwrap(), some("new"));
    assert_eq!((item.held(), item.reads()), (None, 0));
  }

  #[test]
  fn a_dismissed_prompt_leaves_the_item_in_place() {
    let (item, path) = (Item::holding("t1"), file("dismissed"));
    item.0.lock().unwrap().2 = true;
    let store = SignIn::new(Box::new(item.clone()), path.clone(), true);
    assert_eq!(store.read().unwrap_err().code, Code::Cancelled);
    assert_eq!(item.held(), Some(b"t1".to_vec()));
    assert!(!path.exists());
  }

  #[test]
  fn a_file_that_cannot_be_written_keeps_the_item() {
    let (item, path) = (Item::holding("t1"), file("unwritable"));
    // A folder where the staged file goes, so no write can start.
    std::fs::create_dir_all(path.with_extension("tmp")).unwrap();
    let store = SignIn::new(Box::new(item.clone()), path.clone(), true);
    assert_eq!(store.read().unwrap(), some("t1"));
    assert!(store.write("t2").is_err());
    assert_eq!(item.held(), Some(b"t1".to_vec()));
    assert!(!path.exists());
  }

  #[test]
  fn switched_off_the_item_stays_and_no_file_appears() {
    let (item, path) = (Item::default(), file("off"));
    let store = SignIn::new(Box::new(item.clone()), path.clone(), false);
    assert_eq!(store.read().unwrap(), None);
    store.write("t1").unwrap();
    assert_eq!(store.read().unwrap(), some("t1"));
    assert_eq!(item.held(), Some(b"t1".to_vec()));
    assert!(!path.exists());
  }

  #[test]
  fn switching_off_moves_the_file_back_and_deletes_it() {
    let (item, path) = (Item::default(), file("back"));
    SignIn::new(Box::new(item.clone()), path.clone(), true).write("t1").unwrap();
    let store = SignIn::new(Box::new(item.clone()), path.clone(), false);
    assert_eq!(store.read().unwrap(), some("t1"));
    assert_eq!(item.held(), Some(b"t1".to_vec()));
    assert!(!path.exists());
  }

  #[test]
  fn switched_off_a_planted_file_does_not_replace_the_item() {
    let (item, path) = (Item::holding("hers"), file("planted"));
    files::write(&path, b"other").unwrap();
    let store = SignIn::new(Box::new(item.clone()), path.clone(), false);
    assert_eq!(store.read().unwrap(), some("hers"));
    assert!(!path.exists());
  }

  #[test]
  fn sign_out_removes_the_file_and_the_item_either_way() {
    for (name, in_file) in [("clear-on", true), ("clear-off", false)] {
      let (item, path) = (Item::holding("t1"), file(name));
      files::write(&path, b"t1").unwrap();
      let store = SignIn::new(Box::new(item.clone()), path.clone(), in_file);
      store.clear().unwrap();
      store.clear().unwrap();
      assert_eq!((item.held(), path.exists()), (None, false));
    }
  }

  #[test]
  fn the_switch_is_on_unless_the_file_says_off() {
    let dir = std::env::temp_dir().join(format!("devicekey-switch-{}", std::process::id()));
    std::fs::create_dir_all(&dir).unwrap();
    let switch = dir.join("enclave-sign-in");
    assert!(switched_on(&switch));
    std::fs::write(&switch, "").unwrap();
    assert!(switched_on(&switch));
    std::fs::write(&switch, "off\n").unwrap();
    assert!(!switched_on(&switch));
    let _ = std::fs::remove_dir_all(dir);
  }
}
