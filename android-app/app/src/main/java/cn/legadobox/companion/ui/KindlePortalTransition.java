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
import android.graphics.Outline;
import android.graphics.Paint;
import android.graphics.RectF;
import android.view.View;
import android.view.ViewGroup;
import android.view.ViewOutlineProvider;
import android.view.animation.LinearInterpolator;
import android.view.animation.PathInterpolator;

public final class KindlePortalTransition {
    public static final class PortalFrame {
        public final float rectLeft;
        public final float rectTop;
        public final float rectRight;
        public final float rectBottom;
        public final float visualCornerRadius;
        public final float scale;
        public final float translationX;
        public final float translationY;
        public final float outlineLeft;
        public final float outlineTop;
        public final float outlineRight;
        public final float outlineBottom;
        public final float outlineRadius;

        public PortalFrame(
                float rectLeft,
                float rectTop,
                float rectRight,
                float rectBottom,
                float visualCornerRadius,
                float scale,
                float translationX,
                float translationY,
                float outlineLeft,
                float outlineTop,
                float outlineRight,
                float outlineBottom,
                float outlineRadius
        ) {
            this.rectLeft = rectLeft;
            this.rectTop = rectTop;
            this.rectRight = rectRight;
            this.rectBottom = rectBottom;
            this.visualCornerRadius = visualCornerRadius;
            this.scale = scale;
            this.translationX = translationX;
            this.translationY = translationY;
            this.outlineLeft = outlineLeft;
            this.outlineTop = outlineTop;
            this.outlineRight = outlineRight;
            this.outlineBottom = outlineBottom;
            this.outlineRadius = outlineRadius;
        }
    }

    public static PortalFrame computePortalFrame(
            float rootW,
            float rootH,
            float anchorL,
            float anchorT,
            float anchorR,
            float anchorB,
            float anchorCornerRadius,
            float easedOpenFraction
    ) {
        float safeRootW = Math.max(1f, rootW);
        float safeRootH = Math.max(1f, rootH);
        float f = clamp(easedOpenFraction, 0f, 1f);

        float rectL = lerp(anchorL, 0f, f);
        float rectT = lerp(anchorT, 0f, f);
        float rectR = lerp(anchorR, safeRootW, f);
        float rectB = lerp(anchorB, safeRootH, f);

        float cw = Math.max(2f, rectR - rectL);
        float ch = Math.max(2f, rectB - rectT);
        float cx = rectL + cw * 0.5f;
        float cy = rectT + ch * 0.5f;

        float visualRadius = lerp(Math.max(0f, anchorCornerRadius), 0f, f);
        float scale = clamp(Math.max(cw / safeRootW, ch / safeRootH), 0.05f, 1f);
        float tx = cx - safeRootW * 0.5f;
        float ty = cy - safeRootH * 0.5f;

        float localW = Math.min(safeRootW, cw / scale);
        float localH = Math.min(safeRootH, ch / scale);
        float halfLocalW = localW * 0.5f;
        float halfLocalH = localH * 0.5f;
        float halfRootW = safeRootW * 0.5f;
        float halfRootH = safeRootH * 0.5f;

        float oL = Math.max(0f, halfRootW - halfLocalW);
        float oT = Math.max(0f, halfRootH - halfLocalH);
        float oR = Math.min(safeRootW, halfRootW + halfLocalW);
        float oB = Math.min(safeRootH, halfRootH + halfLocalH);
        float oRadius = visualRadius / scale;

        return new PortalFrame(
                rectL, rectT, rectR, rectB, visualRadius,
                scale, tx, ty,
                oL, oT, oR, oB, oRadius
        );
    }

    public static float computeHubScale(float easedOpenFraction) {
        return 1.0f + 0.16f * clamp(easedOpenFraction, 0f, 1f);
    }

    public static float computeHubAlpha(float easedOpenFraction) {
        return clamp(1.0f - clamp(easedOpenFraction, 0f, 1f) * 1.25f, 0f, 1f);
    }

