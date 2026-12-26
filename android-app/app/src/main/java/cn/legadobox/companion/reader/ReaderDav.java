package cn.legadobox.companion.reader;

import java.io.*;
import java.nio.charset.StandardCharsets;
import java.util.UUID;
import java.util.concurrent.TimeUnit;
import okhttp3.*;
import org.json.JSONObject;

/** Only the three native documents under the configured sync root are writable. */
final class ReaderDav {
    static final String LIBRARY = "library_v1.json", NOTES = "annotations_v1.json", TIME = "reading_stats_v1.json";
    private static final int LIMIT = 8 << 20;
    private static final Call.Factory HTTP = new OkHttpClient.Builder()
                                                     .followRedirects(false)
                                                     .followSslRedirects(false)
                                                     .retryOnConnectionFailure(false)
                                                     .callTimeout(12, TimeUnit.SECONDS)
                                                     .build();
    private final HttpUrl root;
    private final String auth;
    private final Call.Factory transport;

    ReaderDav(JSONObject cfg) throws Exception {
        this(cfg, HTTP);
    }

    ReaderDav(JSONObject cfg, Call.Factory transport) throws Exception {
        this.transport = transport;
        HttpUrl url = HttpUrl.get(cfg.getString("url").trim());
        if (!url.isHttps() || !url.username().isEmpty() || !url.password().isEmpty() || url.query() != null
                || url.fragment() != null)
            throw new IOException("同步地址无效");
        root = url.newBuilder().addPathSegments("kindle-legado/legado/").build();
        String user = cfg.optString("user").trim();
        auth = user.isEmpty() ? "" : Credentials.basic(user, cfg.optString("password"), StandardCharsets.UTF_8);
    }

    // Only fixed messages or numeric status codes may reach UI/logcat. Never echo
    // exception text from the network, a JSON parser or the user's filesystem.
    static final class HttpFailure extends IOException {
        final int code;

        HttpFailure(String action, int code) {
            super(action);
            this.code = code;
        }

        String reason() {
            String hint;
            switch (code) {
                case 401: hint = "请核对账号或授权码"; break;
                case 403: hint = "访问被拒绝"; break;
                case 404: hint = "找不到云端文件"; break;
                case 423: hint = "文件已锁定"; break;
                case 429: hint = "请求过于频繁，请稍后重试"; break;
                case 507: hint = "云端空间不足"; break;
                default: hint = code >= 300 && code < 400 ? "请核对跳转后的地址" : "请求失败";
            }
            return getMessage() + " " + code + "，" + hint;
        }
    }

    static boolean isConnectionFailure(Exception e) {
        return e instanceof HttpFailure
                || e instanceof java.net.UnknownHostException
                || e instanceof javax.net.ssl.SSLException
                || e instanceof InterruptedIOException
                || e instanceof java.net.ConnectException
                || e instanceof java.net.NoRouteToHostException
                || e instanceof java.net.SocketException
                || e instanceof EOFException;
    }

    static String reason(Exception e) {
        if (e instanceof HttpFailure) return ((HttpFailure)e).reason();
        if (e instanceof java.net.UnknownHostException) return "域名解析失败";
        if (e instanceof javax.net.ssl.SSLException) return "安全连接失败";
        if (e instanceof InterruptedIOException) return "请求超时或中断";
        if (e instanceof java.net.ConnectException || e instanceof java.net.NoRouteToHostException)
            return "无法连接服务器";
        if (e instanceof java.net.SocketException || e instanceof EOFException) return "连接中断";
        if (e instanceof org.json.JSONException || e instanceof NumberFormatException)
            return "数据格式异常";
        String message = e.getMessage();
        if (message != null) {
            switch (message) {
                case "WebDAV 缺少强 ETag，已暂停写入": return "不支持安全写入";
                case "章节标识无效，已保留手机记录":
                case "书签未能定位，已保留在手机":
                case "书签章节已变化":
                case "标注所在章节不同，已保留两个版本":
                case "标注原文不同，已保留两个版本":
                case "书签位置不同，已保留两个版本":
                case "划线原文在本章重复，已保留两个版本":
                case "本章未定位到划线原文，已保留两个版本":
                case "标注版本已删除":
                case "标注超过单书容量，已保留原件":
                case "书名或书籍数超过原生统计限制":
                case "阅读位置过短或重复，请换一处再同步":
                case "阅读位置不在正文内，请重新定位":
                case "正文位置已变化，已保留手机进度":
                case "正文目录无效，请重新取书":
                case "章节定位失败":
                case "无法识别云端位置":
                case "云端位置无效":
                case "书籍版本不一致":
                case "原书绑定不一致":
                case "标注与原书不匹配":
                case "云端标注版本无法识别":
                case "标注位置无法唯一确认，已保留原记录":
                case "存在同位置的多条标注，已保留原记录":
                case "笔记或划线超过原生限制，已保留手机全文":
                case "标注位置无效，已保留手机原件":
                case "无法唯一定位书签，已保留在手机":
                case "旧书签无法定位，已保留在手机":
                case "手机时长记录异常":
                case "阅读日期无效":
                case "阅读时长无效":
                case "同步文件过大":
                case "无法识别云端格式":
                case "云端文件持续变化，请稍后重试":
                    return message;
            }
        }
        return e instanceof IOException ? "读写失败" : "处理失败";
    }

