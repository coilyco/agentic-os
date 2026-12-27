use std::path::PathBuf;
use std::process::Command;

const COMMANDS: &[&str] = &["status", "enroll", "sign", "sign_approval", "forget", "session_read", "session_write", "session_clear", "resume_read", "resume_write", "resume_clear"];

fn run(command: &mut Command) -> String {
  let out = command.output().unwrap_or_else(|error| panic!("{command:?}: {error}"));
  assert!(out.status.success(), "{command:?}: {}", String::from_utf8_lossy(&out.stderr));
  String::from_utf8_lossy(&out.stdout).trim().to_string()
}

// CryptoKit is reached only from Swift. Command Line Tools are enough to build it.
fn swift() {
  println!("cargo:rerun-if-changed=swift/enclave.swift");
  let out = PathBuf::from(std::env::var("OUT_DIR").unwrap());
  let arch = match std::env::var("CARGO_CFG_TARGET_ARCH").unwrap().as_str() {
    "aarch64" => "arm64".to_string(),
    other => other.to_string(),
  };
  let sdk = run(Command::new("xcrun").args(["--sdk", "macosx", "--show-sdk-path"]));
  let swiftc = PathBuf::from(run(Command::new("xcrun").args(["--find", "swiftc"])));
  run(
    Command::new(&swiftc)
      .args(["-emit-library", "-static", "-parse-as-library", "-O", "-module-name", "TreehouseEnclave"])
      .args(["-target", &format!("{arch}-apple-macosx13.0"), "-sdk", &sdk, "-o"])
      .arg(out.join("libtreehouse_enclave.a"))
      .arg("swift/enclave.swift"),
  );
  println!("cargo:rustc-link-search=native={}", out.display());
  println!("cargo:rustc-link-lib=static=treehouse_enclave");
  // Where the Swift runtime's link stubs sit, in the SDK and beside the compiler.
  println!("cargo:rustc-link-search=native={sdk}/usr/lib/swift");
  println!("cargo:rustc-link-search=native={}", swiftc.parent().unwrap().join("../lib/swift/macosx").display());
  for framework in ["CryptoKit", "LocalAuthentication", "Security", "Foundation"] {
    println!("cargo:rustc-link-lib=framework={framework}");
  }
}

fn main() {
  tauri_plugin::Builder::new(COMMANDS)
    .android_path("android")
    .build();
  if std::env::var("CARGO_CFG_TARGET_OS").as_deref() == Ok("macos") {
    swift();
  }
}
