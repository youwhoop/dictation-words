// dictation-ops —— 单词听写配套运维工具（Go 标准库，零第三方依赖）
//
// 复用现有工程代码：
//   * voiceURL ← app/src/main/assets/index.html 的 voiceUrl（有道词典真人音，type=1 英式 / 2 美式）
//   * 分享词库 ← tools/shared/words.json（由 index.html 的 ALLWORDS 导出）
//
// 能力：
//   url       输出单个词的美/英发音地址（可与 JS / Rust 交叉验证）
//   prefetch  批量预取真人音到本地缓存（默认只演算不下载，需显式 --fetch；产物不进 APK）
//   check     发布前体检：APK 签名指纹、版本、权限、assets 完整性、源码敏感信息、git 忽略项
package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// ---------- 与 JS 对齐的 URL 规则 ----------

// encodeURIComponent 对齐 JS：不编码 A-Za-z0-9 - _ . ! ~ * ' ( )
func encodeURIComponent(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
			strings.ContainsRune("-_.!~*'()", rune(c)) {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func voiceURL(en, acc string) string {
	t := "2"
	if acc == "uk" {
		t = "1"
	}
	return "https://dict.youdao.com/dictvoice?audio=" + encodeURIComponent(en) + "&type=" + t
}

// ---------- 共享词库 ----------

type Word struct {
	En string `json:"en"`
	Zh string `json:"zh"`
}

func loadWords(path string) ([]Word, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if strings.HasSuffix(path, ".json") {
		var ws []Word
		err = json.Unmarshal(data, &ws)
		return ws, err
	}
	var ws []Word
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		p := strings.SplitN(line, "\t", 2)
		zh := ""
		if len(p) == 2 {
			zh = p[1]
		}
		ws = append(ws, Word{En: p[0], Zh: zh})
	}
	return ws, nil
}

// ---------- 参数 ----------

func flag(args []string, name string) bool {
	for _, a := range args {
		if a == name || strings.HasPrefix(a, name+"=") {
			return true
		}
	}
	return false
}

func value(args []string, name, def string) string {
	for i, a := range args {
		if a == name && i+1 < len(args) {
			return args[i+1]
		}
		if strings.HasPrefix(a, name+"=") {
			return strings.TrimPrefix(a, name+"=")
		}
	}
	return def
}

func intVal(args []string, name string, def int) int {
	v := value(args, name, "")
	if v == "" {
		return def
	}
	n := 0
	fmt.Sscanf(v, "%d", &n)
	if n <= 0 {
		return def
	}
	return n
}

// projectRoot 从可执行文件位置向上找含 app/build.gradle 的目录，使工具在任意 CWD 下都可用。
func projectRoot() string {
	d := "."
	if exe, err := os.Executable(); err == nil {
		d = filepath.Dir(exe)
	}
	for i := 0; i < 6; i++ {
		if _, err := os.Stat(filepath.Join(d, "app", "build.gradle")); err == nil {
			if p, e := filepath.Abs(d); e == nil {
				return p
			}
			return d
		}
		next := filepath.Dir(d)
		if next == d {
			break
		}
		d = next
	}
	if p, e := os.Getwd(); e == nil {
		return p
	}
	return "."
}

// ---------- url ----------

func cmdURL(args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "用法: dictation-ops url <word> [us|uk]")
		os.Exit(1)
	}
	acc := "us"
	if len(args) > 1 {
		acc = args[1]
	}
	fmt.Println(voiceURL(args[0], acc))
}

// ---------- prefetch ----------

type Item struct {
	Word   string `json:"word"`
	URL    string `json:"url"`
	Accent string `json:"accent"`
	Status int    `json:"status"`
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256,omitempty"`
	Cached bool   `json:"cached"`
	Error  string `json:"error,omitempty"`
}

type Manifest struct {
	GeneratedAt string `json:"generatedAt"`
	Accent      string `json:"accent"`
	Fetch       bool   `json:"fetch"`
	Dir         string `json:"dir"`
	Count       int    `json:"count"`
	Items       []Item `json:"items"`
}

