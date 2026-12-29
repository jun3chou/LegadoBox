package cn.legadobox.companion.ui;

import android.animation.ObjectAnimator;
import android.animation.ValueAnimator;
import android.content.Context;
import android.graphics.Bitmap;
import android.graphics.Canvas;
import android.graphics.Color;
import android.graphics.ColorMatrix;
import android.graphics.ColorMatrixColorFilter;
import android.graphics.LinearGradient;
import android.graphics.Paint;
import android.graphics.Path;
import android.graphics.Rect;
import android.graphics.RectF;
import android.graphics.Shader;
import android.graphics.Typeface;
import android.view.View;
import android.view.animation.DecelerateInterpolator;
import android.view.animation.LinearInterpolator;
import cn.legadobox.companion.model.DeviceModels.HubLightState;
import cn.legadobox.companion.ui.KindleShellPalette.ShellColor;

public final class KindleShowcaseViews {
    private KindleShowcaseViews() {}

    private static float dp(Context ctx, float v) {
        return v * ctx.getResources().getDisplayMetrics().density;
    }

    public static final class KindleSilhouetteView extends View {
        private final Paint paint = new Paint(Paint.ANTI_ALIAS_FLAG);
        private final Paint bmpPaint = new Paint(Paint.ANTI_ALIAS_FLAG | Paint.FILTER_BITMAP_FLAG);
        private final Paint textPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
        private final RectF shadowRect = new RectF();
        private final RectF bodyRect = new RectF();
        private final RectF wellRect = new RectF();
        private final RectF screenRect = new RectF();
        private final RectF tmpRect = new RectF();
        private final Rect bmpSrcRect = new Rect();
        private final Path screenClipPath = new Path();
        private final ColorMatrixColorFilter einkFilter;

        private String family = "";
        private String modelCode = "";
        private String modelName = "";
        private String shellColorId = "";
        private ShellColor shellColor = null;
        private boolean dark = false;
        private boolean online = true;
        private boolean hasBook = false;
        private Bitmap wallpaperBmp = null;
        private float wallpaperAlpha = 1f;
        private ValueAnimator fadeAnim;
        private ScreenOverlayDrawer screenOverlayDrawer = null;

        public interface ScreenOverlayDrawer {
            void drawScreenOverlay(Canvas canvas, RectF screenRect, float screenRadius);
        }

        public KindleSilhouetteView(Context context) {
            super(context);
            ColorMatrix cm = new ColorMatrix();
            cm.setSaturation(0.12f);
            einkFilter = new ColorMatrixColorFilter(cm);
            textPaint.setTypeface(Typeface.create("sans-serif-medium", Typeface.NORMAL));
            textPaint.setTextAlign(Paint.Align.CENTER);
            textPaint.setLetterSpacing(0.05f);
            textPaint.setTextScaleX(0.96f);
        }

        public void configure(String modelFamily, boolean isDark, boolean isOnline, boolean hasRecentBook) {
            configure(modelFamily, "", "", "", isDark, isOnline, hasRecentBook, null);
        }

        public void configure(
                String modelFamily,
                String modelCode,
                boolean isDark,
                boolean isOnline,
                boolean hasRecentBook,
                Bitmap wallpaper
        ) {
            configure(modelFamily, modelCode, "", "", isDark, isOnline, hasRecentBook, wallpaper);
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
            if (fadeAnim != null) {
                fadeAnim.cancel();
                fadeAnim = null;
            }
            this.wallpaperBmp = (wallpaper != null && !wallpaper.isRecycled()) ? wallpaper : null;
            this.wallpaperAlpha = 1f;
            setAlpha(isOnline ? 1f : 0.88f);
            invalidate();
        }

        public void setScreenOverlayDrawer(ScreenOverlayDrawer drawer) {
            this.screenOverlayDrawer = drawer;
            invalidate();
        }

        public void setWallpaperBitmap(Bitmap bmp, boolean animate) {
            Bitmap next = (bmp != null && !bmp.isRecycled()) ? bmp : null;
            if (next == wallpaperBmp) return;
            if (fadeAnim != null) {
                fadeAnim.cancel();
                fadeAnim = null;
            }
            wallpaperBmp = next;
            if (next != null && animate) {
                wallpaperAlpha = 0f;
                fadeAnim = ValueAnimator.ofFloat(0f, 1f);
                fadeAnim.setDuration(220L);
                fadeAnim.setInterpolator(new DecelerateInterpolator(1.8f));
                fadeAnim.addUpdateListener(new ValueAnimator.AnimatorUpdateListener() {
                    @Override
                    public void onAnimationUpdate(ValueAnimator animation) {
                        wallpaperAlpha = (float) animation.getAnimatedValue();
                        invalidate();
                    }
                });
                fadeAnim.start();
            } else {
                wallpaperAlpha = 1f;
                invalidate();
            }
        }

        @Override
        protected void onDetachedFromWindow() {
            if (fadeAnim != null) {
                fadeAnim.cancel();
                fadeAnim = null;
            }
            super.onDetachedFromWindow();
        }

        public boolean computeBodyRectInView(RectF out) {
            if (out == null) return false;
            float w = getWidth();
            float h = getHeight();
            if (w <= 6f || h <= 6f) return false;
            Context ctx = getContext();
            Kindle3DInspectView.HardwareSpec spec = Kindle3DInspectView.resolveHardwareSpec(
                    family, modelCode, modelName, shellColorId);
            boolean isScribe = "scribe".equals(family) || modelCode.startsWith("KS");
            float padH = dp(ctx, 2.2f);
            float padTop = dp(ctx, 1.5f);
            float padBot = dp(ctx, 3.0f);
            float rightExtra = isScribe ? dp(ctx, 6.5f) : 0f;
            float availW = Math.max(dp(ctx, 10f), w - padH * 2f - rightExtra);
            float availH = Math.max(dp(ctx, 10f), h - padTop - padBot);
            float drawW = availW;
            float drawH = drawW / spec.aspect;
            if (drawH > availH) {
                drawH = availH;
                drawW = drawH * spec.aspect;
            }
            float cx = padH + availW * 0.5f;
            float cy = padTop + availH * 0.5f;
            out.set(cx - drawW * 0.5f, cy - drawH * 0.5f, cx + drawW * 0.5f, cy + drawH * 0.5f);
            return true;
        }

        public static boolean resolveBodyAnchorInRoot(View anchorView, View rootContainer, RectF out) {
            if (out == null || anchorView == null || rootContainer == null) return false;
            if (!anchorView.isAttachedToWindow() || anchorView.getWidth() <= 0 || anchorView.getHeight() <= 0
                    || rootContainer.getWidth() <= 0 || rootContainer.getHeight() <= 0) {
                return false;
            }
            int[] silLoc = new int[2];
            int[] rootLoc = new int[2];
            anchorView.getLocationInWindow(silLoc);
            rootContainer.getLocationInWindow(rootLoc);
            float dx = silLoc[0] - rootLoc[0];
            float dy = silLoc[1] - rootLoc[1];
            float sx = anchorView.getScaleX();
            float sy = anchorView.getScaleY();
            if (anchorView instanceof KindleSilhouetteView) {
                RectF localBody = new RectF();
                if (((KindleSilhouetteView) anchorView).computeBodyRectInView(localBody)) {
                    out.set(
                            dx + localBody.left * sx,
                            dy + localBody.top * sy,
                            dx + localBody.right * sx,
                            dy + localBody.bottom * sy
                    );
                    return true;
                }
            }
            out.set(
                    dx,
                    dy,
                    dx + anchorView.getWidth() * sx,
                    dy + anchorView.getHeight() * sy
            );
            return true;
        }

