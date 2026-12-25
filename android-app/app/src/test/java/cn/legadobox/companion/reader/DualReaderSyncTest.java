package cn.legadobox.companion.reader;

import cn.legadobox.companion.reader.ReaderModels.*;
import java.io.*;
import java.util.*;
import okhttp3.*;
import okio.Buffer;
import org.json.*;
import org.junit.*;
import org.junit.rules.TemporaryFolder;
import static org.junit.Assert.*;
import static cn.legadobox.companion.reader.NativeReaderData.*;
import static cn.legadobox.companion.reader.ReaderDav.*;

public class DualReaderSyncTest {
    @Rule public TemporaryFolder folder = new TemporaryFolder();
    private final String url = "local://d8803fa92d8d615afec88ebb13e876f821d6b1995bc7236511574fbed44f62e7";
    private final String book = "1b29cd69a04a1486f509577a0c5c39b7";
    private final Map<String, JSONObject> server = new HashMap<>();
    private final JSONObject config = new JSONObject().put("url", "https://example.invalid/dav/");
    private LocalLibraryStore store;
    private ReaderDav dav;
    private int puts;
    private boolean race, weak, lost, offline;
    private Runnable during;
    private String rejectFile, rejectMethod;
    private int rejectCode;
    public DualReaderSyncTest() throws JSONException {}

    private ReadingProgress at(int offset) {
        return new ReadingProgress(url + "/0", 0, offset, "测试内容", false, 0);
    }
    private JSONObject binding() throws JSONException {
        return new JSONObject().put("source", "local-book").put("bookUrl", url).put("tocUrl", url);
    }
    private JSONObject library(int offset) throws Exception {
        JSONObject pos = position(url, at(offset), 2);
        JSONObject entry = new JSONObject()
                                   .put("binding", binding())
                                   .put("name", "sample")
                                   .put("author", "")
                                   .put("positions", new JSONObject().put(positionId(pos), pos));
        return new JSONObject().put("version", 1).put("books", new JSONObject().put(book, entry));
    }

    @Before
    public void setup() throws Exception {
        store = new LocalLibraryStore(folder.getRoot());
        cache("d");
        server.put(LIBRARY, library(12));
        server.put(TIME, new JSONObject());
        dav = new ReaderDav(config,
                new OkHttpClient.Builder()
                        .addInterceptor(chain -> {
                            try {
                                Request req = chain.request();
                                if (offline) throw new IOException("offline");
                                String path = req.url().encodedPath();
                                assertTrue(path.startsWith("/dav/kindle-legado/legado/"));
                                String file = path.substring(path.lastIndexOf('/') + 1);
                                JSONObject doc = server.get(file);
                                int code = doc == null ? 404 : 200;
                                if (file.equals(rejectFile) && req.method().equals(rejectMethod)) {
                                    code = rejectCode;
                                } else if ("PUT".equals(req.method())) {
                                    puts++;
                                    if (doc == null)
                                        assertEquals("*", req.header("If-None-Match"));
                                    else
                                        assertEquals("\"v1\"", req.header("If-Match"));
                                    if (during != null) {
                                        Runnable fn = during;
                                        during = null;
                                        fn.run();
                                    }
                                    if (race && TIME.equals(file)) {
                                        doc.put("other", new JSONObject().put("total", 123));
                                        race = false;
                                        code = 412;
                                    } else {
                                        Buffer body = new Buffer();
                                        req.body().writeTo(body);
                                        server.put(file, new JSONObject(body.readUtf8()));
                                        if (lost && TIME.equals(file)) {
                                            lost = false;
                                            throw new IOException("lost response");
                                        }
                                        code = 204;
                                    }
                                }
                                return new Response.Builder()
                                        .request(req)
                                        .protocol(Protocol.HTTP_1_1)
                                        .message("mock")
                                        .code(code)
                                        .header("ETag", weak ? "W/\"v1\"" : "\"v1\"")
                                        .body(ResponseBody.create(doc == null || code == 204 ? "" : doc.toString(),
                                                MediaType.get("application/json")))
                                        .build();
                            } catch (JSONException e) {
                                throw new IOException(e);
                            }
                        })
                        .build());
    }

    private void cache(String device) {
        store.saveBookMeta(device,
                new CachedBookMeta(book, "sample", "", "txt", "original.txt", 46, "", false,
                        Arrays.asList(new ChapterEntry(0, "第一章", "", 0, 23, 23),
                                new ChapterEntry(1, "第二章", "", 23, 46, 23)),
                        at(12), at(12), at(12), false, false, 1, 1));
    }

    private SyncResult sync(String device, String choice) throws Exception {
        return new DualReaderSync(null, store, device, book, "phone1", "测试手机", choice, config, dav)
                .run(null, "");
    }
    private JSONObject phone() throws Exception {
        return server.get(TIME).getJSONObject(phoneId("phone1"));
    }
    private JSONObject marks() throws JSONException {
        return server.get(NOTES).getJSONObject("books").getJSONObject(book).getJSONObject("marks");
    }
    private void note(String text) {
        store.upsertAnnotation(
                "d", book, new ReaderAnnotation("m_1", "note", "0", "测试内容", text, 10, 22, 1, false));
    }

    @Test
    public void offlineKindleDavFailureReportsStageAndPreservesUnsyncedRecords() throws Exception {
        store.saveLocalProgress("d", book, at(19));
        note("待重试");
        store.addReadingSeconds("d", book, 45);
        rejectMethod = "GET";
        rejectFile = LIBRARY;
        rejectCode = 401;
        SyncResult result = sync("d", null);
        assertFalse(result.ok);
        assertTrue(result.message, result.message.contains("进度") && result.message.contains("401"));
        assertEquals(0, puts);
        assertTrue(store.getBookMeta("d", book).progressDirty);
        assertTrue(store.getBookMeta("d", book).annotationsDirty);
        assertTrue(store.hasDirtyReadingTime("d", book));

        rejectCode = 429;
        rejectMethod = "PUT";
        rejectFile = NOTES;
        result = sync("d", null);
        assertFalse(result.ok);
        assertTrue(result.message, result.message.contains("标注") && result.message.contains("429"));
        assertFalse(store.getBookMeta("d", book).progressDirty);
        assertTrue(store.getBookMeta("d", book).annotationsDirty);
        assertEquals("待重试", store.getAnnotations("d", book).get(0).note);
        assertEquals(45, phone().getLong("total"));

        store.addReadingSeconds("d", book, 5);
        rejectCode = 507;
        rejectFile = TIME;
        result = sync("d", null);
        assertFalse(result.ok);
        assertTrue(result.message, result.message.contains("时长") && result.message.contains("507"));
        assertTrue(DualReaderSync.needsCloud(store, "d", book));
        assertTrue(store.hasDirtyReadingTime("d", book));
        rejectFile = null;
        assertTrue(sync("d", null).davComplete);
        assertTrue(sync("d", null).davComplete);
        assertEquals(50, phone().getLong("total"));
        assertEquals(1, marks().length());
        assertFalse(DualReaderSync.needsCloud(store, "d", book));
    }

