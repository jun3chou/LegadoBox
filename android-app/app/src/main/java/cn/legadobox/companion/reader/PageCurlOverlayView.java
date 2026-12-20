package cn.legadobox.companion.reader;

import android.animation.Animator;
import android.animation.AnimatorListenerAdapter;
import android.animation.ValueAnimator;
import android.content.Context;
import android.graphics.Bitmap;
import android.graphics.Canvas;
import android.graphics.Color;
import android.graphics.LinearGradient;
import android.graphics.Matrix;
import android.graphics.Paint;
import android.graphics.Path;
import android.graphics.Rect;
import android.graphics.Shader;
import android.view.MotionEvent;
import android.view.VelocityTracker;
import android.view.View;
import android.view.animation.DecelerateInterpolator;
import android.webkit.WebView;

/**
 * Native hardware-accelerated Bezier paper-curl overlay for box安卓端 local reader.
 * Stays View.GONE when idle so it adds zero overhead during normal reading.
 * Clips the curl strictly inside the reading viewport so header/footer stay stationary.
 */
public final class PageCurlOverlayView extends View {
    public interface Callback {
        void onCurlFinished(int seq, boolean committed);
    }

    public static final class Geometry {
        public final float ax, ay;
        public final float fx, fy;
        public final float gx, gy;
        public final float ex, ey;
        public final float hx, hy;
        public final float cx, cy;
        public final float jx, jy;
        public final float bx, by;
        public final float kx, ky;
        public final float dx, dy;
        public final float ix, iy;
        public final float mbx, mby;
        public final float mkx, mky;

        private Geometry(
                float ax, float ay, float fx, float fy,
                float gx, float gy, float ex, float ey, float hx, float hy,
                float cx, float cy, float jx, float jy,
                float bx, float by, float kx, float ky,
                float dx, float dy, float ix, float iy,
                float mbx, float mby, float mkx, float mky) {
            this.ax = ax; this.ay = ay;
            this.fx = fx; this.fy = fy;
            this.gx = gx; this.gy = gy;
            this.ex = ex; this.ey = ey;
            this.hx = hx; this.hy = hy;
            this.cx = cx; this.cy = cy;
            this.jx = jx; this.jy = jy;
            this.bx = bx; this.by = by;
            this.kx = kx; this.ky = ky;
            this.dx = dx; this.dy = dy;
            this.ix = ix; this.iy = iy;
            this.mbx = mbx; this.mby = mby;
            this.mkx = mkx; this.mky = mky;
        }

