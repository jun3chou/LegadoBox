package cn.legadobox.companion.reader;

import cn.legadobox.companion.reader.ReaderModels.AiConfig;
import java.io.BufferedReader;
import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.InputStreamReader;
import java.io.OutputStream;
import java.net.HttpURLConnection;
import java.net.URL;
import java.nio.charset.StandardCharsets;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.concurrent.atomic.AtomicReference;
import org.json.JSONArray;
import org.json.JSONObject;

public final class ReaderAiClient {
    private ReaderAiClient() {}

    public interface StreamCallback {
        void onDelta(String chunk);
        void onDone();
        void onError(String message);
    }

    public static final class ActiveStream {
        public final AtomicBoolean cancelled = new AtomicBoolean(false);
        public final AtomicReference<HttpURLConnection> connRef = new AtomicReference<>();

        public void cancel() {
            cancelled.set(true);
            HttpURLConnection c = connRef.getAndSet(null);
            if (c != null) {
                try {
                    c.disconnect();
                } catch (Throwable ignored) {
                }
            }
        }
    }

    public static String normalizeEndpoint(String rawBaseUrl) {
        String s = rawBaseUrl != null ? rawBaseUrl.trim() : "";
        while (s.endsWith("/")) {
            s = s.substring(0, s.length() - 1);
        }
        if (s.isEmpty()) return "";
        if (s.toLowerCase(java.util.Locale.US).endsWith("/chat/completions")) {
            return s;
        }
        try {
            URL u = new URL(s);
            String path = u.getPath();
            if (path == null || path.isEmpty() || "/".equals(path)) {
                return s + "/v1/chat/completions";
            }
            return s + "/chat/completions";
        } catch (Exception ignored) {
            return s + "/chat/completions";
        }
    }

    public static String extractDeltaContent(String jsonPayload) {
        if (jsonPayload == null || jsonPayload.trim().isEmpty()) return "";
        try {
            JSONObject obj = new JSONObject(jsonPayload);
            JSONArray choices = obj.optJSONArray("choices");
            if (choices == null || choices.length() == 0) return "";
            JSONObject first = choices.optJSONObject(0);
            if (first == null) return "";
            JSONObject delta = first.optJSONObject("delta");
            if (delta != null && delta.has("content") && !delta.isNull("content")) {
                return delta.optString("content", "");
            }
            JSONObject msg = first.optJSONObject("message");
            if (msg != null && msg.has("content") && !msg.isNull("content")) {
                return msg.optString("content", "");
            }
        } catch (Exception ignored) {
        }
        return "";
    }

    public static String extractErrorMessage(int statusCode, String body) {
        if (body != null && !body.trim().isEmpty()) {
            try {
                JSONObject obj = new JSONObject(body);
                JSONObject err = obj.optJSONObject("error");
                if (err != null) {
                    String msg = err.optString("message", "").trim();
                    if (!msg.isEmpty()) return msg;
                }
                String msg = obj.optString("message", "").trim();
                if (!msg.isEmpty()) return msg;
            } catch (Exception ignored) {
            }
        }
        switch (statusCode) {
            case 401:
                return "API Key 无效或已过期（401）";
            case 403:
                return "无访问权限，请检查 Key 或模型权限（403）";
            case 404:
                return "接口地址或模型不存在，请检查 Base URL 和模型名（404）";
            case 429:
                return "请求过于频繁或额度不足（429）";
            default:
                if (statusCode >= 500) return "AI 服务暂时不可用（HTTP " + statusCode + "）";
                return "请求失败（HTTP " + statusCode + "）";
        }
    }

