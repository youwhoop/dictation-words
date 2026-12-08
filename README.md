# 单词听写 (Dictation Words)

离线安卓听写应用：**拍照识别手写单词 → 生成词表 → 系统 TTS 实时朗读听写**。

## 功能

**三栏导航（取词 / 记录 / 我的）**，界面参照主流 AI 听写应用设计。

- 🏠 **取词页**：连续打卡 / 今日学习 / 正确率统计，快捷输入听写，四大入口（任务广场、拍照取词、教材选词、英语考级）
- 📷 拍照或从相册选择手写单词照片，ML Kit 本地 OCR 识别英文单词（含中文释义自动配对），识别结果可手动校对
- 📖 **教材选词**：小学（人教版PEP）/ 初中（Go for it）/ 高中，按年级 → 单元分组，带进度
- 🎓 **英语考级**：四级 / 六级 / KET / PET，按字母分组，带进度
- 📋 **任务广场**：预置精选任务卡片，点击即听写
- 🔊 调用系统 TTS 引擎实时朗读，无需预先生成音频
- ⚙️ 可设置朗读次数 / 书写间隔 / 语速 / 词序编号 / 中文提示
- ✅ 听写结束进入核对页，点单词重听、✓/✗ 归类存入「已听写ok」「错误」、☆ 收藏（localStorage 持久化，重启不丢），支持「只听写本次错误词」复习
- 📊 **记录页**：累计正确 / 错题 / 收藏统计，任务进度、最近听写、按任务名或单词搜索
- 👤 **我的页**：我的任务单、我的词汇（三档分类列表）、听写设置、系统设置

内置约 970 个示例词（含中文释义），离线可用；词库为示例数据，非教材原版词表。

## 技术栈

| 组件 | 说明 |
|---|---|
| UI | WebView 单页应用（`app/src/main/assets/index.html`） |
| OCR | Google ML Kit Text Recognition（本地离线，Latin） |
| TTS | Android `TextToSpeech` 系统引擎，通过 `@JavascriptInterface` 桥接 |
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
├── java/com/dictation/words/MainActivity.java   # WebView + ML Kit + TTS 桥接
├── assets/index.html                            # 应用界面与听写逻辑
└── res/                                         # 图标与应用名
```
