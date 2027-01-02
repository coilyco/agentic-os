//! The Mac menu bar: View > Reload on Cmd+R (COI-4800), and Allow Folder Access in the
//! app menu, which runs `treehouse grant-folders` (COI-5740). Windows has its own Ctrl+R.

use std::{
  process::Command,
  sync::atomic::{AtomicBool, Ordering},
  thread,
};

use tauri::menu::{Menu, MenuEvent, MenuItem, MenuItemKind, PredefinedMenuItem};
use tauri::{AppHandle, Manager, Runtime};

use crate::desktop;

const RELOAD: &str = "reload";
const GRANT: &str = "grant-folders";
/// The verb the item runs, the name `aterm/grant_folders.go` registers.
const GRANT_VERB: &str = "grant-folders";
// The client cancels this once handled. One that never loaded is reloaded here.
const SCRIPT: &str =
  "window.dispatchEvent(new Event('treehouse:reload',{cancelable:true}))&&location.reload()";
// The verb waits on a person for each folder, so a second click waits for the first.
static GRANTING: AtomicBool = AtomicBool::new(false);
const DIALOG_LIMIT: usize = 1200;

#[derive(Debug, PartialEq)]
enum Action {
  Reload,
  GrantFolders,
}

fn action_of(id: &str) -> Option<Action> {
  match id {
    RELOAD => Some(Action::Reload),
    GRANT => Some(Action::GrantFolders),
    _ => None,
  }
}

/// Tauri's default menu, so copy, paste and quit stay, with Reload at the top of View
/// and Allow Folder Access under the app's About.
pub fn build<R: Runtime>(app: &AppHandle<R>) -> tauri::Result<Menu<R>> {
  let menu = Menu::default(app)?;
  let reload = MenuItem::with_id(app, RELOAD, "Reload", true, Some("CmdOrCtrl+R"))?;
  let grant = MenuItem::with_id(app, GRANT, "Allow Folder Access\u{2026}", true, None::<&str>)?;
  let submenus = menu.items()?.into_iter().filter_map(|item| match item {
    MenuItemKind::Submenu(sub) => Some(sub),
    _ => None,
  });
  let submenus: Vec<_> = submenus.collect();
  match submenus.iter().find(|sub| sub.text().is_ok_and(|text| text == "View")) {
    Some(view) => view.prepend(&reload)?,
    None => menu.append(&reload)?,
  }
  match submenus.first() {
    Some(app_menu) => {
      app_menu.insert(&PredefinedMenuItem::separator(app)?, 1)?;
      app_menu.insert(&grant, 2)?;
    }
    None => menu.append(&grant)?,
  }
  Ok(menu)
}

pub fn clicked<R: Runtime>(app: &AppHandle<R>, event: MenuEvent) {
  match action_of(event.id().as_ref()) {
    Some(Action::Reload) => reload(app),
    Some(Action::GrantFolders) => grant_folders(),
    None => {}
  }
}

fn reload<R: Runtime>(app: &AppHandle<R>) {
  if let Some(window) = app.get_webview_window("main") {
    if let Err(error) = window.eval(SCRIPT) {
      eprintln!("reload: {error}");
    }
  }
}

/// Off the menu's thread, since macOS waits on the person for each of three folders.
fn grant_folders() {
  if GRANTING.swap(true, Ordering::SeqCst) {
    return;
  }
  thread::spawn(|| {
    let answer = desktop::treehouse_answer(GRANT_VERB);
    let text = match answer {
      Some((ok, stdout, stderr)) => result_text(ok, &stdout, &stderr),
      None => "Treehouse could not start the treehouse command.".to_string(),
    };
    show(&text);
    GRANTING.store(false, Ordering::SeqCst);
  });
}

/// What the person reads: the verb's line for each folder, and its error on a failure.
fn result_text(ok: bool, stdout: &str, stderr: &str) -> String {
  let mut text = stdout.trim().to_string();
  let err = stderr.trim();
  if !ok && !err.is_empty() {
    text = format!("{text}\n{err}").trim().to_string();
  }
  if text.is_empty() {
    text = (if ok { "Done." } else { "The treehouse command failed with no output." }).to_string();
  }
  if text.chars().count() > DIALOG_LIMIT {
    text = text.chars().take(DIALOG_LIMIT).collect::<String>() + "\u{2026}";
  }
  text
}

/// The text rides as an argument and never inside the script, so no folder name or
/// error line can end the string it is shown in.
fn dialog_args(text: &str) -> Vec<String> {
  let script = [
    "on run argv",
    "display dialog (item 1 of argv) with title \"Allow Folder Access\" buttons {\"OK\"} default button \"OK\"",
    "end run",
  ];
  let mut args: Vec<String> = script.iter().flat_map(|line| ["-e".to_string(), line.to_string()]).collect();
  args.push(text.to_string());
  args
}

fn show(text: &str) {
  if let Err(error) = Command::new("/usr/bin/osascript").args(dialog_args(text)).output() {
    eprintln!("allow folder access: {error}");
  }
}

#[cfg(test)]
mod tests {
  use super::*;

  #[test]
  fn the_menu_items_are_told_apart_by_id() {
    assert_eq!(action_of(RELOAD), Some(Action::Reload));
    assert_eq!(action_of(GRANT), Some(Action::GrantFolders));
    assert_eq!(action_of("quit"), None);
  }

  #[test]
  fn the_item_runs_the_verb_the_go_command_registers() {
    let go = include_str!("../../../aterm/grant_folders.go");
    let registered = go.lines().map(str::trim).any(|line| line.starts_with("Name:") && line.ends_with(&format!("\"{GRANT_VERB}\",")));
    assert!(registered, "aterm/grant_folders.go registers no command named {GRANT_VERB}");
  }

  #[test]
  fn the_person_reads_each_folder_and_the_error_of_a_failed_run() {
    let lines = "Desktop: allowed\nDocuments: denied (permission denied)\n";
    assert_eq!(result_text(true, lines, "warning"), "Desktop: allowed\nDocuments: denied (permission denied)");
    assert_eq!(result_text(false, lines, "not every folder is readable\n"), format!("{}\nnot every folder is readable", lines.trim()));
    assert_eq!(result_text(false, "", ""), "The treehouse command failed with no output.");
  }

  #[test]
  fn a_long_answer_is_cut_to_what_a_dialog_holds() {
    let long = "x".repeat(DIALOG_LIMIT + 50);
    assert_eq!(result_text(true, &long, "").chars().count(), DIALOG_LIMIT + 1);
  }

  #[test]
  fn the_text_never_enters_the_script() {
    let hostile = "\" & (do shell script \"id\") & \"";
    let args = dialog_args(hostile);
    assert_eq!(args.last().map(String::as_str), Some(hostile));
    assert!(args[..args.len() - 1].iter().all(|arg| !arg.contains("do shell script")));
  }
}
