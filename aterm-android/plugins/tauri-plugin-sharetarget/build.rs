const COMMANDS: &[&str] = &["take", "read", "release", "share", "pick_images"];

fn main() {
  tauri_plugin::Builder::new(COMMANDS)
    .android_path("android")
    .build();
}
