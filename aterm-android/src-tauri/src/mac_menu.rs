//! View > Reload in the Mac menu bar, on Cmd+R (COI-4800). Windows has its own Ctrl+R.

use tauri::menu::{Menu, MenuEvent, MenuItem, MenuItemKind};
use tauri::{AppHandle, Manager, Runtime};

const RELOAD: &str = "reload";
// The client cancels this once handled. One that never loaded is reloaded here.
const SCRIPT: &str =
  "window.dispatchEvent(new Event('treehouse:reload',{cancelable:true}))&&location.reload()";

/// Tauri's default menu, so copy, paste and quit stay, with Reload at the top of View.
pub fn build<R: Runtime>(app: &AppHandle<R>) -> tauri::Result<Menu<R>> {
  let menu = Menu::default(app)?;
  let reload = MenuItem::with_id(app, RELOAD, "Reload", true, Some("CmdOrCtrl+R"))?;
  let view = menu.items()?.into_iter().find_map(|item| match item {
    MenuItemKind::Submenu(sub) if sub.text().is_ok_and(|text| text == "View") => Some(sub),
    _ => None,
  });
  match view {
    Some(view) => view.prepend(&reload)?,
    None => menu.append(&reload)?,
  }
  Ok(menu)
}

pub fn clicked<R: Runtime>(app: &AppHandle<R>, event: MenuEvent) {
  if event.id().as_ref() != RELOAD {
    return;
  }
  if let Some(window) = app.get_webview_window("main") {
    if let Err(error) = window.eval(SCRIPT) {
      eprintln!("reload: {error}");
    }
  }
}
