package cn.legadobox.companion.reader;

import cn.legadobox.companion.reader.ReaderModels.CachedBookMeta;
import cn.legadobox.companion.reader.ReaderModels.ChapterEntry;
import cn.legadobox.companion.reader.ReaderModels.ReadingProgress;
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
import java.util.HashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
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

    public static final class ProgressEstimate {
        public final int bookPct;
        public final int chapterPct;

        public ProgressEstimate(int bookPct, int chapterPct) {
            this.bookPct = bookPct;
            this.chapterPct = chapterPct;
        }
    }

    public static final class SearchMatch {
        public final int chapterIndex;
        public final String chapterTitle;
        public final long offset;
        public final String snippet;
        public final String query;

        public SearchMatch(int chapterIndex, String chapterTitle, long offset, String snippet, String query) {
            this.chapterIndex = chapterIndex;
            this.chapterTitle = chapterTitle != null ? chapterTitle : "";
            this.offset = Math.max(0L, offset);
            this.snippet = snippet != null ? snippet : "";
            this.query = query != null ? query : "";
        }
    }

    public static long[] computeChapterWeights(File bookFile, String format, List<ChapterEntry> chapters) {
        if (chapters == null || chapters.isEmpty()) {
            return new long[0];
        }
        int n = chapters.size();
        long[] weights = new long[n];
        if ("epub".equalsIgnoreCase(format) && bookFile != null && bookFile.isFile()) {
            try (ZipFile zip = new ZipFile(bookFile)) {
                Map<String, Long> entrySizes = new HashMap<>();
                Enumeration<? extends ZipEntry> en = zip.entries();
                while (en.hasMoreElements()) {
                    ZipEntry ze = en.nextElement();
                    String norm = normalizeZipPath(ze.getName());
                    if (norm.isEmpty()) continue;
                    long sz = ze.getSize();
                    if (sz > 0) entrySizes.put(norm, sz);
                }
                for (int i = 0; i < n; i++) {
                    ChapterEntry ch = chapters.get(i);
                    String norm = normalizeZipPath(ch.path);
                    long w = 0L;
                    if (!norm.isEmpty()) {
                        Long exact = entrySizes.get(norm);
                        if (exact != null && exact > 0) {
                            w = exact;
                        } else {
                            String suffix = "/" + norm;
                            for (Map.Entry<String, Long> e : entrySizes.entrySet()) {
                                if (e.getKey().endsWith(suffix) && e.getValue() > 0) {
                                    w = e.getValue();
                                    break;
                                }
                            }
                        }
                    }
                    if (w <= 0 && ch.length > 0) w = ch.length;
                    weights[i] = w;
                }
                return weights;
            } catch (IOException ignored) {
            }
        }
        long fileLen = (bookFile != null && bookFile.isFile()) ? bookFile.length() : 0L;
        for (int i = 0; i < n; i++) {
            ChapterEntry ch = chapters.get(i);
            long w = 0L;
            if (ch.length > 0) {
                w = ch.length;
            } else if (ch.start >= 0 && ch.end > ch.start) {
                w = ch.end - ch.start;
            } else if (ch.start >= 0) {
                if (i + 1 < n && chapters.get(i + 1).start > ch.start) {
                    w = chapters.get(i + 1).start - ch.start;
                } else if (i == n - 1 && fileLen > ch.start) {
                    w = fileLen - ch.start;
                }
            }
            weights[i] = Math.max(0L, w);
        }
        return weights;
    }

    public static List<SearchMatch> searchBook(CachedBookMeta meta, File bookFile, String query, int maxResults) {
        List<SearchMatch> out = new ArrayList<>();
        if (meta == null || bookFile == null || !bookFile.isFile() || query == null) {
            return out;
        }
        String cleanQ = query.trim();
        if (cleanQ.isEmpty()) {
            return out;
        }
        int limit = maxResults > 0 ? maxResults : 60;
        String lowerQ = cleanQ.toLowerCase(Locale.ROOT);
        List<ChapterEntry> chs = meta.chapters;
        if ("epub".equalsIgnoreCase(meta.format)) {
            if (chs == null || chs.isEmpty()) return out;
            try (ZipFile zip = new ZipFile(bookFile)) {
                for (int i = 0; i < chs.size() && out.size() < limit; i++) {
                    if (Thread.currentThread().isInterrupted()) return out;
                    ChapterEntry ch = chs.get(i);
                    ZipEntry entry = findZipEntry(zip, ch.path);
                    if (entry == null) continue;
                    byte[] bytes;
                    try {
                        bytes = readZipEntry(zip, entry, 4 * 1024 * 1024);
                    } catch (IOException e) {
                        continue;
                    }
                    String plain = htmlToSearchPlainText(extractSanitizedBody(new String(bytes, StandardCharsets.UTF_8)));
                    collectChapterMatches(out, i, ch.title, plain, cleanQ, lowerQ, 8, limit);
                }
            } catch (IOException ignored) {
            }
        } else {
            long fileLen = bookFile.length();
            int count = (chs != null && !chs.isEmpty())
                    ? chs.size()
                    : (int) Math.max(1L, (fileLen + 32767L) / 32768L);
            try (RandomAccessFile raf = new RandomAccessFile(bookFile, "r")) {
                for (int i = 0; i < count && out.size() < limit; i++) {
                    if (Thread.currentThread().isInterrupted()) return out;
                    long start = 0L;
                    long end = fileLen;
                    String title;
                    if (chs != null && !chs.isEmpty()) {
                        ChapterEntry ch = chs.get(i);
                        title = ch.title;
                        if (ch.start >= 0) {
                            start = Math.min(ch.start, fileLen);
                            if (ch.end > start) {
                                end = Math.min(ch.end, fileLen);
                            } else if (i + 1 < chs.size() && chs.get(i + 1).start > start) {
                                end = Math.min(chs.get(i + 1).start, fileLen);
                            }
                        } else {
                            long slice = Math.max(1024L, fileLen / chs.size());
                            start = Math.min(i * slice, fileLen);
                            end = (i == chs.size() - 1) ? fileLen : Math.min((i + 1) * slice, fileLen);
                        }
                    } else {
                        long chunk = 32L * 1024L;
                        start = Math.min(i * chunk, fileLen);
                        end = Math.min(start + chunk, fileLen);
                        title = "第 " + (i + 1) + " 部分";
                    }
                    int len = (int) Math.max(0L, Math.min(2L * 1024L * 1024L, end - start));
                    if (len <= 0) continue;
                    byte[] raw = new byte[len];
                    raf.seek(start);
                    raf.readFully(raw);
                    String text = decodeTxtBytes(raw);
                    collectChapterMatches(out, i, title, text, cleanQ, lowerQ, 8, limit);
                }
            } catch (IOException ignored) {
            }
        }
        return out;
    }

    private static final Pattern SEARCH_SKIP_TAG_RE = Pattern.compile("(?is)<(script|style|rt|rp|aside)\\b[^>]*>.*?</\\1>");
    private static final Pattern SEARCH_ANY_TAG_RE = Pattern.compile("(?s)<[^>]+>");
    private static final Pattern SEARCH_SPACE_RE = Pattern.compile("[ \\t\\r\\n]+");

    private static String htmlToSearchPlainText(String body) {
        if (body == null || body.isEmpty()) return "";
        String s = SEARCH_SKIP_TAG_RE.matcher(body).replaceAll("");
        s = SEARCH_ANY_TAG_RE.matcher(s).replaceAll(" ");
        s = s.replace("&nbsp;", " ")
                .replace("&amp;", "&")
                .replace("&lt;", "<")
                .replace("&gt;", ">")
                .replace("&quot;", "\"")
                .replace("&#39;", "'")
                .replace("&apos;", "'");
        return SEARCH_SPACE_RE.matcher(s).replaceAll(" ").trim();
    }

    private static void collectChapterMatches(
            List<SearchMatch> out, int chapIdx, String chapTitle,
            String plain, String cleanQ, String lowerQ, int perChapLimit, int totalLimit
    ) {
        if (plain == null || plain.isEmpty()) return;
        String lowerPlain = plain.toLowerCase(Locale.ROOT);
        int from = 0;
        int found = 0;
        int qLen = cleanQ.length();
        while (found < perChapLimit && out.size() < totalLimit) {
            int hit = lowerPlain.indexOf(lowerQ, from);
            if (hit < 0) break;
            int snipStart = Math.max(0, hit - 14);
            int snipEnd = Math.min(plain.length(), hit + qLen + 22);
            String rawSnip = plain.substring(snipStart, snipEnd).replace('\r', ' ').replace('\n', ' ').trim();
            if (snipStart > 0) rawSnip = "…" + rawSnip;
            if (snipEnd < plain.length()) rawSnip = rawSnip + "…";
            long byteOff = plain.substring(0, hit).getBytes(StandardCharsets.UTF_8).length;
            out.add(new SearchMatch(chapIdx, chapTitle, byteOff, rawSnip, cleanQ));
            found++;
            from = hit + Math.max(1, qLen);
        }
    }

    private static final byte[] OPEN_SCRIPT_BYTES = "<script".getBytes(StandardCharsets.US_ASCII);
    private static final byte[] CLOSE_SCRIPT_BYTES = "</script>".getBytes(StandardCharsets.US_ASCII);
    private static final byte[] OPEN_STYLE_BYTES = "<style".getBytes(StandardCharsets.US_ASCII);
    private static final byte[] CLOSE_STYLE_BYTES = "</style>".getBytes(StandardCharsets.US_ASCII);

    public static ProgressEstimate computeWeightedProgress(
            File bookFile, String format, List<ChapterEntry> chapters, ReadingProgress progress
    ) {
        if (chapters == null || chapters.isEmpty() || progress == null) {
            return new ProgressEstimate(0, -1);
        }
        if (progress.finished) {
            return new ProgressEstimate(100, 100);
        }
        int n = chapters.size();
        int idx = Math.max(0, Math.min(n - 1, progress.chapterIndex));
        long offset = Math.max(0L, progress.offset);

        // 1. EPUB: match chapter zip entry uncompressed sizes (aligned with Kindle shelf_progress.go).
        if ("epub".equalsIgnoreCase(format) && bookFile != null && bookFile.isFile()) {
            ProgressEstimate epubEst = computeEpubWeightedProgress(bookFile, chapters, idx, offset);
            if (epubEst != null) {
                return epubEst;
            }
        }

        // 2. TXT / metadata-weighted fallback.
        long fileLen = (bookFile != null && bookFile.isFile()) ? bookFile.length() : 0L;
        long[] weights = new long[n];
        long totalWeight = 0L;
        int validCount = 0;
        for (int i = 0; i < n; i++) {
            ChapterEntry ch = chapters.get(i);
            long w = 0L;
            if (ch.length > 0) {
                w = ch.length;
            } else if (ch.start >= 0 && ch.end > ch.start) {
                w = ch.end - ch.start;
            } else if (ch.start >= 0) {
                if (i + 1 < n && chapters.get(i + 1).start > ch.start) {
                    w = chapters.get(i + 1).start - ch.start;
                } else if (i == n - 1 && fileLen > ch.start) {
                    w = fileLen - ch.start;
                }
            }
            if (w > 0) {
                weights[i] = w;
                totalWeight += w;
                validCount++;
            }
        }
        if (validCount > 0 && validCount * 2 >= n && weights[idx] > 0 && totalWeight > 0) {
            long readBefore = 0L;
            for (int i = 0; i < idx; i++) {
                readBefore += weights[i];
            }
            long curOff = Math.max(0L, Math.min(weights[idx], offset));
            int chapterPct = Math.max(0, Math.min(100, (int) Math.round((curOff * 100.0) / weights[idx])));
            int bookPct = clampWeightedPct(readBefore + curOff, totalWeight, idx, curOff);
            return new ProgressEstimate(bookPct, chapterPct);
        }

        // 3. Last-resort chapter-count estimate.
        int fallback = Math.max(0, Math.min(100, ((idx + 1) * 100) / n));
        return new ProgressEstimate(fallback, -1);
    }

    private static ProgressEstimate computeEpubWeightedProgress(
            File epubFile, List<ChapterEntry> chapters, int idx, long offset
    ) {
        int n = chapters.size();
        try (ZipFile zip = new ZipFile(epubFile)) {
            Map<String, Long> entrySizes = new HashMap<>();
            Map<String, ZipEntry> entryByNorm = new HashMap<>();
            Enumeration<? extends ZipEntry> en = zip.entries();
            while (en.hasMoreElements()) {
                ZipEntry ze = en.nextElement();
                String norm = normalizeZipPath(ze.getName());
                if (norm.isEmpty()) continue;
                long sz = ze.getSize();
                if (sz > 0) {
                    entrySizes.put(norm, sz);
                    entryByNorm.put(norm, ze);
                }
            }
            if (entrySizes.isEmpty()) {
                return null;
            }

            long[] weights = new long[n];
            ZipEntry[] chapterEntries = new ZipEntry[n];
            long totalWeight = 0L;
            int matched = 0;
            for (int i = 0; i < n; i++) {
                ChapterEntry ch = chapters.get(i);
                String norm = normalizeZipPath(ch.path);
                long w = 0L;
                ZipEntry matchedEntry = null;
                if (!norm.isEmpty()) {
                    Long exact = entrySizes.get(norm);
                    if (exact != null && exact > 0) {
                        w = exact;
                        matchedEntry = entryByNorm.get(norm);
                    } else {
                        String suffix = "/" + norm;
                        for (Map.Entry<String, Long> e : entrySizes.entrySet()) {
                            if (e.getKey().endsWith(suffix) && e.getValue() > 0) {
                                w = e.getValue();
                                matchedEntry = entryByNorm.get(e.getKey());
                                break;
                            }
                        }
                    }
                }
                if (w <= 0 && ch.length > 0) {
                    w = ch.length;
                }
                if (w > 0) {
                    weights[i] = w;
                    chapterEntries[i] = matchedEntry;
                    totalWeight += w;
                    matched++;
                }
            }
            if (matched == 0 || matched * 2 < n || totalWeight <= 0) {
                return null;
            }

            long readBefore = 0L;
            for (int i = 0; i < idx; i++) {
                readBefore += weights[i];
            }

            double inChapterRatio = 0.0;
            int chapterPct = weights[idx] > 0 ? 0 : -1;
            if (offset > 0 && weights[idx] > 0) {
                long plainBytes = weights[idx];
                if (chapterEntries[idx] != null) {
                    try {
                        byte[] raw = readZipEntry(zip, chapterEntries[idx], 4 * 1024 * 1024);
                        long stripped = stripXhtmlToPlainBytes(raw);
                        if (stripped > 0) {
                            plainBytes = stripped;
                        }
                    } catch (IOException ignored) {
                    }
                }
                inChapterRatio = Math.max(0.0, Math.min(1.0, (double) offset / (double) plainBytes));
                chapterPct = Math.max(0, Math.min(100, (int) Math.round(inChapterRatio * 100.0)));
            }

            double readWeight = (double) readBefore + (double) weights[idx] * inChapterRatio;
            int bookPct = clampWeightedPct(readWeight, (double) totalWeight, idx, offset);
            return new ProgressEstimate(bookPct, chapterPct);
        } catch (IOException ignored) {
            return null;
        }
    }

    private static int clampWeightedPct(double readWeight, double totalWeight, int curIdx, long offset) {
        if (totalWeight <= 0) return 0;
        int pct = (int) Math.round((readWeight * 100.0) / totalWeight);
        if (pct >= 100) return 99;
        if (pct < 0) return 0;
        if (pct == 0 && (curIdx > 0 || offset > 0)) return 1;
        return pct;
    }

    public static long stripXhtmlToPlainBytes(byte[] raw) {
        if (raw == null || raw.length == 0) return 1L;
        long outLen = 0L;
        boolean inSpace = true;
        boolean lastWasSpace = false;
        int i = 0;
        while (i < raw.length) {
            if (raw[i] == '<') {
                if (startsWithAsciiIgnoreCase(raw, i, OPEN_SCRIPT_BYTES)) {
                    int end = indexOfAsciiIgnoreCase(raw, i, CLOSE_SCRIPT_BYTES);
                    if (end >= 0) {
                        i = end + CLOSE_SCRIPT_BYTES.length;
                        continue;
                    }
                }
                if (startsWithAsciiIgnoreCase(raw, i, OPEN_STYLE_BYTES)) {
                    int end = indexOfAsciiIgnoreCase(raw, i, CLOSE_STYLE_BYTES);
                    if (end >= 0) {
                        i = end + CLOSE_STYLE_BYTES.length;
                        continue;
                    }
                }
                int gt = indexOfByte(raw, i, (byte) '>');
                if (gt >= 0) {
                    i = gt + 1;
                    if (!inSpace) {
                        outLen++;
                        inSpace = true;
                        lastWasSpace = true;
                    }
                    continue;
                }
            }
            byte b = raw[i];
            if (b == ' ' || b == '\t' || b == '\n' || b == '\r') {
                if (!inSpace) {
                    outLen++;
                    inSpace = true;
                    lastWasSpace = true;
                }
            } else {
                outLen++;
                inSpace = false;
                lastWasSpace = false;
            }
            i++;
        }
        if (lastWasSpace && outLen > 0) {
            outLen--;
        }
        return Math.max(1L, outLen);
    }

    private static boolean startsWithAsciiIgnoreCase(byte[] raw, int pos, byte[] lowerNeedle) {
        if (pos + lowerNeedle.length > raw.length) return false;
        for (int j = 0; j < lowerNeedle.length; j++) {
            int c = raw[pos + j] & 0xff;
            if (c >= 'A' && c <= 'Z') c += 32;
            if (c != (lowerNeedle[j] & 0xff)) return false;
        }
        return true;
    }

    private static int indexOfAsciiIgnoreCase(byte[] raw, int from, byte[] lowerNeedle) {
        int limit = raw.length - lowerNeedle.length;
        for (int i = from; i <= limit; i++) {
            if (startsWithAsciiIgnoreCase(raw, i, lowerNeedle)) return i;
        }
        return -1;
    }

    private static int indexOfByte(byte[] raw, int from, byte target) {
        for (int i = from; i < raw.length; i++) {
            if (raw[i] == target) return i;
        }
        return -1;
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

    public static final class CoverData {
        public final byte[] bytes;
        public final String ext;

        public CoverData(byte[] bytes, String ext) {
            this.bytes = bytes;
            this.ext = ext != null && !ext.isEmpty() ? ext : "jpg";
        }
    }

    public static CoverData extractEpubCover(File epubFile) {
        if (epubFile == null || !epubFile.isFile()) return null;
        final int MAX_COVER_BYTES = 4 * 1024 * 1024;
        try (ZipFile zip = new ZipFile(epubFile)) {
            String opfPath = findOpfPath(zip);
            String opfDir = opfPath != null ? parentZipDir(opfPath) : "";
            String coverHref = null;
            String coverMediaType = "";

            if (opfPath != null) {
                ZipEntry opfEntry = findZipEntry(zip, opfPath);
                if (opfEntry != null) {
                    String opfXml = new String(readZipEntry(zip, opfEntry, 2 * 1024 * 1024), StandardCharsets.UTF_8);
                    String[] match = findCoverItemInOpf(opfXml);
                    if (match != null) {
                        coverHref = match[0];
                        coverMediaType = match[1] != null ? match[1] : "";
                    }
                }
            }

            ZipEntry coverEntry = null;
            if (coverHref != null && !coverHref.trim().isEmpty()) {
                String decodedHref = coverHref.trim();
                try {
                    decodedHref = URLDecoder.decode(decodedHref, StandardCharsets.UTF_8.name());
                } catch (IllegalArgumentException ignored) {
                }
                String resolved = resolveZipRelativePath(opfDir, decodedHref);
                coverEntry = findZipEntry(zip, resolved);
            }

            if (coverEntry == null) {
                Enumeration<? extends ZipEntry> en = zip.entries();
                while (en.hasMoreElements()) {
                    ZipEntry ze = en.nextElement();
                    if (ze.isDirectory()) continue;
                    String low = ze.getName().toLowerCase(Locale.US);
                    if (low.contains("cover") && isSupportedImageName(low)) {
                        coverEntry = ze;
                        break;
                    }
                }
            }

            if (coverEntry == null || coverEntry.isDirectory()) return null;
            byte[] bytes = readZipEntry(zip, coverEntry, MAX_COVER_BYTES);
            if (bytes.length == 0) return null;
            String ext = guessImageExt(coverEntry.getName(), coverMediaType);
            return new CoverData(bytes, ext);
        } catch (IOException ignored) {
            return null;
        }
    }

    private static String findOpfPath(ZipFile zip) throws IOException {
        ZipEntry container = findZipEntry(zip, "META-INF/container.xml");
        if (container != null) {
            String xml = new String(readZipEntry(zip, container, 256 * 1024), StandardCharsets.UTF_8);
            Matcher m = Pattern.compile("full-path\\s*=\\s*[\"']([^\"']+)[\"']", Pattern.CASE_INSENSITIVE).matcher(xml);
            if (m.find()) {
                return normalizeZipPath(m.group(1));
            }
        }
        Enumeration<? extends ZipEntry> en = zip.entries();
        while (en.hasMoreElements()) {
            ZipEntry ze = en.nextElement();
            if (!ze.isDirectory() && ze.getName().toLowerCase(Locale.US).endsWith(".opf")) {
                return normalizeZipPath(ze.getName());
            }
        }
        return null;
    }

    private static String[] findCoverItemInOpf(String opfXml) {
        if (opfXml == null || opfXml.isEmpty()) return null;
        // 1. EPUB2 <meta name="cover" content="ID"/>
        String coverId = null;
        Matcher metaM = Pattern.compile("<meta\\b[^>]*>", Pattern.CASE_INSENSITIVE).matcher(opfXml);
        while (metaM.find()) {
            String tag = metaM.group(0);
            String name = extractXmlAttr(tag, "name");
            if ("cover".equalsIgnoreCase(name)) {
                String content = extractXmlAttr(tag, "content");
                if (content != null && !content.trim().isEmpty()) {
                    coverId = content.trim();
                    break;
                }
            }
        }
        String byProps = null, byPropsMt = "";
        String byIdName = null, byIdNameMt = "";
        Matcher itemM = Pattern.compile("<item\\b[^>]*>", Pattern.CASE_INSENSITIVE).matcher(opfXml);
        while (itemM.find()) {
            String tag = itemM.group(0);
            String id = extractXmlAttr(tag, "id");
            String href = extractXmlAttr(tag, "href");
            String mt = extractXmlAttr(tag, "media-type");
            String props = extractXmlAttr(tag, "properties");
            if (href == null || href.trim().isEmpty()) continue;
            if (coverId != null && coverId.equals(id)) {
                return new String[]{href, mt != null ? mt : ""};
            }
            if (byProps == null && props != null && props.toLowerCase(Locale.US).contains("cover-image")) {
                byProps = href;
                byPropsMt = mt != null ? mt : "";
            }
            if (byIdName == null && id != null && id.toLowerCase(Locale.US).contains("cover")
                    && ((mt != null && mt.toLowerCase(Locale.US).startsWith("image/")) || isSupportedImageName(href.toLowerCase(Locale.US)))) {
                byIdName = href;
                byIdNameMt = mt != null ? mt : "";
            }
        }
        if (byProps != null) return new String[]{byProps, byPropsMt};
        if (byIdName != null) return new String[]{byIdName, byIdNameMt};
        return null;
    }

    private static String extractXmlAttr(String tag, String attrName) {
        Matcher m = Pattern.compile("\\b" + Pattern.quote(attrName) + "\\s*=\\s*([\"'])(.*?)\\1", Pattern.CASE_INSENSITIVE | Pattern.DOTALL).matcher(tag);
        return m.find() ? m.group(2) : null;
    }

    private static boolean isSupportedImageName(String low) {
        return low.endsWith(".jpg") || low.endsWith(".jpeg") || low.endsWith(".png")
                || low.endsWith(".webp") || low.endsWith(".gif");
    }

    private static String guessImageExt(String path, String mediaType) {
        String low = path != null ? path.toLowerCase(Locale.US) : "";
        if (low.endsWith(".png")) return "png";
        if (low.endsWith(".webp")) return "webp";
        if (low.endsWith(".gif")) return "gif";
        if (low.endsWith(".jpg") || low.endsWith(".jpeg")) return "jpg";
        String mt = mediaType != null ? mediaType.toLowerCase(Locale.US) : "";
        if (mt.contains("png")) return "png";
        if (mt.contains("webp")) return "webp";
        if (mt.contains("gif")) return "gif";
        return "jpg";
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
