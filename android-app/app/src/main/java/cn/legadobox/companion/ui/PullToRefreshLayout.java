package cn.legadobox.companion.ui;

import android.animation.Animator;
import android.animation.AnimatorListenerAdapter;
import android.animation.ValueAnimator;
import android.content.Context;
import android.graphics.Canvas;
import android.graphics.Paint;
import android.graphics.RectF;
import android.graphics.Typeface;
import android.os.SystemClock;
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
    private final PullSpinnerView spinnerView;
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
    private final int colorMuted;
    private final int colorOk;

    public PullToRefreshLayout(Context context, int cInk, int cMuted, int cOk, int cBorder) {
        super(context);
        this.colorMuted = cMuted;
        this.colorOk = cOk;
        this.touchSlop = ViewConfiguration.get(context).getScaledTouchSlop();
        this.thresholdPx = dpF(62f);
        this.holdPx = dpF(62f);
        this.maxPullPx = dpF(112f);

        setClipChildren(true);
        setClipToPadding(true);

        bgHeader = new LinearLayout(context);
        bgHeader.setOrientation(LinearLayout.HORIZONTAL);
        bgHeader.setGravity(Gravity.CENTER);
        bgHeader.setAlpha(0f);

        spinnerView = new PullSpinnerView(context, cInk, cOk, cBorder);
        LinearLayout.LayoutParams spLp = new LinearLayout.LayoutParams(dp(18), dp(18));
        spLp.setMarginEnd(dp(8));
        bgHeader.addView(spinnerView, spLp);

        statusText = new TextView(context);
        statusText.setText("继续下拉刷新");
        statusText.setTextColor(cMuted);
        statusText.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
        statusText.setTypeface(Typeface.DEFAULT_BOLD);
        statusText.setIncludeFontPadding(false);
        bgHeader.addView(statusText);

        FrameLayout.LayoutParams hLp = new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, dp(56));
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
            contentView.setOutlineProvider(new android.view.ViewOutlineProvider() {
                @Override
                public void getOutline(View view, android.graphics.Outline outline) {
                    float r = currentPullPx > 0.5f ? dpF(18f) : 0f;
                    outline.setRoundRect(0, 0, view.getWidth(), view.getHeight() + Math.round(r), r);
                }
            });
            contentView.setClipToOutline(true);
        }
    }

    public void setOnRefreshListener(OnRefreshListener listener) {
        this.refreshListener = listener;
    }

    // The device list reports discovery in its persistent status row.
    public void setRefreshInHeader(boolean enabled) {
        refreshInHeader = enabled;
    }

    public void finishRefreshing() {
        if (state != PullState.REFRESHING) return;
        long elapsed = SystemClock.uptimeMillis() - refreshStartedAtMs;
        long wait = Math.max(0L, 420L - elapsed);
        if (finishDelayTask != null) {
            removeCallbacks(finishDelayTask);
            finishDelayTask = null;
        }
        if (wait > 0L) {
            finishDelayTask = new Runnable() {
                @Override
                public void run() {
                    finishDelayTask = null;
                    completeRefreshAndSpringBack();
                }
            };
            postDelayed(finishDelayTask, wait);
        } else {
            completeRefreshAndSpringBack();
        }
    }

    private void completeRefreshAndSpringBack() {
        if (state != PullState.REFRESHING) return;
        spinnerView.setSpinning(false);
        spinnerView.setDone(true);
        showingDone = true;
        statusText.setText("刷新成功");
        statusText.setTextColor(colorOk);
        finishDelayTask = new Runnable() {
            @Override
            public void run() {
                finishDelayTask = null;
                state = PullState.IDLE;
                animatePullTo(0f, 260L, new Runnable() {
                    @Override
                    public void run() {
                        showingDone = false;
                        spinnerView.setDone(false);
                        statusText.setTextColor(colorMuted);
                    }
                });
            }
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
                spinnerView.setSpinning(true);
                statusText.setText("正在刷新…");
                animatePullTo(holdPx, 220L, null);
            } else {
                state = PullState.IDLE;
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
            // Keep the device list flush with the header, leaving shadows to individual cards.
            contentView.setElevation(!refreshInHeader && currentPullPx > 0.5f ? dpF(6f) : 0f);
            contentView.invalidateOutline();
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
        bgHeader.setAlpha(currentPullPx > 2f ? Math.min(1f, progress * 1.15f) : 0f);
        if (showingDone) return;
        spinnerView.setProgress(progress, next == PullState.READY || state == PullState.REFRESHING);
        if (state == PullState.REFRESHING) {
            statusText.setText("正在刷新…");
        } else if (next == PullState.READY) {
            statusText.setText("松手刷新");
        } else {
            statusText.setText("继续下拉刷新");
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
        settleAnim.addUpdateListener(new ValueAnimator.AnimatorUpdateListener() {
            @Override
            public void onAnimationUpdate(ValueAnimator animation) {
                applyPull((float) animation.getAnimatedValue(), keepRefreshing);
            }
        });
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
        spinnerView.setSpinning(false);
        super.onDetachedFromWindow();
    }

    private int dp(int v) {
        return Math.round(v * getResources().getDisplayMetrics().density);
    }

    private float dpF(float v) {
        return v * getResources().getDisplayMetrics().density;
    }

    private static final class PullSpinnerView extends View {
        private final Paint trackPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
        private final Paint arcPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
        private final RectF oval = new RectF();
        private final int cInk;
        private final int cOk;

        private float progress = 0f;
        private boolean ready = false;
        private boolean spinning = false;
        private boolean done = false;
        private final android.graphics.Path checkPath = new android.graphics.Path();
        private float spinAngle = 0f;
        private ValueAnimator spinAnim;

        PullSpinnerView(Context ctx, int cInk, int cOk, int cBorder) {
            super(ctx);
            this.cInk = cInk;
            this.cOk = cOk;
            float stroke = 2.0f * ctx.getResources().getDisplayMetrics().density;
            trackPaint.setStyle(Paint.Style.STROKE);
            trackPaint.setStrokeWidth(stroke);
            trackPaint.setColor(cBorder);

            arcPaint.setStyle(Paint.Style.STROKE);
            arcPaint.setStrokeWidth(stroke);
            arcPaint.setStrokeCap(Paint.Cap.ROUND);
            arcPaint.setColor(cInk);
        }

        void setProgress(float p, boolean isReady) {
            this.progress = Math.max(0f, Math.min(1f, p));
            this.ready = isReady;
            invalidate();
        }

        void setDone(boolean d) {
            this.done = d;
            invalidate();
        }

        void setSpinning(boolean spin) {
            if (this.spinning == spin) return;
            this.spinning = spin;
            if (spin) {
                if (spinAnim == null) {
                    spinAnim = ValueAnimator.ofFloat(0f, 360f);
                    spinAnim.setDuration(850L);
                    spinAnim.setRepeatCount(ValueAnimator.INFINITE);
                    spinAnim.setInterpolator(new LinearInterpolator());
                    spinAnim.addUpdateListener(new ValueAnimator.AnimatorUpdateListener() {
                        @Override
                        public void onAnimationUpdate(ValueAnimator animation) {
                            spinAngle = (float) animation.getAnimatedValue();
                            invalidate();
                        }
                    });
                }
                spinAnim.start();
            } else if (spinAnim != null) {
                spinAnim.cancel();
                spinAnim = null;
            }
            invalidate();
        }

        @Override
        protected void onDraw(Canvas canvas) {
            super.onDraw(canvas);
            float pad = trackPaint.getStrokeWidth() * 0.65f;
            oval.set(pad, pad, getWidth() - pad, getHeight() - pad);
            canvas.drawOval(oval, trackPaint);
            arcPaint.setColor((ready || spinning || done) ? cOk : cInk);
            if (done) {
                canvas.drawArc(oval, 0f, 360f, false, arcPaint);
                float w = getWidth();
                float h = getHeight();
                checkPath.reset();
                checkPath.moveTo(w * 0.33f, h * 0.52f);
                checkPath.lineTo(w * 0.46f, h * 0.65f);
                checkPath.lineTo(w * 0.69f, h * 0.38f);
                arcPaint.setStrokeJoin(Paint.Join.ROUND);
                canvas.drawPath(checkPath, arcPaint);
            } else if (spinning) {
                canvas.drawArc(oval, -90f + spinAngle, 250f, false, arcPaint);
            } else {
                float sweep = Math.max(8f, progress * 305f);
                canvas.drawArc(oval, -90f, sweep, false, arcPaint);
            }
        }
    }
}
