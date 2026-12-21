package cn.legadobox.companion.reader;

import java.io.*;
import java.net.URI;
import java.net.URLDecoder;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.util.*;
import java.util.concurrent.TimeUnit;
import java.util.function.IntConsumer;
import javax.xml.parsers.SAXParserFactory;
import okhttp3.*;
import org.json.*;
import org.xml.sax.*;
import org.xml.sax.helpers.DefaultHandler;

/** Read-only WebDAV. A server href is never used as an authenticated URL. */
final class ShelfDav {
    private static final OkHttpClient HTTP = new OkHttpClient.Builder()
            .followRedirects(false).followSslRedirects(false).retryOnConnectionFailure(false)
            .connectTimeout(8, TimeUnit.SECONDS).readTimeout(25, TimeUnit.SECONDS).build();
    private final Call.Factory transport;
    private final HttpUrl folder;
    private final String auth;
    private volatile Call active;

    ShelfDav(JSONObject config) throws IOException {
        this(config,HTTP);
    }

    ShelfDav(JSONObject config, Call.Factory transport) throws IOException {
        this.transport = transport;
        String url = config.optString("url").trim();
        HttpUrl base = HttpUrl.parse(url);
        if (base == null || !base.isHttps() || !base.username().isEmpty() || !base.password().isEmpty()
                || base.query() != null || base.fragment() != null || url.contains("\\")) {
            throw new IOException("请填写不含账号、密码和参数的 HTTPS 地址");
        }
        HttpUrl.Builder path = base.newBuilder();
        for (String part : config.optString("dir").trim().split("/")) {
            if (part.isEmpty()) continue;
            if (part.equals(".") || part.equals("..") || part.contains("\\")) throw new IOException("书库目录不正确");
            path.addPathSegment(part);
        }
        folder = path.addPathSegment("").build();
        String user = config.optString("user").trim();
        if (user.contains(":")) throw new IOException("账号格式不正确");
        auth = user.isEmpty() ? "" : Credentials.basic(user, config.optString("password"), StandardCharsets.UTF_8);
    }

    void cancel() {
        Call c = active;
        if (c != null) c.cancel();
    }

    private Response execute(Request.Builder b) throws IOException {
        if (!auth.isEmpty()) b.header("Authorization", auth);
        Call call = transport.newCall(b.build());
        active = call;
        Response res = call.execute();
        if (!res.isSuccessful() || res.body() == null) {
            int code = res.code();
            res.close();
            if (code == 401 || code == 403) throw new IOException("请检查账号、授权码和读取权限");
            if (code == 404) throw new IOException("找不到 WebDAV 目录或原书");
            if (code >= 300 && code < 400) throw new IOException("请填写跳转后的 WebDAV 地址");
            throw new IOException("WebDAV 请求失败（" + code + "）");
        }
        return res;
    }

    JSONObject list() throws Exception {
        RequestBody query = RequestBody.create("<propfind xmlns=\"DAV:\"><prop><getcontentlength/></prop></propfind>", MediaType.get("application/xml"));
        try (Response res = execute(new Request.Builder().url(folder).header("Depth", "1").method("PROPFIND", query))) {
            return parseListing(res.body().byteStream());
        } finally { active = null; }
    }

    static JSONObject parseListing(InputStream input) throws Exception {
        final int limit = 8 << 20;
        ByteArrayOutputStream bytes = new ByteArrayOutputStream();
        byte[] buffer = new byte[8192];
        for (int n; (n = input.read(buffer)) != -1;) {
            if (bytes.size() + n > limit) throw new IOException("目录过大，请选择更小的书库");
            bytes.write(buffer, 0, n);
        }
        String xml = bytes.toString("UTF-8");
        if (xml.indexOf(0) >= 0 || xml.contains("<!DOCTYPE") || xml.contains("<!ENTITY")) throw new IOException("目录格式不受支持");
        SAXParserFactory factory = SAXParserFactory.newInstance();
        factory.setNamespaceAware(true);
        JSONObject files = new JSONObject();
        factory.newSAXParser().parse(new InputSource(new StringReader(xml)), new DefaultHandler() {
            String href;
            long length;
            boolean multi;
            final StringBuilder text = new StringBuilder();
            @Override public void startElement(String uri, String name, String q, Attributes attrs) {
                text.setLength(0);
                if ("multistatus".equals(name)) multi = true;
                if ("response".equals(name)) { href = ""; length = -1; }
            }
            @Override public void characters(char[] chars, int start, int len) { text.append(chars, start, len); }
            @Override public void endElement(String uri, String name, String q) {
                String value = text.toString().trim();
                if ("href".equals(name)) href = value;
                if ("getcontentlength".equals(name)) try { length = Long.parseLong(value); } catch (NumberFormatException ignored) {}
                if (!"response".equals(name) || href == null) return;
                try {
                    String path = new URI(href.replace(" ", "%20")).getRawPath();
                    String leaf = URLDecoder.decode(path.substring(path.lastIndexOf('/') + 1).replace("+","%2B"), "UTF-8");
                    if (validFile(leaf)) files.put(leaf, length);
                } catch (Exception ignored) { /* malformed entry */ }
            }
            @Override public void endDocument() throws SAXException {
                if (!multi) throw new SAXException("无效的 WebDAV 目录");
            }
        });
        return files;
    }

