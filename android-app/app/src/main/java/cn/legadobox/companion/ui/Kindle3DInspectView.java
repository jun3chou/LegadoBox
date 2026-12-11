package cn.legadobox.companion.ui;

import android.animation.Animator;
import android.animation.AnimatorListenerAdapter;
import android.animation.ValueAnimator;
import android.content.Context;
import android.graphics.Bitmap;
import android.graphics.Canvas;
import android.graphics.Color;
import android.graphics.ColorMatrix;
import android.graphics.ColorMatrixColorFilter;
import android.graphics.LinearGradient;
import android.graphics.Matrix;
import android.graphics.Paint;
import android.graphics.Path;
import android.graphics.Rect;
import android.graphics.RectF;
import android.graphics.Shader;
import android.graphics.Typeface;
import android.view.MotionEvent;
import android.view.VelocityTracker;
import android.view.View;
import android.view.ViewConfiguration;
import android.view.animation.PathInterpolator;
import cn.legadobox.companion.ui.KindleShellPalette.ShellColor;

/**
 * Interactive 360-degree 3D Kindle hardware inspection view with momentum spin,
 * auto-return to initial pose, and trajectory-matched enter/exit transitions.
 */
public final class Kindle3DInspectView extends View {
    private static final int CHASSIS_SLICES = 14;
    private static final float MAX_PITCH_DEG = 75f;
    private static final float DRAG_DEG_PER_DP = 0.48f;
    private static final float FOLLOW_STIFFNESS = 9.5f;
    private static final float FLING_VEL_SCALE = 0.20f;
    private static final float FLING_DECAY = 4.2f;
    private static final float AUTO_SPIN_DEG_PER_SEC = -14f;
    private static final long AUTO_RETURN_DELAY_MS = 2200L;

    public interface DismissListener {
        void onBlankSpaceTap();
    }

    public interface ProgressListener {
        void onExpandProgress(float progress);
    }

    private final Matrix matrix3D = new Matrix();
    private final Paint paint = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final Paint bmpPaint = new Paint(Paint.ANTI_ALIAS_FLAG | Paint.FILTER_BITMAP_FLAG);
    private final Paint textPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final Paint backTextPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final ColorMatrixColorFilter einkFilter;

    private final RectF bodyRect = new RectF();
    private final RectF wellRect = new RectF();
    private final RectF screenRect = new RectF();
    private final RectF tmpRect = new RectF();
    private final RectF hitRect = new RectF();
    private final RectF srcAnchorRect = new RectF();
    private final Rect bmpSrcRect = new Rect();
    private final Path screenClipPath = new Path();
    private final Path smilePath = new Path();

    private String family = "";
    private String modelCode = "";
    private String modelName = "";
    private String shellColorId = "";
    private ShellColor shellColor = null;
    private boolean dark = false;
    private boolean online = true;
    private boolean hasBook = false;
    private Bitmap wallpaperBmp = null;

    // Derived model flags
    private boolean isOasis = false;
    private boolean isScribe = false;
    private boolean isVoyage = false;
    private boolean isColorsoft = false;
    private boolean isBasicRecessed = false;
    private boolean isFlushGlass = true;

    // 3D orientation & motion (turntable orbit: 360° yaw, clamped pitch)
    private float displayYaw = 0f;
    private float displayPitch = 0f;
    private float targetYaw = 0f;
    private float targetPitch = 0f;
    private float returnStartYaw = 0f;
    private float returnStartPitch = 0f;
    private final float[] rotMat = new float[9];
    private final float[] matValues = new float[9];
    private float velDegX = 0f;
    private float velDegY = 0f;
    private boolean flinging = false;
    private boolean autoSpinning = false;
    private float autoSpinBlend = 0f;
    private boolean motionLoopRunning = false;
    private long lastFrameNs = 0L;

    // Enter / exit trajectory state
    private float expandProgress = 1f;
    private boolean hasSourceAnchor = false;
    private ValueAnimator expandAnim = null;
    private ValueAnimator returnAnim = null;

    // Touch state
    private final int touchSlop;
    private VelocityTracker velocityTracker = null;
    private float downX = 0f;
    private float downY = 0f;
    private float lastTouchX = 0f;
    private float lastTouchY = 0f;
    private boolean downOnKindle = false;
    private boolean dragging = false;

    private DismissListener dismissListener = null;
    private ProgressListener progressListener = null;
    private final Runnable autoReturnTask = new Runnable() {
        @Override
        public void run() {
            startAutoReturnToRest();
        }
    };

    public Kindle3DInspectView(Context context) {
        super(context);
        touchSlop = ViewConfiguration.get(context).getScaledTouchSlop();
        ColorMatrix cm = new ColorMatrix();
        cm.setSaturation(0.12f);
        einkFilter = new ColorMatrixColorFilter(cm);

        textPaint.setTypeface(Typeface.create(Typeface.SANS_SERIF, Typeface.BOLD));
        textPaint.setTextAlign(Paint.Align.CENTER);
        textPaint.setLetterSpacing(0.18f);

        backTextPaint.setTypeface(Typeface.create(Typeface.SANS_SERIF, Typeface.NORMAL));
        backTextPaint.setTextAlign(Paint.Align.CENTER);
        backTextPaint.setLetterSpacing(0.06f);
    }

    public void setDismissListener(DismissListener listener) {
        this.dismissListener = listener;
    }

    public void setProgressListener(ProgressListener listener) {
        this.progressListener = listener;
    }