func cmdPrefetch(args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "用法: dictation-ops prefetch <words.json|words.tsv> [--accent us|uk|both] [--fetch] [--out dir] [--limit N] [--concurrency N]")
		os.Exit(1)
	}
	ws, err := loadWords(args[0])
	if err != nil {
		fmt.Fprintln(os.Stderr, "读取词库失败:", err)
		os.Exit(2)
	}
	limit := intVal(args, "--limit", 0)
	if limit > 0 && len(ws) > limit {
		ws = ws[:limit]
	}
	acc := value(args, "--accent", "us")
	out := value(args, "--out", filepath.Join(projectRoot(), "tools", "shared", "voice-cache"))
	out, _ = filepath.Abs(out)
	doFetch := flag(args, "--fetch")
	conc := intVal(args, "--concurrency", 8)
	timeout := time.Duration(intVal(args, "--timeout", 12)) * time.Second

	accents := []string{acc}
	if acc == "both" {
		accents = []string{"us", "uk"}
	}
	type job struct {
		w Word
		a string
	}
	jobs := make([]job, 0, len(ws)*len(accents))
	for _, w := range ws {
		for _, a := range accents {
			jobs = append(jobs, job{w, a})
		}
	}

	if !doFetch {
		// 默认只演算，不产生任何音频文件（贴合「音频实时转、不预生成 MP3」）
		m := Manifest{GeneratedAt: time.Now().Format(time.RFC3339), Accent: acc, Fetch: false, Dir: out, Count: len(jobs)}
		for _, j := range jobs {
			m.Items = append(m.Items, Item{Word: j.w.En, Accent: j.a, URL: voiceURL(j.w.En, j.a)})
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		_ = enc.Encode(m)
		fmt.Fprintf(os.Stderr, "演练模式：演算 %d 条真人音地址，未下载、未写文件。加 --fetch 才会实际预取。\n", len(jobs))
		return
	}

	if err := os.MkdirAll(out, 0755); err != nil {
		fmt.Fprintln(os.Stderr, "创建缓存目录失败:", err)
		os.Exit(2)
	}
	client := &http.Client{Timeout: timeout}
	sem := make(chan struct{}, conc)
	var mu sync.Mutex
	items := make([]Item, len(jobs))
	var wg sync.WaitGroup
	for i, j := range jobs {
		wg.Add(1)
		go func(i int, j job) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			u := voiceURL(j.w.En, j.a)
			path := filepath.Join(out, j.a+"_"+j.w.En+".mp3")
			it := Item{Word: j.w.En, Accent: j.a, URL: u}
			if st, err := os.Stat(path); err == nil && st.Size() > 0 {
				it.Cached = true
				it.Bytes = st.Size()
				it.Status = 200
				mu.Lock()
				items[i] = it
				mu.Unlock()
				return
			}
			resp, err := client.Get(u)
			if err != nil {
				it.Error = err.Error()
			} else {
				func() {
					defer resp.Body.Close()
					it.Status = resp.StatusCode
					if resp.StatusCode == 200 {
						data, _ := io.ReadAll(resp.Body)
						if len(data) > 0 {
							_ = os.WriteFile(path, data, 0644)
							it.Bytes = int64(len(data))
							sum := sha256.Sum256(data)
							it.SHA256 = hex.EncodeToString(sum[:])
						}
					}
				}()
			}
			mu.Lock()
			items[i] = it
			mu.Unlock()
		}(i, j)
	}
	wg.Wait()

	m := Manifest{GeneratedAt: time.Now().Format(time.RFC3339), Accent: acc, Fetch: true, Dir: out, Count: len(items), Items: items}
	mp := filepath.Join(out, "manifest.json")
	b, _ := json.MarshalIndent(m, "", "  ")
	_ = os.WriteFile(mp, b, 0644)
	ok, cached, failed := 0, 0, 0
	for _, it := range items {
		if it.Status == 200 && it.Bytes > 0 {
			ok++
			if it.Cached {
				cached++
			}
		} else {
			failed++
		}
	}
	fmt.Printf("预取完成：成功 %d（缓存命中 %d），失败 %d，清单 %s\n", ok, cached, failed, mp)
}

