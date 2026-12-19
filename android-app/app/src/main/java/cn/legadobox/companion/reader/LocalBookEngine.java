package cn.legadobox.companion.reader;

import cn.legadobox.companion.reader.ReaderModels.CachedBookMeta;
import cn.legadobox.companion.reader.ReaderModels.ChapterEntry;
import java.io.ByteArrayOutputStream;
import java.io.File;
import java.io.IOException;
import java.io.InputStream;
import java.io.RandomAccessFile;
import java.net.URLDecoder;
import java.net.URLEncoder;
import java.nio.ByteBuffer;
import java.nio.charset.CharacterCodingException;
import java.nio.charset.Charset;
import java.nio.charset.CodingErrorAction;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.Enumeration;
import java.util.List;
import java.util.Locale;
import java.util.regex.Matcher;
import java.util.regex.Pattern;
import java.util.zip.ZipEntry;
import java.util.zip.ZipFile;

public final class LocalBookEngine {
    private LocalBookEngine() {}

    public static final class ChapterContent {
        public final int index;
        public final String title;
        public final String html;
        public final boolean isEpub;

        public ChapterContent(int index, String title, String html, boolean isEpub) {
            this.index = index;
            this.title = title != null ? title : "";
            this.html = html != null ? html : "";
            this.isEpub = isEpub;
        }
    }

    private static final Pattern SCRIPT_RE = Pattern.compile("(?is)<script\\b[^>]*>.*?</script>");
    private static final Pattern BODY_RE = Pattern.compile("(?is)<body\\b[^>]*>(.*?)</body>");
    private static final Pattern ATTR_URI_RE = Pattern.compile("(?i)\\b(src|href|xlink:href)\\s*=\\s*([\"'])([^\"']+)\\2");

    public static ChapterContent loadChapter(CachedBookMeta meta, File bookFile, int chapterIndex) throws IOException {
        if (meta == null || bookFile == null || !bookFile.isFile()) {
            throw new IOException("书籍文件不存在");
        }
        if ("epub".equalsIgnoreCase(meta.format)) {
            return loadEpubChapter(meta, bookFile, chapterIndex);
        }
        return loadTxtChapter(meta, bookFile, chapterIndex);
    }

    private static ChapterContent loadTxtChapter(CachedBookMeta meta, File bookFile, int chapterIndex) throws IOException {
        List<ChapterEntry> chs = meta.chapters;
        long fileLen = bookFile.length();
        long start = 0;
        long end = fileLen;
        String title = "";

        if (chs != null && !chs.isEmpty()) {
            int idx = Math.max(0, Math.min(chs.size() - 1, chapterIndex));
            ChapterEntry ch = chs.get(idx);
            title = ch.title;
            if (ch.start >= 0) {
                start = Math.min(ch.start, fileLen);
                if (ch.end > start) {
                    end = Math.min(ch.end, fileLen);
                } else if (idx + 1 < chs.size() && chs.get(idx + 1).start > start) {
                    end = Math.min(chs.get(idx + 1).start, fileLen);
                }
            } else {
                long slice = Math.max(1024L, fileLen / chs.size());
                start = Math.min(idx * slice, fileLen);
                end = (idx == chs.size() - 1) ? fileLen : Math.min((idx + 1) * slice, fileLen);
            }
        } else {
            long chunk = 32L * 1024L;
            start = Math.min(Math.max(0, chapterIndex) * chunk, fileLen);
            end = Math.min(start + chunk, fileLen);
            title = "第 " + (chapterIndex + 1) + " 部分";
        }

        int len = (int) Math.max(0L, Math.min(2L * 1024L * 1024L, end - start));
        byte[] raw = new byte[len];
        if (len > 0) {
            try (RandomAccessFile raf = new RandomAccessFile(bookFile, "r")) {
                raf.seek(start);
                raf.readFully(raw);
            }
        }
        String text = decodeTxtBytes(raw);
        String html = txtToParagraphHtml(text);
        return new ChapterContent(chapterIndex, title, html, false);
    }

