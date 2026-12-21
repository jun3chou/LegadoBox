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
            if (r.code() != 201) throw new IOException("WebDAV 临时文件写入失败");
        }
        boolean moved = false;
        try (Response r = transport
                        .newCall(at(tmp).method("MOVE", null)
                                        .header("Destination", target.toString())
                                        .header("Overwrite", "F")
                                        .build())
                        .execute()) {
            if (r.code() == 409 || r.code() == 412) return false;
            if (r.code() != 201) throw new IOException("WebDAV 文件创建失败");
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
                throw new IOException("WebDAV 写入失败");
            }
        }
        throw new IOException("云端文件持续变化，请稍后重试");
    }
}
