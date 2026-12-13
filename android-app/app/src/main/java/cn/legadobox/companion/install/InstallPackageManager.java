package cn.legadobox.companion.install;

import android.content.ContentResolver;
import android.content.Context;
import android.net.Uri;
import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.io.File;
import java.io.FileInputStream;
import java.io.FileOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.net.HttpURLConnection;
import java.net.URL;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.SecureRandom;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collections;
import java.util.Comparator;
import java.util.HashSet;
import java.util.List;
import java.util.Locale;
import java.util.Set;
import java.util.regex.Matcher;
import java.util.regex.Pattern;
import java.util.zip.ZipEntry;
import java.util.zip.ZipInputStream;
import org.json.JSONArray;
import org.json.JSONObject;

public final class InstallPackageManager {
    private static final String REPO = "legadobox/releases";
    private static final String CNB_REPO = "legadobox-jun3chou/legadobox-releases";
    private static final String CNB_RELEASES_JSON_URL = "https://cnb.cool/" + CNB_REPO + "/-/releases?page=1&page_size=20";
    private static final String CACHE_DIR_NAME = "install-cache";
    private static final String BUNDLED_ASSET_ZIP = "legado-box-kindle-bundled.zip";
    private static final String BUNDLED_ASSET_META = "legado-box-kindle-bundled.json";
    private static final String BUNDLED_CACHE_COPY_NAME = "legado-box-kindle-bundled.zip";
    private static final String LATEST_ZIP_NAME = "legado-box-kindle-latest.zip";
    private static final String CUSTOM_ZIP_NAME = "legado-box-kindle-custom.zip";
    private static final String META_FILE_NAME = "meta.json";
    private static final int MAX_ZIP_BYTES = 32 * 1024 * 1024;
    private static final String[] PROXY_PREFIXES = new String[]{
            "https://edgeone.gh-proxy.org/",
            "https://cdn.gh-proxy.org/",
            "https://hk.gh-proxy.org/",
            "https://gh-proxy.com/",
            "https://gh-proxy.org/",
            "https://gh.ddlc.top/"
    };

    private InstallPackageManager() {}

    public enum PackageSourceMode {
        BUNDLED,
        ONLINE_CACHED,
        CUSTOM_LOCAL
    }

    public interface ProgressCallback {
        void onProgress(int percent, String message);
    }

    public static final class PackageEntry {
        public final String relativePath;
        public final byte[] data;

        public PackageEntry(String relativePath, byte[] data) {
            this.relativePath = relativePath;
            this.data = data;
        }

        public boolean isExecutable() {
            return "legado-box/bin/legado-box".equals(relativePath) || relativePath.endsWith(".sh");
        }
    }

    public static final class PreseedTrust {
        public final String id;
        public final String name;
        public final String clientKey;
        public final String rawToken;
        public final String tokenHash;
        public final long createdUnix;

        public PreseedTrust(String id, String name, String clientKey, String rawToken, String tokenHash, long createdUnix) {
            this.id = id;
            this.name = name;
            this.clientKey = clientKey;
            this.rawToken = rawToken;
            this.tokenHash = tokenHash;
            this.createdUnix = createdUnix;
        }
    }

    public static final class ResolvedPackage {
        public final String version;
        public final File zipFile;
        public final List<PackageEntry> entries;
        public final boolean fromCache;

        public ResolvedPackage(String version, File zipFile, List<PackageEntry> entries, boolean fromCache) {
            this.version = version;
            this.zipFile = zipFile;
            this.entries = entries;
            this.fromCache = fromCache;
        }
    }

    public static File getCacheDir(Context ctx) {
        File dir = new File(ctx.getFilesDir(), CACHE_DIR_NAME);
        if (!dir.exists()) {
            //noinspection ResultOfMethodCallIgnored
            dir.mkdirs();
        }
        return dir;
    }

    public static File getCustomZipFile(Context ctx) {
        return new File(getCacheDir(ctx), CUSTOM_ZIP_NAME);
    }

