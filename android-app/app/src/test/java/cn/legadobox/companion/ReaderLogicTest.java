package cn.legadobox.companion;

import static org.junit.Assert.*;

import cn.legadobox.companion.model.DeviceModels.DiscoveredDevice;
import cn.legadobox.companion.reader.LocalBookEngine;
import cn.legadobox.companion.reader.LocalLibraryStore;
import cn.legadobox.companion.reader.ReaderModels.CachedBookMeta;
import cn.legadobox.companion.reader.ReaderModels.ChapterEntry;
import cn.legadobox.companion.reader.ReaderModels.ReaderAnnotation;
import cn.legadobox.companion.reader.ReaderModels.ReaderSettings;
import cn.legadobox.companion.reader.ReaderModels.ReadingProgress;
import cn.legadobox.companion.reader.ReaderModels.SyncResult;
import cn.legadobox.companion.reader.ReaderSyncManager;
import java.io.ByteArrayOutputStream;
import java.io.EOFException;
import java.io.File;
import java.io.FileOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.InterruptedIOException;
import java.io.OutputStream;
import java.net.InetAddress;
import java.net.ProtocolException;
import java.net.ServerSocket;
import java.net.Socket;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicInteger;
import java.nio.charset.Charset;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collections;
import java.util.List;
import java.util.zip.ZipEntry;
import java.util.zip.ZipOutputStream;
import org.json.JSONObject;
import org.junit.Rule;
import org.junit.Test;
import org.junit.rules.TemporaryFolder;

public class ReaderLogicTest {
    @Rule
    public TemporaryFolder tmp = new TemporaryFolder();

    @Test
    public void testLocalLibraryStoreCrudAndOfflineJson() throws Exception {
        LocalLibraryStore store = new LocalLibraryStore(tmp.newFolder("lib"));
        ReadingProgress base = new ReadingProgress("local://h1/0", 0, 10, "第一句", false, 100);
        CachedBookMeta meta = new CachedBookMeta(
                "b1", "测试书", "作者", "txt", "book.txt", 1024, "\"1024-1\"", false,
                Arrays.asList(
                        new ChapterEntry(0, "第一章", "", 0, 500, 500),
                        new ChapterEntry(1, "第二章", "", 500, 1024, 524)
                ),
                base, base, base, false, false, 100, 100
        );
        store.saveBookMeta("dev1", meta);
        File txt = store.getBookFile("dev1", "b1", "txt");
        Files.write(txt.toPath(), "内容".getBytes(StandardCharsets.UTF_8));

        store.saveLocalProgress("dev1", "b1", new ReadingProgress("local://h1/1", 1, 22, "第二章首句", false, 200));
        CachedBookMeta reloaded = store.getBookMeta("dev1", "b1");
        assertNotNull(reloaded);
        assertTrue(reloaded.progressDirty);
        assertEquals(1, reloaded.localProgress.chapterIndex);

        store.upsertAnnotation("dev1", "b1", new ReaderAnnotation("a1", "note", "local://h1/1", "引用", "想法", 0, 2, 201, false));
        assertEquals(1, store.getAnnotations("dev1", "b1").size());
        store.deleteAnnotation("dev1", "b1", "a1");
        assertTrue(store.getAnnotations("dev1", "b1").get(0).deleted);

        store.addReadingSeconds("dev1", "b1", 45);
        assertTrue(store.hasDirtyReadingTime("dev1", "b1"));

        JSONObject off = new JSONObject(store.buildOfflineLibraryJson("dev1"));
        JSONObject b1 = off.getJSONObject("books").getJSONObject("b1");
        assertEquals("测试书", b1.getString("name"));
        assertEquals(51, b1.getInt("progressPct"));
        assertTrue(b1.getBoolean("dirty"));

        // Settings persistence + legacy JSON compatibility
        cn.legadobox.companion.reader.ReaderModels.ReaderSettings custom =
                new cn.legadobox.companion.reader.ReaderModels.ReaderSettings(
                        "dark", 22, 1.9, 26, "system-serif", "curl", false, true, false, "linen", true);
        store.saveSettings(custom);
        cn.legadobox.companion.reader.ReaderModels.ReaderSettings loaded = store.getSettings();
        assertEquals("dark", loaded.theme);
        assertEquals("curl", loaded.pageMode);
        assertFalse(loaded.firstLineIndent);
        assertEquals("linen", loaded.paperStyle);
        assertTrue(loaded.tapLeftNext);

        cn.legadobox.companion.reader.ReaderModels.ReaderSettings legacy =
                cn.legadobox.companion.reader.ReaderModels.ReaderSettings.fromJson(
                        new JSONObject("{\"theme\":\"sepia\",\"fontSize\":20}"));
        assertEquals("sepia", legacy.theme);
        assertEquals("paged", legacy.pageMode);
        assertTrue(legacy.firstLineIndent);
        assertEquals("pure", legacy.paperStyle);
        assertFalse(legacy.tapLeftNext);
    }

    @Test
    public void testLocalBookEngineTxtAndEpub() throws Exception {
        // 1. GB18030 TXT slicing
        File txt = tmp.newFile("gbk.txt");
        String s1 = "第一章正文\n";
        String s2 = "第二章中文测试\n";
        byte[] b1 = s1.getBytes(Charset.forName("GB18030"));
        byte[] b2 = s2.getBytes(Charset.forName("GB18030"));
        try (FileOutputStream fos = new FileOutputStream(txt)) {
            fos.write(b1);
            fos.write(b2);
        }
        CachedBookMeta txtMeta = new CachedBookMeta(
                "t1", "TXT书", "", "txt", "gbk.txt", txt.length(), "", false,
                Arrays.asList(
                        new ChapterEntry(0, "一", "", 0, b1.length, b1.length),
                        new ChapterEntry(1, "二", "", b1.length, b1.length + b2.length, b2.length)
                ),
                null, null, null, false, false, 0, 0
        );
        LocalBookEngine.ChapterContent ch2 = LocalBookEngine.loadChapter(txtMeta, txt, 1);
        assertTrue(ch2.html.contains("第二章中文测试"));

        // 2. EPUB relative resource rewrite & script stripping
        File epub = tmp.newFile("book.epub");
        try (ZipOutputStream zos = new ZipOutputStream(new FileOutputStream(epub))) {
            zos.putNextEntry(new ZipEntry("OEBPS/Text/ch1.xhtml"));
            zos.write("<html><body><script>alert(1)</script><p>正文<a href=\"notes.xhtml#fn1\">[1]</a></p><img src=\"../Images/pic.png\"/></body></html>".getBytes(StandardCharsets.UTF_8));
            zos.closeEntry();
            zos.putNextEntry(new ZipEntry("OEBPS/Images/pic.png"));
            zos.write(new byte[]{1, 2, 3, 4});
            zos.closeEntry();
        }
        CachedBookMeta epubMeta = new CachedBookMeta(
                "e1", "EPUB书", "", "epub", "book.epub", epub.length(), "", false,
                Collections.singletonList(new ChapterEntry(0, "一", "OEBPS/Text/ch1.xhtml", -1, -1, 100)),
                null, null, null, false, false, 0, 0
        );
        LocalBookEngine.ChapterContent ech = LocalBookEngine.loadChapter(epubMeta, epub, 0);
        assertFalse(ech.html.contains("<script"));
        assertTrue(ech.html.contains("https://reader.local/book-res/OEBPS/Images/pic.png"));
        assertTrue(ech.html.contains("https://reader.local/book-res/OEBPS/Text/notes.xhtml#fn1"));
        assertArrayEquals(new byte[]{1, 2, 3, 4}, LocalBookEngine.openEpubResource(epub, "OEBPS/Images/pic.png"));
    }

    @Test
    public void testEpubResourcePercentAndSpacesDecodingSafety() throws Exception {
        File epub = tmp.newFile("pct_space.epub");
        byte[] imgBytes = new byte[]{9, 8, 7, 6, 5};
        try (ZipOutputStream zos = new ZipOutputStream(new FileOutputStream(epub))) {
            zos.putNextEntry(new ZipEntry("OEBPS/images/100% cover.png"));
            zos.write(imgBytes);
            zos.closeEntry();
        }
        // Decoded path (as returned by Android Uri.getPath()) must not throw IllegalArgumentException on '%'.
        assertArrayEquals(imgBytes, LocalBookEngine.openEpubResourceDecoded(epub, "OEBPS/images/100% cover.png"));
        // Even raw unencoded '%' passed to openEpubResource should gracefully fall back without throwing.
        assertArrayEquals(imgBytes, LocalBookEngine.openEpubResource(epub, "OEBPS/images/100% cover.png"));
        // URL-encoded path passed to openEpubResource should decode cleanly.
        assertArrayEquals(imgBytes, LocalBookEngine.openEpubResource(epub, "OEBPS/images/100%25%20cover.png"));
    }

    @Test
    public void testReaderSyncManagerEncodesNonAsciiClientNameHeader() throws Exception {
        LocalLibraryStore store = new LocalLibraryStore(tmp.newFolder("cn_lib"));
        ReaderSyncManager mgr = new ReaderSyncManager(store, "phone-cn", "小米 14");

        final String[] capturedClientName = { "" };
        final ServerSocket ss = new ServerSocket(0, 50, InetAddress.getByName("127.0.0.1"));
        Thread srv = new Thread(() -> {
            try (Socket s = ss.accept()) {
                InputStream is = s.getInputStream();
                ByteArrayOutputStream hdrBuf = new ByteArrayOutputStream();
                int b, p1 = 0, p2 = 0, p3 = 0;
                while ((b = is.read()) != -1) {
                    hdrBuf.write(b);
                    if (p3 == '\r' && p2 == '\n' && p1 == '\r' && b == '\n') break;
                    p3 = p2; p2 = p1; p1 = b;
                }
                String hdrText = new String(hdrBuf.toByteArray(), StandardCharsets.UTF_8);
                for (String line : hdrText.split("\r\n")) {
                    if (line.toLowerCase().startsWith("x-legadobox-client-name:")) {
                        capturedClientName[0] = line.substring("x-legadobox-client-name:".length()).trim();
                    }
                }
                OutputStream os = s.getOutputStream();
                byte[] out = "{\"ok\":false,\"error\":\"test\"}".getBytes(StandardCharsets.UTF_8);
                os.write(("HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: " + out.length + "\r\nConnection: close\r\n\r\n").getBytes(StandardCharsets.UTF_8));
                os.write(out);
                os.flush();
            } catch (Exception ignored) {
            }
        });
        srv.setDaemon(true);
        srv.start();
        try {
            DiscoveredDevice dev = new DiscoveredDevice();
            dev.deviceId = "dev-cn";
            dev.ip = "127.0.0.1";
            dev.port = ss.getLocalPort();
            mgr.cacheBookFromKindle(dev, "tok", "b1");
            assertEquals("%E5%B0%8F%E7%B1%B3%2014", capturedClientName[0]);
        } finally {
            ss.close();
        }
    }

