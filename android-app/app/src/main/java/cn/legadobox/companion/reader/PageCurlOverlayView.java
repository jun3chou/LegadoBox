package cn.legadobox.companion.reader;

import android.animation.Animator;
import android.animation.AnimatorListenerAdapter;
import android.animation.ValueAnimator;
import android.content.Context;
import android.graphics.Bitmap;
import android.graphics.Canvas;
import android.graphics.LinearGradient;
import android.graphics.Paint;
import android.graphics.Shader;
import android.graphics.SurfaceTexture;
import android.os.SystemClock;
import android.util.Log;
import android.view.MotionEvent;
import android.view.TextureView;
import android.view.animation.PathInterpolator;
import android.webkit.WebView;
import android.widget.FrameLayout;

/** A frozen origin covers WebView until the first presented frame of this turn. */
public final class PageCurlOverlayView extends FrameLayout implements TextureView.SurfaceTextureListener {
    public interface Callback { void onCurlFinished(int seq, boolean committed); }

    private static final int FAST_SETTLE_MS = 145;
    private enum State { IDLE, PREPARE, DRAG, SETTLE, RESTORE }
    private State state = State.IDLE;
    private final TextureView texture;
    private CurlRenderer renderer;
    private Callback callback;
    private Bitmap origin, target;
    private Bitmap paperSnapshot;
    private String paperKey;
    private boolean waitingForPaper;
    private String originKey, targetKey, cachedKey;
    private boolean gpuFailed, frameReady, released, commit, interactive, targetReady;
    private int seq, dir, top, bottom, bg;
    private boolean firstRequested, fastSettle;
    private Runnable afterPageDraw;
    private long visualRequest;
    private long dragStarted;
    private float speed = 1, startX, startY, x, y, velocity, progress, tilt;
    private boolean dark;
    private ValueAnimator animator;
    private final Paint shadow = new Paint();

    static boolean isNight(String theme) {
        return "dark".equals(theme) || "black".equals(theme);
    }

    static int pageColor(String theme) {
        return switch (theme == null ? "" : theme) {
            case "sepia" -> 0xFFF8F3E7;
            case "green" -> 0xFFE3EDE4;
            case "gray" -> 0xFFE4E7E9;
            case "black" -> 0xFF000000;
            case "dark" -> 0xFF161718;
            default -> 0xFFFAFAF7;
        };
    }