    public static File getLatestZipFile(Context ctx) {
        return new File(getCacheDir(ctx), LATEST_ZIP_NAME);
    }

    public static PreseedTrust generatePreseedTrust(String phoneName, String clientKey) {
        SecureRandom rng = new SecureRandom();
        byte[] tokBytes = new byte[32];
        rng.nextBytes(tokBytes);
        String rawToken = toHex(tokBytes);
        String tokenHash = sha256Hex(rawToken.getBytes(StandardCharsets.UTF_8));
        byte[] idBytes = new byte[5];
        rng.nextBytes(idBytes);
        String id = "cl-" + toHex(idBytes);

        String cleanName = phoneName != null ? phoneName.trim().replaceAll("[\\r\\n\\t]+", " ") : "";
        if (cleanName.isEmpty()) cleanName = "Android";
        if (cleanName.length() > 36) cleanName = cleanName.substring(0, 36).trim();

        String cleanKey = clientKey != null ? clientKey.trim() : "";
        if (cleanKey.length() > 80) cleanKey = cleanKey.substring(0, 80);

        long now = System.currentTimeMillis() / 1000L;
        return new PreseedTrust(id, cleanName, cleanKey, rawToken, tokenHash, now);
    }

    public static String mergePreseedIntoConfigJson(String existingJson, PreseedTrust trust) throws IOException {
        try {
            JSONObject root;
            if (existingJson != null && !existingJson.trim().isEmpty()) {
                try {
                    root = new JSONObject(existingJson);
                } catch (Exception ignored) {
                    root = new JSONObject();
                }
            } else {
                root = new JSONObject();
            }

            JSONArray prev = root.optJSONArray("trustedClients");
            JSONArray next = new JSONArray();
            boolean updatedExisting = false;
            String key = trust.clientKey != null ? trust.clientKey.trim() : "";

            if (prev != null) {
                for (int i = 0; i < prev.length(); i++) {
                    JSONObject item = prev.optJSONObject(i);
                    if (item == null) continue;
                    String itemKey = item.optString("clientKey", "").trim();
                    if (!key.isEmpty() && key.equals(itemKey)) {
                        if (!updatedExisting) {
                            JSONObject copy = new JSONObject(item.toString());
                            if (copy.optString("id", "").trim().isEmpty()) {
                                copy.put("id", trust.id);
                            }
                            if (copy.optLong("createdUnix", 0L) <= 0L) {
                                copy.put("createdUnix", trust.createdUnix);
                            }
                            copy.put("name", trust.name);
                            copy.put("clientKey", key);
                            copy.put("tokenHash", trust.tokenHash);
                            copy.put("lastSeenUnix", trust.createdUnix);
                            next.put(copy);
                            updatedExisting = true;
                        }
                        continue;
                    }
                    next.put(item);
                }
            }

            if (!updatedExisting) {
                JSONObject added = new JSONObject();
                added.put("id", trust.id);
                added.put("name", trust.name);
                if (!key.isEmpty()) {
                    added.put("clientKey", key);
                }
                added.put("tokenHash", trust.tokenHash);
                added.put("createdUnix", trust.createdUnix);
                added.put("lastSeenUnix", trust.createdUnix);
                next.put(added);
            }

            while (next.length() > 32) {
                next.remove(0);
            }
            root.put("trustedClients", next);
            return root.toString(2) + "\n";
        } catch (Exception e) {
            throw new IOException("生成配置文件失败: " + e.getMessage(), e);
        }
    }

