use std::sync::atomic::{AtomicBool, Ordering};

use super::*;

fn take(text: *mut c_char) -> String {
    if text.is_null() {
        return String::new();
    }
    // SAFETY: the string came from `guard`.
    let taken = unsafe { CStr::from_ptr(text) }.to_str().unwrap().to_owned();
    unsafe { numen_speech_free_text(text) };
    taken
}

fn call(body: impl FnOnce() -> Outcome) -> (Status, String) {
    let mut text = std::ptr::null_mut();
    // SAFETY: `text` is a local place.
    let status = unsafe { guard(&mut text, body) };
    (status, take(text))
}

#[test]
fn a_panic_is_a_failure_with_its_message() {
    assert_eq!(call(|| panic!("no layer 7")), (Status::Panicked, "the recognizer panicked: no layer 7".into()));
    assert_eq!(call(|| panic!("no layer {}", 7)), (Status::Panicked, "the recognizer panicked: no layer 7".into()));
}

#[test]
fn a_result_and_an_error_are_told_apart() {
    assert_eq!(call(|| Ok("words".into())), (Status::Ok, "words".into()));
    assert_eq!(call(|| Err("no file".into())), (Status::Failed, "no file".into()));
    assert_eq!(call(|| Ok(String::new())), (Status::Ok, String::new()));
}

#[test]
fn a_model_that_is_not_there_is_an_error() {
    let (mut model, mut text) = (std::ptr::null_mut(), std::ptr::null_mut());
    let path = CString::new("/nowhere/model.tzf").unwrap();
    // SAFETY: every pointer is a local place or a string.
    let status = unsafe { numen_speech_open_model(path.as_ptr(), path.as_ptr(), 2, &mut model, &mut text) };
    assert_eq!(status, Status::Failed);
    assert!(model.is_null() && !take(text).is_empty());
}

#[test]
fn json_escapes_what_it_must() {
    let word = tinyasr::Word { text: "a\"\\\n".into(), start: 0.5, end: 1.0, join: true };
    assert_eq!(json::write_piece(&[word], 2.0), r#"{"words":[{"text":"a\"\\\u000a","start":0.50,"end":1.00,"isJoined":true}],"end":2.00}"#);
}

/// The panic of a worker thread passes the frames of TinyASR and comes back as a failure; the recognition refuses the
/// next call and the model still works.
#[test]
#[ignore = "requires the models: see fetch-models.sh"]
fn a_panic_of_a_worker_thread_is_a_failure() {
    static MUST_PANIC: AtomicBool = AtomicBool::new(false);
    let folder = concat!(env!("CARGO_MANIFEST_DIR"), "/models");
    let mut models = Models::load_file(format!("{folder}/en-ru-uk.tzf"), format!("{folder}/silero_vad.onnx")).unwrap();
    models.set_parallel_for(4, |count, task| {
        std::thread::scope(|scope| {
            for at in 0..count {
                scope.spawn(move || {
                    assert!(!MUST_PANIC.load(Ordering::Relaxed), "a worker failed");
                    task(at);
                });
            }
        });
    });
    let model = Model(Arc::new(models));
    // On a machine slower than speech TinyASR leaves the streaming pass out, and with it the workers. A clock that
    // stands still keeps the pass.
    let open = |models| Session::new(models, "ru", Options { clock: Some(Box::new(|| 0.0)), ..Options::default() });
    let mut live = Run::start(&model, open).unwrap();
    let second = [0.0; 16_000];

    assert_eq!(call(|| live.call(|session| json::write_events(&session.push(&second)))).0, Status::Ok);
    MUST_PANIC.store(true, Ordering::Relaxed);
    let (status, message) = call(|| live.call(|session| json::write_events(&session.push(&second))));
    assert_eq!(status, Status::Panicked, "{message}");
    assert_eq!(call(|| live.call(|session| json::write_events(&session.push(&second)))).0, Status::Failed);
    MUST_PANIC.store(false, Ordering::Relaxed);

    let mut next = Run::start(&model, open).unwrap();
    assert_eq!(call(|| next.call(|session| json::write_events(&session.push(&second)))).0, Status::Ok);
}
