package cn.legadobox.companion.reader;

import android.animation.ValueAnimator;
import android.app.Activity;
import android.graphics.Bitmap;
import android.graphics.drawable.BitmapDrawable;
import android.os.Looper;
import android.webkit.WebView;
import android.widget.FrameLayout;
import android.widget.ImageView;
import java.time.Duration;
import org.robolectric.Robolectric;
import org.robolectric.Shadows;
import org.junit.Test;
import org.junit.runner.RunWith;
import org.robolectric.RobolectricTestRunner;
import org.robolectric.RuntimeEnvironment;
import org.robolectric.annotation.Config;
import org.robolectric.util.ReflectionHelpers;

import static org.junit.Assert.*;
import static org.robolectric.util.ReflectionHelpers.getField;

@RunWith(RobolectricTestRunner.class)
@Config(manifest = Config.NONE, sdk = 35)
public class CurlFrameUiTest {
    private static final class Page extends WebView {
        Runnable signal;
        Page() {
            super(RuntimeEnvironment.getApplication());
            setRight(120);
            setBottom(260);
        }
        @Override public void postVisualStateCallback(long id, VisualStateCallback callback) {
            signal = () -> callback.onComplete(id);
        }
    }

    private static PageCurlOverlayView attach() {
        Activity activity = Robolectric.buildActivity(Activity.class).setup().get();
        PageCurlOverlayView overlay = new PageCurlOverlayView(activity);
        overlay.setCallback((id, committed) -> fail("Unexpected turn completion"));
        activity.setContentView(overlay);
        return overlay;
    }

    private static void start(PageCurlOverlayView overlay, int seq, Page page) {
        overlay.beginCurl(seq, -1, page, .1f, .8f, .4f, .8f, true, "light", true,
                48, 208, 0, .05f, .95f, "4", "3");
    }

    private static void nextFrame() {
        Shadows.shadowOf(Looper.getMainLooper()).idleFor(Duration.ofMillis(40));
    }

    @Test public void returningShelfKeepsTheSameBitmapUntilWebViewCanDraw() {
        Activity activity = Robolectric.buildActivity(Activity.class).setup().get();
        Page page = new Page();
        FrameLayout host = new FrameLayout(activity);
        host.addView(page);
        activity.setContentView(host);
        nextFrame();
        BookCoverTransition.ReturnFrame frame = new BookCoverTransition.ReturnFrame();
        Bitmap shot = Bitmap.createBitmap(120, 260, Bitmap.Config.ARGB_8888);
        frame.show(page, shot);
        nextFrame();
        ImageView layer = (ImageView) host.getChildAt(1);
        assertSame(shot, ((BitmapDrawable) layer.getDrawable()).getBitmap());
        assertFalse(layer.isClickable());
        page.signal.run();
        assertEquals(2, host.getChildCount());
        nextFrame();
        nextFrame();
        assertEquals(1, host.getChildCount());
        assertNull(layer.getDrawable());
        assertFalse(shot.isRecycled());
    }

    @Test public void delayedShelfCallbackCannotClearAnotherReturnOrLeaveAStuckLayer() {
        Activity activity = Robolectric.buildActivity(Activity.class).setup().get();
        Page page = new Page();
        FrameLayout host = new FrameLayout(activity);
        host.addView(page);
        activity.setContentView(host);
        nextFrame();
        BookCoverTransition.ReturnFrame frame = new BookCoverTransition.ReturnFrame();
        Bitmap shot = Bitmap.createBitmap(120, 260, Bitmap.Config.ARGB_8888);
        frame.show(page, shot);
        Runnable late = page.signal;
        frame.clear();
        assertEquals(1, host.getChildCount());
        frame.show(page, shot);
        late.run();
        nextFrame();
        nextFrame();
        assertEquals(2, host.getChildCount());
        Shadows.shadowOf(Looper.getMainLooper()).idleFor(Duration.ofMillis(500));
        assertEquals(1, host.getChildCount());
        page.signal.run();
        assertEquals(1, host.getChildCount());
    }