        public static Geometry compute(float rawAx, float rawAy, float width, float height, boolean topCorner) {
            float w = Math.max(4f, width);
            float h = Math.max(4f, height);
            float fx = w;
            float fy = topCorner ? 0f : h;

            float ax = rawAx;
            float ay = rawAy;
            if (!Float.isFinite(ax)) ax = w - 2f;
            if (!Float.isFinite(ay)) ay = topCorner ? Math.max(18f, h * 0.015f) : h - Math.max(18f, h * 0.015f);

            // Keep minimum vertical offset from y=fy so fold control points h/j never explode on horizontal drags.
            float minDy = Math.min(h * 0.2f, Math.max(18f, h * 0.015f));
            ay = Math.max(minDy, Math.min(h - minDy, ay));

            float maxR = w - 1.5f;
            ax = Math.max(-maxR, Math.min(maxR, ax));

            // Enforce spine constraint: distance from (0, fy) <= w - 1.5 so e.x >= 0 always holds.
            float relX = ax;
            float relY = ay - fy;
            float dist = (float) Math.hypot(relX, relY);
            if (dist > maxR && dist > 1e-4f) {
                float scale = maxR / dist;
                ax = relX * scale;
                ay = fy + relY * scale;
                if (Math.abs(ay - fy) < minDy) {
                    ay = topCorner ? fy + minDy : fy - minDy;
                    float rem = (float) Math.sqrt(Math.max(0f, maxR * maxR - minDy * minDy));
                    ax = Math.max(-rem, Math.min(rem, ax));
                }
            }
            if (fx - ax < 1.5f) ax = fx - 1.5f;

            float gx = (ax + fx) * 0.5f;
            float gy = (ay + fy) * 0.5f;

            float dgx = fx - gx;
            float dgy = fy - gy;
            float ex = gx - (dgy * dgy) / dgx;
            float ey = fy;
            if (ex < 0f) {
                ex = 0f;
            }

            float hx = fx;
            float hy = gy - (dgx * dgx) / dgy;

            float cx = ex - (fx - ex) * 0.5f;
            float cy = fy;
            float jx = fx;
            float jy = hy - (fy - hy) * 0.5f;

            // Closed-form midpoints on baseline c-j (identical to intersections of a-e/a-h with c-j).
            float bx = (ax + ex) * 0.5f;
            float by = (ay + ey) * 0.5f;
            float kx = (ax + hx) * 0.5f;
            float ky = (ay + hy) * 0.5f;

            // De Casteljau split at t=0.5 for quad(c, e, b) and quad(j, h, k).
            float mbx = (ex + bx) * 0.5f;
            float mby = (ey + by) * 0.5f;
            float mkx = (hx + kx) * 0.5f;
            float mky = (hy + ky) * 0.5f;

            float dx = (cx + 2f * ex + bx) * 0.25f;
            float dy = (cy + 2f * ey + by) * 0.25f;
            float ix = (jx + 2f * hx + kx) * 0.25f;
            float iy = (jy + 2f * hy + ky) * 0.25f;

            return new Geometry(
                    ax, ay, fx, fy, gx, gy, ex, ey, hx, hy, cx, cy, jx, jy,
                    bx, by, kx, ky, dx, dy, ix, iy, mbx, mby, mkx, mky);
        }

        public float foldDistance() {
            return (float) Math.hypot(fx - ax, fy - ay);
        }

        public float foldAngleDeg() {
            return (float) Math.toDegrees(Math.atan2(hy - ey, hx - ex));
        }
    }

    /**
     * Maps forward drag finger X cleanly to the turning corner X:
     * 1-to-1 when starting near the right edge (>=65% width), or smoothly relative from the right edge
     * when starting mid-screen so the corner never teleports away from the user's finger.
     */
    public static float computeForwardDragAx(float startX, float curX, float width) {
        float w = Math.max(4f, width);
        if (startX >= w * 0.65f) {
            return Math.min(w - 2f, curX);
        }
        return Math.min(w - 2f, (w - 2f) + (curX - startX) * 1.25f);
    }

    public static float[] mapBackwardDragPoint(
            float startX, float curX, float curY, float width, float height, boolean topCorner) {
        float w = Math.max(4f, width);
        float h = Math.max(4f, height);
        float fy = topCorner ? 0f : h;
        float progress = Math.max(0f, Math.min(1f, (curX - startX) / (w * 0.92f)));
        float ax = -0.88f * w + progress * (0.88f * w + w - 2f);
        float clampedY = Math.max(12f, Math.min(h - 12f, curY));
        float ay = clampedY + (fy - clampedY) * (progress * 0.35f);
        ay = Math.max(2f, Math.min(h - 2f, ay));
        return new float[]{ ax, ay };
    }

    private static final int STATE_IDLE = 0;
    private static final int STATE_PREPARING = 1;
    private static final int STATE_DRAGGING = 2;
    private static final int STATE_ANIMATING = 3;
    private static final int STATE_HOLD_ORIGINAL = 4;

    private static final class ThemeColors {
        final int pageBg;
        final int backBg;
        final int shadowAlpha;
        final int bleedAlpha;

        ThemeColors(int pageBg, int backBg, int shadowAlpha, int bleedAlpha) {
            this.pageBg = pageBg;
            this.backBg = backBg;
            this.shadowAlpha = shadowAlpha;
            this.bleedAlpha = bleedAlpha;
        }
    }

