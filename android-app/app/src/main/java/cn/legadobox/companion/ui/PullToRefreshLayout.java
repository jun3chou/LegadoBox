package cn.legadobox.companion.ui;

import android.animation.Animator;
import android.animation.AnimatorListenerAdapter;
import android.animation.ValueAnimator;
import android.content.Context;
import android.graphics.Canvas;
import android.graphics.Color;
import android.graphics.Paint;
import android.graphics.Path;
import android.graphics.RectF;
import android.graphics.Typeface;
import android.os.SystemClock;
import android.provider.Settings;
import android.util.TypedValue;
import android.view.Gravity;
import android.view.HapticFeedbackConstants;
import android.view.MotionEvent;
import android.view.View;
import android.view.ViewConfiguration;
import android.view.ViewGroup;
import android.view.animation.DecelerateInterpolator;
import android.view.animation.LinearInterpolator;
import android.widget.FrameLayout;
import android.widget.LinearLayout;
import android.widget.TextView;

public final class PullToRefreshLayout extends FrameLayout {
    public enum PullState {
        IDLE,
        PULLING,
        READY,
        REFRESHING
    }

    public interface OnRefreshListener {
        void onRefresh();
    }

    public static final int KINDLE_VARIANT_COUNT = 6;

    public static int nextVariantIndex(int current) {
        return ((current + 1) % KINDLE_VARIANT_COUNT + KINDLE_VARIANT_COUNT) % KINDLE_VARIANT_COUNT;
    }

    public static float computeDampedPull(float rawDy, float maxPullPx) {
        if (rawDy <= 0f || maxPullPx <= 0f) return 0f;
        float damped = rawDy * 0.48f;
        return Math.min(maxPullPx, damped);
    }

    public static PullState resolvePullState(float pullPx, float thresholdPx, boolean refreshing) {
        if (refreshing) return PullState.REFRESHING;
        if (pullPx <= 1f) return PullState.IDLE;
        return pullPx >= thresholdPx ? PullState.READY : PullState.PULLING;
    }

    private final float touchSlop;
    private final float thresholdPx;
    private final float holdPx;
    private final float maxPullPx;

    private final LinearLayout bgHeader;
    private final PullKindleView kindleView;
    private final TextView statusText;
    private View contentView;

    private OnRefreshListener refreshListener;
    private PullState state = PullState.IDLE;
    private boolean refreshInHeader;
    private boolean dragging = false;
    private boolean readyHapticFired = false;
    private float startX = 0f;
    private float startY = 0f;
    private float currentPullPx = 0f;
    private long refreshStartedAtMs = 0L;

    private ValueAnimator settleAnim;
    private Runnable finishDelayTask;
    private boolean showingDone = false;
    private final int colorInk;
    private final int colorMuted;
    private final int colorOk;

    public PullToRefreshLayout(Context context, int cInk, int cMuted, int cOk, int cBorder) {
        this(context, cInk, cMuted, cOk, cBorder, false);
    }

    public PullToRefreshLayout(Context context, int cInk, int cMuted, int cOk, int cBorder, boolean darkTheme) {
        super(context);
        this.colorInk = cInk;
        this.colorMuted = cMuted;
        this.colorOk = cOk;
        this.touchSlop = ViewConfiguration.get(context).getScaledTouchSlop();
        this.thresholdPx = dpF(66f);
        this.holdPx = dpF(64f);
        this.maxPullPx = dpF(112f);

        setClipChildren(true);
        setClipToPadding(true);

        bgHeader = new LinearLayout(context);
        bgHeader.setOrientation(LinearLayout.HORIZONTAL);
        bgHeader.setGravity(Gravity.CENTER);
        bgHeader.setAlpha(0f);

        kindleView = new PullKindleView(context, cOk, darkTheme);
        LinearLayout.LayoutParams spLp = new LinearLayout.LayoutParams(dp(24), dp(24));
        spLp.setMarginEnd(dp(7));
        bgHeader.addView(kindleView, spLp);

        statusText = new TextView(context);
        statusText.setText("下拉刷新");
        statusText.setTextColor(cMuted);
        statusText.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12f);
        statusText.setTypeface(Typeface.create("sans-serif-medium", Typeface.NORMAL));
        statusText.setLetterSpacing(0.02f);
        statusText.setIncludeFontPadding(false);
        bgHeader.addView(statusText);

