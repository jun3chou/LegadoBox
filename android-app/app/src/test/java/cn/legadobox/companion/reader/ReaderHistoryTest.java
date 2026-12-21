package cn.legadobox.companion.reader;

import java.io.*;
import java.util.*;
import java.nio.charset.StandardCharsets;
import okhttp3.*;
import okio.Buffer;
import org.json.*;
import org.junit.*;
import org.junit.rules.TemporaryFolder;
import static org.junit.Assert.*;

public class ReaderHistoryTest {
    @Rule public TemporaryFolder folder = new TemporaryFolder();
    static final String TOKEN = "abcdefghijklmnopqrstuv";
    static final String BOOK = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa";
    static final String OTHER = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb";
    LocalLibraryStore store;
    JSONObject cfg;
    String tag = TOKEN, cloud, tmp;
    boolean lose, stale, collision;
    int reads, writes, cleaned;
    @Before
    public void setup() throws Exception {
        store = new LocalLibraryStore(folder.getRoot());
        cfg = new JSONObject().put("url", "https://dav.jianguoyun.com/dav");
        cloud = "{\"kindle\":{\"total\":9}}";
    }
    ReaderDav dav() throws Exception {
        return new ReaderDav(cfg,
                new OkHttpClient.Builder()
                        .addInterceptor(chain -> {
                            Request r = chain.request();
                            String file = r.url().encodedPath();
                            int code = 200;
                            String s = "";
                            if ("GET".equals(r.method())) {
                                reads++;
                                if (cloud == null)
                                    code = 404;
                                else
                                    s = cloud;
                            } else if ("PUT".equals(r.method())) {
                                Buffer b = new Buffer();
                                r.body().writeTo(b);
                                if (file.endsWith(".tmp")) {
                                    assertEquals("*", r.header("If-None-Match"));
                                    tmp = b.readUtf8();
                                    code = 201;
                                } else {
                                    assertEquals(tag, r.header("If-Match"));
                                    writes++;
                                    if (stale) {
                                        stale = false;
                                        tag = "abcdefghijklmnopqrstuw";
                                        code = 412;
                                        cloud = "{\"kindle\":{\"total\":19}}";
                                    } else {
                                        cloud = b.readUtf8();
                                        code = 204;
                                        if (lose) {
                                            lose = false;
                                            throw new IOException("lost");
                                        }
                                    }
                                }
                            } else if ("MOVE".equals(r.method())) {
                                assertEquals("F", r.header("Overwrite"));
                                assertEquals("https://dav.jianguoyun.com/dav/kindle-legado/legado/"
                                             + "reading_stats_v1.json",
                                        r.header("Destination"));
                                if (collision) {
                                    cloud = "{\"kindle\":{\"total\":11}}";
                                    code = 409;
                                } else {
                                    cloud = tmp;
                                    code = 201;
                                }
                            } else {
                                assertEquals("DELETE", r.method());
                                assertTrue(file.endsWith(".tmp"));
                                cleaned++;
                                code = 204;
                            }
                            return new Response.Builder()
                                    .request(r)
                                    .code(code)
                                    .protocol(Protocol.HTTP_1_1)
                                    .message("mock")
                                    .header("ETag", tag)
                                    .body(ResponseBody.create(s, MediaType.get("application/json")))
                                    .build();
                        })
                        .build());
    }
    private void upload() throws Exception {
        PhoneHistory.backfill(store, "kindle", "client", cfg, dav());
    }
    private JSONObject mobile() throws Exception {
        return new JSONObject(cloud).getJSONObject(NativeReaderData.phoneId("client"));
    }
    private JSONObject sample(long n, long prev) throws Exception {
        return new JSONObject()
                .put("days", new JSONObject().put("20261221", n).put("20251231", prev))
                .put("dirty", false);
    }
    private void seed() throws Exception {
        JSONObject raw = new JSONObject().put(BOOK, sample(1780, 9425)).put(OTHER, sample(40, 0));
        LocalLibraryStore.writeAtomic(new File(store.deviceDir("kindle"), "reading_time.json"),
                raw.toString().getBytes(StandardCharsets.UTF_8));
    }
    @Test
    public void includesCleanEvictedBooksAndRetriesAfterLostReply() throws Exception {
        seed();
        lose = true;
        assertThrows(IOException.class, () -> upload());
        upload();
        upload();
        assertEquals(2, reads);
        assertEquals(1, writes);
        assertEquals(11245, mobile().getInt("total"));
        assertEquals(1820, mobile().getJSONObject("days").getInt("20261221"));
        assertEquals(9425, mobile().getJSONObject("years").getInt("2025"));
        PhoneHistory.reset(store, "kindle");
        upload();
        assertEquals(1, writes);
        assertEquals(9, new JSONObject(cloud).getJSONObject("kindle").getInt("total"));
    }
    @Test
    public void staleVersionRecomputesAndPreservesConcurrentKindle() throws Exception {
        seed();
        stale = true;
        upload();
        assertEquals(2, writes);
        assertEquals(19, new JSONObject(cloud).getJSONObject("kindle").getInt("total"));
        assertEquals(11245, mobile().getInt("total"));
    }
    @Test
    public void historyAndRegularBookSyncShareCounters() throws Exception {
        seed();
        upload();
        Map<String, Long> daily = new HashMap<>();
        daily.put("20261221", 1785L);
        Map<String, Long> next = PhoneHistory
                                         .record(store, PhoneHistory.account(cfg), "kindle", "client",
                                                 Collections.singletonMap(BOOK, daily))
                                         .get(BOOK);
        dav().update(ReaderDav.TIME, doc -> NativeReaderData.time(doc, "client", BOOK, "book", next));
        assertEquals(11250, mobile().getInt("total"));
        PhoneHistory.reset(store, "kindle");
        upload();
        assertEquals(11250, mobile().getInt("total"));
    }
    @Test
    public void protectsConcurrentCreates() throws Exception {
        seed();
        cloud = null;
        collision = true;
        upload();
        assertEquals(1, cleaned);
        assertEquals(11, new JSONObject(cloud).getJSONObject("kindle").getInt("total"));
        assertEquals(11245, mobile().getInt("total"));
    }
    @Test
    public void createsNewStatsViaMove() throws Exception {
        seed();
        cloud = null;
        upload();
        assertEquals(11245, mobile().getInt("total"));
        assertEquals(0, writes);
    }
    @Test
    public void rejectsWeakUnknownAndForeignTokens() throws Exception {
        seed();
        for (String invalid :
                Arrays.asList("W/\"weak\"", "W/abcdefghijklmnopqrst", "*", "short", "", "a,b", "\"x\", \"y\"")) {
            tag = invalid;
            assertThrows(IOException.class, () -> upload());
        }
        tag = TOKEN;
        cfg.put("url", "https://dav.jianguoyun.com.example.invalid/dav");
        assertThrows(IOException.class, () -> upload());
        assertEquals(0, writes);
    }
    @Test
    public void noTimeNoNetwork() throws Exception {
        upload();
        assertEquals(0, reads);
    }
}
