//! ASWebAuthenticationSession on a Mac, so the system's saved passkeys answer the page
//! (RFC 8252). Nothing here logs: the completion carries a one-use code.

use std::cell::RefCell;
use std::collections::HashSet;
use std::sync::Arc;
use std::sync::atomic::{AtomicBool, AtomicI32, Ordering};
use std::time::{Duration, Instant};

use block2::RcBlock;
use core_foundation::base::{CFType, TCFType};
use core_foundation::boolean::CFBoolean;
use core_foundation::dictionary::{CFDictionary, CFDictionaryRef};
use core_foundation::number::{CFNumber, CFNumberRef};
use core_foundation::string::CFString;
use core_graphics::window::{copy_window_info, kCGNullWindowID, kCGWindowIsOnscreen, kCGWindowLayer, kCGWindowBounds, kCGWindowListOptionAll, kCGWindowNumber, kCGWindowOwnerName, kCGWindowOwnerPID};
use objc2::rc::Retained;
use objc2::runtime::ProtocolObject;
use objc2::{AnyThread, DefinedClass, MainThreadMarker, MainThreadOnly, define_class, msg_send};
use objc2_app_kit::{NSApplicationActivationOptions, NSRunningApplication, NSWindow};
use objc2_authentication_services::{
  ASPresentationAnchor, ASWebAuthenticationPresentationContextProviding, ASWebAuthenticationSession,
};
use objc2_foundation::{NSError, NSObject, NSObjectProtocol, NSString, NSURL};
use serde_json::json;
use tauri::{AppHandle, Manager, Runtime, Url};

use crate::error::{Error, Result};
use crate::listeners::Listeners;
use crate::rules;
use crate::seen::{self, Window};

struct AnchorIvars {
  window: Retained<NSWindow>,
}

define_class!(
  #[unsafe(super(NSObject))]
  #[thread_kind = MainThreadOnly]
  #[name = "CoilycoSignInAnchor"]
  #[ivars = AnchorIvars]
  struct Anchor;

  unsafe impl NSObjectProtocol for Anchor {}

  unsafe impl ASWebAuthenticationPresentationContextProviding for Anchor {
    #[unsafe(method_id(presentationAnchorForWebAuthenticationSession:))]
    fn anchor(&self, _session: &ASWebAuthenticationSession) -> Retained<ASPresentationAnchor> {
      Retained::into_super(Retained::into_super(self.ivars().window.clone()))
    }
  }
);

impl Anchor {
  fn new(mtm: MainThreadMarker, window: Retained<NSWindow>) -> Retained<Self> {
    let this = Self::alloc(mtm).set_ivars(AnchorIvars { window });
    unsafe { msg_send![super(this), init] }
  }
}

/// The session holds its presentation provider weakly, so both live until it completes.
struct Active {
  _session: Retained<ASWebAuthenticationSession>,
  _anchor: Retained<Anchor>,
}

thread_local! {
  // Main thread only: begin starts a session there and its completion ends it there.
  static ACTIVE: RefCell<Option<Active>> = const { RefCell::new(None) };
}

fn other(message: &str) -> Error {
  Error { code: "other".into(), message: message.into() }
}

pub fn start<R: Runtime>(app: &AppHandle<R>, listeners: Arc<Listeners>, shown: Arc<AtomicI32>, url: &Url) -> Result<()> {
  let (answer, wait) = std::sync::mpsc::channel();
  let (handle, url) = (app.clone(), url.clone());
  app.run_on_main_thread(move || {
    let _ = answer.send(begin(&handle, &listeners, &shown, &url));
  })?;
  wait.recv().map_err(|_| other("the main thread did not answer"))?
}

fn window_of<R: Runtime>(app: &AppHandle<R>) -> Result<Retained<NSWindow>> {
  let window = app.webview_windows().into_values().next().ok_or_else(|| other("no window to present from"))?;
  let raw = window.ns_window()?;
  // SAFETY: tauri hands back the window's own NSWindow, and retain adds a count.
  unsafe { Retained::retain(raw.cast::<NSWindow>()) }.ok_or_else(|| other("the window has no NSWindow"))
}

fn begin<R: Runtime>(app: &AppHandle<R>, listeners: &Arc<Listeners>, shown: &Arc<AtomicI32>, url: &Url) -> Result<()> {
  let mtm = MainThreadMarker::new().ok_or_else(|| other("not on the main thread"))?;
  let anchor = Anchor::new(mtm, window_of(app)?);
  let target = NSURL::URLWithString(&NSString::from_str(url.as_str())).ok_or_else(|| other("not an address"))?;
  let scheme = NSString::from_str(rules::SCHEME);
  let sink = listeners.clone();
  // Taken before the session starts, so only the window it opens is new.
  let known: HashSet<i64> = windows().iter().map(|window| window.number).collect();
  let finished = Arc::new(AtomicBool::new(false));
  let ended = finished.clone();
  let completion = RcBlock::new(move |returned: *mut NSURL, _failure: *mut NSError| {
    ended.store(true, Ordering::Relaxed);
    ACTIVE.with(|active| active.borrow_mut().take());
    // SAFETY: AppKit passes nil or a live object for the length of this call.
    let address = unsafe { returned.as_ref() }.and_then(|returned| returned.absoluteString()).map(|text| text.to_string());
    match address.filter(|address| rules::is_return(address)) {
      Some(url) => sink.emit("return", &json!({ "url": url })),
      // A cancel and every other failure alike: the page needs to know it is gone.
      None => sink.emit("closed", &json!({})),
    };
  });
  #[allow(deprecated)] // the callback-object initialiser needs macOS 14.5, and the app's floor is 13
  let session = unsafe {
    ASWebAuthenticationSession::initWithURL_callbackURLScheme_completionHandler(
      ASWebAuthenticationSession::alloc(),
      &target,
      Some(&scheme),
      RcBlock::as_ptr(&completion).cast(),
    )
  };
  unsafe { session.setPresentationContextProvider(Some(ProtocolObject::from_ref(&*anchor))) };
  ACTIVE.with(|active| *active.borrow_mut() = Some(Active { _session: session.clone(), _anchor: anchor }));
  // SAFETY: the session is configured and on the main thread, which start requires.
  if unsafe { session.start() } {
    watch(listeners.clone(), shown.clone(), known, finished);
    Ok(())
  } else {
    ACTIVE.with(|active| active.borrow_mut().take());
    Err(other("the session did not start"))
  }
}

