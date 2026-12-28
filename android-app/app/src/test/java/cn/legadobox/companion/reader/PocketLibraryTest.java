package cn.legadobox.companion.reader;

import static org.junit.Assert.*;
import cn.legadobox.companion.model.DeviceModels.DiscoveredDevice;
import java.io.*;
import java.net.InetAddress;
import java.net.ServerSocket;
import java.net.Socket;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.*;
import java.util.zip.ZipEntry;
import java.util.zip.ZipOutputStream;
import org.json.*;
import org.junit.*;
import org.junit.rules.TemporaryFolder;

public class PocketLibraryTest {
    @Rule public TemporaryFolder folder = new TemporaryFolder();

    private static ByteArrayInputStream content(String s) {
        return new ByteArrayInputStream(s.getBytes(StandardCharsets.UTF_8));
    }

    @Test public void onlyHttpsNoEmbeddedSecretsOrTraversal() throws Exception {
        JSONObject cfg = new JSONObject().put("user","reader").put("dir","legado/books").put("password","private");
        for (String url : new String[]{"http://dav.example.org","https://reader:key@example.org/","https://example.org/?token=abc","file:///tmp"}) {
            assertThrows(IOException.class,()->new ShelfDav(cfg.put("url",url)));
        }
        cfg.put("url","https://example.org/dav/");
        new ShelfDav(cfg);
        assertFalse(PocketLibrary.publicConfig(cfg).has("password"));
        assertThrows(IOException.class,()->new ShelfDav(cfg.put("dir","../other")));
    }

    @Test public void listingSupportsEscapingAndRejectsXmlEntities() throws Exception {
        String xml="<D:multistatus xmlns:D='DAV:'><D:response><D:href>/dav/</D:href></D:response>"
                +"<D:response><D:href>/dav/%E4%B9%A6+A%20B.epub</D:href><D:propstat><D:prop><D:getcontentlength>13</D:getcontentlength></D:prop></D:propstat></D:response>"
                +"<D:response><D:href>/dav/evil%2Ffile.txt</D:href></D:response></D:multistatus>";
        JSONObject files=ShelfDav.parseListing(content(xml));
        assertEquals(1,files.length());
        assertEquals(13,files.getLong("书+A B.epub"));
        assertThrows(IOException.class,()->ShelfDav.parseListing(content("<!DOCTYPE doc>"+xml)));
        assertThrows(Exception.class,()->ShelfDav.parseListing(content("<html/>")));
    }

    @Test public void matchByRemoteNameThenUniqueSizeOnly() throws Exception {
        JSONObject b = new JSONObject().put("fileSize",100).put("name","书名");
        JSONObject files = new JSONObject().put("其他.txt",100);
        assertEquals("其他.txt",new ShelfDav.Directory(files).candidate(b));
        files.put("重复.txt",100);
        assertEquals("",new ShelfDav.Directory(files).candidate(b));
        files.put("书名.txt",101);
        assertEquals("",new ShelfDav.Directory(files).candidate(b));
        b.put("remoteFile","legado/books/重复.txt");
        assertEquals("重复.txt",new ShelfDav.Directory(files).candidate(b));
        assertFalse(PocketLibrary.eligible(b));
        b.put("id","a").put("isLocal",true).put("hasLocalFile",true).put("bookUrl","local://one");
        assertTrue(PocketLibrary.eligible(b));
        assertFalse(PocketLibrary.eligible(b.put("pageMode",true)));
    }

    @Test public void verifiedCopyRejectsWrongEditionAndPartialTransfer() throws Exception {
        File tmp = folder.newFile();
        String hash = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad";
        for (String data:new String[]{"abd","ab","abcd"}) {
            assertThrows(IOException.class,()->ShelfDav.copyVerified(content(data),tmp,3,hash,p->{}));
        }
        ShelfDav.copyVerified(content("abc"),tmp,3,hash,p->assertEquals(100,p));
        assertArrayEquals("abc".getBytes(StandardCharsets.UTF_8), Files.readAllBytes(tmp.toPath()));
    }

