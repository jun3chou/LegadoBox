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
                if (nativeTxt()) text = body(index);
                else {
                    LocalBookEngine.ChapterContent content = LocalBookEngine.loadChapter(meta, file, index);
                    text = paragraphs(content.html, content.isEpub);
                }
            } catch (IOException unavailable) {
                return -1;
            }
        }
        int at = text.indexOf(quote);
        if (at < 0 || text.indexOf(quote, at + 1) >= 0) return -1;
        return text.substring(0, at).getBytes(StandardCharsets.UTF_8).length;
    }

    boolean repeated(ReaderAnnotation mark) {
        if (mark.quote.isEmpty()) return false;
        int index;
        try {
            index = Integer.parseInt(mark.chapter.substring(mark.chapter.lastIndexOf('/') + 1));
        } catch (NumberFormatException invalid) {
            return true; // Unknown chapters are never safe to reconcile.
        }
        locate(index, mark.quote);
        return loaded == index && text != null && text.indexOf(mark.quote) != text.lastIndexOf(mark.quote);
    }

    private boolean nativeTxt() {
        return "txt".equals(meta.format) && "body.txt".equals(meta.fileName);
    }

    private String body(int index) throws IOException {
        ChapterEntry c = meta.chapters.get(index);
        if (c.start < 0 || c.end <= c.start || c.end - c.start > 2 * 1024 * 1024)
            throw new IOException("正文目录无效，请重新取书");
        byte[] bytes = new byte[(int)(c.end-c.start)];
        try (java.io.RandomAccessFile f = new java.io.RandomAccessFile(file, "r")) {
            f.seek(c.start);
            f.readFully(bytes);
        }
        return StandardCharsets.UTF_8.newDecoder().decode(java.nio.ByteBuffer.wrap(bytes)).toString();
    }

    static String fingerprint(byte[] bytes) {
        long value = 0xcbf29ce484222325L;
        for (byte b : bytes) value = (value ^ (b & 255)) * 0x100000001b3L;
        return String.format("%016x", value);
    }

    org.json.JSONObject wirePosition(String url, ReadingProgress p) throws Exception {
        org.json.JSONObject wire = NativeReaderData.position(url,p,meta.chapters.size());
        if (nativeTxt()) {
            byte[] raw = body(p.chapterIndex).getBytes(StandardCharsets.UTF_8);
            if (p.offset >= raw.length || (raw[(int)p.offset] & 0xc0) == 0x80)
                throw new IOException("阅读位置不在正文内，请重新定位");
            String rest = new String(raw,(int)p.offset,raw.length-(int)p.offset,StandardCharsets.UTF_8);
            if (!rest.startsWith(p.context)) throw new IOException("正文位置已变化，已保留手机进度");
            return wire.put("document",fingerprint(raw)).put("context",NativeReaderData.fit(rest,96,false));
        }
        if (p.offset == 0 || !file.isFile()) return wire;
        long start = locate(p.chapterIndex,p.context);
        if (start >= 0) {
            String context = NativeReaderData.fit(text.substring(text.indexOf(p.context)),96,false);
            if (NativeReaderData.bytes(context) >= 24 && text.indexOf(context) == text.lastIndexOf(context))
                return wire.put("offset",start).put("context",context);
        }
        throw new IOException("阅读位置过短或重复，请换一处再同步");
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
        int index;
        try {
            index = Integer.parseInt(a.chapter.substring(a.chapter.lastIndexOf('/') + 1));
        } catch (NumberFormatException invalid) {
            if (a.pending) throw new IOException("章节标识无效，已保留手机记录");
            return a;
        }
        if ("bookmark".equals(a.kind)) {
            if (!a.pending || !a.document.isEmpty() && !a.document.equals("0000000000000000")) return a;
            String quote = a.quote.isEmpty() ? a.after : a.quote;
            if (quote.isEmpty()) throw new IOException("书签未能定位，已保留在手机");
            if (nativeTxt()) {
                if (index < 0 || index >= meta.chapters.size()) throw new IOException("书签章节已变化");
                String original = body(index);
                byte[] bytes = original.getBytes(StandardCharsets.UTF_8);
                int at = original.indexOf(quote);
                if (at < 0 || at != original.lastIndexOf(quote)) {
                    String joined = a.before + quote + (a.quote.isEmpty() ? "" : a.after);
                    at = original.indexOf(joined);
                    if (at < 0 || at != original.lastIndexOf(joined))
                        throw new IOException("无法唯一定位书签，已保留在手机");
                    at += a.before.length();
                }
                int start = NativeReaderData.bytes(original.substring(0,at));
                String excerpt = NativeReaderData.fit(original.substring(at),96,false);
                return ReaderAnnotation.fromJson(a.toJson().put("start",start).put("end",start)
                        .put("quote",excerpt).put("document",fingerprint(bytes))
                        .put("uniqueQuote",original.indexOf(excerpt) == original.lastIndexOf(excerpt))
                        .put("before",NativeReaderData.fit(original.substring(0,at),48,true))
                        .put("after",NativeReaderData.fit(original.substring(at+excerpt.length()),48,false)));
            }
            if (!a.quote.isEmpty()) return a;
            if (file.isFile() && locate(index,quote) < 0)
                throw new IOException("旧书签无法定位，已保留在手机");
            return ReaderAnnotation.fromJson(a.toJson().put("quote", NativeReaderData.fit(quote, 96, false))
                    .put("after", "").put("uniqueQuote",true));
        }
        if (a.quote.isEmpty()) return a;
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
