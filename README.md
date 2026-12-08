# 单词听写 (Dictation Words)

离线安卓听写应用：**拍照识别手写单词 → 生成词表 → 系统 TTS 实时朗读听写**。

## 功能

- 📷 拍照或从相册选择手写单词照片，ML Kit 本地 OCR 识别英文单词（含中文释义自动配对）
- ✏️ 识别结果可手动校对编辑（每行一个：`单词 中文`，中文可省略）
- 🔊 调用系统 TTS 引擎实时朗读，无需预先生成音频
- ⚙️ 可设置朗读次数 / 书写间隔 / 语速 / 词序编号 / 中文提示
- ✅ 听写结束进入核对页，点击单词可重听；点「✓ 正确 / ✗ 错误」将单词归类存入「已听写ok」「错误」两档（localStorage 持久化，重启不丢）
- 📒 首页显示分类统计，支持「只听写错误词」专项复习和一键清空记录
- 🔧 修复 TTS 初始化回调早于页面加载导致状态卡住的问题

内置 32 个默认单词，开箱即用。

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