    public void configure(
            String modelFamily,
            String modelCode,
            String modelName,
            String shellColorId,
            boolean isDark,
            boolean isOnline,
            boolean hasRecentBook,
            Bitmap wallpaper
    ) {
        this.family = modelFamily != null ? modelFamily.trim().toLowerCase() : "";
        this.modelCode = modelCode != null ? modelCode.trim().toUpperCase() : "";
        this.modelName = modelName != null ? modelName.trim() : "";
        this.shellColorId = shellColorId != null ? shellColorId.trim() : "";
        String profileId = KindleShellPalette.resolveProfileId(this.family, this.modelCode, this.modelName);
        this.shellColor = KindleShellPalette.resolveColor(profileId, this.shellColorId);
        this.dark = isDark;
        this.online = isOnline;
        this.hasBook = hasRecentBook;
        this.wallpaperBmp = (wallpaper != null && !wallpaper.isRecycled()) ? wallpaper : null;

        isOasis = "oasis".equals(this.family) || this.modelCode.startsWith("KO");
        isScribe = "scribe".equals(this.family) || this.modelCode.startsWith("KS");
        isVoyage = "voyage".equals(this.family) || "KV".equals(this.modelCode);
        isColorsoft = "colorsoft".equals(this.family) || this.modelCode.startsWith("KC");
        boolean isBasic2026 = "basic2026".equals(this.family) || "KT7".equals(this.modelCode);
        isBasicRecessed = !isOasis && !isScribe && !isVoyage && !isColorsoft && !isBasic2026
                && ("basic".equals(this.family) || this.modelCode.startsWith("KT")
                || (!"paperwhite".equals(this.family) && !this.modelCode.startsWith("PW")
                && this.family.isEmpty() && this.modelCode.isEmpty()));
        isFlushGlass = !isBasicRecessed;
        invalidate();
    }

    public void setWallpaperBitmap(Bitmap bmp) {
        Bitmap next = (bmp != null && !bmp.isRecycled()) ? bmp : null;
        if (next == wallpaperBmp) return;
        wallpaperBmp = next;
        invalidate();
    }

    public void updateSourceAnchor(RectF anchorInView) {
        if (anchorInView != null && anchorInView.width() > 4f && anchorInView.height() > 4f) {
            srcAnchorRect.set(anchorInView);
            hasSourceAnchor = true;
        }
    }

    public void animateEnter(RectF anchorInView, final Runnable onFirstFrame) {
        cancelAllAnimations();
        displayYaw = 0f;
        displayPitch = 0f;
        targetYaw = 0f;
        targetPitch = 0f;
        if (anchorInView != null && anchorInView.width() > 4f && anchorInView.height() > 4f) {
            srcAnchorRect.set(anchorInView);
            hasSourceAnchor = true;
            expandProgress = 0f;
        } else {
            hasSourceAnchor = false;
            expandProgress = 0f;
        }
        if (progressListener != null) progressListener.onExpandProgress(expandProgress);
        invalidate();

        final boolean[] firstFrameFired = {false};
        expandAnim = ValueAnimator.ofFloat(0f, 1f);
        expandAnim.setDuration(380L);
        expandAnim.setInterpolator(new PathInterpolator(0.18f, 0.92f, 0.24f, 1f));
        expandAnim.addUpdateListener(new ValueAnimator.AnimatorUpdateListener() {
            @Override
            public void onAnimationUpdate(ValueAnimator animation) {
                if (!firstFrameFired[0]) {
                    firstFrameFired[0] = true;
                    if (onFirstFrame != null) onFirstFrame.run();
                }
                expandProgress = (float) animation.getAnimatedValue();
                if (progressListener != null) progressListener.onExpandProgress(expandProgress);
                invalidate();
            }
        });
        expandAnim.addListener(new AnimatorListenerAdapter() {
            @Override
            public void onAnimationEnd(Animator animation) {
                if (!firstFrameFired[0] && onFirstFrame != null) {
                    firstFrameFired[0] = true;
                    onFirstFrame.run();
                }
                expandProgress = 1f;
                if (progressListener != null) progressListener.onExpandProgress(1f);
                expandAnim = null;
                invalidate();
                startAutoSpin();
            }
        });
        expandAnim.start();
    }

    public void animateExit(final Runnable onEnd) {
        removeCallbacks(autoReturnTask);
        stopMotionLoop();
        if (returnAnim != null) {
            returnAnim.cancel();
            returnAnim = null;
        }
        if (expandAnim != null) {
            expandAnim.cancel();
            expandAnim = null;
        }

        final float startProgress = expandProgress;
        returnStartYaw = normalizeAngleDeg(displayYaw);
        returnStartPitch = displayPitch;

        expandAnim = ValueAnimator.ofFloat(0f, 1f);
        expandAnim.setDuration(300L);
        expandAnim.setInterpolator(new PathInterpolator(0.32f, 0.08f, 0.24f, 1f));
        expandAnim.addUpdateListener(new ValueAnimator.AnimatorUpdateListener() {
            @Override
            public void onAnimationUpdate(ValueAnimator animation) {
                float t = (float) animation.getAnimatedValue();
                expandProgress = startProgress * (1f - t);
                displayYaw = returnStartYaw * (1f - t);
                displayPitch = returnStartPitch * (1f - t);
                targetYaw = displayYaw;
                targetPitch = displayPitch;
                if (progressListener != null) progressListener.onExpandProgress(expandProgress);
                invalidate();
            }
        });
        expandAnim.addListener(new AnimatorListenerAdapter() {
            @Override
            public void onAnimationEnd(Animator animation) {
                expandProgress = 0f;
                displayYaw = 0f;
                displayPitch = 0f;
                targetYaw = 0f;
                targetPitch = 0f;
                if (progressListener != null) progressListener.onExpandProgress(0f);
                expandAnim = null;
                if (onEnd != null) onEnd.run();
            }
        });
        expandAnim.start();
    }

    public void cancelAllAnimations() {
        removeCallbacks(autoReturnTask);
        stopMotionLoop();
        if (returnAnim != null) {
            returnAnim.cancel();
            returnAnim = null;
        }
        if (expandAnim != null) {
            expandAnim.cancel();
            expandAnim = null;
        }
    }

    @Override
    protected void onDetachedFromWindow() {
        cancelAllAnimations();
        if (velocityTracker != null) {
            velocityTracker.recycle();
            velocityTracker = null;
        }
        super.onDetachedFromWindow();
    }

    private float dp(float v) {
        return v * getResources().getDisplayMetrics().density;
    }

    public static float normalizeAngleDeg(float deg) {
        float d = deg % 360f;
        if (d > 180f) d -= 360f;
        if (d <= -180f) d += 360f;
        return d;
    }

    public static float clampPitch(float pitchDeg) {
        return Math.max(-MAX_PITCH_DEG, Math.min(MAX_PITCH_DEG, pitchDeg));
    }