        @Override
        protected void onDraw(Canvas canvas) {
            super.onDraw(canvas);
            if (!computeBodyRectInView(bodyRect)) return;

            Context ctx = getContext();
            Kindle3DInspectView.HardwareSpec spec = Kindle3DInspectView.resolveHardwareSpec(
                    family, modelCode, modelName, shellColorId);
            boolean isOasis = "oasis".equals(family) || modelCode.startsWith("KO");
            boolean isScribe = "scribe".equals(family) || modelCode.startsWith("KS");
            boolean isVoyage = "voyage".equals(family) || "KV".equals(modelCode);
            boolean isColorsoft = "colorsoft".equals(family) || modelCode.startsWith("KC");
            boolean isBasicRecessed = spec.recessedScreen;
            boolean isFlushGlass = !isBasicRecessed;
            float bw = bodyRect.width();
            float bh = bodyRect.height();
            float bodyRadius = Math.min(bw, bh) * spec.cornerRadiusRatio;

            // 1. Soft hardware contact shadow layers (HW-accelerated)
            paint.setShader(null);
            paint.setStyle(Paint.Style.FILL);
            paint.setColor(dark ? 0x38000000 : 0x160F172A);
            shadowRect.set(bodyRect.left + dp(ctx, 0.5f), bodyRect.top + dp(ctx, 2.2f),
                    bodyRect.right + dp(ctx, 0.5f), bodyRect.bottom + dp(ctx, 2.8f));
            canvas.drawRoundRect(shadowRect, bodyRadius, bodyRadius, paint);

            paint.setColor(dark ? 0x26000000 : 0x120F172A);
            shadowRect.set(bodyRect.left - dp(ctx, 0.5f), bodyRect.top + dp(ctx, 1.2f),
                    bodyRect.right + dp(ctx, 0.5f), bodyRect.bottom + dp(ctx, 1.8f));
            canvas.drawRoundRect(shadowRect, bodyRadius, bodyRadius, paint);

            // 2. Multi-stop official hardware chassis colorway gradient
            ShellColor sc = shellColor != null
                    ? shellColor
                    : KindleShellPalette.resolveColor(
                            KindleShellPalette.resolveProfileId(family, modelCode, modelName), shellColorId);
            int cHi = sc.hi;
            int cMid = sc.mid;
            int cLo = sc.lo;
            paint.setStyle(Paint.Style.FILL);
            paint.setColor(Color.WHITE);
            paint.setAlpha(255);
            paint.setShader(new LinearGradient(
                    bodyRect.left, bodyRect.top, bodyRect.right, bodyRect.bottom,
                    new int[]{cHi, cMid, cLo},
                    new float[]{0f, 0.52f, 1f},
                    Shader.TileMode.CLAMP));
            canvas.drawRoundRect(bodyRect, bodyRadius, bodyRadius, paint);
            paint.setShader(null);

            // Chamfer highlight rim
            paint.setStyle(Paint.Style.STROKE);
            paint.setStrokeWidth(dp(ctx, 0.9f));
            paint.setColor(dark ? 0x33FFFFFF : 0x2CFFFFFF);
            canvas.drawRoundRect(bodyRect, bodyRadius, bodyRadius, paint);

            // Inner subtle rim
            tmpRect.set(bodyRect.left + dp(ctx, 1f), bodyRect.top + dp(ctx, 1f),
                    bodyRect.right - dp(ctx, 1f), bodyRect.bottom - dp(ctx, 1f));
            paint.setColor(0x16000000);
            canvas.drawRoundRect(tmpRect, Math.max(2f, bodyRadius - dp(ctx, 1f)), Math.max(2f, bodyRadius - dp(ctx, 1f)), paint);

            if (spec.blackFrontGlass) {
                float glassInset = dp(ctx, 1.2f);
                tmpRect.set(
                        bodyRect.left + glassInset,
                        bodyRect.top + glassInset,
                        bodyRect.right - glassInset,
                        bodyRect.bottom - glassInset
                );
                float glassR = Math.max(dp(ctx, 2.5f), bodyRadius - glassInset * 0.85f);
                paint.setStyle(Paint.Style.FILL);
                paint.setColor(Color.parseColor("#14161B"));
                canvas.drawRoundRect(tmpRect, glassR, glassR, paint);
            }

            if (spec.raisedFrontSurround) {
                paint.setStyle(Paint.Style.STROKE);
                paint.setStrokeWidth(dp(ctx, 0.8f));
                paint.setColor(0x3EFFFFFF);
                canvas.drawRoundRect(bodyRect, bodyRadius, bodyRadius, paint);

                float lipW = dp(ctx, 1.5f);
                tmpRect.set(
                        bodyRect.left + lipW,
                        bodyRect.top + lipW,
                        bodyRect.right - lipW,
                        bodyRect.bottom - lipW
                );
                float innerR = Math.max(dp(ctx, 2.5f), bodyRadius - lipW * 0.85f);
                paint.setColor(0x2E000000);
                canvas.drawRoundRect(tmpRect, innerR, innerR, paint);
            }

            if (isScribe && sc.whiteMat) {
                paint.setStyle(Paint.Style.FILL);
                paint.setColor(Color.parseColor("#F3F2ED"));
                float matLeft = spec.hasScribeSpineLine ? (bodyRect.left + bw * 0.125f) : (bodyRect.left + dp(ctx, 1.8f));
                tmpRect.set(matLeft, bodyRect.top + dp(ctx, 1.8f),
                        bodyRect.right - dp(ctx, 1.8f), bodyRect.bottom - dp(ctx, 1.8f));
                canvas.drawRoundRect(tmpRect, Math.max(2f, bodyRadius * 0.62f), Math.max(2f, bodyRadius * 0.62f), paint);
            }

            // 3. Screen frame coordinates
            float scrLeft = bodyRect.left + bw * spec.bezelLeft;
            float scrRight = bodyRect.right - bw * spec.bezelRight;
            float scrTop = bodyRect.top + bh * spec.bezelTop;
            float scrBot = bodyRect.bottom - bh * spec.bezelBottom;

            if (isBasicRecessed) {
                float wellPad = dp(ctx, 1.4f);
                wellRect.set(scrLeft - wellPad, scrTop - wellPad, scrRight + wellPad, scrBot + wellPad);
                paint.setStyle(Paint.Style.FILL);
                paint.setColor(sc.well);
                canvas.drawRoundRect(wellRect, dp(ctx, 2.0f), dp(ctx, 2.0f), paint);
                paint.setStyle(Paint.Style.STROKE);
                paint.setStrokeWidth(dp(ctx, 0.7f));
                paint.setColor(0x20FFFFFF);
                canvas.drawRoundRect(wellRect, dp(ctx, 2.0f), dp(ctx, 2.0f), paint);
            }

            screenRect.set(scrLeft, scrTop, scrRight, scrBot);
            float scrRadius = dp(ctx, isFlushGlass ? 2.2f : 1.1f);
            float sw = screenRect.width();
            float sh = screenRect.height();

            // 4. E-Ink Screen surface (clipped)
            screenClipPath.reset();
            screenClipPath.addRoundRect(screenRect, scrRadius, scrRadius, Path.Direction.CW);
            canvas.save();
            canvas.clipPath(screenClipPath);

            boolean hasWallpaper = wallpaperBmp != null && !wallpaperBmp.isRecycled();
            boolean showPaperSurface = hasWallpaper || screenOverlayDrawer != null;
            if (showPaperSurface) {
                // Warm E-Ink paper background
                paint.setStyle(Paint.Style.FILL);
                paint.setColor(online
                        ? (dark ? Color.parseColor("#E3DFD4") : Color.parseColor("#F5F2EA"))
                        : (dark ? Color.parseColor("#A5A8AF") : Color.parseColor("#DFE1E5")));
                canvas.drawRect(screenRect, paint);

                if (hasWallpaper) {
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
                        bmpPaint.setAlpha(Math.round(255f * wallpaperAlpha));
                        canvas.drawBitmap(wallpaperBmp, bmpSrcRect, screenRect, bmpPaint);
                        bmpPaint.setColorFilter(null);
                        bmpPaint.setAlpha(255);
                    }
                } else {
                    screenOverlayDrawer.drawScreenOverlay(canvas, screenRect, scrRadius);
                }
            } else {
                paint.setStyle(Paint.Style.FILL);
                paint.setColor(Color.WHITE);
                paint.setAlpha(255);
                int[] einkIdle = dark
                        ? new int[]{Color.parseColor("#C0BDB4"), Color.parseColor("#B5B2A9"), Color.parseColor("#ABA89F")}
                        : new int[]{Color.parseColor("#DCDAD2"), Color.parseColor("#D2D0C7"), Color.parseColor("#C8C6BC")};
                paint.setShader(new LinearGradient(
                        screenRect.left, screenRect.top, screenRect.right, screenRect.bottom,
                        einkIdle,
                        new float[]{0f, 0.52f, 1f},
                        Shader.TileMode.CLAMP));
                canvas.drawRect(screenRect, paint);
                paint.setShader(null);
            }

