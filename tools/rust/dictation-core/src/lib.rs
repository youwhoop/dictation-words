//! dictation-core —— 单词听写配套核心算法（零第三方依赖）
//!
//! 逻辑逐行对齐现有工程，方便独立跑校验、批量处理、以及将来平滑下沉到 Android：
//!   * `parse_words`   ← app/src/main/assets/index.html 的 `parseWordsFromText`
//!   * `sort_ocr`      ← MainActivity.java 的 `sortOcrText`（row 容差 16px / col 容差 24px）
//!   * `voice_url`     ← index.html 的 `voiceUrl`（有道词典 type=1 英式 / type=2 美式）
//!
//! 同时导出 C ABI，若日后采用「只下沉 Rust」方案可直接编译成 .so 复用，无需重写算法。

use std::collections::HashSet;
use std::ffi::{c_char, CStr, CString};
use std::slice;

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Word {
    pub en: String,
    pub zh: String,
}

/// JS 正则 `[A-Za-z][A-Za-z'\u2019-]*`：首字符必须是 ASCII 字母，
/// 后续允许 ASCII 字母、ASCII 撇号、弯引号 U+2019、连字符。
fn is_token_char(c: char) -> bool {
    c.is_ascii_alphabetic() || c == '\'' || c == '\u{2019}' || c == '-'
}

fn is_cjk(c: char) -> bool {
    ('\u{4e00}'..='\u{9fa5}').contains(&c)
}

/// 取一行里第一个英文 token（等价于 JS `line.match(...)[0]`）
pub fn first_english_token(line: &str) -> Option<String> {
    let cs: Vec<char> = line.chars().collect();
    let mut i = 0;
    while i < cs.len() {
        if cs[i].is_ascii_alphabetic() {
            let mut j = i + 1;
            while j < cs.len() && is_token_char(cs[j]) {
                j += 1;
            }
            return Some(cs[i..j].iter().collect());
        }
        i += 1;
    }
    None
}

/// JS `(line.match(/[\u4e00-\u9fa5]+/g)||[]).join(' ')`：连续汉字成段，段间空格
pub fn chinese_segments(line: &str) -> Vec<String> {
    let mut out = Vec::new();
    let mut cur = String::new();
    for c in line.chars() {
        if is_cjk(c) {
            cur.push(c);
        } else if !cur.is_empty() {
            out.push(std::mem::take(&mut cur));
        }
    }
    if !cur.is_empty() {
        out.push(cur);
    }
    out
}

/// 对齐 `parseWordsFromText`：按行解析，取首个英文词，弯引号归一为 `'`，
/// 小写去重，中文释义取该行所有汉字段。
pub fn parse_words(text: &str) -> Vec<Word> {
    let mut out: Vec<Word> = Vec::new();
    let mut seen: HashSet<String> = HashSet::new();
    for raw in text.split('\n') {
        // JS 用 /\r?\n/ 分行
        let line = raw.strip_suffix('\r').unwrap_or(raw);
        let en0 = match first_english_token(line) {
            Some(t) => t,
            None => continue,
        };
        let en = en0.replace('\u{2019}', "'");
        let key = en.to_lowercase();
        if seen.contains(&key) {
            continue;
        }
        seen.insert(key);
        let zh = chinese_segments(line).join(" ");
        out.push(Word { en, zh });
    }
    out
}

pub fn json_escape(s: &str) -> String {
    let mut o = String::with_capacity(s.len() + 8);
    for c in s.chars() {
        match c {
            '"' => o.push_str("\\\""),
            '\\' => o.push_str("\\\\"),
            '\n' => o.push_str("\\n"),
            '\r' => o.push_str("\\r"),
            '\t' => o.push_str("\\t"),
            c if (c as u32) < 0x20 => o.push_str(&format!("\\u{:04x}", c as u32)),
            c => o.push(c),
        }
    }
    o
}

/// 与 JS `JSON.stringify(parseWordsFromText(...))` 完全同形
pub fn words_to_json(ws: &[Word]) -> String {
    let parts: Vec<String> = ws
        .iter()
        .map(|w| {
            format!(
                "{{\"en\":\"{}\",\"zh\":\"{}\"}}",
                json_escape(&w.en),
                json_escape(&w.zh)
            )
        })
        .collect();
    format!("[{}]", parts.join(","))
}

/// OCR 行坐标（对齐 ML Kit `Text.Line.getBoundingBox()`）
#[derive(Debug, Clone, Copy)]
pub struct OcrRect {
    pub left: i32,
    pub top: i32,
}

