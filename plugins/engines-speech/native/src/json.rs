//! The results of a recognition as JSON.

use std::fmt::Write;

use tinyasr::{Event, Word};

fn write_list<T>(out: &mut String, items: &[T], mut write_item: impl FnMut(&mut String, &T)) {
    out.push('[');
    for (at, item) in items.iter().enumerate() {
        if at > 0 {
            out.push(',');
        }
        write_item(out, item);
    }
    out.push(']');
}

fn write_string(out: &mut String, text: &str) {
    out.push('"');
    for character in text.chars() {
        match character {
            '"' | '\\' => {
                out.push('\\');
                out.push(character);
            }
            control if control < ' ' => {
                let _ = write!(out, "\\u{:04x}", control as u32);
            }
            _ => out.push(character),
        }
    }
    out.push('"');
}

fn write_words(out: &mut String, words: &[Word]) {
    write_list(out, words, |out, word| {
        out.push_str("{\"text\":");
        write_string(out, &word.text);
        let _ = write!(out, ",\"start\":{:.2},\"end\":{:.2},\"isJoined\":{}}}", word.start, word.end, word.join);
    });
}

pub fn write_strings(items: &[&str]) -> String {
    let mut out = String::new();
    write_list(&mut out, items, |out, item| write_string(out, item));
    out
}

/// Writes the final words of each event as `final`, and the words that may still change as `open`.
pub fn write_events(events: &[Event]) -> String {
    let shown: Vec<&Event> = events.iter().filter(|event| matches!(event, Event::Commit(_) | Event::Partial { .. })).collect();
    if shown.is_empty() {
        return String::new();
    }
    let mut out = String::new();
    write_list(&mut out, &shown, |out, event| match event {
        Event::Commit(words) => {
            out.push_str("{\"final\":");
            write_words(out, words);
            out.push('}');
        }
        Event::Partial { open, tail } => {
            out.push_str("{\"open\":");
            write_words(out, &[open.as_slice(), tail.as_slice()].concat());
            out.push('}');
        }
        Event::Replace(_) | Event::Eou { .. } => {}
    });
    out
}

pub fn write_piece(words: &[Word], end: f32) -> String {
    let mut out = String::from("{\"words\":");
    write_words(&mut out, words);
    let _ = write!(out, ",\"end\":{end:.2}}}");
    out
}
