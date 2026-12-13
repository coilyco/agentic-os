//! Mac notifications through `UNUserNotificationCenter`, since macOS silently drops the
//! official plugin's (COI-3517): tooling-aterm-client/references/native-notify.md.

use std::{sync::mpsc, time::Duration};

use block2::{DynBlock, RcBlock};
use objc2::{AnyThread, DefinedClass, define_class, msg_send, rc::Retained, runtime::Bool, runtime::ProtocolObject};
use objc2_foundation::{NSBundle, NSError, NSObject, NSObjectProtocol, NSString};
use objc2_user_notifications::{
  UNAuthorizationOptions, UNAuthorizationStatus, UNMutableNotificationContent, UNNotification, UNNotificationPresentationOptions,
  UNNotificationRequest, UNNotificationResponse, UNNotificationSettings, UNUserNotificationCenter, UNUserNotificationCenterDelegate,
};
use serde::{Deserialize, Serialize};
use tauri::{AppHandle, Manager};

/// Long enough for a person to answer the system's permission prompt.
const PROMPT_WAIT: Duration = Duration::from_secs(120);
const ANSWER_WAIT: Duration = Duration::from_secs(5);

/// What a tap opens. It rides as the notification's identifier, so a second notification
/// about the same seat or page replaces the first.
#[derive(Serialize, Deserialize, Debug, PartialEq)]
pub struct Target {
  pub session: String,
  #[serde(skip_serializing_if = "Option::is_none")]
  pub page: Option<String>,
}

/// The script that hands a tap to the page. JSON is a valid script literal, so nothing
/// in a seat's name can leave the string it arrives in.
pub fn tap_script(identifier: &str) -> Option<String> {
  let target: Target = serde_json::from_str(identifier).ok()?;
  let detail = serde_json::to_string(&target).ok()?;
  Some(format!("window.dispatchEvent(new CustomEvent('aterm:notification-tap',{{detail:{detail}}}))"))
}

/// The center raises an exception in a binary outside an app bundle, such as a dev run.
fn center() -> Option<Retained<UNUserNotificationCenter>> {
  NSBundle::mainBundle().bundleIdentifier()?;
  Some(UNUserNotificationCenter::currentNotificationCenter())
}

define_class!(
  // SAFETY: NSObject has no subclassing requirements, and this class adds no Drop.
  #[unsafe(super(NSObject))]
  #[name = "TreehouseNotificationDelegate"]
  #[ivars = AppHandle]
  struct Delegate;

  unsafe impl NSObjectProtocol for Delegate {}

  unsafe impl UNUserNotificationCenterDelegate for Delegate {
    // The page chose to notify, so show it with the app in front too. It chimes itself.
    #[unsafe(method(userNotificationCenter:willPresentNotification:withCompletionHandler:))]
    fn will_present(
      &self,
      _center: &UNUserNotificationCenter,
      _notification: &UNNotification,
      done: &DynBlock<dyn Fn(UNNotificationPresentationOptions)>,
    ) {
      done.call((UNNotificationPresentationOptions::Banner | UNNotificationPresentationOptions::List,));
    }

    #[unsafe(method(userNotificationCenter:didReceiveNotificationResponse:withCompletionHandler:))]
    fn did_receive(&self, _center: &UNUserNotificationCenter, response: &UNNotificationResponse, done: &DynBlock<dyn Fn()>) {
      let identifier = response.notification().request().identifier().to_string();
      if let (Some(script), Some(window)) = (tap_script(&identifier), self.ivars().get_webview_window("main")) {
        let _ = window.unminimize();
        let _ = window.show();
        let _ = window.set_focus();
        let _ = window.eval(script);
      }
      done.call(());
    }
  }
);

/// Takes the center's delegate, once, for the life of the app.
pub fn install(app: &AppHandle) {
  let Some(center) = center() else { return };
  let this = Delegate::alloc().set_ivars(app.clone());
  // SAFETY: NSObject's init takes no arguments and returns the initialised object.
  let delegate: Retained<Delegate> = unsafe { msg_send![super(this), init] };
  center.setDelegate(Some(ProtocolObject::from_ref(&*delegate)));
  // The center holds its delegate weakly.
  std::mem::forget(delegate);
}