    private static ThemeColors resolveThemeColors(String theme) {
        if ("sepia".equals(theme)) {
            return new ThemeColors(0xFFF4ECE0, 0xFFE9DEC9, 108, 36);
        }
        if ("green".equals(theme)) {
            return new ThemeColors(0xFFE4EFE6, 0xFFD5E3D7, 105, 34);
        }
        if ("dark".equals(theme)) {
            return new ThemeColors(0xFF0C0E12, 0xFF181C23, 165, 38);
        }
        return new ThemeColors(0xFFFAF9F6, 0xFFEDEAE2, 98, 34);
    }

    private int state = STATE_IDLE;
    private int activeSeq = 0;
    private int activeDir = 1;
    private boolean interactive = false;
    private boolean pendingRelease = false;
    private float pendingReleaseVx = 0f;
    private boolean pendingCommit = true;
    private boolean topCorner = false;
    private boolean isDarkTheme = false;

    private int contentTopPx = 0;
    private int contentBottomPx = 0;

    private ThemeColors colors = resolveThemeColors("light");
    private Bitmap curBitmap;
    private Bitmap nextBitmap;
    private Bitmap topBitmap;
    private Bitmap bottomBitmap;

    private float dragStartX, dragStartY;
    private float dragCurX, dragCurY;
    private float curAx, curAy;

    private ValueAnimator animator;
    private VelocityTracker velocityTracker;
    private Callback callback;

    private final Path pathFoldAndNext = new Path();
    private final Path pathBack = new Path();
    private final Path pathFrontShadow = new Path();
    private final Matrix reflectMatrix = new Matrix();
    private final Rect bandSrcRect = new Rect();
    private final Rect bandDstRect = new Rect();
    private final Paint bitmapPaint = new Paint(Paint.ANTI_ALIAS_FLAG | Paint.FILTER_BITMAP_FLAG);
    private final Paint backFillPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final Paint bleedPaint = new Paint(Paint.ANTI_ALIAS_FLAG | Paint.FILTER_BITMAP_FLAG);
    private final Paint shadowPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final Paint frontEdgeShadowPaint = new Paint(Paint.ANTI_ALIAS_FLAG);

    public PageCurlOverlayView(Context context) {
        super(context);
        setWillNotDraw(false);
        setVisibility(GONE);
        frontEdgeShadowPaint.setStyle(Paint.Style.STROKE);
        frontEdgeShadowPaint.setStrokeCap(Paint.Cap.ROUND);
        frontEdgeShadowPaint.setStrokeJoin(Paint.Join.ROUND);
    }

    public void setCallback(Callback callback) {
        this.callback = callback;
    }

    public boolean isBusy() {
        return state != STATE_IDLE;
    }

    public boolean isAnimating() {
        return state == STATE_ANIMATING;
    }

    public boolean isHoldOriginal() {
        return state == STATE_HOLD_ORIGINAL;
    }

    public boolean isInteractiveDragActive() {
        return interactive && (state == STATE_PREPARING || state == STATE_DRAGGING);
    }

    public void forceCompleteAnimation() {
        if (state != STATE_ANIMATING) return;
        int seq = activeSeq;
        boolean committed = pendingCommit;
        cancelAnimator();
        finishState(seq, committed);
    }

