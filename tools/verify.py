#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""三方一致性验证：以现有工程 JS / Java 逻辑为真值，校验 Rust / Go 实现是否逐行对齐。

用法: python3 tools/verify.py
前置: 先执行 tools/build.sh 生成两个二进制。
输出: 控制台表格 + tools/shared/verify_report.txt
"""
import json
import pathlib
import subprocess
import sys
import datetime

ROOT = pathlib.Path(__file__).resolve().parent
SHARED = ROOT / "shared"
FIX = SHARED / "fixtures"
RUST = ROOT / "rust/dictation-core/target/release/dictation-core"
GO = ROOT / "go/dictation-ops/dictation-ops"
# build.sh 会把二进制复制到 tools/ 根目录，优先使用交付副本
if (ROOT / "dictation-core").exists():
    RUST = ROOT / "dictation-core"
if (ROOT / "dictation-ops").exists():
    GO = ROOT / "dictation-ops"


def run(cmd):
    r = subprocess.run([str(c) for c in cmd], capture_output=True, text=True)
    if r.returncode != 0:
        raise RuntimeError("命令失败 %s: %s" % (cmd[0], (r.stderr or r.stdout).strip()[:200]))
    return r.stdout.strip()


def main():
    missing = [p for p in (RUST, GO) if not p.exists()]
    if missing:
        print("缺少二进制，请先运行 tools/build.sh：", ", ".join(str(p) for p in missing))
        return 2

    js = json.loads(run(["node", SHARED / "js_baseline.js"]))
    probes = js["probes"]

    rust_parse = json.loads(run([RUST, "parse", FIX / "words_sample.txt", "--json"]))
    rust_row = json.loads(run([RUST, "sort", FIX / "ocr_lines.txt", "--order", "row", "--json"]))
    rust_col = json.loads(run([RUST, "sort", FIX / "ocr_lines.txt", "--order", "col", "--json"]))
    rust_us = [run([RUST, "url", w, "us"]) for w in probes]
    rust_uk = [run([RUST, "url", w, "uk"]) for w in probes]
    go_us = [run([GO, "url", w, "us"]) for w in probes]
    go_uk = [run([GO, "url", w, "uk"]) for w in probes]

    checks = [
        ("词表解析 parseWordsFromText", "JS → Rust", js["parse"], rust_parse),
        ("OCR 按行排序 (容差 16px)", "Java → Rust", js["row"], rust_row),
        ("OCR 按列排序 (容差 24px)", "Java → Rust", js["col"], rust_col),
        ("美式真人音 URL (type=2)", "JS → Rust", js["urls"]["us"], rust_us),
        ("英式真人音 URL (type=1)", "JS → Rust", js["urls"]["uk"], rust_uk),
        ("美式真人音 URL (type=2)", "JS → Go", js["urls"]["us"], go_us),
        ("英式真人音 URL (type=1)", "JS → Go", js["urls"]["uk"], go_uk),
    ]

    lines = []
    lines.append("三方一致性验证 · %s" % datetime.datetime.now().strftime("%Y-%m-%d %H:%M:%S"))
    lines.append("基准: tools/shared/js_baseline.js（函数复制自 index.html / 规则移植自 MainActivity.java）")
    lines.append("")
    lines.append("%-30s %-12s %-7s %s" % ("校验项", "方向", "结果", "样本数"))
    lines.append("-" * 66)
    failed = 0
    for name, direction, expect, actual in checks:
        ok = expect == actual
        if not ok:
            failed += 1
        cnt = len(expect) if isinstance(expect, list) else 1
        lines.append("%-30s %-12s %-7s %d" % (name, direction, "PASS" if ok else "FAIL", cnt))
        if not ok:
            lines.append("    期望: %s" % json.dumps(expect, ensure_ascii=False)[:300])
            lines.append("    实际: %s" % json.dumps(actual, ensure_ascii=False)[:300])
    lines.append("-" * 66)
    lines.append("合计 %d 项，通过 %d，失败 %d" % (len(checks), len(checks) - failed, failed))

    # 附带工具可运行性
    extra = []
    try:
        extra.append("Rust check  : " + run([RUST, "check", FIX / "words_sample.txt", "--bank", SHARED / "words.tsv", "--json"])[:160])
        extra.append("Rust bank   : " + run([RUST, "bank", SHARED / "words.tsv"]).splitlines()[1])
        extra.append("Go prefetch : " + run([GO, "prefetch", SHARED / "words.json", "--limit", "2", "--accent", "both"]).replace("\n", " ")[:160])
    except Exception as e:
        extra.append("附加命令异常: %s" % e)
    lines.append("")
    lines.append("== 附加可运行性 ==")
    lines.extend(extra)

    text = "\n".join(lines) + "\n"
    print(text)
    (SHARED / "verify_report.txt").write_text(text, encoding="utf-8")
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main())
