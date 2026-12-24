package cn.legadobox.companion.reader;

import static java.nio.charset.StandardCharsets.UTF_8;
import static org.junit.Assert.*;

import cn.legadobox.companion.model.DeviceModels.DiscoveredDevice;
import cn.legadobox.companion.reader.ReaderModels.*;
import java.net.ServerSocket;
import java.net.Socket;
import java.io.*;
import java.net.InetSocketAddress;
import java.nio.file.Files;
import java.util.*;
import java.util.zip.ZipEntry;
import java.util.zip.ZipOutputStream;
import org.json.*;
import org.junit.*;
import org.junit.rules.TemporaryFolder;

public class TxtIndexRecoveryTest {
    @Rule public TemporaryFolder tmp = new TemporaryFolder();
    private static final String URL = "local://" + "1".repeat(64);
    private static final String BOOK = "2".repeat(32);
    private static final String FIRST = "第一章 春\n春风又绿江南岸。\n";
    private static final String SECOND = "第二章 夏\n荷花盛开时，岸边有一只小船。\n";
    private static final String THIRD = "第三章 秋\n山间的红叶。\n";
    private static final String TEXT = FIRST + SECOND + THIRD;
    private static final String QUOTE = "岸边有一只小船";
    private final DiscoveredDevice dev = new DiscoveredDevice();
    private LocalLibraryStore store;
    private ReaderSyncManager sync;
    private File file;
    private ServerSocket server;
    private Thread worker;
    private JSONObject bundle;
    private volatile JSONObject sent;
    private volatile int posts;
    private volatile Throwable failure;

    private static ReadingProgress pos(int i, int offset, String context) {
        return new ReadingProgress(URL + "/" + i, i, offset, context, false, 1);
    }

    private void cache(String format, String name, String text, List<ChapterEntry> chapters) throws Exception {
        file = store.getBookFile("d", BOOK, format);
        file.getParentFile().mkdirs();
        if (format.equals("epub")) {
            try (ZipOutputStream zip = new ZipOutputStream(new FileOutputStream(file))) {
                int i = 0;
                for (String s : List.of(FIRST, SECOND, THIRD)) {
                    String path = "OPS/" + i + ".xhtml";
                    zip.putNextEntry(new ZipEntry(path));
                    zip.write(("<html><body><p>" + s.trim().replace("\n", "</p><p>") + "</p></body></html>").getBytes(UTF_8));
                    zip.closeEntry();
                    chapters.set(i, new ChapterEntry(i, chapters.get(i).title, path, -1, -1, bytes(s)));
                    i++;
                }
            }
        } else Files.write(file.toPath(), text.getBytes(UTF_8));
        ReadingProgress p = pos(0, 0, "");
        store.saveBookMeta("d", new CachedBookMeta(BOOK, "test", "", format, name, file.length(), "same",
                false, chapters, p, p, p, false, false, 10, 10));
    }

    private CachedBookMeta meta() { return store.getBookMeta("d", BOOK); }
    private List<ReaderAnnotation> marks() { return store.getAnnotations("d", BOOK); }
    private SyncResult runSync() { return sync.syncBookWithKindle(dev, "test", BOOK, null); }
    private static int bytes(String s) { return s.getBytes(UTF_8).length; }

