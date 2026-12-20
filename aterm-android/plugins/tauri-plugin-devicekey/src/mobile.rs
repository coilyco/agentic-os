use tauri::{
  AppHandle, Runtime,
  plugin::{PluginApi, PluginHandle},
};

use crate::error::Result;
use crate::models::{EnrollArgs, Enrolled, LabelArgs, Session, SignArgs, Signed, Status, ValueArgs};

const ANDROID_PACKAGE: &str = "dev.coilyco.treehouse.devicekey";

pub fn init<R: Runtime, C: serde::de::DeserializeOwned>(
  _app: &AppHandle<R>,
  api: PluginApi<R, C>,
) -> Result<DeviceKey<R>> {
  let handle = api.register_android_plugin(ANDROID_PACKAGE, "DeviceKeyPlugin")?;
  Ok(DeviceKey(handle))
}

/// The Kotlin `DeviceKeyPlugin`, called through Tauri's mobile plugin bridge.
pub struct DeviceKey<R: Runtime>(PluginHandle<R>);

impl<R: Runtime> DeviceKey<R> {
  pub fn status(&self, label: Option<String>) -> Result<Status> {
    Ok(self.0.run_mobile_plugin("status", LabelArgs { label })?)
  }

  pub fn enroll(&self, challenge: String, label: Option<String>) -> Result<Enrolled> {
    Ok(self.0.run_mobile_plugin("enroll", EnrollArgs { challenge, label })?)
  }

  pub fn sign(&self, challenge: String, prompt: Option<String>, label: Option<String>) -> Result<Signed> {
    Ok(self.0.run_mobile_plugin("sign", SignArgs { challenge, prompt, label })?)
  }

  pub fn sign_approval(&self, challenge: String, prompt: Option<String>, label: Option<String>) -> Result<Signed> {
    Ok(self.0.run_mobile_plugin("signApproval", SignArgs { challenge, prompt, label })?)
  }

  pub fn forget(&self, label: Option<String>) -> Result<()> {
    Ok(self.0.run_mobile_plugin("forget", LabelArgs { label })?)
  }

  pub fn session_read(&self) -> Result<Session> {
    Ok(self.0.run_mobile_plugin("sessionRead", ())?)
  }

  pub fn session_write(&self, value: String) -> Result<()> {
    Ok(self.0.run_mobile_plugin("sessionWrite", ValueArgs { value })?)
  }

  pub fn session_clear(&self) -> Result<()> {
    Ok(self.0.run_mobile_plugin("sessionClear", ())?)
  }

  pub fn resume_read(&self) -> Result<Session> {
    Ok(self.0.run_mobile_plugin("resumeRead", ())?)
  }

  pub fn resume_write(&self, value: String) -> Result<()> {
    Ok(self.0.run_mobile_plugin("resumeWrite", ValueArgs { value })?)
  }

  pub fn resume_clear(&self) -> Result<()> {
    Ok(self.0.run_mobile_plugin("resumeClear", ())?)
  }
}
