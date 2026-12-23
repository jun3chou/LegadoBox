package cn.legadobox.companion.reader;

import cn.legadobox.companion.reader.ReaderModels.*;
import org.json.*;
import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.util.*;

/** Wire types emitted by the 0.7.1 worker. Never serialize Android model JSON directly to DAV. */
final class NativeReaderData {
    private NativeReaderData() {}
    static String id(String s) throws Exception {
        byte[] digest = MessageDigest.getInstance("SHA-256").digest(s.getBytes(StandardCharsets.UTF_8));
        StringBuilder hex = new StringBuilder(64);
        for (byte b : digest) hex.append(Integer.toHexString((b & 255) | 256), 1, 3);
        return hex.toString();
    }

    static List<String> keys(JSONObject obj) {
        List<String> result = new ArrayList<>();
        for (Iterator<String> it = obj.keys(); it.hasNext();) result.add(it.next());
        Collections.sort(result);
        return result;
    }

    // Android's JSONObject.quote escapes slashes. Native IDs use compact UTF-8 JSON.
    private static String quoted(String text) {
        StringBuilder out = new StringBuilder("\"");
        for (int i = 0; i < text.length(); i++) {
            char c = text.charAt(i);
            switch (c) {
                case '\n':
                    out.append("\\n");
                    break;
                case '\r':
                    out.append("\\r");
                    break;
                case '\t':
                    out.append("\\t");
                    break;
                case '\b':
                    out.append("\\b");
                    break;
                case '\f':
                    out.append("\\f");
                    break;
                case '"':
                case '\\':
                    out.append('\\').append(c);
                    break;
                default:
                    if (c < 32)
                        out.append(String.format(Locale.ROOT, "\\u%04x", (int) c));
                    else
                        out.append(c);
            }
        }
        return out.append('"').toString();
    }

    static String canonical(JSONObject obj, String... fields) throws Exception {
        List<String> names = fields.length == 0 ? keys(obj) : Arrays.asList(fields);
        StringJoiner json = new StringJoiner(",", "{", "}");
        for (String name : names) {
            if (!obj.has(name)) continue;
            Object value = obj.get(name);
            String str = value instanceof String  ? quoted((String) value)
                    : value instanceof JSONObject ? canonical((JSONObject) value)
                                                  : value.toString();
            json.add(quoted(name) + ":" + str);
        }
        return json.toString();
    }

    static String positionId(JSONObject pos) throws Exception {
        return id(canonical(pos, "chapter", "document", "offset", "context", "finishedChapter"));
    }

    static JSONObject position(String url, ReadingProgress p, int count) throws Exception {
        if (p.chapterIndex >= count || p.offset < 0) throw new IOException("章节定位失败");
        JSONObject result = new JSONObject()
                                    .put("chapter", url + "/" + p.chapterIndex)
                                    .put("document", "0000000000000000")
                                    .put("offset", p.offset)
                                    .put("context", p.context);
        if (p.finished) result.put("finishedChapter", url + "/" + (count - 1));
        return result;
    }

    static ReadingProgress progress(String url, JSONObject p, int count) throws Exception {
        String chapter = p.getString("chapter");
        if (!chapter.startsWith(url + "/")) throw new IOException("书籍版本不一致");
        int index = Integer.parseInt(chapter.substring(url.length() + 1));
        if (index < 0 || index >= count || p.getLong("offset") < 0) throw new IOException("云端位置无效");
        return new ReadingProgress(chapter, index, p.getLong("offset"), p.optString("context"),
                !p.optString("finishedChapter").isEmpty(), 0);
    }

    static String chapter(String url, String chapter) throws IOException {
        String key = chapter.matches("[0-9]+") ? url + "/" + chapter : chapter;
        if (!key.startsWith(url + "/") || !key.substring(url.length() + 1).matches("[0-9]+"))
            throw new IOException("标注与原书不匹配");
        return key;
    }

    static int bytes(String s) { return s.getBytes(StandardCharsets.UTF_8).length; }

    static String fit(String s, int limit, boolean suffix) {
        int i = suffix ? s.length() : 0;
        while (suffix ? i > 0 : i < s.length()) {
            int cp = suffix ? s.codePointBefore(i) : s.codePointAt(i);
            limit -= cp < 128 ? 1 : cp < 2048 ? 2 : cp < 65536 ? 3 : 4;
            if (limit < 0) break;
            i += Character.charCount(cp) * (suffix ? -1 : 1);
        }
        return suffix ? s.substring(i) : s.substring(0, i);
    }