/// 对齐 `MainActivity.sortOcrText(Text, order)`：
///   * row：`top` 差 > 16px 才按 top 排，否则按 left（同一行容差 16px）
///   * col：`left` 差 > 24px 才按 left 排，否则按 top（同一列容差 24px）
/// 使用稳定排序，与 Java `List.sort`(TimSort) 保持一致。
pub fn sort_ocr(entries: &[(OcrRect, String)], by_column: bool) -> Vec<String> {
    let mut idx: Vec<usize> = (0..entries.len()).collect();
    idx.sort_by(|&a, &b| {
        let ra = entries[a].0;
        let rb = entries[b].0;
        if by_column {
            let d = ra.left - rb.left;
            if d.abs() > 24 {
                d.cmp(&0)
            } else {
                (ra.top - rb.top).cmp(&0)
            }
        } else {
            let d = ra.top - rb.top;
            if d.abs() > 16 {
                d.cmp(&0)
            } else {
                (ra.left - rb.left).cmp(&0)
            }
        }
    });
    idx.into_iter()
        .filter_map(|i| {
            let t = entries[i].1.trim();
            if t.is_empty() {
                None
            } else {
                Some(t.to_string())
            }
        })
        .collect()
}

/// 解析 `left,top,text` 行（text 可含逗号）
pub fn parse_ocr_lines(text: &str) -> Vec<(OcrRect, String)> {
    let mut out = Vec::new();
    for line in text.lines() {
        let line = line.trim_end_matches('\r');
        if line.trim().is_empty() {
            continue;
        }
        let mut it = line.splitn(3, ',');
        let left = it.next().and_then(|v| v.trim().parse::<i32>().ok());
        let top = it.next().and_then(|v| v.trim().parse::<i32>().ok());
        let txt = it.next().unwrap_or("").to_string();
        if let (Some(l), Some(t)) = (left, top) {
            out.push((OcrRect { left: l, top: t }, txt));
        }
    }
    out
}

/// 对齐 JS `encodeURIComponent`：不编码 A-Za-z0-9 - _ . ! ~ * ' ( )
pub fn encode_uri_component(s: &str) -> String {
    let mut o = String::with_capacity(s.len());
    for &b in s.as_bytes() {
        if b.is_ascii_alphanumeric()
            || matches!(b, b'-' | b'_' | b'.' | b'!' | b'~' | b'*' | b'\'' | b'(' | b')')
        {
            o.push(b as char);
        } else {
            o.push_str(&format!("%{:02X}", b));
        }
    }
    o
}

/// 对齐 `voiceUrl(en,acc)`：acc = "uk" → type=1（英式），其余 → type=2（美式）
pub fn voice_url(en: &str, acc: &str) -> String {
    let t = if acc == "uk" { 1 } else { 2 };
    format!(
        "https://dict.youdao.com/dictvoice?audio={}&type={}",
        encode_uri_component(en),
        t
    )
}

// ---------- C ABI：为将来「只下沉 Rust」预留，当前 APK 不引用 ----------

/// 传入 UTF-8 文本，返回 `JSON.stringify` 同形的词表 JSON 字符串；用完调 `dc_free_string`。
#[no_mangle]
pub unsafe extern "C" fn dc_parse_words_json(text: *const u8, n: usize) -> *mut c_char {
    if text.is_null() {
        return std::ptr::null_mut();
    }
    let bytes = slice::from_raw_parts(text, n);
    let s = String::from_utf8_lossy(bytes);
    let js = words_to_json(&parse_words(&s));
    CString::new(js).map(|c| c.into_raw()).unwrap_or(std::ptr::null_mut())
}

/// 传入单词与口音（"uk"/"us"），返回真人音 URL；用完调 `dc_free_string`。
#[no_mangle]
pub unsafe extern "C" fn dc_voice_url(word: *const c_char, accent: *const c_char) -> *mut c_char {
    if word.is_null() {
        return std::ptr::null_mut();
    }
    let w = CStr::from_ptr(word).to_string_lossy();
    let a = if accent.is_null() {
        "us".to_string()
    } else {
        CStr::from_ptr(accent).to_string_lossy().to_string()
    };
    CString::new(voice_url(&w, &a))
        .map(|c| c.into_raw())
        .unwrap_or(std::ptr::null_mut())
}

#[no_mangle]
pub unsafe extern "C" fn dc_free_string(p: *mut c_char) {
    if !p.is_null() {
        drop(CString::from_raw(p));
    }
}