            // Physical E-Ink inner well shadow & matte vignette
            if (isBasicRecessed) {
                paint.setStyle(Paint.Style.FILL);
                paint.setColor(Color.WHITE);
                paint.setAlpha(255);
                paint.setShader(new LinearGradient(
                        screenRect.left, screenRect.top, screenRect.left, screenRect.top + dp(ctx, 4.5f),
                        0x45000000, 0x00000000, Shader.TileMode.CLAMP));
                canvas.drawRect(screenRect.left, screenRect.top, screenRect.right, screenRect.top + dp(ctx, 4.5f), paint);
                paint.setColor(Color.WHITE);
                paint.setAlpha(255);
                paint.setShader(new LinearGradient(
                        screenRect.left, screenRect.top, screenRect.left + dp(ctx, 3.2f), screenRect.top,
                        0x2A000000, 0x00000000, Shader.TileMode.CLAMP));
                canvas.drawRect(screenRect.left, screenRect.top, screenRect.left + dp(ctx, 3.2f), screenRect.bottom, paint);
                paint.setShader(null);
            } else {
                paint.setStyle(Paint.Style.STROKE);
                paint.setStrokeWidth(dp(ctx, showPaperSurface ? 1.2f : 0.9f));
                paint.setColor(showPaperSurface ? 0x16000000 : 0x22000000);
                canvas.drawRect(screenRect, paint);
            }

            // Subtle offline sleep dim veil
            if (showPaperSurface && !online) {
                paint.setStyle(Paint.Style.FILL);
                paint.setColor(0x260F172A);
                canvas.drawRect(screenRect, paint);
            }

            canvas.restore();

            // 5. Family hardware signatures & flush glass sheen
            if (isFlushGlass) {
                paint.setStyle(Paint.Style.FILL);
                paint.setColor(Color.WHITE);
                paint.setAlpha(255);
                paint.setShader(new LinearGradient(
                        bodyRect.left, bodyRect.top, bodyRect.left + bw * 0.65f, bodyRect.top + bh * 0.55f,
                        0x1CFFFFFF, 0x00FFFFFF, Shader.TileMode.CLAMP));
                tmpRect.set(bodyRect.left + dp(ctx, 1.5f), bodyRect.top + dp(ctx, 1.5f),
                        bodyRect.left + bw * 0.65f, bodyRect.top + bh * 0.55f);
                canvas.drawRoundRect(tmpRect, bodyRadius, bodyRadius, paint);
                paint.setShader(null);
            }

            if (isOasis) {
                float btnX = bodyRect.right - bw * 0.092f;
                float btnW = Math.max(dp(ctx, 1.8f), bw * 0.028f);
                float btnH = bh * 0.105f;
                float midY = bodyRect.centerY();
                float gap = bh * 0.036f;
                int bHi = Color.parseColor("#32353D");
                int bLo = Color.parseColor("#16181D");
                drawOasisButton(canvas, ctx, btnX, midY - btnH - gap, btnX, midY - gap, btnW, btnH, bHi, bLo);
                drawOasisButton(canvas, ctx, btnX, midY + gap, btnX, midY + btnH + gap, btnW, btnH, bHi, bLo);
            } else if (isVoyage) {
                float barH = bh * 0.13f;
                float barW = dp(ctx, 1.3f);
                float midY = bodyRect.centerY();
                float leftX = bodyRect.left + bw * 0.055f;
                float rightX = bodyRect.right - bw * 0.055f;
                paint.setStyle(Paint.Style.FILL);
                paint.setColor(0x58FFFFFF);
                canvas.drawCircle(leftX, midY - barH * 0.5f - dp(ctx, 2.8f), dp(ctx, 1.1f), paint);
                canvas.drawCircle(rightX, midY - barH * 0.5f - dp(ctx, 2.8f), dp(ctx, 1.1f), paint);
                tmpRect.set(leftX - barW * 0.5f, midY - barH * 0.5f, leftX + barW * 0.5f, midY + barH * 0.5f);
                canvas.drawRoundRect(tmpRect, barW, barW, paint);
                tmpRect.set(rightX - barW * 0.5f, midY - barH * 0.5f, rightX + barW * 0.5f, midY + barH * 0.5f);
                canvas.drawRoundRect(tmpRect, barW, barW, paint);
            } else if (isScribe) {
                if (spec.hasScribeSpineLine) {
                    paint.setStyle(Paint.Style.STROKE);
                    paint.setColor(0x28FFFFFF);
                    paint.setStrokeWidth(dp(ctx, 0.9f));
                    float spX = bodyRect.left + bw * 0.102f;
                    canvas.drawLine(spX, bodyRect.top + dp(ctx, 3.5f), spX, bodyRect.bottom - dp(ctx, 3.5f), paint);
                }
                float stX = bodyRect.right + dp(ctx, 3.6f);
                paint.setStyle(Paint.Style.FILL);
                paint.setColor(dark ? Color.parseColor("#6B7280") : Color.parseColor("#475569"));
                tmpRect.set(stX - dp(ctx, 1.6f), bodyRect.top + bh * 0.13f,
                        stX + dp(ctx, 1.6f), bodyRect.bottom - bh * 0.12f);
                canvas.drawRoundRect(tmpRect, dp(ctx, 1.8f), dp(ctx, 1.8f), paint);
                paint.setColor(dark ? Color.parseColor("#9CA3AF") : Color.parseColor("#94A3B8"));
                tmpRect.set(stX - dp(ctx, 1.0f), bodyRect.top + bh * 0.085f,
                        stX + dp(ctx, 1.0f), bodyRect.top + bh * 0.135f);
                canvas.drawRoundRect(tmpRect, dp(ctx, 1f), dp(ctx, 1f), paint);
            }