    @Test
    public void testReaderSyncManagerCacheConflictAndLegadoRunning() throws Exception {
        LocalLibraryStore store = new LocalLibraryStore(tmp.newFolder("sync_lib"));
        ReaderSyncManager mgr = new ReaderSyncManager(store, "phone-test", "TestPhone");

        final String[] remoteProg = {
                "{\"chapter\":\"local://h1/0\",\"chapterIndex\":0,\"offset\":10,\"context\":\"原句\",\"finished\":false,\"updatedAt\":100}"
        };
        final boolean[] running = { false };
        final boolean[] legacy409 = { false };
        final int[] syncCalls = { 0 };

        final ServerSocket ss = new ServerSocket(0, 50, InetAddress.getByName("127.0.0.1"));
        Thread srvThread = new Thread(() -> {
            while (!ss.isClosed()) {
                try (Socket s = ss.accept()) {
                    InputStream is = s.getInputStream();
                    ByteArrayOutputStream hdrBuf = new ByteArrayOutputStream();
                    int b, prev1 = 0, prev2 = 0, prev3 = 0;
                    while ((b = is.read()) != -1) {
                        hdrBuf.write(b);
                        if (prev3 == '\r' && prev2 == '\n' && prev1 == '\r' && b == '\n') break;
                        prev3 = prev2; prev2 = prev1; prev1 = b;
                    }
                    String hdrText = new String(hdrBuf.toByteArray(), StandardCharsets.UTF_8);
                    String[] hdrLines = hdrText.split("\r\n");
                    if (hdrLines.length == 0) continue;
                    String reqLine = hdrLines[0];
                    int contentLen = 0;
                    String ifNoneMatch = "";
                    for (int i = 1; i < hdrLines.length; i++) {
                        String line = hdrLines[i];
                        String low = line.toLowerCase();
                        if (low.startsWith("content-length:")) contentLen = Integer.parseInt(line.substring(15).trim());
                        if (low.startsWith("if-none-match:")) ifNoneMatch = line.substring(14).trim();
                    }
                    if (contentLen > 0) {
                        byte[] bodyBuf = new byte[contentLen];
                        int read = 0;
                        while (read < contentLen) {
                            int r = is.read(bodyBuf, read, contentLen - read);
                            if (r < 0) break;
                            read += r;
                        }
                    }
                    OutputStream os = s.getOutputStream();
                    if (reqLine.contains("/api/reader/bundle")) {
                        String resp = "{\"ok\":true,\"format\":\"txt\",\"fileName\":\"b.txt\",\"fileSize\":6,\"fileEtag\":\"\\\"6-1\\\"\",\"legadoRunning\":"
                                + running[0] + ",\"book\":{\"id\":\"b1\",\"name\":\"同步书\",\"author\":\"作者\",\"progressPct\":24},"
                                + "\"chapters\":[{\"index\":0,\"title\":\"第一章\",\"start\":0,\"end\":6},{\"index\":1,\"title\":\"第二章\",\"start\":6,\"end\":12}],"
                                + "\"progress\":" + remoteProg[0] + ",\"annotations\":[],\"fonts\":[]}";
                        byte[] out = resp.getBytes(StandardCharsets.UTF_8);
                        os.write(("HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: " + out.length + "\r\nConnection: close\r\n\r\n").getBytes(StandardCharsets.UTF_8));
                        os.write(out);
                    } else if (reqLine.contains("/api/reader/file")) {
                        if ("\"6-1\"".equals(ifNoneMatch)) {
                            os.write("HTTP/1.1 304 Not Modified\r\nConnection: close\r\n\r\n".getBytes(StandardCharsets.UTF_8));
                        } else {
                            byte[] out = "abcdef".getBytes(StandardCharsets.UTF_8);
                            os.write(("HTTP/1.1 200 OK\r\nContent-Length: " + out.length + "\r\nConnection: close\r\n\r\n").getBytes(StandardCharsets.UTF_8));
                            os.write(out);
                        }
                    } else if (reqLine.contains("/api/reader/sync")) {
                        syncCalls[0]++;
                        if (running[0] && legacy409[0]) {
                            byte[] out = "{\"ok\":false,\"code\":\"legado_running\",\"error\":\"运行中\"}".getBytes(StandardCharsets.UTF_8);
                            os.write(("HTTP/1.1 409 Conflict\r\nContent-Type: application/json\r\nContent-Length: " + out.length + "\r\nConnection: close\r\n\r\n").getBytes(StandardCharsets.UTF_8));
                            os.write(out);
                        } else {
                            byte[] out = ("{\"ok\":true,\"legadoRunning\":" + running[0] + ",\"progress\":{\"chapter\":\"local://h1/1\",\"chapterIndex\":1,\"offset\":5,\"context\":\"新\",\"updatedAt\":300},\"annotations\":[],\"readingTimeDeltaSec\":60}").getBytes(StandardCharsets.UTF_8);
                            os.write(("HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: " + out.length + "\r\nConnection: close\r\n\r\n").getBytes(StandardCharsets.UTF_8));
                            os.write(out);
                        }
                    }
                    os.flush();
                } catch (Exception ignored) {
                }
            }
        });
        srvThread.setDaemon(true);
        srvThread.start();
        try {
            DiscoveredDevice dev = new DiscoveredDevice();
            dev.deviceId = "dev1";
            dev.ip = "127.0.0.1";
            dev.port = ss.getLocalPort();

            ReaderSyncManager.CacheResult cr = mgr.cacheBookFromKindle(dev, "tok", "b1");
            assertTrue(cr.ok);
            assertNotNull(store.getBookFileIfPresent("dev1", "b1"));

            assertEquals(24, new JSONObject(store.buildOfflineLibraryJson("dev1"))
                    .getJSONObject("books").getJSONObject("b1").getInt("progressPct"));

            // Advance local AND remote to trigger conflict
            store.saveLocalProgress("dev1", "b1", new ReadingProgress("local://h1/1", 1, 5, "新", false, 200));
            remoteProg[0] = "{\"chapter\":\"local://h1/0\",\"chapterIndex\":0,\"offset\":99,\"context\":\"远端\",\"finished\":false,\"updatedAt\":210}";

            SyncResult conflictRes = mgr.syncBookWithKindle(dev, "tok", "b1", null);
            assertFalse(conflictRes.ok);
            assertNotNull(conflictRes.conflict);

            // Backward compatibility: older server returning 409 legado_running
            running[0] = true;
            legacy409[0] = true;
            SyncResult runningRes = mgr.syncBookWithKindle(dev, "tok", "b1", "local");
            assertFalse(runningRes.ok);
            assertTrue(runningRes.legadoRunning);

            // Live sync succeeds against updated server returning 200 OK + legadoRunning=true
            legacy409[0] = false;
            SyncResult liveRes = mgr.syncBookWithKindle(dev, "tok", "b1", "local");
            assertTrue(liveRes.ok);
            assertTrue(liveRes.legadoRunning);
            assertEquals(2, syncCalls[0]);
            assertFalse(store.getBookMeta("dev1", "b1").progressDirty);

            assertEquals(92, new JSONObject(store.buildOfflineLibraryJson("dev1"))
                    .getJSONObject("books").getJSONObject("b1").getInt("progressPct"));

            // Read-only pull succeeds even while kindle-legado is running when local is clean
            running[0] = true;
            remoteProg[0] = "{\"chapter\":\"local://h1/1\",\"chapterIndex\":1,\"offset\":88,\"context\":\"Kindle新进度\",\"finished\":false,\"updatedAt\":400}";
            SyncResult pullWhileRunning = mgr.syncBookWithKindle(dev, "tok", "b1", null);
            assertTrue(pullWhileRunning.ok);
            assertTrue(pullWhileRunning.legadoRunning);
            assertEquals(2, syncCalls[0]);
            CachedBookMeta pulled = store.getBookMeta("dev1", "b1");
            assertEquals(1, pulled.localProgress.chapterIndex);
            assertEquals(88, pulled.localProgress.offset);
            assertEquals("Kindle新进度", pulled.localProgress.context);
            assertFalse(pulled.progressDirty);
            assertEquals(24, new JSONObject(store.buildOfflineLibraryJson("dev1"))
                    .getJSONObject("books").getJSONObject("b1").getInt("progressPct"));

        } finally {
            ss.close();
        }
    }

