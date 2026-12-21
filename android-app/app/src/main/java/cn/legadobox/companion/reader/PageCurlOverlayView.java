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

    private enum State { IDLE, PREPARE, DRAG, SETTLE, RESTORE }
    private State state = State.IDLE;
    private final TextureView texture;
    private CurlRenderer renderer;
    private Callback callback;
    private Bitmap origin, target;
    private String originKey, targetKey, cachedKey;
    private boolean gpuFailed, frameReady, released, commit, interactive, targetReady;
    private int seq, dir, top, bottom, bg;
    private boolean firstRequested;
    private long dragStarted;
    private float speed = 1, startX, startY, x, y, velocity, progress, tilt;
    private boolean dark;
    private ValueAnimator animator;
    private final Paint shadow = new Paint();

    static boolean isNight(String theme) {
        return "dark".equals(theme) || "dusk".equals(theme);
    }

    static int pageColor(String theme) {
        return switch (theme == null ? "" : theme) {
            case "sepia" -> 0xFFF8F3E7;
            case "green" -> 0xFFE3EDE4;
            case "gray" -> 0xFFE4E7E9;
            case "dusk" -> 0xFF352E2A;
            case "dark" -> 0xFF182024;
            default -> 0xFFFAFAF7;
        };
    }

    public PageCurlOverlayView(Context context) {
        super(context);
        texture = new TextureView(context);
        texture.setSurfaceTextureListener(this);
        addView(texture, new LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT));
        setImportantForAccessibility(IMPORTANT_FOR_ACCESSIBILITY_NO_HIDE_DESCENDANTS);
        setVisibility(INVISIBLE);
    }

    void setCallback(Callback callback) { this.callback = callback; }
    void setTurnSpeed(String value) {
        speed = "fast".equals(value) ? 0.72f : "slow".equals(value) ? 1.32f : 1f;
    }
    boolean isAnimating() { return state == State.SETTLE; }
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
        firstRequested = false;
        try {
            origin = snapshot(view, bg, origin);
        } catch (RuntimeException | OutOfMemoryError e) {
            hideNow(seq);
            callback.onCurlFinished(seq, false);
            return;
        }
        setVisibility(VISIBLE);
        invalidate();
        // Reuse the last adjacent page for reversals and retries, while WebView catches up.
        if (target != null && targetKey != null && targetKey.equals(cachedKey)
                && target.getWidth() == w && target.getHeight() == h) {
            requestFirstFrame();
        }
        postDelayed(prepareTimeout, 1200);
    }

    void onTargetReady(int id, WebView view) {
        if (id != seq || state != State.PREPARE || targetReady) return;
        if (origin.getWidth() != view.getWidth() || origin.getHeight() != view.getHeight()) {
            finish(false);
            return;
        }
        if (targetKey == null || !targetKey.equals(cachedKey) || target == null
                || target.getWidth() != view.getWidth() || target.getHeight() != view.getHeight()) {
            cachedKey = null;
            try {
                target = snapshot(view, bg, target);
            } catch (RuntimeException | OutOfMemoryError e) {
                finish(false);
                return;
            }
        }
        cachedKey = targetKey;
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
        if (gpuFailed) {
            invalidate();
        } else if (renderer != null) {
            renderer.render(origin, target, top, bottom, progress,
                    (startY - top) / (bottom - top), tilt, dir < 0, bg, dark, firstSwap);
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

    void forceCompleteAnimation() {
        if (state == State.SETTLE) finish(commit);
    }

    private final Runnable restoreTimeout = () -> {
        if (state == State.RESTORE) hideNow(seq);
    };

    private void stop() {
        removeCallbacks(restoreTimeout);
        removeCallbacks(catchUp);
        removeCallbacks(prepareTimeout);
        removeCallbacks(gpuTimeout);
        ValueAnimator old = animator;
        animator = null;
        if (old != null) old.cancel();
        if (renderer != null) renderer.cancel();
    }

    private void finish(boolean committed) {
        stop();
        if (committed) {
            // The former origin becomes the ready-made adjacent page on a reverse turn.
            Bitmap previous = origin;
            origin = target;
            target = previous;
            cachedKey = originKey;
            state = State.IDLE;
            setVisibility(INVISIBLE);
        } else {
            state = State.RESTORE;
            // A backgrounded WebView may suspend the two JS animation frames used for rollback.
            postDelayed(restoreTimeout, 500);
            invalidate();
        }
        if (callback != null) callback.onCurlFinished(seq, committed);
    }

    void hideNow(int id) {
        if (id != 0 && id != seq) return;
        stop();
        state = State.IDLE;
        setVisibility(INVISIBLE);
    }

    void releaseBitmapsIfIdle() {
        if (state != State.IDLE) return;
        origin = target = null;
        cachedKey = null;
        // Removing the TextureView tears down EGL and both GPU textures.
        if (texture.getParent() != null) removeView(texture);
    }

    void resume() {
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

    @Override protected void dispatchDraw(Canvas c) {
        if (state == State.IDLE || origin == null) return;
        int w = origin.getWidth(), h = origin.getHeight();
        if (!gpuFailed && state != State.RESTORE) super.dispatchDraw(c);
        if (state == State.PREPARE || state == State.RESTORE) {
            c.drawBitmap(origin, 0, 0, null);
            return;
        }
        if (gpuFailed) {
            c.save();
            c.clipRect(0, top, w, bottom);
            c.drawBitmap(target, 0, 0, null);
            c.drawBitmap(origin, -dir * progress * w, 0, null);
            float edge = dir > 0 ? (1 - progress) * w : progress * w;
            float end = edge + dir * w * 0.06f;
            shadow.setShader(new LinearGradient(edge, 0, end, 0, 0x38000000, 0, Shader.TileMode.CLAMP));
            c.drawRect(Math.min(edge, end), top, Math.max(edge, end), bottom, shadow);
            c.restore();
        }
        c.save();
        c.clipOutRect(0, top, w, bottom);
        c.drawBitmap(origin, 0, 0, null);
        c.restore();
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
