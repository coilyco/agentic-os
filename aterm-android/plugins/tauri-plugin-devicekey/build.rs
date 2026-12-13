const COMMANDS: &[&str] = &["status", "enroll", "sign", "sign_approval", "forget", "session_read", "session_write", "session_clear"];

fn main() {
  tauri_plugin::Builder::new(COMMANDS)
    .android_path("android")
    .build();
}