    @Test
    public void testComputeWeightedProgressEpubAndTxt() throws Exception {
        // 5 short frontmatter chapters + 1 long body chapter (index 5) + 1 trailing body chapter (index 6).
        // Naive chapter count at index 5 would report (5+1)*100/7 = 85%.
        File epub = tmp.newFile("weighted.epub");
        java.util.List<ChapterEntry> epubChs = new java.util.ArrayList<>();
        StringBuilder bodyA = new StringBuilder("<html><head><style>.x{color:red}</style></head><body><script>var a=1;</script><p>");
        StringBuilder plainTarget = new StringBuilder();
        for (int i = 0; i < 1000; i++) {
            String s = "呼兰河传正文句子。"; // 9 chars * 3 bytes = 27 bytes
            bodyA.append(s);
            plainTarget.append(s);
        }
        bodyA.append("</p></body></html>");
        byte[] ch5Bytes = bodyA.toString().getBytes(StandardCharsets.UTF_8);
        byte[] ch6Bytes = ("<html><body><p>" + plainTarget + "</p></body></html>").getBytes(StandardCharsets.UTF_8);
        byte[] tinyBytes = "<html><body><p>序</p></body></html>".getBytes(StandardCharsets.UTF_8);
        long plain5 = LocalBookEngine.stripXhtmlToPlainBytes(ch5Bytes);

        try (ZipOutputStream zos = new ZipOutputStream(new FileOutputStream(epub))) {
            for (int i = 0; i < 5; i++) {
                String p = "OEBPS/Text/front" + i + ".xhtml";
                zos.putNextEntry(new ZipEntry(p));
                zos.write(tinyBytes);
                zos.closeEntry();
                epubChs.add(new ChapterEntry(i, "序" + i, p, -1, -1, 0));
            }
            zos.putNextEntry(new ZipEntry("OEBPS/Text/ch5.xhtml"));
            zos.write(ch5Bytes);
            zos.closeEntry();
            epubChs.add(new ChapterEntry(5, "第二章", "OEBPS/Text/ch5.xhtml", -1, -1, 0));

            zos.putNextEntry(new ZipEntry("OEBPS/Text/ch6.xhtml"));
            zos.write(ch6Bytes);
            zos.closeEntry();
            epubChs.add(new ChapterEntry(6, "第三章", "OEBPS/Text/ch6.xhtml", -1, -1, 0));
        }

        // At ~30% into chapter 5, weighted book progress should be ~15-16%, nowhere near 85%.
        long off1 = Math.round(plain5 * 0.30);
        long off2 = Math.round(plain5 * 0.70);
        LocalBookEngine.ProgressEstimate e1 = LocalBookEngine.computeWeightedProgress(
                epub, "epub", epubChs, new ReadingProgress("local://h/5", 5, off1, "甲", false, 1));
        LocalBookEngine.ProgressEstimate e2 = LocalBookEngine.computeWeightedProgress(
                epub, "epub", epubChs, new ReadingProgress("local://h/5", 5, off2, "乙", false, 2));

        assertTrue("expected weighted bookPct around 15-25%, got " + e1.bookPct, e1.bookPct >= 14 && e1.bookPct <= 25);
        assertEquals(30, e1.chapterPct);
        assertEquals(70, e2.chapterPct);
        assertTrue(e2.bookPct > e1.bookPct);
        assertTrue(e2.chapterPct != e1.chapterPct);

        // TXT metadata-weighted check
        List<ChapterEntry> txtChs = Arrays.asList(
                new ChapterEntry(0, "序", "", 0, 100, 100),
                new ChapterEntry(1, "正文", "", 100, 1100, 1000)
        );
        LocalBookEngine.ProgressEstimate te = LocalBookEngine.computeWeightedProgress(
                null, "txt", txtChs, new ReadingProgress("local://t/1", 1, 500, "中", false, 3));
        assertEquals(55, te.bookPct);
        assertEquals(50, te.chapterPct);

        // Fallback when metadata lacks paths and sizes
        List<ChapterEntry> bareChs = Arrays.asList(
                new ChapterEntry(0, "一", "", -1, -1, 0),
                new ChapterEntry(1, "二", "", -1, -1, 0),
                new ChapterEntry(2, "三", "", -1, -1, 0),
                new ChapterEntry(3, "四", "", -1, -1, 0)
        );
        LocalBookEngine.ProgressEstimate fe = LocalBookEngine.computeWeightedProgress(
                null, "txt", bareChs, new ReadingProgress("local://b/1", 1, 123, "", false, 4));
        assertEquals(50, fe.bookPct);
        assertEquals(-1, fe.chapterPct);
    }

    @Test
    public void testSupersededRemotePreventsRollbackAfterLegadoStaleFlush() throws Exception {
        LocalLibraryStore store = new LocalLibraryStore(tmp.newFolder("stale_flush_lib"));
        ReaderSyncManager mgr = new ReaderSyncManager(store, "phone-stale", "Xiaomi 14");

        final String[] remoteProg = {
                "{\"chapter\":\"local://h1/0\",\"chapterIndex\":0,\"offset\":10,\"context\":\"原句\",\"finished\":false,\"updatedAt\":100}"
        };
        final String[] syncRespProg = {
                "{\"chapter\":\"local://h1/1\",\"chapterIndex\":1,\"offset\":5,\"context\":\"新句\",\"finished\":false,\"updatedAt\":300}"
        };
        final boolean[] running = { true };
        final int[] syncCalls = { 0 };

        final ServerSocket ss = new ServerSocket(0, 50, InetAddress.getByName("127.0.0.1"));
        Thread srv = new Thread(() -> {
            while (!ss.isClosed()) {
                try (Socket s = ss.accept()) {
                    InputStream is = s.getInputStream();
                    ByteArrayOutputStream hdrBuf = new ByteArrayOutputStream();
                    int b, p1 = 0, p2 = 0, p3 = 0;
                    while ((b = is.read()) != -1) {
                        hdrBuf.write(b);
                        if (p3 == '\r' && p2 == '\n' && p1 == '\r' && b == '\n') break;
                        p3 = p2; p2 = p1; p1 = b;
                    }
                    String hdrText = new String(hdrBuf.toByteArray(), StandardCharsets.UTF_8);
                    String[] hdrLines = hdrText.split("\r\n");
                    if (hdrLines.length == 0) continue;
                    String reqLine = hdrLines[0];
                    int contentLen = 0;
                    for (int i = 1; i < hdrLines.length; i++) {
                        String line = hdrLines[i];
                        if (line.toLowerCase().startsWith("content-length:")) {
                            contentLen = Integer.parseInt(line.substring(15).trim());
                        }
                    }
                    if (contentLen > 0) {
                        byte[] buf = new byte[contentLen];
                        int read = 0;
                        while (read < contentLen) {
                            int r = is.read(buf, read, contentLen - read);
                            if (r < 0) break;
                            read += r;
                        }
                    }
                    OutputStream os = s.getOutputStream();
                    if (reqLine.contains("/api/reader/bundle")) {
                        String resp = "{\"ok\":true,\"format\":\"txt\",\"fileName\":\"b.txt\",\"fileSize\":6,\"fileEtag\":\"\\\"6-1\\\"\",\"legadoRunning\":"
                                + running[0] + ",\"book\":{\"id\":\"b1\",\"name\":\"呼兰河传\",\"author\":\"萧红\"},"
                                + "\"chapters\":[{\"index\":0,\"title\":\"第一章\",\"start\":0,\"end\":120},{\"index\":1,\"title\":\"第二章\",\"start\":120,\"end\":240}],"
                                + "\"progress\":" + remoteProg[0] + ",\"annotations\":[],\"fonts\":[]}";
                        byte[] out = resp.getBytes(StandardCharsets.UTF_8);
                        os.write(("HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: " + out.length + "\r\nConnection: close\r\n\r\n").getBytes(StandardCharsets.UTF_8));
                        os.write(out);
                    } else if (reqLine.contains("/api/reader/file")) {
                        byte[] out = "abcdef".getBytes(StandardCharsets.UTF_8);
                        os.write(("HTTP/1.1 200 OK\r\nContent-Length: " + out.length + "\r\nConnection: close\r\n\r\n").getBytes(StandardCharsets.UTF_8));
                        os.write(out);
                    } else if (reqLine.contains("/api/reader/sync")) {
                        syncCalls[0]++;
                        String resp = "{\"ok\":true,\"legadoRunning\":" + running[0]
                                + ",\"progress\":" + syncRespProg[0]
                                + ",\"annotations\":[],\"readingTimeDeltaSec\":0}";
                        byte[] out = resp.getBytes(StandardCharsets.UTF_8);
                        os.write(("HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: " + out.length + "\r\nConnection: close\r\n\r\n").getBytes(StandardCharsets.UTF_8));
                        os.write(out);
                    }
                    os.flush();
                } catch (Exception ignored) {
                }
            }
        });
        srv.setDaemon(true);
        srv.start();
        try {
            DiscoveredDevice dev = new DiscoveredDevice();
            dev.deviceId = "dev-stale";
            dev.ip = "127.0.0.1";
            dev.port = ss.getLocalPort();

            assertTrue(mgr.cacheBookFromKindle(dev, "tok", "b1").ok);
            store.saveLocalProgress("dev-stale", "b1", new ReadingProgress("local://h1/1", 1, 5, "新句", false, 200));
            remoteProg[0] = "{\"chapter\":\"local://h1/0\",\"chapterIndex\":0,\"offset\":99,\"context\":\"旧位置\",\"finished\":false,\"updatedAt\":210}";

            // Resolve conflict choosing local while kindle-legado is running.
            SyncResult resolved = mgr.syncBookWithKindle(dev, "tok", "b1", "local");
            assertTrue(resolved.ok);
            assertEquals(1, syncCalls[0]);
            CachedBookMeta afterResolve = store.getBookMeta("dev-stale", "b1");
            assertNotNull(afterResolve.supersededRemote);
            assertEquals(0, afterResolve.supersededRemote.chapterIndex);
            assertEquals(99, afterResolve.supersededRemote.offset);

            // Simulate Kindle exiting open reading page and flushing stale (ch=0, offset=99) back.
            SyncResult reSync = mgr.syncBookWithKindle(dev, "tok", "b1", null);
            assertTrue(reSync.ok);
            assertNull(reSync.conflict);
            assertEquals(2, syncCalls[0]);
            assertTrue("expected stale-flush restore message, got: " + reSync.message,
                    reSync.message.contains("已自动恢复手机进度"));
            CachedBookMeta afterResync = store.getBookMeta("dev-stale", "b1");
            assertEquals(1, afterResync.localProgress.chapterIndex);
            assertEquals(5, afterResync.localProgress.offset);
            assertNotNull(afterResync.supersededRemote);

            // Now Kindle genuinely reads forward to (ch=1, offset=42); phone should pull and clear supersededRemote.
            remoteProg[0] = "{\"chapter\":\"local://h1/1\",\"chapterIndex\":1,\"offset\":42,\"context\":\"Kindle前进\",\"finished\":false,\"updatedAt\":500}";
            SyncResult pullForward = mgr.syncBookWithKindle(dev, "tok", "b1", null);
            assertTrue(pullForward.ok);
            assertEquals(2, syncCalls[0]);
            CachedBookMeta afterPull = store.getBookMeta("dev-stale", "b1");
            assertEquals(1, afterPull.localProgress.chapterIndex);
            assertEquals(42, afterPull.localProgress.offset);
            assertNull(afterPull.supersededRemote);
        } finally {
            ss.close();
        }
    }

