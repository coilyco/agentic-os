//! Why the Windows app ended, under %LOCALAPPDATA%\Treehouse\logs (COI-5566).
//! Std only, so `rustc --test` runs it alone. See references/windows.md.

use std::{
  fs::{self, OpenOptions},
  io::Write,
  path::{Path, PathBuf},
  time::{SystemTime, UNIX_EPOCH},
};

const LOG: &str = "treehouse.log";
const OLD: &str = "treehouse.1.log";
/// Present while the app runs, so a start that finds it knows the last run was cut off.
const MARKER: &str = "running";
/// A panic or cut-off run, held for the page to send only on a yes (COI-5644).
const REPORT: &str = "report";
const LONGEST_REPORT: usize = 2000;
const LIMIT: u64 = 256 * 1024;
const WIDEST: usize = 300;

pub fn dir() -> Option<PathBuf> {
  std::env::var_os("LOCALAPPDATA").map(|base| Path::new(&base).join("Treehouse").join("logs"))
}

/// One event on one line. A log that cannot be written never stops the app.
pub fn line(dir: &Path, event: &str) {
  let _ = fs::create_dir_all(dir);
  let path = dir.join(LOG);
  if fs::metadata(&path).is_ok_and(|log| log.len() >= LIMIT) {
    let _ = fs::rename(&path, dir.join(OLD));
  }
  let event: String = event.chars().map(|c| if c.is_control() { ' ' } else { c }).take(WIDEST).collect();
  if let Ok(mut log) = OpenOptions::new().create(true).append(true).open(&path) {
    let _ = writeln!(log, "{} pid {} {event}", now(), std::process::id());
  }
}

pub fn started(dir: &Path, version: &str) {
  if let Ok(previous) = fs::read_to_string(dir.join(MARKER)) {
    line(dir, &format!("the previous run was cut off with no exit line: {previous}"));
    // A panic's own report says more, so it is not written over.
    if !dir.join(REPORT).exists() {
      keep(dir, "cut-off", &previous);
    }
  }
  line(dir, &format!("start version {version}"));
  let _ = fs::write(dir.join(MARKER), format!("pid {} version {version} started {}", std::process::id(), now()));
}

pub fn panicked(dir: &Path, panic: &str) {
  line(dir, panic);
  let run = fs::read_to_string(dir.join(MARKER)).unwrap_or_default();
  keep(dir, "panic", &format!("{panic}\n{run}"));
}

fn keep(dir: &Path, kind: &str, text: &str) {
  let text: String = text.chars().take(LONGEST_REPORT).collect();
  let _ = fs::create_dir_all(dir);
  let _ = fs::write(dir.join(REPORT), format!("{kind}\n{text}"));
}

/// The waiting report as its kind and text, once.
pub fn take_report(dir: &Path) -> Option<(String, String)> {
  let report = fs::read_to_string(dir.join(REPORT)).ok()?;
  let _ = fs::remove_file(dir.join(REPORT));
  report.split_once('\n').map(|(kind, text)| (kind.to_owned(), text.to_owned()))
}

pub fn ended(dir: &Path, reason: &str) {
  line(dir, &format!("exit: {reason}"));
  let _ = fs::remove_file(dir.join(MARKER));
}

fn now() -> String {
  utc(SystemTime::now().duration_since(UNIX_EPOCH).map_or(0, |since| since.as_secs()))
}

/// Unix seconds as UTC, by the days-to-civil arithmetic, to spare a date dependency.
fn utc(seconds: u64) -> String {
  let (days, rest) = (seconds / 86_400, seconds % 86_400);
  let shifted = days + 719_468;
  let era = shifted / 146_097;
  let of_era = shifted % 146_097;
  let year_of_era = (of_era - of_era / 1_460 + of_era / 36_524 - of_era / 146_096) / 365;
  let of_year = of_era - (365 * year_of_era + year_of_era / 4 - year_of_era / 100);
  let shifted_month = (5 * of_year + 2) / 153;
  let day = of_year - (153 * shifted_month + 2) / 5 + 1;
  let month = if shifted_month < 10 { shifted_month + 3 } else { shifted_month - 9 };
  let year = year_of_era + era * 400 + u64::from(month <= 2);
  format!("{year:04}-{month:02}-{day:02}T{:02}:{:02}:{:02}Z", rest / 3600, rest / 60 % 60, rest % 60)
}

#[cfg(test)]
mod tests {
  use super::*;

  fn scratch(name: &str) -> PathBuf {
    let dir = std::env::temp_dir().join(format!("exit-log-{name}-{}", std::process::id()));
    let _ = fs::remove_dir_all(&dir);
    dir
  }

  #[test]
  fn a_cut_off_run_is_reported_and_a_clean_one_is_not() {
    let dir = scratch("marker");
    started(&dir, "1.0.0");
    ended(&dir, "window closed");
    started(&dir, "1.0.1");
    let log = fs::read_to_string(dir.join(LOG)).unwrap();
    assert!(log.contains("exit: window closed") && !log.contains("cut off"), "{log}");
    started(&dir, "1.0.2");
    let log = fs::read_to_string(dir.join(LOG)).unwrap();
    assert!(log.contains("cut off with no exit line: pid") && log.contains("version 1.0.1 started"), "{log}");
  }

  #[test]
  fn an_event_stays_one_bounded_line_and_the_log_rotates() {
    let dir = scratch("rotate");
    line(&dir, &format!("panic:\n{}", "x".repeat(1000)));
    assert_eq!(fs::read_to_string(dir.join(LOG)).unwrap().lines().count(), 1);
    fs::write(dir.join(LOG), vec![b'x'; LIMIT as usize]).unwrap();
    line(&dir, "after");
    assert_eq!(fs::metadata(dir.join(OLD)).unwrap().len(), LIMIT);
    assert!(fs::read_to_string(dir.join(LOG)).unwrap().contains("after"));
  }

  #[test]
  fn a_report_waits_once_and_a_panic_outranks_the_cut_off_it_causes() {
    let dir = scratch("report");
    started(&dir, "1.0.0");
    assert_eq!(take_report(&dir), None);
    started(&dir, "1.0.1");
    let (kind, text) = take_report(&dir).unwrap();
    assert!(kind == "cut-off" && text.contains("version 1.0.0"), "{kind} {text}");
    assert_eq!(take_report(&dir), None);
    panicked(&dir, "panicked at src/win.rs:1:1:\nboom");
    started(&dir, "1.0.2");
    let (kind, text) = take_report(&dir).unwrap();
    assert!(kind == "panic" && text.contains("boom") && text.contains("version 1.0.1"), "{kind} {text}");
  }

  #[test]
  fn seconds_read_as_utc() {
    assert_eq!(utc(0), "1970-01-01T00:00:00Z");
    assert_eq!(utc(951_827_696), "2000-02-29T12:34:56Z");
    assert_eq!(utc(1_700_000_000), "2023-11-14T22:13:20Z");
  }
}
