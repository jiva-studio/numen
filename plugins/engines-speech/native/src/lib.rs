//! The functions of TinyASR that Numen calls, behind a C boundary no panic passes.
//!
//! Every function returns a [`Status`]. A function with a `text` argument leaves a string there, the result or the
//! message of the failure, which the caller gives back to [`numen_speech_free_text`]. A session or a file whose call
//! panicked refuses every later call.
//!
//! Calls on one session or one file are made one at a time. The calls on a model may come from several threads.

use std::any::Any;
use std::ffi::{CStr, CString, c_char};
use std::panic::{AssertUnwindSafe, catch_unwind};
use std::sync::Arc;

use tinyasr::{Models, Options, Session, Transcription};

mod json;

#[repr(i32)]
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Status {
    Ok = 0,
    Failed = 1,
    Panicked = 2,
}

/// A loaded model.
pub struct Model(Arc<Models>);

/// A recognition over a model it keeps loaded. `work` is dropped before `_models`, which it borrows from.
struct Run<T> {
    work: Option<T>,
    _models: Arc<Models>,
}

/// The recognition of sound that is still coming.
pub struct Live(Run<Session<'static>>);

/// The recognition of a recording.
pub struct File(Run<Transcription<'static>>);

type Outcome = Result<String, String>;

impl<T> Run<T> {
    fn start(model: &Model, open: impl FnOnce(&'static Models) -> Result<T, String>) -> Result<Run<T>, String> {
        let models = Arc::clone(&model.0);
        // SAFETY: the models stay at one address inside the Arc, which this value holds longer than `work`.
        let borrowed: &'static Models = unsafe { &*Arc::as_ptr(&models) };
        Ok(Run { work: Some(open(borrowed)?), _models: models })
    }

    /// Runs `call` with the recognition out of its place, so a panic leaves the place empty.
    fn call<R>(&mut self, call: impl FnOnce(&mut T) -> R) -> Result<R, String> {
        let mut work = self.work.take().ok_or("the recognition stopped after a failure")?;
        let result = call(&mut work);
        self.work = Some(work);
        Ok(result)
    }
}

fn get_message(panic: &(dyn Any + Send)) -> String {
    let what = panic.downcast_ref::<&str>().copied().or_else(|| panic.downcast_ref::<String>().map(String::as_str));
    format!("the recognizer panicked: {}", what.unwrap_or("no message"))
}

/// Runs `body` and leaves its string in `text`. An empty result leaves null there.
///
/// # Safety
/// `text` is null or valid for one write.
unsafe fn guard(text: *mut *mut c_char, body: impl FnOnce() -> Outcome) -> Status {
    let (status, words) = match catch_unwind(AssertUnwindSafe(body)) {
        Ok(Ok(words)) => (Status::Ok, words),
        Ok(Err(message)) => (Status::Failed, message),
        Err(panic) => {
            let message = get_message(&*panic);
            // The drop of a panic's payload can panic too.
            std::mem::forget(panic);
            (Status::Panicked, message)
        }
    };
    if !text.is_null() {
        let owned = if words.is_empty() { std::ptr::null_mut() } else { CString::new(words.replace('\0', "")).map_or(std::ptr::null_mut(), CString::into_raw) };
        // SAFETY: `text` is valid for a write by the contract of this function.
        unsafe { text.write(owned) };
    }
    status
}

/// # Safety
/// `text` is null or a string that ends with a zero byte.
unsafe fn read_text<'a>(text: *const c_char) -> Result<&'a str, String> {
    if text.is_null() {
        return Err("a string argument is null".into());
    }
    // SAFETY: `text` ends with a zero byte by the contract of this function.
    unsafe { CStr::from_ptr(text) }.to_str().map_err(|_| "a string argument is not UTF-8".into())
}

/// # Safety
/// `sound` is valid for reads of `count` samples, or `count` is zero.
unsafe fn read_sound<'a>(sound: *const f32, count: usize) -> &'a [f32] {
    if sound.is_null() || count == 0 {
        return &[];
    }
    // SAFETY: `sound` holds `count` samples by the contract of this function.
    unsafe { std::slice::from_raw_parts(sound, count) }
}

fn write_handle<T>(handle: *mut *mut T, value: T) {
    // SAFETY: every caller passes the out argument of an exported function, valid for one write.
    unsafe { handle.write(Box::into_raw(Box::new(value))) };
}

/// Loads a recognizer and the speech detector from their unpacked files. The steps of a recognition run on `threads`
/// threads.
///
/// # Safety
/// The paths are strings that end with a zero byte; `model` and `text` are valid for one write.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn numen_speech_open_model(
    recognizer: *const c_char, detector: *const c_char, threads: u32, model: *mut *mut Model, text: *mut *mut c_char,
) -> Status {
    // SAFETY: the contract of this function is that of the calls inside.
    unsafe {
        guard(text, || {
            let mut models = Models::load_file(read_text(recognizer)?, read_text(detector)?)?;
            models.set_threads(threads as usize);
            write_handle(model, Model(Arc::new(models)));
            Ok(String::new())
        })
    }
}

/// Leaves the language codes of the model in `text` as a JSON array.
///
/// # Safety
/// `model` is open; `text` is valid for one write.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn numen_speech_list_languages(model: *const Model, text: *mut *mut c_char) -> Status {
    // SAFETY: `model` is open.
    unsafe { guard(text, || Ok(json::write_strings(&(*model).0.langs()))) }
}

/// Closes the model. Its memory is freed once the recognitions over it are closed.
///
/// # Safety
/// `model` is null or open, and is not used after this call.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn numen_speech_close_model(model: *mut Model) -> Status {
    // SAFETY: a handle that is not null came from `write_handle`.
    unsafe { guard(std::ptr::null_mut(), || { close(model); Ok(String::new()) }) }
}