    @Before public void setup() throws Exception {
        store = new LocalLibraryStore(tmp.getRoot());
        sync = new ReaderSyncManager(store, "phone", "test");
        cache("txt", "body.txt", TEXT, Collections.emptyList());
        JSONArray chapters = new JSONArray();
        int offset = 0;
        for (String s : List.of(FIRST, SECOND, THIRD)) {
            chapters.put(new ChapterEntry(chapters.length(), s.split("\n")[0], "", offset,
                    offset + bytes(s), bytes(s)).toJson());
            offset += bytes(s);
        }
        bundle = new JSONObject().put("ok", true).put("book", new JSONObject().put("id", BOOK).put("bookUrl", URL))
                .put("format", "txt").put("fileName", "body.txt").put("fileSize", file.length())
                .put("fileEtag", "same").put("readerRevision", "revision").put("chapters", chapters)
                .put("progress", pos(0, 0, "").toJson()).put("annotations", new JSONArray());
        server = new ServerSocket();
        server.bind(new InetSocketAddress("127.0.0.1", 0));
        worker = new Thread(() -> {
            while (!server.isClosed()) try (Socket socket = server.accept()) {
                socket.setSoTimeout(3000);
                DataInputStream in = new DataInputStream(socket.getInputStream());
                String path = in.readLine().split(" ")[1].split("[?]")[0];
                int length = 0;
                for (String h; !(h = in.readLine()).isEmpty();) {
                    if (h.toLowerCase(Locale.ROOT).startsWith("content-length:"))
                        length = Integer.parseInt(h.substring(h.indexOf(':') + 1).trim());
                }
                byte[] request = new byte[length];
                in.readFully(request);
                if (path.endsWith("/sync")) {
                    posts++;
                    sent = new JSONObject(new String(request, UTF_8));
                    assertEquals("revision", sent.getString("readerRevision"));
                    if (sent.getBoolean("applyProgress")) bundle.put("progress", sent.getJSONObject("progress"));
                    if (sent.has("annotations")) bundle.put("annotations", sent.getJSONArray("annotations"));
                } else assertTrue(path.endsWith("/bundle") || path.endsWith("/file"));
                byte[] data = (path.endsWith("/file") ? TEXT : bundle.toString()).getBytes(UTF_8);
                String header = "HTTP/1.1 200 OK\r\nContent-Length: " + data.length + "\r\nConnection: close\r\n\r\n";
                socket.getOutputStream().write(header.getBytes(UTF_8));
                socket.getOutputStream().write(data);
            } catch (Throwable ex) {
                if (!server.isClosed()) failure = ex;
            }
        });
        worker.start();
        dev.ip = "127.0.0.1";
        dev.port = server.getLocalPort();
        dev.deviceId = "d";
    }

    @After public void teardown() throws Exception {
        server.close();
        worker.join(4000);
        if (failure != null) throw new AssertionError(failure);
    }

    private void localEdits() throws Exception {
        int start = bytes(TEXT.substring(0, TEXT.indexOf(QUOTE)));
        store.saveLocalProgress("d", BOOK, pos(0, start, QUOTE));
        store.updateBookmarks("d", BOOK, new JSONArray().put(new JSONObject()
                .put("chapter", 0).put("quote", QUOTE).put("start", start)));
        store.upsertAnnotation("d", BOOK, new ReaderAnnotation("m_test", "note", "0", QUOTE, "保留笔记",
                start, start + bytes(QUOTE), 2, false));
    }

    private void verifyPush() throws Exception {
        int at = bytes(SECOND.substring(0, SECOND.indexOf(QUOTE)));
        assertEquals(1, sent.getJSONObject("progress").getInt("chapterIndex"));
        assertEquals(at, sent.getJSONObject("progress").getInt("offset"));
        assertEquals(2, sent.getJSONArray("annotations").length());
        for (int i = 0; i < 2; i++) {
            JSONObject mark = sent.getJSONArray("annotations").getJSONObject(i);
            assertEquals(URL + "/1", mark.getString("chapter"));
            assertEquals(at, mark.getInt("start"));
            assertEquals(ReaderAnchors.fingerprint(SECOND.getBytes(UTF_8)), mark.getString("document"));
            if ("bookmark".equals(mark.getString("kind"))) assertEquals(at, mark.getInt("end"));
            else {
                assertEquals("保留笔记", mark.getString("note"));
                assertEquals(at + bytes(QUOTE), mark.getInt("end"));
            }
        }
        assertFalse(meta().annotationsDirty || meta().progressDirty);
    }

    @Test public void recoverThenPushPullAndReplay() throws Exception {
        localEdits();
        SyncResult result = runSync();
        assertTrue(result.message, result.ok);
        assertEquals(3, meta().chapters.size());
        verifyPush();
        assertTrue(runSync().ok);
        assertEquals(1, posts);
        assertEquals(2, marks().size());
        pull();
    }