    public static void resolveAnchorScreenRect(View silhouetteView, View rootContainer, RectF out) {
        if (out == null) return;
        float rootW = rootContainer != null ? rootContainer.getWidth() : 0f;
        float rootH = rootContainer != null ? rootContainer.getHeight() : 0f;

        if (silhouetteView != null && silhouetteView.isAttachedToWindow()
                && silhouetteView.getWidth() > 0 && silhouetteView.getHeight() > 0
                && rootContainer != null && rootW > 0f && rootH > 0f) {
            int[] silLoc = new int[2];
            int[] rootLoc = new int[2];
            silhouetteView.getLocationInWindow(silLoc);
            rootContainer.getLocationInWindow(rootLoc);

            float visW = silhouetteView.getWidth() * silhouetteView.getScaleX();
            float visH = silhouetteView.getHeight() * silhouetteView.getScaleY();
            float left = (silLoc[0] - rootLoc[0]) + visW * 0.11f;
            float right = (silLoc[0] - rootLoc[0]) + visW * 0.89f;
            float top = (silLoc[1] - rootLoc[1]) + visH * 0.09f;
            float bottom = (silLoc[1] - rootLoc[1]) + visH * 0.85f;
            if (right - left > 4f && bottom - top > 4f) {
                out.set(left, top, right, bottom);
                return;
            }
        }

        float w = rootW > 0f ? rootW : 1080f;
        float h = rootH > 0f ? rootH : 2400f;
        out.set(w * 0.37f, h * 0.30f, w * 0.63f, h * 0.55f);
    }

    private enum Mode {
        IDLE,
        ENTER,
        EXIT
    }

    private final ViewGroup rootContainer;
    private final View hubView;
    private final View webContainer;
    private final PortalOverlayView overlayView;
    private final PortalOutlineProvider outlineProvider = new PortalOutlineProvider();

    private final PathInterpolator enterEase = new PathInterpolator(0.46f, 0.02f, 0.20f, 1.0f);
    private final PathInterpolator exitEase = new PathInterpolator(0.44f, 0.02f, 0.22f, 1.0f);
    private final PathInterpolator veilEase = new PathInterpolator(0.40f, 0.0f, 0.20f, 1.0f);
    private final LinearInterpolator linearInterpolator = new LinearInterpolator();

    private final float density;
    private int generation = 0;
    private Mode mode = Mode.IDLE;
    private boolean webReady = false;
    private boolean veilFadeStarted = false;
    private float currentEnterEased = 0f;
    private Runnable pendingContentLoad;

    private ValueAnimator mainAnim;
    private ValueAnimator veilAnim;
    private Runnable safetyFinishTask;

    public KindlePortalTransition(Context ctx, ViewGroup rootContainer, View hubView, View webContainer) {
        this.rootContainer = rootContainer;
        this.hubView = hubView;
        this.webContainer = webContainer;
        this.density = ctx.getResources().getDisplayMetrics().density;
        this.overlayView = new PortalOverlayView(ctx);
        this.overlayView.setVisibility(View.GONE);
        this.overlayView.setClickable(false);
        this.overlayView.setFocusable(false);
    }

    public View getOverlayView() {
        return overlayView;
    }

    public boolean isAnimating() {
        return mode != Mode.IDLE;
    }

