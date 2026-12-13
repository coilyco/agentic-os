#[cfg(desktop)]
mod desktop;
#[cfg(target_os = "macos")]
mod mac_notify;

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
  // The app's only IPC commands: the plugin above cannot notify on macOS (COI-3517).
  #[cfg(target_os = "macos")]
  let builder = builder.invoke_handler(tauri::generate_handler![
    mac_notify::mac_notification_state,
    mac_notify::mac_notification_ask,
    mac_notify::mac_notification_post
  ]);
  // The desktop config declares no window, so the window opens here with its seed.
  #[cfg(desktop)]
  let builder = builder.setup(desktop::open);
  builder.run(tauri::generate_context!()).expect("error while running the aterm app");
}