    @Test public void part139MapsToAuthoritativeChapterAndNotTheDisplayRow() throws Exception {
        JSONArray chapters = new JSONArray();
        int size = 421 * 32768;
        int boundary = 138 * 32768 + 1618;
        try (RandomAccessFile raf = new RandomAccessFile(file, "rw")) {
            byte[] part = "A".repeat(32767).concat("\n").getBytes(UTF_8);
            for (int i = 0; i < 421; i++) raf.write(part);
            raf.seek(boundary);
            raf.write(SECOND.getBytes(UTF_8));
        }
        int start = 0;
        for (int i = 0; i < 944; i++) {
            int end = i < 339 ? boundary*(i+1)/339 : boundary + (int)((size-boundary)*(long)(i-338)/605);
            chapters.put(new ChapterEntry(i, "第" + (i+1) + "章", "", start, end, end-start).toJson());
            start = end;
        }
        store.saveBookMeta("d", CachedBookMeta.fromJson(meta().toJson().put("fileSize", size)));
        bundle.put("fileSize", size).put("chapters", chapters);
        int expected = bytes(SECOND.substring(0, SECOND.indexOf(QUOTE)));
        store.saveLocalProgress("d", BOOK, pos(138, 1618+expected, QUOTE));
        store.updateBookmarks("d", BOOK, new JSONArray().put(new JSONObject()
                .put("chapter", 138).put("quote", QUOTE).put("start", 1618+expected)));
        store.upsertAnnotation("d", BOOK, new ReaderAnnotation("m_test", "note", "138", QUOTE, "注释",
                1618+expected, 1618+expected+bytes(QUOTE), 2, false));
        SyncResult result = runSync();
        assertTrue(result.message, result.ok);
        assertEquals(944, meta().chapters.size());
        assertEquals(339, sent.getJSONObject("progress").getInt("chapterIndex"));
        assertEquals(expected, sent.getJSONObject("progress").getInt("offset"));
        for (int i = 0; i < 2; i++) {
            JSONObject mark = sent.getJSONArray("annotations").getJSONObject(i);
            assertEquals(URL + "/339", mark.getString("chapter"));
            assertEquals(expected, mark.getInt("start"));
        }
    }

    @Test public void useMatchingCachedOutlineWithoutDownloadingAgain() throws Exception {
        cache("txt", "original.txt", TEXT.replace("\n", "\r\n"), Collections.emptyList());
        localEdits();
        File outline = new File(store.deviceDir("d"), "outlines/"+BOOK+".json");
        JSONObject info = new JSONObject().put("version", "original-body.txtsame").put("bookUrl", URL)
                .put("chapters", bundle.getJSONArray("chapters")).put("bodySha256", NativeReaderData.id(TEXT));
        LocalLibraryStore.writeAtomic(outline, info.toString().getBytes(UTF_8));
        SyncResult result = runSync();
        assertTrue(result.message, result.ok);
        verifyPush();
    }

    @Test public void editDuringMigrationStopsInstallation() throws Exception {
        CachedBookMeta before = meta();
        store.saveLocalProgress("d", BOOK, pos(0, 18, "新位置"));
        assertThrows(IOException.class, () -> store.installTxtIndex("d", before, List.of(),
                before, List.of(), null));
        assertEquals("新位置", meta().localProgress.context);
        assertEquals(0, store.txtRevision);
    }

    @Test public void interruptedJournalReplaysAndDoesNotReapplyLater() throws Exception {
        File dir = file.getParentFile();
        File target = new File(dir, "meta.json");
        JSONObject indexed = meta().toJson().put("chapters", bundle.getJSONArray("chapters"));
        JSONArray pending = new JSONArray().put(new ReaderAnnotation("m", "note", "1", QUOTE, "旧笔记",
                24, 24+bytes(QUOTE), 2, false).toJson().put("pending", true));
        JSONObject change = new JSONObject().put("meta", indexed).put("marks", pending).put("replaceBody", true);
        Files.write(new File(dir, ".indexed-body").toPath(), TEXT.getBytes(UTF_8));
        Files.write(target.toPath(), new JSONObject().put("txtUpgrade", change).toString().getBytes(UTF_8));
        assertEquals(3, store.listCachedBooks("d").get(0).chapters.size());
        assertEquals("旧笔记", marks().get(0).note);
        assertTrue(marks().get(0).pending);
        store.deleteAnnotation("d", BOOK, "m");
        assertTrue(meta().annotationsDirty);
        assertTrue(marks().get(0).deleted);
        assertEquals(1, store.txtRevision);
    }