    public void startEnter(
            final RectF anchorRect,
            final int accentColor,
            final boolean dark,
            final Bitmap previewWallpaper,
            final Runnable loadWhenHubHidden
    ) {
        cancelInternal(false);
        final int gen = ++generation;
        mode = Mode.ENTER;
        webReady = false;
        veilFadeStarted = false;
        currentEnterEased = 0f;
        pendingContentLoad = loadWhenHubHidden;

        final float rootW = Math.max(1f, rootContainer.getWidth());
        final float rootH = Math.max(1f, rootContainer.getHeight());
        final RectF safeAnchor = new RectF();
        if (anchorRect != null && anchorRect.width() > 4f && anchorRect.height() > 4f) {
            safeAnchor.set(anchorRect);
        } else {
            resolveAnchorScreenRect(null, rootContainer, safeAnchor);
        }
        final float anchorCorner = 6f * density;

        hubView.animate().cancel();
        hubView.setVisibility(View.VISIBLE);
        hubView.setLayerType(View.LAYER_TYPE_HARDWARE, null);
        hubView.setPivotX(clamp(safeAnchor.centerX(), 0f, rootW));
        hubView.setPivotY(clamp(safeAnchor.centerY(), 0f, rootH));

        webContainer.animate().cancel();
        webContainer.setVisibility(View.VISIBLE);
        // The opaque wallpaper already covers this area. Let Chromium load
        // while the card expands, avoiding a cold WebView draw under the clip.
        webContainer.setAlpha(0f);
        webContainer.setPivotX(rootW * 0.5f);
        webContainer.setPivotY(rootH * 0.5f);
        webContainer.setOutlineProvider(outlineProvider);
        webContainer.setClipToOutline(true);

        PortalFrame f0 = computePortalFrame(
                rootW, rootH,
                safeAnchor.left, safeAnchor.top, safeAnchor.right, safeAnchor.bottom,
                anchorCorner, 0f);
        applyWebPortalFrame(f0);

        overlayView.configure(Mode.ENTER, dark, accentColor, previewWallpaper);
        overlayView.updateFrame(
                f0.rectLeft, f0.rectTop, f0.rectRight, f0.rectBottom,
                f0.visualCornerRadius, 0f, 1f);
        overlayView.setVisibility(View.VISIBLE);
        overlayView.bringToFront();

        mainAnim = ValueAnimator.ofFloat(0f, 1f);
        mainAnim.setDuration(350L);
        mainAnim.setInterpolator(linearInterpolator);
        mainAnim.addUpdateListener(new ValueAnimator.AnimatorUpdateListener() {
            @Override
            public void onAnimationUpdate(ValueAnimator animation) {
                if (gen != generation) return;
                float linearT = (float) animation.getAnimatedValue();
                float easedT = enterEase.getInterpolation(linearT);
                currentEnterEased = easedT;

                PortalFrame frame = computePortalFrame(
                        rootW, rootH,
                        safeAnchor.left, safeAnchor.top, safeAnchor.right, safeAnchor.bottom,
                        anchorCorner, easedT);
                if (easedT >= 0.94f) {
                    applyWebPortalFrame(frame);
                    webContainer.setAlpha(1f);
                }

                float hubScale = computeHubScale(easedT);
                hubView.setScaleX(hubScale);
                hubView.setScaleY(hubScale);
                float hubAlpha = computeHubAlpha(easedT);
                hubView.setAlpha(hubAlpha);
                if (hubAlpha == 0f) startPendingContentLoad();

                overlayView.updateGeometry(
                        frame.rectLeft, frame.rectTop, frame.rectRight, frame.rectBottom,
                        frame.visualCornerRadius, easedT);

                if (easedT >= 0.96f && webReady && !veilFadeStarted) {
                    beginEnterVeilFade(gen);
                }
            }
        });
        mainAnim.addListener(new AnimatorListenerAdapter() {
            private boolean cancelled = false;

            @Override
            public void onAnimationCancel(Animator animation) {
                cancelled = true;
            }

            @Override
            public void onAnimationEnd(Animator animation) {
                if (cancelled || gen != generation) return;
                currentEnterEased = 1f;
                startPendingContentLoad();

                hubView.setVisibility(View.GONE);
                resetHubVisuals();
                resetWebPortalClipAndLayer();

                overlayView.updateGeometry(0f, 0f, rootW, rootH, 0f, 1f);

                if (webReady) {
                    if (veilFadeStarted && !veilAnim.isRunning()) {
                        finishEnterOverlay();
                    } else if (!veilFadeStarted) {
                        beginEnterVeilFade(gen);
                    }
                } else {
                    safetyFinishTask = new Runnable() {
                        @Override
                        public void run() {
                            if (gen != generation) return;
                            notifyWebReady();
                        }
                    };
                    overlayView.postDelayed(safetyFinishTask, 620L);
                }
            }
        });
        mainAnim.start();
    }

    public void notifyWebReady() {
        webReady = true;
        if (mode != Mode.ENTER) return;
        if (currentEnterEased >= 0.96f && !veilFadeStarted) {
            beginEnterVeilFade(generation);
        }
    }

