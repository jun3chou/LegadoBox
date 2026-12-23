package cn.legadobox.companion;

import static org.junit.Assert.*;

import cn.legadobox.companion.reader.LocalBookEngine;
import cn.legadobox.companion.reader.ReaderModels.CachedBookMeta;
import cn.legadobox.companion.reader.ReaderModels.ChapterEntry;
import cn.legadobox.companion.reader.ReaderModels.ReadingProgress;
import java.io.File;
import java.nio.charset.Charset;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.Arrays;
import java.util.List;
import org.junit.Rule;
import org.junit.Test;
import org.junit.rules.TemporaryFolder;

public class TxtReaderTest {
    @Rule public TemporaryFolder tmp = new TemporaryFolder();

    private CachedBookMeta meta(File file, ChapterEntry... chapters) {
        return new CachedBookMeta("id", "TXT", "", "txt", "book.txt", file.length(), "", false,
                Arrays.asList(chapters), null, null, null, false, false, 0, 0);
    }

    private void verify(File file, CachedBookMeta book, int index, String expected, String keyword)
            throws Exception {
        String html = LocalBookEngine.loadChapter(book, file, index).html;
        assertEquals(LocalBookEngine.txtToParagraphHtml(expected), html);
        List<LocalBookEngine.SearchMatch> hits = LocalBookEngine.searchBook(book, file, keyword, 10);
        assertEquals(1, hits.size());
        assertEquals(index, hits.get(0).chapterIndex);
        assertTrue(hits.get(0).snippet.contains(keyword));
        assertFalse(hits.get(0).snippet.contains("�"));
    }

    @Test public void utf16ChineseCopyrightPageWithAndWithoutBom() throws Exception {
        String page = "图书在版编目（CIP）数据\r\nISBN 978-0-00-000000-0\r\nCopyright © 2011";
        for (Charset charset : Arrays.asList(StandardCharsets.UTF_16LE, StandardCharsets.UTF_16BE)) {
            for (String bom : Arrays.asList("", "\ufeff")) {
                File file = tmp.newFile();
                byte[] raw = (bom + page).getBytes(charset);
                Files.write(file.toPath(), raw);
                verify(file, meta(file, new ChapterEntry(0, "卷一", "", 0, raw.length, raw.length)),
                        0, page, "在版编目");
                assertEquals(page, LocalBookEngine.decodeTxtBytes(raw));
            }
        }
    }

    @Test public void noBomChineseTextWithManyZeroLowBytes() throws Exception {
        String page = "第一章\r\n一行中文\r\n又一行中文";
        for (Charset charset : Arrays.asList(StandardCharsets.UTF_16LE, StandardCharsets.UTF_16BE)) {
            assertEquals(page, LocalBookEngine.decodeTxtBytes(page.getBytes(charset)));
        }
    }

    @Test public void utf8ReplacementCharacterAndSampleEdge() throws Exception {
        assertEquals("字�", LocalBookEngine.decodeTxtBytes("字�".getBytes(StandardCharsets.UTF_8)));
        File file = tmp.newFile();
        String page = "A".repeat(16383) + "部分中文";
        Files.write(file.toPath(), page.getBytes(StandardCharsets.UTF_8));
        verify(file, meta(file), 0, page, "部分中文");
    }

    @Test public void longGbkParagraphWithNoExplicitChapterOffsets() throws Exception {
        File file = tmp.newFile();
        String first = "A" + "中".repeat(4096) + "甲";
        String second = "乙" + "文".repeat(4096);
        Files.write(file.toPath(), (first + second).getBytes(Charset.forName("GBK")));
        CachedBookMeta book = meta(file, new ChapterEntry(0, "上", "", -1, -1, 0),
                new ChapterEntry(1, "下", "", -1, -1, 0));
        verify(file, book, 0, first, "甲");
        verify(file, book, 1, second, "乙");
    }

    @Test public void utf8ChunkInsideChineseCharacter() throws Exception {
        File file = tmp.newFile();
        String first = "开头" + "中".repeat(10920) + "界";
        String second = "后续正文";
        Files.write(file.toPath(), (first + second).getBytes(StandardCharsets.UTF_8));
        verify(file, meta(file), 1, second, "后续");
        verify(file, meta(file), 0, first, "开头");
    }

