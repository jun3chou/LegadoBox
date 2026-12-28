package cn.legadobox.companion.reader;

import cn.legadobox.companion.reader.ReaderModels.ReaderAnnotation;
import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;

/** Shared validation and UTF-8 sizing helpers for Kindle direct sync and TXT recovery. */
final class NativeReaderData {
    private NativeReaderData() {}

    static String id(String s) throws Exception {
        byte[] digest = MessageDigest.getInstance("SHA-256").digest(s.getBytes(StandardCharsets.UTF_8));
        StringBuilder hex = new StringBuilder(64);
        for (byte b : digest) hex.append(Integer.toHexString((b & 255) | 256), 1, 3);
        return hex.toString();
    }

    static int bytes(String s) {
        return s.getBytes(StandardCharsets.UTF_8).length;
    }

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
}
