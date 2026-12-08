use dictation_core::{
    chinese_segments, parse_ocr_lines, parse_words, sort_ocr, voice_url, words_to_json,
    json_escape,
};
use std::collections::HashSet;
use std::env;
use std::fs;

const HELP: &str = "\
dictation-core 0.1.0 —— 单词听写配套核心算法（对齐 APK 内 JS / Java 实现）

用法:
  dictation-core parse <file> [--json]       解析词表 → [{en,zh}]
  dictation-core sort  <file> [--order row|col] [--json]
                                             OCR 行排序（输入 left,top,text）
  dictation-core check <file> [--bank words.tsv] [--json]
                                             词表体检报告
  dictation-core bank  <words.tsv>          词库统计
  dictation-core url   <word> [us|uk]       真人音地址
  dictation-core version                    版本与算法来源
";

fn read(path: &str) -> String {
    fs::read_to_string(path).unwrap_or_else(|e| {
        eprintln!("读取失败 {}: {}", path, e);
        std::process::exit(2);
    })
}

fn has(args: &[String], flag: &str) -> bool {
    args.iter().any(|a| a == flag)
}

fn opt(args: &[String], key: &str, default: &str) -> String {
    let mut i = 0;
    while i < args.len() {
        if args[i] == key && i + 1 < args.len() {
            return args[i + 1].clone();
        }
        i += 1;
    }
    default.to_string()
}

fn json_str_array(v: &[String]) -> String {
    let parts: Vec<String> = v.iter().map(|s| format!("\"{}\"", json_escape(s))).collect();
    format!("[{}]", parts.join(","))
}

fn cmd_parse(args: &[String]) {
    let ws = parse_words(&read(&args[0]));
    if has(args, "--json") {
        println!("{}", words_to_json(&ws));
    } else {
        for (i, w) in ws.iter().enumerate() {
            println!("{:>4}. {:<24} {}", i + 1, w.en, w.zh);
        }
        eprintln!("共 {} 个单词", ws.len());
    }
}

fn cmd_sort(args: &[String]) {
    let by_col = opt(args, "--order", "row") == "col";
    let entries = parse_ocr_lines(&read(&args[0]));
    let lines = sort_ocr(&entries, by_col);
    if has(args, "--json") {
        println!("{}", json_str_array(&lines));
    } else {
        for l in &lines {
            println!("{}", l);
        }
    }
}

