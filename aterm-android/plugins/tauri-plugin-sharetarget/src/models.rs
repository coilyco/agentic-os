use serde::{Deserialize, Serialize};

/// One shared file the plugin holds a copy of. `read` fetches its bytes by `id`.
#[derive(Debug, Clone, PartialEq, Eq, Deserialize, Serialize)]
pub struct SharedFile {
  pub id: String,
  pub name: String,
  pub mime: String,
  pub size: u64,
}

/// Why one shared item was left out. A closed set, so the page can say each in words.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Deserialize, Serialize)]
#[serde(rename_all = "snake_case")]
pub enum Reason {
  /// Over the plugin's copy cap.
  TooBig,
  /// The sender's grant ended, the file is gone, or it is not another app's to share.
  Unreadable,
  /// More items than one message carries.
  TooMany,
  /// The phone had no room for the copy.
  NoSpace,
  /// A picked item that is not a PNG, JPEG, GIF or WebP, such as a HEIC or a video.
  NotImage,
}

#[derive(Debug, Clone, PartialEq, Eq, Deserialize, Serialize)]
pub struct Skipped {
  pub name: String,
  pub reason: Reason,
}

/// `share`. One web address for Android's share sheet, and the name it goes out under.
#[derive(Debug, Clone, PartialEq, Eq, Deserialize, Serialize)]
pub struct ShareRequest {
  pub url: String,
  pub title: String,
}

/// `take`. Everything the Share menu handed the app since the last take, then forgotten.
/// `text` is words or a link from the sender, for the words box.
#[derive(Debug, Clone, Default, PartialEq, Eq, Deserialize, Serialize)]
pub struct Shared {
  pub files: Vec<SharedFile>,
  pub skipped: Vec<Skipped>,
  pub text: Option<String>,
}

/// One picture `pick_images` read in Kotlin, bytes and all.
#[derive(Debug, Clone, PartialEq, Eq, Deserialize, Serialize)]
pub struct PickedImage {
  pub name: String,
  pub mime: String,
  pub data: String,
}

/// `pick_images`. What the Photo Picker handed back, two empty lists on a cancel.
#[derive(Debug, Clone, Default, PartialEq, Eq, Deserialize, Serialize)]
pub struct Picked {
  pub images: Vec<PickedImage>,
  pub skipped: Vec<Skipped>,
}

/// `read`. Base64 of the bytes asked for.
#[derive(Debug, Clone, Default, PartialEq, Eq, Deserialize, Serialize)]
pub struct Piece {
  pub data: String,
}

#[cfg(test)]
mod tests {
  use super::*;

  #[test]
  fn the_empty_answer_is_what_a_page_with_nothing_waiting_gets() {
    assert_eq!(
      serde_json::to_value(Shared::default()).unwrap(),
      serde_json::json!({"files": [], "skipped": [], "text": null})
    );
  }

  #[test]
  fn every_reason_the_page_switches_on_round_trips() {
    for name in ["too_big", "unreadable", "too_many", "no_space", "not_image"] {
      let reason: Reason = serde_json::from_value(serde_json::json!(name)).unwrap();
      assert_eq!(serde_json::to_value(reason).unwrap(), serde_json::json!(name));
    }
  }

  #[test]
  fn kotlin_answer_decodes() {
    let wire = serde_json::json!({
      "files": [{"id": "1", "name": "clip.mp4", "mime": "video/mp4", "size": 80_000_000_u64}],
      "skipped": [{"name": "big.mov", "reason": "too_big"}],
      "text": "look at this"
    });
    let shared: Shared = serde_json::from_value(wire).unwrap();
    assert_eq!(shared.files[0].size, 80_000_000);
    assert_eq!(shared.skipped[0].reason, Reason::TooBig);
    assert_eq!(shared.text.as_deref(), Some("look at this"));
  }

  #[test]
  fn a_cancelled_pick_is_two_empty_lists_and_a_heic_is_named_not_image() {
    assert_eq!(serde_json::to_value(Picked::default()).unwrap(), serde_json::json!({"images": [], "skipped": []}));
    let wire = serde_json::json!({
      "images": [{"name": "a.png", "mime": "image/png", "data": "AAEC"}],
      "skipped": [{"name": "b.heic", "reason": "not_image"}, {"name": "e.png", "reason": "too_many"}]
    });
    let picked: Picked = serde_json::from_value(wire).unwrap();
    assert_eq!(picked.images[0].data, "AAEC");
    assert_eq!(picked.skipped[0].reason, Reason::NotImage);
    assert_eq!(picked.skipped[1].reason, Reason::TooMany);
  }
}