    public void beginCurl(
            int seq, int dir, WebView webView,
            float startXRatio, float startYRatio,
            float curXRatio, float curYRatio,
            boolean interactive, String theme,
            boolean fingerStillDown, float latestX, float latestY, float latestVx,
            float contentTopRatio, float contentBottomRatio) {
        cancelAnimator();
        clearVelocityTracker();
        int w = getWidth() > 0 ? getWidth() : (webView != null ? webView.getWidth() : 0);
        int h = getHeight() > 0 ? getHeight() : (webView != null ? webView.getHeight() : 0);
        if (webView == null || w <= 4 || h <= 4) {
            notifyFinished(seq, true);
            return;
        }

        // Compute stationary header/footer clip bounds with safe fallback.
        int topPx = Math.max(0, Math.min(h, Math.round((Float.isFinite(contentTopRatio) ? contentTopRatio : 0f) * h)));
        int botPx = Math.max(0, Math.min(h, Math.round((Float.isFinite(contentBottomRatio) ? contentBottomRatio : 1f) * h)));
        if (botPx - topPx < h * 0.3f) {
            topPx = 0;
            botPx = h;
        }
        this.contentTopPx = topPx;
        this.contentBottomPx = botPx;
        int contentH = Math.max(4, botPx - topPx);

        this.activeSeq = seq;
        this.activeDir = dir >= 0 ? 1 : -1;
        this.interactive = interactive;
        this.pendingRelease = false;
        this.pendingReleaseVx = 0f;
        this.pendingCommit = true;
        this.isDarkTheme = "dark".equals(theme);
        this.colors = resolveThemeColors(theme);

        this.dragStartX = startXRatio * w;
        this.dragStartY = startYRatio * h;
        this.dragCurX = (interactive && Float.isFinite(latestX) && latestX > 0f) ? latestX : curXRatio * w;
        this.dragCurY = (interactive && Float.isFinite(latestY) && latestY > 0f) ? latestY : curYRatio * h;

        float localStartY = Math.max(0f, Math.min(contentH, dragStartY - contentTopPx));
        this.topCorner = (localStartY / contentH) < 0.36f;

        if (interactive && !fingerStillDown) {
            this.pendingRelease = true;
            this.pendingReleaseVx = Float.isFinite(latestVx) ? latestVx : 0f;
        }

        this.curBitmap = captureWebView(webView, w, h, colors.pageBg, curBitmap);
        this.topBitmap = curBitmap;
        this.bottomBitmap = null;

        updateCurlPointFromDrag(w, contentH);
        this.state = STATE_PREPARING;
        setVisibility(VISIBLE);
        invalidate();
    }

    public void onTargetReady(int seq, WebView webView) {
        if (seq != activeSeq || state == STATE_IDLE || state == STATE_HOLD_ORIGINAL) return;
        int w = getWidth() > 0 ? getWidth() : (webView != null ? webView.getWidth() : 0);
        int h = getHeight() > 0 ? getHeight() : (webView != null ? webView.getHeight() : 0);
        if (webView == null || w <= 4 || h <= 4 || curBitmap == null) {
            finishState(seq, true);
            return;
        }
        int contentH = Math.max(4, contentBottomPx - contentTopPx);
        this.nextBitmap = captureWebView(webView, w, h, colors.pageBg, nextBitmap);
        if (activeDir > 0) {
            this.topBitmap = curBitmap;
            this.bottomBitmap = nextBitmap;
        } else {
            this.topBitmap = nextBitmap;
            this.bottomBitmap = curBitmap;
        }

        if (interactive) {
            this.state = STATE_DRAGGING;
            updateCurlPointFromDrag(w, contentH);
            if (pendingRelease) {
                float vx = pendingReleaseVx;
                pendingRelease = false;
                pendingReleaseVx = 0f;
                if (evaluateQuickFlickCommit(w, vx)) {
                    // Quick flick already lifted before first drag frame: play a full smooth arc turn (no snap!).
                    startAutoTurnAnimation(w, contentH);
                } else {
                    finishState(seq, false);
                }
            } else {
                invalidate();
            }
        } else {
            startAutoTurnAnimation(w, contentH);
        }
    }

    public void onExternalTouchEvent(MotionEvent ev) {
        if (ev == null || !isInteractiveDragActive()) return;
        if (velocityTracker == null) {
            velocityTracker = VelocityTracker.obtain();
        }
        velocityTracker.addMovement(ev);

        int w = Math.max(4, getWidth());
        int contentH = Math.max(4, contentBottomPx - contentTopPx);
        int action = ev.getActionMasked();
        if (action == MotionEvent.ACTION_MOVE) {
            dragCurX = ev.getX();
            dragCurY = ev.getY();
            if (state == STATE_DRAGGING) {
                updateCurlPointFromDrag(w, contentH);
                invalidate();
            }
        } else if (action == MotionEvent.ACTION_UP || action == MotionEvent.ACTION_CANCEL) {
            dragCurX = ev.getX();
            dragCurY = ev.getY();
            velocityTracker.computeCurrentVelocity(1000);
            float vx = velocityTracker.getXVelocity();
            clearVelocityTracker();

            if (state == STATE_PREPARING) {
                pendingRelease = true;
                pendingReleaseVx = action == MotionEvent.ACTION_CANCEL ? 0f : vx;
            } else if (state == STATE_DRAGGING) {
                boolean committed = action != MotionEvent.ACTION_CANCEL && evaluateDragCommit(w, vx);
                startFinishAnimation(committed, contentH);
            }
        }
    }

