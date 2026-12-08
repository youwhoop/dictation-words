# 单词听写 (Dictation Words)

安卓听写应用：**拍照识别手写单词 → 生成词表 → 在线真人发音库朗读听写**，支持**美式/英式**口音。

## 功能

**三栏导航（取词 / 记录 / 我的）**，界面参照主流 AI 听写应用设计。

- 🏠 **取词页**：连续打卡 / 今日学习 / 正确率统计，快捷输入听写，四大入口（任务广场、拍照取词、教材选词、英语考级）
- 📷 **拍照取词**：全屏相机取景（识别单词 / 识别物体、九宫格对准框），可选**按行排序 / 按列排序**；ML Kit 本地 OCR 识别英文单词，相册导入与系统相机降级，识别后可手动校对
- 📖 **教材选词**：顶部学段 tab（小学 / 初中 / 高中）、更换教材、左侧年级 + 右侧深蓝封面单元卡片（进度角标、unit 标识），点击进入选词页
- 🎓 **英语考级**：四级 / 六级 / KET / PET，按字母分组的封面卡片，点击进入选词页
- 📝 **词表选词页**：从广场 / 教材 / 考级 / 我的词汇进入，可勾选单词、全部取消 / 反选、释义开关、查看音标与释义、点喇叭真人发音、复制词表、按选中词开始听写，并显示挑战者角标
- 📋 **任务广场**：单词宫格卡片（闭卷/开卷标签、词数角标、发布者信息）、关键词搜索，7 个精选任务
- 🔊 **在线真人发音库**（词典真人语音），任意单词实时发音；支持 **🇺🇸美式 / 🇬🇧英式**，每次听写前选择、听写中可随时切换
- 🌐 断网或取音失败时自动回退系统 TTS 合成音，流程不中断
- ⚙️ **听写设置**：自动播放 / 朗读一次 / 乱序听写 / 开卷听写（显示单词）/ 显示提示（首字母+空格）/ 朗读中文听写 / 美式发音 / 键盘震动，另可设朗读次数、书写间隔、语速、词序编号
- ✅ 听写结束进入核对页，点单词重听、✓/✗ 归类存入「已听写ok」「错误」、☆ 收藏（localStorage 持久化，重启不丢），支持「只听写本次错误词」复习
- 🏛️ **记忆宫殿（Method of Loci）**：选一座宫殿（我的家 / 我的教室 / 上学路线）→ 词表按顺序放进空间位置 → 自动生成荒诞联想句（可点击编辑）→ 全屏「走宫殿」按路线记忆 → 直接进入听写；核对页可把本次错词单独做成宫殿复习
- 📊 **记录页**：累计正确 / 错题 / 收藏统计，任务进度、最近听写、按任务名或单词搜索
- 👤 **我的页**：我的任务单、我的词汇（搜索、随机复习、新建任务、空状态刷新）、听写设置、系统设置
- 🛠️ **系统设置**：跟随系统 / 浅色 / 深色三种主题、手写字体开关、任务封面批改图开关
- 🏆 **24小时排行榜**：奖牌名次、头像、公开任务数，并插入本机今日学习数据

内置约 970 个示例词（含中文释义），词库为示例数据，非教材原版词表。

> 真人发音需联网（首次播放某词时拉取音频）；词库、OCR、答题记录均本地可用。

## 技术栈

| 组件 | 说明 |
|---|---|
| UI | WebView 单页应用（`app/src/main/assets/index.html`） |
| OCR | Google ML Kit Text Recognition（本地离线，Latin） |
| 发音 | 在线真人语音库（`dictvoice` 词典真人音）+ 原生 `MediaPlayer` 播放；失败回退系统 `TextToSpeech` |
| 触感 | 原生 `Vibrator`，键盘震动开关控制 |
| 构建 | AGP 8.4.2 / Gradle 8.7 / compileSdk 34 / minSdk 21 |

## 构建