    @Test
    public void testPushOnlyExitSyncSkipsCleanAndNeverPullsRemote() throws Exception {
        LocalLibraryStore store = new LocalLibraryStore(tmp.newFolder("pushonly_lib"));
        ReaderSyncManager mgr = new ReaderSyncManager(store, "phone-po", "Xiaomi 14");

        final String[] remoteProg = {
                "{\"chapter\":\"local://h1/0\",\"chapterIndex\":0,\"offset\":10,\"context\":\"原句\",\"finished\":false,\"updatedAt\":100}"
        };
        final int[] httpCalls = { 0 };
        final int[] syncCalls = { 0 };

        final ServerSocket ss = new ServerSocket(0, 50, InetAddress.getByName("127.0.0.1"));
        Thread srv = new Thread(() -> {
            while (!ss.isClosed()) {
                try (Socket s = ss.accept()) {
                    httpCalls[0]++;
                    InputStream is = s.getInputStream();
                    ByteArrayOutputStream hdrBuf = new ByteArrayOutputStream();
                    int b, p1 = 0, p2 = 0, p3 = 0;
                    while ((b = is.read()) != -1) {
                        hdrBuf.write(b);
                        if (p3 == '\r' && p2 == '\n' && p1 == '\r' && b == '\n') break;
                        p3 = p2; p2 = p1; p1 = b;
                    }
                    String hdrText = new String(hdrBuf.toByteArray(), StandardCharsets.UTF_8);
                    String[] hdrLines = hdrText.split("\r\n");
                    if (hdrLines.length == 0) continue;
                    String reqLine = hdrLines[0];
                    int contentLen = 0;
                    for (int i = 1; i < hdrLines.length; i++) {
                        String line = hdrLines[i];
                        if (line.toLowerCase().startsWith("content-length:")) {
                            contentLen = Integer.parseInt(line.substring(15).trim());
                        }
                    }
                    if (contentLen > 0) {
                        byte[] buf = new byte[contentLen];
                        int read = 0;
                        while (read < contentLen) {
                            int r = is.read(buf, read, contentLen - read);
                            if (r < 0) break;
                            read += r;
                        }
                    }
                    OutputStream os = s.getOutputStream();
                    if (reqLine.contains("/api/reader/bundle")) {
                        String resp = "{\"ok\":true,\"format\":\"txt\",\"fileName\":\"b.txt\",\"fileSize\":6,\"fileEtag\":\"\\\"6-1\\\"\",\"legadoRunning\":true,"
                                + "\"book\":{\"id\":\"b1\",\"name\":\"测试\",\"author\":\"作者\"},"
                                + "\"chapters\":[{\"index\":0,\"title\":\"第一章\",\"start\":0,\"end\":100}],"
                                + "\"progress\":" + remoteProg[0] + ",\"annotations\":[],\"fonts\":[]}";
                        byte[] out = resp.getBytes(StandardCharsets.UTF_8);
                        os.write(("HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: " + out.length + "\r\nConnection: close\r\n\r\n").getBytes(StandardCharsets.UTF_8));
                        os.write(out);
                    } else if (reqLine.contains("/api/reader/file")) {
                        byte[] out = "abcdef".getBytes(StandardCharsets.UTF_8);
                        os.write(("HTTP/1.1 200 OK\r\nContent-Length: " + out.length + "\r\nConnection: close\r\n\r\n").getBytes(StandardCharsets.UTF_8));
                        os.write(out);
                    } else if (reqLine.contains("/api/reader/sync")) {
                        syncCalls[0]++;
                        String resp = "{\"ok\":true,\"legadoRunning\":true,\"progress\":" + remoteProg[0]
                                + ",\"annotations\":[],\"readingTimeDeltaSec\":30}";
                        byte[] out = resp.getBytes(StandardCharsets.UTF_8);
                        os.write(("HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: " + out.length + "\r\nConnection: close\r\n\r\n").getBytes(StandardCharsets.UTF_8));
                        os.write(out);
                    }
                    os.flush();
                } catch (Exception ignored) {
                }
            }
        });
        srv.setDaemon(true);
        srv.start();
        try {
            DiscoveredDevice dev = new DiscoveredDevice();
            dev.deviceId = "dev-po";
            dev.ip = "127.0.0.1";
            dev.port = ss.getLocalPort();

            assertTrue(mgr.cacheBookFromKindle(dev, "tok", "b1").ok);
            int callsAfterCache = httpCalls[0];

            // Remote moved, local is completely clean -> pushOnly makes 0 HTTP requests and keeps local.
            remoteProg[0] = "{\"chapter\":\"local://h1/0\",\"chapterIndex\":0,\"offset\":77,\"context\":\"远端\",\"finished\":false,\"updatedAt\":200}";
            SyncResult cleanExit = mgr.syncBookWithKindle(dev, "tok", "b1", null, true);
            assertTrue(cleanExit.ok);
            assertEquals(callsAfterCache, httpCalls[0]);
            assertEquals(10, store.getBookMeta("dev-po", "b1").localProgress.offset);

            // Only reading time is dirty while remote differs -> pushOnly posts readingTime, clears dirty, never drags localProgress to 77.
            AtomicInteger confirmed = new AtomicInteger();
            store.setTimeListener((id, day, seconds) -> confirmed.addAndGet((int) seconds));
            store.addReadingSeconds("dev-po", "b1", 30);
            assertTrue(store.hasDirtyReadingTime("dev-po", "b1"));
            SyncResult timeExit = mgr.syncBookWithKindle(dev, "tok", "b1", null, true);
            assertTrue(timeExit.ok);
            assertEquals(30, confirmed.get());
            assertEquals(1, syncCalls[0]);
            assertFalse(store.hasDirtyReadingTime("dev-po", "b1"));
            CachedBookMeta afterTime = store.getBookMeta("dev-po", "b1");
            assertEquals(10, afterTime.localProgress.offset);
            assertEquals(10, afterTime.baseProgress.offset);
            assertEquals(77, afterTime.remoteProgress.offset);

            // Backgrounding, opening again and automatic reconnection must
            // all respect the user's choice to keep a look-back local.
            store.saveLocalProgress("dev-po", "b1",
                    new ReadingProgress("local://h1/0", 0, 1, "回看", false, 250, true));
            int before = httpCalls[0];
            assertTrue(mgr.syncBookWithKindle(dev, "tok", "b1", null, true).ok);
            assertTrue(mgr.syncBookWithKindle(dev, "tok", "b1", null).ok);
            assertEquals(before, httpCalls[0]);
            assertEquals(1, store.getBookMeta("dev-po", "b1").localProgress.offset);
            assertTrue(store.getBookMeta("dev-po", "b1").localProgress.localOnly);
            assertTrue(mgr.syncBookWithKindle(dev, "tok", "b1", "remote").ok);
            assertEquals(77, store.getBookMeta("dev-po", "b1").localProgress.offset);
            assertFalse(store.getBookMeta("dev-po", "b1").localProgress.localOnly);
        } finally {
            ss.close();
        }
    }

    @Test
    public void testComputeChapterWeightsAndSearchBookEpubAndTxt() throws Exception {
        // EPUB weights + search
        File epub = tmp.newFile("search_weight.epub");
        List<ChapterEntry> epubChs = new ArrayList<>();
        byte[] front = "<html><body><p>封面页</p></body></html>".getBytes(StandardCharsets.UTF_8);
        byte[] ch1 = "<html><body><p>祖父的大花园里有很多花，蝴蝶飞来飞去。</p><p>还有观音粉可以划门。</p></body></html>".getBytes(StandardCharsets.UTF_8);
        byte[] ch2 = "<html><body><p>呼兰河传的冬天下着大雪，观音粉也不见了。</p></body></html>".getBytes(StandardCharsets.UTF_8);
        try (ZipOutputStream zos = new ZipOutputStream(new FileOutputStream(epub))) {
            zos.putNextEntry(new ZipEntry("OEBPS/cover.xhtml"));
            zos.write(front);
            zos.closeEntry();
            epubChs.add(new ChapterEntry(0, "封面", "OEBPS/cover.xhtml", -1, -1, 0));

            zos.putNextEntry(new ZipEntry("OEBPS/ch1.xhtml"));
            zos.write(ch1);
            zos.closeEntry();
            epubChs.add(new ChapterEntry(1, "第一章", "OEBPS/ch1.xhtml", -1, -1, 0));

            zos.putNextEntry(new ZipEntry("OEBPS/ch2.xhtml"));
            zos.write(ch2);
            zos.closeEntry();
            epubChs.add(new ChapterEntry(2, "第二章", "OEBPS/ch2.xhtml", -1, -1, 0));
        }

        long[] weights = LocalBookEngine.computeChapterWeights(epub, "epub", epubChs);
        assertEquals(3, weights.length);
        assertTrue(weights[1] > weights[0]);
        assertTrue(weights[2] > weights[0]);

        CachedBookMeta epubMeta = new CachedBookMeta(
                "b_ep", "呼兰河传", "萧红", "epub", epub.getName(),
                epub.length(), "etag", false, epubChs,
                new ReadingProgress("", 0, 0, "", false, 0),
                new ReadingProgress("", 0, 0, "", false, 0),
                new ReadingProgress("", 0, 0, "", false, 0),
                false, false, 0, 0
        );
        List<LocalBookEngine.SearchMatch> epubHits = LocalBookEngine.searchBook(epubMeta, epub, "观音粉", 20);
        assertEquals(2, epubHits.size());
        assertEquals(1, epubHits.get(0).chapterIndex);
        assertEquals("第一章", epubHits.get(0).chapterTitle);
        assertTrue(epubHits.get(0).snippet.contains("观音粉"));
        assertEquals(2, epubHits.get(1).chapterIndex);
        assertTrue(epubHits.get(1).offset > 0);

        // TXT weights + search
        File txt = tmp.newFile("search_weight.txt");
        byte[] part0 = "前言短内容\n".getBytes(StandardCharsets.UTF_8);
        byte[] part1 = "正文里面提到呼兰河和祖父的故事，非常动人。\n".getBytes(StandardCharsets.UTF_8);
        try (FileOutputStream fos = new FileOutputStream(txt)) {
            fos.write(part0);
            fos.write(part1);
        }
        List<ChapterEntry> txtChs = Arrays.asList(
                new ChapterEntry(0, "序", "", 0, part0.length, part0.length),
                new ChapterEntry(1, "正文", "", part0.length, part0.length + part1.length, part1.length)
        );
        long[] tWeights = LocalBookEngine.computeChapterWeights(txt, "txt", txtChs);
        assertEquals(part0.length, tWeights[0]);
        assertEquals(part1.length, tWeights[1]);

        CachedBookMeta txtMeta = new CachedBookMeta(
                "b_tx", "测试", "作者", "txt", txt.getName(),
                txt.length(), "etag2", false, txtChs,
                new ReadingProgress("", 0, 0, "", false, 0),
                new ReadingProgress("", 0, 0, "", false, 0),
                new ReadingProgress("", 0, 0, "", false, 0),
                false, false, 0, 0
        );
        List<LocalBookEngine.SearchMatch> txtHits = LocalBookEngine.searchBook(txtMeta, txt, "祖父", 10);
        assertEquals(1, txtHits.size());
        assertEquals(1, txtHits.get(0).chapterIndex);
        assertTrue(txtHits.get(0).snippet.contains("祖父"));
    }

