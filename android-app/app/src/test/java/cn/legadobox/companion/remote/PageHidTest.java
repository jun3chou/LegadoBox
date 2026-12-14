package cn.legadobox.companion.remote;

import static org.junit.Assert.*;
import org.junit.Test;

public class PageHidTest {
    @Test public void discoveryAndPnpAgree() {
        byte[] product = PageHid.product();
        assertEquals(0x0171, PageHid.COMPANY);
        assertArrayEquals(new byte[]{4, 0x43}, product);
        assertArrayEquals(new byte[]{1, 0x71, 1, product[1], product[0], 0, 1}, PageHid.pnp());
    }

    @Test public void hidMapDescribesExactlyOneTenByteInput() {
        byte[] map = PageHid.map();
        int size = 0, count = 0, bits = 0, ids = 0;
        for (int i = 0; i < map.length;) {
            int tag = map[i++] & 255;
            int length = tag & 3;
            if (length == 3) length = 4;
            int value = length == 0 ? 0 : map[i] & 255;
            if (tag == 0x85) { assertEquals(1, value); ids++; }
            if (tag == 0x75) size = value;
            if (tag == 0x95) count = value;
            if (tag == 0x81) bits += size * count;
            i += length;
            assertTrue(i <= map.length);
        }
        assertEquals(1, ids);
        assertEquals(80, bits);
        assertEquals(bits, PageHid.report(0).length * 8);
    }

    @Test public void pageKeysHaveNoEmbeddedReportId() {
        assertArrayEquals(new byte[]{0,0,0x4e,0,0,0,0,0,0,0}, PageHid.report(PageHid.NEXT));
        assertArrayEquals(new byte[]{0,0,0x4b,0,0,0,0,0,0,0}, PageHid.report(PageHid.PREVIOUS));
        assertArrayEquals(new byte[]{0,0,0,0,0,0,0,0,0x30,0}, PageHid.report(PageHid.POWER));
        assertThrows(IllegalArgumentException.class, () -> PageHid.report(0x99));
    }

    @Test public void brightnessKeysUseConsumerOnly() {
        assertArrayEquals(new byte[]{0,0,0,0,0,0,0,0,0x6f,0}, PageHid.report(PageHid.LIGHT_UP));
        assertArrayEquals(new byte[]{0,0,0,0,0,0,0,0,0x70,0}, PageHid.report(PageHid.LIGHT_DOWN));
        PageHid.Sender sender = new PageHid.Sender();
        sender.press(PageHid.LIGHT_UP);
        assertEquals(0, sender.acknowledged());
        assertArrayEquals(new byte[10], sender.current());
        assertEquals(PageHid.LIGHT_UP, sender.acknowledged());
    }

    @Test public void cachedSubscriptionRequiresSameBondAndHandle() {
        assertTrue(PageHid.canResume(true, true, "a","a", 174, 174));
        assertFalse(PageHid.canResume(false, true, "a","a", 174, 174));
        assertFalse(PageHid.canResume(true, false, "a","a", 174, 174));
        assertFalse(PageHid.canResume(true, true, "a","b", 174, 174));
        assertFalse(PageHid.canResume(true, true, "","", 174, 174));
        assertFalse(PageHid.canResume(true, true, "a","a", 181, 174));
        assertFalse(PageHid.canResume(true, true, "a","a", 256, 256));
    }

    @Test public void longReadOffsets() {
        byte[] original = PageHid.map();
        byte[] read = PageHid.read(original, 22);
        assertEquals(original.length - 22, read.length);
        assertEquals(original[22], read[0]);
        assertArrayEquals(new byte[0], PageHid.read(original, original.length));
        assertNull(PageHid.read(original, original.length + 1));
        assertNull(PageHid.read(original, -1));
    }

    @Test public void acceptOnlyNotificationOrDisable() {
        assertTrue(PageHid.validSubscription(new byte[]{1,0}));
        assertTrue(PageHid.validSubscription(new byte[]{0,0}));
        assertFalse(PageHid.validSubscription(new byte[]{2,0}));
        assertFalse(PageHid.validSubscription(new byte[]{1,1}));
        assertFalse(PageHid.validSubscription(new byte[]{1}));
        assertFalse(PageHid.validSubscription(null));
    }

    @Test public void exactlyOneReleaseAndNoOverlap() {
        PageHid.Sender sender = new PageHid.Sender();
        for (int i = 0; i < 100; i++) {
            int key = (i & 1) == 0 ? PageHid.NEXT : PageHid.PREVIOUS;
            assertEquals(key, sender.press(key)[2]);
            assertNull(sender.press(key));
            assertEquals(0, sender.acknowledged());
            assertArrayEquals(new byte[10], sender.current());
            assertNull(sender.press(key));
            assertEquals(key, sender.acknowledged());
            assertFalse(sender.busy());
        }
    }

    @Test public void lostConnectionDoesNotReplay() {
        PageHid.Sender sender = new PageHid.Sender();
        sender.press(PageHid.PREVIOUS);
        sender.reset();
        assertEquals(0, sender.acknowledged());
        assertArrayEquals(new byte[10], sender.current());
        assertEquals(PageHid.NEXT, sender.press(PageHid.NEXT)[2]);
    }
}
