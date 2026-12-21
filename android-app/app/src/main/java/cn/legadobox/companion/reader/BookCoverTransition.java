package cn.legadobox.companion.reader;

import android.animation.Animator;
import android.animation.AnimatorListenerAdapter;
import android.animation.ValueAnimator;
import android.app.Activity;
import android.content.Intent;
import android.graphics.Bitmap;
import android.graphics.Canvas;
import android.graphics.Paint;
import android.graphics.Path;
import android.graphics.Rect;
import android.graphics.RectF;
import android.os.Handler;
import android.os.Looper;
import android.view.MotionEvent;
import android.view.PixelCopy;
import android.view.View;
import android.view.animation.PathInterpolator;
import android.widget.FrameLayout;
import android.widget.ImageView;
import android.webkit.WebView;
import java.lang.ref.WeakReference;
import java.util.function.IntConsumer;
import org.json.JSONObject;

/** A short-lived, in-process handoff. Never put a bitmap in the activity intent. */
public final class BookCoverTransition extends FrameLayout {
    public static final String EXTRA = "shelfCover";
    private static int sequence;
    private static Shot pending;
    private static final class Shot {
        final Bitmap shelf;
        final Rect cover;
        final WeakReference<ShelfHomeView> source;
        final int id = ++sequence;
        Shot(Bitmap shelf, Rect cover, ShelfHomeView view) {
            this.shelf = shelf;
            this.cover = cover;
            source = new WeakReference<>(view);
        }
    }

    static Rect bounds(JSONObject box, int width, int height, int x, int y) {
        if (box == null || width <= 0 || height <= 0) return null;
        double l = box.optDouble("l"), t = box.optDouble("t");
        double r = box.optDouble("r"), b = box.optDouble("b");
        if (!(l >= 0 && t >= 0 && r <= 1 && b <= 1 && r > l && b > t)) return null;
        Rect result = new Rect(x + (int)Math.round(l * width), y + (int)Math.round(t * height),
                x + (int)Math.round(r * width), y + (int)Math.round(b * height));
        return result.width() >= 12 && result.height() >= 12 ? result : null;
    }

    // A shelf shot is downsampled. Compare its aspect, not the pixel dimensions.
    static boolean fitsWindow(int width, int height, int shotWidth, int shotHeight) {
        if (width <= 0 || height <= 0 || shotWidth <= 0 || shotHeight <= 0) return false;
        if ((width > height) != (shotWidth > shotHeight)) return false;
        double x = (double) width / shotWidth, y = (double) height / shotHeight;
        return Math.abs(x - y) <= .03 * Math.max(x, y);
    }

    boolean fitsWindow() {
        return fitsWindow(getWidth(), getHeight(), shot.shelf.getWidth(), shot.shelf.getHeight());
    }

    static void capture(Activity host, ShelfHomeView view, JSONObject box, IntConsumer launch) {
        View window = host.getWindow().getDecorView();
        int w = window.getWidth(), h = window.getHeight();
        int[] pos = new int[2];
        view.getLocationInWindow(pos);
        Rect bounds = bounds(box, view.getWidth(), view.getHeight(), pos[0], pos[1]);
        if (bounds == null || !new Rect(0,0,w,h).contains(bounds) || !ValueAnimator.areAnimatorsEnabled()) {
            launch.accept(0);
            return;
        }
        Handler ui = new Handler(Looper.getMainLooper());
        Runnable fallback = () -> launch.accept(0);
        try {
            // Limit the held background to about 6 MiB even on high density screens.
            float scale = Math.min(1f, (float)Math.sqrt(1500000d / ((double)w * h)));
            Bitmap bitmap = Bitmap.createBitmap(Math.round(w * scale), Math.round(h * scale), Bitmap.Config.ARGB_8888);
            Rect src = new Rect(Math.round(bounds.left * scale), Math.round(bounds.top * scale),
                    Math.round(bounds.right * scale), Math.round(bounds.bottom * scale));
            boolean[] done = {false};
            Runnable timeout = () -> {
                if (!done[0]) { done[0] = true; fallback.run(); }
            };
            PixelCopy.request(host.getWindow(), bitmap, result -> {
                if (done[0]) return;
                done[0] = true;
                ui.removeCallbacks(timeout);
                if (result != PixelCopy.SUCCESS) { fallback.run(); return; }
                pending = new Shot(bitmap, src, view);
                int id = pending.id;
                ui.postDelayed(() -> { if (pending != null && pending.id == id) pending = null; }, 3000);
                launch.accept(id);
            }, ui);
            ui.postDelayed(timeout, 120);
        } catch (RuntimeException | OutOfMemoryError unavailable) {
            fallback.run();
        }
    }

    private final Shot shot;
    private final Paint paint = new Paint(Paint.ANTI_ALIAS_FLAG | Paint.FILTER_BITMAP_FLAG);
    private final RectF frame = new RectF();
    private final Path clip = new Path();
    private float fraction;
    private boolean closing, running;
    private ValueAnimator animator;
    private final Runnable reveal = this::showReader;

    static BookCoverTransition take(Activity activity, Intent intent) {
        if (pending == null || intent == null || pending.id != intent.getIntExtra(EXTRA, 0)) return null;
        Shot shot = pending;
        pending = null;
        return new BookCoverTransition(activity, shot);
    }

