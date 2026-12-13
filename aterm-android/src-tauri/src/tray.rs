//! The Mac menu bar icon (COI-3965): a template image of the canopy, a menu of Open
//! Treehouse and Quit, and a window whose close button hides it. What the icon is for
//! beyond that is Kai's call and is not built here.

use tauri::{
  image::Image,
  menu::{Menu, MenuItem},
  tray::TrayIconBuilder,
  App, AppHandle, Manager, Window, WindowEvent,
};

pub const OPEN: &str = "open";
pub const QUIT: &str = "quit";
/// The flat canopy in black with an alpha channel, so macOS tints it for a light or dark
/// bar. scripts/aterm-android-icons.sh writes it.
const TEMPLATE: &[u8] = include_bytes!("../icons/tray-template.png");
const MAIN: &str = "main";

#[derive(Debug, PartialEq)]
pub enum Choice {
  Open,
  Quit,
}

/// What a menu item's id asks for.
pub fn choice(id: &str) -> Option<Choice> {
  match id {
    OPEN => Some(Choice::Open),
    QUIT => Some(Choice::Quit),
    _ => None,
  }
}

/// The main window's close button hides it and the app stays in the menu bar.
pub fn hides_on_close(label: &str) -> bool {
  label == MAIN
}

/// Brings the window forward, or builds it again if it is gone.
pub fn show_window(app: &AppHandle) {
  match app.get_webview_window(MAIN) {
    Some(window) => {
      let _ = window.unminimize();
      let _ = window.show();
      let _ = window.set_focus();
    }
    None => {
      if let Ok(window) = crate::desktop::build_window(app) {
        let _ = window.set_focus();
      }
    }
  }
}

pub fn on_window_event(window: &Window, event: &WindowEvent) {
  if let WindowEvent::CloseRequested { api, .. } = event {
    if hides_on_close(window.label()) {
      api.prevent_close();
      let _ = window.hide();
    }
  }
}

pub fn install(app: &App) -> tauri::Result<()> {
  let open = MenuItem::with_id(app, OPEN, "Open Treehouse", true, None::<&str>)?;
  let quit = MenuItem::with_id(app, QUIT, "Quit", true, None::<&str>)?;
  let menu = Menu::with_items(app, &[&open, &quit])?;
  TrayIconBuilder::with_id("treehouse")
    .icon(Image::from_bytes(TEMPLATE)?)
    .icon_as_template(true)
    .tooltip("Treehouse")
    .menu(&menu)
    .show_menu_on_left_click(true)
    .on_menu_event(|app, event| match choice(event.id().as_ref()) {
      Some(Choice::Open) => show_window(app),
      Some(Choice::Quit) => app.exit(0),
      None => {}
    })
    .build(app)?;
  Ok(())
}

#[cfg(test)]
mod tests {
  use super::*;

  #[test]
  fn the_menu_ids_ask_for_open_and_quit_and_nothing_else() {
    assert_eq!(choice(OPEN), Some(Choice::Open));
    assert_eq!(choice(QUIT), Some(Choice::Quit));
    assert_eq!(choice("settings"), None);
  }

  #[test]
  fn only_the_main_window_hides_on_close() {
    assert!(hides_on_close("main"));
    assert!(!hides_on_close("other"));
  }

  // PNG: 8-byte signature, then IHDR holding width, height, bit depth and colour type.
  #[test]
  fn the_template_is_an_rgba_png_with_an_alpha_channel() {
    assert_eq!(&TEMPLATE[..8], b"\x89PNG\r\n\x1a\n");
    let ihdr = &TEMPLATE[16..29];
    let width = u32::from_be_bytes(ihdr[0..4].try_into().unwrap());
    let height = u32::from_be_bytes(ihdr[4..8].try_into().unwrap());
    assert_eq!((width, height), (72, 72));
    assert_eq!((ihdr[8], ihdr[9]), (8, 6), "8-bit RGBA, so there is alpha to tint");
  }
}