            // 6. Chin "kindle" silkscreen wordmark
            if (spec.hasFrontKindleLogo) {
                float chinTop = isBasicRecessed ? wellRect.bottom : screenRect.bottom;
                float chinCenterY = (chinTop + bodyRect.bottom) * 0.5f;
                float chinCenterX = bodyRect.centerX();
                int chinColor = spec.blackFrontGlass ? 0x7CE5E7EB : sc.chin;
                if (bw >= dp(ctx, 38f)) {
                    float textPx = Math.max(dp(ctx, 4.0f), Math.min(dp(ctx, 5.8f), bh * 0.045f));
                    textPaint.setTextSize(textPx);
                    textPaint.setColor(chinColor);
                    Paint.FontMetrics fm = textPaint.getFontMetrics();
                    float baseline = chinCenterY - (fm.ascent + fm.descent) * 0.5f;
                    canvas.drawText("kindle", chinCenterX, baseline, textPaint);
                } else {
                    paint.setStyle(Paint.Style.FILL);
                    paint.setColor(chinColor);
                    float chinW = bw * 0.16f;
                    tmpRect.set(chinCenterX - chinW * 0.5f, chinCenterY - dp(ctx, 0.9f),
                            chinCenterX + chinW * 0.5f, chinCenterY + dp(ctx, 0.9f));
                    canvas.drawRoundRect(tmpRect, dp(ctx, 1f), dp(ctx, 1f), paint);
                }
            }
        }