    private BookCoverTransition(Activity host, Shot shot) {
        super(host);
        this.shot = shot;
        postDelayed(reveal, 1000);
    }

    void showReader() {
        if (closing || animator != null || fraction >= 1f) return;
        removeCallbacks(reveal);
        if (fitsWindow()) animateTo(1, 350, null);
        else {
            fraction = 1;
            invalidate();
        }
    }

    void close(Runnable complete) {
        if (closing) return;
        closing = true;
        removeCallbacks(reveal);
        if (animator != null) animator.cancel();
        // Never project the old cover coordinates onto a rotated or resized reader.
        if (!fitsWindow()) {
            fraction = 1;
            complete.run();
            return;
        }
        Runnable finish = () -> {
            ShelfHomeView source = shot.source.get();
            if (source != null && fitsWindow()) source.prepareReturn(shot.shelf);
            complete.run();
        };
        if (fraction <= 0 || !isShown()) finish.run();
        else animateTo(0, Math.round(300 * fraction), finish);
    }

    // Reuse the last animation frame across the window switch. A resumed
    // WebView may still have a transparent surface on its first traversal.
    static final class ReturnFrame {
        private ImageView image;
        private final Runnable timeout = this::clear;

        void show(WebView shelf, Bitmap bitmap) {
            clear();
            if (!(shelf.getParent() instanceof FrameLayout)) return;
            FrameLayout host = (FrameLayout) shelf.getParent();
            if (!fitsWindow(host.getWidth(), host.getHeight(), bitmap.getWidth(), bitmap.getHeight())) return;
            ImageView layer = new ImageView(host.getContext());
            layer.setScaleType(ImageView.ScaleType.FIT_XY);
            layer.setImportantForAccessibility(IMPORTANT_FOR_ACCESSIBILITY_NO);
            layer.setImageBitmap(bitmap);
            image = layer;
            host.addView(layer, LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT);
            layer.postDelayed(timeout, 450); // Renderer lost or paused before callback.
            shelf.postVisualStateCallback(0, new WebView.VisualStateCallback() {
                @Override public void onComplete(long id) {
                    if (image != layer) return;
                    // The visual state is ready for the next draw. Keep that
                    // traversal covered, then reveal the actual shelf.
                    shelf.invalidate();
                    layer.postOnAnimation(() -> {
                        if (image == layer) layer.postOnAnimation(timeout);
                    });
                }
            });
        }

        void clear() {
            ImageView layer = image;
            if (layer == null) return;
            image = null;
            layer.removeCallbacks(timeout);
            if (layer.getParent() instanceof FrameLayout) ((FrameLayout) layer.getParent()).removeView(layer);
            layer.setImageDrawable(null);
        }
    }

    private void animateTo(float end, int millis, Runnable complete) {
        running = true;
        animator = ValueAnimator.ofFloat(fraction, end);
        animator.setDuration(millis);
        animator.setInterpolator(new PathInterpolator(0.24f, 0.05f, 0.19f, 1f));
        animator.addUpdateListener(a -> {
            fraction = (float)a.getAnimatedValue();
            invalidate();
        });
        animator.addListener(new AnimatorListenerAdapter() {
            @Override public void onAnimationEnd(Animator a) {
                if (animator != a) return;
                running = false;
                animator = null;
                if (complete != null) complete.run();
            }
        });
        animator.start();
    }

    @Override protected void onDetachedFromWindow() {
        removeCallbacks(reveal);
        ValueAnimator old = animator;
        animator = null;
        if (old != null) old.cancel();
        super.onDetachedFromWindow();
    }

    @Override public boolean dispatchTouchEvent(MotionEvent event) {
        return closing || running || fraction < 1 || super.dispatchTouchEvent(event);
    }

    @Override protected void dispatchDraw(Canvas canvas) {
        if (fraction >= 1 || !fitsWindow()) { super.dispatchDraw(canvas); return; }
        float w = getWidth(), h = getHeight(), f = fraction, rest = 1 - f;
        Bitmap shelf = shot.shelf;
        Rect cover = shot.cover;
        float sx = w / shelf.getWidth(), sy = h / shelf.getHeight();
        frame.set(0,0,w,h);
        paint.setAlpha(255);
        canvas.drawBitmap(shelf, null, frame, paint);
        if (f == 0) return;
        canvas.drawARGB(Math.round(60*f),0,0,0);

        frame.set(cover.left*sx*rest, cover.top*sy*rest,
                cover.right*sx*rest + w*f, cover.bottom*sy*rest + h*f);
        float radius = getResources().getDisplayMetrics().density * (5 + 12*f) * rest;
        clip.rewind();
        clip.addRoundRect(frame, radius, radius, Path.Direction.CW);
        canvas.save();
        canvas.clipPath(clip);
        // Draw the live page at a uniform scale; never stretch or repaginate text.
        canvas.save();
        float scale = Math.max(frame.width()/w, frame.height()/h);
        canvas.translate(frame.centerX(), frame.centerY());
        canvas.scale(scale,scale);
        canvas.translate(-w/2,-h/2);
        super.dispatchDraw(canvas);
        canvas.restore();
        float ink = Math.max(0, Math.min(1, (f - .32f) / .6f));
        paint.setAlpha(Math.round(255 * (1 - ink * ink * (3 - 2*ink))));
        canvas.drawBitmap(shelf, cover, frame, paint);
        canvas.restore();
    }
}
