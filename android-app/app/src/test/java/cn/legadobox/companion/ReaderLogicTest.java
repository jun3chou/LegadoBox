package cn.legadobox.companion;

import static org.junit.Assert.*;

import cn.legadobox.companion.model.DeviceModels.DiscoveredDevice;
import cn.legadobox.companion.reader.LocalBookEngine;
import cn.legadobox.companion.reader.LocalLibraryStore;
import cn.legadobox.companion.reader.ReaderModels.CachedBookMeta;
import cn.legadobox.companion.reader.ReaderModels.ChapterEntry;
import cn.legadobox.companion.reader.ReaderModels.ReaderAnnotation;
import cn.legadobox.companion.reader.ReaderModels.ReadingProgress;
import cn.legadobox.companion.reader.ReaderModels.SyncResult;
import cn.legadobox.companion.reader.ReaderSyncManager;
import java.io.ByteArrayOutputStream;
import java.io.File;
import java.io.FileOutputStream;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.InetAddress;
import java.net.ServerSocket;
import java.net.Socket;
import java.nio.charset.Charset;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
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
        assertEquals(100, reloaded.computeProgressPct());

        store.upsertAnnotation("dev1", "b1", new ReaderAnnotation("a1", "note", "local://h1/1", "引用", "想法", 0, 2, 201, false));
        assertEquals(1, store.getAnnotations("dev1", "b1").size());
        store.deleteAnnotation("dev1", "b1", "a1");
        assertTrue(store.getAnnotations("dev1", "b1").get(0).deleted);

        store.addReadingSeconds("dev1", "b1", 45);
        assertTrue(store.hasDirtyReadingTime("dev1", "b1"));

        JSONObject off = new JSONObject(store.buildOfflineLibraryJson("dev1"));
        JSONObject b1 = off.getJSONObject("books").getJSONObject("b1");
        assertEquals("测试书", b1.getString("name"));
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
                                + running[0] + ",\"book\":{\"id\":\"b1\",\"name\":\"同步书\",\"author\":\"作者\"},"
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
                        if (running[0]) {
                            byte[] out = "{\"ok\":false,\"code\":\"legado_running\",\"error\":\"运行中\"}".getBytes(StandardCharsets.UTF_8);
                            os.write(("HTTP/1.1 409 Conflict\r\nContent-Type: application/json\r\nContent-Length: " + out.length + "\r\nConnection: close\r\n\r\n").getBytes(StandardCharsets.UTF_8));
                            os.write(out);
                        } else {
                            byte[] out = "{\"ok\":true,\"progress\":{\"chapter\":\"local://h1/1\",\"chapterIndex\":1,\"offset\":5,\"context\":\"新\",\"updatedAt\":300},\"annotations\":[],\"readingTimeDeltaSec\":60}".getBytes(StandardCharsets.UTF_8);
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

            // Advance local AND remote to trigger conflict
            store.saveLocalProgress("dev1", "b1", new ReadingProgress("local://h1/1", 1, 5, "新", false, 200));
            remoteProg[0] = "{\"chapter\":\"local://h1/0\",\"chapterIndex\":0,\"offset\":99,\"context\":\"远端\",\"finished\":false,\"updatedAt\":210}";

            SyncResult conflictRes = mgr.syncBookWithKindle(dev, "tok", "b1", null);
            assertFalse(conflictRes.ok);
            assertNotNull(conflictRes.conflict);

            // Blocked when running
            running[0] = true;
            SyncResult runningRes = mgr.syncBookWithKindle(dev, "tok", "b1", "local");
            assertFalse(runningRes.ok);
            assertTrue(runningRes.legadoRunning);

            // Resolve choosing local
            running[0] = false;
            SyncResult okRes = mgr.syncBookWithKindle(dev, "tok", "b1", "local");
            assertTrue(okRes.ok);
            assertEquals(1, syncCalls[0]);
            assertFalse(store.getBookMeta("dev1", "b1").progressDirty);
        } finally {
            ss.close();
        }
    }
}