    @Test public void concurrentKindleProgressStillRequiresAnExplicitChoice() throws Exception {
        localEdits();
        bundle.put("progress", pos(2, 0, "第三章 秋").toJson());
        SyncResult r = runSync();
        assertNotNull(r.conflict);
        assertEquals(0, posts);
        assertEquals(1, meta().localProgress.chapterIndex);
        assertTrue(meta().progressDirty && meta().annotationsDirty);
        assertTrue(sync.syncBookWithKindle(dev, "test", BOOK, "local").ok);
        verifyPush();
    }

    private void pull() throws Exception {
        int writes = posts;
        int at = bytes("第三章 秋\n");
        bundle.put("progress", pos(2, at, "山间的红叶").toJson())
                .put("annotations", new JSONArray()
                    .put(new ReaderAnnotation("k", "bookmark", URL + "/2", "山间", "", at, at, 0, false).toJson())
                    .put(new ReaderAnnotation("n", "note", URL + "/2", "红叶", "来自 Kindle",
                            at+9, at+15, 0, false).toJson()));
        assertTrue(runSync().ok);
        assertEquals(writes, posts);
        assertEquals(2, meta().localProgress.chapterIndex);
        assertEquals(at, meta().localProgress.offset);
        assertEquals(2, marks().size());
        assertEquals("bookmark", marks().get(0).kind);
        assertEquals(URL + "/2", marks().get(0).chapter);
        assertEquals(at, marks().get(0).start);
        assertEquals("来自 Kindle", marks().get(1).note);
        assertEquals(at+9, marks().get(1).start);
        assertFalse(marks().get(1).pending);
    }

    @Test public void missingIndexOrChangedBodyNeverWrites() throws Exception {
        localEdits();
        String before = meta().toJson().toString();
        bundle.put("fileEtag", "other");
        assertFalse(runSync().ok);
        bundle.put("fileEtag", "same").put("chapters", new JSONArray());
        assertFalse(runSync().ok);
        assertEquals(0, posts);
        assertEquals(before, meta().toJson().toString());
        assertEquals(2, marks().size());
        assertTrue(marks().get(0).pending);
    }

    @Test public void omittedDirectoryNeverPublishesVirtualProgressOrBookmark() throws Exception {
        bundle.remove("readerRevision");
        bundle.remove("chapters");
        store.updateBookmarks("d", BOOK, new JSONArray().put(new JSONObject()
                .put("chapter", 0).put("quote", QUOTE).put("start", 12)));
        assertFalse(runSync().ok);
        store.saveLocalProgress("d", BOOK, pos(0, 18, QUOTE));
        assertFalse(runSync().ok);
        assertEquals(0, posts);
        assertTrue(meta().annotationsDirty && meta().progressDirty);
    }

    @Test public void cleanCachePullsKindlePositionsAndLaterIndexDriftIsBlocked() throws Exception {
        pull();
        assertEquals(3, meta().chapters.size());
        store.saveLocalProgress("d", BOOK, pos(1, 0, "第二章"));
        bundle.getJSONArray("chapters").getJSONObject(1).put("start", 2);
        assertFalse(runSync().ok);
        assertEquals(0, posts);
        assertEquals(1, meta().localProgress.chapterIndex);
        assertTrue(meta().progressDirty);
        assertEquals(2, marks().size());
    }