    public static List<PackageEntry> extractValidatedEntries(InputStream zipStream) throws IOException {
        List<PackageEntry> raw = new ArrayList<>();
        try (ZipInputStream zis = new ZipInputStream(zipStream)) {
            ZipEntry entry;
            int totalBytes = 0;
            while ((entry = zis.getNextEntry()) != null) {
                String name = normalizeZipPath(entry.getName());
                if (entry.isDirectory() || name.isEmpty()) {
                    zis.closeEntry();
                    continue;
                }
                if (name.startsWith("MACOSX/") || name.startsWith("__MACOSX/") || name.endsWith("/.DS_Store") || ".DS_Store".equals(name)) {
                    zis.closeEntry();
                    continue;
                }
                byte[] buf = readAllLimited(zis, MAX_ZIP_BYTES - totalBytes);
                totalBytes += buf.length;
                raw.add(new PackageEntry(name, buf));
                zis.closeEntry();
            }
        }
        if (raw.isEmpty()) {
            throw new IOException("安装包为空或已损坏");
        }

        List<PackageEntry> entries = raw;
        if (!hasRequiredLayout(entries)) {
            String commonPrefix = detectSingleTopPrefix(entries);
            if (!commonPrefix.isEmpty()) {
                List<PackageEntry> stripped = new ArrayList<>(entries.size());
                for (PackageEntry pe : entries) {
                    if (pe.relativePath.startsWith(commonPrefix)) {
                        String rest = pe.relativePath.substring(commonPrefix.length());
                        if (!rest.isEmpty()) {
                            stripped.add(new PackageEntry(rest, pe.data));
                        }
                    }
                }
                if (hasRequiredLayout(stripped)) {
                    entries = stripped;
                }
            }
        }

        if (!hasRequiredLayout(entries)) {
            throw new IOException("这不是有效的 LegadoBox 安装包（缺少核心启动文件）");
        }

        Collections.sort(entries, new Comparator<PackageEntry>() {
            @Override
            public int compare(PackageEntry a, PackageEntry b) {
                return a.relativePath.compareTo(b.relativePath);
            }
        });
        return entries;
    }

    private static boolean hasRequiredLayout(List<PackageEntry> entries) {
        boolean hasBin = false;
        boolean hasStart = false;
        for (PackageEntry e : entries) {
            if ("legado-box/bin/legado-box".equals(e.relativePath)) hasBin = true;
            if ("legado-box/start.sh".equals(e.relativePath)) hasStart = true;
        }
        return hasBin && hasStart;
    }

    private static String detectSingleTopPrefix(List<PackageEntry> entries) {
        String prefix = "";
        for (PackageEntry e : entries) {
            int slash = e.relativePath.indexOf('/');
            if (slash <= 0) return "";
            String top = e.relativePath.substring(0, slash + 1);
            if (prefix.isEmpty()) {
                prefix = top;
            } else if (!prefix.equals(top)) {
                return "";
            }
        }
        return prefix;
    }

    private static String normalizeZipPath(String rawName) throws IOException {
        if (rawName == null) return "";
        String s = rawName.replace('\\', '/').trim();
        while (s.startsWith("./")) s = s.substring(2);
        while (s.startsWith("/")) s = s.substring(1);
        if (s.isEmpty()) return "";
        String[] parts = s.split("/");
        for (String p : parts) {
            if ("..".equals(p) || ".".equals(p)) {
                throw new IOException("安装包路径不安全: " + rawName);
            }
        }
        return s;
    }

