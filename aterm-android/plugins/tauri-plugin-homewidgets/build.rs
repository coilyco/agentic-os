const COMMANDS: &[&str] = &["sync", "pin"];

fn main() {
  tauri_plugin::Builder::new(COMMANDS)
    .android_path("android")
    .build();
}