    @Test
    public void diagnosticsNeverIncludeUntrustedMessages() {
        assertEquals("域名解析失败", reason(new java.net.UnknownHostException("private-host")));
        assertEquals("安全连接失败", reason(new javax.net.ssl.SSLException("private-certificate")));
        assertEquals("请求超时或中断", reason(new java.net.SocketTimeoutException("private-url")));
        assertEquals("数据格式异常", reason(new JSONException("private-data")));
        assertEquals("读写失败", reason(new IOException("private-path")));
    }

    @Test
    public void workerFixtures() throws Exception {
        JSONObject pos = position(url, at(12), 2).put("document", "abcd1234abcd1234");
        assertEquals("8961e5216adb359234cbec61a32658ce95f4f12ee2693444a9889ea763cea433", positionId(pos));
        JSONObject mark = new JSONObject()
                                  .put("chapter", url + "/0")
                                  .put("document", "abcd1234abcd1234")
                                  .put("quote", "测试内容")
                                  .put("note", "hello")
                                  .put("start", 10)
                                  .put("end", 22)
                                  .put("before", "第一章\n")
                                  .put("after", "\n")
                                  .put("syncNonce", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
                                  .put("uniqueQuote", true);
        assertEquals("d01be884258a90a1f5d6215289d3e6e3523d78eb7e1f2b892e0696c82c48b157", id(canonical(mark)));
        assertEquals("2df4bc83382faf5f5f66c9929b93f58d", phoneId("phone1"));
    }

    @Test
    public void roundTripAndReplay() throws Exception {
        store.saveLocalProgress("d", book, at(19));
        note("hello");
        store.addReadingSeconds("d", book, 2400);
        assertTrue(sync("d", null).ok);
        assertEquals(3, puts);
        assertTrue(sync("d", null).ok);
        assertEquals(3, puts);
        assertEquals(2400, phone().getLong("total"));
        cache("second");
        SyncResult first = sync("second", null);
        assertNotNull(first.dualConflict);
        assertTrue(sync("second", first.dualConflict.getJSONArray("options").getJSONObject(1).getString("action"))
                        .ok);
        assertEquals(19, store.getBookMeta("second", book).localProgress.offset);
        assertEquals("hello", store.getAnnotations("second", book).get(0).note);
        store.addReadingSeconds("second", book, 300);
        assertTrue(sync("second", null).ok);
        assertEquals(2700, phone().getLong("total"));
        assertTrue(sync("d", null).ok);
        assertEquals(2700, phone().getLong("total"));
    }

    @Test
    public void conflictDoesNotBlockOtherDataOrAcceptStaleChoice() throws Exception {
        server.put(LIBRARY, library(18));
        store.saveLocalProgress("d", book, at(19));
        note("still saved");
        store.addReadingSeconds("d", book, 2400);
        SyncResult r = sync("d", null);
        assertNotNull(r.dualConflict);
        assertEquals(1, marks().length());
        assertEquals(2400, phone().getLong("total"));
        JSONArray choices = r.dualConflict.getJSONArray("options");
        assertEquals(19, choices.getJSONObject(0).getJSONObject("progress").getInt("offset"));
        assertEquals(18, choices.getJSONObject(1).getJSONObject("progress").getInt("offset"));
        assertEquals(0, choices.getJSONObject(1).getJSONObject("progress").getInt("chapterIndex"));
        assertEquals(41, choices.getJSONObject(0).getInt("bookPct"));
        assertEquals(78, choices.getJSONObject(1).getInt("chapterPct"));
        String choice = choices.getJSONObject(1).getString("action");
        server.put(LIBRARY, library(21));
        r = sync("d", choice);
        assertNotNull(r.dualConflict);
        assertEquals(19, store.getBookMeta("d", book).localProgress.offset);
        assertTrue(sync("d", r.dualConflict.getJSONArray("options").getJSONObject(1).getString("action")).ok);
        assertEquals(21, store.getBookMeta("d", book).localProgress.offset);
    }

    @Test
    public void deletionAndEditConflict() throws Exception {
        note("one");
        sync("d", null);
        String old = keys(marks()).get(0);
        note("two");
        sync("d", null);
        assertTrue(marks().isNull(old));
        assertEquals(2, marks().length());
        for (String key : keys(marks())) marks().put(key, JSONObject.NULL);
        note("important");
        SyncResult r = sync("d", null);
        assertNotNull(r.dualConflict);
        assertEquals("important", store.getAnnotations("d", book).get(0).note);
        assertTrue(sync("d", r.dualConflict.getJSONArray("options").getJSONObject(0).getString("action")).ok);
        store.deleteAnnotation("d", book, "m_1");
        assertTrue(sync("d", null).ok);
        for (String key : keys(marks())) assertTrue(marks().isNull(key));
    }

    @Test
    public void racedUpdateAndLostReply() throws Exception {
        race = true;
        lost = true;
        store.addReadingSeconds("d", book, 2400);
        assertFalse(sync("d", null).ok);
        assertTrue(store.hasDirtyReadingTime("d", book));
        assertTrue(sync("d", null).ok);
        assertEquals(2400, phone().getLong("total"));
        assertEquals(123, server.get(TIME).getJSONObject("other").getLong("total"));
        assertFalse(store.hasDirtyReadingTime("d", book));
        store.addReadingSeconds("d", book, 300);
        weak = true;
        assertFalse(sync("d", null).ok);
        assertEquals(2400, phone().getLong("total"));
        weak = false;
        assertTrue(sync("d", null).ok);
        assertEquals(2700, phone().getLong("total"));
    }

    @Test
    public void editsDuringUploadSurvive() throws Exception {
        store.saveLocalProgress("d", book, at(15));
        note("one");
        store.addReadingSeconds("d", book, 200);
        during = () -> {
            store.saveLocalProgress("d", book, at(18));
            note("two");
            store.addReadingSeconds("d", book, 30);
        };
        assertTrue(sync("d", null).pending);
        assertEquals(18, store.getBookMeta("d", book).localProgress.offset);
        assertEquals("two", store.getAnnotations("d", book).get(0).note);
        assertEquals(30, store.getPendingReadingSeconds("d", book));
        assertTrue(sync("d", null).ok);
        assertEquals(230, phone().getLong("total"));
        assertEquals("two", store.getAnnotations("d", book).get(0).note);
    }

    @Test
    public void preservesHistoryAndHandlesMidnight() throws Exception {
        Map<String, Long> samples = new HashMap<>();
        samples.put("20251231", 60L);
        samples.put("20260101", 90L);
        server.get(TIME).put(phoneId("phone1"),
                new JSONObject().put("total", 30).put("days", new JSONObject().put("20251231", 30)));
        assertTrue(time(server.get(TIME), "phone1", book, "sample", samples));
        assertFalse(time(server.get(TIME), "phone1", book, "sample", samples));
        assertEquals(180, phone().getLong("total"));
        assertEquals(90, phone().getJSONObject("days").getInt("20251231"));
    }
    private int lanWrites;
    private IOException lanError;
    private JSONObject lanData;

    @Test public void missingTxtIndexBlocksBothRoutesUntilVerifiedThenRoundTrips() throws Exception {
        String first = "正文开头测试内容\n", second = "夏日\n湖边的树荫和小船\n";
        File file = store.getBookFile("d", book, "txt");
        java.nio.file.Files.write(file.toPath(), (first + second).getBytes("UTF-8"));
        store.saveBookMeta("d", new CachedBookMeta(book, "sample", "", "txt", "body.txt",
                file.length(), "body-v1", false, Collections.emptyList(), at(12), at(12), at(12),
                false, false, 1, 1));
        int offset = bytes(first + "夏日\n");
        store.saveLocalProgress("d", book, new ReadingProgress(url+"/0", 0, offset, "湖边的树荫", false, 1));
        store.updateBookmarks("d", book, new JSONArray().put(point(offset).put("quote", "湖边的树荫")));
        store.upsertAnnotation("d", book, new ReaderAnnotation("m_note", "note", "0", "小船", "笔记",
                offset+18, offset+24, 1, false));
        assertThrows(TxtIndexRecovery.IndexProblem.class, () -> sync("d", null));
        assertThrows(TxtIndexRecovery.IndexProblem.class, () -> both(null));
        assertEquals(0, puts + lanWrites);
        lanData.put("fileName", "body.txt").put("fileEtag", "body-v1").put("fileSize", file.length())
                .put("format", "txt").put("book", binding().put("id", book)).put("chapters", new JSONArray()
                        .put(new ChapterEntry(0, "春", "", 0, bytes(first), bytes(first)).toJson())
                        .put(new ChapterEntry(1, "夏", "", bytes(first), file.length(), bytes(second)).toJson()));
        SyncResult r = both(null);
        assertTrue(r.message, r.ok && r.davComplete && r.lanConnected && r.dualConflict == null);
        assertEquals(1, lanData.getJSONObject("progress").getInt("chapterIndex"));
        assertEquals(7, lanData.getJSONObject("progress").getInt("offset"));
        assertEquals(2, marks().length());
        assertEquals(2, lanData.getJSONArray("annotations").length());
        for (String key : keys(marks())) assertEquals(url + "/1", marks().getJSONObject(key).getString("chapter"));
        int before = puts + lanWrites;
        assertTrue(both(null).ok);
        assertEquals(before, puts + lanWrites);
        lanData.put("progress", at(12).toJson()).put("annotations", new JSONArray());
        assertTrue(both(null).ok);
        assertEquals(0, store.getBookMeta("d", book).localProgress.chapterIndex);
        assertTrue(store.getAnnotations("d", book).isEmpty());
        for (String key : keys(marks())) assertTrue(marks().isNull(key));
    }

    @Test public void changedIndexDoesNotLeakToCloudAfterDisconnect() throws Exception {
        store.saveLocalProgress("d", book, at(19));
        note("保留");
        lanData = new JSONObject().put("book", binding()).put("readerRevision", "v1")
                .put("chapters", new JSONArray().put(new ChapterEntry(0, "整本", "", 0, 46, 46).toJson()));
        assertThrows(TxtIndexRecovery.IndexProblem.class, () -> both(null));
        assertThrows(TxtIndexRecovery.IndexProblem.class, () -> sync("d", null));
        assertEquals(0, puts + lanWrites);
        assertTrue(store.getBookMeta("d", book).progressDirty);
        assertEquals("保留", store.getAnnotations("d", book).get(0).note);
    }
    private SyncResult both(String choice) throws Exception {
        cn.legadobox.companion.model.DeviceModels.DiscoveredDevice d =
                new cn.legadobox.companion.model.DeviceModels.DiscoveredDevice();
        d.ip = "127.0.0.1";
        d.deviceId = "d";
        if (lanData == null)
            lanData = new JSONObject()
                              .put("book", binding())
                              .put("readerRevision", "v1")
                              .put("progress", at(12).toJson())
                              .put("annotations", new JSONArray());
        return new DualReaderSync((dev, tok, path, payload) -> {
            if (payload == null) return lanData;
            try {
                assertTrue(payload.getBoolean("dual"));
                assertEquals("v1", payload.getString("readerRevision"));
                lanWrites++;
                if (lanError != null) throw lanError;
                if (payload.getBoolean("applyProgress"))
                    lanData.put("progress", payload.getJSONObject("progress"));
                JSONArray arr = payload.getJSONArray("annotations");
                JSONArray existing = lanData.getJSONArray("annotations");
                for (int i = 0; i < arr.length(); i++) {
                    JSONObject change = arr.getJSONObject(i);
                    for (int j = existing.length() - 1; j >= 0; j--)
                        if (change.getString("id").equals(existing.getJSONObject(j).getString("id"))) existing.remove(j);
                    if (!change.optBoolean("deleted")) existing.put(change);
                }
                return lanData;
            } catch (JSONException e) {
                throw new IOException(e);
            }
        }, store, "d", book, "phone1", "test", choice, config, dav).run(d, "");
    }

    @Test
    public void lockedKindleKeepsDavReceiptAndRetriesOncePerAttempt() throws Exception {
        store.saveLocalProgress("d", book, at(18));
        note("保留");
        store.addReadingSeconds("d", book, 75);
        lanError = new DualReaderSync.LanFailure(409, "开源阅读正在保存，请稍后重试");
        for (int i = 1; i <= 2; i++) {
            SyncResult r = both(null);
            assertTrue(r.ok && r.partial && r.pending && r.needsAttention());
            assertFalse(r.lanConnected);
            assertTrue(r.lanPending && r.davComplete);
            assertNull(r.dualConflict);
            assertEquals("已同步到 WebDAV，Kindle 待同步", r.message);
            assertTrue(DualReaderSync.pending(store, "d", book));
            assertFalse(DualReaderSync.needsCloud(store, "d", book));
            assertFalse(store.hasDirtyReadingTime("d", book));
            assertEquals(i, lanWrites);
            assertEquals(12, lanData.getJSONObject("progress").getInt("offset"));
            assertEquals(1, marks().length());
            assertEquals(75, phone().getLong("total"));
        }
        lanError = null;
        assertTrue(both(null).ok);
        assertFalse(both(null).needsAttention());
        assertFalse(DualReaderSync.pending(store, "d", book));
        assertEquals(3, lanWrites);
        assertEquals(18, lanData.getJSONObject("progress").getInt("offset"));
        assertEquals("保留", lanData.getJSONArray("annotations").getJSONObject(0).getString("note"));
        assertEquals(75, phone().getLong("total"));
    }

    @Test
    public void failedLanDoesNotHideCloudFailureOrRealConflict() throws Exception {
        store.addReadingSeconds("d", book, 40);
        lanError = new IOException("timeout");
        offline = true;
        SyncResult failed = both(null);
        assertFalse(failed.ok);
        assertTrue(store.hasDirtyReadingTime("d", book));
        assertFalse(failed.message.contains("已同步到"));
        offline = false;
        assertEquals("已同步到 WebDAV，Kindle 待同步", both(null).message);
        lanError = new DualReaderSync.LanFailure(409, "阅读记录已变化，请重新同步");
        assertEquals("已同步到 WebDAV，Kindle 记录已变化，请重新同步", both(null).message);
        store.saveLocalProgress("d", book, at(18));
        lanData.put("progress", at(19).toJson());
        SyncResult conflict = both(null);
        assertFalse(conflict.ok);
        assertNotNull(conflict.dualConflict);
        assertEquals(18, store.getBookMeta("d", book).localProgress.offset);
        assertEquals(19, lanData.getJSONObject("progress").getInt("offset"));
        assertEquals(40, phone().getLong("total"));
    }

    @Test
    public void iconResultsDistinguishOfflineFromPartialSuccess() throws Exception {
        SyncResult cloudOnly = sync("d", null);
        assertTrue(cloudOnly.davComplete);
        assertFalse(cloudOnly.lanConnected || cloudOnly.lanPending);
        offline = true;
        SyncResult neither = sync("d", null);
        assertFalse(neither.davComplete || neither.lanConnected || neither.lanPending);
        SyncResult kindleOnly = both(null);
        assertTrue(kindleOnly.lanConnected);
        assertFalse(kindleOnly.lanPending || kindleOnly.davComplete);
        offline = false;
        SyncResult all = both(null);
        assertTrue(all.lanConnected && all.davComplete);
        assertFalse(all.lanPending);
    }

    @Test
    public void cloudFirstThenLANNoReplay() throws Exception {
        note("first");
        store.saveLocalProgress("d", book, at(18));
        store.addReadingSeconds("d", book, 2400);
        assertTrue(sync("d", null).ok);
        // Multiple phone sessions before the Kindle is back online.
        assertTrue(sync("d", null).ok);
        assertTrue(both(null).ok);
        assertEquals(18, lanData.getJSONObject("progress").getLong("offset"));
        assertEquals(1, lanData.getJSONArray("annotations").length());
        assertEquals(1, lanWrites);
        assertTrue(both(null).ok);
        assertEquals(1, lanWrites);
        assertEquals(2400, phone().getLong("total"));
        assertFalse(DualReaderSync.pending(store, "d", book));
    }

    @Test
    public void lanFirstAndConcurrentCloudChange() throws Exception {
        offline = true;
        note("手机");
        store.saveLocalProgress("d", book, at(19));
        store.addReadingSeconds("d", book, 2400);
        assertTrue(both(null).partial);
        assertTrue(store.hasDirtyReadingTime("d", book));
        offline = false;
        server.put(LIBRARY, library(18));
        SyncResult conflict = both(null);
        assertNotNull(conflict.dualConflict);
        assertEquals(2400, phone().getLong("total"));
        assertEquals(1, marks().length());
        assertTrue(both(conflict.dualConflict.getJSONArray("options").getJSONObject(0).getString("action")).ok);
        assertEquals(19, store.getBookMeta("d", book).localProgress.offset);
        assertEquals(2400, phone().getLong("total"));
    }

    @Test
    public void lanDeletionWhileCloudUnreachable() throws Exception {
        note("remove");
        assertTrue(both(null).ok);
        offline = true;
        lanData.put("annotations", new JSONArray());
        assertTrue(both(null).ok);
        offline = false;
        assertTrue(both(null).ok);
        for (String key : keys(marks())) assertTrue(marks().isNull(key));
        assertTrue(store.getAnnotations("d", book).isEmpty());
    }

    @Test
    public void offlineEditAndKindleEditDoNotOverwriteEachOther() throws Exception {
        note("old");
        assertTrue(both(null).ok);
        note("phone");
        lanData.getJSONArray("annotations").getJSONObject(0).put("note", "kindle");
        SyncResult r = both(null);
        assertNotNull(r.dualConflict);
        assertEquals("phone", store.getAnnotations("d", book).get(0).note);
        assertEquals("kindle", lanData.getJSONArray("annotations").getJSONObject(0).getString("note"));
        assertTrue(both(r.dualConflict.getJSONArray("options").getJSONObject(1).getString("action")).ok);
        assertEquals("kindle", store.getAnnotations("d", book).get(0).note);
    }

    @Test
    public void privateLookBackDoesNotBlockTimeOrNotes() throws Exception {
        store.saveLocalProgress("d", book, new ReadingProgress(url + "/0", 0, 3, "earlier", false, 1, true));
        note("look back");
        store.addReadingSeconds("d", book, 50);
        assertTrue(both(null).ok);
        assertEquals(12, lanData.getJSONObject("progress").getLong("offset"));
        assertEquals(3, store.getBookMeta("d", book).localProgress.offset);
        assertEquals(50, phone().getLong("total"));
        assertEquals(1, marks().length());
    }
    @Test
    public void competingCloudNotesRemainUntilChoice() throws Exception {
        note("original");
        both(null);
        JSONObject old = marks().getJSONObject(keys(marks()).get(0));
        JSONObject edited = new JSONObject(old.toString()).put("note", "alternative");
        marks().put(id(canonical(edited)), edited);
        SyncResult conflict = both(null);
        assertNotNull(conflict.dualConflict);
        for (String key : keys(marks())) assertFalse(marks().isNull(key));
        String selected = conflict.dualConflict.getJSONArray("options").getJSONObject(1).getString("action");
        assertTrue(both(selected).ok);
        assertEquals("alternative", store.getAnnotations("d", book).get(0).note);
        assertTrue(marks().isNull(id(canonical(old))));
        assertTrue(both(null).ok);
    }

    @Test
    public void staleKindleCannotRestoreDeletedCloudNote() throws Exception {
        note("remove");
        both(null);
        JSONObject stale = new JSONObject(lanData.toString());
        store.deleteAnnotation("d", book, "m_1");
        assertTrue(both(null).ok);
        lanData = stale;
        assertTrue(both(null).ok);
        assertTrue(store.getAnnotations("d", book).isEmpty());
        for (String key : keys(marks())) assertTrue(marks().isNull(key));
    }

    @Test
    public void duplicateLanAnchorsPreserveNotesAndAllowTimeAndProgress() throws Exception {
        note("one");
        assertTrue(both(null).ok);
        JSONArray a = lanData.getJSONArray("annotations");
        a.put(new JSONObject(a.getJSONObject(0).toString()).put("note", "duplicate"));
        store.addReadingSeconds("d", book, 60);
        store.saveLocalProgress("d", book, at(20));
        note("local");
        assertTrue(both(null).partial);
        assertEquals(2, lanData.getJSONArray("annotations").length());
        assertEquals("local", store.getAnnotations("d", book).get(0).note);
        assertTrue(store.getBookMeta("d", book).annotationsDirty);
        assertEquals(20, lanData.getJSONObject("progress").getInt("offset"));
        assertEquals(60, phone().getLong("total"));
    }

    @Test
    public void redownloadCannotRollBackCloudOnlyProgress() throws Exception {
        store.saveLocalProgress("d", book, at(19));
        note("keep");
        assertTrue(sync("d", null).ok);
        PocketLibrary.Entry entry = new PocketLibrary.Entry("d", new JSONObject().put("id", book));
        entry.remote = "sample.txt";
        JSONObject outline = new JSONObject().put("format", "txt").put("progress", at(12).toJson())
                .put("chapters", new JSONArray().put(new JSONObject().put("title", "开篇").put("end", 23)));
        File tmp = folder.newFile();
        java.nio.file.Files.write(tmp.toPath(), new byte[23]);
        PocketLibrary.install(store, entry, outline, tmp);
        assertEquals(19, store.getBookMeta("d", book).localProgress.offset);
        assertEquals("keep", store.getAnnotations("d", book).get(0).note);
        assertTrue(both(null).ok);
        assertEquals(19, lanData.getJSONObject("progress").getInt("offset"));
    }

    @Test
    public void unrelatedBookEditionIsNeverOverwritten() throws Exception {
        server.get(LIBRARY).getJSONObject("books").getJSONObject(book).getJSONObject("binding").put(
                "bookUrl", "local://other");
        store.saveLocalProgress("d", book, at(20));
        note("keep");
        store.addReadingSeconds("d", book, 60);
        assertFalse(sync("d", null).ok);
        assertTrue(store.getBookMeta("d", book).progressDirty);
        assertEquals(0, puts);
    }

    private ReadingProgress blankStart() throws Exception {
        ReadingProgress blank = new ReadingProgress(url + "/0", 0, 0, "", false, 0);
        JSONObject pos = position(url, blank, 2);
        server.get(LIBRARY).getJSONObject("books").getJSONObject(book)
                .put("positions", new JSONObject().put(positionId(pos), pos));
        return blank;
    }

    @Test
    public void emptyCloudResetNeedsChoiceAndCanBeUndone() throws Exception {
        assertTrue(sync("d", null).ok);
        blankStart();
        SyncResult conflict = sync("d", null);
        assertNotNull(conflict.dualConflict);
        assertEquals(12, store.getBookMeta("d", book).localProgress.offset);
        assertNotNull(sync("d", null).dualConflict);
        String action = conflict.dualConflict.getJSONArray("options").getJSONObject(1).getString("action");
        assertTrue(sync("d", action).ok);
        assertTrue(sync("d", null).ok);
        CachedBookMeta meta = store.getBookMeta("d", book);
        assertEquals(0, meta.localProgress.offset);
        assertEquals(12, new LocalLibraryStore(folder.getRoot()).beforeSync("d", meta).offset);
        store.saveLocalProgress("d", book, store.beforeSync("d", meta));
        assertTrue(sync("d", null).ok);
        assertEquals(12, store.getBookMeta("d", book).localProgress.offset);
    }

    @Test
    public void echoedBlankStartDoesNotWinOrBlockNotesAndTime() throws Exception {
        assertTrue(both(null).ok);
        lanData.put("progress", blankStart().toJson());
        note("保留");
        store.addReadingSeconds("d", book, 42);
        SyncResult conflict = both(null);
        assertNotNull(conflict.dualConflict);
        assertEquals(12, store.getBookMeta("d", book).localProgress.offset);
        assertEquals(0, lanData.getJSONObject("progress").getLong("offset"));
        assertEquals(1, marks().length());
        assertEquals(42, phone().getLong("total"));
        String action = conflict.dualConflict.getJSONArray("options").getJSONObject(0).getString("action");
        assertTrue(both(action).ok);
        assertTrue(both(null).ok);
        assertEquals(12, lanData.getJSONObject("progress").getLong("offset"));
        assertEquals(42, phone().getLong("total"));
    }

    @Test
    public void validRewindWithTextIsNotAnEmptyReset() throws Exception {
        assertTrue(sync("d", null).ok);
        server.put(LIBRARY, library(0));
        assertTrue(sync("d", null).ok);
        assertEquals(0, store.getBookMeta("d", book).localProgress.offset);
        assertFalse(new ReadingProgress(url + "/1", 1, 0, "", false, 0).emptyResetFrom(at(12)));
    }

    private void chapter(String text) throws Exception {
        File file = store.getBookFile("d", book, "txt");
        file.getParentFile().mkdirs();
        java.nio.file.Files.write(file.toPath(), text.getBytes(java.nio.charset.StandardCharsets.UTF_8));
        store.saveBookMeta("d", new CachedBookMeta(book, "sample", "", "txt", "original.txt",
                file.length(), "", false, Collections.singletonList(
                        new ChapterEntry(0, "第一章", "", 0, file.length(), file.length())),
                at(12), at(12), at(12), false, false, 1, 1));
    }

    @Test
    public void davMarkReanchoredOnPhoneRetainsNativeCoordinates() throws Exception {
        note("原笔记");
        assertTrue(sync("d", null).ok);
        String key = keys(marks()).get(0);
        String original = canonical(marks());
        int written = puts;
        // The rendered phone text locates this quote at 12, not the
        // original wire offset 10. An unchanged note is not an edit.
        chapter("前文内容测试内容后续唯一文本");
        SyncResult second = sync("d", null);
        assertTrue(second.message, second.ok && second.davComplete);
        assertEquals(original, canonical(marks()));
        assertEquals(written, puts);
        assertEquals(1, store.getAnnotations("d", book).size());

        note("补充说明");
        assertTrue(sync("d", null).ok);
        assertTrue(marks().isNull(key));
        List<String> live = keys(marks());
        live.remove(key);
        assertEquals(1, live.size());
        String next = live.get(0);
        assertEquals(10, marks().getJSONObject(next).getInt("start"));
        assertEquals("补充说明", marks().getJSONObject(next).getString("note"));
        assertTrue(sync("d", null).ok);
        assertEquals(written + 1, puts);
    }

    @Test
    public void twoNativeRangesCanReferToOneUniqueRenderedQuote() throws Exception {
        note("原笔记");
        assertTrue(sync("d", null).ok);
        String before = canonical(marks());
        ReaderAnnotation a = store.getAnnotations("d",book).get(0);
        chapter("前文内容测试内容后续唯一文本");
        ReaderAnnotation nativeCopy = ReaderAnnotation.fromJson(a.toJson().put("pending",false)
                .put("document","1111222233334444").put("start",15).put("end",27));
        store.replaceAnnotations("d",book,Collections.singletonList(nativeCopy),false);
        SyncResult result = sync("d", null);
        assertTrue(result.message, result.ok && result.davComplete);
        assertEquals(before, canonical(marks()));
        assertEquals(10, store.getAnnotations("d",book).get(0).start);
    }

    @Test
    public void verifiedNativeReceiptCanRecoverOnlyTheCleanCopy() throws Exception {
        JSONObject nativeMark = mark(url, new ReaderAnnotation("k", "highlight", "0", "测试内容", "", 10, 22, 1, false))
                .put("uniqueQuote", true).put("document", "1111222233334444");
        JSONObject data = new JSONObject().put(id(canonical(nativeMark)),nativeMark);
        server.put(NOTES,new JSONObject().put("version",1).put("books",new JSONObject().put(book,
                new JSONObject().put("binding",binding()).put("marks",data))));
        assertTrue(sync("d",null).ok);
        String before = canonical(marks());
        ReaderAnnotation a = store.getAnnotations("d",book).get(0);
        ReaderAnnotation shifted = ReaderAnnotation.fromJson(a.toJson().put("start",15).put("end",27));
        store.replaceAnnotations("d",book,Collections.singletonList(shifted),false);
        assertTrue(sync("d", null).ok);
        assertEquals(before, canonical(marks()));
        store.upsertAnnotation("d", book, new ReaderAnnotation(a.id, "note", "0", "测试内容", "编辑",15,27,2,false));
        assertFalse(sync("d", null).ok);
        assertEquals(before, canonical(marks()));
    }

    @Test
    public void alignedRangesDoNotSuppressCompetingNoteEdits() throws Exception {
        note("初始");
        assertTrue(sync("d", null).ok);
        String key = keys(marks()).get(0);
        JSONObject edited = new JSONObject(marks().getJSONObject(key).toString()).put("note", "云端修改");
        marks().put(key, JSONObject.NULL).put(id(canonical(edited)), edited);
        String before = canonical(marks());
        chapter("前文内容测试内容后续唯一文本");
        note("手机修改");
        SyncResult result = sync("d", null);
        assertNotNull(result.dualConflict);
        assertEquals(before, canonical(marks()));
        assertEquals("手机修改", store.getAnnotations("d", book).get(0).note);
        String chooseCloud = result.dualConflict.getJSONArray("options").getJSONObject(1).getString("action");
        assertTrue(sync("d", chooseCloud).ok);
        assertEquals("云端修改", store.getAnnotations("d", book).get(0).note);
        assertEquals(before, canonical(marks()));
    }

    @Test
    public void repeatedQuoteCannotAuthorizeChangingTheCloudRange() throws Exception {
        note("保留");
        assertTrue(sync("d", null).ok);
        String before = canonical(marks());
        chapter("测试内容测试内容");
        store.upsertAnnotation("d", book, new ReaderAnnotation("m_1","note","0","测试内容","新版本",12,24,1,false));
        SyncResult failed = sync("d", null);
        assertFalse(failed.ok);
        assertEquals(before, canonical(marks()));
        assertEquals("新版本",store.getAnnotations("d",book).get(0).note);
        assertTrue(store.getBookMeta("d",book).annotationsDirty);
    }

    @Test
    public void uniqueTextDeduplicatesBothCoordinatesAndReplays() throws Exception {
        chapter("前文内容测试内容");
        JSONObject all = server.get(LIBRARY).getJSONObject("books").getJSONObject(book).getJSONObject("positions");
        JSONObject alternate = position(url, at(19), 2);
        all.put(positionId(alternate), alternate);
        store.saveLocalProgress("d", book, at(19));
        assertTrue(sync("d", null).ok);
        assertEquals(12, store.getBookMeta("d", book).localProgress.offset);
        JSONObject positions = server.get(LIBRARY).getJSONObject("books").getJSONObject(book).getJSONObject("positions");
        assertEquals(1, positions.length());
        assertTrue(positions.has(positionId(position(url, at(12), 2))));
        int written = puts;
        assertTrue(sync("d", null).ok);
        assertEquals(written, puts);
    }

    @Test
    public void repeatedTextStillRequiresChoice() throws Exception {
        chapter("测试内容测试内容");
        JSONObject all = server.get(LIBRARY).getJSONObject("books").getJSONObject(book).getJSONObject("positions");
        JSONObject alternate = position(url, at(0), 2);
        all.put(positionId(alternate), alternate);
        assertNotNull(sync("d", null).dualConflict);
        assertEquals(2, all.length());
    }

    @Test
    public void normalizedTxtPointsAndProgressShareNativeDocument() throws Exception {
        String text = "甲乙丙\n测试内容";
        chapter(text);
        CachedBookMeta original = store.getBookMeta("d",book);
        CachedBookMeta meta = new CachedBookMeta(book,"sample","","txt","body.txt",
                original.fileSize,"",false,original.chapters,at(10),at(10),at(10),false,false,1,1);
        ReaderAnchors anchors = new ReaderAnchors(store,"d",meta);
        JSONObject pos = anchors.wirePosition(url,at(10));
        assertEquals(10,pos.getLong("offset"));
        assertEquals(ReaderAnchors.fingerprint(text.getBytes("UTF-8")),pos.getString("document"));
        ReaderAnnotation point = new ReaderAnnotation("phone","bookmark","0","测试内容","",9,9,1,false);
        ReaderAnnotation aligned = anchors.mark(point);
        assertEquals(10,aligned.start);
        assertEquals(aligned.start,aligned.end);
        assertEquals(pos.getString("document"),aligned.document);
        assertEquals("甲乙丙\n",aligned.before);
    }

    @Test
    public void shortAmbiguousProgressIsNotPublished() throws Exception {
        chapter("甲乙丙测试内容");
        note("待同步");
        SyncResult failed = sync("d", null);
        assertFalse(failed.ok);
        assertTrue(failed.message, failed.message.contains("阅读位置过短或重复"));
        assertEquals("待同步",store.getAnnotations("d",book).get(0).note);
    }

    @Test
    public void mobileSelectionUsesNativeUtf8Range() throws Exception {
        chapter("甲乙丙测试内容后续唯一文本");
        note("原笔记");
        assertTrue(sync("d", null).ok);
        JSONObject item = marks().getJSONObject(keys(marks()).get(0));
        assertEquals(9, item.getInt("start"));
        assertEquals(21, item.getInt("end"));
        assertEquals("原笔记", item.getString("note"));
        assertTrue(sync("d", null).ok);
        assertEquals(1, marks().length());
        assertEquals(9, store.getAnnotations("d", book).get(0).start);
    }

    @Test
    public void epubNativeParagraphs() {
        String html = "<p>　甲<rt>音</rt>乙&nbsp;</p><aside>注</aside><p> &#x4e19;  丁&amp;戊 </p>";
        assertEquals("甲乙\n丙 丁&戊", ReaderAnchors.paragraphs(html, true));
    }

    private JSONObject point(int offset) throws Exception {
        return new JSONObject().put("chapter", 0).put("start", offset).put("after", "正文片段");
    }

    @Test
    public void twoBookmarksAndNoteRoundTripIndependently() throws Exception {
        note("保留");
        JSONArray points = new JSONArray().put(point(0)).put(point(18));
        store.updateBookmarks("d", book, points);
        List<ReaderAnnotation> local = store.updateBookmarks("d", book, points);
        assertEquals(3, local.size());
        assertTrue(local.get(1).pending && store.getBookMeta("d", book).annotationsDirty);
        assertTrue(both(null).ok);
        assertEquals(3, lanData.getJSONArray("annotations").length());
        assertEquals(3, marks().length());
        JSONObject record = mark(url, local.get(2));
        String key = id(canonical(record));
        assertEquals("正文片段", marks().getJSONObject(key).getString("quote"));
        assertEquals(18, record.getInt("end"));
        assertEquals(url + "/0", record.getString("chapter"));
        assertFalse(record.has("kind"));
        assertEquals(32, record.getString("syncNonce").length());
        cache("second");
        assertTrue(sync("second", null).davComplete);
        List<ReaderAnnotation> pulled = store.getAnnotations("second", book);
        assertEquals(3, pulled.size());
        for (ReaderAnnotation a : pulled) {
            if (a.start == 18) {
                assertEquals("bookmark", a.kind);
                assertFalse(a.pending);
                assertEquals("正文片段", a.after);
            }
        }
        int writes = lanWrites, uploads = puts;
        assertTrue(both(null).ok);
        assertEquals(writes, lanWrites);
        assertEquals(uploads, puts);
        store.updateBookmarks("d", book, new JSONArray().put(point(18).put("remove", local.get(2).id)));
        assertTrue(both(null).ok);
        assertTrue(marks().isNull(key));
        assertEquals(2, lanData.getJSONArray("annotations").length());
        assertEquals(2, store.getAnnotations("d", book).size());
        assertTrue(sync("second", null).davComplete);
        for (ReaderAnnotation a : store.getAnnotations("second", book))
            if (!a.deleted) assertNotEquals(18, a.start);
        store.updateBookmarks("d", book, new JSONArray().put(point(18)));
        assertTrue(both(null).ok);
        assertEquals(3, lanData.getJSONArray("annotations").length());
        assertTrue(marks().isNull(key));
        assertEquals(4, marks().length());
    }

    @Test
    public void nativeBookmarksCanArriveAndDisappearOnEitherRoute() throws Exception {
        assertTrue(both(null).ok);
        JSONObject nativePoint = mark(url, new ReaderAnnotation("k", "bookmark", "1", "来自原生", "", 12, 12, 0, false))
                .put("document", "abcd1234abcd1234");
        JSONObject fromLan = new JSONObject(nativePoint.toString()).put("id", "k").put("kind", "bookmark");
        lanData.getJSONArray("annotations").put(fromLan);
        assertTrue(both(null).ok);
        String key = id(canonical(nativePoint));
        assertEquals(canonical(nativePoint), canonical(marks().getJSONObject(key)));
        assertEquals("bookmark", store.getAnnotations("d", book).get(0).kind);
        marks().put(key, JSONObject.NULL);
        assertTrue(both(null).ok);
        assertTrue(store.getAnnotations("d", book).isEmpty());
        assertEquals(0, lanData.getJSONArray("annotations").length());

        JSONObject other = mark(url, new ReaderAnnotation("new", "bookmark", "0", "", "", 0, 0, 0, false));
        String incoming = id(canonical(other));
        marks().put(incoming, other);
        assertTrue(both(null).ok);
        assertEquals("bookmark", lanData.getJSONArray("annotations").getJSONObject(0).getString("kind"));
        assertEquals(0, store.getAnnotations("d", book).get(0).start);
        offline = true;
        lanData.put("annotations", new JSONArray());
        assertTrue(both(null).partial);
        offline = false;
        assertTrue(both(null).ok);
        assertTrue(marks().isNull(incoming));
        assertTrue(store.getAnnotations("d", book).isEmpty());
    }

    @Test
    public void offlineBookmarkRetoggleAndReconnect() throws Exception {
        JSONArray add = new JSONArray().put(point(12));
        ReaderAnnotation original = store.updateBookmarks("d", book, add).get(0);
        store.updateBookmarks("d", book, new JSONArray().put(point(12).put("remove", original.id)));
        List<ReaderAnnotation> restored = store.updateBookmarks("d", book, add);
        assertEquals(1, restored.size());
        assertNotEquals(original.nonce, restored.get(0).nonce);
        offline = true;
        assertTrue(both(null).partial);
        assertEquals(1, lanData.getJSONArray("annotations").length());
        offline = false;
        assertTrue(both(null).ok);
        assertEquals(1, marks().length());
        assertEquals(1, store.getAnnotations("d", book).size());
    }

    @Test
    public void bookmarkDeleteVersusRelocationNeedsChoiceAndKeepsUnrelatedRecords() throws Exception {
        ReaderAnnotation original = store.updateBookmarks("d", book, new JSONArray().put(point(18))).get(0);
        assertTrue(both(null).ok);
        String key = id(canonical(mark(url, original)));
        JSONObject moved = marks().getJSONObject(key).put("start", 21).put("end", 21);
        String movedKey = id(canonical(moved));
        JSONObject unknown = new JSONObject().put("start", 2).put("end", 4).put("chapter", url + "/0");
        marks().put(key, JSONObject.NULL).put(movedKey, moved).put("other", unknown);
        store.updateBookmarks("d", book, new JSONArray().put(point(18).put("remove", original.id)));
        SyncResult conflict = both(null);
        assertNotNull(conflict.dualConflict);
        assertEquals("选择要保留的书签", conflict.dualConflict.getString("title"));
        assertFalse(marks().isNull(movedKey));
        assertTrue(store.getAnnotations("d", book).get(0).deleted);
        String action = conflict.dualConflict.getJSONArray("options").getJSONObject(0).getString("action");
        assertTrue(both(action).ok);
        assertTrue(marks().isNull(movedKey));
        assertEquals(canonical(unknown), canonical(marks().getJSONObject("other")));
        assertTrue(store.getAnnotations("d", book).isEmpty());
    }

    @Test
    public void cloudConnectionFailedDistinguishesProtectionPauseFromNetworkErrors() throws Exception {
        // 1. Missing book in library_v1.json -> data protection pause, NOT a connection failure.
        server.put(LIBRARY, new JSONObject().put("version", 1).put("books", new JSONObject()));
        SyncResult missingBook = sync("d", null);
        assertFalse(missingBook.ok);
        assertFalse(missingBook.cloudConnectionFailed);
        assertTrue(missingBook.message, missingBook.message.contains("云端原书未匹配"));

        // 2. Duplicate highlights on phone -> protection pause, NOT a connection failure.
        server.put(LIBRARY, library(12));
        store.upsertAnnotation("d", book, new ReaderAnnotation("m_a", "highlight", "0", "测试内容", "", 10, 22, 1, false));
        store.upsertAnnotation("d", book, new ReaderAnnotation("m_b", "highlight", "0", "测试内容", "", 10, 22, 2, false));
        SyncResult dupMarks = sync("d", null);
        assertFalse(dupMarks.ok);
        assertFalse(dupMarks.cloudConnectionFailed);
        assertTrue(dupMarks.message, dupMarks.message.contains("存在同位置的多条标注"));

        // 3. HTTP 401 -> real connection failure.
        store.replaceAnnotations("d", book, Collections.emptyList(), false);
        rejectMethod = "GET";
        rejectFile = LIBRARY;
        rejectCode = 401;
        SyncResult authFail = sync("d", null);
        assertFalse(authFail.ok);
        assertTrue(authFail.cloudConnectionFailed);
        assertTrue(authFail.message, authFail.message.contains("401"));

        // 4. Network error (UnknownHostException / SocketTimeoutException) -> real connection failure.
        ReaderDav timeoutDav = new ReaderDav(config, new OkHttpClient.Builder()
                .addInterceptor(chain -> {
                    throw new java.net.SocketTimeoutException("timed out");
                })
                .build());
        SyncResult timeoutFail = new DualReaderSync(null, store, "d", book, "phone1", "测试手机", null, config, timeoutDav)
                .run(null, "");
        assertFalse(timeoutFail.ok);
        assertTrue(timeoutFail.cloudConnectionFailed);
    }
}