    @Test public void missingTxtIndexExposesAllReadablePartsWithoutChangingCache() throws Exception {
        File file = tmp.newFile();
        int chunk = 32 * 1024;
        String first = "开头" + "中".repeat(10920) + "界";
        String middle = "A".repeat(chunk - 1);
        String last = "后续正文";
        Files.write(file.toPath(), (first + middle + last).getBytes(StandardCharsets.UTF_8));
        CachedBookMeta book = meta(file);
        List<ChapterEntry> parts = LocalBookEngine.readingChapters(file, book.format, book.chapters);
        assertTrue(book.chapters.isEmpty());
        assertEquals(3, parts.size());
        assertArrayEquals(new long[]{chunk, chunk, last.getBytes(StandardCharsets.UTF_8).length},
                LocalBookEngine.computeChapterWeights(file, book.format, parts));
        for (int i = 0; i < parts.size(); i++) {
            ChapterEntry entry = parts.get(i);
            assertEquals(i, entry.index);
            assertEquals("第 " + (i + 1) + " 部分", entry.title);
            assertEquals(entry.title, LocalBookEngine.loadChapter(book, file, i).title);
        }
        verify(file, book, 0, first, "开头");
        assertEquals(LocalBookEngine.txtToParagraphHtml(middle), LocalBookEngine.loadChapter(book, file, 1).html);
        verify(file, book, 2, last, "后续");
        ReadingProgress pos = new ReadingProgress("1", 1, 0, "", false, 0);
        assertEquals(50, LocalBookEngine.computeWeightedProgress(file, book.format, book.chapters, pos).bookPct);
    }

    @Test public void missingIndexAtExactBoundaryAndExplicitChapters() throws Exception {
        File file = tmp.newFile();
        try (java.io.RandomAccessFile raf = new java.io.RandomAccessFile(file, "rw")) {
            raf.setLength(322L * 32 * 1024);
        }
        CachedBookMeta empty = meta(file);
        List<ChapterEntry> parts = LocalBookEngine.readingChapters(file, "txt", empty.chapters);
        assertEquals(322, parts.size());
        assertEquals(file.length(), parts.get(321).end);
        assertEquals("第 322 部分", LocalBookEngine.loadChapter(empty, file, 321).title);
        assertSame(empty.chapters, LocalBookEngine.readingChapters(file, "epub", empty.chapters));
        CachedBookMeta indexed = meta(file, new ChapterEntry(0, "原有目录", "", 0, 50000, 50000));
        assertSame(indexed.chapters, LocalBookEngine.readingChapters(file, "txt", indexed.chapters));
    }

    private void checkSplit(Charset charset, String bom, String first, String second, int cut) throws Exception {
        File file = tmp.newFile();
        Files.write(file.toPath(), (bom + first + second).getBytes(charset));
        CachedBookMeta book = meta(file, new ChapterEntry(0, "一", "", 0, cut, cut),
                new ChapterEntry(1, "二", "", cut, file.length(), file.length() - cut));
        verify(file, book, 1, second, second);
        verify(file, book, 0, first, first);
    }

    @Test public void utf8BomAndFourByteCharacter() throws Exception {
        checkSplit(StandardCharsets.UTF_8, "\ufeff", "前文𠀀", "后文", 11);
    }

    @Test public void utf16BothByteOrdersAndSurrogatePair() throws Exception {
        for (Charset charset : Arrays.asList(StandardCharsets.UTF_16LE, StandardCharsets.UTF_16BE)) {
            checkSplit(charset, "\ufeff", "甲𠀀", "第二章", 6);
            checkSplit(charset, "\ufeff", "甲乙", "第二章", 5);
        }
    }

    @Test public void gb18030SplitInsideTwoOrFourBytes() throws Exception {
        Charset gb = Charset.forName("GB18030");
        checkSplit(gb, "", "第一章", "第二章", 5);
        checkSplit(gb, "", "第一章𠀀", "第二章", 8);
    }

    @Test public void gbkChapterCanLookLikeValidUtf8() throws Exception {
        // C2 A1 is GBK 隆 and also valid UTF-8 for ¡.
        checkSplit(Charset.forName("GBK"), "", "第一章", "隆", 6);
    }

    @Test public void oneBrokenByteDoesNotChangeEncodingOfWholeChapter() throws Exception {
        File file = tmp.newFile();
        byte[] bytes = "开头中文正文阅读测试#后面还是正确的汉字".getBytes(StandardCharsets.UTF_8);
        bytes["开头中文正文阅读测试".getBytes(StandardCharsets.UTF_8).length] = (byte) 0xff;
        Files.write(file.toPath(), bytes);
        String html = LocalBookEngine.loadChapter(meta(file), file, 0).html;
        assertTrue(html.contains("开头中文正文阅读测试�后面还是正确的汉字"));
    }
}
