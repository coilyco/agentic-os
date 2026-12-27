const COMMANDS: &[&str] = &["available", "start", "poll", "stop"];

fn main() {
  tauri_plugin::Builder::new(COMMANDS)
    .android_path("android")
    .build();
}