    public static String decodeTxtBytes(byte[] raw) {
        if (raw == null || raw.length == 0) return "";
        int offset = 0;
        if (raw.length >= 3 && (raw[0] & 0xff) == 0xEF && (raw[1] & 0xff) == 0xBB && (raw[2] & 0xff) == 0xBF) {
            offset = 3;
            return new String(raw, offset, raw.length - offset, StandardCharsets.UTF_8);
        }
        try {
            return StandardCharsets.UTF_8.newDecoder()
                    .onMalformedInput(CodingErrorAction.REPORT)
                    .onUnmappableCharacter(CodingErrorAction.REPORT)
                    .decode(ByteBuffer.wrap(raw))
                    .toString();
        } catch (CharacterCodingException e) {
            try {
                return Charset.forName("GB18030").decode(ByteBuffer.wrap(raw)).toString();
            } catch (Exception ignored) {
                return new String(raw, StandardCharsets.UTF_8);
            }
        }
    }

    public static String txtToParagraphHtml(String text) {
        if (text == null || text.isEmpty()) return "<p class=\"rb-p\">（本章无正文）</p>";
        String normalized = text.replace("\r\n", "\n").replace('\r', '\n');
        String[] lines = normalized.split("\n");
        StringBuilder sb = new StringBuilder(normalized.length() + 256);
        for (String line : lines) {
            String t = line.trim();
            if (t.isEmpty()) continue;
            sb.append("<p class=\"rb-p\">").append(escapeHtml(t)).append("</p>\n");
        }
        if (sb.length() == 0) return "<p class=\"rb-p\">（本章无正文）</p>";
        return sb.toString();
    }

    private static ChapterContent loadEpubChapter(CachedBookMeta meta, File bookFile, int chapterIndex) throws IOException {
        List<ChapterEntry> chs = meta.chapters;
        if (chs == null || chs.isEmpty()) {
            throw new IOException("EPUB 目录为空");
        }
        int idx = Math.max(0, Math.min(chs.size() - 1, chapterIndex));
        ChapterEntry ch = chs.get(idx);

        try (ZipFile zip = new ZipFile(bookFile)) {
            ZipEntry entry = findZipEntry(zip, ch.path);
            if (entry == null) {
                throw new IOException("找不到章节内容：" + ch.path);
            }
            byte[] bytes = readZipEntry(zip, entry, 4 * 1024 * 1024);
            String rawHtml = new String(bytes, StandardCharsets.UTF_8);
            String body = extractSanitizedBody(rawHtml);
            String baseDir = parentZipDir(entry.getName());
            String rewritten = rewriteRelativeUris(body, baseDir);
            return new ChapterContent(idx, ch.title, rewritten, true);
        }
    }

    public static String extractSanitizedBody(String rawHtml) {
        if (rawHtml == null) return "";
        String noScript = SCRIPT_RE.matcher(rawHtml).replaceAll("");
        Matcher m = BODY_RE.matcher(noScript);
        if (m.find()) {
            return m.group(1);
        }
        return noScript;
    }

    public static String rewriteRelativeUris(String html, String baseDir) {
        if (html == null || html.isEmpty()) return "";
        Matcher m = ATTR_URI_RE.matcher(html);
        StringBuffer sb = new StringBuffer();
        while (m.find()) {
            String attr = m.group(1);
            String quote = m.group(2);
            String val = m.group(3).trim();
            String lower = val.toLowerCase(Locale.US);
            if (val.isEmpty() || val.startsWith("#") || lower.startsWith("http://") || lower.startsWith("https://")
                    || lower.startsWith("data:") || lower.startsWith("mailto:") || lower.startsWith("javascript:")) {
                m.appendReplacement(sb, Matcher.quoteReplacement(m.group(0)));
                continue;
            }
            String resolved = resolveZipRelativePath(baseDir, val);
            int hash = val.indexOf('#');
            String frag = hash >= 0 ? val.substring(hash) : "";
            String encoded = encodeUriPath(resolved);
            String repl = attr + "=" + quote + "https://reader.local/book-res/" + encoded + frag + quote;
            m.appendReplacement(sb, Matcher.quoteReplacement(repl));
        }
        m.appendTail(sb);
        return sb.toString();
    }

