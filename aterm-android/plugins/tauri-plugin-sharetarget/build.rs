const COMMANDS: &[&str] = &["take", "read", "release", "share"];

fn main() {
  tauri_plugin::Builder::new(COMMANDS)
    .android_path("android")
    .build();
}
