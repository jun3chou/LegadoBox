package cn.legadobox.companion.reader;

import static java.nio.charset.StandardCharsets.UTF_16BE;
import static java.nio.charset.StandardCharsets.UTF_16LE;
import static java.nio.charset.StandardCharsets.UTF_8;

import cn.legadobox.companion.reader.ReaderModels.ChapterEntry;
import java.io.File;
import java.io.IOException;
import java.io.RandomAccessFile;
import java.nio.ByteBuffer;
import java.nio.CharBuffer;
import java.nio.charset.Charset;
import java.nio.charset.CharsetDecoder;
import java.nio.charset.CoderResult;
import java.util.List;
import java.util.regex.Pattern;
import org.json.JSONArray;
import org.json.JSONException;
import org.json.JSONObject;

/** Reads the cached original. All chapter bounds refer to bytes in that file. */
final class TxtReader {
    private static final int SAMPLE = 16 * 1024;
    private static final int CHUNK = 32 * 1024;
    private static final int MAX_BYTES = 2 * 1024 * 1024;
    private static final Charset GB18030 = Charset.forName("GB18030");
    private static final String NUMBER = "[0-9０-９零〇一二三四五六七八九十百千万两]{1,12}";
    private static final Pattern HEADING = Pattern.compile(
            "第[ 　]*" + NUMBER + "[ 　]*[章回卷节篇部](?:[\\s　:：、·.—-].*)?");
    private static final Pattern EXTRA = Pattern.compile(
            "序章|楔子|尾声|后记|完本感言|番外(?:" + NUMBER + ")?(?:[\\s　:：、·.—-].*)?");

    private final RandomAccessFile file;
    private final long size;
    private final List<ChapterEntry> chapters;
    private final Charset charset;
    private long lastCut;
    private long lastBoundary;

    TxtReader(RandomAccessFile file, List<ChapterEntry> chapters) throws IOException {
        this.file = file;
        this.size = file.length();
        this.chapters = chapters;
        byte[] sample = new byte[(int) Math.min(SAMPLE, size)];
        file.seek(0);
        file.readFully(sample);
        charset = detect(sample, sample.length == size);
    }

    // Match the Kindle reader's 32 KiB fallback when no chapter index is available.
    static int partCount(long size) {
        return (int) Math.max(1, (size + CHUNK - 1) / CHUNK);
    }

    static ChapterEntry part(long size, int index) {
        long start = (long) index * CHUNK;
        long end = Math.min(size, start + CHUNK);
        return new ChapterEntry(index, "第 " + (index + 1) + " 部分", "", start, end, end - start);
    }

    // Navigation only. Keep the same byte cuts for reading, search and saved positions.
    static JSONArray partToc(File source) throws JSONException {
        try (RandomAccessFile f = new RandomAccessFile(source, "r")) {
            TxtReader reader = new TxtReader(f, java.util.Collections.emptyList());
            JSONArray rows = new JSONArray();
            String previous = "";
            int numbered = 0;
            boolean continuation = false;
            String text = reader.read(0);
            for (int i = 0; i < reader.count(); i++) {
                if (Thread.currentThread().isInterrupted()) return null;
                String next = i + 1 < reader.count() ? reader.read(i + 1) : "";
                int paragraph = 0;
                for (int start = 0, end; start < text.length(); start = end + 1) {
                    end = lineEnd(text, start);
                    String line = text.substring(start, end).trim();
                    boolean atLineStart = !continuation;
                    continuation = end == text.length() && (continuation || !line.isEmpty());
                    // Count exactly the nonempty paragraphs emitted by txtToParagraphHtml.
                    if (line.isEmpty()) continue;
                    int anchor = paragraph++;
                    if (!atLineStart || line.length() > 96) continue;
                    // A title may straddle the cut. Anchor it to its first paragraph.
                    if (end == text.length() && !next.isEmpty()) {
                        line = text.substring(start) + next.substring(0, lineEnd(next, 0));
                    }
                    String title = line.replace('　', ' ').trim();
                    if (title.length() > 96 || title.equals(previous)) continue;
                    boolean chapter = HEADING.matcher(title).matches();
                    if (!chapter && !EXTRA.matcher(title).matches()) continue;
                    if (rows.length() >= 16384) return null;
                    if (chapter) numbered++;
                    // SearchMatch uses UTF-8 offsets in the decoded, untrimmed part.
                    rows.put(new JSONObject().put("index", i).put("paragraph", anchor)
                            .put("title", title).put("searchOffset", text.substring(0, start).getBytes(UTF_8).length));
                    previous = title;
                }
                text = next;
            }
            return numbered >= 2 ? rows : null;
        } catch (IOException unavailable) {
            return null;
        }
    }