    public void hideNow(int seq) {
        if (seq != 0 && seq != activeSeq) return;
        cancelAnimator();
        clearVelocityTracker();
        state = STATE_IDLE;
        interactive = false;
        pendingRelease = false;
        pendingReleaseVx = 0f;
        topBitmap = null;
        bottomBitmap = null;
        setVisibility(GONE);
    }

    public void releaseBitmapsIfIdle() {
        if (state != STATE_IDLE) return;
        topBitmap = null;
        bottomBitmap = null;
        if (curBitmap != null) {
            curBitmap.recycle();
            curBitmap = null;
        }
        if (nextBitmap != null) {
            nextBitmap.recycle();
            nextBitmap = null;
        }
    }

    public void release() {
        cancelAnimator();
        clearVelocityTracker();
        state = STATE_IDLE;
        interactive = false;
        pendingRelease = false;
        pendingReleaseVx = 0f;
        topBitmap = null;
        bottomBitmap = null;
        if (curBitmap != null) {
            curBitmap.recycle();
            curBitmap = null;
        }
        if (nextBitmap != null) {
            nextBitmap.recycle();
            nextBitmap = null;
        }
        setVisibility(GONE);
    }

    private boolean evaluateDragCommit(float w, float vx) {
        float dx = dragCurX - dragStartX;
        if (activeDir > 0) {
            return dx < -0.20f * w || (vx < -580f && dx < -10f);
        } else {
            return dx > 0.20f * w || (vx > 580f && dx > 10f);
        }
    }

    private boolean evaluateQuickFlickCommit(float w, float vx) {
        if (evaluateDragCommit(w, vx)) return true;
        float dx = dragCurX - dragStartX;
        float minDisp = Math.max(36f, w * 0.045f);
        return activeDir > 0 ? dx < -minDisp : dx > minDisp;
    }

    private void updateCurlPointFromDrag(float w, float contentH) {
        float localStartY = Math.max(2f, Math.min(contentH - 2f, dragStartY - contentTopPx));
        float localCurY = Math.max(2f, Math.min(contentH - 2f, dragCurY - contentTopPx));
        if (activeDir > 0) {
            curAx = computeForwardDragAx(dragStartX, dragCurX, w);
            float ay = localCurY;
            if (localStartY >= contentH * 0.34f && localStartY <= contentH * 0.66f) {
                float biasTarget = contentH * 0.82f;
                ay = localCurY * 0.45f + biasTarget * 0.55f;
            }
            curAy = Math.max(2f, Math.min(contentH - 2f, ay));
        } else {
            float[] pt = mapBackwardDragPoint(dragStartX, dragCurX, localCurY, w, contentH, topCorner);
            curAx = pt[0];
            curAy = pt[1];
        }
    }

    private void startAutoTurnAnimation(float w, float contentH) {
        final int seq = activeSeq;
        final float localStartY = Math.max(2f, Math.min(contentH - 2f, dragStartY - contentTopPx));
        final float startY = topCorner
                ? Math.max(contentH * 0.06f, Math.min(contentH * 0.36f, localStartY))
                : Math.max(contentH * 0.62f, Math.min(contentH * 0.90f, localStartY));

        final float fromX = activeDir > 0 ? w * 0.92f : -w * 0.88f;
        final float toX = activeDir > 0 ? -w * 0.92f : w - 2f;
        final float marginY = Math.max(20f, contentH * 0.02f);
        final float toY = topCorner ? marginY : contentH - marginY;
        final float arcLift = topCorner ? contentH * 0.06f : -contentH * 0.08f;

        curAx = fromX;
        curAy = startY;
        pendingCommit = true;
        state = STATE_ANIMATING;
        interactive = false;

        animator = ValueAnimator.ofFloat(0f, 1f);
        animator.setDuration(260L);
        animator.setInterpolator(new DecelerateInterpolator(1.55f));
        animator.addUpdateListener(anim -> {
            float t = (float) anim.getAnimatedValue();
            curAx = fromX + (toX - fromX) * t;
            float baseY = startY + (toY - startY) * t;
            float arc = (float) Math.sin(t * Math.PI) * arcLift;
            curAy = Math.max(2f, Math.min(contentH - 2f, baseY + arc));
            invalidate();
        });
        animator.addListener(new AnimatorListenerAdapter() {
            private boolean cancelled = false;
            @Override public void onAnimationCancel(Animator animation) { cancelled = true; }
            @Override public void onAnimationEnd(Animator animation) {
                if (!cancelled && seq == activeSeq) {
                    finishState(seq, true);
                }
            }
        });
        animator.start();
    }