    @Test public void readOnlyTransportNeverFollowsForeignHref() throws Exception {
        JSONObject config = new JSONObject().put("url","https://dav.example.org/storage/").put("dir","legado/books/")
                .put("user","sample").put("password","fixture");
        List<String> requests = new ArrayList<>();
        okhttp3.OkHttpClient fake = new okhttp3.OkHttpClient.Builder().addInterceptor(chain -> {
            okhttp3.Request req = chain.request();
            assertEquals("dav.example.org",req.url().host());
            assertEquals(okhttp3.Credentials.basic("sample","fixture"),req.header("Authorization"));
            requests.add(req.method()+" "+req.url().encodedPath());
            boolean list = req.method().equals("PROPFIND");
            if (list) assertEquals("1",req.header("Depth"));
            String data = list ? "<multistatus xmlns='DAV:'>"
                    +"<response><href>https://elsewhere.invalid/storage/legado/books/foreign.txt</href>"
                    +"<propstat><prop><getcontentlength>3</getcontentlength></prop></propstat></response>"
                    +"<response><href>/storage/other/outside.txt</href>"
                    +"<propstat><prop><getcontentlength>3</getcontentlength></prop></propstat></response>"
                    +"<response><href>/storage/legado/books/test%20book.txt</href>"
                    +"<propstat><prop><getcontentlength>3</getcontentlength></prop></propstat></response></multistatus>" : "abc";
            return new okhttp3.Response.Builder().protocol(okhttp3.Protocol.HTTP_1_1).code(list?207:200).message("OK")
                    .request(req).body(okhttp3.ResponseBody.create(data,okhttp3.MediaType.get("application/octet-stream"))).build();
        }).build();
        ShelfDav dav = new ShelfDav(config,fake);
        JSONObject files = dav.list();
        assertFalse(files.has("foreign.txt"));
        assertFalse(files.has("outside.txt"));
        assertEquals(1,files.length());
        assertEquals(3,files.getInt("test book.txt"));
        File tmp = folder.newFile();
        dav.download("test book.txt",new JSONObject().put("format","txt").put("fileSize",3)
                .put("sha256","ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"),tmp,p->{});
        assertEquals(Arrays.asList("PROPFIND /storage/legado/books/","GET /storage/legado/books/test%20book.txt"),requests);
    }

    @Test public void visibleCoversFollowKindleFilenameAndKeepLastImageOnFailure() throws Exception {
        LocalLibraryStore store = new LocalLibraryStore(folder.getRoot());
        ReaderSyncManager sync = new ReaderSyncManager(store,"client","phone");
        DiscoveredDevice dev = new DiscoveredDevice();
        dev.deviceId = "device";
        dev.ip = "127.0.0.1";
        File old = store.saveCoverBytes("device","book",new byte[]{1},"jpg");
        assertEquals("",store.coverSource("device","book"));
        byte[] image = Base64.getDecoder().decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=");
        List<String> requests = Collections.synchronizedList(new ArrayList<>());
        try (ServerSocket server = new ServerSocket(0, 5, InetAddress.getByName(dev.ip))) {
            dev.port = server.getLocalPort();
            Thread fixture = new Thread(() -> {
                while (!server.isClosed()) {
                    try (Socket client = server.accept()) {
                        BufferedReader in = new BufferedReader(new InputStreamReader(client.getInputStream(), StandardCharsets.US_ASCII));
                        String path = in.readLine().split(" ")[1];
                        requests.add(path);
                        for (String line; (line = in.readLine()) != null && !line.isEmpty();) {}
                        OutputStream out = client.getOutputStream();
                        boolean missing = path.endsWith("missing.png");
                        String headers = "HTTP/1.1 " + (missing ? "404 Not Found" : "200 OK") +
                                "\r\nContent-Type: image/png\r\nConnection: close\r\nContent-Length: " +
                                (missing ? 0 : image.length) + "\r\n\r\n";
                        out.write(headers.getBytes(StandardCharsets.US_ASCII));
                        if (!missing) out.write(image);
                    } catch (IOException closed) { return; }
                }
            });
            fixture.setDaemon(true);
            fixture.start();
            sync.cacheCoverForBook(dev,"","book","A.png",true,"",false);
            assertTrue(requests.isEmpty());
            sync.cacheCoverForBook(dev,"","book","A.png",true,"",true);
            assertFalse(old.exists());
            assertEquals("A.png",store.coverSource("device","book"));
            sync.cacheCoverForBook(dev,"","book","A.png",true,"",true);
            sync.cacheCoverForBook(dev,"","book","B.png",true,"",true);
            sync.cacheCoverForBook(dev,"","book","missing.png",true,"",true);
            String url = "/api/shelf/cover?file=";
            assertEquals(Arrays.asList(url+"A.png",url+"B.png",url+"missing.png"),requests);
            LocalLibraryStore reopened = new LocalLibraryStore(folder.getRoot());
            assertEquals("B.png",reopened.coverSource("device","book"));
            assertArrayEquals(image,Files.readAllBytes(reopened.getCoverFile("device","book").toPath()));
            reopened.clearCoverFiles("device","book");
            assertEquals("",reopened.coverSource("device","book"));
            assertNull(reopened.getCoverFile("device","book"));
        }
    }

