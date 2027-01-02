use std::fmt;

use serde::{Deserialize, Serialize};

/// `register`'s answer: the body of treehouse.push.app-register.v1 less `platform`.
/// The token addresses this phone, so `Debug` hides it.
#[derive(Clone, PartialEq, Eq, Deserialize, Serialize)]
pub struct Registered {
  pub token: String,
  pub device: String,
  /// The installed app build. Old plugin answers carry none.
  #[serde(default)]
  pub version: String,
}

/// Kotlin's `token` answer, null before the first `register`.
#[cfg_attr(desktop, allow(dead_code))]
#[derive(Clone, Default, PartialEq, Eq, Deserialize, Serialize)]
pub(crate) struct Token {
  pub token: Option<String>,
}

/// A tapped push: the seat (`session`) or, for a `reachable` push, only the machine.
/// It carries ids and no text, so `Debug` shows it. A key missing here is dropped.
#[derive(Clone, Debug, PartialEq, Eq, Deserialize, Serialize)]
pub struct Tap {
  pub kind: String,
  pub daemon_id: String,
  pub session: Option<String>,
  pub tag: String,
  /// The Treehouse page a page push opens in place of the seat.
  #[serde(default)]
  pub page: Option<String>,
  /// "approve" or "deny", when an approval's button was pressed rather than its body.
  #[serde(default)]
  pub choice: Option<String>,
}

/// Kotlin's `takeTap` answer.
#[cfg_attr(desktop, allow(dead_code))]
#[derive(Clone, Debug, Default, PartialEq, Eq, Deserialize, Serialize)]
pub(crate) struct Taken {
  pub tap: Option<Tap>,
}

impl fmt::Debug for Registered {
  fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
    f.debug_struct("Registered").field("token", &"<hidden>").field("device", &self.device).finish()
  }
}

impl fmt::Debug for Token {
  fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
    f.debug_struct("Token").field("token", &self.token.as_ref().map(|_| "<hidden>")).finish()
  }
}

#[cfg(test)]
mod tests {
  use super::*;

  #[test]
  fn the_token_never_reaches_a_debug_line() {
    let token = "fGc0:APA91bSecretTokenValue";
    let shown = format!(
      "{:?} {:?}",
      Registered { token: token.into(), device: "Pixel 8".into(), version: "0.74.0".into() },
      Token { token: Some(token.into()) }
    );
    assert!(!shown.contains("APA91b") && shown.contains("Pixel 8"), "{shown}");
  }

  #[test]
  fn kotlin_answers_decode() {
    let registered: Registered = serde_json::from_value(serde_json::json!({"token": "t:1", "device": "Pixel 8", "version": "0.74.0"})).unwrap();
    assert_eq!(registered.token, "t:1");
    assert_eq!(registered.version, "0.74.0");
    let old: Registered = serde_json::from_value(serde_json::json!({"token": "t:1", "device": "Pixel 8"})).unwrap();
    assert_eq!(old.version, "");
    let none: Token = serde_json::from_value(serde_json::json!({"token": null})).unwrap();
    assert_eq!(none, Token::default());
  }

  #[test]
  fn a_seat_tap_and_a_machine_tap_decode() {
    let seat: Taken = serde_json::from_value(serde_json::json!({"tap": {
      "kind": "ask", "daemon_id": "d1", "session": "eng-platform-tender-beetle", "tag": "aterm-eng-platform-tender-beetle"
    }}))
    .unwrap();
    assert_eq!(seat.tap.unwrap().session.as_deref(), Some("eng-platform-tender-beetle"));
    let machine: Taken = serde_json::from_value(serde_json::json!({"tap": {
      "kind": "reachable", "daemon_id": "d1", "session": null, "tag": "treehouse-reachable-d1"
    }}))
    .unwrap();
    assert_eq!(machine.tap.unwrap().session, None);
    let nothing: Taken = serde_json::from_value(serde_json::json!({"tap": null})).unwrap();
    assert_eq!(nothing, Taken::default());
  }

  // The keys are `PushPlugin.accept`'s, which `PushTapTest` pins on the Kotlin side.
  #[test]
  fn a_page_tap_and_an_approval_tap_keep_their_page_and_choice() {
    let page: Taken = serde_json::from_value(serde_json::json!({"tap": {
      "kind": "notify", "daemon_id": "d1", "session": null, "tag": "treehouse-page-1",
      "page": "pg_abcdefghijklmnopqrst", "choice": null
    }}))
    .unwrap();
    assert_eq!(page.tap.as_ref().unwrap().page.as_deref(), Some("pg_abcdefghijklmnopqrst"));
    let approval: Taken = serde_json::from_value(serde_json::json!({"tap": {
      "kind": "approval", "daemon_id": "d1", "session": "eng-platform-tender-beetle",
      "tag": "treehouse-approval-7", "page": null, "choice": "approve"
    }}))
    .unwrap();
    let approval = approval.tap.unwrap();
    assert_eq!(approval.choice.as_deref(), Some("approve"));
    assert_eq!(approval.page, None);
    // What `take_tap` hands the page is this struct serialised, so the keys survive it.
    let sent = serde_json::to_value(&approval).unwrap();
    assert_eq!(sent["choice"], "approve");
    assert!(sent["page"].is_null());
  }

  #[test]
  fn an_older_answer_without_page_or_choice_still_decodes() {
    let old: Taken = serde_json::from_value(serde_json::json!({"tap": {
      "kind": "ask", "daemon_id": "d1", "session": "s", "tag": "t"
    }}))
    .unwrap();
    let tap = old.tap.unwrap();
    assert_eq!((tap.page, tap.choice), (None, None));
  }
}