    private void startFinishAnimation(final boolean committed, final float contentH) {
        final int seq = activeSeq;
        final float w = Math.max(4, getWidth());
        final float fromX = curAx;
        final float fromY = curAy;
        final float toX;
        final float marginY = Math.max(20f, contentH * 0.02f);
        final float toY = topCorner ? marginY : contentH - marginY;
        if (activeDir > 0) {
            toX = committed ? -w * 0.92f : w - 2f;
        } else {
            toX = committed ? w - 2f : -w * 0.92f;
        }

        pendingCommit = committed;
        state = STATE_ANIMATING;
        interactive = false;
        long duration = Math.max(160L, Math.min(240L, (long) (Math.abs(toX - fromX) / w * 220f)));
        animator = ValueAnimator.ofFloat(0f, 1f);
        animator.setDuration(duration);
        animator.setInterpolator(new DecelerateInterpolator(1.65f));
        animator.addUpdateListener(anim -> {
            float t = (float) anim.getAnimatedValue();
            curAx = fromX + (toX - fromX) * t;
            curAy = fromY + (toY - fromY) * t;
            invalidate();
        });
        animator.addListener(new AnimatorListenerAdapter() {
            private boolean cancelled = false;
            @Override public void onAnimationCancel(Animator animation) { cancelled = true; }
            @Override public void onAnimationEnd(Animator animation) {
                if (!cancelled && seq == activeSeq) {
                    finishState(seq, committed);
                }
            }
        });
        animator.start();
    }

    private void finishState(int seq, boolean committed) {
        interactive = false;
        pendingRelease = false;
        pendingReleaseVx = 0f;
        if (committed) {
            state = STATE_IDLE;
            topBitmap = null;
            bottomBitmap = null;
            setVisibility(GONE);
        } else {
            // Keep showing flat original page until JS restores WebView underneath and calls hideNow(seq).
            state = STATE_HOLD_ORIGINAL;
            invalidate();
        }
        notifyFinished(seq, committed);
    }

    private void notifyFinished(int seq, boolean committed) {
        if (callback != null) {
            callback.onCurlFinished(seq, committed);
        }
    }

    private void cancelAnimator() {
        if (animator != null) {
            animator.cancel();
            animator = null;
        }
    }

    private void clearVelocityTracker() {
        if (velocityTracker != null) {
            velocityTracker.recycle();
            velocityTracker = null;
        }
    }

    private static Bitmap captureWebView(WebView webView, int w, int h, int bgColor, Bitmap reuse) {
        Bitmap bmp = reuse;
        if (bmp == null || bmp.isRecycled() || bmp.getWidth() != w || bmp.getHeight() != h) {
            if (bmp != null && !bmp.isRecycled()) {
                bmp.recycle();
            }
            // ARGB_8888 matches WebView rendering exactly and avoids RGB_565 sepia/paper tint shift.
            bmp = Bitmap.createBitmap(w, h, Bitmap.Config.ARGB_8888);
        }
        Canvas c = new Canvas(bmp);
        c.drawColor(bgColor);
        try {
            webView.draw(c);
        } catch (Throwable ignored) {
        }
        return bmp;
    }

