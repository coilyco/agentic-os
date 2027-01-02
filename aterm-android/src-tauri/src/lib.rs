#[cfg(desktop)]
mod desktop;
#[cfg(any(windows, test))]
mod exit_log;
#[cfg(any(windows, test))]
mod installers;
#[cfg(target_os = "macos")]
mod mac_menu;
#[cfg(target_os = "macos")]
mod mac_notify;
#[cfg(windows)]
mod win;

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
  #[cfg(windows)]
  win::log_panics();
  let builder = tauri::Builder::default();
  // First, so a second launch hands its arguments over before anything else starts.
  #[cfg(windows)]
  let builder = builder
    .plugin(tauri_plugin_single_instance::init(|app, args, _cwd| win::second_launch(app, &args)))
    .plugin(tauri_plugin_updater::Builder::new().build())
    .plugin(tauri_plugin_autostart::Builder::new().build());
  #[cfg(windows)]
  let builder = builder.invoke_handler(tauri::generate_handler![win::take_crash_report]);
  let builder = builder
    .plugin(tauri_plugin_devicekey::init())
    .plugin(tauri_plugin_passkey::init())
    .plugin(tauri_plugin_listen::init())
    .plugin(tauri_plugin_speak::init())
    .plugin(tauri_plugin_sharetarget::init())
    .plugin(tauri_plugin_savefile::init())
    .plugin(tauri_plugin_homewidgets::init())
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
  #[cfg(target_os = "macos")]
  let builder = builder.menu(mac_menu::build).on_menu_event(mac_menu::clicked);
  // The desktop config declares no window, so the window opens here with its seed.
  #[cfg(desktop)]
  let builder = builder.setup(desktop::open);
  let app = builder.build(tauri::generate_context!()).expect("error while running the aterm app");
  app.run(|_app, _event| {
    #[cfg(windows)]
    win::run_event(_app, &_event);
  });
}