    public static byte[] buildPosixTar(List<PackageEntry> entries) throws IOException {
        ByteArrayOutputStream out = new ByteArrayOutputStream(256 * 1024);
        long nowSec = System.currentTimeMillis() / 1000L;
        byte[] zeroBlock = new byte[512];

        for (PackageEntry e : entries) {
            String path = e.relativePath;
            while (path.startsWith("/")) path = path.substring(1);
            byte[] pathBytes = path.getBytes(StandardCharsets.UTF_8);
            String namePart = path;
            String prefixPart = "";
            if (pathBytes.length > 100) {
                int cut = path.lastIndexOf('/');
                if (cut <= 0 || cut > 154 || path.substring(cut + 1).getBytes(StandardCharsets.UTF_8).length > 100) {
                    throw new IOException("文件路径过长: " + path);
                }
                prefixPart = path.substring(0, cut);
                namePart = path.substring(cut + 1);
            }

            byte[] hdr = new byte[512];
            writeTarString(hdr, 0, 100, namePart);
            writeTarOctal(hdr, 100, 8, e.isExecutable() ? 0755 : 0644);
            writeTarOctal(hdr, 108, 8, 0);
            writeTarOctal(hdr, 116, 8, 0);
            writeTarOctalLong(hdr, 124, 12, e.data.length);
            writeTarOctalLong(hdr, 136, 12, nowSec);
            Arrays.fill(hdr, 148, 156, (byte) ' ');
            hdr[156] = '0';
            writeTarString(hdr, 257, 6, "ustar");
            hdr[263] = '0';
            hdr[264] = '0';
            if (!prefixPart.isEmpty()) {
                writeTarString(hdr, 345, 155, prefixPart);
            }

            long sum = 0L;
            for (byte b : hdr) {
                sum += (b & 0xFF);
            }
            String cksum = String.format(Locale.ROOT, "%06o", sum);
            byte[] ckBytes = cksum.getBytes(StandardCharsets.US_ASCII);
            System.arraycopy(ckBytes, 0, hdr, 148, Math.min(6, ckBytes.length));
            hdr[154] = 0;
            hdr[155] = ' ';

            out.write(hdr);
            out.write(e.data);
            int rem = e.data.length % 512;
            if (rem != 0) {
                out.write(zeroBlock, 0, 512 - rem);
            }
        }
        out.write(zeroBlock);
        out.write(zeroBlock);
        return out.toByteArray();
    }

    private static void writeTarString(byte[] dst, int off, int len, String text) {
        byte[] b = text.getBytes(StandardCharsets.UTF_8);
        System.arraycopy(b, 0, dst, off, Math.min(len, b.length));
    }

    private static void writeTarOctal(byte[] dst, int off, int len, int val) {
        writeTarOctalLong(dst, off, len, val);
    }

    private static void writeTarOctalLong(byte[] dst, int off, int len, long val) {
        String s = Long.toOctalString(Math.max(0L, val));
        int digits = len - 1;
        StringBuilder sb = new StringBuilder(digits);
        for (int i = s.length(); i < digits; i++) sb.append('0');
        if (s.length() > digits) {
            sb.append(s.substring(s.length() - digits));
        } else {
            sb.append(s);
        }
        byte[] b = sb.toString().getBytes(StandardCharsets.US_ASCII);
        System.arraycopy(b, 0, dst, off, digits);
        dst[off + digits] = 0;
    }

    public static ResolvedPackage importCustomLocalZip(Context ctx, Uri uri) throws IOException {
        ContentResolver cr = ctx.getContentResolver();
        byte[] bytes;
        try (InputStream is = cr.openInputStream(uri)) {
            if (is == null) throw new IOException("无法读取所选安装包");
            bytes = readAllLimited(is, MAX_ZIP_BYTES);
        }
        List<PackageEntry> entries = extractValidatedEntries(new ByteArrayInputStream(bytes));
        File customFile = getCustomZipFile(ctx);
        writeAtomicFile(customFile, bytes);
        return new ResolvedPackage("本地文件", customFile, entries, true);
    }

    public static String parseBundledVersionJson(String rawJson) {
        if (rawJson == null || rawJson.trim().isEmpty()) return "";
        try {
            JSONObject obj = new JSONObject(rawJson.trim());
            return obj.optString("version", "").trim();
        } catch (Exception ignored) {
            return "";
        }
    }

    public static String getBundledVersion(Context ctx) {
        if (ctx == null) return "";
        try (InputStream is = ctx.getAssets().open(BUNDLED_ASSET_META)) {
            byte[] data = readAllLimited(is, 16 * 1024);
            return parseBundledVersionJson(new String(data, StandardCharsets.UTF_8));
        } catch (Exception ignored) {
            return "";
        }
    }

    public static String getCachedLatestVersion(Context ctx) {
        File meta = new File(getCacheDir(ctx), META_FILE_NAME);
        File zip = getLatestZipFile(ctx);
        if (!meta.exists() || !zip.exists()) return "";
        try {
            String text = new String(readAllLimited(new FileInputStream(meta), 64 * 1024), StandardCharsets.UTF_8);
            return parseBundledVersionJson(text);
        } catch (Exception ignored) {
            return "";
        }
    }

