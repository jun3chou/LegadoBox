package cn.legadobox.companion.reader;

import org.junit.Test;
import static org.junit.Assert.*;

public class ReaderExitSyncTest {
    @Test public void returningOfflineLeavesOnlyOneOwnerForThatBook() {
        ReaderExitSync exit = new ReaderExitSync("a", "one", false);
        assertEquals("one", exit.skip("a", false, false));
        assertEquals("", exit.skip("b", false, false));
        assertEquals("", exit.skip("a", true, false));
        // An actual reconnect can now deliver the missing LAN update.
        assertEquals("", exit.skip("a", false, true));
    }

    @Test public void onlineExitOwnsBothRoutesButNotManualRetry() {
        ReaderExitSync exit = new ReaderExitSync("a", "one", true);
        assertEquals("one", exit.skip("a", false, true));
        assertEquals("one", exit.skip("a", false, false));
        assertEquals("", exit.skip("a", true, true));
        assertEquals("", exit.skip("b", false, true));
    }
}