    public void startExit(
            final RectF targetRect,
            final int accentColor,
            final boolean dark,
            final Bitmap previewWallpaper,
            final Runnable onExitComplete
    ) {
        cancelInternal(false);
        final int gen = ++generation;
        mode = Mode.EXIT;

        final float rootW = Math.max(1f, rootContainer.getWidth());
        final float rootH = Math.max(1f, rootContainer.getHeight());
        final RectF safeTarget = new RectF();
        if (targetRect != null && targetRect.width() > 4f && targetRect.height() > 4f) {
            safeTarget.set(targetRect);
        } else {
            resolveAnchorScreenRect(null, rootContainer, safeTarget);
        }
        final float anchorCorner = 6f * density;

        hubView.animate().cancel();
        hubView.setVisibility(View.VISIBLE);
        hubView.setLayerType(View.LAYER_TYPE_HARDWARE, null);
        hubView.setPivotX(clamp(safeTarget.centerX(), 0f, rootW));
        hubView.setPivotY(clamp(safeTarget.centerY(), 0f, rootH));
        hubView.setScaleX(computeHubScale(1f));
        hubView.setScaleY(computeHubScale(1f));
        hubView.setAlpha(0f);

        webContainer.animate().cancel();
        webContainer.setVisibility(View.VISIBLE);
        webContainer.setAlpha(1f);
        webContainer.setPivotX(rootW * 0.5f);
        webContainer.setPivotY(rootH * 0.5f);
        webContainer.setOutlineProvider(outlineProvider);
        webContainer.setClipToOutline(true);

        PortalFrame fStart = computePortalFrame(
                rootW, rootH,
                safeTarget.left, safeTarget.top, safeTarget.right, safeTarget.bottom,
                anchorCorner, 1f);
        applyWebPortalFrame(fStart);

        overlayView.configure(Mode.EXIT, dark, accentColor, previewWallpaper);
        overlayView.updateFrame(0f, 0f, rootW, rootH, 0f, 1f, 0f);
        overlayView.setVisibility(View.VISIBLE);
        overlayView.bringToFront();

        mainAnim = ValueAnimator.ofFloat(0f, 1f);
        mainAnim.setDuration(280L);
        mainAnim.setInterpolator(linearInterpolator);
        mainAnim.addUpdateListener(new ValueAnimator.AnimatorUpdateListener() {
            @Override
            public void onAnimationUpdate(ValueAnimator animation) {
                if (gen != generation) return;
                float linearP = (float) animation.getAnimatedValue();
                float easedP = exitEase.getInterpolation(linearP);
                float openFraction = 1f - easedP;

                PortalFrame frame = computePortalFrame(
                        rootW, rootH,
                        safeTarget.left, safeTarget.top, safeTarget.right, safeTarget.bottom,
                        anchorCorner, openFraction);
                applyWebPortalFrame(frame);

                float hubScale = computeHubScale(openFraction);
                hubView.setScaleX(hubScale);
                hubView.setScaleY(hubScale);
                hubView.setAlpha(computeHubAlpha(openFraction));

                float settleVeil = clamp((easedP - 0.48f) / 0.52f, 0f, 1f) * 0.90f;
                overlayView.updateFrame(
                        frame.rectLeft, frame.rectTop, frame.rectRight, frame.rectBottom,
                        frame.visualCornerRadius, openFraction, settleVeil);
            }
        });
        mainAnim.addListener(new AnimatorListenerAdapter() {
            private boolean cancelled = false;

            @Override
            public void onAnimationCancel(Animator animation) {
                cancelled = true;
            }

            @Override
            public void onAnimationEnd(Animator animation) {
                if (cancelled || gen != generation) return;
                mode = Mode.IDLE;
                webContainer.setVisibility(View.GONE);
                resetWebPortalClipAndLayer();
                resetHubVisuals();
                overlayView.setVisibility(View.GONE);
                if (onExitComplete != null) {
                    onExitComplete.run();
                }
            }
        });
        mainAnim.start();
    }

    public void cancel() {
        cancelInternal(true);
    }

    private void cancelInternal(boolean resetViews) {
        generation++;
        mode = Mode.IDLE;
        webReady = false;
        veilFadeStarted = false;
        pendingContentLoad = null;

        if (safetyFinishTask != null) {
            overlayView.removeCallbacks(safetyFinishTask);
            safetyFinishTask = null;
        }
        if (mainAnim != null) {
            mainAnim.cancel();
            mainAnim = null;
        }
        if (veilAnim != null) {
            veilAnim.cancel();
            veilAnim = null;
        }
        if (resetViews) {
            resetHubVisuals();
            resetWebPortalClipAndLayer();
            overlayView.setVisibility(View.GONE);
        }
    }

    private void beginEnterVeilFade(final int gen) {
        if (veilFadeStarted) return;
        veilFadeStarted = true;
        if (safetyFinishTask != null) {
            overlayView.removeCallbacks(safetyFinishTask);
            safetyFinishTask = null;
        }
        if (veilAnim != null) {
            veilAnim.cancel();
        }
        final float startAlpha = overlayView.getVeilAlpha();
        veilAnim = ValueAnimator.ofFloat(startAlpha, 0f);
        veilAnim.setDuration(120L);
        veilAnim.setInterpolator(veilEase);
        veilAnim.addUpdateListener(new ValueAnimator.AnimatorUpdateListener() {
            @Override
            public void onAnimationUpdate(ValueAnimator animation) {
                if (gen != generation) return;
                overlayView.setVeilAlpha((float) animation.getAnimatedValue());
            }
        });
        veilAnim.addListener(new AnimatorListenerAdapter() {
            private boolean cancelled = false;

            @Override
            public void onAnimationCancel(Animator animation) {
                cancelled = true;
            }

            @Override
            public void onAnimationEnd(Animator animation) {
                if (cancelled || gen != generation) return;
                if (mainAnim == null || !mainAnim.isRunning()) {
                    finishEnterOverlay();
                }
            }
        });
        veilAnim.start();
    }

