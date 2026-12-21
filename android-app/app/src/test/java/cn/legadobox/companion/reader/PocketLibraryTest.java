package cn.legadobox.companion.reader;

import static org.junit.Assert.*;
import java.io.*;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.*;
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
            String data = list ? "<multistatus xmlns='DAV:'><response><href>https://elsewhere.invalid/path/test%20book.txt</href>"
                    +"<propstat><prop><getcontentlength>3</getcontentlength></prop></propstat></response></multistatus>" : "abc";
            return new okhttp3.Response.Builder().protocol(okhttp3.Protocol.HTTP_1_1).code(list?207:200).message("OK")
                    .request(req).body(okhttp3.ResponseBody.create(data,okhttp3.MediaType.get("application/octet-stream"))).build();
        }).build();
        ShelfDav dav = new ShelfDav(config,fake);
        JSONObject files = dav.list();
        assertEquals(3,files.getInt("test book.txt"));
        File tmp = folder.newFile();
        dav.download("test book.txt",new JSONObject().put("format","txt").put("fileSize",3)
                .put("sha256","ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"),tmp,p->{});
        assertEquals(Arrays.asList("PROPFIND /storage/legado/books/","GET /storage/legado/books/test%20book.txt"),requests);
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
}
