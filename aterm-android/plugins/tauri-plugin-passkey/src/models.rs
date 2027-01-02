use serde::{Deserialize, Serialize};

/// `get`. The credential as the daemon reads it: the WebAuthn JSON Credential Manager
/// returns, forwarded untouched so no byte of the signed data is re-encoded here.
#[derive(Debug, Clone, PartialEq, Eq, Deserialize, Serialize)]
pub struct Assertion {
  #[serde(rename = "responseJson")]
  pub response_json: String,
}

#[cfg(test)]
mod tests {
  use super::*;

  #[test]
  fn kotlin_answer_decodes_and_the_page_reads_it_by_its_camel_case_name() {
    let wire = serde_json::json!({"responseJson": "{\"id\":\"abc\"}"});
    let assertion: Assertion = serde_json::from_value(wire).unwrap();
    assert_eq!(assertion.response_json, "{\"id\":\"abc\"}");
    let back = serde_json::to_value(assertion).unwrap();
    assert!(back.get("response_json").is_none());
    assert_eq!(back["responseJson"], "{\"id\":\"abc\"}");
  }
}
