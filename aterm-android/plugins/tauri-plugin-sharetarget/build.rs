const COMMANDS: &[&str] = &["take", "share"];

fn main() {
  tauri_plugin::Builder::new(COMMANDS)
    .android_path("android")
    .build();
}
