package cn.legadobox.companion.install;

import android.animation.Animator;
import android.animation.AnimatorListenerAdapter;
import android.animation.ArgbEvaluator;
import android.animation.ValueAnimator;
import android.content.Context;
import android.graphics.Canvas;
import android.graphics.Color;
import android.graphics.DashPathEffect;
import android.graphics.Paint;
import android.graphics.Path;
import android.graphics.RadialGradient;
import android.graphics.RectF;
import android.graphics.Shader;
import android.graphics.Typeface;
import android.graphics.drawable.GradientDrawable;
import android.os.Handler;
import android.os.Looper;
import android.util.TypedValue;
import android.view.Gravity;
import android.view.View;
import android.view.animation.AccelerateDecelerateInterpolator;
import android.view.animation.AccelerateInterpolator;
import android.view.animation.DecelerateInterpolator;
import android.view.animation.LinearInterpolator;
import android.view.animation.OvershootInterpolator;
import android.widget.FrameLayout;
import android.widget.LinearLayout;
import android.widget.TextView;
import cn.legadobox.companion.ui.KindleShellPalette;
import cn.legadobox.companion.ui.KindleShellPalette.ShellColor;
import cn.legadobox.companion.ui.KindleShowcaseViews.KindleSilhouetteView;
import cn.legadobox.companion.ui.KindleShowcaseViews.KindleSilhouetteView.ScreenOverlayDrawer;
import java.util.Arrays;
import java.util.Collections;
import java.util.List;
import java.util.Random;

public final class KindleInstallStageView extends LinearLayout {
    public enum StagePhase {
        WAITING,
        ACTIVE,
        SUCCESS
    }

    public enum VisualCue {
        PACKAGE,
        USB,
        KOREADER,
        KTERM,
        INSTALLING,
        SUCCESS
    }

    public static final class KindlePreset {
        public final String family;
        public final String modelCode;
        public final String colorId;
        public final String label;

        public KindlePreset(String family, String modelCode, String colorId, String label) {
            this.family = family;
            this.modelCode = modelCode;
            this.colorId = colorId;
            this.label = label;
        }
    }

    public static final List<KindlePreset> PRESETS = Collections.unmodifiableList(Arrays.asList(
            new KindlePreset("kt6", "KT6", "matcha", "Kindle 青春版 · 抹茶绿"),
            new KindlePreset("oasis", "KOA3", "o_champagne", "Kindle Oasis · 香槟金"),
            new KindlePreset("paperwhite", "PW6", "m_raspberry", "Kindle Paperwhite · 树莓红"),
            new KindlePreset("basic2026", "KT7", "alpine_sky", "Kindle · 高山蓝"),
            new KindlePreset("scribe", "KS1", "s_jade_white", "Kindle Scribe · 翡翠绿"),
            new KindlePreset("basic2026", "KT7", "ube", "Kindle · 香芋紫"),
            new KindlePreset("paperwhite", "PW5", "agave", "Kindle Paperwhite · 龙舌兰绿"),
            new KindlePreset("oasis", "KOA3", "o_graphite", "Kindle Oasis · 石墨灰"),
            new KindlePreset("paperwhite", "PW6", "m_jade", "Kindle Paperwhite · 翡翠绿"),
            new KindlePreset("kt6", "KT6", "denim", "Kindle 青春版 · 牛仔蓝"),
            new KindlePreset("colorsoft", "KCS", "fig", "Kindle Colorsoft · 无花果"),
            new KindlePreset("basic2026", "KT7", "seaglass", "Kindle · 海玻璃绿"),
            new KindlePreset("scribe", "KS1", "s_tungsten", "Kindle Scribe · 钨灰"),
            new KindlePreset("voyage", "KV", "v_black", "Kindle Voyage · 镁合金黑")
    ));

    public static int pickNextPresetIndex(int currentIdx, int total, Random rng) {
        if (total <= 1) return 0;
        if (currentIdx < 0 || currentIdx >= total) {
            return rng.nextInt(total);
        }
        int step = 1 + rng.nextInt(total - 1);
        return (currentIdx + step) % total;
    }

    public static int pickDistinctPresetIndex(int excludeA, int excludeB, int total, Random rng) {
        if (total <= 1) return 0;
        if (total == 2) {
            return (excludeB == 0) ? 1 : 0;
        }
        for (int attempt = 0; attempt < 12; attempt++) {
            int candidate = rng.nextInt(total);
            if (candidate != excludeA && candidate != excludeB) {
                return candidate;
            }
        }
        int start = rng.nextInt(total);
        for (int i = 0; i < total; i++) {
            int candidate = (start + i) % total;
            if (candidate != excludeA && candidate != excludeB) {
                return candidate;
            }
        }
        return 0;
    }

    private static final float SIDE_SCALE = 0.72f;
    private static final float SIDE_ALPHA = 0.34f;
    private static final float SIDE_SUCCESS_SCALE = 0.66f;
    private static final float SIDE_SUCCESS_ALPHA = 0.14f;
    private static final float SIDE_ROTATION = 5f;
    private static final long ACTIVE_CYCLE_INTERVAL_MS = 1650L;

    private final boolean dark;
    private final int cOk;
    private final int cMuted;
    private final int cSurface;
    private final int cBorder;

    private final Handler handler = new Handler(Looper.getMainLooper());
    private final Random random = new Random();

    private final StageBackdropView backdropView;
    private final KindleSilhouetteView[] slots = new KindleSilhouetteView[4];
    private final int[] slotPresetIdx = new int[4];
    private int leftSlot = 0;
    private int centerSlot = 1;
    private int rightSlot = 2;
    private int stagingSlot = 3;

    private final TextView checkBadge;
    private final TextView captionPill;

    private StagePhase currentPhase = StagePhase.WAITING;
    private VisualCue visualCue = VisualCue.PACKAGE;
    private int currentProgressPct = 0;
    private String captionOverride = "";
    private boolean running = false;
    private boolean glidingCenter = false;

    private float floatPhase = 0f;
    private float cueTime = 0f;
    private float einkFlashFrac = 1f;

