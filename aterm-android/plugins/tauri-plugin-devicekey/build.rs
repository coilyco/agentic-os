const COMMANDS: &[&str] = &["status", "enroll", "sign", "sign_approval", "forget"];

fn main() {
  tauri_plugin::Builder::new(COMMANDS)
    .android_path("android")
    .build();
}