    public static void turntableToMatrix3(float yawDeg, float pitchDeg, float[] m) {
        double yawRad = Math.toRadians(yawDeg);
        double pitchRad = Math.toRadians(pitchDeg);
        float cy = (float) Math.cos(yawRad);
        float sy = (float) Math.sin(yawRad);
        float cp = (float) Math.cos(pitchRad);
        float sp = (float) Math.sin(pitchRad);

        m[0] = cy;
        m[1] = 0f;
        m[2] = -sy;

        m[3] = -sp * sy;
        m[4] = cp;
        m[5] = -sp * cy;

        m[6] = cp * sy;
        m[7] = sp;
        m[8] = cp * cy;
    }

    private void stopFling() {
        flinging = false;
        velDegX = 0f;
        velDegY = 0f;
    }

    private void stopMotionLoop() {
        stopFling();
        autoSpinning = false;
        autoSpinBlend = 0f;
        motionLoopRunning = false;
        lastFrameNs = 0L;
        removeCallbacks(motionTick);
    }

    private void ensureMotionLoop() {
        if (motionLoopRunning) return;
        motionLoopRunning = true;
        lastFrameNs = System.nanoTime();
        postOnAnimation(motionTick);
    }

    private void startAutoSpin() {
        if (dragging || flinging || returnAnim != null || expandAnim != null) return;
        autoSpinning = true;
        autoSpinBlend = 0f;
        ensureMotionLoop();
    }

    private void scheduleAutoReturn() {
        removeCallbacks(autoReturnTask);
        postDelayed(autoReturnTask, AUTO_RETURN_DELAY_MS);
    }

    private void startAutoReturnToRest() {
        if (dragging || flinging) return;
        returnStartYaw = normalizeAngleDeg(displayYaw);
        returnStartPitch = displayPitch;
        displayYaw = returnStartYaw;
        targetYaw = returnStartYaw;
        float maxAngle = Math.max(Math.abs(returnStartYaw), Math.abs(returnStartPitch));
        if (maxAngle < 0.6f) {
            displayYaw = 0f;
            displayPitch = 0f;
            targetYaw = 0f;
            targetPitch = 0f;
            invalidate();
            startAutoSpin();
            return;
        }
        if (returnAnim != null) {
            returnAnim.cancel();
        }
        long durationMs = Math.round(1050f + (Math.min(180f, maxAngle) / 180f) * 650f);
        returnAnim = ValueAnimator.ofFloat(0f, 1f);
        returnAnim.setDuration(durationMs);
        returnAnim.setInterpolator(new PathInterpolator(0.25f, 0.08f, 0.22f, 1.0f));
        returnAnim.addUpdateListener(new ValueAnimator.AnimatorUpdateListener() {
            @Override
            public void onAnimationUpdate(ValueAnimator animation) {
                float t = (float) animation.getAnimatedValue();
                displayYaw = returnStartYaw * (1f - t);
                displayPitch = returnStartPitch * (1f - t);
                targetYaw = displayYaw;
                targetPitch = displayPitch;
                invalidate();
            }
        });
        returnAnim.addListener(new AnimatorListenerAdapter() {
            @Override
            public void onAnimationEnd(Animator animation) {
                displayYaw = 0f;
                displayPitch = 0f;
                targetYaw = 0f;
                targetPitch = 0f;
                returnAnim = null;
                invalidate();
                startAutoSpin();
            }
        });
        returnAnim.start();
    }

    private final Runnable motionTick = new Runnable() {
        @Override
        public void run() {
            if (!motionLoopRunning) return;
            long now = System.nanoTime();
            float dt = lastFrameNs == 0L ? (1f / 60f) : Math.max(0.001f, Math.min(0.05f, (now - lastFrameNs) / 1_000_000_000f));
            lastFrameNs = now;

            if (autoSpinning && !dragging && !flinging) {
                autoSpinBlend = Math.min(1f, autoSpinBlend + dt * 1.8f);
                float step = AUTO_SPIN_DEG_PER_SEC * autoSpinBlend * dt;
                displayYaw += step;
                targetYaw = displayYaw;
                invalidate();
                postOnAnimation(this);
                return;
            }

            if (flinging) {
                targetYaw += velDegX * dt;
                float nextPitch = targetPitch + velDegY * dt;
                if (nextPitch > MAX_PITCH_DEG || nextPitch < -MAX_PITCH_DEG) {
                    targetPitch = clampPitch(nextPitch);
                    velDegY = 0f;
                } else {
                    targetPitch = nextPitch;
                }

                float decay = (float) Math.exp(-FLING_DECAY * dt);
                velDegX *= decay;
                velDegY *= decay;
                if (Math.hypot(velDegX, velDegY) < 4f) {
                    stopFling();
                }
            }

            float followAlpha = 1f - (float) Math.exp(-FOLLOW_STIFFNESS * dt);
            displayYaw += (targetYaw - displayYaw) * followAlpha;
            displayPitch += (targetPitch - displayPitch) * followAlpha;
            invalidate();

            if (dragging || flinging || Math.abs(targetYaw - displayYaw) > 0.08f || Math.abs(targetPitch - displayPitch) > 0.08f) {
                postOnAnimation(this);
            } else {
                displayYaw = targetYaw;
                displayPitch = targetPitch;
                motionLoopRunning = false;
                lastFrameNs = 0L;
                invalidate();
                scheduleAutoReturn();
            }
        }
    };

