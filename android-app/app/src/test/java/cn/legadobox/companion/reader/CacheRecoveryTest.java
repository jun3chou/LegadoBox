package cn.legadobox.companion.reader;

import static org.junit.Assert.*;

import cn.legadobox.companion.model.DeviceModels.DiscoveredDevice;
import cn.legadobox.companion.reader.ReaderSyncManager.CacheResult;
import java.io.BufferedReader;
import java.io.InputStreamReader;
import java.io.IOException;
import java.net.InetAddress;
import java.net.ServerSocket;
import java.net.Socket;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.List;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.FutureTask;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicInteger;
import org.junit.*;
import org.junit.rules.TemporaryFolder;

public class CacheRecoveryTest {
    private static final String OK = "{\"ok\":true,\"book\":{\"id\":\"private-book\"},"
            + "\"format\":\"txt\",\"fileSize\":4,\"legadoRunning\":true}";
    private record Reply(int code, String type, String body) {}
    private static final Reply VALID = new Reply(200, "application/json", OK);
    private static final Reply EMPTY = new Reply(200, "application/json", "");

    @Rule public TemporaryFolder root = new TemporaryFolder();
    private final DiscoveredDevice dev = new DiscoveredDevice();
    private final AtomicInteger bundles = new AtomicInteger(), files = new AtomicInteger();
    private final List<String> logs = new ArrayList<>();
    private volatile Reply[] responses = {VALID};
    private volatile int fileCode = 200;
    private ServerSocket server;
    private FutureTask<Void> fixture;
    private ReaderSyncManager sync;
    private LocalLibraryStore store;

    @Before public void setUp() throws Exception {
        store = new LocalLibraryStore(root.getRoot());
        sync = new ReaderSyncManager(store, "private-client", "private-name");
        sync.observeTransfer(n -> {}, logs::add);
        dev.deviceId = "private-device";
        dev.ip = "127.0.0.1";
        dev.version = "5.1.1";
        server = new ServerSocket(0, 5, InetAddress.getByName(dev.ip));
        dev.port = server.getLocalPort();
        fixture = new FutureTask<>(() -> {
            while (!server.isClosed()) {
                try (Socket socket = server.accept()) {
                    socket.setSoTimeout(3000);
                    BufferedReader in = new BufferedReader(new InputStreamReader(socket.getInputStream(), StandardCharsets.UTF_8));
                    String request = in.readLine();
                    String line;
                    while ((line = in.readLine()) != null && !line.isEmpty()) { }
                    Reply reply;
                    if (request.startsWith("GET /api/reader/file?")) {
                        files.incrementAndGet();
                        reply = new Reply(fileCode, "text/plain", "book");
                    } else {
                        assertTrue(request.startsWith("GET /api/reader/bundle?"));
                        Reply[] plan = responses;
                        reply = plan[Math.min(bundles.getAndIncrement(), plan.length - 1)];
                    }
                    byte[] bytes = reply.body.getBytes(StandardCharsets.UTF_8);
                    String headers = "HTTP/1.1 " + reply.code + " Test\r\nContent-Type: " + reply.type
                            + "\r\nContent-Length: " + bytes.length + "\r\nConnection: close\r\n\r\n";
                    socket.getOutputStream().write(headers.getBytes(StandardCharsets.UTF_8));
                    socket.getOutputStream().write(bytes);
                } catch (IOException e) {
                    if (!server.isClosed()) throw e;
                }
            }
            return null;
        });
        new Thread(fixture).start();
    }

    @After public void tearDown() throws Exception {
        server.close();
        fixture.get(4, TimeUnit.SECONDS);
    }

    private CacheResult fetch() {
        return sync.cacheBookFromKindle(dev, "private-token", "private-book");
    }

    @Test public void oldReleasesStopBeforeNetworkButReaderPreviewWorks() throws Exception {
        for (String version : new String[]{"4.0.1","v5.0.1"}) {
            dev.version = version;
            CacheResult result = fetch();
            assertTrue(result.error.contains("5.1.0"));
            assertThrows(PocketLibrary.CachePaused.class, () -> PocketLibrary.checkCacheResult(result, false));
            PocketLibrary.checkCacheResult(result, true);
        }
        assertEquals(0, bundles.get());
        for (String version : new String[]{"5.0.1-mobile-reader-r9","v5.1.0","5.10.0",""}) {
            dev.version = version;
            assertTrue(fetch().ok);
        }
        assertEquals(4, bundles.get());
    }