    public PageCurlOverlayView(Context context) {
        super(context);
        texture = new TextureView(context);
        texture.setOpaque(false);
        texture.setSurfaceTextureListener(this);
        addView(texture, new LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT));
        setImportantForAccessibility(IMPORTANT_FOR_ACCESSIBILITY_NO_HIDE_DESCENDANTS);
        // Keep the TextureView attached and visible between turns. Some devices stop
        // consuming its buffer queue after an ancestor goes invisible. IDLE draws nothing.
        setClickable(false);
    }

    void setCallback(Callback callback) { this.callback = callback; }
    void setTurnSpeed(String value) {
        speed = "fast".equals(value) ? 0.72f : "slow".equals(value) ? 1.32f : 1f;
    }
    boolean isHoldOriginal() { return state == State.RESTORE; }
    boolean isInteractiveDragActive() {
        return interactive && !released && (state == State.PREPARE || state == State.DRAG);
    }

    private static Bitmap snapshot(WebView view, int bg, Bitmap old) {
        int w = view.getWidth(), h = view.getHeight();
        Bitmap page = old != null && old.getWidth() == w && old.getHeight() == h
                ? old : Bitmap.createBitmap(w, h, Bitmap.Config.ARGB_8888);
        synchronized (page) {
            Canvas c = new Canvas(page);
            c.drawColor(bg);
            view.draw(c);
        }
        return page;
    }

    // Capture only on a cache miss. The renderer retains the clean sheet on the GPU
    // across turns, never the extra full-size Java bitmap.
    boolean preparePaper(String key, WebView view) {
        paperKey = key == null || key.isEmpty() ? null : view.getWidth() + "x" + view.getHeight() + ":" + key;
        paperSnapshot = null;
        waitingForPaper = paperKey != null && (!gpuFailed || texture.getParent() == null) && isHardwareAccelerated()
                && (renderer == null || !renderer.hasPaper(paperKey));
        return waitingForPaper;
    }

    void awaitPaperDraw(int id, WebView view, Runnable resumeTurn) {
        if (id != seq || state != State.PREPARE || !waitingForPaper) return;
        afterVisualUpdate(id, view, false, () -> {
            if (state != State.PREPARE || !waitingForPaper) return;
            if (origin.getWidth() != view.getWidth() || origin.getHeight() != view.getHeight()) {
                finish(false);
                return;
            }
            try {
                paperSnapshot = snapshot(view, bg, null);
            } catch (RuntimeException | OutOfMemoryError e) {
                // Prefer a usable page turn over an empty or stale layer.
                useFallback();
            }
            waitingForPaper = false;
            resumeTurn.run();
            if (dir > 0 || hasAdjacent(view.getWidth(), view.getHeight())) requestFirstFrame();
        });
    }

    void beginCurl(int id, int direction, WebView view, float sx, float sy, float cx, float cy,
                   boolean dragging, String theme, boolean down, float lastX, float lastY,
                   float lastVelocity, float topRatio, float bottomRatio, String fromKey, String toKey) {
        hideNow(0);
        resume();
        int w = view.getWidth(), h = view.getHeight();
        seq = id;
        dir = direction >= 0 ? 1 : -1;
        top = Math.round(h * CurlMesh.clamp(topRatio));
        bottom = Math.round(h * CurlMesh.clamp(bottomRatio));
        if (w < 4 || h < 4 || bottom - top < h * 0.3f) {
            callback.onCurlFinished(seq, false);
            return;
        }
        bg = pageColor(theme);
        dark = isNight(theme);
        startX = sx * w;
        startY = sy * h;
        x = dragging && Float.isFinite(lastX) ? lastX : cx * w;
        y = dragging && Float.isFinite(lastY) ? lastY : cy * h;
        interactive = dragging;
        released = !dragging || !down;
        velocity = dragging && !down ? lastVelocity : 0;
        progress = tilt = 0;
        commit = !dragging || shouldCommit(w);
        originKey = fromKey;
        targetKey = toKey;
        state = State.PREPARE;
        frameReady = targetReady = false;
        firstRequested = fastSettle = false;
        try {
            origin = snapshot(view, bg, origin);
        } catch (RuntimeException | OutOfMemoryError e) {
            hideNow(seq);
            callback.onCurlFinished(seq, false);
            return;
        }
        invalidate();
        // Reuse the last adjacent page for reversals and retries, while WebView catches up.
        if (!waitingForPaper && (dir > 0 || hasAdjacent(w, h))) {
            requestFirstFrame();
        }
        postDelayed(prepareTimeout, 1200);
    }

    private boolean hasAdjacent(int w, int h) {
        return target != null && targetKey != null && targetKey.equals(cachedKey)
                && target.getWidth() == w && target.getHeight() == h;
    }

    // A visual state callback promises the next WebView draw contains the DOM
    // change. Keep the origin opaque through that draw, including on rollback.
    void awaitPageDraw(int id, WebView view, boolean restoring) {
        if (id != seq || state == State.IDLE) return;
        if (restoring) {
            if (state != State.RESTORE) holdOrigin();
        } else if (state != State.PREPARE || targetReady) return;

        afterVisualUpdate(id, view, restoring, () -> {
            if (restoring) hideNow(id);
            else onTargetReady(id, view);
        });
    }

    private void afterVisualUpdate(int id, WebView view, boolean restoring, Runnable action) {
        long request = ++visualRequest;
        afterPageDraw = null;
        Runnable ready = () -> {
            if (request == visualRequest && id == seq) action.run();
        };
        try {
            view.postVisualStateCallback(request, new WebView.VisualStateCallback() {
                @Override public void onComplete(long requestId) {
                    if (request != visualRequest || requestId != request) return;
                    afterPageDraw = ready;
                    view.invalidate();
                }
            });
        } catch (RuntimeException e) {
            // Never start a turn using an unconfirmed adjacent page.
            if (!restoring) finish(false);
            else {
                afterPageDraw = ready;
                view.invalidate();
            }
        }
    }

    void onPageDrawn() {
        Runnable ready = afterPageDraw;
        if (ready == null) return;
        afterPageDraw = null;
        postOnAnimation(ready);
    }

    private void onTargetReady(int id, WebView view) {
        if (id != seq || state != State.PREPARE || targetReady) return;
        if (origin.getWidth() != view.getWidth() || origin.getHeight() != view.getHeight()) {
            finish(false);
            return;
        }
        // No software target raster for forward turns. Reverse turns need the
        // snapshot for just the curved part. Flat text always comes from WebView.
        if (dir < 0 && !hasAdjacent(view.getWidth(), view.getHeight())) {
            cachedKey = null;
            try {
                target = snapshot(view, bg, target);
            } catch (RuntimeException | OutOfMemoryError e) {
                finish(false);
                return;
            }
        }
        if (dir < 0) cachedKey = targetKey;
        targetReady = true;
        if (!firstRequested) requestFirstFrame();
        startWhenReady();
    }

    private final Runnable prepareTimeout = () -> {
        if (state != State.PREPARE) return;
        if (!targetReady) finish(false);
        else useFallback();
    };
    private final Runnable gpuTimeout = () -> {
        if (state == State.PREPARE && !frameReady) useFallback();
    };

    private void requestFirstFrame() {
        if (gpuFailed || !isHardwareAccelerated()) {
            useFallback();
            return;
        }
        if (renderer == null) {
            removeCallbacks(gpuTimeout);
            postDelayed(gpuTimeout, 600);
            return;
        }
        if (firstRequested) return;
        firstRequested = true;
        int turn = seq;
        CurlRenderer owner = renderer;
        // EGL and SurfaceTexture timestamps are not guaranteed to share a time base.
        // Queue the flat frame, invalidate the layer and keep the origin on top for one vsync.
        render(() -> post(() -> {
            if (turn != seq || state != State.PREPARE || renderer != owner || gpuFailed) return;
            removeCallbacks(gpuTimeout);
            texture.invalidate();
            invalidate();
            postOnAnimation(() -> {
                if (turn != seq || state != State.PREPARE || renderer != owner || gpuFailed) return;
                paperSnapshot = null;
                frameReady = true;
                Log.d("LBReader", "Curl GLES first swap complete");
                startWhenReady();
                invalidate();
            });
        }));
        removeCallbacks(gpuTimeout);
        postDelayed(gpuTimeout, 600);
    }

    private void useFallback() {
        if (!gpuFailed) Log.w("LBReader", "Curl: native slide fallback");
        gpuFailed = true;
        texture.setVisibility(INVISIBLE);
        startWhenReady();
        invalidate();
    }

    private void startWhenReady() {
        if (state != State.PREPARE || !targetReady || (!gpuFailed && !frameReady)) return;
        removeCallbacks(prepareTimeout);
        removeCallbacks(gpuTimeout);
        if (released) settle(commit);
        else {
            state = State.DRAG;
            dragStarted = SystemClock.uptimeMillis();
            track();
        }
    }

    private boolean shouldCommit(float w) {
        return CurlMesh.commit(CurlMesh.drag(startX, x, dir, w), -dir * velocity / w);
    }

    void onExternalTouchEvent(MotionEvent ev, float vx) {
        if (!isInteractiveDragActive()) return;
        int action = ev.getActionMasked();
        x = ev.getX();
        y = ev.getY();
        if (action == MotionEvent.ACTION_MOVE) {
            if (state == State.DRAG) track();
        } else if (action == MotionEvent.ACTION_UP || action == MotionEvent.ACTION_CANCEL
                || action == MotionEvent.ACTION_POINTER_DOWN) {
            velocity = vx;
            released = true;
            commit = action == MotionEvent.ACTION_UP && shouldCommit(origin.getWidth());
            if (state == State.DRAG) settle(commit);
        }
    }

    private final Runnable catchUp = this::track;

    private void track() {
        if (state != State.DRAG) return;
        removeCallbacks(catchUp);
        float ramp = CurlMesh.clamp((SystemClock.uptimeMillis() - dragStarted) / 55f);
        float w = origin.getWidth();
        progress = CurlMesh.drag(startX, x, dir, w) * ramp;
        tilt = (y - startY) / w * ramp;
        render();
        if (ramp < 1) postOnAnimation(catchUp);
    }

    private void render() { render(null); }

    private void render(Runnable firstSwap) {
        invalidate();
        if (!gpuFailed && renderer != null) {
            renderer.render(origin, target, top, bottom, progress,
                    startY / origin.getHeight(), tilt, dir < 0, bg, dark, paperKey, paperSnapshot, firstSwap);
        }
    }

    private void settle(boolean toTarget) {
        state = State.SETTLE;
        commit = toTarget;
        float from = progress;
        float to = commit ? 1 : 0;
        float remaining = Math.abs(to - from);
        if (remaining < 0.001f) {
            finish(commit);
            return;
        }
        float flick = Math.min(2.5f, Math.abs(velocity) / origin.getWidth());
        long duration = Math.round(speed * (105 + 235 * remaining) / (1 + 0.14f * flick));
        if (fastSettle && toTarget) duration = Math.min(duration, FAST_SETTLE_MS);
        animator = ValueAnimator.ofFloat(from, to);
        animator.setDuration(duration);
        animator.setInterpolator(from < 0.01f ? new PathInterpolator(0.27f, 0.04f, 0.24f, 1)
                : new PathInterpolator(0.18f, 0.58f, 0.24f, 1));
        animator.addUpdateListener(a -> {
            progress = (float) a.getAnimatedValue();
            render();
        });
        animator.addListener(new AnimatorListenerAdapter() {
            @Override public void onAnimationEnd(Animator a) {
                if (animator == a) finish(commit);
            }
        });
        animator.start();
    }

    // Only a recognized, queued page turn can shorten the current one. Restart
    // from the visible fold, never seek to the end or interrupt a cancelled drag.
    void speedUp(int id) {
        if (id != seq || fastSettle || !commit) return;
        if (state == State.PREPARE) {
            fastSettle = true;
            return;
        }
        if (state != State.SETTLE || animator == null) return;
        if (animator.getDuration() - animator.getCurrentPlayTime() <= FAST_SETTLE_MS) return;
        fastSettle = true;
        ValueAnimator old = animator;
        animator = null;
        old.cancel();
        settle(true);
    }

    private final Runnable restoreTimeout = () -> {
        if (state == State.RESTORE) hideNow(seq);
    };

    private void stop() {
        paperSnapshot = null;
        ++visualRequest;
        afterPageDraw = null;
        removeCallbacks(restoreTimeout);
        removeCallbacks(catchUp);
        removeCallbacks(prepareTimeout);
        removeCallbacks(gpuTimeout);
        ValueAnimator old = animator;
        animator = null;
        if (old != null) old.cancel();
        if (renderer != null) renderer.cancel();
    }

    private void holdOrigin() {
        stop();
        state = State.RESTORE;
        // Last resort for a paused/destroyed WebView that never draws again.
        postDelayed(restoreTimeout, 1200);
        invalidate();
    }

    private void finish(boolean committed) {
        if (committed) {
            stop();
            // The former origin becomes the ready-made adjacent page on a reverse turn.
            Bitmap previous = origin;
            origin = target;
            target = previous;
            cachedKey = originKey;
            state = State.IDLE;
            invalidate();
        } else {
            holdOrigin();
        }
        if (callback != null) callback.onCurlFinished(seq, committed);
    }

    void hideNow(int id) {
        if (id != 0 && id != seq) return;
        stop();
        state = State.IDLE;
        invalidate();
    }

    void releaseBitmapsIfIdle() {
        if (state != State.IDLE) return;
        origin = target = null;
        cachedKey = null;
        // Removing the TextureView tears down EGL and both GPU textures.
        if (texture.getParent() != null) removeView(texture);
    }

    private void resume() {
        if (texture.getParent() == null) {
            gpuFailed = false;
            texture.setVisibility(VISIBLE);
            addView(texture);
        }
    }

    void release() {
        callback = null;
        hideNow(0);
        releaseBitmapsIfIdle();
    }

    @Override public boolean dispatchTouchEvent(MotionEvent event) {
        // Always let the WebView below arbitrate selection, taps and multi-touch.
        return false;
    }

    @Override protected void dispatchDraw(Canvas c) {
        if (state == State.IDLE || origin == null) return;
        int w = origin.getWidth(), h = origin.getHeight();
        if (!gpuFailed && state != State.RESTORE) super.dispatchDraw(c);
        if (state == State.PREPARE || state == State.RESTORE) {
            c.drawBitmap(origin, 0, 0, null);
            return;
        }
        if (gpuFailed) {
            float edge = dir > 0 ? (1 - progress) * w : progress * w;
            // Cover only the portion still occupied by the old page.
            c.save();
            c.clipOutRect(0, top, w, bottom);
            c.drawBitmap(origin, 0, 0, null);
            c.restore();
            c.save();
            c.clipRect(dir > 0 ? 0 : edge, top, dir > 0 ? edge : w, bottom);
            c.drawBitmap(origin, dir > 0 ? edge - w : 0, 0, null);
            c.restore();
            float end = edge + w * 0.06f;
            shadow.setShader(new LinearGradient(edge, 0, end, 0, 0x38000000, 0, Shader.TileMode.CLAMP));
            c.drawRect(Math.min(edge, end), 0, Math.max(edge, end), h, shadow);
        }
    }

    @Override public void onSurfaceTextureAvailable(SurfaceTexture surface, int w, int h) {
        renderer = new CurlRenderer(surface, () -> post(() -> {
            if (texture.getSurfaceTexture() == surface) useFallback();
        }));
        if (state == State.PREPARE && targetReady) requestFirstFrame();
    }

    @Override public void onSurfaceTextureUpdated(SurfaceTexture surface) {}

    @Override public void onSurfaceTextureSizeChanged(SurfaceTexture surface, int w, int h) {
        if (state == State.PREPARE || state == State.DRAG || state == State.SETTLE) finish(false);
    }

    @Override public boolean onSurfaceTextureDestroyed(SurfaceTexture surface) {
        if (renderer == null) return true;
        renderer.close(surface);
        renderer = null;
        return false;
    }
}