    @Override
    public boolean onTouchEvent(MotionEvent event) {
        if (expandProgress < 0.85f) {
            return true;
        }
        float density = Math.max(1f, getResources().getDisplayMetrics().density);
        switch (event.getActionMasked()) {
            case MotionEvent.ACTION_DOWN: {
                downX = event.getX();
                downY = event.getY();
                lastTouchX = downX;
                lastTouchY = downY;
                dragging = false;

                float pad = dp(22f);
                hitRect.set(
                        bodyRect.left - pad,
                        bodyRect.top - pad,
                        bodyRect.right + pad + (isScribe ? dp(10f) : 0f),
                        bodyRect.bottom + pad
                );
                downOnKindle = hitRect.contains(downX, downY);
                if (downOnKindle) {
                    removeCallbacks(autoReturnTask);
                    autoSpinning = false;
                    autoSpinBlend = 0f;
                    stopFling();
                    if (returnAnim != null) {
                        returnAnim.cancel();
                        returnAnim = null;
                    }
                    targetYaw = displayYaw;
                    targetPitch = displayPitch;
                    if (velocityTracker == null) {
                        velocityTracker = VelocityTracker.obtain();
                    } else {
                        velocityTracker.clear();
                    }
                    velocityTracker.addMovement(event);
                }
                return true;
            }
            case MotionEvent.ACTION_MOVE: {
                if (!downOnKindle) return true;
                float x = event.getX();
                float y = event.getY();
                if (!dragging) {
                    float dist = (float) Math.hypot(x - downX, y - downY);
                    if (dist >= touchSlop) {
                        dragging = true;
                    }
                }
                if (dragging) {
                    float dDegX = (x - lastTouchX) / density * DRAG_DEG_PER_DP;
                    float dDegY = (y - lastTouchY) / density * DRAG_DEG_PER_DP;
                    targetYaw += dDegX;
                    targetPitch = clampPitch(targetPitch + dDegY);
                    if (velocityTracker != null) {
                        velocityTracker.addMovement(event);
                    }
                    ensureMotionLoop();
                }
                lastTouchX = x;
                lastTouchY = y;
                return true;
            }
            case MotionEvent.ACTION_UP:
            case MotionEvent.ACTION_CANCEL: {
                if (!downOnKindle) {
                    if (event.getActionMasked() == MotionEvent.ACTION_UP && !dragging && dismissListener != null) {
                        dismissListener.onBlankSpaceTap();
                    }
                    return true;
                }
                if (dragging && event.getActionMasked() == MotionEvent.ACTION_UP && velocityTracker != null) {
                    velocityTracker.computeCurrentVelocity(1000, 3200f);
                    float vxDp = velocityTracker.getXVelocity() / density;
                    float vyDp = velocityTracker.getYVelocity() / density;
                    float candX = Math.max(-220f, Math.min(220f, vxDp * FLING_VEL_SCALE));
                    float candY = Math.max(-220f, Math.min(220f, vyDp * FLING_VEL_SCALE));
                    if (Math.hypot(candX, candY) > 18f) {
                        velDegX = candX;
                        velDegY = candY;
                        flinging = true;
                        ensureMotionLoop();
                    } else if (!motionLoopRunning) {
                        scheduleAutoReturn();
                    }
                } else if (!motionLoopRunning) {
                    scheduleAutoReturn();
                }
                if (velocityTracker != null) {
                    velocityTracker.recycle();
                    velocityTracker = null;
                }
                dragging = false;
                downOnKindle = false;
                return true;
            }
            default:
                return super.onTouchEvent(event);
        }
    }

    @Override
    protected void onDraw(Canvas canvas) {
        super.onDraw(canvas);
        float vw = getWidth();
        float vh = getHeight();
        if (vw <= 10f || vh <= 10f) return;

        // Aspect ratio matching real Kindle hardware silhouettes
        float aspect = isOasis ? 0.86f : (isScribe ? 0.77f : 0.72f);
        float maxW = Math.min(vw * 0.62f, dp(248f));
        float maxH = Math.min(vh * 0.52f, dp(340f));
        float targetW = maxW;
        float targetH = targetW / aspect;
        if (targetH > maxH) {
            targetH = maxH;
            targetW = targetH * aspect;
        }

        float dstCx = vw * 0.5f;
        float dstCy = vh * 0.49f;

        float curCx = dstCx;
        float curCy = dstCy;
        float curScale = 1f;
        if (hasSourceAnchor && expandProgress < 1f) {
            float srcCx = srcAnchorRect.centerX();
            float srcCy = srcAnchorRect.centerY();
            float srcScale = Math.max(0.18f, Math.min(srcAnchorRect.width() / targetW, srcAnchorRect.height() / targetH));
            curCx = srcCx + (dstCx - srcCx) * expandProgress;
            curCy = srcCy + (dstCy - srcCy) * expandProgress;
            curScale = srcScale + (1f - srcScale) * expandProgress;
        }

        float stylusExtra = isScribe ? dp(14f) : 0f;
        bodyRect.set(
                dstCx - targetW * 0.5f,
                dstCy - targetH * 0.5f,
                dstCx + targetW * 0.5f - stylusExtra * 0.4f,
                dstCy + targetH * 0.5f
        );

        turntableToMatrix3(displayYaw, displayPitch, rotMat);
        boolean frontVisible = rotMat[8] >= 0f;

        canvas.save();
        if (hasSourceAnchor && expandProgress < 1f) {
            canvas.translate(curCx - dstCx, curCy - dstCy);
            canvas.scale(curScale, curScale, dstCx, dstCy);
        }

        float bw = bodyRect.width();
        float bh = bodyRect.height();
        float bodyRadius = Math.min(bw, bh) * (isVoyage ? 0.11f : 0.145f);
        float halfDepth = dp(isOasis ? 5.2f : (isScribe ? 5.6f : 6.2f));

        ShellColor sc = shellColor != null
                ? shellColor
                : KindleShellPalette.resolveColor(
                        KindleShellPalette.resolveProfileId(family, modelCode, modelName), shellColorId);

        // Volumetric extrusion slices back-to-front
        for (int i = 0; i < CHASSIS_SLICES; i++) {
            float frac = (float) i / (CHASSIS_SLICES - 1); // 0..1 from far to near
            float z = frontVisible
                    ? (halfDepth - frac * 2f * halfDepth)
                    : (-halfDepth + frac * 2f * halfDepth);
            float pillowInset = dp(0.95f) * (1f - (float) Math.sin(Math.PI * frac));

            canvas.save();
            applyRotationTransform(canvas, dstCx, dstCy, z);
            drawChassisEdgeSlice(canvas, sc, bodyRadius, pillowInset, frac, rotMat[5], rotMat[2]);
            if (isScribe) {
                drawScribeStylusSlice(canvas, bodyRadius, frac);
            }
            canvas.restore();
        }

        // Bottom edge USB-C port & power button when tilted upward
        if (rotMat[7] < -0.14f) {
            canvas.save();
            applyRotationTransform(canvas, dstCx, dstCy, 0f);
            drawBottomEdgeHardware(canvas, bodyRadius, Math.min(1f, (-rotMat[7] - 0.14f) / 0.48f));
            canvas.restore();
        }

        // Visible primary face (front or un-mirrored back)
        canvas.save();
        if (frontVisible) {
            applyRotationTransform(canvas, dstCx, dstCy, -halfDepth);
            drawFrontFace(canvas, sc, bodyRadius, -rotMat[5], -rotMat[2]);
        } else {
            applyRotationTransform(canvas, dstCx, dstCy, halfDepth);
            canvas.scale(-1f, 1f, dstCx, dstCy);
            drawBackFace(canvas, sc, bodyRadius, -rotMat[5], -rotMat[2]);
        }
        canvas.restore();

        canvas.restore();
    }