    public static void streamChat(AiConfig cfg, JSONArray messages, ActiveStream handle, StreamCallback cb) {
        if (cfg == null || !cfg.isConfigured()) {
            cb.onError("请先配置 Base URL、API Key 和模型名");
            return;
        }
        String endpoint = normalizeEndpoint(cfg.baseUrl);
        if (endpoint.isEmpty() || (!endpoint.startsWith("http://") && !endpoint.startsWith("https://"))) {
            cb.onError("Base URL 格式不正确，请以 https:// 或 http:// 开头");
            return;
        }

        HttpURLConnection conn = null;
        try {
            JSONObject bodyObj = new JSONObject();
            bodyObj.put("model", cfg.model);
            bodyObj.put("messages", messages != null ? messages : new JSONArray());
            bodyObj.put("stream", true);
            byte[] payload = bodyObj.toString().getBytes(StandardCharsets.UTF_8);

            conn = (HttpURLConnection) new URL(endpoint).openConnection();
            handle.connRef.set(conn);
            if (handle.cancelled.get()) {
                cb.onDone();
                return;
            }
            conn.setRequestMethod("POST");
            conn.setConnectTimeout(10000);
            conn.setReadTimeout(60000);
            conn.setDoOutput(true);
            conn.setUseCaches(false);
            conn.setRequestProperty("Content-Type", "application/json; charset=utf-8");
            conn.setRequestProperty("Accept", "text/event-stream, application/json");
            conn.setRequestProperty("Authorization", "Bearer " + cfg.apiKey);

            try (OutputStream os = conn.getOutputStream()) {
                os.write(payload);
            }

            int code = conn.getResponseCode();
            if (handle.cancelled.get()) {
                cb.onDone();
                return;
            }
            if (code < 200 || code >= 300) {
                String errBody = readLimited(conn.getErrorStream(), 32 * 1024);
                cb.onError(extractErrorMessage(code, errBody));
                return;
            }

            String ct = conn.getContentType();
            boolean isSse = ct != null && ct.toLowerCase(java.util.Locale.US).contains("text/event-stream");
            if (!isSse) {
                String respBody = readLimited(conn.getInputStream(), 512 * 1024);
                String trimmed = respBody != null ? respBody.trim() : "";
                if (trimmed.startsWith("{")) {
                    String content = extractDeltaContent(trimmed);
                    if (!content.isEmpty()) cb.onDelta(content);
                    cb.onDone();
                    return;
                }
            }

            StringBuilder pending = new StringBuilder();
            long lastEmit = System.currentTimeMillis();
            try (BufferedReader reader = new BufferedReader(new InputStreamReader(conn.getInputStream(), StandardCharsets.UTF_8))) {
                String line;
                while ((line = reader.readLine()) != null) {
                    if (handle.cancelled.get()) break;
                    String trimmed = line.trim();
                    if (!trimmed.startsWith("data:")) continue;
                    String data = trimmed.substring(5).trim();
                    if (data.isEmpty()) continue;
                    if ("[DONE]".equals(data)) break;
                    String chunk = extractDeltaContent(data);
                    if (chunk.isEmpty()) continue;
                    pending.append(chunk);
                    long now = System.currentTimeMillis();
                    if (pending.length() >= 16 || now - lastEmit >= 45L) {
                        cb.onDelta(pending.toString());
                        pending.setLength(0);
                        lastEmit = now;
                    }
                }
            }
            if (pending.length() > 0 && !handle.cancelled.get()) {
                cb.onDelta(pending.toString());
            }
            cb.onDone();
        } catch (Throwable t) {
            if (handle.cancelled.get()) {
                cb.onDone();
                return;
            }
            String msg = t.getMessage();
            if (msg == null || msg.trim().isEmpty()) {
                msg = "网络连接失败，请稍后重试";
            }
            cb.onError("请求失败：" + msg);
        } finally {
            handle.connRef.compareAndSet(conn, null);
            if (conn != null) {
                try {
                    conn.disconnect();
                } catch (Throwable ignored) {
                }
            }
        }
    }

    private static String readLimited(InputStream in, int maxBytes) throws IOException {
        if (in == null) return "";
        try (InputStream is = in; ByteArrayOutputStream bos = new ByteArrayOutputStream()) {
            byte[] buf = new byte[4096];
            int total = 0;
            int n;
            while ((n = is.read(buf)) != -1) {
                total += n;
                if (total > maxBytes) break;
                bos.write(buf, 0, n);
            }
            return new String(bos.toByteArray(), StandardCharsets.UTF_8);
        }
    }
}