    private void finishEnterOverlay() {
        mode = Mode.IDLE;
        overlayView.setVisibility(View.GONE);
    }

    private void startPendingContentLoad() {
        Runnable load = pendingContentLoad;
        pendingContentLoad = null;
        if (load != null) load.run();
    }

    private void applyWebPortalFrame(PortalFrame f) {
        webContainer.setScaleX(f.scale);
        webContainer.setScaleY(f.scale);
        webContainer.setTranslationX(f.translationX);
        webContainer.setTranslationY(f.translationY);
        outlineProvider.setBounds(
                Math.round(f.outlineLeft),
                Math.round(f.outlineTop),
                Math.max(Math.round(f.outlineLeft) + 1, Math.round(f.outlineRight)),
                Math.max(Math.round(f.outlineTop) + 1, Math.round(f.outlineBottom)),
                f.outlineRadius);
        webContainer.invalidateOutline();
    }

    private void resetWebPortalClipAndLayer() {
        webContainer.setClipToOutline(false);
        webContainer.setOutlineProvider(ViewOutlineProvider.BACKGROUND);
        webContainer.setScaleX(1f);
        webContainer.setScaleY(1f);
        webContainer.setTranslationX(0f);
        webContainer.setTranslationY(0f);
        webContainer.setAlpha(1f);
        webContainer.setLayerType(View.LAYER_TYPE_NONE, null);
    }

    private void resetHubVisuals() {
        hubView.setScaleX(1f);
        hubView.setScaleY(1f);
        hubView.setAlpha(1f);
        hubView.setLayerType(View.LAYER_TYPE_NONE, null);
    }

    private static float lerp(float a, float b, float t) {
        return a + (b - a) * t;
    }

    private static float clamp(float v, float min, float max) {
        return Math.max(min, Math.min(max, v));
    }

    private static final class PortalOutlineProvider extends ViewOutlineProvider {
        private int l = 0, t = 0, r = 1, b = 1;
        private float radius = 0f;

        void setBounds(int l, int t, int r, int b, float radius) {
            this.l = l;
            this.t = t;
            this.r = r;
            this.b = b;
            this.radius = Math.max(0f, radius);
        }

        @Override
        public void getOutline(View view, Outline outline) {
            outline.setRoundRect(l, t, r, b, radius);
        }
    }

    private static final class PortalOverlayView extends View {
        private final Paint fillPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
        private final Paint borderPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
        private final Paint bmpPaint = new Paint(Paint.ANTI_ALIAS_FLAG | Paint.FILTER_BITMAP_FLAG);
        private final RectF portalRect = new RectF();
        private android.graphics.BitmapShader wallpaperShader;
        private final android.graphics.Matrix wallpaperMatrix = new android.graphics.Matrix();

        private Mode mode = Mode.IDLE;
        private boolean dark = false;
        private int accentColor = Color.parseColor("#96B186");
        private Bitmap previewWallpaper = null;
        private float cornerRadius = 0f;
        private float openFraction = 0f;
        private float veilAlpha = 1f;

        PortalOverlayView(Context ctx) {
            super(ctx);
            ColorMatrix cm = new ColorMatrix();
            cm.setSaturation(0.18f);
            bmpPaint.setColorFilter(new ColorMatrixColorFilter(cm));
            fillPaint.setStyle(Paint.Style.FILL);
            borderPaint.setStyle(Paint.Style.STROKE);
            borderPaint.setStrokeWidth(dpF(ctx, 1.5f));
        }

        void configure(Mode mode, boolean dark, int accentColor, Bitmap previewWallpaper) {
            this.mode = mode;
            this.dark = dark;
            this.accentColor = accentColor;
            this.previewWallpaper = (previewWallpaper != null && !previewWallpaper.isRecycled()) ? previewWallpaper : null;
            wallpaperShader = this.previewWallpaper == null ? null : new android.graphics.BitmapShader(
                    this.previewWallpaper, android.graphics.Shader.TileMode.CLAMP, android.graphics.Shader.TileMode.CLAMP);
            bmpPaint.setShader(wallpaperShader);
        }