    private void applyRotationTransform(Canvas canvas, float cx, float cy, float zOffset) {
        float invD = 1f / dp(900f);
        matValues[0] = rotMat[0];
        matValues[1] = rotMat[1];
        matValues[2] = rotMat[2] * zOffset;
        matValues[3] = rotMat[3];
        matValues[4] = rotMat[4];
        matValues[5] = rotMat[5] * zOffset;
        matValues[6] = rotMat[6] * invD;
        matValues[7] = rotMat[7] * invD;
        matValues[8] = 1f + rotMat[8] * zOffset * invD;
        matrix3D.setValues(matValues);
        matrix3D.preTranslate(-cx, -cy);
        matrix3D.postTranslate(cx, cy);
        canvas.concat(matrix3D);
    }

    private void drawChassisEdgeSlice(
            Canvas canvas,
            ShellColor sc,
            float bodyRadius,
            float inset,
            float frac,
            double sinRx,
            double sinRy
    ) {
        tmpRect.set(bodyRect.left + inset, bodyRect.top + inset, bodyRect.right - inset, bodyRect.bottom - inset);
        float r = Math.max(dp(3f), bodyRadius - inset);

        // Angle-reactive rim shading across depth slices
        int baseColor = lerpColor(sc.lo, sc.mid, 0.35f + 0.45f * frac);
        float rimGlow = (float) (0.14 * Math.abs(sinRy) + 0.08 * Math.abs(sinRx));
        int sliceColor = lerpColor(baseColor, Color.WHITE, Math.min(0.28f, rimGlow * (0.4f + 0.6f * frac)));

        paint.setShader(null);
        paint.setStyle(Paint.Style.FILL);
        paint.setColor(sliceColor);
        canvas.drawRoundRect(tmpRect, r, r, paint);

        paint.setStyle(Paint.Style.STROKE);
        paint.setStrokeWidth(dp(0.8f));
        paint.setColor(0x22000000);
        canvas.drawRoundRect(tmpRect, r, r, paint);
    }

    private void drawScribeStylusSlice(Canvas canvas, float bodyRadius, float frac) {
        float stX = bodyRect.right + dp(6.5f);
        float bh = bodyRect.height();
        paint.setShader(null);
        paint.setStyle(Paint.Style.FILL);
        int penBody = lerpColor(dark ? Color.parseColor("#374151") : Color.parseColor("#334155"), Color.WHITE, 0.14f * frac);
        paint.setColor(penBody);
        tmpRect.set(stX - dp(3.0f), bodyRect.top + bh * 0.13f, stX + dp(3.0f), bodyRect.bottom - bh * 0.12f);
        canvas.drawRoundRect(tmpRect, dp(3f), dp(3f), paint);

        paint.setColor(dark ? Color.parseColor("#9CA3AF") : Color.parseColor("#94A3B8"));
        tmpRect.set(stX - dp(1.9f), bodyRect.top + bh * 0.085f, stX + dp(1.9f), bodyRect.top + bh * 0.135f);
        canvas.drawRoundRect(tmpRect, dp(1.5f), dp(1.5f), paint);
    }

    private void drawBottomEdgeHardware(Canvas canvas, float bodyRadius, float visibility) {
        int alpha = Math.round(210 * visibility);
        float cx = bodyRect.centerX();
        float by = bodyRect.bottom - dp(1.5f);

        // USB-C recessed slot
        paint.setShader(null);
        paint.setStyle(Paint.Style.FILL);
        paint.setColor(Color.argb(alpha, 15, 18, 24));
        tmpRect.set(cx - dp(11f), by - dp(2.4f), cx + dp(11f), by + dp(1.4f));
        canvas.drawRoundRect(tmpRect, dp(1.8f), dp(1.8f), paint);

        // USB-C inner tongue
        paint.setColor(Color.argb(alpha, 95, 102, 114));
        tmpRect.set(cx - dp(6.5f), by - dp(1.0f), cx + dp(6.5f), by + dp(0.3f));
        canvas.drawRoundRect(tmpRect, dp(0.6f), dp(0.6f), paint);

        // Power button
        paint.setColor(Color.argb(alpha, 38, 42, 50));
        tmpRect.set(cx + dp(20f), by - dp(2.0f), cx + dp(32f), by + dp(1.2f));
        canvas.drawRoundRect(tmpRect, dp(1.2f), dp(1.2f), paint);

        // Subtle LED indicator
        paint.setColor(online ? Color.argb(alpha, 34, 197, 94) : Color.argb(alpha, 245, 158, 11));
        canvas.drawCircle(cx - dp(18f), by - dp(0.5f), dp(1.4f), paint);
    }

