package cn.legadobox.companion.reader;

import static org.junit.Assert.*;

import cn.legadobox.companion.reader.ReaderModels.CachedBookMeta;
import cn.legadobox.companion.reader.ReaderModels.ReadingProgress;
import java.io.File;
import java.nio.file.Files;
import java.nio.charset.StandardCharsets;
import java.util.Collections;
import org.json.JSONObject;
import org.junit.Before;
import org.junit.Rule;
import org.junit.Test;
import org.junit.rules.TemporaryFolder;

public class ConfirmedTimeTest {
    @Rule public TemporaryFolder folder = new TemporaryFolder();
    private LocalLibraryStore store;
    private long displayed;

    @Before public void setup() {
        store = new LocalLibraryStore(folder.getRoot());
        ReadingProgress p = new ReadingProgress("", 0, 0, "", false, 1);
        store.saveBookMeta("d", new CachedBookMeta("b","书","","txt","book.txt",
                0,"",false,Collections.emptyList(),p,p,p,false,false,1,1));
        store.setTimeListener((device,day,seconds) -> {
            assertEquals("d",device);
            assertTrue(day.matches("[0-9]{8}"));
            displayed += seconds;
        });
        store.addReadingSeconds("d","b",90);
    }

    @Test public void noOptimisticCreditOrDoubleCreditOnReplay() throws Exception {
        assertEquals(0,displayed);
        LocalLibraryStore.SyncSnapshot snapshot = store.snapshot("d","b");
        store.commitSync("d",snapshot,snapshot.meta,null,90);
        assertEquals(90,displayed);
        store.commitSync("d",snapshot,snapshot.meta,null,90);
        assertEquals(90,displayed);
        store.addReadingSeconds("d","b",10);
        snapshot = store.snapshot("d","b");
        store.commitSync("d",snapshot,snapshot.meta,null,0);
        assertEquals(90,displayed);
    }

    @Test public void concurrentReadingWaitsForNextAcknowledgement() throws Exception {
        LocalLibraryStore.SyncSnapshot snapshot = store.snapshot("d","b");
        store.addReadingSeconds("d","b",30);
        assertTrue(store.commitSync("d",snapshot,snapshot.meta,null,90));
        assertEquals(90,displayed);
        assertEquals(30,store.getPendingReadingSeconds("d","b"));
        snapshot = store.snapshot("d","b");
        assertFalse(store.commitSync("d",snapshot,snapshot.meta,null,30));
        assertEquals(120,displayed);
    }

    @Test public void yesterdayIsExcludedFromMultiDaySync() throws Exception {
        File ledger = new File(store.deviceDir("d"),"reading_time.json");
        JSONObject json = new JSONObject(new String(Files.readAllBytes(ledger.toPath()),StandardCharsets.UTF_8));
        JSONObject book = json.getJSONObject("b");
        book.getJSONObject("days").put("20200101",760);
        book.getJSONObject("pendingDays").put("20200101",60);
        book.put("pendingSec",150);
        Files.write(ledger.toPath(),json.toString().getBytes(StandardCharsets.UTF_8));
        LocalLibraryStore.SyncSnapshot snapshot = store.snapshot("d","b");
        store.commitSync("d",snapshot,snapshot.meta,null,150);
        assertEquals(90,displayed);
    }

    @Test public void oldActivityCannotRemoveNewListener() throws Exception {
        LocalLibraryStore.TimeListener old = (device,day,sec) -> fail();
        store.removeTimeListener(old);
        LocalLibraryStore.SyncSnapshot snapshot = store.snapshot("d","b");
        store.commitSync("d",snapshot,snapshot.meta,null,20);
        assertEquals(20,displayed);
    }
}
