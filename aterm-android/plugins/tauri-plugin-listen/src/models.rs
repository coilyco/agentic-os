use serde::{Deserialize, Serialize};

/// `available`. Whether a speech recognizer exists, and the microphone grant.
#[derive(Debug, Clone, PartialEq, Eq, Deserialize, Serialize)]
pub struct Availability {
  pub available: bool,
  /// `granted`, `denied` or `prompt`. Only `prompt` can still ask.
  pub permission: String,
}

/// One finished phrase. `seq` rises with each one.
#[derive(Debug, Clone, PartialEq, Eq, Deserialize, Serialize)]
pub struct Phrase {
  pub seq: u32,
  pub text: String,
}

/// `poll`, `seq` being the newest phrase's number. Design: references/android-listen.md.
#[derive(Debug, Clone, PartialEq, Eq, Deserialize, Serialize)]
pub struct Heard {
  pub listening: bool,
  pub phrases: Vec<Phrase>,
  pub seq: u32,
  pub error: Option<i32>,
}

#[cfg(test)]
mod tests {
  use super::*;

  #[test]
  fn kotlin_answer_decodes() {
    let wire = serde_json::json!({
      "listening": true,
      "phrases": [{"seq": 2, "text": "hello world"}, {"seq": 3, "text": "this is a test"}],
      "seq": 3,
      "error": null
    });
    let heard: Heard = serde_json::from_value(wire).unwrap();
    assert!(heard.listening);
    assert_eq!(heard.phrases.len(), 2);
    assert_eq!(heard.phrases[1], Phrase { seq: 3, text: "this is a test".into() });
    assert_eq!(heard.seq, 3);
    assert_eq!(heard.error, None);
  }

  #[test]
  fn a_stop_on_an_error_carries_its_code() {
    let wire = serde_json::json!({"listening": false, "phrases": [], "seq": 0, "error": 9});
    let heard: Heard = serde_json::from_value(wire).unwrap();
    assert!(!heard.listening);
    assert_eq!(heard.error, Some(9));
  }

  #[test]
  fn the_availability_answer_decodes() {
    let wire = serde_json::json!({"available": true, "permission": "prompt"});
    let seen: Availability = serde_json::from_value(wire).unwrap();
    assert!(seen.available);
    assert_eq!(seen.permission, "prompt");
  }
}