// ---------- check：发布前体检 ----------

type Check struct {
	Item   string `json:"item"`
	Status string `json:"status"` // PASS / WARN / FAIL
	Value  string `json:"value"`
}

type Report struct {
	APK        string  `json:"apk"`
	Time       string  `json:"time"`
	Checks     []Check `json:"checks"`
	Pass       int     `json:"pass"`
	Warn       int     `json:"warn"`
	Fail       int     `json:"fail"`
	Conclusion string  `json:"conclusion"`
}

func (r *Report) add(item, status, val string) {
	r.Checks = append(r.Checks, Check{item, status, val})
	switch status {
	case "PASS":
		r.Pass++
	case "WARN":
		r.Warn++
	default:
		r.Fail++
	}
}

func run(name string, args ...string) (string, error) {
	c := exec.Command(name, args...)
	b, err := c.CombinedOutput()
	return string(b), err
}

func findAAPT2(source string) string {
	sdk := ""
	if b, err := os.ReadFile(filepath.Join(source, "local.properties")); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(l, "sdk.dir=") {
				sdk = strings.TrimSpace(strings.TrimPrefix(l, "sdk.dir="))
			}
		}
	}
	if sdk == "" {
		sdk = os.Getenv("ANDROID_HOME")
	}
	if sdk == "" {
		return ""
	}
	bt := filepath.Join(sdk, "build-tools")
	ds, _ := os.ReadDir(bt)
	vers := []string{}
	for _, d := range ds {
		if d.IsDir() {
			vers = append(vers, d.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(vers)))
	for _, v := range vers {
		p := filepath.Join(bt, v, "aapt2")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

var reSHA = regexp.MustCompile(`SHA256:\s*([0-9A-Fa-f:]+)`)
var rePkg = regexp.MustCompile(`package:\s+name='([^']+)'\s+versionCode='([^']+)'\s+versionName='([^']+)'`)
var rePerm = regexp.MustCompile(`uses-permission:\s+name='([^']+)'`)
var reToken = regexp.MustCompile(`ghp_[A-Za-z0-9]{36}|github_pat_[A-Za-z0-9_]{40,}|sk-[A-Za-z0-9]{32,}|AKID[A-Za-z0-9]{20,}`)
var rePlainPwd = regexp.MustCompile(`(?i)(store|key)Password\s*=\s*([^\s#]+)`)

// isPlainPassword 过滤文档占位符，只把疑似真实口令的值判为命中。
func isPlainPassword(v string) bool {
	if strings.Contains(v, "${") || strings.Contains(v, "<") || strings.Contains(v, ">") {
		return false
	}
	for _, r := range v {
		if r > 127 { // 中文占位符，如「你的密码」
			return false
		}
	}
	low := strings.ToLower(v)
	for _, p := range []string{"your", "xxx", "changeme", "placeholder", "example", "hidden", "****", "todo", "sample"} {
		if strings.Contains(low, p) {
			return false
		}
	}
	return len(v) >= 4
}

func cmdCheck(args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "用法: dictation-ops check <apk> [--source <工程目录>] [--baseline <SHA256指纹>] [--json]")
		os.Exit(1)
	}
	apk, _ := filepath.Abs(args[0])
	source := value(args, "--source", projectRoot())
	source, _ = filepath.Abs(source)
	baseline := value(args, "--baseline", "24:A7:FA:43") // 仅比对指纹前缀
	r := Report{APK: apk, Time: time.Now().Format(time.RFC3339)}

	if st, err := os.Stat(apk); err != nil || st.Size() == 0 {
		r.add("APK 文件", "FAIL", "不存在或为空")
	} else {
		r.add("APK 文件", "PASS", fmt.Sprintf("%.2f MB", float64(st.Size())/1024/1024))
	}

	// 1) 签名指纹 + 与历史版本一致性
	out, err := run("keytool", "-printcert", "-jarfile", apk)
	if err != nil {
		r.add("签名证书", "FAIL", "keytool 执行失败: "+strings.TrimSpace(out))
	} else if m := reSHA.FindStringSubmatch(out); m != nil {
		fp := strings.ToUpper(strings.TrimSpace(m[1]))
		short := fp
		if len(short) > 12 {
			short = short[:12]
		}
		st := "PASS"
		note := "与历史版本一致（可覆盖安装）"
		if !strings.HasPrefix(fp, strings.ToUpper(baseline)) {
			st = "FAIL"
			note = "签名与基线不一致，禁止覆盖安装"
		}
		r.add("签名 SHA-256", st, short+"… "+note)
	} else {
		r.add("签名证书", "FAIL", "未解析到 SHA256 指纹")
	}

	// 2) aapt2 badging：包名 / 版本 / 权限
	aapt := findAAPT2(source)
	if aapt == "" {
		r.add("aapt2", "WARN", "未定位到 build-tools，跳过版本与权限检查")
	} else if bad, err := run(aapt, "dump", "badging", apk); err != nil {
		r.add("aapt2 badging", "FAIL", strings.TrimSpace(bad))
	} else {
		if m := rePkg.FindStringSubmatch(bad); m != nil {
			st := "PASS"
			if m[1] != "com.dictation.words" {
				st = "FAIL"
			}
			r.add("包名/版本", st, fmt.Sprintf("%s  versionCode=%s  versionName=%s", m[1], m[2], m[3]))
		} else {
			r.add("包名/版本", "FAIL", "未解析到 package 信息")
		}
		perms := rePerm.FindAllStringSubmatch(bad, -1)
		ps := []string{}
		for _, p := range perms {
			ps = append(ps, strings.ReplaceAll(p[1], "android.permission.", ""))
		}
		need := []string{"INTERNET", "CAMERA", "VIBRATE"}
		missing := []string{}
		for _, n := range need {
			found := false
			for _, p := range ps {
				if p == n {
					found = true
				}
			}
			if !found {
				missing = append(missing, n)
			}
		}
		if len(missing) > 0 {
			r.add("权限", "FAIL", "缺少 "+strings.Join(missing, ", "))
		} else {
			r.add("权限", "PASS", strings.Join(ps, ", "))
		}
	}

	// 3) assets 完整性
	asset := filepath.Join(source, "app/src/main/assets/index.html")
	if b, err := os.ReadFile(asset); err != nil {
		r.add("assets/index.html", "FAIL", "源码缺失")
	} else {
		marks := []string{"parseWordsFromText", "voiceUrl", "viewCamera", "viewWordList", "__ocrResult"}
		miss := []string{}
		for _, m := range marks {
			if !strings.Contains(string(b), m) {
				miss = append(miss, m)
			}
		}
		if len(miss) > 0 {
			r.add("assets/index.html", "FAIL", "缺少关键标记 "+strings.Join(miss, ","))
		} else {
			r.add("assets/index.html", "PASS", fmt.Sprintf("%d 字节，关键模块齐全", len(b)))
		}
	}

	// 4) 源码敏感信息扫描
	skipDir := map[string]bool{".git": true, "build": true, "target": true, ".gradle": true, "voice-cache": true}
	skipExt := map[string]bool{".apk": true, ".keystore": true, ".so": true, ".png": true, ".jpg": true, ".mp3": true, ".class": true, ".dex": true}
	// 体检对象是「会进仓库/发布物的内容」：git 已忽略的本机私密文件不参与判定，
	// 但一旦被误提交（不再被忽略），就会重新进入扫描并判 FAIL。
	ignored := map[string]bool{}
	if ig, e := run("git", "-C", source, "ls-files", "--others", "--ignored", "--exclude-standard"); e == nil {
		for _, l := range strings.Split(ig, "\n") {
			l = strings.TrimSpace(l)
			if l != "" {
				ignored[filepath.ToSlash(l)] = true
			}
		}
	}
	hits := []string{}
	_ = filepath.Walk(source, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			if info != nil && info.IsDir() && skipDir[info.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if rel, e := filepath.Rel(source, p); e == nil && ignored[filepath.ToSlash(rel)] {
			return nil
		}
		if skipExt[strings.ToLower(filepath.Ext(p))] || info.Size() > 2<<20 {
			return nil
		}
		f, e := os.Open(p)
		if e != nil {
			return nil
		}
		defer f.Close()
		sc := bufio.NewScanner(f)
		n := 0
		for sc.Scan() {
			n++
			line := sc.Text()
			if reToken.MatchString(line) {
				hits = append(hits, fmt.Sprintf("%s:%d Token/密钥", p, n))
			}
			if m := rePlainPwd.FindStringSubmatch(line); m != nil && isPlainPassword(m[2]) {
				hits = append(hits, fmt.Sprintf("%s:%d 明文口令", p, n))
			}
		}
		return nil
	})
	if len(hits) > 0 {
		r.add("敏感信息扫描", "FAIL", strings.Join(hits[:min(3, len(hits))], "; "))
	} else {
		r.add("敏感信息扫描", "PASS", "未发现明文 Token / 口令")
	}

	// 5) 本机私密文件不应被 git 跟踪
	tracked, _ := run("git", "-C", source, "ls-files")
	leaked := []string{}
	for _, f := range []string{"release.keystore", "keystore.properties", "local.properties"} {
		if strings.Contains(tracked, f) {
			leaked = append(leaked, f)
		}
	}
	if len(leaked) > 0 {
		r.add("git 忽略项", "FAIL", "被跟踪: "+strings.Join(leaked, ", "))
	} else {
		r.add("git 忽略项", "PASS", "密钥库/本机配置均未入 Git")
	}

	if r.Fail > 0 {
		r.Conclusion = "不通过：存在 " + fmt.Sprint(r.Fail) + " 项失败，禁止发布"
	} else if r.Warn > 0 {
		r.Conclusion = "通过（有 " + fmt.Sprint(r.Warn) + " 项提示）"
	} else {
		r.Conclusion = "全部通过，可发布/覆盖安装"
	}

	if flag(args, "--json") {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		_ = enc.Encode(r)
	} else {
		fmt.Println("== APK 发布体检 ==")
		fmt.Println("文件:", apk)
		for _, c := range r.Checks {
			fmt.Printf("  [%-4s] %-16s %s\n", c.Status, c.Item, c.Value)
		}
		fmt.Printf("结论: %s  (PASS %d / WARN %d / FAIL %d)\n", r.Conclusion, r.Pass, r.Warn, r.Fail)
	}
	if r.Fail > 0 {
		os.Exit(1)
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

const HELP = `dictation-ops 0.1.0 —— 单词听写配套运维工具（Go，标准库）

用法:
  dictation-ops url <word> [us|uk]              输出真人音地址
  dictation-ops prefetch <words.json|words.tsv> [选项]
        --accent us|uk|both   口音（默认 us）
        --fetch               实际下载（缺省仅演算，不生成音频）
        --out <dir>           缓存目录（默认 工程/tools/shared/voice-cache）
        --limit N             只处理前 N 个词
        --concurrency N       并发数（默认 8）
        --timeout N           单请求超时秒（默认 12）
  dictation-ops check <apk> [选项]
        --source <dir>        工程目录（默认自动定位工程根）
        --baseline <指纹>     期望的签名 SHA-256 前缀
        --json                JSON 报告
  dictation-ops version

注意: prefetch 产物仅用于弱网预热/排查，不会打进 APK；App 内发音始终实时请求在线真人音。
`

func main() {
	args := os.Args[1:]
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		fmt.Print(HELP)
		return
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "url":
		cmdURL(rest)
	case "prefetch":
		cmdPrefetch(rest)
	case "check":
		cmdCheck(rest)
	case "version":
		fmt.Println("dictation-ops 0.1.0")
		fmt.Println("复用: index.html voiceUrl / ALLWORDS -> shared/words.json")
	default:
		fmt.Fprint(os.Stderr, HELP)
		os.Exit(1)
	}
}