    private static int lineEnd(String text, int start) {
        while (start < text.length() && text.charAt(start) != '\n' && text.charAt(start) != '\r') start++;
        return start;
    }

    int count() {
        return chapters.isEmpty() ? partCount(size) : chapters.size();
    }

    // A verified identical file can only move a point into an overlapping range.
    boolean overlaps(int index, TxtReader other, int target) {
        ChapterEntry b = other.chapters.get(target);
        long start = chapters.isEmpty() ? (long) index * CHUNK : chapters.get(index).start;
        long end = chapters.isEmpty() ? start + CHUNK : indexedEnd(index);
        return start >= 0 && start < other.indexedEnd(target) && b.start < end;
    }

    private long indexedEnd(int index) {
        ChapterEntry entry = chapters.get(index);
        if (entry.end > entry.start) return entry.end;
        return index + 1 < chapters.size() ? chapters.get(index + 1).start : size;
    }

    String title(int index) {
        return chapters.isEmpty() ? part(size, index).title : chapters.get(index).title;
    }

    String read(int index) throws IOException {
        long start;
        long end = size;
        if (chapters.isEmpty()) {
            ChapterEntry chunk = part(size, index);
            start = chunk.start;
            end = chunk.end;
        } else {
            ChapterEntry ch = chapters.get(index);
            if (ch.start < 0) {
                long slice = Math.max(1024L, size / chapters.size());
                start = index * slice;
                if (index + 1 < chapters.size()) end = Math.min(size, start + slice);
            } else {
                start = ch.start;
                if (ch.end > start) {
                    end = Math.min(size, ch.end);
                } else if (index + 1 < chapters.size() && chapters.get(index + 1).start > start) {
                    end = Math.min(size, chapters.get(index + 1).start);
                }
            }
        }
        if (start >= end) return "";
        long cut = Math.min(end, start + MAX_BYTES);
        start = start == lastCut ? lastBoundary : boundary(start, 0);
        end = boundary(cut, start);
        lastCut = cut;
        lastBoundary = end;
        byte[] bytes = new byte[(int) (end - start)];
        file.seek(start);
        file.readFully(bytes);
        return decode(bytes, charset, start == 0);
    }

    // DAV distributes the original. Reproduce the native normalized body
    // off to the side and verify it before replacing a working cache.
    static void normalize(java.io.File original, java.io.File dest, String expected) throws Exception {
        try (RandomAccessFile f = new RandomAccessFile(original, "r")) {
            byte[] sample = new byte[(int) Math.min(SAMPLE, f.length())];
            f.readFully(sample);
            Charset first = detect(sample, f.length() == sample.length);
            java.util.Set<Charset> choices = new java.util.LinkedHashSet<>(
                    java.util.Arrays.asList(first, UTF_8, GB18030, UTF_16LE, UTF_16BE));
            for (Charset cs : choices) {
                java.security.MessageDigest hash = java.security.MessageDigest.getInstance("SHA-256");
                try (java.io.Reader in = new java.io.BufferedReader(new java.io.InputStreamReader(
                             new java.io.FileInputStream(original), cs.newDecoder()));
                     java.io.Writer out = new java.io.BufferedWriter(new java.io.OutputStreamWriter(
                             new java.security.DigestOutputStream(new java.io.FileOutputStream(dest), hash), UTF_8))) {
                    boolean cr = false, initial = true;
                    for (int ch; (ch = in.read()) >= 0;) {
                        if (Thread.currentThread().isInterrupted()) throw new IOException("已取消取书");
                        boolean skip = initial && ch == 0xfeff || cr && ch == '\n';
                        initial = false;
                        cr = ch == '\r';
                        if (!skip) out.write(cr || ch == '\f' ? '\n' : ch);
                    }
                } catch (java.nio.charset.CharacterCodingException invalid) {
                    continue;
                }
                StringBuilder hex = new StringBuilder();
                for (byte b : hash.digest()) hex.append(String.format("%02x", b & 255));
                if (expected.equals(hex.toString())) return;
            }
        }
        throw new IOException("正文与 Kindle 目录不匹配，请重新取书");
    }

    static String decode(byte[] bytes) {
        if (bytes == null || bytes.length == 0) return "";
        return decode(bytes, detect(bytes, true), true);
    }

