package cn.legadobox.companion.reader;

import cn.legadobox.companion.reader.ReaderModels.*;
import java.io.File;
import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/** Match the paragraph stream in reader_sync.go, not the WebView text nodes.
 * Keep only the last chapter for the duration of a foreground sync. */
final class ReaderAnchors {
    private final CachedBookMeta meta;
    private final File file;
    private int loaded = -1;
    private String text;

    ReaderAnchors(LocalLibraryStore store, String device, CachedBookMeta meta) {
        this.meta = meta;
        file = store.getBookFile(device, meta.bookId, meta.format);
    }

    private static final Pattern SKIP =
            Pattern.compile("(?is)<(script|style|rt|rp|aside)\\b[^>]*>.*?</\\1>");
    private static final Pattern BLOCK = Pattern.compile(
            "(?i)</?(?:p|div|h[1-6]|li|blockquote|pre|tr|td|th|dt|dd|figcaption)\\b[^>]*>|<(?:br|hr)\\b[^>]*>");
    private static final Pattern TAG = Pattern.compile("<[^>]+>");
    private static final Pattern SPACES = Pattern.compile("[ \\t\\r]+");
    private static final Pattern ENTITY = Pattern.compile("&(#(?:[xX][a-fA-F0-9]+|[0-9]+)|[A-Za-z][A-Za-z0-9]+);");

    private static String decode(String token) {
        switch (token) {
            case "amp": return "&";
            case "lt": return "<";
            case "gt": return ">";
            case "apos": return "'";
            case "quot": return "\"";
            case "nbsp": return "\u00a0";
            default:
                if (!token.startsWith("#")) return null;
                boolean hex = token.startsWith("#x") || token.startsWith("#X");
                try {
                    int cp = Integer.parseInt(token.substring(hex ? 2 : 1), hex ? 16 : 10);
                    return new String(Character.toChars(cp));
                } catch (IllegalArgumentException invalid) {
                    return null;
                }
        }
    }

    static String paragraphs(String html, boolean epub) {
        String raw = BLOCK.matcher(SKIP.matcher(html).replaceAll("")).replaceAll("\n");
        Matcher m = ENTITY.matcher(TAG.matcher(raw).replaceAll(""));
        StringBuffer decoded = new StringBuffer();
        while (m.find()) {
            String value = decode(m.group(1));
            // Unknown entity widths invalidate every subsequent byte offset.
            if (value == null) return "";
            m.appendReplacement(decoded, Matcher.quoteReplacement(value));
        }
        m.appendTail(decoded);
        StringBuilder out = new StringBuilder();
        for (String line : decoded.toString().split("\n")) {
            int start = 0, end = line.length();
            while (start < end && trim(line.charAt(start))) start++;
            while (end > start && trim(line.charAt(end - 1))) end--;
            if (start == end) continue;
            if (out.length() != 0) out.append('\n');
            String s = line.substring(start, end);
            out.append(epub ? SPACES.matcher(s).replaceAll(" ") : s);
        }
        return out.toString();
    }

    private static boolean trim(char c) {
        return c == ' ' || c == '\r' || c == '\t' || c == '\u3000' || c == '\u00a0';
    }

    private long locate(int index, String quote) {
        if (quote.isEmpty() || index < 0 || index >= meta.chapters.size() || !file.isFile()) return -1;
        if (index != loaded) {
            loaded = index;
            text = "";
            try {
                LocalBookEngine.ChapterContent content = LocalBookEngine.loadChapter(meta, file, index);
                text = paragraphs(content.html, content.isEpub);
            } catch (IOException unavailable) {
                return -1;
            }
        }
        int at = text.indexOf(quote);
        if (at < 0 || text.indexOf(quote, at + 1) >= 0) return -1;
        return text.substring(0, at).getBytes(StandardCharsets.UTF_8).length;
    }

    LocalBookEngine.ProgressEstimate estimate(ReadingProgress p) {
        return LocalBookEngine.computeWeightedProgress(file, meta.format, meta.chapters, p);
    }

    ReadingProgress position(ReadingProgress p) {
        if (p.localOnly || p.finished || p.context.trim().length() < 4) return p;
        long start = locate(p.chapterIndex, p.context);
        if (start < 0 || p.offset == start) return p;
        return new ReadingProgress(p.chapter, p.chapterIndex, start, p.context, false, p.updatedAt);
    }

    ReaderAnnotation mark(ReaderAnnotation a) throws Exception {
        if (a.deleted) return a;
        if ("bookmark".equals(a.kind)) {
            if (!a.pending || !a.quote.isEmpty()) return a;
            if (a.after.isEmpty()) throw new IOException("书签未能定位，已保留在手机");
            return ReaderAnnotation.fromJson(a.toJson().put("quote", NativeReaderData.fit(a.after, 96, false))
                    .put("after", ""));
        }
        if (a.quote.isEmpty()) return a;
        int index;
        try {
            index = Integer.parseInt(a.chapter.substring(a.chapter.lastIndexOf('/') + 1));
        } catch (NumberFormatException invalid) {
            return a;
        }
        int bytes = a.quote.getBytes(StandardCharsets.UTF_8).length;
        long start = locate(index, a.quote);
        if (start < 0) {
            if (a.pending && a.end - a.start != bytes) throw new IOException("标注位置无法唯一确认，已保留原记录");
            return a;
        }
        if (a.start == start && a.end == start + bytes) return a;
        return ReaderAnnotation.fromJson(a.toJson().put("start", start).put("end", start + bytes).put("pending", a.pending));
    }
}