fn cmd_check(args: &[String]) {
    let text = read(&args[0]);
    let ws = parse_words(&text);
    let raw_lines: Vec<&str> = text.split('\n').map(|l| l.trim_end_matches('\r')).collect();
    let non_empty = raw_lines.iter().filter(|l| !l.trim().is_empty()).count();
    let no_en = raw_lines
        .iter()
        .filter(|l| !l.trim().is_empty() && dictation_core::first_english_token(l).is_none())
        .count();
    // 重复：按小写 key 统计（JS 解析里会被丢弃）
    let mut seen: HashSet<String> = HashSet::new();
    let mut dup = 0usize;
    for l in &raw_lines {
        if let Some(t) = dictation_core::first_english_token(l) {
            let k = t.replace('\u{2019}', "'").to_lowercase();
            if !seen.insert(k) {
                dup += 1;
            }
        }
    }
    let no_zh = ws.iter().filter(|w| w.zh.is_empty()).count();
    let bad_char = ws
        .iter()
        .filter(|w| !w.en.chars().all(|c| c.is_ascii_alphabetic() || c == '\'' || c == '-'))
        .count();

    let bank_path = opt(args, "--bank", "");
    let (bank_total, in_bank, out_bank): (usize, usize, Vec<String>) = if bank_path.is_empty() {
        (0, 0, Vec::new())
    } else {
        let bank: HashSet<String> = read(&bank_path)
            .lines()
            .filter_map(|l| l.split('\t').next().map(|s| s.to_lowercase()))
            .collect();
        let miss: Vec<String> = ws
            .iter()
            .filter(|w| !bank.contains(&w.en.to_lowercase()))
            .map(|w| w.en.clone())
            .collect();
        (bank.len(), ws.len() - miss.len(), miss)
    };

    if has(args, "--json") {
        println!(
            "{{\"lines\":{},\"nonEmpty\":{},\"words\":{},\"duplicates\":{},\"noChinese\":{},\"noEnglishLines\":{},\"badChars\":{},\"bankTotal\":{},\"inBank\":{},\"outBank\":{}}}",
            raw_lines.len(),
            non_empty,
            ws.len(),
            dup,
            no_zh,
            no_en,
            bad_char,
            bank_total,
            in_bank,
            json_str_array(&out_bank)
        );
    } else {
        println!("== 词表体检：{} ==", args[0]);
        println!("总行数            : {}", raw_lines.len());
        println!("非空行            : {}", non_empty);
        println!("解析出单词        : {}", ws.len());
        println!("重复词(大小写无关): {}", dup);
        println!("无中文释义        : {}", no_zh);
        println!("无英文行(已跳过)  : {}", no_en);
        println!("异常字符单词      : {}", bad_char);
        if !bank_path.is_empty() {
            println!("内置词库          : {} 词，命中 {} / 未命中 {}", bank_total, in_bank, out_bank.len());
            if !out_bank.is_empty() {
                println!("未命中词          : {}", out_bank.join(", "));
            }
        }
        // 逐行展示中文切分结果，便于人工校对
        println!("\n-- 中文释义切分预览 --");
        for (i, l) in raw_lines.iter().enumerate().take(12) {
            println!("{:>3} | {:<34} | {}", i + 1, l, chinese_segments(l).join(" "));
        }
    }
}

fn cmd_bank(args: &[String]) {
    let txt = read(&args[0]);
    let rows: Vec<(&str, &str)> = txt
        .lines()
        .filter_map(|l| {
            let mut it = l.splitn(2, '\t');
            Some((it.next()?, it.next().unwrap_or("")))
        })
        .collect();
    let mut keys: HashSet<String> = HashSet::new();
    let mut with_zh = 0usize;
    let mut lens: Vec<usize> = Vec::new();
    let mut longest = "";
    for (en, zh) in &rows {
        keys.insert(en.to_lowercase());
        if !zh.is_empty() {
            with_zh += 1;
        }
        lens.push(en.len());
        if en.len() > longest.len() {
            longest = en;
        }
    }
    let avg = if lens.is_empty() {
        0.0
    } else {
        lens.iter().sum::<usize>() as f64 / lens.len() as f64
    };
    println!("== 词库统计：{} ==", args[0]);
    println!("词条数      : {}", rows.len());
    println!("唯一词(小写): {}", keys.len());
    println!("带中文释义  : {}", with_zh);
    println!("平均词长    : {:.2}", avg);
    println!("最长词      : {} ({} 字符)", longest, longest.len());
}

fn main() {
    let mut argv: Vec<String> = env::args().skip(1).collect();
    if argv.is_empty() || argv[0] == "-h" || argv[0] == "--help" {
        print!("{}", HELP);
        return;
    }
    let cmd = argv.remove(0);
    match cmd.as_str() {
        "parse" if !argv.is_empty() => cmd_parse(&argv),
        "sort" if !argv.is_empty() => cmd_sort(&argv),
        "check" if !argv.is_empty() => cmd_check(&argv),
        "bank" if !argv.is_empty() => cmd_bank(&argv),
        "url" if !argv.is_empty() => {
            let acc = argv.get(1).map(|s| s.as_str()).unwrap_or("us");
            println!("{}", voice_url(&argv[0], acc));
        }
        "version" => {
            println!("dictation-core 0.1.0");
            println!("算法来源: index.html parseWordsFromText / voiceUrl, MainActivity.java sortOcrText");
        }
        _ => {
            eprint!("{}", HELP);
            std::process::exit(1);
        }
    }
}