/// How long after the session starts a window is looked for, and how often.
const WATCH_FOR: Duration = Duration::from_secs(15);
const WATCH_EVERY: Duration = Duration::from_millis(250);

fn windows() -> Vec<Window> {
  let Some(list) = copy_window_info(kCGWindowListOptionAll, kCGNullWindowID) else { return Vec::new() };
  list
    .iter()
    .filter_map(|item| {
      // SAFETY: each element CoreGraphics puts in this array is a window's dictionary.
      let entry: CFDictionary<CFString, CFType> = unsafe { CFDictionary::wrap_under_get_rule(*item as CFDictionaryRef) };
      // SAFETY: the keys are CoreGraphics's own constants.
      let key = |name| unsafe { CFString::wrap_under_get_rule(name) };
      let number = |name| entry.find(key(name)).and_then(|value| value.downcast::<CFNumber>()).and_then(|value| value.to_i64());
      Some(Window {
        number: number(unsafe { kCGWindowNumber })?,
        pid: i32::try_from(number(unsafe { kCGWindowOwnerPID })?).ok()?,
        owner: entry.find(key(unsafe { kCGWindowOwnerName })).and_then(|value| value.downcast::<CFString>()).map(|value| value.to_string()).unwrap_or_default(),
        layer: number(unsafe { kCGWindowLayer })?,
        width: side(&entry, "Width"),
        height: side(&entry, "Height"),
        // A window on another desktop leaves the key out, which reads as not on screen.
        onscreen: entry.find(key(unsafe { kCGWindowIsOnscreen })).and_then(|value| value.downcast::<CFBoolean>()).is_some_and(bool::from),
      })
    })
    .collect()
}

/// One side of a window's bounds, 0 when the window lists none.
fn side(entry: &CFDictionary<CFString, CFType>, name: &str) -> f64 {
  // SAFETY: the key is CoreGraphics's own constant.
  let Some(bounds) = entry.find(unsafe { CFString::wrap_under_get_rule(kCGWindowBounds) }).and_then(|value| value.downcast::<CFDictionary>()) else { return 0.0 };
  let key = CFString::new(name);
  // SAFETY: a bounds dictionary holds CFNumber values under Width and Height.
  bounds.find(key.as_concrete_TypeRef().cast()).map_or(0.0, |value| unsafe { CFNumber::wrap_under_get_rule(*value as CFNumberRef) }.to_f64().unwrap_or(0.0))
}

/// Tells the page which app opened the sign-in window and whether it is in front, so a
/// window on another desktop is named instead of left to look like nothing happened.
fn watch(listeners: Arc<Listeners>, shown: Arc<AtomicI32>, known: HashSet<i64>, finished: Arc<AtomicBool>) {
  let ours = i32::try_from(std::process::id()).unwrap_or(0);
  shown.store(0, Ordering::Relaxed);
  std::thread::spawn(move || {
    let until = Instant::now() + WATCH_FOR;
    while Instant::now() < until && !finished.load(Ordering::Relaxed) {
      let seen = windows();
      if let Some(window) = seen::first_new(&known, &seen, ours) {
        shown.store(window.pid, Ordering::Relaxed);
        listeners.emit("shown", &json!({ "app": window.owner, "onscreen": window.onscreen }));
        return;
      }
      std::thread::sleep(WATCH_EVERY);
    }
  });
}

/// Brings forward the app the last `shown` event named, which makes macOS switch to the
/// desktop its windows are on. Never an app the page chooses.
pub fn reveal<R: Runtime>(app: &AppHandle<R>, shown: &Arc<AtomicI32>) -> Result<()> {
  let pid = shown.load(Ordering::Relaxed);
  if pid == 0 {
    return Err(other("no sign-in window is known"));
  }
  let (answer, wait) = std::sync::mpsc::channel();
  app.run_on_main_thread(move || {
    let result = NSRunningApplication::runningApplicationWithProcessIdentifier(pid)
      .ok_or_else(|| other("that app has quit"))
      .and_then(|running| {
        #[allow(deprecated)] // the cooperative activate needs macOS 14, and the app's floor is 13
        let brought = running.activateWithOptions(NSApplicationActivationOptions::ActivateAllWindows);
        if brought { Ok(()) } else { Err(other("macOS did not bring it forward")) }
      });
    let _ = answer.send(result);
  })?;
  wait.recv().map_err(|_| other("the main thread did not answer"))?
}