    @Test
    public void testFriendlyNetworkErrorHidesIpAddress() throws Exception {
        String connMsg = ReaderSyncManager.formatFriendlyError(
                new java.net.ConnectException("failed to connect to /192.168.31.151 (port 9527) from /192.168.31.2: connect failed: EHOSTUNREACH"));
        assertFalse("must not leak IP address: " + connMsg, connMsg.contains("192.168"));
        assertTrue(connMsg.contains("离线"));

        String timeoutMsg = ReaderSyncManager.formatFriendlyError(
                new java.net.SocketTimeoutException("failed to connect to /10.0.0.5 (port 9527) after 2500ms"));
        assertFalse("must not leak IP address: " + timeoutMsg, timeoutMsg.contains("10.0.0.5"));
        assertTrue(timeoutMsg.contains("离线"));

        String genericIpMsg = ReaderSyncManager.formatFriendlyError(
                new RuntimeException("unexpected error from 192.168.1.9:9527"));
        assertFalse("must not leak IP address: " + genericIpMsg, genericIpMsg.contains("192.168.1.9"));

        LocalLibraryStore store = new LocalLibraryStore(tmp.newFolder("offline_msg_lib"));
        CachedBookMeta meta = new CachedBookMeta(
                "b1", "离线书", "作者", "txt", "b1.txt", 10, "e1", false,
                Arrays.asList(new ChapterEntry(0, "第一章", "", 0, 10, 10)),
                new ReadingProgress("local://h/0", 0, 0, "", false, 1),
                new ReadingProgress("local://h/0", 0, 0, "", false, 1),
                new ReadingProgress("local://h/0", 0, 0, "", false, 1),
                false, false, 1, 1
        );
        store.saveBookMeta("dev-off", meta);
        ReaderSyncManager mgr = new ReaderSyncManager(store, "phone-off", "Xiaomi 14");

        SyncResult noIpRes = mgr.syncBookWithKindle(null, "tok", "b1", null);
        assertFalse(noIpRes.ok);
        assertTrue(noIpRes.unreachable);
        assertTrue(noIpRes.message.contains("离线"));
    }

    @Test
    public void readerDisplaySettingsRoundTripAndMigrate() throws Exception {
        ReaderSettings old = ReaderSettings.fromJson(new JSONObject().put("fontFamily", "my-font.ttf")
                .put("theme", "green").put("fontSize", 23));
        assertEquals("my-font.ttf", old.fontFamily);
        assertEquals(23, old.fontSize);
        assertEquals("green", old.theme);
        assertEquals("normal", old.turnSpeed);
        assertEquals("landscape", old.chapterStyle);
        assertTrue(old.motion && old.haptic);
        assertFalse(old.showLine);

        ReaderSettings updated = ReaderSettings.fromJson(old.toJson()
                .put("theme", "dusk").put("pageMode", "instant").put("chapterStyle", "plain")
                .put("turnSpeed", "fast").put("showLine", true).put("motion", false).put("haptic", false));
        ReaderSettings reopened = ReaderSettings.fromJson(updated.toJson());
        assertEquals("black", reopened.theme);
        assertEquals("instant", reopened.pageMode);
        assertEquals("plain", reopened.chapterStyle);
        assertEquals("fast", reopened.turnSpeed);
        assertTrue(reopened.showLine);
        assertFalse(reopened.motion);
        assertFalse(reopened.haptic);
    }

    @Test
    public void readerGestureSettingsAreIndependentAndDefaultOn() throws Exception {
        String[] keys = {"pullBookmark", "pinchFont", "swipeProgress", "twoTapNight"};
        for (String disabled : keys) {
            JSONObject previous = ReaderSettings.fromJson(new JSONObject()).toJson();
            assertTrue(previous.getBoolean(disabled));
            JSONObject restored = ReaderSettings.fromJson(previous.put(disabled, false)).toJson();
            for (String key : keys) assertEquals(!key.equals(disabled), restored.getBoolean(key));
        }
    }

    @Test
    public void verticalMarginDefaultsAndBoundsSurviveRestart() throws Exception {
        JSONObject old = new JSONObject().put("marginH", 31);
        assertEquals(8, ReaderSettings.defaults().marginTop);
        assertEquals(8, ReaderSettings.fromJson(old).marginBottom);
        ReaderSettings legacy = ReaderSettings.fromJson(old.put("marginV", 19));
        assertEquals(19, legacy.marginTop);
        assertEquals(19, legacy.marginBottom);
        assertFalse(legacy.toJson().has("marginV"));
        ReaderSettings changed = ReaderSettings.fromJson(old.put("marginTop", 101).put("marginBottom", 0));
        ReaderSettings reopened = ReaderSettings.fromJson(changed.toJson());
        assertEquals(101, reopened.marginTop);
        assertEquals(0, reopened.marginBottom);
        assertEquals(31, reopened.marginH);
        ReaderSettings bounded = ReaderSettings.fromJson(old.put("marginTop", -1).put("marginBottom", 999));
        assertEquals(0, bounded.marginTop);
        assertEquals(120, bounded.marginBottom);
    }

    @Test
    public void customTypographyAndParagraphSpacingSurviveRestart() throws Exception {
        ReaderSettings legacy = ReaderSettings.fromJson(new JSONObject());
        assertTrue(legacy.paragraphSpacing);
        assertEquals(-1, legacy.activeType);
        JSONObject data = legacy.toJson().put("activeType", 1).put("paragraphSpacing", false).put("fontWeight", 550);
        data.getJSONArray("customTypes").put(1, new JSONObject().put("fontWeight", 550)
                .put("paragraphSpacing", false).put("fontFamily", "custom.ttf"));
        ReaderSettings settings = ReaderSettings.fromJson(ReaderSettings.fromJson(data).toJson());
        assertEquals(1, settings.activeType);
        assertEquals(550, settings.fontWeight);
        assertFalse(settings.paragraphSpacing);
        assertTrue(settings.toJson().getJSONArray("customTypes").isNull(0));
        assertEquals("custom.ttf", settings.toJson().getJSONArray("customTypes").getJSONObject(1).getString("fontFamily"));
        assertEquals(-1, ReaderSettings.fromJson(data.put("activeType", 0)).activeType);
    }

    @Test
    public void readerDirectionAndLayoutAreIndependentAndBackwardCompatible() throws Exception {
        JSONObject data = new JSONObject();
        ReaderSettings legacy = ReaderSettings.fromJson(data);
        assertEquals("system", legacy.screenDirection);
        assertEquals("spread", legacy.landscapeLayout);
        for (String direction : new String[]{"system", "portrait", "left", "right"}) {
            for (String layout : new String[]{"single", "spread"}) {
                data.put("screenDirection", direction).put("landscapeLayout", layout).put("pageMode", "curl");
                ReaderSettings saved = ReaderSettings.fromJson(ReaderSettings.fromJson(data).toJson());
                assertEquals(direction, saved.screenDirection);
                assertEquals(layout, saved.landscapeLayout);
                assertEquals("curl", saved.pageMode);
            }
        }
        ReaderSettings bad = ReaderSettings.fromJson(data.put("screenDirection", "bad").put("landscapeLayout", "bad"));
        assertEquals("system", bad.screenDirection);
        assertEquals("spread", bad.landscapeLayout);
    }

    @Test
    public void testReaderSettingsFollowSystemDarkSerialization() throws Exception {
        ReaderSettings s = new ReaderSettings("sepia", 21, 1.9, 24, "system-serif", "curl", false, true, false, "linen", true, true, true, false, false, false, 500);
        ReaderSettings parsed = ReaderSettings.fromJson(s.toJson());
        assertTrue(parsed.followSystemDark);
        assertTrue(parsed.bionicReading);
        assertFalse(parsed.showTopStatus);
        assertFalse(parsed.showClock);
        assertFalse(parsed.showProgress);
        assertEquals(500, parsed.fontWeight);
        assertEquals("sepia", parsed.theme);
        assertEquals("curl", parsed.pageMode);
        assertTrue(parsed.tapLeftNext);

        ReaderSettings def = ReaderSettings.fromJson(new org.json.JSONObject("{}"));
        assertFalse(def.followSystemDark);
        assertFalse(def.bionicReading);
        assertTrue(def.showTopStatus);
        assertTrue(def.showClock);
        assertTrue(def.showProgress);
        assertEquals(400, def.fontWeight);
    }