    private static byte[] grayPng1x1() {
        return Base64.getDecoder().decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAAAAAA6fptVAAAACklEQVR4nGNgAAAAAgABSK+kcQAAAABJRU5ErkJggg==");
    }

    private static byte[] makeEpubWithCover(byte[] coverBytes, String coverName, String mediaType) throws Exception {
        ByteArrayOutputStream bos = new ByteArrayOutputStream();
        try (ZipOutputStream zos = new ZipOutputStream(bos)) {
            zos.putNextEntry(new ZipEntry("META-INF/container.xml"));
            zos.write("<container><rootfiles><rootfile full-path=\"content.opf\"/></rootfiles></container>".getBytes(StandardCharsets.UTF_8));
            zos.closeEntry();
            zos.putNextEntry(new ZipEntry("content.opf"));
            String opf = "<package><metadata><meta name=\"cover\" content=\"cv\"/></metadata><manifest>"
                    + "<item id=\"cv\" href=\"" + coverName + "\" media-type=\"" + mediaType + "\"/>"
                    + "</manifest></package>";
            zos.write(opf.getBytes(StandardCharsets.UTF_8));
            zos.closeEntry();
            zos.putNextEntry(new ZipEntry(coverName));
            zos.write(coverBytes);
            zos.closeEntry();
        }
        return bos.toByteArray();
    }

    @Test public void ensureLocalCoverUpgradesLegacyGrayscalePngFromEpubWithoutOverridingCustomImg() throws Exception {
        LocalLibraryStore store = new LocalLibraryStore(folder.getRoot());
        byte[] gray = grayPng1x1();
        byte[] colorJpg = new byte[]{(byte) 0xFF, (byte) 0xD8, (byte) 0xFF, (byte) 0xE0, 0x00, 0x10};
        byte[] epubBytes = makeEpubWithCover(colorJpg, "cover.jpg", "image/jpeg");

        // 1. Legacy grayscale cover.png without .img source heals directly from local book.epub
        File epubFile = new File(store.bookDir("dev", "b1"), "book.epub");
        epubFile.getParentFile().mkdirs();
        Files.write(epubFile.toPath(), epubBytes);
        store.saveCoverBytes("dev", "b1", gray, "png", "legacy_gray.png");
        File healed = store.ensureLocalCoverFile("dev", "b1");
        assertNotNull(healed);
        assertEquals("cover.jpg", healed.getName());
        assertArrayEquals(colorJpg, Files.readAllBytes(healed.toPath()));

        // 2. Custom .img cover is never overridden even if grayscale PNG
        File epubFile2 = new File(store.bookDir("dev", "b2"), "book.epub");
        epubFile2.getParentFile().mkdirs();
        Files.write(epubFile2.toPath(), epubBytes);
        store.saveCoverBytes("dev", "b2", gray, "png", "b2.img");
        File kept = store.ensureLocalCoverFile("dev", "b2");
        assertNotNull(kept);
        assertEquals("cover.png", kept.getName());
        assertArrayEquals(gray, Files.readAllBytes(kept.toPath()));
    }