    @Test public void coverUsesWindowCoordinatesAndRejectsInvalidBounds() throws Exception {
        org.json.JSONObject box = new org.json.JSONObject()
                .put("l", .1).put("t", .2).put("r", .4).put("b", .6);
        assertEquals(new android.graphics.Rect(120,420,420,1220),
                BookCoverTransition.bounds(box,1000,2000,20,20));
        assertNull(BookCoverTransition.bounds(box.put("l", -.1),1000,2000,0,0));
        assertNull(BookCoverTransition.bounds(null,1000,2000,0,0));
    }

    @Test public void repeatedTapShortensTheRemainingFoldWithoutCompletingIt() {
        Page page = new Page();
        PageCurlOverlayView overlay = attach();
        overlay.beginCurl(7, 1, page, .9f, .5f, .9f, .5f, false, "light", false,
                108, 130, 0, .05f, .95f, "3", "4");
        // Drive the clock explicitly instead of relying on the emulator's animation scale.
        ReflectionHelpers.callInstanceMethod(overlay, "settle",
                ReflectionHelpers.ClassParameter.from(boolean.class, true));
        ValueAnimator first = getField(overlay, "animator");
        assertNotNull(first);
        first.setCurrentPlayTime(70);
        float fold = getField(overlay, "progress");
        assertTrue(fold > 0 && fold < 1);
        overlay.speedUp(6);
        assertSame(first, getField(overlay, "animator"));
        overlay.speedUp(7);
        ValueAnimator shorter = getField(overlay, "animator");
        assertNotSame(first, shorter);
        assertEquals(fold, (float) getField(overlay, "progress"), 0.001f);
        assertTrue(shorter.getDuration() > 0 && shorter.getDuration() < first.getDuration());
        overlay.speedUp(7);
        assertSame(shorter, getField(overlay, "animator"));
        overlay.release();
    }

    @Test public void reverseWaitsForTargetDrawEvenWhenTheCompositorIsSlow() {
        Page page = new Page();
        PageCurlOverlayView overlay = attach();
        start(overlay, 1, page);
        overlay.awaitPageDraw(1, page, false);
        Shadows.shadowOf(Looper.getMainLooper()).idleFor(Duration.ofMillis(250));
        assertNull(getField(overlay, "target"));
        page.signal.run();
        nextFrame();
        assertNull(getField(overlay, "target"));
        overlay.onPageDrawn();
        nextFrame();
        assertNotNull(getField(overlay, "target"));
        overlay.release();
    }

    @Test public void cancellationWaitsForRestoredWindowDraw() {
        Page page = new Page();
        PageCurlOverlayView overlay = attach();
        start(overlay, 1, page);
        overlay.awaitPageDraw(1, page, false);
        Runnable lateTarget = page.signal;
        overlay.awaitPageDraw(1, page, true);
        lateTarget.run();
        overlay.onPageDrawn();
        nextFrame();
        assertTrue(overlay.isHoldOriginal());
        page.signal.run();
        assertTrue(overlay.isHoldOriginal());
        overlay.onPageDrawn();
        assertTrue(overlay.isHoldOriginal());
        nextFrame();
        assertFalse(overlay.isHoldOriginal());
        overlay.release();
    }

    @Test public void queuedDrawCannotUncoverAnotherTurn() {
        Page page = new Page();
        PageCurlOverlayView overlay = attach();
        start(overlay, 1, page);
        overlay.awaitPageDraw(1, page, true);
        page.signal.run();
        overlay.onPageDrawn();
        start(overlay, 2, page);
        overlay.awaitPageDraw(2, page, true);
        nextFrame();
        assertTrue(overlay.isHoldOriginal());
        page.signal.run();
        overlay.onPageDrawn();
        nextFrame();
        assertFalse(overlay.isHoldOriginal());
        overlay.release();
    }
}