    @Test
    public void testBionicChineseAnchoringAndSample() {
        String text = "据说这花园，从前是一个果园。祖母喜欢吃果子就种了果园。Hello world";
        java.util.List<int[]> tokens = new ArrayList<>();
        String[] words = {"据说", "这", "花园", "，", "从前", "是", "一个", "果园", "。", "祖母", "喜欢", "吃", "果子", "就", "种了", "果园", "。", "Hello", " ", "world"};
        int pos = 0;
        for (String w : words) {
            tokens.add(new int[]{pos, pos + w.length()});
            pos += w.length();
        }
        String ranges = cn.legadobox.companion.reader.ReaderBionicHelper.computeRangesFromTokens(text, tokens);
        String sample = cn.legadobox.companion.reader.ReaderBionicHelper.extractSample(text, ranges, 10);
        // Should bold whole Chinese words with rhythmic spacing, skip stopwords ("一个") and aspect verbs ("种了"), and bold English prefixes
        assertTrue("sample was: " + sample, sample.contains("据说"));
        assertFalse("should space after 据说: " + sample, sample.contains("花园"));
        assertTrue("sample was: " + sample, sample.contains("从前"));
        assertTrue("sample was: " + sample, sample.contains("果园"));
        assertTrue("sample was: " + sample, sample.contains("祖母"));
        assertTrue("sample was: " + sample, sample.contains("果子"));
        assertFalse("should skip 一个: " + sample, sample.contains("一个"));
        assertFalse("should skip 种了: " + sample, sample.contains("种了"));
        assertTrue("sample was: " + sample, sample.contains("Hel"));
        assertTrue("sample was: " + sample, sample.contains("wor"));
    }

    @Test
    public void testIsNetworkUnreachableCoversEofAndProtocolDrops() {
        assertTrue(ReaderSyncManager.isNetworkUnreachable(new EOFException("unexpected end of stream")));
        assertTrue(ReaderSyncManager.isNetworkUnreachable(new ProtocolException("Unexpected status line")));
        assertTrue(ReaderSyncManager.isNetworkUnreachable(new InterruptedIOException("timeout")));
        assertTrue(ReaderSyncManager.isNetworkUnreachable(new IOException("broken pipe")));
        assertTrue(ReaderSyncManager.isNetworkUnreachable(new IOException("Connection reset by peer")));
        assertFalse(ReaderSyncManager.isNetworkUnreachable(new IOException("HTTP 500 internal error")));
    }

    @Test
    public void testSyncRetriesTransient409BusyButNotLegadoRunning() throws Exception {
        LocalLibraryStore store = new LocalLibraryStore(tmp.newFolder("retry_409_lib"));
        ReaderSyncManager mgr = new ReaderSyncManager(store, "phone-retry", "TestPhone");
        mgr.setBusyRetryDelaysMs(10L, 10L);

        final AtomicInteger syncCalls = new AtomicInteger(0);
        final AtomicInteger mode = new AtomicInteger(0); // 0=busy-then-ok, 1=legado_running
        final String[] remoteProg = {
                "{\"chapter\":\"local://h1/0\",\"chapterIndex\":0,\"offset\":10,\"context\":\"原句\",\"finished\":false,\"updatedAt\":100}"
        };

        final ServerSocket ss = new ServerSocket(0, 50, InetAddress.getByName("127.0.0.1"));
        Thread srvThread = new Thread(() -> {
            while (!ss.isClosed()) {
                try (Socket s = ss.accept()) {
                    String reqLine = readHttpRequestDiscardBody(s.getInputStream());
                    if (reqLine == null) continue;
                    OutputStream os = s.getOutputStream();
                    if (reqLine.contains("/api/reader/bundle")) {
                        String rp;
                        synchronized (remoteProg) {
                            rp = remoteProg[0];
                        }
                        writeHttpJson(os, 200, "{\"ok\":true,\"format\":\"txt\",\"fileName\":\"b.txt\",\"fileSize\":6,\"fileEtag\":\"\\\"6-1\\\"\",\"legadoRunning\":false,\"book\":{\"id\":\"b1\",\"name\":\"重试书\",\"author\":\"作者\"},\"chapters\":[{\"index\":0,\"title\":\"第一章\",\"start\":0,\"end\":6}],\"progress\":" + rp + ",\"annotations\":[],\"fonts\":[]}");
                    } else if (reqLine.contains("/api/reader/file")) {
                        byte[] out = "abcdef".getBytes(StandardCharsets.UTF_8);
                        os.write(("HTTP/1.1 200 OK\r\nContent-Length: " + out.length + "\r\nConnection: close\r\n\r\n").getBytes(StandardCharsets.UTF_8));
                        os.write(out);
                    } else if (reqLine.contains("/api/reader/sync")) {
                        int n = syncCalls.incrementAndGet();
                        if (mode.get() == 0 && n == 1) {
                            writeHttpJson(os, 409, "{\"ok\":false,\"error\":\"后台正忙（正在更新或导入），请稍后再试\"}");
                        } else if (mode.get() == 1) {
                            writeHttpJson(os, 409, "{\"ok\":false,\"code\":\"legado_running\",\"error\":\"运行中\"}");
                        } else {
                            String next = "{\"chapter\":\"local://h1/0\",\"chapterIndex\":0,\"offset\":25,\"context\":\"新句\",\"finished\":false,\"updatedAt\":200}";
                            synchronized (remoteProg) {
                                remoteProg[0] = next;
                            }
                            writeHttpJson(os, 200, "{\"ok\":true,\"legadoRunning\":false,\"progress\":" + next + ",\"annotations\":[],\"readingTimeDeltaSec\":0}");
                        }
                    }
                    os.flush();
                } catch (Exception ignored) {
                }
            }
        });
        srvThread.setDaemon(true);
        srvThread.start();
        try {
            DiscoveredDevice dev = new DiscoveredDevice();
            dev.deviceId = "dev-retry";
            dev.ip = "127.0.0.1";
            dev.port = ss.getLocalPort();

            assertTrue(mgr.cacheBookFromKindle(dev, "tok", "b1").ok);

            store.saveLocalProgress("dev-retry", "b1", new ReadingProgress("local://h1/0", 0, 25, "新句", false, 200));
            SyncResult retryRes = mgr.syncBookWithKindle(dev, "tok", "b1", null);
            assertTrue(retryRes.ok);
            assertEquals(2, syncCalls.get());

            syncCalls.set(0);
            mode.set(1);
            store.saveLocalProgress("dev-retry", "b1", new ReadingProgress("local://h1/0", 0, 40, "再读", false, 300));
            SyncResult runningRes = mgr.syncBookWithKindle(dev, "tok", "b1", null);
            assertFalse(runningRes.ok);
            assertTrue(runningRes.legadoRunning);
            assertEquals(1, syncCalls.get());
        } finally {
            ss.close();
        }
    }

    @Test
    public void testConcurrentSyncSameBookSerializesAndAvoidsOverlap() throws Exception {
        LocalLibraryStore store = new LocalLibraryStore(tmp.newFolder("concurrent_sync_lib"));
        ReaderSyncManager mgr1 = new ReaderSyncManager(store, "phone-c", "TestPhone");
        ReaderSyncManager mgr2 = new ReaderSyncManager(store, "phone-c", "TestPhone");
        mgr1.setBusyRetryDelaysMs();
        mgr2.setBusyRetryDelaysMs();

        final AtomicInteger inFlightSync = new AtomicInteger(0);
        final AtomicInteger maxConcurrentSync = new AtomicInteger(0);
        final AtomicInteger totalPostSyncCalls = new AtomicInteger(0);
        final String[] remoteProg = {
                "{\"chapter\":\"local://h1/0\",\"chapterIndex\":0,\"offset\":10,\"context\":\"原句\",\"finished\":false,\"updatedAt\":100}"
        };

        final ServerSocket ss = new ServerSocket(0, 50, InetAddress.getByName("127.0.0.1"));
        Thread srvThread = new Thread(() -> {
            while (!ss.isClosed()) {
                try {
                    final Socket s = ss.accept();
                    Thread worker = new Thread(() -> {
                        try (Socket sock = s) {
                            String reqLine = readHttpRequestDiscardBody(sock.getInputStream());
                            if (reqLine == null) return;
                            OutputStream os = sock.getOutputStream();
                            if (reqLine.contains("/api/reader/bundle")) {
                                String rp;
                                synchronized (remoteProg) {
                                    rp = remoteProg[0];
                                }
                                writeHttpJson(os, 200, "{\"ok\":true,\"format\":\"txt\",\"fileName\":\"b.txt\",\"fileSize\":6,\"fileEtag\":\"\\\"6-1\\\"\",\"legadoRunning\":false,\"book\":{\"id\":\"b1\",\"name\":\"并发书\",\"author\":\"作者\"},\"chapters\":[{\"index\":0,\"title\":\"第一章\",\"start\":0,\"end\":6}],\"progress\":" + rp + ",\"annotations\":[],\"fonts\":[]}");
                            } else if (reqLine.contains("/api/reader/file")) {
                                byte[] out = "abcdef".getBytes(StandardCharsets.UTF_8);
                                os.write(("HTTP/1.1 200 OK\r\nContent-Length: " + out.length + "\r\nConnection: close\r\n\r\n").getBytes(StandardCharsets.UTF_8));
                                os.write(out);
                            } else if (reqLine.contains("/api/reader/sync")) {
                                totalPostSyncCalls.incrementAndGet();
                                int cur = inFlightSync.incrementAndGet();
                                maxConcurrentSync.accumulateAndGet(cur, Math::max);
                                try {
                                    if (cur > 1) {
                                        writeHttpJson(os, 409, "{\"ok\":false,\"error\":\"后台正忙（正在更新或导入），请稍后再试\"}");
                                    } else {
                                        Thread.sleep(150);
                                        String nextProg = "{\"chapter\":\"local://h1/0\",\"chapterIndex\":0,\"offset\":30,\"context\":\"新句\",\"finished\":false,\"updatedAt\":250}";
                                        synchronized (remoteProg) {
                                            remoteProg[0] = nextProg;
                                        }
                                        writeHttpJson(os, 200, "{\"ok\":true,\"legadoRunning\":false,\"progress\":" + nextProg + ",\"annotations\":[],\"readingTimeDeltaSec\":0}");
                                    }
                                } finally {
                                    inFlightSync.decrementAndGet();
                                }
                            }
                            os.flush();
                        } catch (Exception ignored) {
                        }
                    });
                    worker.setDaemon(true);
                    worker.start();
                } catch (Exception ignored) {
                }
            }
        });
        srvThread.setDaemon(true);
        srvThread.start();
        try {
            DiscoveredDevice dev = new DiscoveredDevice();
            dev.deviceId = "dev-concurrent";
            dev.ip = "127.0.0.1";
            dev.port = ss.getLocalPort();

            assertTrue(mgr1.cacheBookFromKindle(dev, "tok", "b1").ok);
            store.saveLocalProgress("dev-concurrent", "b1", new ReadingProgress("local://h1/0", 0, 30, "新句", false, 250));

            final CountDownLatch startLatch = new CountDownLatch(1);
            final SyncResult[] results = new SyncResult[2];
            Thread tA = new Thread(() -> {
                try {
                    startLatch.await();
                    results[0] = mgr1.syncBookWithKindle(dev, "tok", "b1", null, true);
                } catch (InterruptedException e) {
                    Thread.currentThread().interrupt();
                }
            });
            Thread tB = new Thread(() -> {
                try {
                    startLatch.await();
                    results[1] = mgr2.syncBookWithKindle(dev, "tok", "b1", null, false);
                } catch (InterruptedException e) {
                    Thread.currentThread().interrupt();
                }
            });
            tA.start();
            tB.start();
            startLatch.countDown();
            tA.join(TimeUnit.SECONDS.toMillis(5));
            tB.join(TimeUnit.SECONDS.toMillis(5));

            assertNotNull(results[0]);
            assertNotNull(results[1]);
            assertTrue("exit sync failed: " + results[0].message, results[0].ok);
            assertTrue("open sync failed: " + results[1].message, results[1].ok);
            assertEquals(1, maxConcurrentSync.get());
            assertEquals(1, totalPostSyncCalls.get());
        } finally {
            ss.close();
        }
    }

