package cn.legadobox.companion.reader;

import java.io.*;
import java.nio.charset.StandardCharsets;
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

    interface Change {
        boolean apply(JSONObject json) throws Exception;
    }

    private Request.Builder request(String file) {
        if (!file.equals(LIBRARY) && !file.equals(NOTES) && !file.equals(TIME))
            throw new IllegalArgumentException();
        Request.Builder request = new Request.Builder()
                                          .url(root.newBuilder().addPathSegment(file).build())
                                          .header("Cache-Control", "no-cache");
        if (!auth.isEmpty()) request.header("Authorization", auth);
        return request;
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
                        throw new IOException("WebDAV 读取失败");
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
            Request.Builder put = request(file);
            if (tag == null)
                put.header("If-None-Match", "*");
            else if (tag.length() >= 3 && tag.startsWith("\"") && tag.endsWith("\""))
                put.header("If-Match", tag);
            else
                throw new IOException("WebDAV 缺少强 ETag，已暂停写入");
            byte[] data = doc.toString().getBytes(StandardCharsets.UTF_8);
            if (data.length > LIMIT) throw new IOException("同步文件过大");
            put.put(RequestBody.create(data, MediaType.get("application/json; charset=utf-8")));
            try (Response res = transport.newCall(put.build()).execute()) {
                if (res.code() == 412 || res.code() == 409) continue;
                if (res.code() == 200 || res.code() == 201 || res.code() == 204) return;
                throw new IOException("WebDAV 写入失败");
            }
        }
        throw new IOException("云端文件持续变化，请稍后重试");
    }
}