    static boolean validFile(String name) {
        String lower = name.toLowerCase(Locale.ROOT);
        return !name.contains("/") && !name.contains("\\") && name.indexOf(0) < 0
                && (lower.endsWith(".epub") || lower.endsWith(".txt"));
    }

    // Name/size only select candidates. The downloaded bytes must match the
    // fingerprint supplied by the corresponding Kindle before entering its cache.
    static final class Directory {
        private final JSONObject files;
        private final Map<Long,String> bySize = new HashMap<>();
        private final Map<String,List<String>> byStem = new HashMap<>();

        Directory(JSONObject files) {
            this.files = files;
            for (Iterator<String> keys = files.keys(); keys.hasNext();) {
                String file = keys.next();
                if (!validFile(file)) continue;
                long size = files.optLong(file);
                if (size > 0) bySize.merge(size, file, (one,two) -> "");
                String stem = file.substring(0,file.lastIndexOf('.'));
                byStem.computeIfAbsent(stem,k -> new ArrayList<>()).add(file);
            }
        }

        String candidate(JSONObject book) {
            String remote = book.optString("remoteFile");
            remote = remote.substring(remote.lastIndexOf('/') + 1);
            long size = book.optLong("fileSize");
            if (size <= 0) return "";
            if (validFile(remote) && files.has(remote) && (files.optLong(remote) <= 0 || files.optLong(remote) == size)) return remote;
            String title = book.optString("name").trim(), author = book.optString("author").trim();
            String match = null;
            for (String stem : new String[]{title,title + "_" + author,title + " - " + author}) {
                for (String file : byStem.getOrDefault(stem,Collections.emptyList())) {
                    long n = files.optLong(file);
                    if (n > 0 && n != size) continue;
                    if (match != null) return "";
                    match = file;
                }
            }
            return match != null ? match : bySize.getOrDefault(size,"");
        }
    }

    void download(String name, JSONObject outline, File target, IntConsumer progress) throws Exception {
        if (!validFile(name) || !name.toLowerCase(Locale.ROOT).endsWith("." + outline.getString("format")))
            throw new IOException("书籍格式不一致");
        HttpUrl url = folder.newBuilder().addPathSegment(name).build();
        try (Response res = execute(new Request.Builder().url(url))) {
            if (res.code() != 200) throw new IOException("原书不可用");
            copyVerified(res.body().byteStream(), target, outline.getLong("fileSize"), outline.getString("sha256"), progress);
        } finally { active = null; }
    }

    static void copyVerified(InputStream in, File tmp, long size, String expected, IntConsumer progress) throws Exception {
        MessageDigest digest = MessageDigest.getInstance("SHA-256");
        byte[] buf = new byte[32768];
        long done = 0;
        try (FileOutputStream out = new FileOutputStream(tmp)) {
            for (int n; (n = in.read(buf)) != -1;) {
                if (Thread.currentThread().isInterrupted()) throw new InterruptedIOException();
                done += n;
                if (done > size || size <= 0) throw new IOException("云端原书大小不一致");
                digest.update(buf, 0, n);
                out.write(buf, 0, n);
                progress.accept((int)(done * 100 / size));
            }
            StringBuilder sum = new StringBuilder();
            for (byte b : digest.digest()) sum.append(String.format(Locale.ROOT, "%02x", b & 255));
            if (done != size || size <= 0 || !expected.equals(sum.toString())) throw new IOException("原书版本不一致，请从 Kindle 缓存");
            out.getFD().sync();
        }
    }
}