    @Test
    public void syncOnlyAcknowledgesSubmittedChanges() throws Exception {
        LocalLibraryStore store = new LocalLibraryStore(tmp.newFolder("snapshot"));
        ReaderSyncManager manager = new ReaderSyncManager(store, "phone", "Phone");
        DiscoveredDevice dev = new DiscoveredDevice();
        dev.deviceId = "d";
        dev.ip = "127.0.0.1";
        AtomicInteger confirmed = new AtomicInteger();
        store.setTimeListener((id, day, seconds) -> confirmed.addAndGet((int) seconds));
        StringBuilder body = new StringBuilder();
        AtomicInteger bundleCount = new AtomicInteger();
        String response = "{\"ok\":true,\"format\":\"txt\",\"fileSize\":4,\"fileEtag\":\"v1\","
                + "\"progress\":{\"chapter\":\"local://h/0\",\"chapterIndex\":0,\"offset\":10},"
                + "\"annotations\":[{\"id\":\"a\",\"chapter\":\"local://h/0\",\"quote\":\"A\",\"updatedAt\":123}]}";
        try (ServerSocket server = new ServerSocket(0, 4, InetAddress.getByName(dev.ip))) {
            dev.port = server.getLocalPort();
            java.util.concurrent.FutureTask<Void> requests = new java.util.concurrent.FutureTask<>(() -> {
                while (true) {
                    try (Socket socket = server.accept()) {
                        String line = readRequest(socket.getInputStream(), body);
                        OutputStream out = socket.getOutputStream();
                        if (line.contains("/reader/file")) {
                            writeHttpJson(out, 200, "book");
                        } else if (line.contains("/reader/bundle")) {
                            bundleCount.incrementAndGet();
                            writeHttpJson(out, 200, response);
                        } else if (line.contains("/reader/sync")) {
                            store.saveLocalProgress("d", "b", new ReadingProgress("local://h/0", 0, 90, "later", false, 200));
                            store.upsertAnnotation("d", "b", new ReaderAnnotation("c", "note", "local://h/0", "C", "later", 8, 9, 200, false));
                            store.addReadingSeconds("d", "b", 15);
                            writeHttpJson(out, 200, new JSONObject(response).put("readingTimeDeltaSec",30).toString());
                            return null;
                        }
                    }
                }
            });
            Thread worker = new Thread(requests);
            worker.setDaemon(true);
            worker.start();
            manager.autoPrecacheRecentBook(dev, "tok", "b");
            assertEquals(1, bundleCount.get());
            String clean = store.buildOfflineLibraryJson("d");
            assertSame(clean, store.buildOfflineLibraryJson("d"));
            store.upsertAnnotation("d", "b", new ReaderAnnotation("b", "note", "local://h/0", "B", "new", 3, 4, 150, false));
            store.addReadingSeconds("d", "b", 30);
            assertNotEquals(clean, store.buildOfflineLibraryJson("d"));
            SyncResult result = manager.syncBookWithKindle(dev, "tok", "b", null);
            requests.get(3, TimeUnit.SECONDS);
            assertTrue(result.message, result.ok);
            org.json.JSONArray changes = new JSONObject(body.toString()).getJSONArray("annotations");
            assertEquals(1, changes.length());
            assertEquals("b", changes.getJSONObject(0).getString("id"));
            assertEquals(90, store.getBookMeta("d", "b").localProgress.offset);
            assertTrue(store.getBookMeta("d", "b").annotationsDirty);
            assertEquals("c", store.getAnnotations("d", "b").get(2).id);
            assertEquals(30, confirmed.get());
            assertEquals(15, store.getPendingReadingSeconds("d", "b"));
            assertEquals(Collections.singletonList("b"), store.listPendingSyncBookIds("d"));
        }
    }

    @Test
    public void cacheRemovalKeepsDailyHighWaterMark() throws Exception {
        LocalLibraryStore store = new LocalLibraryStore(tmp.newFolder("time"));
        store.addReadingSeconds("d", "b", 60);
        store.clearReadingTimeDirty("d", "b");
        assertTrue(store.deleteCachedBook("d", "b"));
        store.addReadingSeconds("d", "b", 30);
        assertEquals(90L, (long) store.getBookReadingTime("d", "b").values().iterator().next());
        assertEquals(30L, store.getPendingReadingSeconds("d", "b"));
    }

    private static String readHttpRequestDiscardBody(InputStream is) throws IOException {
        return readRequest(is, null);
    }

    private static String readRequest(InputStream is, StringBuilder body) throws IOException {
        ByteArrayOutputStream hdrBuf = new ByteArrayOutputStream();
        int b, p1 = 0, p2 = 0, p3 = 0;
        while ((b = is.read()) != -1) {
            hdrBuf.write(b);
            if (p3 == '\r' && p2 == '\n' && p1 == '\r' && b == '\n') break;
            p3 = p2;
            p2 = p1;
            p1 = b;
        }
        String hdrText = new String(hdrBuf.toByteArray(), StandardCharsets.UTF_8);
        String[] hdrLines = hdrText.split("\r\n");
        if (hdrLines.length == 0 || hdrLines[0].isEmpty()) return null;
        int contentLen = 0;
        for (int i = 1; i < hdrLines.length; i++) {
            if (hdrLines[i].toLowerCase().startsWith("content-length:")) {
                contentLen = Integer.parseInt(hdrLines[i].substring(15).trim());
            }
        }
        if (contentLen > 0) {
            byte[] buf = new byte[contentLen];
            int read = 0;
            while (read < contentLen) {
                int r = is.read(buf, read, contentLen - read);
                if (r < 0) break;
                read += r;
            }
            if (body != null) body.append(new String(buf, 0, read, StandardCharsets.UTF_8));
        }
        return hdrLines[0];
    }

    @Test
    public void testExtractEpubCoverAndOfflineLibraryEnhancements() throws Exception {
        // 1. EPUB2 <meta name="cover" content="..."/>
        File epub2 = tmp.newFile("cover2.epub");
        byte[] fakeJpg = new byte[]{(byte) 0xff, (byte) 0xd8, (byte) 0xff, (byte) 0xe0, 1, 2, 3, 4};
        try (ZipOutputStream zos = new ZipOutputStream(new FileOutputStream(epub2))) {
            zos.putNextEntry(new ZipEntry("META-INF/container.xml"));
            zos.write("<container><rootfiles><rootfile full-path=\"OEBPS/content.opf\"/></rootfiles></container>".getBytes(StandardCharsets.UTF_8));
            zos.closeEntry();
            zos.putNextEntry(new ZipEntry("OEBPS/content.opf"));
            zos.write(("<package><metadata><meta content=\"c-img\" name=\"cover\"/></metadata>"
                    + "<manifest><item id=\"c-img\" href=\"images/front.jpg\" media-type=\"image/jpeg\"/></manifest></package>")
                    .getBytes(StandardCharsets.UTF_8));
            zos.closeEntry();
            zos.putNextEntry(new ZipEntry("OEBPS/images/front.jpg"));
            zos.write(fakeJpg);
            zos.closeEntry();
        }
        LocalBookEngine.CoverData c2 = LocalBookEngine.extractEpubCover(epub2);
        assertNotNull(c2);
        assertEquals("jpg", c2.ext);
        assertEquals(fakeJpg.length, c2.bytes.length);

        // 2. EPUB3 properties="cover-image"
        File epub3 = tmp.newFile("cover3.epub");
        byte[] fakePng = new byte[]{(byte) 0x89, 'P', 'N', 'G', 1, 2, 3};
        try (ZipOutputStream zos = new ZipOutputStream(new FileOutputStream(epub3))) {
            zos.putNextEntry(new ZipEntry("META-INF/container.xml"));
            zos.write("<container><rootfiles><rootfile full-path=\"OPS/pkg.opf\"/></rootfiles></container>".getBytes(StandardCharsets.UTF_8));
            zos.closeEntry();
            zos.putNextEntry(new ZipEntry("OPS/pkg.opf"));
            zos.write(("<package><manifest><item id=\"img1\" properties=\"cover-image\" href=\"pic.png\" media-type=\"image/png\"/></manifest></package>")
                    .getBytes(StandardCharsets.UTF_8));
            zos.closeEntry();
            zos.putNextEntry(new ZipEntry("OPS/pic.png"));
            zos.write(fakePng);
            zos.closeEntry();
        }
        LocalBookEngine.CoverData c3 = LocalBookEngine.extractEpubCover(epub3);
        assertNotNull(c3);
        assertEquals("png", c3.ext);
        assertEquals(fakePng.length, c3.bytes.length);

        // 3. LocalLibraryStore: ensureLocalCoverFile, touchBookOpened, pendingDays stats, deleteCachedBook/Font
        LocalLibraryStore store = new LocalLibraryStore(tmp.newFolder("offline_enh"));
        String devId = "dev-enh";
        File storedEpub = store.getBookFile(devId, "b_epub", "epub");
        storedEpub.getParentFile().mkdirs();
        try (FileOutputStream fos = new FileOutputStream(storedEpub);
             java.io.FileInputStream fis = new java.io.FileInputStream(epub2)) {
            byte[] buf = new byte[4096];
            int n;
            while ((n = fis.read(buf)) != -1) fos.write(buf, 0, n);
        }
        ReadingProgress p0 = new ReadingProgress("0", 0, 0, "开篇", false, 100);
        store.saveBookMeta(devId, new CachedBookMeta(
                "b_epub", "测试宣纸书", "作者甲", "epub", "book.epub", storedEpub.length(), "e1", false,
                Arrays.asList(new ChapterEntry(0, "第一章", "", 0, 10, 10)),
                p0, p0, p0, false, false, 100, 100
        ));
        store.touchBookOpened(devId, "b_epub");
        store.addReadingSeconds(devId, "b_epub", 125);

        File fontFile = new File(store.fontsDir(), "LXGW.ttf");
        fontFile.getParentFile().mkdirs();
        try (FileOutputStream fos = new FileOutputStream(fontFile)) {
            fos.write("fontbytes".getBytes(StandardCharsets.UTF_8));
        }
        store.saveFontIndex(Arrays.asList(new cn.legadobox.companion.reader.ReaderModels.CachedFont("LXGW.ttf", "霞鹜文楷", 9, 100, true)));

        org.json.JSONObject payload = new org.json.JSONObject(store.buildOfflineLibraryJson(devId));
        org.json.JSONObject bObj = payload.getJSONObject("books").getJSONObject("b_epub");
        assertTrue(bObj.getBoolean("hasLocalCover"));
        assertTrue(bObj.getLong("lastOpenedAt") > 0);
        assertEquals(125, bObj.getLong("pendingReadingSec"));
        assertTrue(bObj.getLong("localBytes") > 0);

        org.json.JSONObject stats = payload.getJSONObject("stats");
        assertEquals(1, stats.getInt("cachedBooksCount"));
        assertEquals(1, stats.getInt("dirtyBooksCount"));
        assertEquals("b_epub", stats.getString("recentBookId"));
        assertEquals(125, stats.getLong("pendingTodaySec"));
        assertEquals(125, stats.getLong("pendingWeekSec"));
        assertEquals(125, stats.getLong("pendingTotalSec"));
        assertEquals(1, stats.getInt("fontsCount"));
        assertEquals(9, stats.getLong("fontsBytes"));
        assertEquals(1, payload.getJSONArray("fonts").length());

        assertTrue(store.deleteCachedFont("LXGW.ttf"));
        assertNull(store.getFontFile("LXGW.ttf"));
        assertTrue(store.deleteCachedBook(devId, "b_epub"));
        assertTrue(store.listCachedBooks(devId).isEmpty());
        assertEquals(125L, (long) store.getBookReadingTime(devId, "b_epub").values().iterator().next());
    }