        void updateFrame(
                float l,
                float t,
                float r,
                float b,
                float radius,
                float openFraction,
                float veilAlpha
        ) {
            this.portalRect.set(l, t, r, b);
            this.cornerRadius = Math.max(0f, radius);
            this.openFraction = openFraction;
            this.veilAlpha = clamp(veilAlpha, 0f, 1f);
            invalidate();
        }

        void updateGeometry(
                float l,
                float t,
                float r,
                float b,
                float radius,
                float openFraction
        ) {
            this.portalRect.set(l, t, r, b);
            this.cornerRadius = Math.max(0f, radius);
            this.openFraction = openFraction;
            invalidate();
        }

        void setVeilAlpha(float a) {
            this.veilAlpha = clamp(a, 0f, 1f);
            invalidate();
        }

        float getVeilAlpha() {
            return veilAlpha;
        }

        @Override
        protected void onDraw(Canvas canvas) {
            super.onDraw(canvas);
            if (mode == Mode.IDLE || portalRect.width() <= 2f || portalRect.height() <= 2f) return;

            int baseVeilColor = dark ? Color.parseColor("#0B0C0E") : Color.parseColor("#FFFFFF");
            int einkColor = dark ? Color.parseColor("#181B21") : Color.parseColor("#F5F2EA");

            if (veilAlpha > 0.005f) {
                float einkBlend = mode == Mode.ENTER
                        ? clamp(1f - openFraction * 1.15f, 0f, 1f)
                        : clamp((1f - openFraction - 0.35f) / 0.65f, 0f, 1f);
                int rCol = Math.round(lerp(Color.red(baseVeilColor), Color.red(einkColor), einkBlend));
                int gCol = Math.round(lerp(Color.green(baseVeilColor), Color.green(einkColor), einkBlend));
                int bCol = Math.round(lerp(Color.blue(baseVeilColor), Color.blue(einkColor), einkBlend));
                fillPaint.setShader(null);
                fillPaint.setColor(Color.argb(Math.round(255f * veilAlpha), rCol, gCol, bCol));
                canvas.drawRoundRect(portalRect, cornerRadius, cornerRadius, fillPaint);

                // Optional subtle Kindle wallpaper cross-fade near docked end
                if (previewWallpaper != null && !previewWallpaper.isRecycled()) {
                    float wpFactor = mode == Mode.ENTER
                            ? clamp(1f - openFraction * 1.85f, 0f, 1f)
                            : clamp((1f - openFraction - 0.45f) / 0.55f, 0f, 1f);
                    int wpAlpha = Math.round(215f * wpFactor * veilAlpha);
                    if (wpAlpha > 4) {
                        drawCroppedWallpaper(canvas, previewWallpaper, portalRect, wpAlpha);
                    }
                }
            }

            float borderCurve = (float) Math.sin(clamp(openFraction, 0f, 1f) * Math.PI);
            float borderVis = mode == Mode.ENTER
                    ? clamp(borderCurve * 1.15f + (1f - openFraction) * 0.45f, 0f, 1f)
                    : clamp(borderCurve * 1.15f + (1f - openFraction) * 0.55f, 0f, 1f)
                            * clamp(openFraction / 0.16f, 0f, 1f);
            int borderAlpha = Math.round(160f * borderVis);
            if (borderAlpha > 4) {
                borderPaint.setColor(Color.argb(borderAlpha, Color.red(accentColor), Color.green(accentColor), Color.blue(accentColor)));
                canvas.drawRoundRect(portalRect, cornerRadius, cornerRadius, borderPaint);
            }
        }

        private void drawCroppedWallpaper(Canvas canvas, Bitmap bmp, RectF dst, int alpha) {
            int bw = bmp.getWidth();
            int bh = bmp.getHeight();
            if (bw <= 0 || bh <= 0) return;
            float scale = Math.max(dst.width() / bw, dst.height() / bh);
            wallpaperMatrix.setScale(scale, scale);
            wallpaperMatrix.postTranslate(dst.centerX() - bw * scale / 2, dst.centerY() - bh * scale / 2);
            wallpaperShader.setLocalMatrix(wallpaperMatrix);
            bmpPaint.setAlpha(alpha);
            canvas.drawRoundRect(dst, cornerRadius, cornerRadius, bmpPaint);
        }

        private static float dpF(Context ctx, float v) {
            return v * ctx.getResources().getDisplayMetrics().density;
        }
    }
}