    private ValueAnimator floatAnim;
    private ValueAnimator cueAnim;
    private ValueAnimator einkFlashAnim;

    // Pre-allocated drawing primitives for zero-allocation screen overlay rendering
    private final Paint cueFillPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final Paint cueStrokePaint = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final RectF cueRect = new RectF();
    private final Path cuePath = new Path();

    private final ScreenOverlayDrawer centerScreenDrawer = new ScreenOverlayDrawer() {
        @Override
        public void drawScreenOverlay(Canvas canvas, RectF screenRect, float screenRadius) {
            drawCenterScreenCue(canvas, screenRect, screenRadius);
        }
    };

    private final Runnable cycleRunnable = new Runnable() {
        @Override
        public void run() {
            if (!running || currentPhase != StagePhase.ACTIVE) return;
            glideToNextKindle();
            handler.postDelayed(this, ACTIVE_CYCLE_INTERVAL_MS);
        }
    };

    public KindleInstallStageView(Context context, boolean dark, int cOk, int cMuted, int cSurface, int cBorder) {
        super(context);
        this.dark = dark;
        this.cOk = cOk;
        this.cMuted = cMuted;
        this.cSurface = cSurface;
        this.cBorder = cBorder;

        setOrientation(VERTICAL);
        setGravity(Gravity.CENTER_HORIZONTAL);
        setClipChildren(false);
        setClipToPadding(false);

        FrameLayout stageHost = new FrameLayout(context);
        stageHost.setClipChildren(false);
        stageHost.setClipToPadding(false);

        backdropView = new StageBackdropView(context, dark, cOk, cBorder);
        FrameLayout.LayoutParams bgLp = new FrameLayout.LayoutParams(
                LayoutParams.MATCH_PARENT, dp(172));
        bgLp.gravity = Gravity.CENTER;
        stageHost.addView(backdropView, bgLp);

        for (int i = 0; i < 4; i++) {
            KindleSilhouetteView sil = new KindleSilhouetteView(context);
            FrameLayout.LayoutParams silLp = new FrameLayout.LayoutParams(dp(94), dp(116));
            silLp.gravity = Gravity.CENTER;
            stageHost.addView(sil, silLp);
            slots[i] = sil;
        }

        checkBadge = new TextView(context);
        checkBadge.setText("✓");
        checkBadge.setTextColor(Color.WHITE);
        checkBadge.setTextSize(TypedValue.COMPLEX_UNIT_SP, 14);
        checkBadge.setTypeface(Typeface.DEFAULT_BOLD);
        checkBadge.setIncludeFontPadding(false);
        checkBadge.setGravity(Gravity.CENTER);
        GradientDrawable badgeBg = new GradientDrawable();
        badgeBg.setColor(cOk);
        badgeBg.setCornerRadius(dp(999));
        badgeBg.setStroke(dp(2), dark ? Color.parseColor("#0B0C0E") : Color.parseColor("#F6F7F9"));
        checkBadge.setBackground(badgeBg);
        checkBadge.setElevation(dp(8));
        checkBadge.setAlpha(0f);
        checkBadge.setScaleX(0.4f);
        checkBadge.setScaleY(0.4f);
        checkBadge.setVisibility(View.GONE);
        FrameLayout.LayoutParams cbLp = new FrameLayout.LayoutParams(dp(26), dp(26));
        cbLp.gravity = Gravity.CENTER;
        cbLp.leftMargin = dp(35);
        cbLp.topMargin = dp(42);
        stageHost.addView(checkBadge, cbLp);

        addView(stageHost, new LayoutParams(LayoutParams.MATCH_PARENT, dp(172)));

        captionPill = new TextView(context);
        captionPill.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12f);
        captionPill.setTypeface(Typeface.DEFAULT_BOLD);
        captionPill.setPadding(dp(12), dp(5), dp(12), dp(5));
        captionPill.setGravity(Gravity.CENTER);
        GradientDrawable capBg = new GradientDrawable();
        capBg.setColor(cSurface);
        capBg.setCornerRadius(dp(999));
        capBg.setStroke(dp(1), cBorder);
        captionPill.setBackground(capBg);
        captionPill.setTextColor(cMuted);
        LayoutParams capLp = new LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT);
        capLp.topMargin = dp(2);
        capLp.bottomMargin = dp(6);
        addView(captionPill, capLp);

        cueFillPaint.setStyle(Paint.Style.FILL);
        cueStrokePaint.setStyle(Paint.Style.STROKE);
        cueStrokePaint.setStrokeCap(Paint.Cap.ROUND);
        cueStrokePaint.setStrokeJoin(Paint.Join.ROUND);

        initCarouselSlots();
    }

    private void initCarouselSlots() {
        int total = PRESETS.size();
        int cIdx = random.nextInt(total);
        int lIdx = pickNextPresetIndex(cIdx, total, random);
        int rIdx = pickDistinctPresetIndex(cIdx, lIdx, total, random);

        slotPresetIdx[centerSlot] = cIdx;
        slotPresetIdx[leftSlot] = lIdx;
        slotPresetIdx[rightSlot] = rIdx;
        slotPresetIdx[stagingSlot] = rIdx;

        configureSlotPreset(slots[leftSlot], PRESETS.get(lIdx), false);
        slots[leftSlot].setVisibility(View.VISIBLE);
        slots[leftSlot].setTranslationX(-dp(84));
        slots[leftSlot].setTranslationY(dp(6));
        slots[leftSlot].setScaleX(SIDE_SCALE);
        slots[leftSlot].setScaleY(SIDE_SCALE);
        slots[leftSlot].setAlpha(SIDE_ALPHA);
        slots[leftSlot].setRotation(-SIDE_ROTATION);
        slots[leftSlot].setElevation(0f);

        configureSlotPreset(slots[rightSlot], PRESETS.get(rIdx), false);
        slots[rightSlot].setVisibility(View.VISIBLE);
        slots[rightSlot].setTranslationX(dp(84));
        slots[rightSlot].setTranslationY(dp(6));
        slots[rightSlot].setScaleX(SIDE_SCALE);
        slots[rightSlot].setScaleY(SIDE_SCALE);
        slots[rightSlot].setAlpha(SIDE_ALPHA);
        slots[rightSlot].setRotation(SIDE_ROTATION);
        slots[rightSlot].setElevation(0f);

        configureSlotPreset(slots[centerSlot], PRESETS.get(cIdx), true);
        slots[centerSlot].setVisibility(View.VISIBLE);
        slots[centerSlot].setTranslationX(0f);
        slots[centerSlot].setTranslationY(0f);
        slots[centerSlot].setScaleX(1f);
        slots[centerSlot].setScaleY(1f);
        slots[centerSlot].setAlpha(1f);
        slots[centerSlot].setRotation(0f);
        slots[centerSlot].setElevation(dp(4));
        slots[centerSlot].bringToFront();

        slots[stagingSlot].setScreenOverlayDrawer(null);
        slots[stagingSlot].setVisibility(View.INVISIBLE);
        slots[stagingSlot].setAlpha(0f);
        slots[stagingSlot].setElevation(0f);

        checkBadge.bringToFront();

        KindlePreset cp = PRESETS.get(cIdx);
        String profile = KindleShellPalette.resolveProfileId(cp.family, cp.modelCode, "");
        ShellColor sc = KindleShellPalette.resolveColor(profile, cp.colorId);
        backdropView.animateGlowColor(sc.mid);
        updateCaptionText();
    }

    private void configureSlotPreset(KindleSilhouetteView sil, KindlePreset preset, boolean asCenter) {
        sil.configure(preset.family, preset.modelCode, "", preset.colorId, dark, true, false, null);
        sil.setScreenOverlayDrawer(asCenter ? centerScreenDrawer : null);
    }

    public void startAnimation() {
        if (running) return;
        running = true;

        if (floatAnim == null) {
            floatAnim = ValueAnimator.ofFloat(-1f, 1f);
            floatAnim.setDuration(2200L);
            floatAnim.setRepeatMode(ValueAnimator.REVERSE);
            floatAnim.setRepeatCount(ValueAnimator.INFINITE);
            floatAnim.setInterpolator(new AccelerateDecelerateInterpolator());
            floatAnim.addUpdateListener(new ValueAnimator.AnimatorUpdateListener() {
                @Override
                public void onAnimationUpdate(ValueAnimator animation) {
                    floatPhase = (float) animation.getAnimatedValue();
                    float ty = floatPhase * dpF(3.5f);
                    if (!glidingCenter) {
                        slots[centerSlot].setTranslationY(ty);
                    }
                    checkBadge.setTranslationY(ty);
                    backdropView.setFloatPhase(floatPhase);
                }
            });
        }
        if (!floatAnim.isStarted()) {
            floatAnim.start();
        }

        if (cueAnim == null) {
            cueAnim = ValueAnimator.ofFloat(0f, 1f);
            cueAnim.setDuration(2400L);
            cueAnim.setRepeatCount(ValueAnimator.INFINITE);
            cueAnim.setInterpolator(new LinearInterpolator());
            cueAnim.addUpdateListener(new ValueAnimator.AnimatorUpdateListener() {
                @Override
                public void onAnimationUpdate(ValueAnimator animation) {
                    cueTime = (float) animation.getAnimatedValue();
                    slots[centerSlot].invalidate();
                }
            });
        }
        if (!cueAnim.isStarted()) {
            cueAnim.start();
        }

        backdropView.startLoop();
        handler.removeCallbacks(cycleRunnable);
        if (currentPhase == StagePhase.ACTIVE) {
            handler.postDelayed(cycleRunnable, ACTIVE_CYCLE_INTERVAL_MS);
        }
    }

    public void nudgeHop() {
        if (!running || currentPhase == StagePhase.SUCCESS) return;
        handler.removeCallbacks(cycleRunnable);
        glideToNextKindle();
        if (currentPhase == StagePhase.ACTIVE) {
            handler.postDelayed(cycleRunnable, ACTIVE_CYCLE_INTERVAL_MS);
        }
    }

    public void stopAnimation() {
        running = false;
        glidingCenter = false;
        handler.removeCallbacksAndMessages(null);
        if (floatAnim != null) {
            floatAnim.cancel();
            floatAnim = null;
        }
        if (cueAnim != null) {
            cueAnim.cancel();
            cueAnim = null;
        }
        if (einkFlashAnim != null) {
            einkFlashAnim.cancel();
            einkFlashAnim = null;
        }
        floatPhase = 0f;
        einkFlashFrac = 1f;
        backdropView.setFloatPhase(0f);
        backdropView.stopLoop();
        for (KindleSilhouetteView sil : slots) {
            sil.animate().cancel();
        }
        slots[centerSlot].setTranslationY(0f);
        checkBadge.animate().cancel();
        checkBadge.setTranslationY(0f);
    }

    @Override
    protected void onDetachedFromWindow() {
        stopAnimation();
        super.onDetachedFromWindow();
    }

    public void setStageState(StagePhase phase, int progressPct, String statusCaptionOverride) {
        setStageState(phase, progressPct, this.visualCue, statusCaptionOverride);
    }

    public void setStageState(StagePhase phase, int progressPct, VisualCue cue, String statusCaptionOverride) {
        StagePhase prevPhase = this.currentPhase;
        VisualCue prevCue = this.visualCue;
        this.currentPhase = phase != null ? phase : StagePhase.WAITING;
        this.visualCue = cue != null ? cue : (this.currentPhase == StagePhase.SUCCESS ? VisualCue.SUCCESS : VisualCue.PACKAGE);
        this.currentProgressPct = Math.max(0, Math.min(100, progressPct));
        this.captionOverride = statusCaptionOverride != null ? statusCaptionOverride.trim() : "";

        backdropView.setPhaseAndProgress(this.currentPhase, this.currentProgressPct);
        if (prevCue != this.visualCue || this.visualCue == VisualCue.INSTALLING) {
            slots[centerSlot].invalidate();
        }

        if (this.currentPhase == StagePhase.SUCCESS) {
            handler.removeCallbacks(cycleRunnable);
            if (prevPhase != StagePhase.SUCCESS) {
                triggerSuccessCelebration();
            }
            updateCaptionText();
        } else {
            if (prevPhase == StagePhase.SUCCESS) {
                hideSuccessBadge();
                restoreSideSlotsAfterSuccess();
                einkFlashFrac = 1f;
                if (einkFlashAnim != null) {
                    einkFlashAnim.cancel();
                    einkFlashAnim = null;
                }
                slots[centerSlot].invalidate();
            }
            handler.removeCallbacks(cycleRunnable);
            if (running && this.currentPhase == StagePhase.ACTIVE) {
                handler.postDelayed(cycleRunnable, ACTIVE_CYCLE_INTERVAL_MS);
            }
            if (!this.captionOverride.isEmpty() || prevPhase == StagePhase.SUCCESS) {
                updateCaptionText();
            }
        }
    }

    private void glideToNextKindle() {
        for (KindleSilhouetteView sil : slots) {
            sil.animate().cancel();
        }

        final int exitingLeft = leftSlot;
        final int nextLeft = centerSlot;
        final int nextCenter = rightSlot;
        final int incomingRight = stagingSlot;

        leftSlot = nextLeft;
        centerSlot = nextCenter;
        rightSlot = incomingRight;
        stagingSlot = exitingLeft;

        int nextPresetIdx = pickDistinctPresetIndex(
                slotPresetIdx[leftSlot], slotPresetIdx[centerSlot], PRESETS.size(), random);
        slotPresetIdx[rightSlot] = nextPresetIdx;
        KindlePreset rightPreset = PRESETS.get(nextPresetIdx);

        final KindleSilhouetteView exitView = slots[stagingSlot];
        final KindleSilhouetteView leftView = slots[leftSlot];
        final KindleSilhouetteView centerView = slots[centerSlot];
        final KindleSilhouetteView rightView = slots[rightSlot];

        exitView.setScreenOverlayDrawer(null);
        exitView.setElevation(0f);

        leftView.setScreenOverlayDrawer(null);
        leftView.setElevation(0f);

        configureSlotPreset(rightView, rightPreset, false);
        rightView.setVisibility(View.VISIBLE);
        rightView.setTranslationX(dp(122));
        rightView.setTranslationY(dp(8));
        rightView.setScaleX(0.56f);
        rightView.setScaleY(0.56f);
        rightView.setAlpha(0f);
        rightView.setRotation(8f);
        rightView.setElevation(0f);

        centerView.setScreenOverlayDrawer(centerScreenDrawer);
        centerView.setElevation(dp(4));
        centerView.bringToFront();
        checkBadge.bringToFront();

        glidingCenter = true;
        DecelerateInterpolator glideEase = new DecelerateInterpolator(2.1f);
        long dur = 420L;

        exitView.animate()
                .alpha(0f)
                .translationX(-dp(122))
                .translationY(dp(8))
                .scaleX(0.56f)
                .scaleY(0.56f)
                .rotation(-8f)
                .setDuration(260L)
                .setInterpolator(new AccelerateInterpolator(1.3f))
                .setListener(new AnimatorListenerAdapter() {
                    @Override
                    public void onAnimationEnd(Animator animation) {
                        exitView.animate().setListener(null);
                        exitView.setVisibility(View.INVISIBLE);
                    }
                })
                .start();

        float targetSideScale = currentPhase == StagePhase.SUCCESS ? SIDE_SUCCESS_SCALE : SIDE_SCALE;
        float targetSideAlpha = currentPhase == StagePhase.SUCCESS ? SIDE_SUCCESS_ALPHA : SIDE_ALPHA;

        leftView.animate()
                .alpha(targetSideAlpha)
                .translationX(-dp(84))
                .translationY(dp(6))
                .scaleX(targetSideScale)
                .scaleY(targetSideScale)
                .rotation(-SIDE_ROTATION)
                .setDuration(dur)
                .setInterpolator(glideEase)
                .start();

        centerView.animate()
                .alpha(1f)
                .translationX(0f)
                .translationY(floatPhase * dpF(3.5f))
                .scaleX(1f)
                .scaleY(1f)
                .rotation(0f)
                .setDuration(dur)
                .setInterpolator(glideEase)
                .setListener(new AnimatorListenerAdapter() {
                    @Override
                    public void onAnimationEnd(Animator animation) {
                        centerView.animate().setListener(null);
                        glidingCenter = false;
                    }

                    @Override
                    public void onAnimationCancel(Animator animation) {
                        centerView.animate().setListener(null);
                        glidingCenter = false;
                    }
                })
                .start();

        rightView.animate()
                .alpha(targetSideAlpha)
                .translationX(dp(84))
                .translationY(dp(6))
                .scaleX(targetSideScale)
                .scaleY(targetSideScale)
                .rotation(SIDE_ROTATION)
                .setDuration(dur)
                .setInterpolator(glideEase)
                .start();

        KindlePreset cp = PRESETS.get(slotPresetIdx[centerSlot]);
        String profile = KindleShellPalette.resolveProfileId(cp.family, cp.modelCode, "");
        ShellColor sc = KindleShellPalette.resolveColor(profile, cp.colorId);
        backdropView.animateGlowColor(sc.mid);
        updateCaptionTextAnimated();
    }

    private void triggerSuccessCelebration() {
        glidingCenter = false;
        final KindleSilhouetteView front = slots[centerSlot];
        front.animate().cancel();
        front.setScaleX(0.92f);
        front.setScaleY(0.92f);
        front.animate()
                .scaleX(1.06f)
                .scaleY(1.06f)
                .setDuration(240L)
                .setInterpolator(new OvershootInterpolator(1.8f))
                .withEndAction(new Runnable() {
                    @Override
                    public void run() {
                        slots[centerSlot].animate()
                                .scaleX(1f)
                                .scaleY(1f)
                                .setDuration(220L)
                                .setInterpolator(new DecelerateInterpolator(1.6f))
                                .start();
                    }
                })
                .start();

        DecelerateInterpolator sideEase = new DecelerateInterpolator(1.6f);
        slots[leftSlot].animate()
                .alpha(SIDE_SUCCESS_ALPHA)
                .scaleX(SIDE_SUCCESS_SCALE)
                .scaleY(SIDE_SUCCESS_SCALE)
                .setDuration(300L)
                .setInterpolator(sideEase)
                .start();
        slots[rightSlot].animate()
                .alpha(SIDE_SUCCESS_ALPHA)
                .scaleX(SIDE_SUCCESS_SCALE)
                .scaleY(SIDE_SUCCESS_SCALE)
                .setDuration(300L)
                .setInterpolator(sideEase)
                .start();

        if (einkFlashAnim != null) {
            einkFlashAnim.cancel();
        }
        einkFlashFrac = 0f;
        einkFlashAnim = ValueAnimator.ofFloat(0f, 1f);
        einkFlashAnim.setDuration(420L);
        einkFlashAnim.setInterpolator(new LinearInterpolator());
        einkFlashAnim.addUpdateListener(new ValueAnimator.AnimatorUpdateListener() {
            @Override
            public void onAnimationUpdate(ValueAnimator animation) {
                einkFlashFrac = (float) animation.getAnimatedValue();
                slots[centerSlot].invalidate();
            }
        });
        einkFlashAnim.start();

        checkBadge.animate().cancel();
        checkBadge.setVisibility(View.VISIBLE);
        checkBadge.bringToFront();
        checkBadge.setAlpha(0f);
        checkBadge.setScaleX(0.3f);
        checkBadge.setScaleY(0.3f);
        checkBadge.animate()
                .alpha(1f)
                .scaleX(1f)
                .scaleY(1f)
                .setDuration(360L)
                .setInterpolator(new OvershootInterpolator(2.0f))
                .start();
    }

    private void restoreSideSlotsAfterSuccess() {
        DecelerateInterpolator ease = new DecelerateInterpolator(1.6f);
        slots[leftSlot].animate()
                .alpha(SIDE_ALPHA)
                .scaleX(SIDE_SCALE)
                .scaleY(SIDE_SCALE)
                .setDuration(260L)
                .setInterpolator(ease)
                .start();
        slots[rightSlot].animate()
                .alpha(SIDE_ALPHA)
                .scaleX(SIDE_SCALE)
                .scaleY(SIDE_SCALE)
                .setDuration(260L)
                .setInterpolator(ease)
                .start();
    }

    private void hideSuccessBadge() {
        checkBadge.animate().cancel();
        checkBadge.setVisibility(View.GONE);
        checkBadge.setAlpha(0f);
    }

    private void drawCenterScreenCue(Canvas c, RectF r, float rad) {
        float w = r.width();
        float h = r.height();
        if (w <= 4f || h <= 4f) return;

        float cx = r.centerX();
        float cy = r.centerY();

        if (visualCue == VisualCue.SUCCESS) {
            if (einkFlashFrac < 0.34f) {
                cueFillPaint.setColor(0xFF181A1F);
                c.drawRect(r, cueFillPaint);
                return;
            }
            if (einkFlashFrac < 0.56f) {
                cueFillPaint.setColor(0xFFFBF9F4);
                c.drawRect(r, cueFillPaint);
                return;
            }
        }

        // Subtle minimalist E-Ink top status rule
        cueFillPaint.setColor(0x28111827);
        float barH = Math.max(dpF(1.2f), h * 0.028f);
        cueRect.set(r.left + w * 0.14f, r.top + h * 0.10f, r.left + w * 0.44f, r.top + h * 0.10f + barH);
        c.drawRoundRect(cueRect, barH, barH, cueFillPaint);
        cueRect.set(r.right - w * 0.24f, r.top + h * 0.10f, r.right - w * 0.14f, r.top + h * 0.10f + barH);
        c.drawRoundRect(cueRect, barH, barH, cueFillPaint);

        if (visualCue == VisualCue.PACKAGE) {
            // Minimalist toolbox outline
            float bw = w * 0.44f;
            float bh = bw * 0.72f;
            float bx = cx - bw * 0.5f;
            float by = cy - bh * 0.40f;
            cueStrokePaint.setColor(0xB81E293B);
            cueStrokePaint.setStrokeWidth(dpF(1.6f));
            cueRect.set(bx, by, bx + bw, by + bh);
            c.drawRoundRect(cueRect, dpF(2.5f), dpF(2.5f), cueStrokePaint);

            // Briefcase handle on top
            float hw = bw * 0.42f;
            float hh = bh * 0.22f;
            cuePath.reset();
            cuePath.moveTo(cx - hw * 0.5f, by);
            cuePath.lineTo(cx - hw * 0.5f, by - hh);
            cuePath.lineTo(cx + hw * 0.5f, by - hh);
            cuePath.lineTo(cx + hw * 0.5f, by);
            c.drawPath(cuePath, cueStrokePaint);

            // Clasp bar across center
            float claspY = by + bh * 0.40f;
            c.drawLine(bx, claspY, bx + bw, claspY, cueStrokePaint);

            // Subtitle lines beneath toolbox
            cueFillPaint.setColor(0x2A111827);
            cueRect.set(cx - w * 0.26f, by + bh + h * 0.12f, cx + w * 0.26f, by + bh + h * 0.12f + barH);
            c.drawRoundRect(cueRect, barH, barH, cueFillPaint);
            cueRect.set(cx - w * 0.18f, by + bh + h * 0.20f, cx + w * 0.18f, by + bh + h * 0.20f + barH);
            c.drawRoundRect(cueRect, barH, barH, cueFillPaint);
        } else if (visualCue == VisualCue.USB) {
            // Minimalist USB cable plug & upward energy pulses from bottom edge
            float plugW = w * 0.22f;
            float plugH = h * 0.14f;
            float plugTop = cy + h * 0.08f;
            cueStrokePaint.setColor(0xBF1E293B);
            cueStrokePaint.setStrokeWidth(dpF(1.6f));
            cueRect.set(cx - plugW * 0.5f, plugTop, cx + plugW * 0.5f, plugTop + plugH);
            c.drawRoundRect(cueRect, dpF(2f), dpF(2f), cueStrokePaint);
            // Tip
            float tipW = plugW * 0.55f;
            cueRect.set(cx - tipW * 0.5f, plugTop - plugH * 0.45f, cx + tipW * 0.5f, plugTop);
            c.drawRoundRect(cueRect, dpF(1f), dpF(1f), cueStrokePaint);
            // Cable stem to bottom of screen
            c.drawLine(cx, plugTop + plugH, cx, r.bottom - h * 0.05f, cueStrokePaint);

            // Upward ascending energy pulses inside screen
            for (int i = 0; i < 3; i++) {
                float t = (cueTime + i * 0.333f) % 1f;
                float py = (plugTop - dpF(5f)) - t * (h * 0.32f);
                float alphaF = t < 0.2f ? (t / 0.2f) : (1f - t) / 0.8f;
                int a = Math.max(0, Math.min(220, Math.round(alphaF * 220)));
                cueFillPaint.setColor(Color.argb(a, Color.red(cOk), Color.green(cOk), Color.blue(cOk)));
                c.drawCircle(cx, py, dpF(2.1f), cueFillPaint);
            }
        } else if (visualCue == VisualCue.KOREADER) {
            // Wireless expanding concentric arcs
            float originY = cy + h * 0.14f;
            cueFillPaint.setColor(cOk);
            c.drawCircle(cx, originY, dpF(2.4f), cueFillPaint);

            cueStrokePaint.setStrokeWidth(dpF(1.7f));
            for (int i = 0; i < 3; i++) {
                float t = (cueTime + i * 0.333f) % 1f;
                float arcR = dpF(6f) + t * (w * 0.34f);
                float alphaF = t < 0.15f ? (t / 0.15f) : (1f - t) / 0.85f;
                int a = Math.max(0, Math.min(220, Math.round(alphaF * 215)));
                cueStrokePaint.setColor(Color.argb(a, Color.red(cOk), Color.green(cOk), Color.blue(cOk)));
                cueRect.set(cx - arcR, originY - arcR, cx + arcR, originY + arcR);
                c.drawArc(cueRect, -135f, 90f, false, cueStrokePaint);
            }

            cueFillPaint.setColor(0x28111827);
            cueRect.set(cx - w * 0.24f, originY + h * 0.12f, cx + w * 0.24f, originY + h * 0.12f + barH);
            c.drawRoundRect(cueRect, barH, barH, cueFillPaint);
        } else if (visualCue == VisualCue.KTERM) {
            // Minimalist dark terminal bezel inside screen with blinking >_ prompt
            float tw = w * 0.72f;
            float th = h * 0.44f;
            float tx = cx - tw * 0.5f;
            float ty = cy - th * 0.54f;
            cueFillPaint.setColor(0xE8181A1F);
            cueRect.set(tx, ty, tx + tw, ty + th);
            c.drawRoundRect(cueRect, dpF(2.5f), dpF(2.5f), cueFillPaint);

            // > chevron
            float pLeft = tx + tw * 0.16f;
            float pMidY = ty + th * 0.42f;
            float chevW = tw * 0.14f;
            float chevH = th * 0.18f;
            cueStrokePaint.setColor(cOk);
            cueStrokePaint.setStrokeWidth(dpF(1.6f));
            cuePath.reset();
            cuePath.moveTo(pLeft, pMidY - chevH * 0.5f);
            cuePath.lineTo(pLeft + chevW, pMidY);
            cuePath.lineTo(pLeft, pMidY + chevH * 0.5f);
            c.drawPath(cuePath, cueStrokePaint);

            // Blinking _ cursor bar
            boolean cursorOn = ((int) (cueTime * 4f)) % 2 == 0;
            if (cursorOn) {
                cueFillPaint.setColor(0xFFF3F4F6);
                float curX = pLeft + chevW + tw * 0.08f;
                cueRect.set(curX, pMidY + chevH * 0.28f, curX + tw * 0.18f, pMidY + chevH * 0.58f);
                c.drawRect(cueRect, cueFillPaint);
            }

            // Subtle shell line below cursor
            cueFillPaint.setColor(0x52FFFFFF);
            cueRect.set(pLeft, ty + th * 0.72f, tx + tw * 0.78f, ty + th * 0.72f + barH);
            c.drawRoundRect(cueRect, barH, barH, cueFillPaint);

            // Faint E-Ink caption bar below card
            cueFillPaint.setColor(0x28111827);
            cueRect.set(cx - w * 0.26f, ty + th + h * 0.12f, cx + w * 0.26f, ty + th + h * 0.12f + barH);
            c.drawRoundRect(cueRect, barH, barH, cueFillPaint);
        } else if (visualCue == VisualCue.INSTALLING) {
            // 3 E-Ink lines + live progress bar synced with percentage
            cueFillPaint.setColor(0x36111827);
            cueRect.set(r.left + w * 0.16f, cy - h * 0.22f, r.left + w * 0.64f, cy - h * 0.22f + barH * 1.1f);
            c.drawRoundRect(cueRect, barH, barH, cueFillPaint);

            cueFillPaint.setColor(0x22111827);
            cueRect.set(r.left + w * 0.16f, cy - h * 0.13f, r.right - w * 0.16f, cy - h * 0.13f + barH);
            c.drawRoundRect(cueRect, barH, barH, cueFillPaint);

            float trackW = w * 0.68f;
            float trackH = dpF(5.5f);
            float trackL = cx - trackW * 0.5f;
            float trackT = cy + h * 0.02f;
            cueFillPaint.setColor(0x20111827);
            cueRect.set(trackL, trackT, trackL + trackW, trackT + trackH);
            c.drawRoundRect(cueRect, trackH * 0.5f, trackH * 0.5f, cueFillPaint);

            float frac = Math.max(0.08f, Math.min(1f, currentProgressPct / 100f));
            cueFillPaint.setColor(cOk);
            cueRect.set(trackL, trackT, trackL + trackW * frac, trackT + trackH);
            c.drawRoundRect(cueRect, trackH * 0.5f, trackH * 0.5f, cueFillPaint);

            cueFillPaint.setColor(0x20111827);
            cueRect.set(cx - w * 0.22f, trackT + trackH + h * 0.11f, cx + w * 0.22f, trackT + trackH + h * 0.11f + barH);
            c.drawRoundRect(cueRect, barH, barH, cueFillPaint);
        } else {
            // VisualCue.SUCCESS after E-Ink flash settles: bold green check circle + clean lines
            float cr = w * 0.20f;
            cueFillPaint.setColor(cOk);
            c.drawCircle(cx, cy - h * 0.04f, cr, cueFillPaint);

            cueStrokePaint.setColor(Color.WHITE);
            cueStrokePaint.setStrokeWidth(dpF(2.1f));
            float ckY = cy - h * 0.04f;
            cuePath.reset();
            cuePath.moveTo(cx - cr * 0.42f, ckY + cr * 0.02f);
            cuePath.lineTo(cx - cr * 0.10f, ckY + cr * 0.34f);
            cuePath.lineTo(cx + cr * 0.46f, ckY - cr * 0.28f);
            c.drawPath(cuePath, cueStrokePaint);

            cueFillPaint.setColor(0x30111827);
            cueRect.set(cx - w * 0.26f, cy + cr + h * 0.10f, cx + w * 0.26f, cy + cr + h * 0.10f + barH);
            c.drawRoundRect(cueRect, barH, barH, cueFillPaint);
            cueRect.set(cx - w * 0.17f, cy + cr + h * 0.18f, cx + w * 0.17f, cy + cr + h * 0.18f + barH);
            c.drawRoundRect(cueRect, barH, barH, cueFillPaint);
        }
    }

    private void updateCaptionText() {
        if (currentPhase == StagePhase.SUCCESS) {
            captionPill.setText(captionOverride.isEmpty() ? "已就绪 · 正在自动连接" : captionOverride);
            captionPill.setTextColor(cOk);
        } else if (!captionOverride.isEmpty()) {
            captionPill.setText(captionOverride);
            captionPill.setTextColor(cMuted);
        } else {
            captionPill.setText(PRESETS.get(slotPresetIdx[centerSlot]).label);
            captionPill.setTextColor(cMuted);
        }
    }

    private void updateCaptionTextAnimated() {
        if (currentPhase == StagePhase.SUCCESS || !captionOverride.isEmpty()) {
            updateCaptionText();
            return;
        }
        captionPill.animate().cancel();
        captionPill.animate().alpha(0.35f).setDuration(120L).withEndAction(new Runnable() {
            @Override
            public void run() {
                updateCaptionText();
                captionPill.animate().alpha(1f).setDuration(200L).start();
            }
        }).start();
    }

    private int dp(int v) {
        return Math.round(v * getResources().getDisplayMetrics().density);
    }

    private float dpF(float v) {
        return v * getResources().getDisplayMetrics().density;
    }

    private static final class StageBackdropView extends View {
        private final boolean dark;
        private final int cOk;

        private final Paint glowPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
        private final Paint shadowPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
        private final Paint trackPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
        private final Paint dashPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
        private final Paint arcPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
        private final Paint wavePaint = new Paint(Paint.ANTI_ALIAS_FLAG);
        private final RectF ringRect = new RectF();
        private final RectF shadowOvalRect = new RectF();
        private final ArgbEvaluator argbEvaluator = new ArgbEvaluator();

        private int glowColor = Color.parseColor("#96B186");
        private float floatPhase = 0f;
        private float breathFraction = 0f;
        private float orbitAngle = 0f;
        private float animatedProgress = 0f;
        private float successWave = 0f;
        private StagePhase phase = StagePhase.WAITING;

        private ValueAnimator orbitAnim;
        private ValueAnimator progressAnim;
        private ValueAnimator glowAnim;
        private ValueAnimator waveAnim;

        StageBackdropView(Context ctx, boolean dark, int cOk, int cBorder) {
            super(ctx);
            this.dark = dark;
            this.cOk = cOk;

            trackPaint.setStyle(Paint.Style.STROKE);
            trackPaint.setStrokeWidth(dpF(ctx, 2.5f));
            trackPaint.setColor(dark ? 0x22FFFFFF : 0x160F172A);

            dashPaint.setStyle(Paint.Style.STROKE);
            dashPaint.setStrokeWidth(dpF(ctx, 1.5f));
            dashPaint.setPathEffect(new DashPathEffect(new float[]{dpF(ctx, 6), dpF(ctx, 6)}, 0));
            dashPaint.setColor(dark ? 0x38FFFFFF : 0x280F172A);

            arcPaint.setStyle(Paint.Style.STROKE);
            arcPaint.setStrokeCap(Paint.Cap.ROUND);
            arcPaint.setStrokeWidth(dpF(ctx, 3.2f));
            arcPaint.setColor(cOk);

            wavePaint.setStyle(Paint.Style.STROKE);
            wavePaint.setStrokeWidth(dpF(ctx, 2.5f));
            wavePaint.setColor(cOk);

            shadowPaint.setStyle(Paint.Style.FILL);
        }

        void setFloatPhase(float phase) {
            this.floatPhase = Math.max(-1f, Math.min(1f, phase));
            invalidate();
        }

        void startLoop() {
            if (orbitAnim == null) {
                orbitAnim = ValueAnimator.ofFloat(0f, 360f);
                orbitAnim.setDuration(12000L);
                orbitAnim.setRepeatCount(ValueAnimator.INFINITE);
                orbitAnim.setInterpolator(new LinearInterpolator());
                orbitAnim.addUpdateListener(new ValueAnimator.AnimatorUpdateListener() {
                    @Override
                    public void onAnimationUpdate(ValueAnimator animation) {
                        orbitAngle = (float) animation.getAnimatedValue();
                        breathFraction = 0.5f + 0.5f * (float) Math.sin(Math.toRadians(orbitAngle * 3.0));
                        invalidate();
                    }
                });
            }
            if (!orbitAnim.isStarted()) {
                orbitAnim.start();
            }
        }

        void stopLoop() {
            if (orbitAnim != null) {
                orbitAnim.cancel();
                orbitAnim = null;
            }
            if (progressAnim != null) {
                progressAnim.cancel();
                progressAnim = null;
            }
            if (glowAnim != null) {
                glowAnim.cancel();
                glowAnim = null;
            }
            if (waveAnim != null) {
                waveAnim.cancel();
                waveAnim = null;
            }
        }

        void setPhaseAndProgress(StagePhase nextPhase, int targetPct) {
            StagePhase prev = this.phase;
            this.phase = nextPhase;
            if (progressAnim != null) progressAnim.cancel();
            float target = nextPhase == StagePhase.SUCCESS ? 100f : Math.max(0f, Math.min(100f, targetPct));
            progressAnim = ValueAnimator.ofFloat(animatedProgress, target);
            progressAnim.setDuration(340L);
            progressAnim.setInterpolator(new DecelerateInterpolator(1.6f));
            progressAnim.addUpdateListener(new ValueAnimator.AnimatorUpdateListener() {
                @Override
                public void onAnimationUpdate(ValueAnimator animation) {
                    animatedProgress = (float) animation.getAnimatedValue();
                    invalidate();
                }
            });
            progressAnim.start();

            if (nextPhase == StagePhase.SUCCESS && prev != StagePhase.SUCCESS) {
                if (waveAnim != null) waveAnim.cancel();
                waveAnim = ValueAnimator.ofFloat(0f, 1f);
                waveAnim.setDuration(720L);
                waveAnim.setInterpolator(new DecelerateInterpolator(1.8f));
                waveAnim.addUpdateListener(new ValueAnimator.AnimatorUpdateListener() {
                    @Override
                    public void onAnimationUpdate(ValueAnimator animation) {
                        successWave = (float) animation.getAnimatedValue();
                        invalidate();
                    }
                });
                waveAnim.start();
            }
            invalidate();
        }

        void animateGlowColor(int targetColor) {
            if (glowAnim != null) glowAnim.cancel();
            final int startColor = this.glowColor;
            glowAnim = ValueAnimator.ofFloat(0f, 1f);
            glowAnim.setDuration(420L);
            glowAnim.addUpdateListener(new ValueAnimator.AnimatorUpdateListener() {
                @Override
                public void onAnimationUpdate(ValueAnimator animation) {
                    float f = (float) animation.getAnimatedValue();
                    glowColor = (int) argbEvaluator.evaluate(f, startColor, targetColor);
                    invalidate();
                }
            });
            glowAnim.start();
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
            float baseRadius = Math.min(w, h) * 0.41f;

            // Ambient radial glow tinted by center Kindle shell color
            float glowRadius = baseRadius * (1.08f + 0.08f * breathFraction);
            int baseColor = phase == StagePhase.SUCCESS ? cOk : glowColor;
            int alphaHi = dark ? 0x42 : 0x34;
            int c0 = Color.argb(alphaHi, Color.red(baseColor), Color.green(baseColor), Color.blue(baseColor));
            int c1 = Color.argb(0, Color.red(baseColor), Color.green(baseColor), Color.blue(baseColor));
            glowPaint.setShader(new RadialGradient(cx, cy, glowRadius, c0, c1, Shader.TileMode.CLAMP));
            canvas.drawCircle(cx, cy, glowRadius, glowPaint);

            // Dynamic elliptical ground shadow underneath floating center Kindle
            float norm = 0.5f + 0.5f * floatPhase; // 0 when high (-1), 1 when low (+1)
            float shadowCy = cy + dpF(ctx, 64f);
            float shadowRx = dpF(ctx, 32f + 7f * norm);
            float shadowRy = dpF(ctx, 4.2f + 1.4f * norm);
            int shadowMaxAlpha = dark ? Math.round(52 + 28 * norm) : Math.round(24 + 18 * norm);
            int sc0 = Color.argb(shadowMaxAlpha, 15, 23, 42);
            int sc1 = Color.argb(0, 15, 23, 42);
            shadowPaint.setShader(new RadialGradient(cx, shadowCy, shadowRx, sc0, sc1, Shader.TileMode.CLAMP));
            shadowOvalRect.set(cx - shadowRx, shadowCy - shadowRy, cx + shadowRx, shadowCy + shadowRy);
            canvas.save();
            canvas.scale(1f, shadowRy / shadowRx, cx, shadowCy);
            canvas.drawCircle(cx, shadowCy, shadowRx, shadowPaint);
            canvas.restore();
            shadowPaint.setShader(null);

            float ringR = baseRadius * 0.94f;
            ringRect.set(cx - ringR, cy - ringR, cx + ringR, cy + ringR);

            if (phase == StagePhase.WAITING) {
                canvas.save();
                canvas.rotate(orbitAngle, cx, cy);
                canvas.drawCircle(cx, cy, ringR, dashPaint);
                canvas.restore();
                float sweep = Math.max(0f, Math.min(360f, animatedProgress * 3.6f));
                if (sweep > 0.5f) {
                    canvas.drawArc(ringRect, -90f, sweep, false, arcPaint);
                }
            } else {
                canvas.drawCircle(cx, cy, ringR, trackPaint);
                float sweep = Math.max(0f, Math.min(360f, animatedProgress * 3.6f));
                if (sweep > 0.5f) {
                    canvas.drawArc(ringRect, -90f, sweep, false, arcPaint);
                }
            }

            if (phase == StagePhase.SUCCESS && successWave > 0f && successWave < 1f) {
                float wr = ringR + dpF(ctx, 28f) * successWave;
                wavePaint.setAlpha((int) ((1f - successWave) * 165));
                canvas.drawCircle(cx, cy, wr, wavePaint);
            }
        }

        private static float dpF(Context ctx, float v) {
            return v * ctx.getResources().getDisplayMetrics().density;
        }
    }
}