    @Test
    public void testAiConfigAndClientParsers() throws Exception {
        // 1. LocalLibraryStore AiConfig persistence
        LocalLibraryStore store = new LocalLibraryStore(tmp.newFolder("ai_cfg_test"));
        cn.legadobox.companion.reader.ReaderModels.AiConfig def = store.getAiConfig();
        assertFalse(def.isConfigured());
        assertEquals("deepseek", def.provider);

        cn.legadobox.companion.reader.ReaderModels.AiConfig saved = new cn.legadobox.companion.reader.ReaderModels.AiConfig(
                "qwen", "https://dashscope.aliyuncs.com/compatible-mode/v1/", "sk-test-123", "qwen-plus");
        store.saveAiConfig(saved);
        cn.legadobox.companion.reader.ReaderModels.AiConfig loaded = store.getAiConfig();
        assertTrue(loaded.isConfigured());
        assertEquals("qwen", loaded.provider);
        assertEquals("qwen-plus", loaded.model);
        assertEquals("sk-test-123", loaded.apiKey);

        // 2. ReaderAiClient URL normalization & SSE/error parsers
        assertEquals("https://api.deepseek.com/v1/chat/completions",
                cn.legadobox.companion.reader.ReaderAiClient.normalizeEndpoint("https://api.deepseek.com/v1/"));
        assertEquals("http://localhost:11434/v1/chat/completions",
                cn.legadobox.companion.reader.ReaderAiClient.normalizeEndpoint("http://localhost:11434"));
        assertEquals("https://example.com/custom/chat/completions",
                cn.legadobox.companion.reader.ReaderAiClient.normalizeEndpoint("https://example.com/custom/chat/completions"));
        assertEquals("你好",
                cn.legadobox.companion.reader.ReaderAiClient.extractDeltaContent("{\"choices\":[{\"delta\":{\"content\":\"你好\"}}]}"));
        assertEquals("完整回复",
                cn.legadobox.companion.reader.ReaderAiClient.extractDeltaContent("{\"choices\":[{\"message\":{\"content\":\"完整回复\"}}]}"));
        assertEquals("Invalid key",
                cn.legadobox.companion.reader.ReaderAiClient.extractErrorMessage(401, "{\"error\":{\"message\":\"Invalid key\"}}"));
        assertTrue(cn.legadobox.companion.reader.ReaderAiClient.extractErrorMessage(401, "").contains("401"));

        // 3. ReaderLookupClient parsers
        List<cn.legadobox.companion.reader.ReaderLookupClient.GlossEntry> yList =
                cn.legadobox.companion.reader.ReaderLookupClient.parseYoudaoSuggestJson(
                        "{\"data\":{\"entries\":[{\"entry\":\"serendipity\",\"explain\":\"n. 意外发现珍奇事物的本领\"}]}}");
        assertEquals(1, yList.size());
        assertEquals("serendipity", yList.get(0).entry);

        cn.legadobox.companion.reader.ReaderLookupClient.FreeDictResult fd =
                cn.legadobox.companion.reader.ReaderLookupClient.parseFreeDictJson(
                        "[{\"phonetics\":[{\"text\":\"/ˌsɛrənˈdɪpɪti/\"}],\"meanings\":[{\"partOfSpeech\":\"noun\",\"definitions\":[{\"definition\":\"A fortunate discovery.\"}]}]}]");
        assertEquals("/ˌsɛrənˈdɪpɪti/", fd.phonetic);
        assertEquals(1, fd.defs.size());

        cn.legadobox.companion.reader.ReaderLookupClient.BaikeResult bk =
                cn.legadobox.companion.reader.ReaderLookupClient.parseBaiduBaikeJson(
                        "{\"title\":\"宣纸\",\"desc\":\"中国传统手工纸\",\"abstract\":\"宣纸产自安徽泾县。\"}");
        assertNotNull(bk);
        assertEquals("宣纸", bk.title);
        assertTrue(bk.summary.contains("泾县"));
        assertEquals("宣纸", cn.legadobox.companion.reader.ReaderLookupClient.cleanQuery("「宣纸」"));
    }

    @Test
    public void editableActionItemDetectionAllowsPasteAndCutOnly() {
        assertTrue(cn.legadobox.companion.reader.ReaderActivity.isEditableActionItem(
                android.R.id.paste, '\0', "粘贴", "粘贴", "剪切", "粘贴为纯文本"));
        assertTrue(cn.legadobox.companion.reader.ReaderActivity.isEditableActionItem(
                android.R.id.cut, '\0', "剪切", "粘贴", "剪切", "粘贴为纯文本"));
        assertTrue(cn.legadobox.companion.reader.ReaderActivity.isEditableActionItem(
                android.R.id.pasteAsPlainText, '\0', "粘贴为纯文本", "粘贴", "剪切", "粘贴为纯文本"));

        // Chromium WebView sometimes uses custom menu IDs with shortcut or localized title.
        assertTrue(cn.legadobox.companion.reader.ReaderActivity.isEditableActionItem(
                1001, 'v', "Paste", "粘贴", "剪切", "粘贴为纯文本"));
        assertTrue(cn.legadobox.companion.reader.ReaderActivity.isEditableActionItem(
                1002, 'V', "自定义粘贴", "粘贴", "剪切", "粘贴为纯文本"));
        assertTrue(cn.legadobox.companion.reader.ReaderActivity.isEditableActionItem(
                1003, 'x', "Cut", "粘贴", "剪切", "粘贴为纯文本"));
        assertTrue(cn.legadobox.companion.reader.ReaderActivity.isEditableActionItem(
                1004, '\0', " 粘贴 ", "粘贴", "剪切", "粘贴为纯文本"));
        assertTrue(cn.legadobox.companion.reader.ReaderActivity.isEditableActionItem(
                1005, '\0', "剪切", "粘贴", "剪切", "粘贴为纯文本"));
        assertTrue(cn.legadobox.companion.reader.ReaderActivity.isEditableActionItem(
                1006, '\0', "Paste as plain text", "Paste", "Cut", "Paste as plain text"));

        // Read-only book text selection actions stay suppressed.
        assertFalse(cn.legadobox.companion.reader.ReaderActivity.isEditableActionItem(
                android.R.id.copy, 'c', "复制", "粘贴", "剪切", "粘贴为纯文本"));
        assertFalse(cn.legadobox.companion.reader.ReaderActivity.isEditableActionItem(
                android.R.id.selectAll, 'a', "全选", "粘贴", "剪切", "粘贴为纯文本"));
        assertFalse(cn.legadobox.companion.reader.ReaderActivity.isEditableActionItem(
                2001, '\0', "分享", "粘贴", "剪切", "粘贴为纯文本"));
        assertFalse(cn.legadobox.companion.reader.ReaderActivity.isEditableActionItem(
                2002, '\0', "网页搜索", "粘贴", "剪切", "粘贴为纯文本"));
    }

    private static void writeHttpJson(OutputStream os, int status, String json) throws IOException {
        byte[] out = json.getBytes(StandardCharsets.UTF_8);
        String reason = status == 200 ? "OK" : (status == 409 ? "Conflict" : "Error");
        os.write(("HTTP/1.1 " + status + " " + reason + "\r\nContent-Type: application/json\r\nContent-Length: " + out.length + "\r\nConnection: close\r\n\r\n").getBytes(StandardCharsets.UTF_8));
        os.write(out);
    }
}
