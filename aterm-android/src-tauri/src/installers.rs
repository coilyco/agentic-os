//! Clears the installers the Windows updater leaves in %TEMP% (COI-5627).
//! Std only, so `rustc --test` runs it alone. See references/windows.md.

use std::{fs, path::Path};

/// Removes the updater's folders for the running version and older, and counts them.
/// A newer one may be a download in progress, so it stays.
pub fn sweep(temp: &Path, app: &str, running: &str) -> usize {
  let (Some(running), Ok(entries)) = (version(running), fs::read_dir(temp)) else { return 0 };
  let prefix = format!("{app}-");
  entries
    .flatten()
    // A link is not a folder here, so nothing outside %TEMP% is followed.
    .filter(|entry| entry.file_type().is_ok_and(|kind| kind.is_dir()))
    .filter(|entry| {
      let name = entry.file_name();
      let Some(rest) = name.to_str().and_then(|name| name.strip_prefix(&prefix)) else { return false };
      rest.split_once("-updater-").and_then(|(found, _)| version(found)).is_some_and(|found| found <= running)
    })
    // The installer that just ran may still be open. The next pass takes it.
    .filter(|entry| fs::remove_dir_all(entry.path()).is_ok())
    .count()
}

fn version(text: &str) -> Option<[u64; 3]> {
  let mut parts = text.split('.').map(|part| part.parse().ok());
  let found = [parts.next()??, parts.next()??, parts.next()??];
  parts.next().is_none().then_some(found)
}

#[cfg(test)]
mod tests {
  use super::*;

  #[test]
  fn only_this_apps_folders_up_to_the_running_version_go() {
    let temp = std::env::temp_dir().join(format!("installers-{}", std::process::id()));
    let _ = fs::remove_dir_all(&temp);
    let old = ["Treehouse-0.69.126-updater-a1", "Treehouse-0.71.147-updater-b2"];
    let kept = [
      "Treehouse-0.71.148-updater-c3",
      "Treehouse-0.100.0-updater-d4",
      "Treehouse-nightly-updater-e5",
      "Treehouse-0.71.1-installer",
      "Other-0.1.0-updater-f6",
    ];
    for name in old.iter().chain(&kept) {
      fs::create_dir_all(temp.join(name)).unwrap();
      fs::write(temp.join(name).join("setup.exe"), "x").unwrap();
    }
    fs::write(temp.join("Treehouse-0.1.0-updater-file"), "a file, not a folder").unwrap();
    assert_eq!(sweep(&temp, "Treehouse", "0.71.147"), 2);
    assert!(old.iter().all(|name| !temp.join(name).exists()));
    assert!(kept.iter().all(|name| temp.join(name).exists()));
    assert!(temp.join("Treehouse-0.1.0-updater-file").exists());
    assert_eq!(sweep(&temp, "Treehouse", "not a version"), 0);
    fs::remove_dir_all(&temp).unwrap();
  }
}