1. 准备环境：JDK 17+、Android SDK（platforms;android-34、build-tools;34.0.0）
2. `local.properties` 写入 `sdk.dir=/path/to/android-sdk`
3. 签名：把 `release.keystore` 放到项目根目录，并创建 `keystore.properties`：

   ```properties
   storeFile=release.keystore
   storePassword=你的密码
   keyAlias=dictation
   keyPassword=你的密码
   ```

   > ⚠️ `release.keystore` 与 `keystore.properties` 均被 .gitignore 排除，不会进仓库。
   > **后续更新 APK 必须使用同一证书签名**，否则用户无法覆盖安装。请务必备份密钥库。

4. 执行构建：

   ```bash
   gradle assembleRelease
   # 产物：app/build/outputs/apk/release/app-release.apk
   ```

5. 图标重新生成（可选）：`python3 tools/gen_icon.py`

## 项目结构

```
app/src/main/
├── AndroidManifest.xml
├── java/com/dictation/words/MainActivity.java   # WebView + ML Kit OCR + MediaPlayer 真人音 + TTS 兜底
├── assets/index.html                            # 应用界面、听写逻辑、记忆宫殿、设置与排行榜
└── res/                                         # 图标与应用名
tools/                                           # 配套工具链（不参与 APK 构建）
├── rust/dictation-core/                         # Rust 核心算法 CLI
├── go/dictation-ops/                            # Go 运维 CLI
├── shared/                                      # 共享词库、基准脚本、验证报告
├── build.sh / verify.py                         # 一键编译 / 三方一致性验证
└── gen_icon.py                                  # 图标生成
```

## 配套工具链（Rust + Go，不改动 APK）

实测评估：APK 体积 85% 来自 ML Kit OCR 模型与原生库，与语言无关；业务逻辑仅耗时 0.003～0.8 ms；
现有 clean 全量构建 10 秒。用 Rust/Go 重写原生层会让 APK 变大 25%～114%、构建退化到分钟级，
因此**不重写 APK**，改为提供配套工具链，算法逐行对齐 App 内实现。

```bash
./tools/build.sh          # 编译 Rust + Go 两个二进制
python3 tools/verify.py   # 三方一致性验证，输出 tools/shared/verify_report.txt
```

**Rust · `tools/dictation-core`**（零第三方依赖，release 351 KB，编译 3.4 秒）

| 命令 | 说明 |
|---|---|
| `dictation-core parse <file> --json` | 词表解析，对齐 `index.html` 的 `parseWordsFromText`（正则取词、弯引号归一、小写去重、中文释义） |
| `dictation-core sort <file> --order row\|col --json` | OCR 行重排，对齐 `MainActivity.sortOcrText`（行容差 16px / 列容差 24px） |
| `dictation-core check <file> --bank words.tsv` | 词表体检：重复词、缺释义、无英文行、词库命中率 |
| `dictation-core bank <words.tsv>` | 内置词库统计（970 词） |
| `dictation-core url <word> us\|uk` | 真人音地址，对齐 `voiceUrl` |

同时导出 `dc_parse_words_json` / `dc_voice_url` C ABI，若日后要「只下沉 Rust」成 `.so` 可直接复用，无需重写算法。

**Go · `tools/dictation-ops`**（仅标准库，静态二进制）

| 命令 | 说明 |
|---|---|
| `dictation-ops url <word> us\|uk` | 输出有道真人音地址（`type=1` 英式 / `type=2` 美式） |
| `dictation-ops prefetch <words.json> --accent both` | **默认仅演算不下载**；加 `--fetch` 才并发预取并生成 `manifest.json` |
| `dictation-ops check <apk> --json` | 发布体检：签名 SHA-256 与历史证书一致性、包名/版本、权限、assets 完整性、明文 Token/口令扫描、git 忽略项；有失败项退出码为 1 |

`prefetch` 产物只用于弱网预热与排查，**不打进 APK**；App 内发音始终实时请求在线真人音，保持「音频实时转」。

`tools/shared/words.json` 由 `index.html` 的 `ALLWORDS` 导出，`js_baseline.js` 内的函数体逐字复制自
`index.html` 与 `MainActivity.java` 的排序规则，作为三方一致性验证的真值。当前验证 **7/7 通过**，
发布体检 **7 项全 PASS**。