/// True when allowed, false when refused or unavailable, None when never asked.
#[tauri::command]
pub async fn mac_notification_state() -> Option<bool> {
  tauri::async_runtime::spawn_blocking(|| {
    let Some(center) = center() else { return Some(false) };
    let (tx, rx) = mpsc::channel();
    let answer = RcBlock::new(move |settings: std::ptr::NonNull<UNNotificationSettings>| {
      // SAFETY: the center passes a live settings object for the length of this call.
      let _ = tx.send(unsafe { settings.as_ref() }.authorizationStatus());
    });
    center.getNotificationSettingsWithCompletionHandler(&answer);
    match rx.recv_timeout(ANSWER_WAIT) {
      Ok(UNAuthorizationStatus::NotDetermined) => None,
      Ok(UNAuthorizationStatus::Denied) | Err(_) => Some(false),
      Ok(_) => Some(true),
    }
  })
  .await
  .unwrap_or(Some(false))
}

/// Shows the system's prompt the first time. True only when the person allowed it.
#[tauri::command]
pub async fn mac_notification_ask() -> Result<bool, String> {
  tauri::async_runtime::spawn_blocking(|| {
    let center = center().ok_or("not running from an app bundle")?;
    let (tx, rx) = mpsc::channel();
    let answer = RcBlock::new(move |granted: Bool, error: *mut NSError| {
      // SAFETY: the error is null or a live NSError for the length of this call.
      let failed = unsafe { error.as_ref() }.map(|e| e.localizedDescription().to_string());
      let _ = tx.send(failed.map_or(Ok(granted.as_bool()), Err));
    });
    let options = UNAuthorizationOptions::Alert | UNAuthorizationOptions::Sound;
    center.requestAuthorizationWithOptions_completionHandler(options, &answer);
    rx.recv_timeout(PROMPT_WAIT).map_err(|_| "no answer from the system".to_string())?
  })
  .await
  .map_err(|e| e.to_string())?
  .inspect_err(|e| eprintln!("treehouse: notification permission: {e}"))
}

/// Posts one notification and reports what the system said, so a refusal is not silent.
#[tauri::command]
pub async fn mac_notification_post(title: String, body: String, session: String, page: Option<String>) -> Result<(), String> {
  tauri::async_runtime::spawn_blocking(move || {
    let center = center().ok_or("not running from an app bundle")?;
    let identifier = serde_json::to_string(&Target { session, page }).map_err(|e| e.to_string())?;
    let content = UNMutableNotificationContent::new();
    content.setTitle(&NSString::from_str(&title));
    content.setBody(&NSString::from_str(&body));
    let request = UNNotificationRequest::requestWithIdentifier_content_trigger(&NSString::from_str(&identifier), &content, None);
    let (tx, rx) = mpsc::channel();
    let answer = RcBlock::new(move |error: *mut NSError| {
      // SAFETY: the error is null or a live NSError for the length of this call.
      let _ = tx.send(unsafe { error.as_ref() }.map(|e| e.localizedDescription().to_string()));
    });
    center.addNotificationRequest_withCompletionHandler(&request, Some(&answer));
    match rx.recv_timeout(ANSWER_WAIT) {
      Ok(None) => Ok(()),
      Ok(Some(error)) => Err(error),
      Err(_) => Err("no answer from the system".to_string()),
    }
  })
  .await
  .map_err(|e| e.to_string())?
  .inspect_err(|e| eprintln!("treehouse: notification not posted: {e}"))
}

#[cfg(test)]
mod tests {
  use super::*;

  #[test]
  fn a_tap_hands_the_page_its_seat_and_page() {
    let script = tap_script(r#"{"session":"a-seat","page":"p1"}"#).unwrap();
    assert!(script.ends_with(r#"{detail:{"session":"a-seat","page":"p1"}}))"#), "{script}");
  }

  #[test]
  fn a_name_cannot_leave_its_string() {
    let script = tap_script(r#"{"session":"\"}));alert(1)//"}"#).unwrap();
    assert!(script.contains(r#"{"session":"\"}));alert(1)//"}"#), "{script}");
  }

  #[test]
  fn an_identifier_that_is_not_ours_does_nothing() {
    assert_eq!(tap_script("3f2a"), None);
  }
}