    private void drawFrontFace(Canvas canvas, ShellColor sc, float bodyRadius, float sinRx, float sinRy) {
        float bw = bodyRect.width();
        float bh = bodyRect.height();

        // Chassis gradient shifted slightly by viewing angle
        paint.setStyle(Paint.Style.FILL);
        paint.setColor(Color.WHITE);
        paint.setAlpha(255);
        paint.setShader(new LinearGradient(
                bodyRect.left + bw * 0.15f * sinRy,
                bodyRect.top + bh * 0.15f * sinRx,
                bodyRect.right,
                bodyRect.bottom,
                new int[]{sc.hi, sc.mid, sc.lo},
                new float[]{0f, 0.52f, 1f},
                Shader.TileMode.CLAMP));
        canvas.drawRoundRect(bodyRect, bodyRadius, bodyRadius, paint);
        paint.setShader(null);

        // Chamfer highlight rim
        paint.setStyle(Paint.Style.STROKE);
        paint.setStrokeWidth(dp(1.2f));
        paint.setColor(dark ? 0x3DFFFFFF : 0x38FFFFFF);
        canvas.drawRoundRect(bodyRect, bodyRadius, bodyRadius, paint);

        if (isScribe && sc.whiteMat) {
            paint.setStyle(Paint.Style.FILL);
            paint.setColor(Color.parseColor("#F3F2ED"));
            tmpRect.set(bodyRect.left + bw * 0.125f, bodyRect.top + dp(3.5f),
                    bodyRect.right - dp(3.5f), bodyRect.bottom - dp(3.5f));
            canvas.drawRoundRect(tmpRect, Math.max(4f, bodyRadius * 0.55f), Math.max(4f, bodyRadius * 0.55f), paint);
        }

        // Screen coordinates
        float scrLeft = bodyRect.left + bw * (isScribe ? 0.165f : (isOasis ? 0.085f : (isVoyage ? 0.13f : 0.105f)));
        float scrRight = bodyRect.right - bw * (isOasis ? 0.225f : (isVoyage ? 0.13f : 0.105f));
        float scrTop = bodyRect.top + bh * 0.088f;
        float scrBot = bodyRect.bottom - bh * 0.148f;

        if (isBasicRecessed) {
            float wellPad = dp(2.4f);
            wellRect.set(scrLeft - wellPad, scrTop - wellPad, scrRight + wellPad, scrBot + wellPad);
            paint.setStyle(Paint.Style.FILL);
            paint.setColor(sc.well);
            canvas.drawRoundRect(wellRect, dp(4.5f), dp(4.5f), paint);
            paint.setStyle(Paint.Style.STROKE);
            paint.setStrokeWidth(dp(0.9f));
            paint.setColor(0x28FFFFFF);
            canvas.drawRoundRect(wellRect, dp(4.5f), dp(4.5f), paint);
        }

        screenRect.set(scrLeft, scrTop, scrRight, scrBot);
        float scrRadius = dp(isFlushGlass ? 3.5f : 2.5f);
        float sw = screenRect.width();
        float sh = screenRect.height();

        // E-Ink Screen Surface
        screenClipPath.reset();
        screenClipPath.addRoundRect(screenRect, scrRadius, scrRadius, Path.Direction.CW);
        canvas.save();
        canvas.clipPath(screenClipPath);

        paint.setStyle(Paint.Style.FILL);
        paint.setColor(online
                ? (dark ? Color.parseColor("#E3DFD4") : Color.parseColor("#F5F2EA"))
                : (dark ? Color.parseColor("#A5A8AF") : Color.parseColor("#DFE1E5")));
        canvas.drawRect(screenRect, paint);

        if (wallpaperBmp != null && !wallpaperBmp.isRecycled()) {
            int bwPx = wallpaperBmp.getWidth();
            int bhPx = wallpaperBmp.getHeight();
            if (bwPx > 0 && bhPx > 0) {
                float targetRatio = sw / sh;
                float bmpRatio = (float) bwPx / bhPx;
                int sL = 0, sT = 0, sR = bwPx, sB = bhPx;
                if (bmpRatio > targetRatio) {
                    int keepW = Math.max(1, Math.round(bhPx * targetRatio));
                    sL = (bwPx - keepW) / 2;
                    sR = sL + keepW;
                } else if (bmpRatio < targetRatio) {
                    int keepH = Math.max(1, Math.round(bwPx / targetRatio));
                    sT = (bhPx - keepH) / 2;
                    sB = sT + keepH;
                }
                bmpSrcRect.set(sL, sT, sR, sB);
                bmpPaint.setColorFilter(isColorsoft ? null : einkFilter);
                bmpPaint.setAlpha(255);
                canvas.drawBitmap(wallpaperBmp, bmpSrcRect, screenRect, bmpPaint);
                bmpPaint.setColorFilter(null);
            }
        } else {
            float txLeft = screenRect.left + sw * 0.14f;
            float y = screenRect.top + sh * 0.15f;
            float lineH = Math.max(dp(2.5f), sh * 0.036f);
            float step = sh * 0.098f;
            if (hasBook && online) {
                paint.setColor(0x4A111827);
                tmpRect.set(txLeft, y, txLeft + sw * 0.42f, y + lineH * 1.15f);
                canvas.drawRoundRect(tmpRect, lineH, lineH, paint);
                y += step * 1.4f;
                paint.setColor(0x2F111827);
                float[] widths = {0.72f, 0.68f, 0.74f, 0.54f, 0.70f, 0.42f};
                for (float wFrac : widths) {
                    if (y + lineH > screenRect.bottom - sh * 0.12f) break;
                    tmpRect.set(txLeft, y, txLeft + sw * wFrac, y + lineH);
                    canvas.drawRoundRect(tmpRect, lineH, lineH, paint);
                    y += step;
                }
            } else {
                paint.setColor(0x26111827);
                float[] widths = {0.48f, 0.70f, 0.62f, 0.68f, 0.42f};
                for (float wFrac : widths) {
                    if (y + lineH > screenRect.bottom - sh * 0.14f) break;
                    tmpRect.set(txLeft, y, txLeft + sw * wFrac, y + lineH);
                    canvas.drawRoundRect(tmpRect, lineH, lineH, paint);
                    y += step;
                }
            }
        }

        if (isBasicRecessed) {
            paint.setStyle(Paint.Style.FILL);
            paint.setColor(Color.WHITE);
            paint.setAlpha(255);
            paint.setShader(new LinearGradient(
                    screenRect.left, screenRect.top, screenRect.left, screenRect.top + dp(6.5f),
                    0x4A000000, 0x00000000, Shader.TileMode.CLAMP));
            canvas.drawRect(screenRect.left, screenRect.top, screenRect.right, screenRect.top + dp(6.5f), paint);
            paint.setShader(new LinearGradient(
                    screenRect.left, screenRect.top, screenRect.left + dp(4.5f), screenRect.top,
                    0x2E000000, 0x00000000, Shader.TileMode.CLAMP));
            canvas.drawRect(screenRect.left, screenRect.top, screenRect.left + dp(4.5f), screenRect.bottom, paint);
            paint.setShader(null);
        } else {
            paint.setStyle(Paint.Style.STROKE);
            paint.setStrokeWidth(dp(1.3f));
            paint.setColor(0x1A000000);
            canvas.drawRect(screenRect, paint);
        }

        if (!online) {
            paint.setStyle(Paint.Style.FILL);
            paint.setColor(0x220F172A);
            canvas.drawRect(screenRect, paint);
        }
        canvas.restore();

        // Angle-reactive diagonal specular glare across flush glass
        if (isFlushGlass) {
            float glareShiftX = bw * 0.25f * sinRy;
            float glareShiftY = bh * 0.20f * sinRx;
            paint.setStyle(Paint.Style.FILL);
            paint.setColor(Color.WHITE);
            paint.setAlpha(255);
            paint.setShader(new LinearGradient(
                    bodyRect.left + glareShiftX,
                    bodyRect.top + glareShiftY,
                    bodyRect.left + bw * 0.78f + glareShiftX,
                    bodyRect.top + bh * 0.68f + glareShiftY,
                    new int[]{0x22FFFFFF, 0x0AFFFFFF, 0x00FFFFFF},
                    new float[]{0f, 0.45f, 1f},
                    Shader.TileMode.CLAMP));
            canvas.drawRoundRect(bodyRect, bodyRadius, bodyRadius, paint);
            paint.setShader(null);
        }

        // Model-specific front hardware details
        if (isOasis) {
            float btnX = bodyRect.right - bw * 0.118f;
            float btnW = Math.max(dp(4.5f), bw * 0.048f);
            float btnH = bh * 0.165f;
            float midY = bodyRect.centerY() - bh * 0.025f;
            float gap = dp(5f);
            int bHi = sc.btnHi != 0 ? sc.btnHi : Color.parseColor("#6E7480");
            int bLo = sc.btnLo != 0 ? sc.btnLo : Color.parseColor("#24272D");
            drawOasisButton(canvas, btnX, midY - btnH - gap, btnW, btnH, bHi, bLo);
            drawOasisButton(canvas, btnX, midY + gap, btnW, btnH, bHi, bLo);
        } else if (isVoyage) {
            float barH = bh * 0.13f;
            float barW = dp(2.0f);
            float midY = bodyRect.centerY();
            float leftX = bodyRect.left + bw * 0.055f;
            float rightX = bodyRect.right - bw * 0.055f;
            paint.setStyle(Paint.Style.FILL);
            paint.setColor(0x60FFFFFF);
            canvas.drawCircle(leftX, midY - barH * 0.5f - dp(4.5f), dp(1.7f), paint);
            canvas.drawCircle(rightX, midY - barH * 0.5f - dp(4.5f), dp(1.7f), paint);
            tmpRect.set(leftX - barW * 0.5f, midY - barH * 0.5f, leftX + barW * 0.5f, midY + barH * 0.5f);
            canvas.drawRoundRect(tmpRect, barW, barW, paint);
            tmpRect.set(rightX - barW * 0.5f, midY - barH * 0.5f, rightX + barW * 0.5f, midY + barH * 0.5f);
            canvas.drawRoundRect(tmpRect, barW, barW, paint);
        } else if (isScribe) {
            paint.setStyle(Paint.Style.STROKE);
            paint.setColor(0x28FFFFFF);
            paint.setStrokeWidth(dp(1.2f));
            float spX = bodyRect.left + bw * 0.11f;
            canvas.drawLine(spX, bodyRect.top + dp(5f), spX, bodyRect.bottom - dp(5f), paint);
        }

        // Chin "kindle" silkscreen wordmark
        float chinTop = isBasicRecessed ? wellRect.bottom : screenRect.bottom;
        float chinCenterY = (chinTop + bodyRect.bottom) * 0.5f;
        float chinCenterX = isOasis ? screenRect.centerX() : bodyRect.centerX();
        float textPx = Math.max(dp(7.5f), Math.min(dp(11.5f), bh * 0.045f));
        textPaint.setTextSize(textPx);
        textPaint.setColor(sc.chin);
        Paint.FontMetrics fm = textPaint.getFontMetrics();
        canvas.drawText("kindle", chinCenterX, chinCenterY - (fm.ascent + fm.descent) * 0.5f, textPaint);
    }