    public static ResolvedPackage loadBundledPackage(Context ctx, ProgressCallback cb) throws IOException {
        if (cb != null) cb.onProgress(16, "正在读取 App 内置安装包…");
        byte[] zipBytes;
        try (InputStream is = ctx.getAssets().open(BUNDLED_ASSET_ZIP)) {
            zipBytes = readAllLimited(is, MAX_ZIP_BYTES);
        }
        List<PackageEntry> entries = extractValidatedEntries(new ByteArrayInputStream(zipBytes));
        File copyFile = new File(getCacheDir(ctx), BUNDLED_CACHE_COPY_NAME);
        if (!copyFile.exists() || copyFile.length() != zipBytes.length) {
            writeAtomicFile(copyFile, zipBytes);
        }
        String ver = getBundledVersion(ctx);
        if (ver.isEmpty()) ver = "内置版";
        if (cb != null) cb.onProgress(24, "已就绪内置安装包 v" + ver);
        return new ResolvedPackage(ver, copyFile, entries, true);
    }

    public static ResolvedPackage downloadLatestOnlinePackage(Context ctx, ProgressCallback cb) throws IOException {
        File cachedZip = getLatestZipFile(ctx);
        String cachedVer = getCachedLatestVersion(ctx);
        if (cb != null) cb.onProgress(6, "正在检查在线最新版…");
        LatestReleaseAsset latest = fetchLatestReleaseAsset();
        if (cachedZip.exists() && !cachedVer.isEmpty() && cachedVer.equals(latest.version)) {
            try (FileInputStream fis = new FileInputStream(cachedZip)) {
                List<PackageEntry> entries = extractValidatedEntries(fis);
                if (cb != null) cb.onProgress(24, "已使用最新在线包 v" + cachedVer);
                return new ResolvedPackage(cachedVer, cachedZip, entries, true);
            } catch (Exception ignored) {
            }
        }
        if (cb != null) cb.onProgress(10, "正在下载最新版安装包 v" + latest.version + "…");
        byte[] zipBytes = downloadWithMirrors(latest.downloadUrl, latest.expectedSha256, cb);
        List<PackageEntry> entries = extractValidatedEntries(new ByteArrayInputStream(zipBytes));
        writeAtomicFile(cachedZip, zipBytes);
        saveMetaVersion(ctx, latest.version);
        return new ResolvedPackage(latest.version, cachedZip, entries, false);
    }

    public static ResolvedPackage resolvePackage(
            Context ctx,
            boolean useCustomLocal,
            ProgressCallback cb
    ) throws IOException {
        return resolvePackage(ctx, useCustomLocal ? PackageSourceMode.CUSTOM_LOCAL : PackageSourceMode.BUNDLED, cb);
    }

    public static ResolvedPackage resolvePackage(
            Context ctx,
            PackageSourceMode mode,
            ProgressCallback cb
    ) throws IOException {
        if (mode == PackageSourceMode.CUSTOM_LOCAL) {
            File custom = getCustomZipFile(ctx);
            if (!custom.exists()) {
                throw new IOException("还没有选择本地安装包");
            }
            if (cb != null) cb.onProgress(14, "正在读取本地安装包…");
            try (FileInputStream fis = new FileInputStream(custom)) {
                List<PackageEntry> entries = extractValidatedEntries(fis);
                return new ResolvedPackage("本地文件", custom, entries, true);
            }
        }

        if (mode == PackageSourceMode.ONLINE_CACHED) {
            File cachedZip = getLatestZipFile(ctx);
            String cachedVer = getCachedLatestVersion(ctx);
            if (cachedZip.exists()) {
                try (FileInputStream fis = new FileInputStream(cachedZip)) {
                    List<PackageEntry> entries = extractValidatedEntries(fis);
                    if (cb != null) cb.onProgress(22, "正在读取已下载新版" + (cachedVer.isEmpty() ? "" : " v" + cachedVer));
                    return new ResolvedPackage(cachedVer.isEmpty() ? "在线新版" : cachedVer, cachedZip, entries, true);
                } catch (Exception ignored) {
                }
            }
        }

        try {
            return loadBundledPackage(ctx, cb);
        } catch (IOException assetErr) {
            try {
                return downloadLatestOnlinePackage(ctx, cb);
            } catch (IOException netErr) {
                throw new IOException("读取安装包失败，请检查网络连接或改选本地文件");
            }
        }
    }