        FrameLayout.LayoutParams hLp = new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, dp(64));
        hLp.gravity = Gravity.TOP | Gravity.CENTER_HORIZONTAL;
        addView(bgHeader, hLp);
    }

    public void setContentView(View view) {
        if (contentView != null) {
            removeView(contentView);
        }
        contentView = view;
        if (contentView != null) {
            addView(contentView, new FrameLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));
        }
    }

    public void setRevealBackground(int revealColor, int contentColor) {
        setBackgroundColor(revealColor);
        if (contentView != null) {
            contentView.setBackgroundColor(contentColor);
        }
    }

    public void setOnRefreshListener(OnRefreshListener listener) {
        this.refreshListener = listener;
    }

    public void setRefreshInHeader(boolean enabled) {
        refreshInHeader = enabled;
    }

    public void finishRefreshing() {
        if (state != PullState.REFRESHING) return;
        long elapsed = SystemClock.uptimeMillis() - refreshStartedAtMs;
        long wait = Math.max(0L, 480L - elapsed);
        if (finishDelayTask != null) {
            removeCallbacks(finishDelayTask);
            finishDelayTask = null;
        }
        if (wait > 0L) {
            finishDelayTask = () -> {
                finishDelayTask = null;
                completeRefreshAndSpringBack();
            };
            postDelayed(finishDelayTask, wait);
        } else {
            completeRefreshAndSpringBack();
        }
    }

    private void completeRefreshAndSpringBack() {
        if (state != PullState.REFRESHING) return;
        showingDone = true;
        kindleView.stopMotion();
        kindleView.setDone(true);
        statusText.setText("刷新成功");
        statusText.setTextColor(colorOk);
        finishDelayTask = () -> {
            finishDelayTask = null;
            state = PullState.IDLE;
            animatePullTo(0f, 260L, () -> {
                showingDone = false;
                kindleView.setDone(false);
                statusText.setText("下拉刷新");
                statusText.setTextColor(colorMuted);
            });
        };
        postDelayed(finishDelayTask, 650L);
    }

    private boolean canChildScrollUp() {
        return contentView != null && contentView.canScrollVertically(-1);
    }

    @Override
    public boolean onInterceptTouchEvent(MotionEvent ev) {
        if (contentView == null || state == PullState.REFRESHING || !isEnabled()) {
            return false;
        }
        int action = ev.getActionMasked();
        if (action == MotionEvent.ACTION_DOWN) {
            startX = ev.getX();
            startY = ev.getY();
            dragging = false;
            readyHapticFired = false;
            return false;
        }
        if (action == MotionEvent.ACTION_MOVE) {
            float dx = ev.getX() - startX;
            float dy = ev.getY() - startY;
            if (dy > touchSlop && Math.abs(dy) > Math.abs(dx) * 1.25f && !canChildScrollUp()) {
                if (settleAnim != null) settleAnim.cancel();
                dragging = true;
                startY = ev.getY();
                return true;
            }
        }
        return false;
    }

    @Override
    public boolean onTouchEvent(MotionEvent ev) {
        if (contentView == null || state == PullState.REFRESHING || !isEnabled()) {
            return false;
        }
        int action = ev.getActionMasked();
        if (action == MotionEvent.ACTION_MOVE) {
            float rawDy = ev.getY() - startY;
            if (rawDy < 0f) rawDy = 0f;
            float pull = computeDampedPull(rawDy, maxPullPx);
            applyPull(pull, false);
            return true;
        }
        if (action == MotionEvent.ACTION_UP || action == MotionEvent.ACTION_CANCEL) {
            if (!dragging) return false;
            dragging = false;
            boolean trigger = action == MotionEvent.ACTION_UP && currentPullPx >= thresholdPx;
            if (trigger && !refreshInHeader) {
                state = PullState.REFRESHING;
                refreshStartedAtMs = SystemClock.uptimeMillis();
                applyPull(currentPullPx, true);
                animatePullTo(holdPx, 240L, null);
            } else {
                state = PullState.IDLE;
                kindleView.stopMotion();
                animatePullTo(0f, 240L, null);
            }
            if (trigger && refreshListener != null) refreshListener.onRefresh();
            return true;
        }
        return super.onTouchEvent(ev);
    }

    private void applyPull(float pullPx, boolean forceRefreshing) {
        currentPullPx = Math.max(0f, pullPx);
        if (contentView != null) {
            contentView.setTranslationY(currentPullPx);
            contentView.setElevation(0f);
        }
        PullState next = resolvePullState(currentPullPx, thresholdPx, forceRefreshing || state == PullState.REFRESHING);
        if (next == PullState.READY && !readyHapticFired) {
            readyHapticFired = true;
            performHapticFeedback(HapticFeedbackConstants.CLOCK_TICK);
        } else if (next == PullState.PULLING) {
            readyHapticFired = false;
        }
        if (state != PullState.REFRESHING) {
            state = next;
        }

        float progress = Math.max(0f, Math.min(1f, currentPullPx / thresholdPx));
        bgHeader.setTranslationY((Math.min(currentPullPx, holdPx) - holdPx) * 0.5f);
        bgHeader.setAlpha(currentPullPx > 2f ? Math.min(1f, progress * 1.15f) : 0f);
        if (showingDone) return;

        if (state == PullState.REFRESHING) {
            statusText.setText("正在刷新");
            statusText.setTextColor(colorInk);
            kindleView.startMotion(320L, 540L);
        } else if (next == PullState.READY) {
            statusText.setText("松手刷新");
            statusText.setTextColor(colorInk);
            kindleView.startMotion(320L, 720L);
        } else if (currentPullPx > dpF(4f)) {
            statusText.setText("下拉刷新");
            statusText.setTextColor(colorMuted);
            kindleView.startMotion(380L, 720L);
        } else {
            statusText.setText("下拉刷新");
            statusText.setTextColor(colorMuted);
            kindleView.stopMotion();
        }
    }

    private void animatePullTo(float targetPx, long durationMs, final Runnable onDone) {
        if (settleAnim != null) {
            settleAnim.cancel();
        }
        final boolean keepRefreshing = state == PullState.REFRESHING;
        settleAnim = ValueAnimator.ofFloat(currentPullPx, targetPx);
        settleAnim.setDuration(durationMs);
        settleAnim.setInterpolator(new DecelerateInterpolator(2.0f));
        settleAnim.addUpdateListener(animation -> applyPull((float) animation.getAnimatedValue(), keepRefreshing));
        settleAnim.addListener(new AnimatorListenerAdapter() {
            @Override
            public void onAnimationEnd(Animator animation) {
                if (onDone != null) onDone.run();
            }
        });
        settleAnim.start();
    }

    @Override
    protected void onDetachedFromWindow() {
        if (finishDelayTask != null) {
            removeCallbacks(finishDelayTask);
            finishDelayTask = null;
        }
        if (settleAnim != null) {
            settleAnim.cancel();
            settleAnim = null;
        }
        kindleView.stopMotion();
        super.onDetachedFromWindow();
    }

    private int dp(int v) {
        return Math.round(v * getResources().getDisplayMetrics().density);
    }

    private float dpF(float v) {
        return v * getResources().getDisplayMetrics().density;
    }

    private static final class PullKindleView extends View {
        private final Paint fillPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
        private final Paint strokePaint = new Paint(Paint.ANTI_ALIAS_FLAG);
        private final Paint shadowPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
        private final RectF rect = new RectF();
        private final Path path = new Path();
        private final int colorOk;
        private final boolean darkTheme;
        private final float dp;

        private int variantIdx = 0;
        private boolean done = false;
        private long cycleIntervalMs = 0L;
        private long wobbleDurationMs = 0L;
        private float wobblePhase = 0f;
        private float popScale = 1f;
        private float popAlpha = 1f;
        private ValueAnimator wobbleAnim;
        private ValueAnimator popAnim;
        private Runnable cycleTask;

        PullKindleView(Context ctx, int colorOk, boolean darkTheme) {
            super(ctx);
            this.colorOk = colorOk;
            this.darkTheme = darkTheme;
            this.dp = ctx.getResources().getDisplayMetrics().density;
            fillPaint.setStyle(Paint.Style.FILL);
            strokePaint.setStyle(Paint.Style.STROKE);
            strokePaint.setStrokeCap(Paint.Cap.ROUND);
            strokePaint.setStrokeJoin(Paint.Join.ROUND);
            shadowPaint.setStyle(Paint.Style.FILL);
            shadowPaint.setColor(darkTheme ? 0x7A000000 : 0x240F172A);
        }

        private boolean isReducedMotion() {
            try {
                return Settings.Global.getFloat(
                        getContext().getContentResolver(), Settings.Global.ANIMATOR_DURATION_SCALE, 1f) == 0f;
            } catch (Throwable ignored) {
                return false;
            }
        }

        void startMotion(long cycleMs, long wobbleMs) {
            if (done) return;
            boolean reduced = isReducedMotion();
            long effectiveCycle = reduced ? 650L : cycleMs;
            if (cycleTask == null || cycleIntervalMs != effectiveCycle) {
                stopCycle();
                cycleIntervalMs = effectiveCycle;
                cycleTask = new Runnable() {
                    @Override
                    public void run() {
                        if (done) return;
                        variantIdx = nextVariantIndex(variantIdx);
                        if (!isReducedMotion()) startPop(0.84f, 1.06f, 0.6f, 220L);
                        invalidate();
                        postDelayed(this, cycleIntervalMs);
                    }
                };
                postDelayed(cycleTask, cycleIntervalMs);
            }
            if (reduced) {
                stopWobble();
                return;
            }
            if (wobbleAnim == null || wobbleDurationMs != wobbleMs) {
                stopWobble();
                wobbleDurationMs = wobbleMs;
                wobbleAnim = ValueAnimator.ofFloat(0f, 1f);
                wobbleAnim.setDuration(wobbleMs);
                wobbleAnim.setRepeatCount(ValueAnimator.INFINITE);
                wobbleAnim.setInterpolator(new LinearInterpolator());
                wobbleAnim.addUpdateListener(anim -> {
                    wobblePhase = (float) anim.getAnimatedValue();
                    invalidate();
                });
                wobbleAnim.start();
            }
        }

        void setDone(boolean isDone) {
            this.done = isDone;
            if (isDone) {
                stopMotion();
                if (!isReducedMotion()) startPop(0.86f, 1.08f, 1f, 280L);
            } else {
                stopPop();
            }
            invalidate();
        }

        void stopMotion() {
            stopCycle();
            stopWobble();
        }

        private void stopCycle() {
            if (cycleTask != null) {
                removeCallbacks(cycleTask);
                cycleTask = null;
            }
            cycleIntervalMs = 0L;
        }

        private void stopWobble() {
            if (wobbleAnim != null) {
                wobbleAnim.cancel();
                wobbleAnim = null;
            }
            wobbleDurationMs = 0L;
            wobblePhase = 0f;
            invalidate();
        }

        private void stopPop() {
            if (popAnim != null) {
                popAnim.cancel();
                popAnim = null;
            }
            popScale = 1f;
            popAlpha = 1f;
        }

        private void startPop(float startScale, float peakScale, float startAlpha, long durationMs) {
            stopPop();
            popAnim = ValueAnimator.ofFloat(0f, 1f);
            popAnim.setDuration(durationMs);
            popAnim.addUpdateListener(anim -> {
                float t = (float) anim.getAnimatedValue();
                if (t < 0.6f) {
                    float f = t / 0.6f;
                    popScale = startScale + (peakScale - startScale) * f;
                    popAlpha = startAlpha + (1f - startAlpha) * f;
                } else {
                    float f = (t - 0.6f) / 0.4f;
                    popScale = peakScale + (1f - peakScale) * f;
                    popAlpha = 1f;
                }
                invalidate();
            });
            popAnim.addListener(new AnimatorListenerAdapter() {
                @Override
                public void onAnimationEnd(Animator animation) {
                    popScale = 1f;
                    popAlpha = 1f;
                    invalidate();
                }
            });
            popAnim.start();
        }

        @Override
        protected void onDetachedFromWindow() {
            stopMotion();
            stopPop();
            super.onDetachedFromWindow();
        }

        private void drawRound(Canvas c, float x, float y, float w, float h, float r, float u, int fill, int stroke, float sw) {
            rect.set(x * u, y * u, (x + w) * u, (y + h) * u);
            fillPaint.setColor(fill);
            c.drawRoundRect(rect, r * u, r * u, fillPaint);
            if (stroke != 0 && sw > 0f) {
                strokePaint.setColor(stroke);
                strokePaint.setStrokeWidth(sw * u);
                c.drawRoundRect(rect, r * u, r * u, strokePaint);
            }
        }

        private void drawLine(Canvas c, float x1, float x2, float y, float u, int color, float sw) {
            strokePaint.setColor(color);
            strokePaint.setStrokeWidth(sw * u);
            c.drawLine(x1 * u, y * u, x2 * u, y * u, strokePaint);
        }

        @Override
        protected void onDraw(Canvas canvas) {
            super.onDraw(canvas);
            int w = getWidth(), h = getHeight();
            if (w <= 0 || h <= 0) return;
            float u = Math.min(w, h) / 24f;
            canvas.save();

            // Outer wobble matches CSS ptrKindleWobble (-6deg..6deg, translateY 0..-1.5dp)
            if (wobbleAnim != null && !done) {
                double rad = wobblePhase * Math.PI * 2.0;
                float angle = (float) (-6.0 * Math.cos(rad));
                float lift = (float) (-1.5 * dp * (0.5 - 0.5 * Math.cos(rad)));
                canvas.translate(0f, lift);
                canvas.rotate(angle, w * 0.50f, h * 0.62f);
            }
            if (popScale != 1f) {
                canvas.scale(popScale, popScale, w * 0.50f, h * 0.58f);
            }
            int savedAlpha = popAlpha < 1f ? canvas.saveLayerAlpha(0, 0, w, h, Math.round(popAlpha * 255f)) : -1;

            // Screen bounds for done overlay
            float sx = 6.8f, sy = 4.5f, sw = 10.4f, sh = 12.6f, srx = 0.9f;
            float cx1 = 9.3f, cy1 = 10.9f, cx2 = 11.1f, cy2 = 12.7f, cx3 = 14.7f, cy3 = 8.9f;
            float shadowOff = darkTheme ? 0.9f * u : 0.7f * u;

            switch (variantIdx) {
                case 0: // kt6-matcha
                    rect.set(4.5f * u, 2.2f * u + shadowOff, 19.5f * u, 21.8f * u + shadowOff);
                    canvas.drawRoundRect(rect, 2.6f * u, 2.6f * u, shadowPaint);
                    drawRound(canvas, 4.5f, 2.2f, 15f, 19.6f, 2.6f, u, 0xFF8DAA7E, Color.argb(107, 255, 255, 255), 0.7f);
                    drawRound(canvas, 6.8f, 4.5f, 10.4f, 12.6f, 0.9f, u, 0xFFF4F2EC, 0xFF6B855D, 0.5f);
                    drawLine(canvas, 8.6f, 15.4f, 7.8f, u, 0xFF9AA396, 1f);
                    drawLine(canvas, 8.6f, 14.2f, 10.4f, u, 0xFF9AA396, 1f);
                    drawLine(canvas, 8.6f, 12.8f, 13f, u, 0xFF9AA396, 1f);
                    drawRound(canvas, 10f, 18.9f, 4f, 1f, 0.5f, u, Color.argb(107, 34, 48, 28), 0, 0f);
                    break;
                case 1: // oasis-champagne
                    sx = 4.5f; sy = 5.5f; sw = 11.4f; sh = 13f; srx = 0.9f;
                    cx1 = 7.5f; cy1 = 12.1f; cx2 = 9.4f; cy2 = 14f; cx3 = 13.2f; cy3 = 10f;
                    rect.set(2.4f * u, 3.5f * u + shadowOff, 21.6f * u, 20.5f * u + shadowOff);
                    canvas.drawRoundRect(rect, 2.4f * u, 2.4f * u, shadowPaint);
                    drawRound(canvas, 2.4f, 3.5f, 19.2f, 17f, 2.4f, u, 0xFFCBB899, Color.argb(122, 255, 255, 255), 0.7f);
                    drawRound(canvas, 4.5f, 5.5f, 11.4f, 13f, 0.9f, u, 0xFFF4F2EC, 0xFFA69476, 0.45f);
                    drawLine(canvas, 6.4f, 14f, 9f, u, 0xFFA8A193, 1f);
                    drawLine(canvas, 6.4f, 12.8f, 11.7f, u, 0xFFA8A193, 1f);
                    drawLine(canvas, 6.4f, 11.4f, 14.4f, u, 0xFFA8A193, 1f);
                    drawRound(canvas, 18f, 8.2f, 1.6f, 3.1f, 0.8f, u, 0xFF8C7A5C, 0, 0f);
                    drawRound(canvas, 18f, 12.7f, 1.6f, 3.1f, 0.8f, u, 0xFF8C7A5C, 0, 0f);
                    break;
                case 2: // pw6-raspberry
                    sx = 5.9f; sy = 3.9f; sw = 12.2f; sh = 14.2f; srx = 1f;
                    cx1 = 9.2f; cy1 = 11.1f; cx2 = 11.1f; cy2 = 13f; cx3 = 14.9f; cy3 = 9f;
                    rect.set(4f * u, 2f * u + shadowOff, 20f * u, 22f * u + shadowOff);
                    canvas.drawRoundRect(rect, 2.8f * u, 2.8f * u, shadowPaint);
                    drawRound(canvas, 4f, 2f, 16f, 20f, 2.8f, u, 0xFFA3405E, Color.argb(87, 255, 255, 255), 0.7f);
                    drawRound(canvas, 5.9f, 3.9f, 12.2f, 14.2f, 1f, u, 0xFFF4F2EC, 0, 0f);
                    drawLine(canvas, 7.9f, 16.1f, 7.2f, u, 0xFFA89BA0, 1f);
                    drawLine(canvas, 7.9f, 14.7f, 9.8f, u, 0xFFA89BA0, 1f);
                    drawLine(canvas, 7.9f, 15.3f, 12.4f, u, 0xFFA89BA0, 1f);
                    drawLine(canvas, 7.9f, 12.4f, 15f, u, 0xFFA89BA0, 1f);
                    drawRound(canvas, 10.2f, 19.6f, 3.6f, 0.95f, 0.48f, u, Color.argb(158, 255, 235, 240), 0, 0f);
                    break;
                case 3: // scribe-jade
                    sx = 5.6f; sy = 5.2f; sw = 9.8f; sh = 13.6f; srx = 0.7f;
                    cx1 = 7.9f; cy1 = 12.1f; cx2 = 9.6f; cy2 = 13.8f; cx3 = 13.1f; cy3 = 10.1f;
                    rect.set(2.2f * u, 2.4f * u + shadowOff, 18.4f * u, 21.6f * u + shadowOff);
                    canvas.drawRoundRect(rect, 2.4f * u, 2.4f * u, shadowPaint);
                    drawRound(canvas, 2.2f, 2.4f, 16.2f, 19.2f, 2.4f, u, 0xFF53766B, Color.argb(92, 255, 255, 255), 0.7f);
                    drawRound(canvas, 3.9f, 3.8f, 12.8f, 16.4f, 1.2f, u, 0xFFF4F2EC, 0, 0f);
                    drawRound(canvas, 5.6f, 5.2f, 9.8f, 13.6f, 0.7f, u, 0xFFEAE7DE, 0xFFCBC7BC, 0.45f);
                    drawLine(canvas, 7.3f, 13.7f, 8.4f, u, 0xFF9AA39F, 0.95f);
                    drawLine(canvas, 7.3f, 12.4f, 11f, u, 0xFF9AA39F, 0.95f);
                    drawLine(canvas, 7.3f, 13.1f, 13.6f, u, 0xFF9AA39F, 0.95f);
                    drawRound(canvas, 19.8f, 3.5f, 2.1f, 14.5f, 1f, u, 0xFF46685D, Color.argb(71, 255, 255, 255), 0.5f);
                    path.reset();
                    path.moveTo(19.8f * u, 18f * u);
                    path.lineTo(21.9f * u, 18f * u);
                    path.lineTo(20.85f * u, 20.4f * u);
                    path.close();
                    fillPaint.setColor(0xFFE6E4DC);
                    canvas.drawPath(path, fillPaint);
                    break;
                case 4: // kt7-alpine
                    sx = 6.4f; sy = 4.1f; sw = 11.2f; sh = 13.6f; srx = 1f;
                    cx1 = 9.3f; cy1 = 11f; cx2 = 11.1f; cy2 = 12.8f; cx3 = 14.7f; cy3 = 9f;
                    rect.set(4.5f * u, 2.2f * u + shadowOff, 19.5f * u, 21.8f * u + shadowOff);
                    canvas.drawRoundRect(rect, 2.6f * u, 2.6f * u, shadowPaint);
                    drawRound(canvas, 4.5f, 2.2f, 15f, 19.6f, 2.6f, u, 0xFF7496B6, Color.argb(112, 255, 255, 255), 0.7f);
                    drawRound(canvas, 6.4f, 4.1f, 11.2f, 13.6f, 1f, u, 0xFFF4F2EC, 0, 0f);
                    drawLine(canvas, 8.3f, 15.7f, 7.5f, u, 0xFF96A4B2, 1f);
                    drawLine(canvas, 8.3f, 14.5f, 10.1f, u, 0xFF96A4B2, 1f);
                    drawLine(canvas, 8.3f, 13.1f, 12.7f, u, 0xFF96A4B2, 1f);
                    drawRound(canvas, 8.3f, 15.3f, 7.4f, 1.1f, 0.55f, u, 0xFFDCE4EC, 0, 0f);
                    drawRound(canvas, 8.3f, 15.3f, 4.4f, 1.1f, 0.55f, u, 0xFF5B80A3, 0, 0f);
                    drawRound(canvas, 10f, 19.1f, 4f, 0.95f, 0.48f, u, Color.argb(107, 24, 42, 58), 0, 0f);
                    break;
                default: // voyage-black
                    sx = 7.2f; sy = 4.4f; sw = 9.6f; sh = 13.6f; srx = 0.8f;
                    cx1 = 9.3f; cy1 = 11.3f; cx2 = 11.1f; cy2 = 13.1f; cx3 = 14.7f; cy3 = 9.3f;
                    rect.set(4f * u, 2f * u + shadowOff, 20f * u, 22f * u + shadowOff);
                    canvas.drawRoundRect(rect, 2.6f * u, 2.6f * u, shadowPaint);
                    drawRound(canvas, 4f, 2f, 16f, 20f, 2.6f, u, 0xFF2E323A, Color.argb(87, 255, 255, 255), 0.8f);
                    drawRound(canvas, 7.2f, 4.4f, 9.6f, 13.6f, 0.8f, u, 0xFFF4F2EC, 0, 0f);
                    drawLine(canvas, 8.8f, 15.2f, 7.8f, u, 0xFF9CA3AF, 0.95f);
                    drawLine(canvas, 8.8f, 14f, 10.5f, u, 0xFF9CA3AF, 0.95f);
                    drawLine(canvas, 8.8f, 14.6f, 13.2f, u, 0xFF9CA3AF, 0.95f);
                    int btnCol = Color.argb(148, 255, 255, 255);
                    fillPaint.setColor(btnCol);
                    canvas.drawCircle(5.6f * u, 8.7f * u, 0.65f * u, fillPaint);
                    drawRound(canvas, 5.3f, 11f, 0.6f, 4.2f, 0.3f, u, btnCol, 0, 0f);
                    canvas.drawCircle(18.4f * u, 8.7f * u, 0.65f * u, fillPaint);
                    drawRound(canvas, 18.1f, 11f, 0.6f, 4.2f, 0.3f, u, btnCol, 0, 0f);
                    drawRound(canvas, 10.2f, 19.6f, 3.6f, 0.9f, 0.45f, u, Color.argb(107, 255, 255, 255), 0, 0f);
                    break;
            }

            if (done) {
                drawRound(canvas, sx, sy, sw, sh, srx, u, colorOk, 0, 0f);
                path.reset();
                path.moveTo(cx1 * u, cy1 * u);
                path.lineTo(cx2 * u, cy2 * u);
                path.lineTo(cx3 * u, cy3 * u);
                strokePaint.setColor(Color.WHITE);
                strokePaint.setStrokeWidth(2f * u);
                canvas.drawPath(path, strokePaint);
            }

            if (savedAlpha >= 0) canvas.restoreToCount(savedAlpha);
            canvas.restore();
        }
    }
}