    public static byte[] openEpubResource(File epubFile, String encodedPath) throws IOException {
        if (epubFile == null || !epubFile.isFile() || encodedPath == null) return null;
        String decoded;
        try {
            decoded = URLDecoder.decode(encodedPath, StandardCharsets.UTF_8.name());
        } catch (IllegalArgumentException e) {
            decoded = encodedPath;
        }
        return openEpubResourceDecoded(epubFile, decoded);
    }

    public static byte[] openEpubResourceDecoded(File epubFile, String zipPath) throws IOException {
        if (epubFile == null || !epubFile.isFile() || zipPath == null) return null;
        try (ZipFile zip = new ZipFile(epubFile)) {
            ZipEntry entry = findZipEntry(zip, zipPath);
            if (entry == null) return null;
            return readZipEntry(zip, entry, 16 * 1024 * 1024);
        }
    }

    public static ZipEntry findZipEntry(ZipFile zip, String rawPath) {
        String norm = normalizeZipPath(rawPath);
        if (norm.isEmpty()) return null;
        ZipEntry exact = zip.getEntry(norm);
        if (exact != null) return exact;
        String suffix = "/" + norm;
        Enumeration<? extends ZipEntry> en = zip.entries();
        while (en.hasMoreElements()) {
            ZipEntry ze = en.nextElement();
            String zn = normalizeZipPath(ze.getName());
            if (zn.equals(norm) || zn.endsWith(suffix)) {
                return ze;
            }
        }
        return null;
    }

    public static String normalizeZipPath(String p) {
        if (p == null) return "";
        String s = p.trim();
        int hash = s.indexOf('#');
        if (hash >= 0) s = s.substring(0, hash);
        int q = s.indexOf('?');
        if (q >= 0) s = s.substring(0, q);
        s = s.replace('\\', '/');
        List<String> parts = new ArrayList<>();
        for (String seg : s.split("/")) {
            if (seg.isEmpty() || ".".equals(seg)) continue;
            if ("..".equals(seg)) {
                if (!parts.isEmpty()) parts.remove(parts.size() - 1);
            } else {
                parts.add(seg);
            }
        }
        return String.join("/", parts);
    }

    public static String resolveZipRelativePath(String baseDir, String rel) {
        if (rel.startsWith("/")) return normalizeZipPath(rel);
        if (baseDir == null || baseDir.isEmpty()) return normalizeZipPath(rel);
        return normalizeZipPath(baseDir + "/" + rel);
    }

    private static String parentZipDir(String entryName) {
        String norm = normalizeZipPath(entryName);
        int idx = norm.lastIndexOf('/');
        return idx > 0 ? norm.substring(0, idx) : "";
    }

    private static String encodeUriPath(String p) {
        try {
            return URLEncoder.encode(p, StandardCharsets.UTF_8.name()).replace("+", "%20").replace("%2F", "/");
        } catch (Exception e) {
            return p;
        }
    }

    private static byte[] readZipEntry(ZipFile zip, ZipEntry entry, int maxBytes) throws IOException {
        try (InputStream is = zip.getInputStream(entry);
             ByteArrayOutputStream bos = new ByteArrayOutputStream()) {
            byte[] buf = new byte[8192];
            int total = 0;
            int n;
            while ((n = is.read(buf)) != -1) {
                total += n;
                if (total > maxBytes) throw new IOException("章节资源过大");
                bos.write(buf, 0, n);
            }
            return bos.toByteArray();
        }
    }

    public static String guessMimeType(String path) {
        String low = path != null ? path.toLowerCase(Locale.US) : "";
        if (low.endsWith(".jpg") || low.endsWith(".jpeg")) return "image/jpeg";
        if (low.endsWith(".png")) return "image/png";
        if (low.endsWith(".gif")) return "image/gif";
        if (low.endsWith(".webp")) return "image/webp";
        if (low.endsWith(".svg")) return "image/svg+xml";
        if (low.endsWith(".css")) return "text/css";
        if (low.endsWith(".ttf")) return "font/ttf";
        if (low.endsWith(".otf")) return "font/otf";
        if (low.endsWith(".woff2")) return "font/woff2";
        return "application/octet-stream";
    }

    private static String escapeHtml(String s) {
        return s.replace("&", "&amp;").replace("<", "&lt;").replace(">", "&gt;");
    }
}
