package com.dictation.words;

import android.annotation.SuppressLint;
import android.app.Activity;
import android.graphics.Bitmap;
import android.graphics.BitmapFactory;
import android.media.AudioAttributes;
import android.media.MediaPlayer;
import android.os.Build;
import android.os.Bundle;
import android.speech.tts.TextToSpeech;
import android.speech.tts.UtteranceProgressListener;
import android.util.Base64;
import android.webkit.JavascriptInterface;
import android.webkit.PermissionRequest;
import android.webkit.WebChromeClient;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.Toast;

import com.google.mlkit.vision.common.InputImage;
import com.google.mlkit.vision.text.Text;
import com.google.mlkit.vision.text.TextRecognition;
import com.google.mlkit.vision.text.TextRecognizer;
import com.google.mlkit.vision.text.latin.TextRecognizerOptions;

import org.json.JSONObject;

import java.util.ArrayList;
import java.util.List;
import java.util.Locale;

public class MainActivity extends Activity {

    private WebView webView;
    private TextToSpeech tts;
    private TextRecognizer recognizer;
    private volatile boolean ttsReady = false;
    private MediaPlayer voicePlayer;

    @SuppressLint("SetJavaScriptEnabled")
    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);

        webView = new WebView(this);
        setContentView(webView);

        WebSettings s = webView.getSettings();
        s.setJavaScriptEnabled(true);
        s.setAllowFileAccess(true);
        s.setDomStorageEnabled(true);
        s.setMediaPlaybackRequiresUserGesture(false);

        webView.setWebViewClient(new WebViewClient() {
            @Override
            public void onPageFinished(WebView view, String url) {
                super.onPageFinished(view, url);
                // 页面 JS 就绪后回推一次状态，避免初始化回调早于页面加载而丢失
                js("window.__ttsReady && __ttsReady(" + ttsReady + ")");
            }
        });
        // 允许 WebView 内的相机实时预览（getUserMedia）
        webView.setWebChromeClient(new WebChromeClient() {
            @Override
            public void onPermissionRequest(final PermissionRequest request) {
                runOnUiThread(() -> request.grant(request.getResources()));
            }
        });
        webView.addJavascriptInterface(new Bridge(), "AndroidBridge");
        webView.loadUrl("file:///android_asset/index.html");

        recognizer = TextRecognition.getClient(TextRecognizerOptions.DEFAULT_OPTIONS);

        tts = new TextToSpeech(this, status -> {
            ttsReady = (status == TextToSpeech.SUCCESS);
            if (ttsReady) {
                tts.setLanguage(Locale.US);
                js("window.__ttsReady && __ttsReady(true)");
            } else {
                Toast.makeText(this, "未找到可用的系统 TTS 引擎", Toast.LENGTH_LONG).show();
                js("window.__ttsReady && __ttsReady(false)");
            }
        });

        tts.setOnUtteranceProgressListener(new UtteranceProgressListener() {
            @Override public void onStart(String utteranceId) {
                js("window.__ttsState && __ttsState('start','" + utteranceId + "')");
            }
            @Override public void onDone(String utteranceId) {
                js("window.__ttsState && __ttsState('done','" + utteranceId + "')");
            }
            @Override public void onError(String utteranceId) {
                js("window.__ttsState && __ttsState('error','" + utteranceId + "')");
            }
        });
    }

    private void js(final String script) {
        runOnUiThread(() -> webView.evaluateJavascript(script, null));
    }

    private void stopVoiceInternal() {
        if (voicePlayer != null) {
            final MediaPlayer p = voicePlayer;
            voicePlayer = null;
            try { p.stop(); } catch (Exception ignored) { }
            try { p.release(); } catch (Exception ignored) { }
        }
    }

    class Bridge {

        @JavascriptInterface
        public boolean isTtsReady() { return ttsReady; }

        @JavascriptInterface
        public void speak(String text, String utteranceId) {
            if (!ttsReady) return;
            tts.speak(text, TextToSpeech.QUEUE_ADD, null, utteranceId);
        }

        @JavascriptInterface
        public void vibrate(int ms) {
            try {
                android.os.Vibrator v = (android.os.Vibrator) getSystemService(VIBRATOR_SERVICE);
                if (v != null) v.vibrate(Math.max(5, Math.min(ms, 60)));
            } catch (Exception ignored) {}
        }

        @JavascriptInterface
        public void stopTts() {
            if (ttsReady) tts.stop();
        }

        /** 播放在线真人发音（词典音库），播放完成/失败回调 JS */
        @JavascriptInterface
        public void playVoice(final String url, final String utteranceId, final float rate) {
            final String safeId = utteranceId == null ? "" : utteranceId.replace("'", "");
            runOnUiThread(() -> {
                stopVoiceInternal();
                try {
                    final MediaPlayer mp = new MediaPlayer();
                    mp.setAudioAttributes(new AudioAttributes.Builder()
                            .setUsage(AudioAttributes.USAGE_MEDIA)
                            .setContentType(AudioAttributes.CONTENT_TYPE_SPEECH)
                            .build());
                    mp.setOnPreparedListener(p -> {
                        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.M && Math.abs(rate - 1f) > 0.01f) {
                            try {
                                float r = Math.max(0.5f, Math.min(1.5f, rate));
                                p.setPlaybackParams(p.getPlaybackParams().setSpeed(r));
                            } catch (Exception ignored) { }
                        }
                        p.start();
                    });
                    mp.setOnCompletionListener(p -> {
                        js("window.__voiceState && __voiceState('done','" + safeId + "')");
                        if (voicePlayer == p) voicePlayer = null;
                        try { p.release(); } catch (Exception ignored) { }
                    });
                    mp.setOnErrorListener((p, what, extra) -> {
                        js("window.__voiceState && __voiceState('error','" + safeId + "')");
                        if (voicePlayer == p) voicePlayer = null;
                        try { p.release(); } catch (Exception ignored) { }
                        return true;
                    });
                    mp.setDataSource(url);
                    mp.prepareAsync();
                    voicePlayer = mp;
                } catch (Exception e) {
                    js("window.__voiceState && __voiceState('error','" + safeId + "')");
                }
            });
        }

        @JavascriptInterface
        public void stopVoice() {
            runOnUiThread(MainActivity.this::stopVoiceInternal);
        }

        @JavascriptInterface
        public void setSpeechRate(float rate) {
            if (ttsReady) tts.setSpeechRate(rate);
        }

        @JavascriptInterface
        public void recognize(String base64) { recognize(base64, "row"); }

        /** order = "row" 按行排序（默认） / "col" 按列排序 */
        @JavascriptInterface
        public void recognize(String base64, final String order) {
            try {
                String pure = base64.contains(",") ? base64.substring(base64.indexOf(',') + 1) : base64;
                byte[] data = Base64.decode(pure, Base64.DEFAULT);

                BitmapFactory.Options bounds = new BitmapFactory.Options();
                bounds.inJustDecodeBounds = true;
                BitmapFactory.decodeByteArray(data, 0, data.length, bounds);
                int sample = 1;
                int maxDim = Math.max(bounds.outWidth, bounds.outHeight);
                while (maxDim / (sample * 2) >= 1600) sample *= 2;

                BitmapFactory.Options opts = new BitmapFactory.Options();
                opts.inSampleSize = sample;
                Bitmap bmp = BitmapFactory.decodeByteArray(data, 0, data.length, opts);
                if (bmp == null) {
                    sendOcr(null, "图片解码失败");
                    return;
                }
                InputImage image = InputImage.fromBitmap(bmp, 0);
                recognizer.process(image)
                        .addOnSuccessListener(visionText -> sendOcr(sortOcrText(visionText, order), null))
                        .addOnFailureListener(e -> sendOcr(null,
                                e.getMessage() == null ? "识别失败" : e.getMessage()));
            } catch (Exception e) {
                sendOcr(null, "识别异常: " + e.getMessage());
            }
        }
    }

    /** 按坐标把识别出的文本行排成「按行」或「按列」顺序，每行一个词条 */
    private String sortOcrText(Text visionText, String order) {
        final boolean byColumn = "col".equals(order);
        List<Text.Line> lines = new ArrayList<>();
        for (Text.TextBlock block : visionText.getTextBlocks()) {
            lines.addAll(block.getLines());
        }
        lines.sort((a, b) -> {
            android.graphics.Rect ra = a.getBoundingBox();
            android.graphics.Rect rb = b.getBoundingBox();
            if (ra == null || rb == null) return 0;
            if (byColumn) {
                int d = ra.left - rb.left;
                if (Math.abs(d) > 24) return d;   // 同一列容差 24px
                return ra.top - rb.top;
            }
            int d = ra.top - rb.top;
            if (Math.abs(d) > 16) return d;       // 同一行容差 16px
            return ra.left - rb.left;
        });
        StringBuilder sb = new StringBuilder();
        for (Text.Line line : lines) {
            String t = line.getText().trim();
            if (!t.isEmpty()) sb.append(t).append('\n');
        }
        return sb.toString();
    }

    private void sendOcr(String text, String error) {
        try {
            JSONObject o = new JSONObject();
            if (error != null) o.put("error", error);
            if (text != null) o.put("text", text);
            final String json = o.toString();
            js("window.__ocrResult && __ocrResult(" + JSONObject.quote(json) + ")");
        } catch (Exception ignored) { }
    }

    @Override
    public void onBackPressed() {
        if (webView != null && webView.canGoBack()) webView.goBack();
        else super.onBackPressed();
    }

    @Override
    protected void onDestroy() {
        stopVoiceInternal();
        if (tts != null) { tts.stop(); tts.shutdown(); }
        if (recognizer != null) recognizer.close();
        super.onDestroy();
    }
}
