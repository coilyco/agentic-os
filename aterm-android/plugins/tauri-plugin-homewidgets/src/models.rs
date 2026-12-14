use serde::{Deserialize, Serialize};

/// Whether the launcher took the request to add a widget. The person still confirms it.
#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct Pinned {
  pub asked: bool,
}