    private void drawOasisButton(Canvas canvas, float cx, float top, float btnW, float btnH, int hi, int lo) {
        tmpRect.set(cx - btnW * 0.5f, top, cx + btnW * 0.5f, top + btnH);
        paint.setStyle(Paint.Style.FILL);
        paint.setColor(Color.WHITE);
        paint.setAlpha(255);
        paint.setShader(new LinearGradient(tmpRect.left, tmpRect.top, tmpRect.right, tmpRect.bottom,
                hi, lo, Shader.TileMode.CLAMP));
        canvas.drawRoundRect(tmpRect, btnW * 0.5f, btnW * 0.5f, paint);
        paint.setShader(null);
        paint.setStyle(Paint.Style.STROKE);
        paint.setStrokeWidth(dp(0.8f));
        paint.setColor(0x30FFFFFF);
        canvas.drawRoundRect(tmpRect, btnW * 0.5f, btnW * 0.5f, paint);
    }

    private void drawBackFace(Canvas canvas, ShellColor sc, float bodyRadius, float sinRx, float sinRy) {
        float bw = bodyRect.width();
        float bh = bodyRect.height();

        // Matte / anodized rear shell gradient reactive to angle
        int bHi = lerpColor(sc.hi, Color.WHITE, 0.06f);
        int bLo = lerpColor(sc.lo, Color.BLACK, 0.14f);
        paint.setStyle(Paint.Style.FILL);
        paint.setColor(Color.WHITE);
        paint.setAlpha(255);
        paint.setShader(new LinearGradient(
                bodyRect.left + bw * 0.2f * sinRy,
                bodyRect.top - bh * 0.2f * sinRx,
                bodyRect.right,
                bodyRect.bottom,
                new int[]{bHi, sc.mid, bLo},
                new float[]{0f, 0.48f, 1f},
                Shader.TileMode.CLAMP));
        canvas.drawRoundRect(bodyRect, bodyRadius, bodyRadius, paint);
        paint.setShader(null);

        // Soft bevel rim
        paint.setStyle(Paint.Style.STROKE);
        paint.setStrokeWidth(dp(1.2f));
        paint.setColor(0x2AFFFFFF);
        canvas.drawRoundRect(bodyRect, bodyRadius, bodyRadius, paint);

        // Model-specific rear architecture
        if (isOasis) {
            // Iconic stepped ergonomic grip wedge on Oasis back
            float gripSplitX = bodyRect.left + bw * 0.38f;
            paint.setStyle(Paint.Style.FILL);
            paint.setColor(Color.WHITE);
            paint.setAlpha(255);
            paint.setShader(new LinearGradient(
                    bodyRect.left, bodyRect.centerY(), gripSplitX, bodyRect.centerY(),
                    new int[]{0x18FFFFFF, 0x06FFFFFF, 0x28000000},
                    new float[]{0f, 0.72f, 1f},
                    Shader.TileMode.CLAMP));
            tmpRect.set(bodyRect.left, bodyRect.top, gripSplitX, bodyRect.bottom);
            canvas.drawRoundRect(tmpRect, bodyRadius, bodyRadius, paint);
            paint.setShader(null);
            paint.setStyle(Paint.Style.STROKE);
            paint.setStrokeWidth(dp(1.1f));
            paint.setColor(0x28000000);
            canvas.drawLine(gripSplitX, bodyRect.top + dp(6f), gripSplitX, bodyRect.bottom - dp(6f), paint);
        } else if (isVoyage) {
            // Geometric origami angled back facets & rear power button
            paint.setStyle(Paint.Style.STROKE);
            paint.setStrokeWidth(dp(1.1f));
            paint.setColor(0x26FFFFFF);
            canvas.drawLine(bodyRect.left + dp(8f), bodyRect.top + bh * 0.26f,
                    bodyRect.right - dp(8f), bodyRect.top + bh * 0.20f, paint);
            canvas.drawLine(bodyRect.left + bw * 0.56f, bodyRect.top + bh * 0.21f,
                    bodyRect.right - dp(12f), bodyRect.bottom - dp(14f), paint);

            // Rear power button on upper-left back
            paint.setStyle(Paint.Style.FILL);
            paint.setColor(0x45000000);
            tmpRect.set(bodyRect.left + bw * 0.16f, bodyRect.top + bh * 0.10f,
                    bodyRect.left + bw * 0.26f, bodyRect.top + bh * 0.145f);
            canvas.drawRoundRect(tmpRect, dp(3f), dp(3f), paint);
        } else if (isScribe) {
            // Four corner soft silicone feet on Scribe back
            paint.setStyle(Paint.Style.FILL);
            paint.setColor(0x36000000);
            float rFoot = dp(3.5f);
            float insetX = dp(16f);
            float insetY = dp(16f);
            canvas.drawCircle(bodyRect.left + insetX, bodyRect.top + insetY, rFoot, paint);
            canvas.drawCircle(bodyRect.right - insetX, bodyRect.top + insetY, rFoot, paint);
            canvas.drawCircle(bodyRect.left + insetX, bodyRect.bottom - insetY, rFoot, paint);
            canvas.drawCircle(bodyRect.right - insetX, bodyRect.bottom - insetY, rFoot, paint);
        }

        // Debossed Amazon smile arrow in upper-center back
        float smileCx = bodyRect.centerX();
        float smileCy = bodyRect.top + bh * 0.38f;
        float smileW = bw * 0.24f;
        float smileH = bh * 0.036f;

        smilePath.reset();
        smilePath.moveTo(smileCx - smileW * 0.52f, smileCy - smileH * 0.2f);
        smilePath.quadTo(smileCx, smileCy + smileH * 1.35f, smileCx + smileW * 0.48f, smileCy - smileH * 0.15f);

        int etchColor = sc.chin;
        paint.setStyle(Paint.Style.STROKE);
        paint.setStrokeCap(Paint.Cap.ROUND);
        paint.setStrokeJoin(Paint.Join.ROUND);
        paint.setStrokeWidth(dp(2.6f));
        paint.setColor(etchColor);
        canvas.drawPath(smilePath, paint);

        // Arrowhead
        float ax = smileCx + smileW * 0.48f;
        float ay = smileCy - smileH * 0.15f;
        smilePath.reset();
        smilePath.moveTo(ax - dp(5.5f), ay - dp(1.5f));
        smilePath.lineTo(ax + dp(1.0f), ay - dp(0.2f));
        smilePath.lineTo(ax - dp(1.8f), ay + dp(5.5f));
        paint.setStrokeWidth(dp(2.2f));
        canvas.drawPath(smilePath, paint);

        // Subtle laser-etched model caption near lower back
        String backLabel = !modelName.isEmpty() ? modelName : (!modelCode.isEmpty() ? modelCode : "Kindle");
        backTextPaint.setTextSize(dp(8.5f));
        backTextPaint.setColor(etchColor);
        backTextPaint.setAlpha(155);
        canvas.drawText(backLabel, bodyRect.centerX(), bodyRect.bottom - bh * 0.11f, backTextPaint);
    }

    private static int lerpColor(int c0, int c1, float t) {
        float clamped = Math.max(0f, Math.min(1f, t));
        int a0 = Color.alpha(c0), r0 = Color.red(c0), g0 = Color.green(c0), b0 = Color.blue(c0);
        int a1 = Color.alpha(c1), r1 = Color.red(c1), g1 = Color.green(c1), b1 = Color.blue(c1);
        return Color.argb(
                Math.round(a0 + (a1 - a0) * clamped),
                Math.round(r0 + (r1 - r0) * clamped),
                Math.round(g0 + (g1 - g0) * clamped),
                Math.round(b0 + (b1 - b0) * clamped)
        );
    }
}