    @Test public void legacyOriginalWithImplicitEndsRestoresBothDirections() throws Exception {
        cache("txt", "original.txt", TEXT, Collections.emptyList());
        bundle.put("fileName", "original.txt");
        for (int i = 0; i < 3; i++) bundle.getJSONArray("chapters").getJSONObject(i).remove("end");
        localEdits();
        SyncResult r = runSync();
        assertTrue(r.message, r.ok);
        assertEquals(1, sent.getJSONObject("progress").getInt("chapterIndex"));
        assertEquals(bytes(SECOND.substring(0, SECOND.indexOf(QUOTE))), sent.getJSONObject("progress").getInt("offset"));
        assertEquals(URL + "/1", sent.getJSONArray("annotations").getJSONObject(0).getString("chapter"));
        assertEquals(URL + "/1", sent.getJSONArray("annotations").getJSONObject(1).getString("chapter"));
        pull();
    }

    @Test public void recacheMismatchKeepsBodyAndNotes() throws Exception {
        String old = TEXT.replace("春风","晨风");
        cache("txt", "original.txt", old, Collections.emptyList());
        localEdits();
        assertFalse(sync.cacheBookFromKindle(dev, "test", BOOK).ok);
        assertEquals(old, new String(Files.readAllBytes(file.toPath()), UTF_8));
        assertTrue(meta().chapters.isEmpty() && meta().progressDirty && meta().annotationsDirty);
        assertEquals("保留笔记", marks().get(1).note);
        assertEquals(0, posts);
    }

    @Test public void ambiguousOrMissingAnchorLeavesEverythingPending() throws Exception {
        localEdits();
        for (String quote : List.of("章", "没有这段文字")) {
            store.saveLocalProgress("d", BOOK, pos(0, 6, quote));
            assertFalse(runSync().ok);
            assertTrue(meta().chapters.isEmpty());
            assertEquals(quote, meta().localProgress.context);
            assertEquals("0", marks().get(1).chapter);
            assertTrue(meta().annotationsDirty);
        }
        assertEquals(0, posts);
    }

    @Test public void recacheVerifiesNormalizedBodyBeforeReplacingOriginal() throws Exception {
        String raw = TEXT.replace("\n","\r\n");
        cache("txt", "original.txt", raw, Collections.emptyList());
        localEdits();
        assertFalse(runSync().ok);
        ReaderSyncManager.CacheResult result = sync.cacheBookFromKindle(dev,"test",BOOK);
        assertTrue(result.error, result.ok);
        assertEquals(TEXT, new String(Files.readAllBytes(file.toPath()), UTF_8));
        assertTrue(meta().annotationsDirty);
        assertTrue(runSync().ok);
        verifyPush();
    }

    @Test public void normalIndexedBooksKeepTheirOwnPositions() throws Exception {
        for (String format : List.of("txt", "epub")) {
            String name = "txt".equals(format) ? "body.txt" : "book.epub";
            bundle.put("format", format).put("fileName", name);
            cache(format, name, TEXT, ReaderSyncManager.parseChapters(bundle.getJSONArray("chapters")));
            assertTrue(LocalBookEngine.loadChapter(meta(), file, 1).html.contains(QUOTE));
            pull();
            assertEquals(10, meta().cachedAt);
            assertFalse(new File(file.getParent(), "txt-before-index.json").exists());
            store.saveLocalProgress("d", BOOK, pos(1, 0, "第二章"));
            store.updateBookmarks("d", BOOK, new JSONArray().put(new JSONObject()
                    .put("chapter", 1).put("quote", QUOTE).put("start", 24)));
            store.upsertAnnotation("d", BOOK, new ReaderAnnotation("m", "note", "1", QUOTE, "本地",
                    24, 24+bytes(QUOTE), 3, false));
            SyncResult r = runSync();
            assertTrue(r.message, r.ok);
            assertEquals(1, sent.getJSONObject("progress").getInt("chapterIndex"));
            assertEquals(2, sent.getJSONArray("annotations").length());
            assertEquals("1", sent.getJSONArray("annotations").getJSONObject(0).getString("chapter"));
            assertEquals("本地", sent.getJSONArray("annotations").getJSONObject(1).getString("note"));
            assertEquals(bytes(SECOND.substring(0, SECOND.indexOf(QUOTE))),
                    sent.getJSONArray("annotations").getJSONObject(1).getInt("start"));
        }
    }
}
