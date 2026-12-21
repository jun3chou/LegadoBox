package cn.legadobox.companion.reader;

import static org.junit.Assert.assertFalse;
import static org.junit.Assert.assertTrue;

import org.junit.Test;

public class BookCoverTransitionTest {
    @Test public void downsampledShelfFitsInEitherOrientation() {
        assertTrue(BookCoverTransition.fitsWindow(1080, 2400, 822, 1826));
        assertTrue(BookCoverTransition.fitsWindow(2400, 1080, 1826, 822));
    }

    @Test public void doNotStretchShelfAfterRotationOrResize() {
        assertFalse(BookCoverTransition.fitsWindow(2400, 1080, 822, 1826));
        assertFalse(BookCoverTransition.fitsWindow(1080, 2400, 1826, 822));
        assertFalse(BookCoverTransition.fitsWindow(1080, 1350, 822, 1826));
        assertFalse(BookCoverTransition.fitsWindow(1000, 1001, 1001, 1000));
        assertFalse(BookCoverTransition.fitsWindow(0, 0, 822, 1826));
    }
}