    @Test public void autoPrecacheRefreshesCoverWhenRemoteCoverFileChanges() throws Exception {
        LocalLibraryStore store = new LocalLibraryStore(folder.getRoot());
        ReaderSyncManager sync = new ReaderSyncManager(store, "client", "phone");
        DiscoveredDevice dev = new DiscoveredDevice();
        dev.deviceId = "dev";
        dev.ip = "127.0.0.1";
        byte[] gray = grayPng1x1();
        byte[] colorJpg = new byte[]{(byte) 0xFF, (byte) 0xD8, (byte) 0xFF, (byte) 0xE0, 0x01, 0x02};
        File bookFile = new File(store.bookDir("dev", "b1"), "book.epub");
        bookFile.getParentFile().mkdirs();
        Files.write(bookFile.toPath(), new byte[]{1, 2, 3, 4});
        store.saveCoverBytes("dev", "b1", gray, "png", "old_gray.png");
        ReaderModels.ReadingProgress emptyProg = new ReaderModels.ReadingProgress("", 0, 0L, "", false, 0L);
        ReaderModels.CachedBookMeta meta = new ReaderModels.CachedBookMeta(
                "b1", "咸的玩笑", "刘震云", "epub", "book.epub",
                4L, "etag1", true, Collections.emptyList(),
                emptyProg, emptyProg, emptyProg, false, false, 1L, 1L, null, 0L, 0L, 0L,
                ShelfProgress.Stamp.observed(null, 0L)
        );
        store.saveBookMeta("dev", meta);
        String newCover = "epub-" + "a".repeat(64) + ".jpg";
        List<String> reqs = Collections.synchronizedList(new ArrayList<>());
        try (ServerSocket server = new ServerSocket(0, 5, InetAddress.getByName(dev.ip))) {
            dev.port = server.getLocalPort();
            Thread fixture = new Thread(() -> {
                while (!server.isClosed()) {
                    try (Socket client = server.accept()) {
                        BufferedReader in = new BufferedReader(new InputStreamReader(client.getInputStream(), StandardCharsets.US_ASCII));
                        String path = in.readLine().split(" ")[1];
                        reqs.add(path);
                        for (String line; (line = in.readLine()) != null && !line.isEmpty();) {}
                        OutputStream out = client.getOutputStream();
                        if (path.startsWith("/api/reader/bundle")) {
                            byte[] body = new JSONObject()
                                    .put("ok", true)
                                    .put("fileSize", 4)
                                    .put("fileName", "book.epub")
                                    .put("fileEtag", "etag1")
                                    .put("book", new JSONObject().put("id", "b1").put("hasCover", true).put("coverFile", newCover))
                                    .put("progress", new JSONObject())
                                    .put("annotations", new JSONArray())
                                    .put("chapters", new JSONArray())
                                    .toString().getBytes(StandardCharsets.UTF_8);
                            out.write(("HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nConnection: close\r\nContent-Length: " + body.length + "\r\n\r\n").getBytes(StandardCharsets.US_ASCII));
                            out.write(body);
                        } else if (path.startsWith("/api/shelf/cover")) {
                            out.write(("HTTP/1.1 200 OK\r\nContent-Type: image/jpeg\r\nConnection: close\r\nContent-Length: " + colorJpg.length + "\r\n\r\n").getBytes(StandardCharsets.US_ASCII));
                            out.write(colorJpg);
                        } else {
                            out.write("HTTP/1.1 404 Not Found\r\nConnection: close\r\nContent-Length: 0\r\n\r\n".getBytes(StandardCharsets.US_ASCII));
                        }
                    } catch (IOException | JSONException closed) { return; }
                }
            });
            fixture.setDaemon(true);
            fixture.start();
            sync.autoPrecacheRecentBook(dev, "", "b1");
            assertEquals(newCover, store.coverSource("dev", "b1"));
            assertArrayEquals(colorJpg, Files.readAllBytes(store.getCoverFile("dev", "b1").toPath()));
            assertTrue(reqs.stream().anyMatch(p -> p.equals("/api/shelf/cover?file=" + newCover)));
        }
    }

    @Test public void shelfDatesUseTheSameUnitBeforeTakingTheLatest() throws Exception {
        assertEquals(0, PocketLibrary.openedMillis(-1));
        assertEquals(0, PocketLibrary.openedMillis(0));
        assertEquals(1700000000000L, PocketLibrary.openedMillis(1700000000L));
        assertEquals(1700000000123L, PocketLibrary.openedMillis(1700000000123L));
        LocalLibraryStore store = new LocalLibraryStore(folder.getRoot());
        PocketLibrary pocket = new PocketLibrary(store,null,null,null,null);
        JSONObject b = new JSONObject().put("id","book").put("lastOpened",1700000000123L);
        PocketLibrary.Entry e = new PocketLibrary.Entry("device", b);
        JSONObject info = new JSONObject().put("format","txt").put("progress",new JSONObject())
                .put("chapters",new JSONArray().put(new JSONObject().put("title","开篇").put("end",5)));
        File tmp = folder.newFile();
        Files.write(tmp.toPath(),"hello".getBytes(StandardCharsets.UTF_8));
        PocketLibrary.install(store,e,info,tmp);
        store.saveLocalProgress(e.device,e.id,new ReaderModels.ReadingProgress("",0,1,"",false,1700000100L));
        assertEquals(1700000100000L,pocket.cachedRow(e).getLong("last"));
        b.put("lastOpened",1700000100123L);
        assertEquals(1700000100123L,pocket.cachedRow(e).getLong("last"));
    }