    @Test public void unknownRouteIsNotMissingBook() throws Exception {
        dev.version = "";
        responses = new Reply[]{new Reply(404, "text/plain", "404 page not found")};
        CacheResult missing = fetch();
        assertTrue(missing.pauseQueue);
        assertTrue(missing.error.contains("缓存接口"));
        responses = new Reply[]{new Reply(404, "application/json", "{\"ok\":false,\"error\":\"未找到书籍\"}")};
        CacheResult book = fetch();
        assertFalse(book.pauseQueue);
        assertEquals("未找到书籍", book.error);
        assertEquals(IOException.class, assertThrows(IOException.class,
                () -> PocketLibrary.checkCacheResult(book, false)).getClass());
        assertEquals(2, bundles.get());
        assertEquals(0, files.get());
    }

    @Test public void emptyAndHtmlRecoverWithoutReplayingFileOrLeakingBody() {
        responses = new Reply[]{EMPTY, new Reply(200, "text/html; charset=private-data", "<private>"), VALID};
        assertTrue(fetch().ok);
        assertEquals(3, bundles.get());
        assertEquals(1, files.get());
        assertEquals(2, logs.size());
        assertTrue(logs.get(0).contains("bytes=0"));
        assertTrue(logs.get(1).contains("kindle=5.1.1 attempt=2"));
        assertTrue(logs.get(1).contains("http=200 type=text/html bytes=9 json=false"));
        assertFalse(logs.toString().contains("private"));
        assertFalse(logs.toString().contains(dev.ip));
    }

    @Test public void malformedResponseStopsAfterTwoRetriesAndAllowsCloud() throws Exception {
        responses = new Reply[]{new Reply(200, "application/json", "{\"book\":")};
        CacheResult result = fetch();
        assertTrue(result.error.contains("解析"));
        assertEquals(3, bundles.get());
        assertEquals(0, files.get());
        assertThrows(PocketLibrary.CachePaused.class, () -> PocketLibrary.checkCacheResult(result, false));
        PocketLibrary.checkCacheResult(result, true);
    }

    @Test public void noRetryOutsideShelfAndNoDownloadOfIncompleteBundle() {
        sync = new ReaderSyncManager(store, "client", "phone");
        responses = new Reply[]{EMPTY, new Reply(200, "application/json", "{\"ok\":true}")};
        assertTrue(fetch().error.contains("为空"));
        assertTrue(fetch().error.contains("不完整"));
        assertEquals(2, bundles.get());
        assertEquals(0, files.get());
    }

    @Test public void transientHttpRecoversButFileErrorIsNotReplayed() {
        responses = new Reply[]{new Reply(503, "text/plain", "busy"), VALID};
        fileCode = 503;
        assertTrue(fetch().error.contains("下载书籍文件失败"));
        assertEquals(2, bundles.get());
        assertEquals(1, files.get());
    }

    @Test public void unsupportedFormatAndBookSpecificErrorsDoNotPause() {
        for (int code : new int[]{422, 500}) {
            responses = new Reply[]{new Reply(code, "application/json", "{\"ok\":false,\"error\":\"本书不可用\"}")};
            CacheResult result = fetch();
            assertFalse(result.pauseQueue);
            assertEquals("本书不可用", result.error);
        }
        assertEquals(2, bundles.get());
        assertEquals(0, files.get());
    }

    @Test public void authNeitherRetriesNorFallsBackToCloud() {
        responses = new Reply[]{new Reply(401, "application/json", "{}")};
        CacheResult result = fetch();
        assertTrue(result.needsAuth);
        assertThrows(PocketLibrary.CachePaused.class, () -> PocketLibrary.checkCacheResult(result, true));
        assertEquals(1, bundles.get());
    }

    @Test public void cancellationDuringBackoffPreventsNextRequest() throws Exception {
        responses = new Reply[]{EMPTY, VALID};
        CountDownLatch first = new CountDownLatch(1);
        sync.observeTransfer(n -> {}, msg -> first.countDown());
        FutureTask<CacheResult> result = new FutureTask<>(this::fetch);
        new Thread(result).start();
        assertTrue(first.await(3, TimeUnit.SECONDS));
        sync.cancelTransfer();
        assertEquals("缓存已取消", result.get(2, TimeUnit.SECONDS).error);
        assertEquals(1, bundles.get());
        assertEquals(0, files.get());
    }

    @Test public void connectionFailureIsReportedSeparately() throws Exception {
        server.close();
        CacheResult result = fetch();
        assertTrue(result.error.contains("网络连接异常"));
        assertTrue(result.pauseQueue);
        assertEquals(3, logs.size());
    }
}