    @Override
    protected void onDraw(Canvas canvas) {
        super.onDraw(canvas);
        if (state == STATE_IDLE) return;
        int w = getWidth();
        int h = getHeight();
        if (w <= 4 || h <= 4) return;

        if (state == STATE_PREPARING || state == STATE_HOLD_ORIGINAL
                || topBitmap == null || bottomBitmap == null
                || topBitmap.isRecycled() || bottomBitmap.isRecycled()) {
            if (curBitmap != null && !curBitmap.isRecycled()) {
                canvas.drawBitmap(curBitmap, 0f, 0f, bitmapPaint);
            }
            return;
        }

        // Draw stationary header & footer bands from curBitmap so status bar/clock never curl.
        if (curBitmap != null && !curBitmap.isRecycled()) {
            if (contentTopPx > 0) {
                bandSrcRect.set(0, 0, w, contentTopPx);
                bandDstRect.set(0, 0, w, contentTopPx);
                canvas.drawBitmap(curBitmap, bandSrcRect, bandDstRect, bitmapPaint);
            }
            if (contentBottomPx < h) {
                bandSrcRect.set(0, contentBottomPx, w, h);
                bandDstRect.set(0, contentBottomPx, w, h);
                canvas.drawBitmap(curBitmap, bandSrcRect, bandDstRect, bitmapPaint);
            }
        }

        int contentH = Math.max(4, contentBottomPx - contentTopPx);
        float bmpOffsetY = -contentTopPx;

        canvas.save();
        canvas.clipRect(0, contentTopPx, w, contentBottomPx);
        canvas.translate(0f, contentTopPx);

        Geometry g = Geometry.compute(curAx, curAy, w, contentH, topCorner);
        float foldLen = g.foldDistance();
        float progress = Math.max(0f, Math.min(1f, foldLen / (w * 1.15f)));
        float shadowFade = Math.max(0f, Math.min(1f, foldLen / 40f)) * (1f - progress * 0.25f);

        // pathFoldAndNext encloses both the exposed next page AND the curled paper back.
        pathFoldAndNext.reset();
        pathFoldAndNext.moveTo(g.cx, g.cy);
        pathFoldAndNext.quadTo(g.ex, g.ey, g.bx, g.by);
        pathFoldAndNext.lineTo(g.ax, g.ay);
        pathFoldAndNext.lineTo(g.kx, g.ky);
        pathFoldAndNext.quadTo(g.hx, g.hy, g.jx, g.jy);
        pathFoldAndNext.lineTo(g.fx, g.fy);
        pathFoldAndNext.close();

        // pathBack encloses ONLY the curled paper back (C1-tangent with pathFoldAndNext along d-b and i-k).
        pathBack.reset();
        pathBack.moveTo(g.dx, g.dy);
        pathBack.quadTo(g.mbx, g.mby, g.bx, g.by);
        pathBack.lineTo(g.ax, g.ay);
        pathBack.lineTo(g.kx, g.ky);
        pathBack.quadTo(g.mkx, g.mky, g.ix, g.iy);
        pathBack.close();

        float nx = g.fx - g.ax;
        float ny = g.fy - g.ay;
        float nLen = (float) Math.hypot(nx, ny);
        if (nLen < 1e-3f) {
            nx = 1f;
            ny = 0f;
            nLen = 1f;
        }
        nx /= nLen;
        ny /= nLen;

        float ridgeMx = (g.dx + g.ix) * 0.5f;
        float ridgeMy = (g.dy + g.iy) * 0.5f;

        // Pass 1: Visible front of the turning page + soft curved edge shadow hugging the exact fold contour.
        canvas.save();
        canvas.clipOutPath(pathFoldAndNext);
        canvas.drawBitmap(topBitmap, 0f, bmpOffsetY, bitmapPaint);
        if (shadowFade > 0.02f) {
            pathFrontShadow.reset();
            pathFrontShadow.moveTo(g.cx, g.cy);
            pathFrontShadow.quadTo(g.ex, g.ey, g.bx, g.by);
            pathFrontShadow.lineTo(g.ax, g.ay);
            pathFrontShadow.lineTo(g.kx, g.ky);
            pathFrontShadow.quadTo(g.hx, g.hy, g.jx, g.jy);
            frontEdgeShadowPaint.setColor(Color.argb(Math.round(colors.shadowAlpha * 0.14f * shadowFade), 0, 0, 0));
            frontEdgeShadowPaint.setStrokeWidth(Math.max(6f, Math.min(14f, foldLen * 0.05f)));
            canvas.drawPath(pathFrontShadow, frontEdgeShadowPaint);
        }
        canvas.restore();

        // Pass 2: Exposed underlying page + tight cast shadow falling from ridge d-i toward corner f.
        canvas.save();
        canvas.clipPath(pathFoldAndNext);
        canvas.clipOutPath(pathBack);
        canvas.drawBitmap(bottomBitmap, 0f, bmpOffsetY, bitmapPaint);
        if (shadowFade > 0.02f) {
            float castDepth = Math.max(16f, Math.min(w * 0.14f, foldLen * 0.22f));
            int castA = Math.round(colors.shadowAlpha * 0.72f * shadowFade);
            LinearGradient castGrad = new LinearGradient(
                    ridgeMx, ridgeMy,
                    ridgeMx + nx * castDepth, ridgeMy + ny * castDepth,
                    new int[]{
                            Color.argb(castA, 0, 0, 0),
                            Color.argb(Math.round(castA * 0.34f), 0, 0, 0),
                            Color.TRANSPARENT
                    },
                    new float[]{ 0f, 0.34f, 1f },
                    Shader.TileMode.CLAMP);
            shadowPaint.setShader(castGrad);
            canvas.drawPaint(shadowPaint);
        }
        canvas.restore();

        // Pass 3: Curled paper back + subtle mirrored bleed-through + cylindrical highlight/crease shading.
        canvas.save();
        canvas.clipPath(pathBack);
        backFillPaint.setColor(colors.backBg);
        canvas.drawPaint(backFillPaint);

        float ux = g.hx - g.ex;
        float uy = g.hy - g.ey;
        float uLen = (float) Math.hypot(ux, uy);
        if (uLen > 1e-3f) {
            ux /= uLen;
            uy /= uLen;
            float m00 = 2f * ux * ux - 1f;
            float m01 = 2f * ux * uy;
            float m11 = 2f * uy * uy - 1f;
            float tx = g.ex - m00 * g.ex - m01 * g.ey;
            float ty = g.ey - m01 * g.ex - m11 * g.ey;
            reflectMatrix.setValues(new float[]{
                    m00, m01, tx,
                    m01, m11, ty,
                    0f, 0f, 1f
            });
            bleedPaint.setAlpha(colors.bleedAlpha);
            canvas.save();
            canvas.concat(reflectMatrix);
            canvas.drawBitmap(topBitmap, 0f, bmpOffsetY, bleedPaint);
            canvas.restore();
        }

        if (shadowFade > 0.02f) {
            float ridgeDepth = Math.max(24f, Math.min(w * 0.28f, foldLen * 0.48f));
            int hiAlpha = isDarkTheme ? Math.round(42 * shadowFade) : Math.round(86 * shadowFade);
            int creaseAlpha = Math.round(colors.shadowAlpha * 0.32f * shadowFade);
            LinearGradient backGrad = new LinearGradient(
                    ridgeMx, ridgeMy,
                    ridgeMx - nx * ridgeDepth, ridgeMy - ny * ridgeDepth,
                    new int[]{
                            Color.argb(creaseAlpha, 0, 0, 0),
                            Color.argb(hiAlpha, 255, 255, 255),
                            Color.argb(Math.round(creaseAlpha * 0.22f), 0, 0, 0),
                            Color.TRANSPARENT
                    },
                    new float[]{ 0f, 0.14f, 0.60f, 1f },
                    Shader.TileMode.CLAMP);
            shadowPaint.setShader(backGrad);
            canvas.drawPaint(shadowPaint);
        }

        canvas.restore();
        shadowPaint.setShader(null);
        canvas.restore();
    }
}