    @Test public void scopedInstallAndProtectedCleanup() throws Exception {
        LocalLibraryStore store=new LocalLibraryStore(folder.getRoot());
        JSONObject b=new JSONObject().put("id","shared").put("name","书名").put("readerProgress",new JSONObject().put("offset",2));
        PocketLibrary.Entry first=new PocketLibrary.Entry("devA",b);
        PocketLibrary.Entry other=new PocketLibrary.Entry("devB",b);
        assertNotEquals(first.key,other.key);
        first.remote="书名.txt";
        JSONObject info=new JSONObject().put("format","txt").put("chapters",new JSONArray().put(new JSONObject().put("title","开篇").put("start",0).put("end",5)))
                .put("annotations",new JSONArray().put(new JSONObject().put("id","n1").put("kind","note").put("quote","hello")));
        File tmp=folder.newFile();
        Files.write(tmp.toPath(),"hello".getBytes(StandardCharsets.UTF_8));
        PocketLibrary.install(store,first,info,tmp);
        assertEquals(2,store.getBookMeta("devA","shared").localProgress.offset);
        assertNull(store.getBookMeta("devB","shared"));
        assertEquals(1,store.listCachedBooks("devA").size());
        store.addReadingSeconds("devA","shared",9);
        assertFalse(store.evictOriginal("devA","shared"));
        store.clearReadingTimeDirty("devA","shared");
        assertTrue(store.evictOriginal("devA","shared"));
        assertTrue(store.listCachedBooks("devA").isEmpty());
        assertEquals(1,store.getAnnotations("devA","shared").size());
        assertNotNull(store.getBookMeta("devA","shared"));
    }

    @Test public void dirtyLabelAndPasswordPreservationOnEdit() throws Exception {
        assertEquals("", PocketLibrary.buildDirtyLabel(false, false, false, false));
        assertEquals("进度待同步", PocketLibrary.buildDirtyLabel(true, false, false, false));
        assertEquals("阅读时长待同步", PocketLibrary.buildDirtyLabel(false, false, true, false));
        assertEquals("云端记录待同步", PocketLibrary.buildDirtyLabel(false, false, false, true));
        assertEquals("进度与划线笔记待同步", PocketLibrary.buildDirtyLabel(true, true, false, false));
        assertEquals("进度、划线笔记、阅读时长待同步", PocketLibrary.buildDirtyLabel(true, true, true, true));

        JSONObject existing = new JSONObject()
                .put("url", "https://dav.example.org/dav/")
                .put("user", "reader")
                .put("dir", "legado/books")
                .put("password", "saved-secret");
        JSONObject profiles = new JSONObject().put("p1", existing);

        JSONObject sameHostEdit = new JSONObject()
                .put("editProfile", "p1")
                .put("url", "https://dav.example.org/dav")
                .put("user", " reader ")
                .put("password", "");
        assertEquals("saved-secret", PocketLibrary.resolvePassword(sameHostEdit, profiles));

        JSONObject replacePwd = new JSONObject(sameHostEdit.toString()).put("password", "new-secret");
        assertEquals("new-secret", PocketLibrary.resolvePassword(replacePwd, profiles));

        JSONObject changedUrl = new JSONObject(sameHostEdit.toString()).put("url", "https://other.example.org/dav");
        IOException err = assertThrows(IOException.class, () -> PocketLibrary.resolvePassword(changedUrl, profiles));
        assertEquals("修改服务地址或账号时请重新输入密码", err.getMessage());

        JSONObject changedUser = new JSONObject(sameHostEdit.toString()).put("user", "other");
        assertThrows(IOException.class, () -> PocketLibrary.resolvePassword(changedUser, profiles));
    }

    @Test public void connectionFailureClassifierAndPendingSyncException() {
        assertTrue(ReaderDav.isConnectionFailure(new ReaderDav.HttpFailure("读取", 401)));
        assertTrue(ReaderDav.isConnectionFailure(new java.net.UnknownHostException("host")));
        assertTrue(ReaderDav.isConnectionFailure(new java.net.SocketTimeoutException("timeout")));
        assertTrue(ReaderDav.isConnectionFailure(new java.net.ConnectException("refused")));
        assertTrue(ReaderDav.isConnectionFailure(new javax.net.ssl.SSLException("tls")));
        assertFalse(ReaderDav.isConnectionFailure(new IOException("存在同位置的多条标注，已保留原记录")));
        assertFalse(ReaderDav.isConnectionFailure(new JSONException("missing book")));

        PocketLibrary.PendingSync pending = new PocketLibrary.PendingSync("1 本未同步，请打开对应书籍处理");
        assertTrue(pending instanceof IOException);
        assertEquals("1 本未同步，请打开对应书籍处理", pending.getMessage());
    }
}
