package cn.legadobox.companion.reader;

import static org.junit.Assert.*;
import cn.legadobox.companion.reader.ReaderModels.CachedBookMeta;
import cn.legadobox.companion.reader.ReaderModels.ChapterEntry;
import cn.legadobox.companion.reader.ReaderModels.ReadingProgress;
import java.io.FileOutputStream;
import java.util.Arrays;
import java.util.zip.ZipEntry;
import java.util.zip.ZipOutputStream;
import org.json.JSONArray;
import org.json.JSONObject;
import org.junit.*;
import org.junit.rules.TemporaryFolder;

public class ShelfProgressTest {
    @Rule public TemporaryFolder folder = new TemporaryFolder();
    private LocalLibraryStore store;
    private PocketLibrary pocket;

    @Before public void setup() {
        store = new LocalLibraryStore(folder.getRoot());
        pocket = new PocketLibrary(store, null, null, null, null);
    }

    private void cache(String device) throws Exception {
        ReadingProgress p = new ReadingProgress("", 0, 0, "", false, 1);
        store.saveBookMeta(device, new CachedBookMeta("shared","书","","epub","book.epub",
                0,"",false,Arrays.asList(new ChapterEntry(0,"序","a.xhtml",0,0,0),
                new ChapterEntry(1,"正文","b.xhtml",0,0,0)),p,p,p,false,false,1,1));
        try (ZipOutputStream zip = new ZipOutputStream(new FileOutputStream(store.getBookFile(device,"shared","epub")))) {
            for (String name : new String[]{"a.xhtml","b.xhtml"}) {
                zip.putNextEntry(new ZipEntry("OPS/" + name));
                byte[] data = new byte[name.startsWith("a") ? 100 : 900];
                Arrays.fill(data, (byte)'x');
                zip.write(data);
                zip.closeEntry();
            }
        }
    }

    private PocketLibrary.Entry shelf(String device, int pct, long at) throws Exception {
        JSONObject book = new JSONObject().put("id","shared").put("isLocal",true)
                .put("hasLocalFile",true).put("bookUrl","local://shared").put("chapterIndex",2)
                .put("chapterTotal",2).put("chapterTitle","远端章节").put("progressPct",pct)
                .put("finished",pct == 100);
        pocket.saveShelf(device,new JSONObject().put("updated",at).put("items",new JSONArray().put(book)));
        return new PocketLibrary.Entry(device,book,at);
    }

    private JSONObject check(PocketLibrary.Entry e, int pct, String title) throws Exception {
        JSONObject row = pocket.cachedRow(e);
        assertEquals(pct,row.getInt("pc"));
        assertEquals(title,row.getString("chapter"));
        JSONObject item = new JSONObject(store.buildOfflineLibraryJson(e.device)).getJSONObject("books").getJSONObject(e.id);
        assertEquals(pct,item.getInt("progressPct"));
        assertEquals(title,item.getString("chapterTitle"));
        assertEquals(pct == 100,item.getBoolean("finished"));
        return row;
    }

    @Test public void legacyCacheHonorsShelfIncludingZeroAndFinished() throws Exception {
        cache("a");
        cache("b");
        PocketLibrary.Entry other = shelf("b",77,1);
        for (int pct : new int[]{24,18,4,1,0,100}) {
            check(shelf("a",pct,2),pct,"远端章节");
        }
        check(other,77,"远端章节");
    }

    @Test public void notesAndTimeAloneDoNotOverrideShelf() throws Exception {
        cache("a");
        PocketLibrary.Entry e = shelf("a",24,1);
        store.addReadingSeconds("a",e.id,5);
        assertTrue(check(e,24,"远端章节").getBoolean("dirty"));
        store.replaceAnnotations("a",e.id,java.util.Collections.emptyList(),true);
        check(e,24,"远端章节");
    }

    @Test public void offlinePositionUsesEpubWeightsAndUpdatesWithinChapter() throws Exception {
        cache("a");
        PocketLibrary.Entry e = shelf("a",24,1);
        store.saveLocalProgress("a",e.id,new ReadingProgress("",1,0,"",false,2));
        check(e,10,"正文");
        store.saveLocalProgress("a",e.id,new ReadingProgress("",1,450,"",false,3,true));
        check(e,55,"正文");
        store.saveLocalProgress("a",e.id,new ReadingProgress("",1,450,"",true,4));
        check(e,100,"正文");
    }

    @Test public void pushCannotReuseOldSnapshotOrPrePushBundle() throws Exception {
        cache("a");
        PocketLibrary.Entry e = shelf("a",24,1);
        ReadingProgress next = new ReadingProgress("",1,450,"",false,3);
        store.saveLocalProgress("a",e.id,next);
        LocalLibraryStore.SyncSnapshot sent = store.snapshot("a",e.id);
        CachedBookMeta m = sent.meta;
        ShelfProgress.Stamp stamp = ShelfProgress.Stamp.synced(next,m.baseProgress,e.book,2);
        CachedBookMeta merged = new CachedBookMeta(e.id,m.name,"",m.format,m.fileName,0,"",false,
                m.chapters,next,next,next,false,false,3,m.cachedAt,null,0,0,3,stamp);
        assertFalse(store.commitSync("a",sent,merged,null));
        store.touchBookOpened("a",e.id);
        assertFalse(check(e,55,"正文").getBoolean("dirty"));
        check(shelf("a",54,stamp.at + 1),54,"远端章节");
    }
}
