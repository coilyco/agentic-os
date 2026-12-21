//! Which window the system browser opened for a sign-in. The Mac lists windows, this
//! picks one, and nothing here knows a platform, so it is tested anywhere (COI-5731).

#![cfg_attr(not(target_os = "macos"), allow(dead_code))]

use std::collections::HashSet;

/// One window as the window list reports it. `onscreen` is false for a window on a
/// desktop other than the one in front, which is how an unseen sign-in shows.
#[derive(Clone, Debug, PartialEq)]
pub struct Window {
  pub number: i64,
  pub pid: i32,
  pub owner: String,
  pub layer: i64,
  pub onscreen: bool,
  pub width: f64,
  pub height: f64,
}

/// Smaller than any sign-in window. A browser keeps 0x0 windows it never shows.
const MIN_SIDE: f64 = 200.0;

/// The first ordinary window another app opened since `known` was taken. Layer 0 skips
/// the system's own alerts and menus, which sit on higher layers.
pub fn first_new<'a>(known: &HashSet<i64>, windows: &'a [Window], ours: i32) -> Option<&'a Window> {
  windows.iter().find(|window| window.layer == 0 && window.pid != ours && !window.owner.is_empty() && window.width >= MIN_SIDE && window.height >= MIN_SIDE && !known.contains(&window.number))
}

#[cfg(test)]
mod tests {
  use super::*;

  fn window(number: i64, pid: i32, owner: &str, layer: i64, onscreen: bool) -> Window {
    Window { number, pid, owner: owner.into(), layer, onscreen, width: 600.0, height: 732.0 }
  }

  #[test]
  fn the_new_browser_window_is_picked_past_old_windows_alerts_and_our_own() {
    let known: HashSet<i64> = [1, 2].into_iter().collect();
    let list = [
      window(1, 50, "Firefox", 0, true),
      window(3, 10, "UserNotificationCenter", 8, true),
      window(4, 99, "Treehouse", 0, true),
      window(5, 50, "Firefox", 0, false),
    ];
    assert_eq!(first_new(&known, &list, 99), Some(&list[3]));
  }

  #[test]
  fn a_window_with_no_size_is_not_a_sign_in() {
    let known = HashSet::new();
    let empty = Window { width: 0.0, height: 0.0, ..window(7, 50, "Firefox", 0, false) };
    assert_eq!(first_new(&known, &[empty], 99), None);
  }

  #[test]
  fn nothing_is_picked_before_a_new_window_appears() {
    let known: HashSet<i64> = [1].into_iter().collect();
    assert_eq!(first_new(&known, &[window(1, 50, "Firefox", 0, true)], 99), None);
    assert_eq!(first_new(&known, &[window(2, 50, "", 0, true)], 99), None);
  }
}