    interface Change {
        boolean apply(JSONObject json) throws Exception;
    }

    private Request.Builder request(String file) {
        if (!file.equals(LIBRARY) && !file.equals(NOTES) && !file.equals(TIME))
            throw new IllegalArgumentException();
        return at(root.newBuilder().addPathSegment(file).build());
    }

    private Request.Builder at(HttpUrl url) {
        Request.Builder request = new Request.Builder().url(url).header("Cache-Control", "no-cache");
        if (!auth.isEmpty()) request.header("Authorization", auth);
        return request;
    }

    private boolean nutstore() {
        return root.host().equals("dav.jianguoyun.com");
    }

    private boolean usableTag(String tag) {
        if (tag.length() >= 3 && tag.startsWith("\"") && tag.endsWith("\"")
                && tag.indexOf('"', 1) == tag.length() - 1)
            return true;
        // Nutstore compares its bare GET token verbatim. Adding quotes yields 412.
        return nutstore() && !tag.startsWith("W/") && tag.matches("[A-Za-z0-9._~+=/-]{22}");
    }

    // Nutstore ignores If-None-Match:* on PUT. Publish an unguessable sibling
    // with MOVE/Overwrite:F, so a racing creator always wins without data loss.
    private boolean create(String file, RequestBody data) throws IOException {
        HttpUrl target = request(file).build().url();
        HttpUrl tmp = root.newBuilder().addPathSegment(file + "." + UUID.randomUUID() + ".tmp").build();
        try (Response r = transport.newCall(at(tmp).header("If-None-Match", "*").put(data).build()).execute()) {
            if (r.code() != 201) throw new HttpFailure("暂存", r.code());
        }
        boolean moved = false;
        try (Response r = transport
                        .newCall(at(tmp).method("MOVE", null)
                                        .header("Destination", target.toString())
                                        .header("Overwrite", "F")
                                        .build())
                        .execute()) {
            if (r.code() == 409 || r.code() == 412) return false;
            if (r.code() != 201) throw new HttpFailure("创建", r.code());
            moved = true;
            return true;
        } finally {
            if (!moved) {
                try (Response ignored = transport.newCall(at(tmp).delete().build()).execute()) {
                    // Only this attempt's temporary file is eligible for cleanup.
                } catch (IOException ignored) {
                }
            }
        }
    }

    // Recompute the entire decision on contention. No local commits in the callback.
    void update(String file, Change change) throws Exception {
        for (int attempt = 0; attempt < 3; attempt++) {
            String tag;
            JSONObject doc;
            try (Response response = transport.newCall(request(file).build()).execute()) {
                if (response.code() == 404 && !file.equals(LIBRARY)) {
                    tag = null;
                    doc = new JSONObject();
                    if (file.equals(NOTES)) doc.put("version", 1).put("books", new JSONObject());
                } else {
                    if (response.code() != 200 || response.body() == null)
                        throw new HttpFailure("读取", response.code());
                    tag = response.header("ETag", "");
                    if (response.body().contentLength() > LIMIT || response.body().source().request(LIMIT + 1L))
                        throw new IOException("同步文件过大");
                    String input = response.body().string();
                    if (input.startsWith("\ufeff")) input = input.substring(1);
                    doc = new JSONObject(input);
                    if (!file.equals(TIME) && (doc.optInt("version") != 1 || doc.optJSONObject("books") == null))
                        throw new IOException("无法识别云端格式");
                }
            }
            if (!change.apply(doc)) return;
            byte[] data = doc.toString().getBytes(StandardCharsets.UTF_8);
            if (data.length > LIMIT) throw new IOException("同步文件过大");
            RequestBody body = RequestBody.create(data, MediaType.get("application/json; charset=utf-8"));
            if (tag == null && nutstore()) {
                if (create(file, body)) return;
                continue;
            }
            Request.Builder put = request(file);
            if (tag == null)
                put.header("If-None-Match", "*");
            else if (usableTag(tag))
                put.header("If-Match", tag);
            else
                throw new IOException("WebDAV 缺少强 ETag，已暂停写入");
            put.put(body);
            try (Response res = transport.newCall(put.build()).execute()) {
                if (res.code() == 412 || res.code() == 409) continue;
                if (res.code() == 200 || res.code() == 201 || res.code() == 204) return;
                throw new HttpFailure("写入", res.code());
            }
        }
        throw new IOException("云端文件持续变化，请稍后重试");
    }
}