    private static final class LatestReleaseAsset {
        final String version;
        final String downloadUrl;
        final String expectedSha256;

        LatestReleaseAsset(String version, String downloadUrl, String expectedSha256) {
            this.version = version;
            this.downloadUrl = downloadUrl;
            this.expectedSha256 = expectedSha256;
        }
    }

    private static LatestReleaseAsset fetchLatestFromCnb() {
        HttpURLConnection conn = null;
        try {
            conn = (HttpURLConnection) new URL(CNB_RELEASES_JSON_URL).openConnection();
            conn.setRequestMethod("GET");
            conn.setConnectTimeout(6000);
            conn.setReadTimeout(6000);
            conn.setInstanceFollowRedirects(true);
            conn.setRequestProperty("User-Agent", "LegadoBoxCompanion/1.0");
            conn.setRequestProperty("Accept", "application/json");
            if (conn.getResponseCode() != 200) return null;
            byte[] b = readAllLimited(conn.getInputStream(), 2 * 1024 * 1024);
            JSONArray releases = new JSONArray(new String(b, StandardCharsets.UTF_8));
            for (int i = 0; i < releases.length(); i++) {
                JSONObject rel = releases.optJSONObject(i);
                if (rel == null || rel.optBoolean("draft", false)) continue;
                String tag = rel.optString("tag_name", "").trim();
                if (tag.isEmpty() || tag.toLowerCase(Locale.ROOT).startsWith("android-")) continue;
                String ver = tag.startsWith("v") ? tag.substring(1) : tag;
                JSONArray assets = rel.optJSONArray("assets");
                if (assets == null) continue;
                for (int j = 0; j < assets.length(); j++) {
                    JSONObject a = assets.optJSONObject(j);
                    if (a == null) continue;
                    String name = a.optString("name", "").trim();
                    if (!name.startsWith("legado-box-kindle-") || !name.endsWith(".zip")) continue;
                    String dlUrl = a.optString("browser_download_url", "").trim();
                    if (dlUrl.isEmpty()) {
                        dlUrl = "https://cnb.cool/" + CNB_REPO + "/-/releases/download/" + tag + "/" + name;
                    }
                    String sha = "";
                    if ("sha256".equalsIgnoreCase(a.optString("hash_algo", "").trim())) {
                        String hv = a.optString("hash_value", "").trim().toLowerCase(Locale.ROOT);
                        if (hv.matches("[0-9a-f]{64}")) sha = hv;
                    }
                    return new LatestReleaseAsset(ver, dlUrl, sha);
                }
            }
        } catch (Exception ignored) {
        } finally {
            if (conn != null) conn.disconnect();
        }
        return null;
    }

    private static LatestReleaseAsset fetchLatestReleaseAsset() throws IOException {
        LatestReleaseAsset fromCnb = fetchLatestFromCnb();
        if (fromCnb != null) return fromCnb;
        String atomUrl = "https://github.com/" + REPO + "/releases.atom";
        for (String prefix : PROXY_PREFIXES) {
            try {
                String text = httpGetText(prefix + atomUrl, 6000);
                LatestReleaseAsset parsed = parseLatestFromAtom(text, prefix);
                if (parsed != null) return parsed;
            } catch (Exception ignored) {
            }
        }
        try {
            String apiJson = httpGetText("https://api.github.com/repos/" + REPO + "/releases/latest", 6000);
            JSONObject obj = new JSONObject(apiJson);
            String tag = obj.optString("tag_name", "").trim();
            String ver = tag.startsWith("v") ? tag.substring(1) : tag;
            JSONArray assets = obj.optJSONArray("assets");
            String dlUrl = "";
            if (assets != null) {
                for (int i = 0; i < assets.length(); i++) {
                    JSONObject a = assets.optJSONObject(i);
                    if (a == null) continue;
                    String name = a.optString("name", "");
                    if (name.startsWith("legado-box-kindle-") && name.endsWith(".zip")) {
                        dlUrl = a.optString("browser_download_url", "");
                        break;
                    }
                }
            }
            if (!ver.isEmpty() && !dlUrl.isEmpty()) {
                return new LatestReleaseAsset(ver, dlUrl, "");
            }
        } catch (Exception ignored) {
        }
        throw new IOException("无法获取最新安装包信息");
    }