        private void drawOasisButton(
                Canvas canvas,
                Context ctx,
                float cx1,
                float top,
                float cx2,
                float bot,
                float w,
                float h,
                int btnHi,
                int btnLo
        ) {
            tmpRect.set(cx1 - w * 0.5f, top, cx2 + w * 0.5f, bot);
            paint.setStyle(Paint.Style.FILL);
            paint.setColor(Color.WHITE);
            paint.setAlpha(255);
            paint.setShader(new LinearGradient(
                    tmpRect.left, tmpRect.top, tmpRect.right, tmpRect.top,
                    btnHi, btnLo, Shader.TileMode.CLAMP));
            canvas.drawRoundRect(tmpRect, w, w, paint);
            paint.setShader(null);
            paint.setStyle(Paint.Style.STROKE);
            paint.setStrokeWidth(dp(ctx, 0.6f));
            paint.setColor(0x44FFFFFF);
            canvas.drawRoundRect(tmpRect, w, w, paint);
        }
    }

    public static final class MenuIconView extends View {
        public enum Kind {
            SLIDERS, BELL, INFO, RENAME, PALETTE, STAR, BOOK, LOCK, POWER, TRASH
        }

        private final Paint paint = new Paint(Paint.ANTI_ALIAS_FLAG);
        private final Path path = new Path();
        private final RectF rect = new RectF();
        private Kind kind = Kind.RENAME;
        private int strokeColor = Color.BLACK;

        public MenuIconView(Context context) {
            super(context);
            paint.setStyle(Paint.Style.STROKE);
            paint.setStrokeCap(Paint.Cap.ROUND);
            paint.setStrokeJoin(Paint.Join.ROUND);
        }

        public void configure(Kind kind, int color) {
            this.kind = kind != null ? kind : Kind.RENAME;
            this.strokeColor = color;
            invalidate();
        }

        @Override
        protected void onDraw(Canvas canvas) {
            super.onDraw(canvas);
            float w = getWidth();
            float h = getHeight();
            if (w <= 4f || h <= 4f) return;
            Context ctx = getContext();
            float sw = dp(ctx, 1.65f);
            paint.setStyle(Paint.Style.STROKE);
            paint.setStrokeWidth(sw);
            paint.setColor(strokeColor);

            float s = Math.min(w, h);
            float ox = (w - s) * 0.5f;
            float oy = (h - s) * 0.5f;
            float u = s / 24f;
            path.reset();

            switch (kind) {
                case SLIDERS:
                    for (int row = 0; row < 2; row++) {
                        float y = oy + (row == 0 ? 7f : 17f) * u;
                        float x = ox + (row == 0 ? 15.5f : 8.5f) * u;
                        float radius = 2.6f * u;
                        canvas.drawLine(ox + 2f * u, y, x - radius, y, paint);
                        canvas.drawCircle(x, y, radius, paint);
                        canvas.drawLine(x + radius, y, ox + 22f * u, y, paint);
                    }
                    break;
                case BELL:
                    path.moveTo(ox + 18f * u, oy + 8.5f * u);
                    path.cubicTo(ox + 18f * u, oy + 5.2f * u, ox + 15.3f * u, oy + 2.8f * u, ox + 12f * u, oy + 2.8f * u);
                    path.cubicTo(ox + 8.7f * u, oy + 2.8f * u, ox + 6f * u, oy + 5.2f * u, ox + 6f * u, oy + 8.5f * u);
                    path.cubicTo(ox + 6f * u, oy + 14.5f * u, ox + 3.5f * u, oy + 16.5f * u, ox + 3.5f * u, oy + 16.5f * u);
                    path.lineTo(ox + 20.5f * u, oy + 16.5f * u);
                    path.cubicTo(ox + 20.5f * u, oy + 16.5f * u, ox + 18f * u, oy + 14.5f * u, ox + 18f * u, oy + 8.5f * u);
                    canvas.drawPath(path, paint);
                    rect.set(ox + 9.8f * u, oy + 17.5f * u, ox + 14.2f * u, oy + 21.1f * u);
                    canvas.drawArc(rect, 0f, 180f, false, paint);
                    break;
                case INFO:
                    canvas.drawCircle(ox + 12f * u, oy + 12f * u, 9f * u, paint);
                    canvas.drawLine(ox + 12f * u, oy + 11f * u, ox + 12f * u, oy + 16.5f * u, paint);
                    canvas.drawPoint(ox + 12f * u, oy + 7.5f * u, paint);
                    break;
                case RENAME:
                    path.moveTo(ox + 12f * u, oy + 20f * u);
                    path.lineTo(ox + 21f * u, oy + 20f * u);
                    path.moveTo(ox + 16.5f * u, oy + 3.5f * u);
                    path.lineTo(ox + 20.5f * u, oy + 7.5f * u);
                    path.lineTo(ox + 7.5f * u, oy + 20.5f * u);
                    path.lineTo(ox + 3.5f * u, oy + 20.5f * u);
                    path.lineTo(ox + 3.5f * u, oy + 16.5f * u);
                    path.close();
                    canvas.drawPath(path, paint);
                    break;
                case PALETTE:
                    path.moveTo(ox + 12f * u, oy + 2.8f * u);
                    path.cubicTo(ox + 6.9f * u, oy + 2.8f * u, ox + 2.8f * u, oy + 6.9f * u, ox + 2.8f * u, oy + 12f * u);
                    path.cubicTo(ox + 2.8f * u, oy + 17.1f * u, ox + 6.9f * u, oy + 21.2f * u, ox + 12f * u, oy + 21.2f * u);
                    path.cubicTo(ox + 13.4f * u, oy + 21.2f * u, ox + 14.3f * u, oy + 20.1f * u, ox + 14.3f * u, oy + 18.8f * u);
                    path.cubicTo(ox + 14.3f * u, oy + 18.0f * u, ox + 14.0f * u, oy + 17.4f * u, ox + 13.7f * u, oy + 16.9f * u);
                    path.cubicTo(ox + 13.4f * u, oy + 16.4f * u, ox + 13.7f * u, oy + 15.5f * u, ox + 14.6f * u, oy + 15.4f * u);
                    path.lineTo(ox + 17.2f * u, oy + 15.4f * u);
                    path.cubicTo(ox + 19.6f * u, oy + 15.4f * u, ox + 21.2f * u, oy + 13.8f * u, ox + 21.2f * u, oy + 11.4f * u);
                    path.cubicTo(ox + 21.2f * u, oy + 6.4f * u, ox + 17.1f * u, oy + 2.8f * u, ox + 12f * u, oy + 2.8f * u);
                    path.close();
                    canvas.drawPath(path, paint);
                    paint.setStyle(Paint.Style.FILL);
                    canvas.drawCircle(ox + 7.2f * u, oy + 11.6f * u, 1.35f * u, paint);
                    canvas.drawCircle(ox + 9.4f * u, oy + 7.3f * u, 1.35f * u, paint);
                    canvas.drawCircle(ox + 14.4f * u, oy + 7.1f * u, 1.35f * u, paint);
                    canvas.drawCircle(ox + 17.3f * u, oy + 10.6f * u, 1.35f * u, paint);
                    paint.setStyle(Paint.Style.STROKE);
                    break;
                case STAR:
                    path.moveTo(ox + 12f * u, oy + 3f * u);
                    path.lineTo(ox + 14.9f * u, oy + 8.8f * u);
                    path.lineTo(ox + 21.3f * u, oy + 9.7f * u);
                    path.lineTo(ox + 16.6f * u, oy + 14.2f * u);
                    path.lineTo(ox + 17.7f * u, oy + 20.6f * u);
                    path.lineTo(ox + 12f * u, oy + 17.6f * u);
                    path.lineTo(ox + 6.3f * u, oy + 20.6f * u);
                    path.lineTo(ox + 7.4f * u, oy + 14.2f * u);
                    path.lineTo(ox + 2.7f * u, oy + 9.7f * u);
                    path.lineTo(ox + 9.1f * u, oy + 8.8f * u);
                    path.close();
                    canvas.drawPath(path, paint);
                    break;
                case BOOK:
                    path.moveTo(ox + 4f * u, oy + 19.5f * u);
                    path.quadTo(ox + 4f * u, oy + 17f * u, ox + 6.5f * u, oy + 17f * u);
                    path.lineTo(ox + 20f * u, oy + 17f * u);
                    canvas.drawPath(path, paint);
                    path.reset();
                    path.moveTo(ox + 6.5f * u, oy + 3f * u);
                    path.lineTo(ox + 20f * u, oy + 3f * u);
                    path.lineTo(ox + 20f * u, oy + 21f * u);
                    path.lineTo(ox + 6.5f * u, oy + 21f * u);
                    path.quadTo(ox + 4f * u, oy + 21f * u, ox + 4f * u, oy + 18.5f * u);
                    path.lineTo(ox + 4f * u, oy + 5.5f * u);
                    path.quadTo(ox + 4f * u, oy + 3f * u, ox + 6.5f * u, oy + 3f * u);
                    canvas.drawPath(path, paint);
                    break;
                case LOCK:
                    rect.set(ox + 4.5f * u, oy + 11f * u, ox + 19.5f * u, oy + 20.5f * u);
                    canvas.drawRoundRect(rect, 2.2f * u, 2.2f * u, paint);
                    rect.set(ox + 7.5f * u, oy + 4.2f * u, ox + 16.5f * u, oy + 14f * u);
                    canvas.drawArc(rect, 180f, 180f, false, paint);
                    canvas.drawLine(ox + 7.5f * u, oy + 9.1f * u, ox + 7.5f * u, oy + 11f * u, paint);
                    canvas.drawLine(ox + 16.5f * u, oy + 9.1f * u, ox + 16.5f * u, oy + 11f * u, paint);
                    break;
                case POWER:
                    rect.set(ox + 4.2f * u, oy + 4.8f * u, ox + 19.8f * u, oy + 20.4f * u);
                    canvas.drawArc(rect, -52f, 284f, false, paint);
                    canvas.drawLine(ox + 12f * u, oy + 3.2f * u, ox + 12f * u, oy + 12f * u, paint);
                    break;
                case TRASH:
                    canvas.drawLine(ox + 4f * u, oy + 6.5f * u, ox + 20f * u, oy + 6.5f * u, paint);
                    canvas.drawLine(ox + 9f * u, oy + 3.8f * u, ox + 15f * u, oy + 3.8f * u, paint);
                    path.moveTo(ox + 6.5f * u, oy + 6.5f * u);
                    path.lineTo(ox + 7.4f * u, oy + 19.8f * u);
                    path.lineTo(ox + 16.6f * u, oy + 19.8f * u);
                    path.lineTo(ox + 17.5f * u, oy + 6.5f * u);
                    canvas.drawPath(path, paint);
                    canvas.drawLine(ox + 10.3f * u, oy + 10.2f * u, ox + 10.3f * u, oy + 16.2f * u, paint);
                    canvas.drawLine(ox + 13.7f * u, oy + 10.2f * u, ox + 13.7f * u, oy + 16.2f * u, paint);
                    break;
            }
        }
    }

    public static final class MoreDotsIconView extends View {
        private final Paint paint = new Paint(Paint.ANTI_ALIAS_FLAG);
        private int iconColor = Color.BLACK;

        public MoreDotsIconView(Context context) {
            super(context);
            paint.setStyle(Paint.Style.FILL);
        }

        public void setIconColor(int color) {
            this.iconColor = color;
            invalidate();
        }

        @Override
        protected void onDraw(Canvas canvas) {
            super.onDraw(canvas);
            float w = getWidth();
            float h = getHeight();
            if (w <= 4f || h <= 4f) return;
            Context ctx = getContext();
            float cx = w * 0.5f;
            float cy = h * 0.5f;
            float r = dp(ctx, 2.0f);
            float step = dp(ctx, 5.5f);
            paint.setColor(iconColor);
            canvas.drawCircle(cx - step, cy, r, paint);
            canvas.drawCircle(cx, cy, r, paint);
            canvas.drawCircle(cx + step, cy, r, paint);
        }
    }

    public static final class RadarDotView extends View {
        private final Paint paint = new Paint(Paint.ANTI_ALIAS_FLAG);
        private HubLightState state = HubLightState.EMPTY;
        private boolean dark = false;
        private float pulse = 0f;
        private ValueAnimator anim;

        public RadarDotView(Context context) {
            super(context);
        }

        public void setState(HubLightState state, boolean isDark) {
            this.state = state != null ? state : HubLightState.EMPTY;
            this.dark = isDark;
            if (this.state == HubLightState.SCANNING) {
                startPulse();
            } else {
                stopPulse();
            }
            invalidate();
        }

        private void startPulse() {
            if (anim != null && anim.isRunning()) return;
            anim = ValueAnimator.ofFloat(0f, 1f);
            anim.setDuration(1200L);
            anim.setRepeatCount(ValueAnimator.INFINITE);
            anim.setInterpolator(new LinearInterpolator());
            anim.addUpdateListener(new ValueAnimator.AnimatorUpdateListener() {
                @Override
                public void onAnimationUpdate(ValueAnimator animation) {
                    pulse = (float) animation.getAnimatedValue();
                    invalidate();
                }
            });
            anim.start();
        }

        private void stopPulse() {
            if (anim != null) {
                anim.cancel();
                anim = null;
            }
            pulse = 0f;
        }

        @Override
        protected void onAttachedToWindow() {
            super.onAttachedToWindow();
            if (state == HubLightState.SCANNING) startPulse();
        }

        @Override
        protected void onDetachedFromWindow() {
            stopPulse();
            super.onDetachedFromWindow();
        }

        @Override
        protected void onDraw(Canvas canvas) {
            super.onDraw(canvas);
            float cx = getWidth() * 0.5f;
            float cy = getHeight() * 0.5f;
            float maxR = Math.min(cx, cy);
            if (maxR <= 1f) return;

            int coreColor;
            boolean showHalo = false;
            switch (state) {
                case SCANNING:
                    coreColor = dark ? Color.parseColor("#60A5FA") : Color.parseColor("#2563EB");
                    break;
                case ALL_ONLINE:
                    coreColor = dark ? Color.parseColor("#22C55E") : Color.parseColor("#16A34A");
                    showHalo = true;
                    break;
                case PARTIAL_OFFLINE:
                    coreColor = dark ? Color.parseColor("#F59E0B") : Color.parseColor("#D97706");
                    showHalo = true;
                    break;
                case ALL_OFFLINE:
                    coreColor = dark ? Color.parseColor("#EF4444") : Color.parseColor("#DC2626");
                    showHalo = true;
                    break;
                case EMPTY:
                default:
                    coreColor = dark ? Color.parseColor("#9CA3AF") : Color.parseColor("#6B7280");
                    break;
            }

            if (state == HubLightState.SCANNING) {
                float ringR = maxR * (0.36f + 0.60f * pulse);
                int fillAlpha = Math.round((1f - pulse) * 95f);
                paint.setColor(Color.argb(fillAlpha, Color.red(coreColor), Color.green(coreColor), Color.blue(coreColor)));
                paint.setStyle(Paint.Style.FILL);
                canvas.drawCircle(cx, cy, ringR, paint);

                int strokeAlpha = Math.round((1f - pulse) * 215f);
                paint.setColor(Color.argb(strokeAlpha, Color.red(coreColor), Color.green(coreColor), Color.blue(coreColor)));
                paint.setStyle(Paint.Style.STROKE);
                paint.setStrokeWidth(dp(getContext(), 1.5f));
                canvas.drawCircle(cx, cy, ringR, paint);
            } else if (showHalo) {
                paint.setColor(Color.argb(42, Color.red(coreColor), Color.green(coreColor), Color.blue(coreColor)));
                paint.setStyle(Paint.Style.FILL);
                canvas.drawCircle(cx, cy, maxR * 0.92f, paint);
            }

            paint.setColor(coreColor);
            paint.setStyle(Paint.Style.FILL);
            canvas.drawCircle(cx, cy, maxR * 0.44f, paint);
        }
    }

    public static final class RadarShowcaseView extends View {
        private final Paint paint = new Paint(Paint.ANTI_ALIAS_FLAG);
        private final RectF shell = new RectF();
        private final RectF scr = new RectF();
        private boolean scanning = false;
        private boolean dark = false;
        private float phase = 0f;
        private ValueAnimator anim;

        public RadarShowcaseView(Context context) {
            super(context);
        }

        public void configure(boolean isScanning, boolean isDark) {
            this.scanning = isScanning;
            this.dark = isDark;
            if (isScanning) {
                startWave();
            } else {
                stopWave();
            }
            invalidate();
        }

        private void startWave() {
            if (anim != null && anim.isRunning()) return;
            anim = ValueAnimator.ofFloat(0f, 1f);
            anim.setDuration(2200L);
            anim.setRepeatCount(ValueAnimator.INFINITE);
            anim.setInterpolator(new LinearInterpolator());
            anim.addUpdateListener(new ValueAnimator.AnimatorUpdateListener() {
                @Override
                public void onAnimationUpdate(ValueAnimator animation) {
                    phase = (float) animation.getAnimatedValue();
                    invalidate();
                }
            });
            anim.start();
        }

        private void stopWave() {
            if (anim != null) {
                anim.cancel();
                anim = null;
            }
            phase = 0f;
        }

        @Override
        protected void onAttachedToWindow() {
            super.onAttachedToWindow();
            if (scanning) startWave();
        }

        @Override
        protected void onDetachedFromWindow() {
            stopWave();
            super.onDetachedFromWindow();
        }

        @Override
        protected void onDraw(Canvas canvas) {
            super.onDraw(canvas);
            float w = getWidth();
            float h = getHeight();
            if (w <= 8f || h <= 8f) return;

            Context ctx = getContext();
            float cx = w * 0.5f;
            float cy = h * 0.5f;
            float maxR = Math.min(cx, cy) - dp(ctx, 4f);

            int ringBase = dark ? Color.parseColor("#93C5FD") : Color.parseColor("#2563EB");
            int neutralRing = dark ? 0x22FFFFFF : 0x180F172A;

            // Static base orbit
            paint.setStyle(Paint.Style.STROKE);
            paint.setStrokeWidth(dp(ctx, 1.2f));
            paint.setColor(neutralRing);
            canvas.drawCircle(cx, cy, maxR * 0.72f, paint);
            canvas.drawCircle(cx, cy, maxR * 0.96f, paint);

            if (scanning) {
                for (int i = 0; i < 2; i++) {
                    float t = (phase + i * 0.5f) % 1f;
                    float r = maxR * (0.40f + 0.58f * t);
                    int alpha = Math.round((1f - t) * 115f);
                    paint.setColor(Color.argb(alpha, Color.red(ringBase), Color.green(ringBase), Color.blue(ringBase)));
                    paint.setStrokeWidth(dp(ctx, 1.6f));
                    canvas.drawCircle(cx, cy, r, paint);
                }
            }

            // Centered soft backdrop disc
            paint.setStyle(Paint.Style.FILL);
            paint.setColor(dark ? Color.parseColor("#1D2129") : Color.parseColor("#F1F4F9"));
            canvas.drawCircle(cx, cy, maxR * 0.52f, paint);

            // Miniature Kindle emblem
            float kw = dp(ctx, 30f);
            float kh = dp(ctx, 40f);
            shell.set(cx - kw * 0.5f, cy - kh * 0.5f, cx + kw * 0.5f, cy + kh * 0.5f);
            paint.setColor(dark ? Color.parseColor("#353942") : Color.parseColor("#1F242D"));
            canvas.drawRoundRect(shell, dp(ctx, 5f), dp(ctx, 5f), paint);

            scr.set(shell.left + dp(ctx, 3.5f), shell.top + dp(ctx, 4f),
                    shell.right - dp(ctx, 3.5f), shell.bottom - dp(ctx, 6.5f));
            paint.setColor(dark ? Color.parseColor("#D8D4CA") : Color.parseColor("#F7F4EC"));
            canvas.drawRoundRect(scr, dp(ctx, 2f), dp(ctx, 2f), paint);

            paint.setColor(0x32111827);
            float lx = scr.left + dp(ctx, 3f);
            float ly = scr.top + dp(ctx, 5f);
            float lw = scr.width() - dp(ctx, 6f);
            canvas.drawRoundRect(new RectF(lx, ly, lx + lw * 0.8f, ly + dp(ctx, 1.5f)), 2f, 2f, paint);
            canvas.drawRoundRect(new RectF(lx, ly + dp(ctx, 4.5f), lx + lw * 0.95f, ly + dp(ctx, 6f)), 2f, 2f, paint);
            canvas.drawRoundRect(new RectF(lx, ly + dp(ctx, 9f), lx + lw * 0.65f, ly + dp(ctx, 10.5f)), 2f, 2f, paint);
        }
    }

    public static final class ScanIconView extends View {
        private final Paint paint = new Paint(Paint.ANTI_ALIAS_FLAG);
        private final RectF arcRect = new RectF();
        private int strokeColor = Color.BLACK;
        private ObjectAnimator spinAnim;
        private boolean spinning = false;

        public ScanIconView(Context context) {
            super(context);
            paint.setStyle(Paint.Style.STROKE);
            paint.setStrokeCap(Paint.Cap.ROUND);
            paint.setStrokeJoin(Paint.Join.ROUND);
        }

        public void setIconColor(int color) {
            this.strokeColor = color;
            invalidate();
        }

        public void setSpinning(boolean isSpinning) {
            if (this.spinning == isSpinning) {
                if (isSpinning && (spinAnim == null || !spinAnim.isRunning())) {
                    startSpin();
                }
                return;
            }
            this.spinning = isSpinning;
            if (isSpinning) {
                startSpin();
            } else {
                if (spinAnim != null) {
                    spinAnim.cancel();
                }
                setRotation(0f);
            }
        }

        private void startSpin() {
            if (spinAnim == null) {
                spinAnim = ObjectAnimator.ofFloat(this, View.ROTATION, 0f, 360f);
                spinAnim.setDuration(750L);
                spinAnim.setRepeatCount(ObjectAnimator.INFINITE);
                spinAnim.setInterpolator(new LinearInterpolator());
            }
            if (!spinAnim.isRunning()) {
                spinAnim.start();
            }
        }

        @Override
        protected void onAttachedToWindow() {
            super.onAttachedToWindow();
            if (spinning) startSpin();
        }

        @Override
        protected void onDetachedFromWindow() {
            if (spinAnim != null) spinAnim.cancel();
            super.onDetachedFromWindow();
        }

        @Override
        protected void onDraw(Canvas canvas) {
            super.onDraw(canvas);
            float w = getWidth();
            float h = getHeight();
            if (w <= 4f || h <= 4f) return;
            Context ctx = getContext();
            float sw = dp(ctx, 2.0f);
            paint.setStrokeWidth(sw);
            paint.setColor(strokeColor);

            float pad = Math.min(w, h) * 0.20f;
            arcRect.set(pad, pad, w - pad, h - pad);
            float r = arcRect.width() * 0.5f;
            float cx = arcRect.centerX();
            float cy = arcRect.centerY();
            float tip = dp(ctx, 3.8f);

            // Top-right arc (-150 deg -> -30 deg) + clockwise arrowhead at -30 deg
            canvas.drawArc(arcRect, -150f, 120f, false, paint);
            drawRefreshArrow(canvas, cx, cy, r, -30.0, tip);

            // Bottom-left arc (30 deg -> 150 deg) + clockwise arrowhead at 150 deg
            canvas.drawArc(arcRect, 30f, 120f, false, paint);
            drawRefreshArrow(canvas, cx, cy, r, 150.0, tip);
        }

        private void drawRefreshArrow(Canvas canvas, float cx, float cy, float r, double angleDeg, float tip) {
            double rad = Math.toRadians(angleDeg);
            float cos = (float) Math.cos(rad);
            float sin = (float) Math.sin(rad);
            float ax = cx + r * cos;
            float ay = cy + r * sin;
            // Clockwise tangent = (-sin, cos), inward normal = (-cos, -sin)
            float tx = -sin;
            float ty = cos;
            float nx = -cos;
            float ny = -sin;
            // Wing 1: back along tangent + slightly outward
            canvas.drawLine(ax, ay, ax + (-tx * 0.85f - nx * 0.55f) * tip, ay + (-ty * 0.85f - ny * 0.55f) * tip, paint);
            // Wing 2: back along tangent + slightly inward
            canvas.drawLine(ax, ay, ax + (-tx * 0.45f + nx * 0.90f) * tip, ay + (-ty * 0.45f + ny * 0.90f) * tip, paint);
        }
    }

    public static final class QrIconView extends View {
        private final Paint paint = new Paint(Paint.ANTI_ALIAS_FLAG);
        private int strokeColor = Color.WHITE;

        public QrIconView(Context context) {
            super(context);
            paint.setStyle(Paint.Style.STROKE);
            paint.setStrokeCap(Paint.Cap.ROUND);
            paint.setStrokeJoin(Paint.Join.ROUND);
        }

        public void setIconColor(int color) {
            this.strokeColor = color;
            invalidate();
        }

        @Override
        protected void onDraw(Canvas canvas) {
            super.onDraw(canvas);
            float w = getWidth();
            float h = getHeight();
            if (w <= 4f || h <= 4f) return;
            Context ctx = getContext();
            paint.setStrokeWidth(dp(ctx, 1.9f));
            paint.setColor(strokeColor);

            float p = Math.min(w, h) * 0.16f;
            float len = Math.min(w, h) * 0.24f;
            float l = p;
            float t = p;
            float r = w - p;
            float b = h - p;

            // 4 corners
            canvas.drawLine(l, t + len, l, t, paint);
            canvas.drawLine(l, t, l + len, t, paint);

            canvas.drawLine(r - len, t, r, t, paint);
            canvas.drawLine(r, t, r, t + len, paint);

            canvas.drawLine(l, b - len, l, b, paint);
            canvas.drawLine(l, b, l + len, b, paint);

            canvas.drawLine(r - len, b, r, b, paint);
            canvas.drawLine(r, b - len, r, b, paint);

            // Center scan line
            float cy = h * 0.5f;
            canvas.drawLine(l + dp(ctx, 2.5f), cy, r - dp(ctx, 2.5f), cy, paint);
        }
    }

    public static final class UpdateIconView extends View {
        private final Paint paint = new Paint(Paint.ANTI_ALIAS_FLAG);
        private final Path cloudPath = new Path();
        private final RectF oval = new RectF();
        private int strokeColor = Color.BLACK;

        public UpdateIconView(Context context) {
            super(context);
            paint.setStyle(Paint.Style.STROKE);
            paint.setStrokeCap(Paint.Cap.ROUND);
            paint.setStrokeJoin(Paint.Join.ROUND);
        }

        public void setIconColor(int color) {
            this.strokeColor = color;
            invalidate();
        }

        @Override
        protected void onDraw(Canvas canvas) {
            super.onDraw(canvas);
            float w = getWidth();
            float h = getHeight();
            if (w <= 4f || h <= 4f) return;
            Context ctx = getContext();
            paint.setStrokeWidth(dp(ctx, 1.9f));
            paint.setColor(strokeColor);

            float s = Math.min(w, h);
            float ox = (w - s) * 0.5f;
            float oy = (h - s) * 0.5f;
            float u = s / 24f;

            // Clean cloud silhouette open at the bottom center
            cloudPath.reset();
            cloudPath.moveTo(ox + 7.2f * u, oy + 16.5f * u);
            cloudPath.lineTo(ox + 6.4f * u, oy + 16.5f * u);
            oval.set(ox + 2.8f * u, oy + 9.2f * u, ox + 10.0f * u, oy + 16.5f * u);
            cloudPath.arcTo(oval, 90f, 165f, false);
            oval.set(ox + 6.8f * u, oy + 4.3f * u, ox + 17.6f * u, oy + 15.1f * u);
            cloudPath.arcTo(oval, 200f, 145f, false);
            oval.set(ox + 14.5f * u, oy + 8.8f * u, ox + 21.2f * u, oy + 16.5f * u);
            cloudPath.arcTo(oval, -55f, 145f, false);
            cloudPath.lineTo(ox + 16.8f * u, oy + 16.5f * u);
            canvas.drawPath(cloudPath, paint);

            // Downward arrow shaft + chevron into bottom center
            canvas.drawLine(ox + 12f * u, oy + 11.2f * u, ox + 12f * u, oy + 20.2f * u, paint);
            canvas.drawLine(ox + 8.8f * u, oy + 17.0f * u, ox + 12f * u, oy + 20.2f * u, paint);
            canvas.drawLine(ox + 15.2f * u, oy + 17.0f * u, ox + 12f * u, oy + 20.2f * u, paint);
        }
    }

    public static final class LayoutModeIconView extends View {
        private final Paint paint = new Paint(Paint.ANTI_ALIAS_FLAG);
        private final RectF rect = new RectF();
        private boolean shelfMode = false;
        private int strokeColor = Color.BLACK;

        public LayoutModeIconView(Context context) {
            super(context);
            paint.setStrokeCap(Paint.Cap.ROUND);
            paint.setStrokeJoin(Paint.Join.ROUND);
        }

        public void setMode(boolean isShelfMode, int color) {
            this.shelfMode = isShelfMode;
            this.strokeColor = color;
            invalidate();
        }

        @Override
        protected void onDraw(Canvas canvas) {
            super.onDraw(canvas);
            float w = getWidth();
            float h = getHeight();
            if (w <= 4f || h <= 4f) return;
            Context ctx = getContext();
            float sw = dp(ctx, 1.85f);
            float s = Math.min(w, h);
            float ox = (w - s) * 0.5f;
            float oy = (h - s) * 0.5f;
            float u = s / 24f;
            paint.setColor(strokeColor);

            if (!shelfMode) {
                // Currently list mode -> show 2x2 bookshelf grid icon
                paint.setStyle(Paint.Style.STROKE);
                paint.setStrokeWidth(sw);
                float r = 2.0f * u;
                rect.set(ox + 3.8f * u, oy + 3.8f * u, ox + 10.4f * u, oy + 10.4f * u);
                canvas.drawRoundRect(rect, r, r, paint);
                rect.set(ox + 13.6f * u, oy + 3.8f * u, ox + 20.2f * u, oy + 10.4f * u);
                canvas.drawRoundRect(rect, r, r, paint);
                rect.set(ox + 3.8f * u, oy + 13.6f * u, ox + 10.4f * u, oy + 20.2f * u);
                canvas.drawRoundRect(rect, r, r, paint);
                rect.set(ox + 13.6f * u, oy + 13.6f * u, ox + 20.2f * u, oy + 20.2f * u);
                canvas.drawRoundRect(rect, r, r, paint);
            } else {
                // Currently bookshelf mode -> show 3-row list icon
                float dotR = 1.25f * u;
                float[] ys = {6.4f, 12.0f, 17.6f};
                for (float yy : ys) {
                    paint.setStyle(Paint.Style.FILL);
                    canvas.drawCircle(ox + 5.0f * u, oy + yy * u, dotR, paint);
                    paint.setStyle(Paint.Style.STROKE);
                    paint.setStrokeWidth(sw);
                    canvas.drawLine(ox + 9.0f * u, oy + yy * u, ox + 19.6f * u, oy + yy * u, paint);
                }
            }
        }
    }

    public static final class MiniBatteryView extends View {
        private final Paint paint = new Paint(Paint.ANTI_ALIAS_FLAG);
        private final RectF bodyRect = new RectF();
        private final RectF nubRect = new RectF();
        private final RectF fillRect = new RectF();
        private final Path boltPath = new Path();
        private int level = 100;
        private boolean charging = false;
        private int strokeColor = Color.GRAY;
        private int fillColor = Color.GRAY;
        private int boltColor = Color.WHITE;

        public MiniBatteryView(Context context) {
            super(context);
        }

        public void configure(int level, boolean charging, int strokeColor, int fillColor, int boltColor) {
            this.level = Math.max(0, Math.min(100, level));
            this.charging = charging;
            this.strokeColor = strokeColor;
            this.fillColor = fillColor;
            this.boltColor = boltColor;
            invalidate();
        }

        @Override
        protected void onDraw(Canvas canvas) {
            super.onDraw(canvas);
            float w = getWidth();
            float h = getHeight();
            if (w <= 6f || h <= 4f) return;
            Context ctx = getContext();
            float sw = dp(ctx, 1.1f);
            float nubW = dp(ctx, 1.5f);
            float gap = dp(ctx, 0.9f);

            float bodyLeft = sw * 0.5f;
            float bodyTop = sw * 0.5f;
            float bodyRight = w - nubW - gap - sw * 0.5f;
            float bodyBottom = h - sw * 0.5f;
            if (bodyRight <= bodyLeft + dp(ctx, 4f)) return;

            float r = dp(ctx, 2.2f);
            bodyRect.set(bodyLeft, bodyTop, bodyRight, bodyBottom);

            // Terminal nub on right
            float nubH = Math.max(dp(ctx, 3f), (bodyBottom - bodyTop) * 0.44f);
            float nubTop = (h - nubH) * 0.5f;
            nubRect.set(w - nubW, nubTop, w, nubTop + nubH);
            paint.setStyle(Paint.Style.FILL);
            paint.setColor(strokeColor);
            canvas.drawRoundRect(nubRect, dp(ctx, 0.8f), dp(ctx, 0.8f), paint);

            // Inner charge fill
            float inset = dp(ctx, 1.8f);
            float innerL = bodyLeft + inset;
            float innerT = bodyTop + inset;
            float innerR = bodyRight - inset;
            float innerB = bodyBottom - inset;
            float maxFillW = innerR - innerL;
            if (maxFillW > 1f && level > 0) {
                float frac = Math.max(0f, Math.min(1f, level / 100f));
                float fillW = Math.max(dp(ctx, 1.5f), maxFillW * frac);
                fillRect.set(innerL, innerT, Math.min(innerR, innerL + fillW), innerB);
                paint.setColor(fillColor);
                canvas.drawRoundRect(fillRect, dp(ctx, 1.0f), dp(ctx, 1.0f), paint);
            }

            // Outer shell stroke
            paint.setStyle(Paint.Style.STROKE);
            paint.setStrokeWidth(sw);
            paint.setColor(strokeColor);
            canvas.drawRoundRect(bodyRect, r, r, paint);

            // Charging lightning bolt
            if (charging) {
                float cx = bodyRect.centerX();
                float cy = bodyRect.centerY();
                float bw = bodyRect.width() * 0.28f;
                float bh = bodyRect.height() * 0.42f;
                boltPath.reset();
                boltPath.moveTo(cx + bw * 0.15f, cy - bh);
                boltPath.lineTo(cx - bw * 0.70f, cy + bh * 0.12f);
                boltPath.lineTo(cx - bw * 0.04f, cy + bh * 0.12f);
                boltPath.lineTo(cx - bw * 0.22f, cy + bh);
                boltPath.lineTo(cx + bw * 0.72f, cy - bh * 0.12f);
                boltPath.lineTo(cx + bw * 0.04f, cy - bh * 0.12f);
                boltPath.close();
                paint.setStyle(Paint.Style.FILL);
                paint.setColor(boltColor);
                canvas.drawPath(boltPath, paint);
            }
        }
    }

    public static final class RemoteIconView extends View {
        private final Paint paint = new Paint(Paint.ANTI_ALIAS_FLAG);
        private final Path icon = new Path();

        public RemoteIconView(Context context) {
            super(context);
            paint.setStyle(Paint.Style.STROKE);
            paint.setStrokeWidth(1.8f);
            paint.setStrokeCap(Paint.Cap.ROUND);
            paint.setStrokeJoin(Paint.Join.ROUND);

            // Wireless signal, handset and two volume buttons on a 24-unit grid.
            icon.moveTo(6.4f, 3.1f);
            icon.quadTo(12f, -0.2f, 17.6f, 3.1f);
            icon.moveTo(9f, 5.45f);
            icon.quadTo(12f, 3.8f, 15f, 5.45f);
            icon.addRoundRect(6.6f, 8f, 17.4f, 22.5f, 3.8f, 3.8f, Path.Direction.CW);
            icon.moveTo(9.8f, 13.3f);
            icon.lineTo(12f, 11.2f);
            icon.lineTo(14.2f, 13.3f);
            icon.moveTo(9.8f, 17.1f);
            icon.lineTo(12f, 19.2f);
            icon.lineTo(14.2f, 17.1f);
        }

        public void setIconColor(int color) {
            paint.setColor(color);
            invalidate();
        }

        @Override
        protected void onDraw(Canvas canvas) {
            super.onDraw(canvas);
            float size = Math.min(getWidth(), getHeight());
            if (size <= 0f) return;
            canvas.save();
            canvas.translate((getWidth() - size) / 2f, (getHeight() - size) / 2f);
            canvas.scale(size / 24f, size / 24f);
            canvas.drawPath(icon, paint);
            canvas.restore();
        }
    }
}
