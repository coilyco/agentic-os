#[cfg(desktop)]
mod desktop;
#[cfg(desktop)]
mod tray;

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
  let builder = tauri::Builder::default()
    .plugin(tauri_plugin_devicekey::init())
    .plugin(tauri_plugin_dictation::init())
    .plugin(tauri_plugin_speak::init())
    .plugin(tauri_plugin_sharetarget::init())
    .plugin(tauri_plugin_savefile::init())
    .plugin(tauri_plugin_systembrowser::init())
    .plugin(tauri_plugin_push::init())
    .plugin(tauri_plugin_opener::init())
    .plugin(tauri_plugin_notification::init());
  // The desktop config declares no window, so the window opens here with its seed.
  #[cfg(desktop)]
  let builder = builder.setup(desktop::open).on_window_event(tray::on_window_event);
  let app = builder.build(tauri::generate_context!()).expect("error while building the aterm app");
  app.run(|_app, _event| {
    // A click on the Dock icon brings back a window the close button only hid.
    #[cfg(target_os = "macos")]
    if let tauri::RunEvent::Reopen { .. } = _event {
      tray::show_window(_app);
    }
  });
}