    private static LatestReleaseAsset parseLatestFromAtom(String atomXml, String proxyPrefix) {
        if (atomXml == null || atomXml.isEmpty()) return null;
        Pattern p = Pattern.compile("/releases/tag/(v[0-9]+\\.[0-9]+\\.[0-9]+[^\"]*)\"");
        Matcher m = p.matcher(atomXml);
        if (!m.find()) return null;
        String tag = m.group(1);
        if (tag == null || tag.trim().isEmpty()) return null;
        String ver = tag.startsWith("v") ? tag.substring(1) : tag;
        String dlUrl = "https://github.com/" + REPO + "/releases/download/" + tag + "/legado-box-kindle-" + tag + ".zip";
        String sha = "";
        try {
            String shaBody = httpGetText(proxyPrefix + dlUrl + ".sha256", 4500).trim();
            if (!shaBody.isEmpty()) {
                String token = shaBody.split("\\s+")[0].trim().toLowerCase(Locale.ROOT);
                if (token.matches("[0-9a-f]{64}")) {
                    sha = token;
                }
            }
        } catch (Exception ignored) {
        }
        return new LatestReleaseAsset(ver, dlUrl, sha);
    }

    private static byte[] downloadWithMirrors(String dlUrl, String expectedSha, ProgressCallback cb) throws IOException {
        List<String> candidates = new ArrayList<>();
        String ghPrefix = "https://github.com/" + REPO + "/releases/download/";
        String cnbPrefix = "https://cnb.cool/" + CNB_REPO + "/-/releases/download/";
        String cnbUrl = null;
        String ghUrl = null;
        if (dlUrl.startsWith(ghPrefix)) {
            String rest = dlUrl.substring(ghPrefix.length());
            cnbUrl = cnbPrefix + rest;
            ghUrl = dlUrl;
        } else if (dlUrl.startsWith(cnbPrefix)) {
            String rest = dlUrl.substring(cnbPrefix.length());
            cnbUrl = dlUrl;
            ghUrl = ghPrefix + rest;
        }
        if (cnbUrl != null) {
            candidates.add(cnbUrl);
        }
        if (ghUrl != null) {
            for (String prefix : PROXY_PREFIXES) {
                candidates.add(prefix + ghUrl);
            }
            candidates.add(ghUrl);
        } else {
            candidates.add(dlUrl);
        }
        IOException lastErr = null;
        for (String url : candidates) {
            try {
                byte[] data = httpGetBytes(url, 20000, cb);
                if (expectedSha != null && !expectedSha.isEmpty()) {
                    String got = sha256Hex(data);
                    if (!expectedSha.equalsIgnoreCase(got)) {
                        throw new IOException("安装包校验失败");
                    }
                }
                return data;
            } catch (IOException e) {
                lastErr = e;
            }
        }
        throw lastErr != null ? lastErr : new IOException("下载安装包失败");
    }

    private static String httpGetText(String urlStr, int timeoutMs) throws IOException {
        byte[] b = httpGetBytes(urlStr, timeoutMs, null);
        return new String(b, StandardCharsets.UTF_8);
    }

