package cn.legadobox.companion.remote;

import static org.junit.Assert.*;
import org.junit.Test;

public class BlePolicyTest {
    @Test public void onlyVisibleOrExplicitBackgroundOwnsBluetooth() {
        assertFalse(BlePolicy.keep(false, true, true));
        assertFalse(BlePolicy.keep(true, false, false));
        assertTrue(BlePolicy.keep(true, true, false));
        assertTrue(BlePolicy.keep(true, false, true));
    }

    @Test public void retriesBackOffThenStop() {
        int last = 0;
        for (int i = 0; i < 4; i++) {
            int delay = BlePolicy.delay(i);
            assertTrue(delay > last);
            last = delay;
        }
        assertEquals(-1, BlePolicy.delay(4));
        assertEquals(-1, BlePolicy.delay(-1));
    }

    @Test public void switchingKindleRequiresClearingPinnedPeer() {
        assertTrue(BlePolicy.allowedPeer("", "a"));
        assertTrue(BlePolicy.allowedPeer("a", "a"));
        assertFalse(BlePolicy.allowedPeer("a", "b"));
        assertFalse(BlePolicy.allowedPeer("", ""));
        assertTrue(BlePolicy.isIgnoredPeer("a", "a"));
        assertFalse(BlePolicy.isIgnoredPeer("a", "b"));
        assertFalse(BlePolicy.isIgnoredPeer("", "a"));
    }

    @Test public void noMediaLoopForDisconnectedOrVisibleBle() {
        assertFalse(BlePolicy.useMedia(true, false, false, false, true));
        assertFalse(BlePolicy.useMedia(true, true, true, true, true));
        assertTrue(BlePolicy.useMedia(true, true, false, false, true));
        assertTrue(BlePolicy.useMedia(true, true, false, false, false));
        assertFalse(BlePolicy.useMedia(true, true, true, false, false));
    }

    @Test public void existingWifiMediaModesRemainAvailable() {
        assertTrue(BlePolicy.useMedia(false, false, true, true, true));
        assertFalse(BlePolicy.useMedia(false, false, true, false, false));
        assertTrue(BlePolicy.useMedia(false, false, false, false, false));
    }

    @Test public void timeoutUsesRealElapsedTimeAndRejectsStaleBootState() {
        assertFalse(BlePolicy.expired(1000, 900999, 15));
        assertTrue(BlePolicy.expired(1000, 901000, 15));
        assertTrue(BlePolicy.expired(9000, 50, 30));
        assertFalse(BlePolicy.expired(1000, 50000000, 0));
    }

    @Test public void noPendingKeySurvivesLinkLoss() {
        PageHid.Sender s = new PageHid.Sender();
        s.press(BlePolicy.usage("next"));
        s.reset();
        assertFalse(s.busy());
        assertArrayEquals(new byte[10], s.current());
        assertEquals(0, s.acknowledged());
        assertEquals(75, BlePolicy.usage("prev"));
        assertEquals(78, BlePolicy.usage("next"));
        assertEquals(PageHid.POWER, BlePolicy.usage("sleep"));
        assertEquals(PageHid.LIGHT_UP, BlePolicy.usage("light_up"));
        assertEquals(PageHid.LIGHT_DOWN, BlePolicy.usage("light_down"));
        assertEquals(0, BlePolicy.usage("volume"));
    }
}