    static void checkMark(ReaderAnnotation a) throws IOException {
        if (a.deleted) return;
        if (bytes(a.note) > 256 || bytes(a.quote) > 2048 || a.note.indexOf(0) >= 0 || a.quote.indexOf(0) >= 0)
            throw new IOException("笔记或划线超过原生限制，已保留手机全文");
        if (a.end > 2097152 || a.start < 0 || a.end < a.start
                || (a.end != a.start && a.end - a.start != bytes(a.quote))
                || (!a.document.isEmpty() && !a.document.matches("[a-f0-9]{16}"))
                || (!a.nonce.isEmpty() && !a.nonce.matches("[a-f0-9]{32}"))
                || a.before.indexOf(0) >= 0 || a.after.indexOf(0) >= 0)
            throw new IOException("标注位置无效，已保留手机原件");
    }

    static JSONObject mark(String url, ReaderAnnotation a) throws Exception {
        checkMark(a);
        String nonce = a.nonce.isEmpty() ? id("ann:" + a.id).substring(0, 32) : a.nonce;
        return new JSONObject()
                .put("chapter", chapter(url, a.chapter))
                .put("start", a.start)
                .put("end", a.end)
                .put("quote", a.quote)
                .put("note", a.note)
                .put("before", fit(a.before, 48, true))
                .put("after", fit(a.after, 48, false))
                .put("document", a.document.isEmpty() ? "0000000000000000" : a.document)
                .put("uniqueQuote", a.uniqueQuote)
                .put("syncNonce", nonce);
    }

    static JSONObject child(JSONObject parent, String key) throws Exception {
        if (!parent.has(key)) parent.put(key, new JSONObject());
        return parent.getJSONObject(key);
    }

    static String phoneId(String client) throws Exception {
        return id("legadobox-phone:" + client).substring(0, 32);
    }

    // The device total can contain older, unattributed minutes. Retain that
    // residual while increasing only the matching book/day high-water mark.
    private static boolean retain(JSONObject values, int count) {
        if (values.length() <= count) return false;
        List<String> sorted = keys(values);
        for (int i = 0; i < sorted.size() - count; i++) values.remove(sorted.get(i));
        return true;
    }

    static boolean time(JSONObject doc, String client, String book, String title, Map<String, Long> report)
            throws Exception {
        if (report.isEmpty()) return false;
        JSONObject phone = child(doc, phoneId(client));
        JSONObject books = child(phone, "books"), days = child(phone, "days"), years = child(phone, "years");
        if (bytes(title) > 255 || title.indexOf(0) >= 0 || books.length() + (books.has(book) ? 0 : 1) > 16384)
            throw new IOException("书名或书籍数超过原生统计限制");
        JSONObject entry = child(books, book), counters = child(entry, "days");
        boolean changed = false;
        String floor = counters.length() >= 930 ? keys(counters).get(counters.length()-930) : null;
        for (Map.Entry<String, Long> sample : report.entrySet()) {
            String day = sample.getKey();
            if (!day.matches("[0-9]{8}")) throw new IOException("阅读日期无效");
            try {
                java.time.LocalDate.parse(day, java.time.format.DateTimeFormatter.BASIC_ISO_DATE);
            } catch (java.time.DateTimeException invalid) {
                throw new IOException("阅读日期无效");
            }
            // Evicted days remain in the cumulative totals. A replay must
            // never treat an evicted high-water mark as zero.
            if (day.startsWith("0000")) throw new IOException("阅读日期无效");
            if (floor != null && day.compareTo(floor) < 0) continue;
            long old = counters.has(day) ? counters.getLong(day) : 0;
            if (old < 0) throw new IOException("阅读时长无效");
            long seconds = sample.getValue();
            if (seconds <= old) continue;
            long delta = seconds - old;
            counters.put(day, seconds);
            if (!title.isEmpty() || !entry.has("title")) entry.put("title", title);
            add(entry, "seconds", delta);
            add(days, day, delta);
            add(years, day.substring(0, 4), delta);
            add(phone, "total", delta);
            changed = true;
        }
        changed |= retain(counters,930);
        changed |= retain(days,930);
        changed |= retain(years,5);
        return changed;
    }

    private static void add(JSONObject o, String key, long delta) throws Exception {
        long old = o.has(key) ? o.getLong(key) : 0;
        if (old < 0) throw new IOException("阅读时长无效");
        o.put(key, Math.addExact(old, delta));
    }
}