/// # Safety
/// `handle` is null or came from `write_handle`, and is not used after this call.
unsafe fn close<T>(handle: *mut T) {
    if !handle.is_null() {
        // SAFETY: the box was made by `write_handle`.
        drop(unsafe { Box::from_raw(handle) });
    }
}

/// Starts the recognition of sound that is still coming, in one language of the model.
///
/// # Safety
/// `model` is open; `language` ends with a zero byte; `live` and `text` are valid for one write.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn numen_speech_open_live(
    model: *const Model, language: *const c_char, live: *mut *mut Live, text: *mut *mut c_char,
) -> Status {
    // SAFETY: the contract of this function is that of the calls inside.
    unsafe {
        guard(text, || {
            let language = read_text(language)?;
            let run = Run::start(&*model, |models| Session::new(models, language, Options::default()))?;
            write_handle(live, Live(run));
            Ok(String::new())
        })
    }
}

/// Adds 16 kHz mono samples and leaves what changed in `text`, as a JSON array of events.
///
/// # Safety
/// `live` is open; `sound` holds `count` samples; `text` is valid for one write.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn numen_speech_push_live(live: *mut Live, sound: *const f32, count: usize, text: *mut *mut c_char) -> Status {
    // SAFETY: the contract of this function is that of the calls inside.
    unsafe { guard(text, || (*live).0.call(|session| json::write_events(&session.push(read_sound(sound, count))))) }
}

/// Ends the sound and leaves the last events in `text`, as a JSON array.
///
/// # Safety
/// `live` is open; `text` is valid for one write.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn numen_speech_finish_live(live: *mut Live, text: *mut *mut c_char) -> Status {
    // SAFETY: `live` is open.
    unsafe { guard(text, || (*live).0.call(|session| json::write_events(&session.finish()))) }
}

/// # Safety
/// `live` is null or open, and is not used after this call.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn numen_speech_close_live(live: *mut Live) -> Status {
    // SAFETY: a handle that is not null came from `write_handle`.
    unsafe { guard(std::ptr::null_mut(), || { close(live); Ok(String::new()) }) }
}

/// Starts the recognition of a recording, in one language of the model.
///
/// # Safety
/// `model` is open; `language` ends with a zero byte; `file` and `text` are valid for one write.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn numen_speech_open_file(
    model: *const Model, language: *const c_char, file: *mut *mut File, text: *mut *mut c_char,
) -> Status {
    // SAFETY: the contract of this function is that of the calls inside.
    unsafe {
        guard(text, || {
            let language = read_text(language)?;
            let run = Run::start(&*model, |models| Transcription::new(models, language, tinyasr::DEFAULT_BEAM))?;
            write_handle(file, File(run));
            Ok(String::new())
        })
    }
}

/// Adds 16 kHz mono samples to the recording.
///
/// # Safety
/// `file` is open; `sound` holds `count` samples; `text` is valid for one write.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn numen_speech_push_file(file: *mut File, sound: *const f32, count: usize, text: *mut *mut c_char) -> Status {
    // SAFETY: the contract of this function is that of the calls inside.
    unsafe { guard(text, || (*file).0.call(|work| { work.push(read_sound(sound, count)); String::new() })) }
}

/// Ends the recording: the pieces that are left can be read.
///
/// # Safety
/// `file` is open; `text` is valid for one write.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn numen_speech_finish_file(file: *mut File, text: *mut *mut c_char) -> Status {
    // SAFETY: `file` is open.
    unsafe { guard(text, || (*file).0.call(|work| { work.finish(); String::new() })) }
}

/// Recognizes the next piece and leaves it in `text` as a JSON object, or null where the recording needs more sound or
/// has ended. `end` of the piece is the second the next piece starts at.
///
/// # Safety
/// `file` is open; `text` is valid for one write.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn numen_speech_read_piece(file: *mut File, text: *mut *mut c_char) -> Status {
    // SAFETY: `file` is open.
    unsafe {
        guard(text, || {
            (*file).0.call(|work| work.next().map_or_else(String::new, |words| json::write_piece(&words, Transcription::position(work))))
        })
    }
}

/// # Safety
/// `file` is null or open, and is not used after this call.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn numen_speech_close_file(file: *mut File) -> Status {
    // SAFETY: a handle that is not null came from `write_handle`.
    unsafe { guard(std::ptr::null_mut(), || { close(file); Ok(String::new()) }) }
}

/// # Safety
/// `text` is null or a string a function of this library left, and is not used after this call.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn numen_speech_free_text(text: *mut c_char) {
    if !text.is_null() {
        // SAFETY: the string was made by `guard`.
        drop(unsafe { CString::from_raw(text) });
    }
}

/// Panics on the calling thread, or on a worker thread.
///
/// # Safety
/// `text` is valid for one write.
#[cfg(feature = "test-panic")]
#[unsafe(no_mangle)]
pub unsafe extern "C" fn numen_speech_panic(is_on_worker: bool, text: *mut *mut c_char) -> Status {
    // SAFETY: `text` is valid for one write.
    unsafe {
        guard(text, || {
            if !is_on_worker {
                panic!("requested by a test");
            }
            std::thread::scope(|scope| {
                scope.spawn(|| panic!("requested by a test"));
            });
            Ok(String::new())
        })
    }
}

#[cfg(test)]
mod tests;