    private static String decode(byte[] bytes, Charset charset, boolean first) {
        String text = new String(bytes, charset);
        return first && text.startsWith("\ufeff") ? text.substring(1) : text;
    }

    private static Charset detect(byte[] bytes, boolean complete) {
        if (bytes.length >= 2) {
            int signature = ((bytes[0] & 255) << 8) | (bytes[1] & 255);
            if (signature == 0xfffe) return UTF_16LE;
            if (signature == 0xfeff) return UTF_16BE;
            if (signature == 0xefbb && bytes.length >= 3 && (bytes[2] & 255) == 0xbf) return UTF_8;
        }

        // Without a BOM, ASCII runs and line breaks have a zero high byte in UTF-16.
        int le = 0, be = 0, leLines = 0, beLines = 0;
        for (int i = 0; i + 1 < bytes.length; i += 2) {
            if (bytes[i + 1] == 0 && printable(bytes[i])) {
                le++;
                if (bytes[i] == '\n') leLines++;
            }
            if (bytes[i] == 0 && printable(bytes[i + 1])) {
                be++;
                if (bytes[i + 1] == '\n') beLines++;
            }
        }
        // Common characters such as 一 (U+4E00) also contain a zero, on the opposite side.
        if (leLines >= 2 && beLines == 0) return UTF_16LE;
        if (beLines >= 2 && leLines == 0) return UTF_16BE;
        if (le >= 3 && le > be * 3) return UTF_16LE;
        if (be >= 3 && be > le * 3) return UTF_16BE;

        // Ignore an unfinished character at the sample edge. A few bad bytes
        // amid valid UTF-8 should not turn the rest of the book into GB18030.
        CharsetDecoder decoder = UTF_8.newDecoder();
        ByteBuffer input = ByteBuffer.wrap(bytes);
        CharBuffer chars = CharBuffer.allocate(bytes.length);
        int bad = 0;
        while (input.hasRemaining()) {
            CoderResult result = decoder.decode(input, chars, complete);
            if (!result.isError()) break;
            input.position(input.position() + result.length());
            if (++bad > bytes.length / 8) return GB18030;
        }
        if (bad == 0) return UTF_8;
        int good = 0;
        chars.flip();
        while (chars.hasRemaining()) {
            if (chars.get() >= 128) good++;
        }
        return good >= bad * 8 ? UTF_8 : GB18030;
    }

    private static boolean printable(byte b) {
        return b == '\n' || b == '\r' || b == '\t' || (b >= 32 && b < 127);
    }

    // Round both ends forward so a split character belongs to the earlier chapter exactly once.
    private long boundary(long pos, long lowerBound) throws IOException {
        if (pos <= lowerBound) return lowerBound;
        if (pos >= size) return size;
        if (charset == UTF_8) {
            file.seek(pos);
            for (int i = 0; i < 3 && pos < size && (file.read() & 0xc0) == 0x80; i++) pos++;
            return pos;
        }
        if (charset == GB18030) return gbBoundary(pos, lowerBound);
        pos += pos & 1;
        if (pos + 2 <= size) {
            file.seek(pos);
            char unit = file.readChar();
            if (charset == UTF_16LE) unit = Character.reverseBytes(unit);
            if (Character.isLowSurrogate(unit)) pos += 2;
        }
        return pos;
    }

    // A GB trail byte can itself look like a lead byte. Walk from a known
    // boundary (usually the preceding newline), including four-byte sequences.
    private long gbBoundary(long pos, long lowerBound) throws IOException {
        byte[] block = new byte[4096];
        long anchor = pos;
        while (anchor > lowerBound) {
            int n = (int) Math.min(anchor - lowerBound, block.length);
            file.seek(anchor - n);
            file.readFully(block, 0, n);
            int i = n;
            while (i > 0 && (block[i - 1] < 0 || digit(block[i - 1]))) i--;
            anchor -= n - i;
            if (i > 0) break;
        }
        while (anchor < pos) {
            file.seek(anchor);
            int n = (int) Math.min(size - anchor, block.length);
            file.readFully(block, 0, n);
            int i = 0;
            while (anchor + i < pos && i + 1 < n) {
                if (block[i] >= 0) i++;
                else i += digit(block[i + 1]) ? 4 : 2;
            }
            anchor += i;
        }
        return Math.min(anchor, size);
    }

    private static boolean digit(byte b) {
        return b >= '0' && b <= '9';
    }
}