    private static byte[] httpGetBytes(String urlStr, int timeoutMs, ProgressCallback cb) throws IOException {
        HttpURLConnection conn = null;
        try {
            conn = (HttpURLConnection) new URL(urlStr).openConnection();
            conn.setRequestMethod("GET");
            conn.setConnectTimeout(timeoutMs);
            conn.setReadTimeout(timeoutMs);
            conn.setInstanceFollowRedirects(true);
            conn.setRequestProperty("User-Agent", "LegadoBoxCompanion/1.0");
            int code = conn.getResponseCode();
            if (code < 200 || code >= 300) {
                throw new IOException("HTTP " + code);
            }
            int contentLen = conn.getContentLength();
            try (InputStream is = conn.getInputStream()) {
                ByteArrayOutputStream bos = new ByteArrayOutputStream();
                byte[] buf = new byte[16384];
                int n;
                int total = 0;
                int lastReported = -1;
                while ((n = is.read(buf)) != -1) {
                    if (total + n > MAX_ZIP_BYTES) {
                        throw new IOException("文件过大");
                    }
                    bos.write(buf, 0, n);
                    total += n;
                    if (cb != null && contentLen > 0) {
                        int pct = 10 + Math.min(20, (int) ((total * 20L) / contentLen));
                        if (pct != lastReported) {
                            lastReported = pct;
                            cb.onProgress(pct, "正在下载安装包…");
                        }
                    }
                }
                return bos.toByteArray();
            }
        } finally {
            if (conn != null) conn.disconnect();
        }
    }

    private static void saveMetaVersion(Context ctx, String version) {
        try {
            JSONObject obj = new JSONObject();
            obj.put("version", version);
            obj.put("savedUnix", System.currentTimeMillis() / 1000L);
            writeAtomicFile(new File(getCacheDir(ctx), META_FILE_NAME), obj.toString().getBytes(StandardCharsets.UTF_8));
        } catch (Exception ignored) {
        }
    }

    private static void writeAtomicFile(File dst, byte[] data) throws IOException {
        File tmp = new File(dst.getParentFile(), dst.getName() + ".tmp");
        try (FileOutputStream fos = new FileOutputStream(tmp)) {
            fos.write(data);
            fos.flush();
        }
        if (dst.exists()) {
            //noinspection ResultOfMethodCallIgnored
            dst.delete();
        }
        if (!tmp.renameTo(dst)) {
            throw new IOException("保存安装包缓存失败");
        }
    }

    public static byte[] readAllLimited(InputStream is, int maxBytes) throws IOException {
        ByteArrayOutputStream bos = new ByteArrayOutputStream();
        byte[] buf = new byte[8192];
        int n;
        int total = 0;
        while ((n = is.read(buf)) != -1) {
            total += n;
            if (total > maxBytes) {
                throw new IOException("文件内容过大");
            }
            bos.write(buf, 0, n);
        }
        return bos.toByteArray();
    }

    public static String sha256Hex(byte[] data) {
        try {
            MessageDigest md = MessageDigest.getInstance("SHA-256");
            byte[] dig = md.digest(data != null ? data : new byte[0]);
            return toHex(dig);
        } catch (Exception e) {
            throw new IllegalStateException(e);
        }
    }

    private static String toHex(byte[] bytes) {
        StringBuilder sb = new StringBuilder(bytes.length * 2);
        for (byte b : bytes) {
            int v = b & 0xFF;
            if (v < 16) sb.append('0');
            sb.append(Integer.toHexString(v));
        }
        return sb.toString();
    }

    public static Set<String> collectRequiredDirectories(List<PackageEntry> entries) {
        Set<String> dirs = new HashSet<>();
        for (PackageEntry e : entries) {
            int idx = e.relativePath.lastIndexOf('/');
            if (idx > 0) {
                String dir = e.relativePath.substring(0, idx);
                while (!dir.isEmpty()) {
                    dirs.add(dir);
                    int p = dir.lastIndexOf('/');
                    dir = p > 0 ? dir.substring(0, p) : "";
                }
            }
        }
        dirs.add("legado-box");
        return dirs;
    }
}
