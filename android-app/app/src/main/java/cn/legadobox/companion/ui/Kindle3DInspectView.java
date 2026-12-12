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
import java.util.Locale;

/**
 * Interactive 360-degree 3D Kindle hardware inspection view with momentum spin,
 * auto-return to initial pose, and trajectory-matched enter/exit transitions.
 */
public final class Kindle3DInspectView extends View {
    public enum RearBranding {
        KINDLE_LEGACY,
        AMAZON_SMILE,
        SMILE_ONLY,
        SMILE_IRIDESCENT,
        KINDLE_MODERN
    }

    public enum RearArchitecture {
        VOYAGE_FACETED,
        OASIS_WEDGE,
        SCRIBE_FLAT_FEET,
        REPAIRABLE_SEAM,
        STANDARD_CONTOURED
    }

    public enum RearFinish {
        MAGNESIUM_FACETED,
        METALLIC_ANODIZED,
        MATTE_SOFT_TOUCH
    }

    public enum PortType {
        USB_C,
        MICRO_USB
    }

    public enum PowerLocation {
        // Upper-left when viewing the back directly (behind upper-right of front screen).
        REAR_UPPER_LEFT,
        TOP_GRIP,
        LEFT_SPINE,
        RIGHT_UPPER_SIDE,
        BOTTOM
    }

    public static final class RearProfile {
        public final RearBranding branding;
        public final RearArchitecture architecture;
        public final RearFinish finish;
        public final PortType portType;
        public final PowerLocation powerLocation;
        public final boolean hasOasisPogoPins;
        public final boolean hasCornerFeet;
        public final boolean hasClassicRegulatoryEtch;

        public RearProfile(
                RearBranding branding,
                RearArchitecture architecture,
                RearFinish finish,
                PortType portType,
                PowerLocation powerLocation,
                boolean hasOasisPogoPins,
                boolean hasCornerFeet,
                boolean hasClassicRegulatoryEtch
        ) {
            this.branding = branding;
            this.architecture = architecture;
            this.finish = finish;
            this.portType = portType;
            this.powerLocation = powerLocation;
            this.hasOasisPogoPins = hasOasisPogoPins;
            this.hasCornerFeet = hasCornerFeet;
            this.hasClassicRegulatoryEtch = hasClassicRegulatoryEtch;
        }
    }

    public static RearProfile resolveRearProfile(String family, String modelCode, String modelName, String shellColorId) {
        String fam = family != null ? family.trim().toLowerCase(Locale.ROOT) : "";
        String code = modelCode != null ? modelCode.trim().toUpperCase(Locale.ROOT) : "";
        String name = modelName != null ? modelName.trim().toLowerCase(Locale.ROOT) : "";
        String cid = shellColorId != null ? shellColorId.trim().toLowerCase(Locale.ROOT) : "";

        boolean isVoyage = "voyage".equals(fam) || "KV".equals(code) || name.contains("voyage");
        boolean isOasis = "oasis".equals(fam) || code.startsWith("KO") || name.contains("oasis");
        boolean isOasis1 = "KOA1".equals(code) || "KO1".equals(code) || name.contains("oasis 1");
        boolean isScribe = "scribe".equals(fam) || code.startsWith("KS") || name.contains("scribe");
        boolean isScribeColorsoft = "KSCS".equals(code) || (isScribe && name.contains("colorsoft"));
        boolean isScribeUltraThin = "KS3".equals(code) || "KSCS".equals(code)
                || name.contains("scribe 2025") || name.contains("scribe (2025)");
        boolean isColorsoft = "colorsoft".equals(fam) || "KCS".equals(code)
                || (!isScribe && name.contains("colorsoft"));
        boolean isKt7 = "basic2026".equals(fam) || "KT7".equals(code)
                || name.contains("kt7") || name.contains("2026");
        boolean isPw7 = "PW7".equals(code) || name.contains("paperwhite 7");
        boolean isLegacyKindle = "PW1".equals(code) || "KT".equals(code)
                || name.contains("paperwhite 1") || name.contains("kindle touch");
        boolean isAmazonSmileStandard = "PW2".equals(code) || "PW3".equals(code) || "PW4".equals(code)
                || "KT2".equals(code) || "KT3".equals(code)
                || name.contains("paperwhite 2") || name.contains("paperwhite 3") || name.contains("paperwhite 4")
                || name.contains("7代") || name.contains("8代");
        boolean isMicroUsbClassic = isVoyage || isOasis || isLegacyKindle || isAmazonSmileStandard
                || "KT4".equals(code) || name.contains("青春版 (10代)");

        RearBranding branding;
        if (isLegacyKindle) {
            branding = RearBranding.KINDLE_LEGACY;
        } else if (isKt7 || isPw7) {
            branding = RearBranding.KINDLE_MODERN;
        } else if (isColorsoft || isScribeColorsoft) {
            branding = RearBranding.SMILE_IRIDESCENT;
        } else if (isVoyage || isOasis || isAmazonSmileStandard) {
            branding = RearBranding.AMAZON_SMILE;
        } else {
            branding = RearBranding.SMILE_ONLY;
        }

        RearArchitecture architecture;
        if (isVoyage) {
            architecture = RearArchitecture.VOYAGE_FACETED;
        } else if (isOasis) {
            architecture = RearArchitecture.OASIS_WEDGE;
        } else if (isScribe) {
            architecture = RearArchitecture.SCRIBE_FLAT_FEET;
        } else if (isKt7) {
            architecture = RearArchitecture.REPAIRABLE_SEAM;
        } else {
            architecture = RearArchitecture.STANDARD_CONTOURED;
        }

        RearFinish finish;
        if (isVoyage) {
            finish = RearFinish.MAGNESIUM_FACETED;
        } else if ((isOasis && !isOasis1)
                || isScribe
                || ("PW6".equals(code) && (cid.isEmpty() || cid.startsWith("m_")))
                || (isColorsoft && (cid.isEmpty() || cid.startsWith("m_")))
                || (isKt7 && (cid.isEmpty() || "alpine_sky".equals(cid) || "seaglass".equals(cid)))
                || isPw7) {
            finish = RearFinish.METALLIC_ANODIZED;
        } else {
            finish = RearFinish.MATTE_SOFT_TOUCH;
        }

        PortType portType = isMicroUsbClassic ? PortType.MICRO_USB : PortType.USB_C;

        PowerLocation powerLocation;
        if (isVoyage) {
            powerLocation = PowerLocation.REAR_UPPER_LEFT;
        } else if (isOasis) {
            powerLocation = PowerLocation.TOP_GRIP;
        } else if (isScribe) {
            powerLocation = PowerLocation.LEFT_SPINE;
        } else if (isKt7 || isPw7) {
            powerLocation = PowerLocation.RIGHT_UPPER_SIDE;
        } else {
            powerLocation = PowerLocation.BOTTOM;
        }

        boolean hasOasisPogoPins = isOasis1;
        boolean hasCornerFeet = isScribe && !isScribeUltraThin;
        boolean hasClassicRegulatoryEtch = isVoyage || isOasis || isLegacyKindle
                || isAmazonSmileStandard || "KT4".equals(code);

        return new RearProfile(
                branding,
                architecture,
                finish,
                portType,
                powerLocation,
                hasOasisPogoPins,
                hasCornerFeet,
                hasClassicRegulatoryEtch
        );
    }

    public static final class HardwareSpec {
        public final float aspect;
        public final float relativeScale;
        public final float cornerRadiusRatio;
        public final float bezelLeft;
        public final float bezelRight;
        public final float bezelTop;
        public final float bezelBottom;
        public final boolean recessedScreen;
        public final boolean blackFrontGlass;
        public final boolean hasFrontKindleLogo;
        public final boolean hasScribeSpineLine;
        public final String realRegulatoryModelNo;
        public final float halfDepthDp;
        public final boolean flatBack;
        public final boolean raisedFrontSurround;

        public HardwareSpec(
                float aspect,
                float relativeScale,
                float cornerRadiusRatio,
                float bezelLeft,
                float bezelRight,
                float bezelTop,
                float bezelBottom,
                boolean recessedScreen,
                boolean blackFrontGlass,
                boolean hasFrontKindleLogo,
                boolean hasScribeSpineLine,
                String realRegulatoryModelNo,
                float halfDepthDp,
                boolean flatBack,
                boolean raisedFrontSurround
        ) {
            this.aspect = aspect;
            this.relativeScale = relativeScale;
            this.cornerRadiusRatio = cornerRadiusRatio;
            this.bezelLeft = bezelLeft;
            this.bezelRight = bezelRight;
            this.bezelTop = bezelTop;
            this.bezelBottom = bezelBottom;
            this.recessedScreen = recessedScreen;
            this.blackFrontGlass = blackFrontGlass;
            this.hasFrontKindleLogo = hasFrontKindleLogo;
            this.hasScribeSpineLine = hasScribeSpineLine;
            this.realRegulatoryModelNo = realRegulatoryModelNo;
            this.halfDepthDp = halfDepthDp;
            this.flatBack = flatBack;
            this.raisedFrontSurround = raisedFrontSurround;
        }
    }

    public static HardwareSpec resolveHardwareSpec(String family, String modelCode, String modelName, String shellColorId) {
        String fam = family != null ? family.trim().toLowerCase(Locale.ROOT) : "";
        String code = modelCode != null ? modelCode.trim().toUpperCase(Locale.ROOT) : "";
        String name = modelName != null ? modelName.trim().toLowerCase(Locale.ROOT) : "";
        String cid = shellColorId != null ? shellColorId.trim().toLowerCase(Locale.ROOT) : "";
        String profileId = KindleShellPalette.resolveProfileId(fam, code, name);
        boolean isWhiteMat = KindleShellPalette.resolveColor(profileId, cid).whiteMat;

        if ("KOA1".equals(code) || "KO1".equals(code) || name.contains("oasis 1")) {
            return new HardwareSpec(0.853f, 0.80f, 0.060f, 0.062f, 0.195f, 0.065f, 0.065f, false, true, false, false, "", 4.2f, false, false);
        }
        if ("oasis".equals(fam) || code.startsWith("KO") || name.contains("oasis")) {
            String reg = "KOA2".equals(code) ? "CW24WI" : "S8IN4O";
            return new HardwareSpec(0.887f, 0.88f, 0.058f, 0.056f, 0.184f, 0.053f, 0.053f, false, true, false, false, reg, 4.2f, false, false);
        }
        if ("KS3".equals(code) || "KSCS".equals(code) || name.contains("scribe 2025") || name.contains("scribe (2025)") || (name.contains("scribe") && name.contains("colorsoft"))) {
            return new HardwareSpec(0.771f, 1.06f, 0.062f, 0.055f, 0.055f, 0.043f, 0.043f, false, !isWhiteMat, false, false, "", 3.4f, true, false);
        }
        if ("scribe".equals(fam) || code.startsWith("KS") || name.contains("scribe")) {
            return new HardwareSpec(0.852f, 1.03f, 0.066f, 0.142f, 0.065f, 0.049f, 0.049f, false, !isWhiteMat, false, true, "", 3.7f, true, false);
        }
        if ("voyage".equals(fam) || "KV".equals(code) || name.contains("voyage")) {
            return new HardwareSpec(0.710f, 0.83f, 0.068f, 0.106f, 0.106f, 0.098f, 0.146f, false, true, true, false, "", 4.6f, false, false);
        }
        if ("colorsoft".equals(fam) || "KCS".equals(code) || "PW6".equals(code) || "PW7".equals(code)
                || name.contains("colorsoft") || name.contains("paperwhite 6") || name.contains("paperwhite 7")) {
            return new HardwareSpec(0.722f, 0.92f, 0.118f, 0.081f, 0.081f, 0.072f, 0.123f, false, true, true, false, "", 5.0f, false, false);
        }
        if ("PW5".equals(code) || "PW5SE".equals(code) || name.contains("paperwhite 5")) {
            return new HardwareSpec(0.715f, 0.90f, 0.118f, 0.084f, 0.084f, 0.078f, 0.129f, false, true, true, false, "", 5.2f, false, false);
        }
        if ("PW4".equals(code) || name.contains("paperwhite 4")) {
            return new HardwareSpec(0.695f, 0.84f, 0.098f, 0.109f, 0.109f, 0.105f, 0.162f, false, true, true, false, "PQ94WIF", 5.2f, false, false);
        }
        if ("PW1".equals(code) || "PW2".equals(code) || "PW3".equals(code)
                || "paperwhite".equals(fam) || code.startsWith("PW") || name.contains("paperwhite")) {
            String reg = "PW1".equals(code) ? "EY21" : "DP75SDI";
            return new HardwareSpec(0.692f, 0.85f, 0.095f, 0.113f, 0.113f, 0.110f, 0.165f, true, false, true, false, reg, 5.8f, false, false);
        }
        if ("basic2026".equals(fam) || "KT7".equals(code) || name.contains("kt7") || name.contains("2026")) {
            return new HardwareSpec(0.707f, 0.80f, 0.125f, 0.080f, 0.080f, 0.082f, 0.133f, false, false, true, false, "RS23CV", 4.3f, true, true);
        }
        if ("KT".equals(code) || "KT2".equals(code) || "KT3".equals(code) || "KT4".equals(code)
                || name.contains("kindle touch") || name.contains("7代") || name.contains("8代") || name.contains("青春版 (10代)")) {
            String reg = "KT".equals(code) ? "D01200" : ("KT2".equals(code) ? "WP63GW" : ("KT3".equals(code) ? "SY69JL" : ""));
            return new HardwareSpec(0.706f, 0.82f, 0.096f, 0.099f, 0.099f, 0.090f, 0.145f, true, false, true, false, reg, 5.8f, false, false);
        }
        return new HardwareSpec(0.688f, 0.80f, 0.086f, 0.082f, 0.082f, 0.060f, 0.162f, true, false, true, false, "", 5.2f, false, false);
    }

    public static float computeDepthFade(float expandProgress) {
        if (expandProgress <= 0f) return 0f;
        if (expandProgress >= 0.28f) return 1f;
        float t = expandProgress / 0.28f;
        return t * t * (3f - 2f * t);
    }

    public static float computeContouredSliceInsetDp(float uFrontToBack, boolean flatBack) {
        if (flatBack) return 0f;
        float u = Math.max(0f, Math.min(1f, uFrontToBack));
        if (u <= 0.22f) {
            float t = 1f - (u / 0.22f);
            return 0.45f * t * t;
        }
        float t = (u - 0.22f) / 0.78f;
        return 4.2f * (1f - (float) Math.sqrt(Math.max(0f, 1f - t * t)));
    }

    public static float computeBackFacetShade(float[] rotMat, float nxBack, float nyBack, float nzBack) {
        if (rotMat == null || rotMat.length < 9) return 0.5f;
        float nxD = -nxBack;
        float nyD = nyBack;
        float nzD = nzBack;
        float sx = rotMat[0] * nxD + rotMat[1] * nyD + rotMat[2] * nzD;
        float sy = rotMat[3] * nxD + rotMat[4] * nyD + rotMat[5] * nzD;
        float sz = rotMat[6] * nxD + rotMat[7] * nyD + rotMat[8] * nzD;
        float key = Math.max(0f, sx * -0.3198f + sy * -0.4197f + sz * -0.8494f);
        float fill = Math.max(0f, sx * 0.4528f + sy * 0.2516f + sz * -0.8554f);
        float shade = 0.12f + 0.76f * key + 0.22f * fill;
        return Math.max(0f, Math.min(1f, shade));
    }

    private static final int CHASSIS_SLICES = 18;
    private static final int OASIS_THIN_SLICES = 10;
    private static final int OASIS_GRIP_SLICES = 10;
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
    private final Paint brandWordmarkPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final Paint microEtchPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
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
    private final Path bodyClipPath = new Path();
    private final Path facetPath = new Path();
    private final Path logoPath = new Path();
    private final Path ridgePath = new Path();
    private final Path slicePath = new Path();
    private final float[] cornerRadii = new float[8];

    private String family = "";
    private String modelCode = "";
    private String modelName = "";
    private String shellColorId = "";
    private ShellColor shellColor = null;
    private RearProfile rearProfile = resolveRearProfile("", "", "", "");
    private HardwareSpec hardwareSpec = resolveHardwareSpec("", "", "", "");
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

        textPaint.setTypeface(Typeface.create("sans-serif-medium", Typeface.NORMAL));
        textPaint.setTextAlign(Paint.Align.CENTER);
        textPaint.setLetterSpacing(0.05f);
        textPaint.setTextScaleX(0.96f);

        backTextPaint.setTypeface(Typeface.create(Typeface.SANS_SERIF, Typeface.NORMAL));
        backTextPaint.setTextAlign(Paint.Align.CENTER);
        backTextPaint.setLetterSpacing(0.06f);

        brandWordmarkPaint.setTypeface(Typeface.create(Typeface.SANS_SERIF, Typeface.BOLD));
        brandWordmarkPaint.setTextAlign(Paint.Align.CENTER);
        brandWordmarkPaint.setLetterSpacing(-0.03f);

        microEtchPaint.setTypeface(Typeface.create(Typeface.SANS_SERIF, Typeface.NORMAL));
        microEtchPaint.setTextAlign(Paint.Align.CENTER);
        microEtchPaint.setLetterSpacing(0.05f);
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

        this.rearProfile = resolveRearProfile(this.family, this.modelCode, this.modelName, this.shellColorId);
        this.hardwareSpec = resolveHardwareSpec(this.family, this.modelCode, this.modelName, this.shellColorId);

        isOasis = rearProfile.architecture == RearArchitecture.OASIS_WEDGE;
        isScribe = rearProfile.architecture == RearArchitecture.SCRIBE_FLAT_FEET;
        isVoyage = rearProfile.architecture == RearArchitecture.VOYAGE_FACETED;
        isColorsoft = "colorsoft".equals(this.family) || this.modelCode.startsWith("KC");
        isBasicRecessed = hardwareSpec.recessedScreen;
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
                invalidate();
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

        // Aspect ratio & relative physical footprint matching real Kindle hardware
        float aspect = hardwareSpec.aspect;
        float baseMaxW = Math.min(vw * 0.64f, dp(256f)) * hardwareSpec.relativeScale;
        float baseMaxH = Math.min(vh * 0.54f, dp(352f)) * hardwareSpec.relativeScale;
        float maxW = Math.min(vw * 0.72f, baseMaxW);
        float maxH = Math.min(vh * 0.58f, baseMaxH);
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
            float srcScale = Math.max(0.05f, Math.min(srcAnchorRect.width() / targetW, srcAnchorRect.height() / targetH));
            curCx = srcCx + (dstCx - srcCx) * expandProgress;
            curCy = srcCy + (dstCy - srcCy) * expandProgress;
            curScale = srcScale + (1f - srcScale) * expandProgress;
        }

        float depthFade = hasSourceAnchor ? computeDepthFade(expandProgress) : 1f;
        float viewAlpha = (!online && hasSourceAnchor && expandProgress < 0.28f)
                ? (0.88f + 0.12f * (expandProgress / 0.28f))
                : 1f;
        if (Math.abs(getAlpha() - viewAlpha) > 0.002f) {
            setAlpha(viewAlpha);
        }

        bodyRect.set(
                dstCx - targetW * 0.5f,
                dstCy - targetH * 0.5f,
                dstCx + targetW * 0.5f,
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
        float bodyRadius = Math.min(bw, bh) * hardwareSpec.cornerRadiusRatio;
        float halfDepth = dp(hardwareSpec.halfDepthDp) * depthFade;

        ShellColor sc = shellColor != null
                ? shellColor
                : KindleShellPalette.resolveColor(
                        KindleShellPalette.resolveProfileId(family, modelCode, modelName), shellColorId);

        if (rearProfile.architecture == RearArchitecture.OASIS_WEDGE) {
            float thinHalfDepth = dp(1.8f) * depthFade;
            float gripBackZ = thinHalfDepth + dp(4.0f) * depthFade;
            if (frontVisible) {
                if (depthFade > 0.02f) {
                    for (int i = 0; i < OASIS_GRIP_SLICES; i++) {
                        float frac = (float) i / (OASIS_GRIP_SLICES - 1);
                        float z = gripBackZ - frac * (gripBackZ - thinHalfDepth);
                        canvas.save();
                        applyRotationTransform(canvas, dstCx, dstCy, z);
                        drawOasisGripSlice(canvas, sc, bodyRadius, 1f - frac, frac, rotMat[5], rotMat[2]);
                        canvas.restore();
                    }
                    for (int i = 0; i < OASIS_THIN_SLICES; i++) {
                        float frac = (float) i / (OASIS_THIN_SLICES - 1);
                        float z = thinHalfDepth - frac * 2f * thinHalfDepth;
                        float pillowInset = dp(0.55f) * depthFade * (1f - (float) Math.sin(Math.PI * frac));
                        canvas.save();
                        applyRotationTransform(canvas, dstCx, dstCy, z);
                        drawChassisEdgeSlice(canvas, sc, bodyRadius, pillowInset, frac, rotMat[5], rotMat[2]);
                        canvas.restore();
                    }
                    drawEdgeHardwareOverlays(canvas, dstCx, dstCy, bodyRadius);
                }
                canvas.save();
                applyRotationTransform(canvas, dstCx, dstCy, -thinHalfDepth);
                drawFrontFace(canvas, sc, bodyRadius, -rotMat[5], -rotMat[2]);
                canvas.restore();
            } else {
                if (depthFade > 0.02f) {
                    for (int i = 0; i < OASIS_THIN_SLICES; i++) {
                        float frac = (float) i / (OASIS_THIN_SLICES - 1);
                        float z = -thinHalfDepth + frac * 2f * thinHalfDepth;
                        float pillowInset = dp(0.55f) * depthFade * (1f - (float) Math.sin(Math.PI * frac));
                        canvas.save();
                        applyRotationTransform(canvas, dstCx, dstCy, z);
                        drawChassisEdgeSlice(canvas, sc, bodyRadius, pillowInset, frac, rotMat[5], rotMat[2]);
                        canvas.restore();
                    }
                    drawEdgeHardwareOverlays(canvas, dstCx, dstCy, bodyRadius);
                }
                canvas.save();
                applyRotationTransform(canvas, dstCx, dstCy, thinHalfDepth);
                canvas.scale(-1f, 1f, dstCx, dstCy);
                drawOasisThinBackPlane(canvas, sc, bodyRadius, -rotMat[5], -rotMat[2]);
                canvas.restore();

                if (depthFade > 0.02f) {
                    for (int i = 0; i < OASIS_GRIP_SLICES; i++) {
                        float frac = (float) i / (OASIS_GRIP_SLICES - 1);
                        float z = thinHalfDepth + frac * (gripBackZ - thinHalfDepth);
                        canvas.save();
                        applyRotationTransform(canvas, dstCx, dstCy, z);
                        drawOasisGripSlice(canvas, sc, bodyRadius, frac, frac, rotMat[5], rotMat[2]);
                        canvas.restore();
                    }
                }
                canvas.save();
                applyRotationTransform(canvas, dstCx, dstCy, gripBackZ);
                canvas.scale(-1f, 1f, dstCx, dstCy);
                drawOasisGripCap(canvas, sc, bodyRadius, -rotMat[5], -rotMat[2]);
                canvas.restore();
            }
        } else if (rearProfile.architecture == RearArchitecture.VOYAGE_FACETED) {
            float frontHalfDepth = dp(2.5f) * depthFade;
            float backHalfDepth = dp(3.1f) * depthFade;
            if (depthFade > 0.02f) {
                for (int i = 0; i < CHASSIS_SLICES; i++) {
                    float frac = (float) i / (CHASSIS_SLICES - 1);
                    float z = frontVisible
                            ? (backHalfDepth - frac * (frontHalfDepth + backHalfDepth))
                            : (-frontHalfDepth + frac * (frontHalfDepth + backHalfDepth));
                    float inset = dp(0.75f) * depthFade * (1f - (float) Math.sin(Math.PI * frac));
                    canvas.save();
                    applyRotationTransform(canvas, dstCx, dstCy, z);
                    drawChassisEdgeSlice(canvas, sc, bodyRadius, inset, frac, rotMat[5], rotMat[2]);
                    canvas.restore();
                }
                drawEdgeHardwareOverlays(canvas, dstCx, dstCy, bodyRadius);
            }
            canvas.save();
            if (frontVisible) {
                applyRotationTransform(canvas, dstCx, dstCy, -frontHalfDepth);
                drawFrontFace(canvas, sc, bodyRadius, -rotMat[5], -rotMat[2]);
            } else {
                applyRotationTransform(canvas, dstCx, dstCy, backHalfDepth);
                canvas.scale(-1f, 1f, dstCx, dstCy);
                drawBackFace(canvas, sc, bodyRadius, 0f, -rotMat[5], -rotMat[2]);
            }
            canvas.restore();
        } else {
            // Volumetric extrusion slices back-to-front
            if (depthFade > 0.02f) {
                for (int i = 0; i < CHASSIS_SLICES; i++) {
                    float frac = (float) i / (CHASSIS_SLICES - 1); // 0..1 from far to near
                    float u = frontVisible ? (1f - frac) : frac;    // 0 = front, 1 = back
                    float z = frontVisible
                            ? (halfDepth - frac * 2f * halfDepth)
                            : (-halfDepth + frac * 2f * halfDepth);
                    float pillowInset = dp(computeContouredSliceInsetDp(u, hardwareSpec.flatBack)) * depthFade;

                    canvas.save();
                    applyRotationTransform(canvas, dstCx, dstCy, z);
                    drawChassisEdgeSlice(canvas, sc, bodyRadius, pillowInset, 1f - u, rotMat[5], rotMat[2]);
                    if (isScribe) {
                        drawScribeStylusSlice(canvas, bodyRadius, frac);
                    }
                    canvas.restore();
                }
                drawEdgeHardwareOverlays(canvas, dstCx, dstCy, bodyRadius);
            } else if (isScribe) {
                canvas.save();
                applyRotationTransform(canvas, dstCx, dstCy, 0f);
                drawScribeStylusSlice(canvas, bodyRadius, 1f);
                canvas.restore();
            }

            // Visible primary face (front or un-mirrored back)
            canvas.save();
            if (frontVisible) {
                applyRotationTransform(canvas, dstCx, dstCy, -halfDepth);
                drawFrontFace(canvas, sc, bodyRadius, -rotMat[5], -rotMat[2]);
            } else {
                float backInset = hardwareSpec.flatBack
                        ? 0f
                        : dp(computeContouredSliceInsetDp(1f, false)) * depthFade;
                applyRotationTransform(canvas, dstCx, dstCy, halfDepth);
                canvas.scale(-1f, 1f, dstCx, dstCy);
                drawBackFace(canvas, sc, bodyRadius, backInset, -rotMat[5], -rotMat[2]);
            }
            canvas.restore();
        }

        canvas.restore();
    }

    private void drawEdgeHardwareOverlays(Canvas canvas, float dstCx, float dstCy, float bodyRadius) {
        if (rotMat[7] < -0.14f) {
            canvas.save();
            applyRotationTransform(canvas, dstCx, dstCy, 0f);
            drawBottomEdgeHardware(canvas, bodyRadius, Math.min(1f, (-rotMat[7] - 0.14f) / 0.48f));
            canvas.restore();
        }
        if (rotMat[7] > 0.14f && rearProfile.powerLocation == PowerLocation.TOP_GRIP) {
            canvas.save();
            applyRotationTransform(canvas, dstCx, dstCy, 0f);
            drawTopEdgeHardware(canvas, Math.min(1f, (rotMat[7] - 0.14f) / 0.48f));
            canvas.restore();
        }
        if (rotMat[6] > 0.18f && rearProfile.powerLocation == PowerLocation.LEFT_SPINE) {
            canvas.save();
            applyRotationTransform(canvas, dstCx, dstCy, 0f);
            drawLeftSpineHardware(canvas, Math.min(1f, (rotMat[6] - 0.18f) / 0.48f));
            canvas.restore();
        }
        if (rotMat[6] < -0.18f && rearProfile.powerLocation == PowerLocation.RIGHT_UPPER_SIDE) {
            canvas.save();
            applyRotationTransform(canvas, dstCx, dstCy, 0f);
            drawRightSidePowerButton(canvas, Math.min(1f, (-rotMat[6] - 0.18f) / 0.48f));
            canvas.restore();
        }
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
        int baseColor = lerpColor(sc.lo, sc.mid, 0.32f + 0.52f * frac);
        float rimGlow = (float) (0.14 * Math.abs(sinRy) + 0.08 * Math.abs(sinRx));
        int sliceColor = lerpColor(baseColor, Color.WHITE, Math.min(0.24f, rimGlow * (0.35f + 0.65f * frac)));

        paint.setShader(null);
        paint.setStyle(Paint.Style.FILL);
        paint.setColor(sliceColor);
        canvas.drawRoundRect(tmpRect, r, r, paint);
    }

    private void drawOasisGripSlice(
            Canvas canvas,
            ShellColor sc,
            float bodyRadius,
            float gripT,
            float frac,
            double sinRx,
            double sinRy
    ) {
        float bw = bodyRect.width();
        float gripWidthFrac = 0.395f - 0.060f * (float) Math.pow(gripT, 0.78);
        float leftX = bodyRect.right - bw * gripWidthFrac;
        float rightX = bodyRect.right;
        tmpRect.set(leftX, bodyRect.top, rightX, bodyRect.bottom);

        float outerR = Math.max(dp(3.5f), bodyRadius);
        cornerRadii[0] = 0f;
        cornerRadii[1] = 0f;
        cornerRadii[2] = outerR;
        cornerRadii[3] = outerR;
        cornerRadii[4] = outerR;
        cornerRadii[5] = outerR;
        cornerRadii[6] = 0f;
        cornerRadii[7] = 0f;

        slicePath.reset();
        slicePath.addRoundRect(tmpRect, cornerRadii, Path.Direction.CW);

        float slopeShade = computeBackFacetShade(rotMat, 0.72f, 0f, 0.69f);
        int baseColor = lerpColor(sc.lo, sc.hi, 0.25f + 0.58f * slopeShade);
        float rimGlow = (float) (0.12 * Math.abs(sinRy) + 0.06 * Math.abs(sinRx));
        int sliceColor = lerpColor(baseColor, Color.WHITE, Math.min(0.20f, rimGlow * (0.35f + 0.65f * frac)));

        paint.setShader(null);
        paint.setStyle(Paint.Style.FILL);
        paint.setColor(sliceColor);
        canvas.drawPath(slicePath, paint);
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
        if (rearProfile.powerLocation == PowerLocation.LEFT_SPINE) {
            return;
        }
        int alpha = Math.round(220 * visibility);
        float bw = bodyRect.width();
        float cx = rearProfile.powerLocation == PowerLocation.TOP_GRIP
                ? (bodyRect.right - bw * 0.17f)
                : bodyRect.centerX();
        float by = bodyRect.bottom - dp(1.5f);

        paint.setShader(null);
        if (rearProfile.portType == PortType.USB_C) {
            float portW = Math.max(dp(11.5f), Math.min(dp(15.5f), bw * 0.076f));
            float portH = Math.max(dp(2.6f), portW * 0.29f);
            float pr = portH * 0.5f;

            paint.setStyle(Paint.Style.STROKE);
            paint.setStrokeWidth(dp(0.65f));
            paint.setColor(Color.argb(Math.round(70 * visibility), 255, 255, 255));
            tmpRect.set(cx - portW * 0.5f - dp(0.4f), by - portH * 0.5f - dp(0.4f),
                    cx + portW * 0.5f + dp(0.4f), by + portH * 0.5f + dp(0.4f));
            canvas.drawRoundRect(tmpRect, pr + dp(0.3f), pr + dp(0.3f), paint);

            paint.setStyle(Paint.Style.FILL);
            paint.setColor(Color.argb(alpha, 12, 14, 19));
            tmpRect.set(cx - portW * 0.5f, by - portH * 0.5f, cx + portW * 0.5f, by + portH * 0.5f);
            canvas.drawRoundRect(tmpRect, pr, pr, paint);

            float tongueW = portW * 0.58f;
            float tongueH = Math.max(dp(0.8f), portH * 0.26f);
            paint.setColor(Color.argb(alpha, 94, 102, 116));
            tmpRect.set(cx - tongueW * 0.5f, by - tongueH * 0.5f, cx + tongueW * 0.5f, by + tongueH * 0.5f);
            canvas.drawRoundRect(tmpRect, tongueH * 0.5f, tongueH * 0.5f, paint);

            // Subtle LED indicator next to USB-C port
            paint.setColor(online ? Color.argb(alpha, 34, 197, 94) : Color.argb(alpha, 245, 158, 11));
            canvas.drawCircle(cx - portW * 0.5f - dp(4.5f), by, dp(1.1f), paint);
        } else {
            // Micro-USB recessed slot
            float portW = Math.max(dp(11.0f), Math.min(dp(14.5f), bw * 0.072f));
            float portH = Math.max(dp(2.4f), portW * 0.27f);
            paint.setStyle(Paint.Style.FILL);
            paint.setColor(Color.argb(alpha, 14, 16, 22));
            tmpRect.set(cx - portW * 0.5f, by - portH * 0.5f, cx + portW * 0.5f, by + portH * 0.5f);
            canvas.drawRoundRect(tmpRect, dp(0.9f), dp(0.9f), paint);

            paint.setColor(Color.argb(alpha, 78, 84, 96));
            tmpRect.set(cx - portW * 0.30f, by - portH * 0.16f, cx + portW * 0.30f, by + portH * 0.16f);
            canvas.drawRoundRect(tmpRect, dp(0.4f), dp(0.4f), paint);

            paint.setColor(online ? Color.argb(alpha, 34, 197, 94) : Color.argb(alpha, 245, 158, 11));
            canvas.drawCircle(cx - portW * 0.5f - dp(4.5f), by, dp(1.1f), paint);
        }

        if (rearProfile.powerLocation == PowerLocation.BOTTOM) {
            float btnCx = cx + bw * 0.165f;
            float btnW = Math.max(dp(10.5f), Math.min(dp(14.0f), bw * 0.070f));
            float btnHalfH = Math.max(dp(1.2f), bw * 0.009f);
            paint.setStyle(Paint.Style.FILL);
            paint.setColor(Color.argb(alpha, 46, 51, 60));
            tmpRect.set(btnCx - btnW * 0.5f, by - btnHalfH, btnCx + btnW * 0.5f, by + btnHalfH);
            canvas.drawRoundRect(tmpRect, btnHalfH, btnHalfH, paint);

            paint.setStyle(Paint.Style.STROKE);
            paint.setStrokeWidth(dp(0.65f));
            paint.setColor(Color.argb(Math.round(75 * visibility), 255, 255, 255));
            canvas.drawRoundRect(tmpRect, btnHalfH, btnHalfH, paint);
        }
    }

    private void drawTopEdgeHardware(Canvas canvas, float visibility) {
        int alpha = Math.round(215 * visibility);
        float bw = bodyRect.width();
        float px = bodyRect.right - bw * 0.17f;
        float ty = bodyRect.top + dp(1.5f);

        paint.setShader(null);
        paint.setStyle(Paint.Style.FILL);
        paint.setColor(Color.argb(alpha, 56, 62, 72));
        tmpRect.set(px - dp(8f), ty - dp(1.4f), px + dp(8f), ty + dp(1.8f));
        canvas.drawRoundRect(tmpRect, dp(1.3f), dp(1.3f), paint);

        paint.setStyle(Paint.Style.STROKE);
        paint.setStrokeWidth(dp(0.7f));
        paint.setColor(Color.argb(Math.round(90 * visibility), 255, 255, 255));
        canvas.drawRoundRect(tmpRect, dp(1.3f), dp(1.3f), paint);
    }

    private void drawLeftSpineHardware(Canvas canvas, float visibility) {
        int alpha = Math.round(210 * visibility);
        float bh = bodyRect.height();
        float lx = bodyRect.left + dp(1.5f);

        paint.setShader(null);
        paint.setStyle(Paint.Style.FILL);

        // Power button on upper-left spine
        float py = bodyRect.top + bh * 0.24f;
        paint.setColor(Color.argb(alpha, 52, 58, 68));
        tmpRect.set(lx - dp(1.4f), py - dp(7f), lx + dp(1.6f), py + dp(7f));
        canvas.drawRoundRect(tmpRect, dp(1.2f), dp(1.2f), paint);

        // USB-C port on lower-left spine
        float uy = bodyRect.top + bh * 0.36f;
        paint.setColor(Color.argb(alpha, 15, 18, 24));
        tmpRect.set(lx - dp(1.6f), uy - dp(10f), lx + dp(1.8f), uy + dp(10f));
        canvas.drawRoundRect(tmpRect, dp(1.6f), dp(1.6f), paint);

        paint.setColor(online ? Color.argb(alpha, 34, 197, 94) : Color.argb(alpha, 245, 158, 11));
        canvas.drawCircle(lx, uy + dp(15f), dp(1.3f), paint);
    }

    private void drawRightSidePowerButton(Canvas canvas, float visibility) {
        int alpha = Math.round(215 * visibility);
        float bh = bodyRect.height();
        float rx = bodyRect.right - dp(1.5f);
        float py = bodyRect.top + bh * 0.22f;

        paint.setShader(null);
        paint.setStyle(Paint.Style.FILL);
        paint.setColor(Color.argb(alpha, 54, 60, 70));
        tmpRect.set(rx - dp(1.5f), py - dp(7.5f), rx + dp(1.5f), py + dp(7.5f));
        canvas.drawRoundRect(tmpRect, dp(1.3f), dp(1.3f), paint);

        paint.setStyle(Paint.Style.STROKE);
        paint.setStrokeWidth(dp(0.7f));
        paint.setColor(Color.argb(Math.round(95 * visibility), 255, 255, 255));
        canvas.drawRoundRect(tmpRect, dp(1.3f), dp(1.3f), paint);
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

        if (hardwareSpec.blackFrontGlass) {
            float glassInset = dp(1.8f);
            tmpRect.set(
                    bodyRect.left + glassInset,
                    bodyRect.top + glassInset,
                    bodyRect.right - glassInset,
                    bodyRect.bottom - glassInset
            );
            float glassRadius = Math.max(dp(4f), bodyRadius - glassInset * 0.85f);
            paint.setStyle(Paint.Style.FILL);
            paint.setColor(Color.WHITE);
            paint.setAlpha(255);
            paint.setShader(new LinearGradient(
                    tmpRect.left + bw * 0.10f * sinRy,
                    tmpRect.top + bh * 0.10f * sinRx,
                    tmpRect.right,
                    tmpRect.bottom,
                    new int[]{Color.parseColor("#1C1E24"), Color.parseColor("#111317"), Color.parseColor("#0A0B0E")},
                    new float[]{0f, 0.52f, 1f},
                    Shader.TileMode.CLAMP));
            canvas.drawRoundRect(tmpRect, glassRadius, glassRadius, paint);
            paint.setShader(null);

            paint.setStyle(Paint.Style.STROKE);
            paint.setStrokeWidth(dp(0.8f));
            paint.setColor(0x28FFFFFF);
            canvas.drawRoundRect(tmpRect, glassRadius, glassRadius, paint);
        }

        if (hardwareSpec.raisedFrontSurround) {
            paint.setStyle(Paint.Style.STROKE);
            paint.setStrokeWidth(dp(1.2f));
            paint.setColor(0x42FFFFFF);
            canvas.drawRoundRect(bodyRect, bodyRadius, bodyRadius, paint);

            float lipW = dp(2.6f);
            tmpRect.set(
                    bodyRect.left + lipW,
                    bodyRect.top + lipW,
                    bodyRect.right - lipW,
                    bodyRect.bottom - lipW
            );
            float innerRadius = Math.max(dp(4f), bodyRadius - lipW * 0.85f);
            paint.setStyle(Paint.Style.FILL);
            paint.setColor(Color.WHITE);
            paint.setAlpha(255);
            paint.setShader(new LinearGradient(
                    tmpRect.left + bw * 0.12f * sinRy,
                    tmpRect.top + bh * 0.12f * sinRx,
                    tmpRect.right,
                    tmpRect.bottom,
                    new int[]{sc.hi, sc.mid, sc.lo},
                    new float[]{0f, 0.52f, 1f},
                    Shader.TileMode.CLAMP));
            canvas.drawRoundRect(tmpRect, innerRadius, innerRadius, paint);
            paint.setShader(null);

            bodyClipPath.reset();
            bodyClipPath.addRoundRect(tmpRect, innerRadius, innerRadius, Path.Direction.CW);
            canvas.save();
            canvas.clipPath(bodyClipPath);
            paint.setShader(new LinearGradient(
                    tmpRect.left, tmpRect.top, tmpRect.left, tmpRect.top + dp(3.2f),
                    0x32000000, 0x00000000, Shader.TileMode.CLAMP));
            canvas.drawRect(tmpRect.left, tmpRect.top, tmpRect.right, tmpRect.top + dp(3.2f), paint);
            paint.setShader(new LinearGradient(
                    tmpRect.left, tmpRect.top, tmpRect.left + dp(2.6f), tmpRect.top,
                    0x24000000, 0x00000000, Shader.TileMode.CLAMP));
            canvas.drawRect(tmpRect.left, tmpRect.top, tmpRect.left + dp(2.6f), tmpRect.bottom, paint);
            paint.setShader(null);
            canvas.restore();

            paint.setStyle(Paint.Style.STROKE);
            paint.setStrokeWidth(dp(0.85f));
            paint.setColor(0x34000000);
            canvas.drawRoundRect(tmpRect, innerRadius, innerRadius, paint);
        }

        if (isScribe && sc.whiteMat) {
            paint.setStyle(Paint.Style.FILL);
            paint.setColor(Color.parseColor("#F3F2ED"));
            float matLeft = hardwareSpec.hasScribeSpineLine ? (bodyRect.left + bw * 0.125f) : (bodyRect.left + dp(2.5f));
            tmpRect.set(matLeft, bodyRect.top + dp(2.5f),
                    bodyRect.right - dp(2.5f), bodyRect.bottom - dp(2.5f));
            canvas.drawRoundRect(tmpRect, Math.max(4f, bodyRadius * 0.62f), Math.max(4f, bodyRadius * 0.62f), paint);
        }

        // Screen coordinates
        float scrLeft = bodyRect.left + bw * hardwareSpec.bezelLeft;
        float scrRight = bodyRect.right - bw * hardwareSpec.bezelRight;
        float scrTop = bodyRect.top + bh * hardwareSpec.bezelTop;
        float scrBot = bodyRect.bottom - bh * hardwareSpec.bezelBottom;

        if (isBasicRecessed) {
            float wellPad = dp(2.0f);
            wellRect.set(scrLeft - wellPad, scrTop - wellPad, scrRight + wellPad, scrBot + wellPad);
            paint.setStyle(Paint.Style.FILL);
            paint.setColor(sc.well);
            canvas.drawRoundRect(wellRect, dp(2.8f), dp(2.8f), paint);
            paint.setStyle(Paint.Style.STROKE);
            paint.setStrokeWidth(dp(0.9f));
            paint.setColor(0x28FFFFFF);
            canvas.drawRoundRect(wellRect, dp(2.8f), dp(2.8f), paint);
        }

        screenRect.set(scrLeft, scrTop, scrRight, scrBot);
        float scrRadius = dp(isFlushGlass ? 3.5f : 1.4f);
        float sw = screenRect.width();
        float sh = screenRect.height();

        // E-Ink Screen Surface
        screenClipPath.reset();
        screenClipPath.addRoundRect(screenRect, scrRadius, scrRadius, Path.Direction.CW);
        canvas.save();
        canvas.clipPath(screenClipPath);

        boolean hasWallpaper = wallpaperBmp != null && !wallpaperBmp.isRecycled();
        if (hasWallpaper) {
            paint.setStyle(Paint.Style.FILL);
            paint.setColor(online
                    ? (dark ? Color.parseColor("#E3DFD4") : Color.parseColor("#F5F2EA"))
                    : (dark ? Color.parseColor("#A5A8AF") : Color.parseColor("#DFE1E5")));
            canvas.drawRect(screenRect, paint);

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
            paint.setStrokeWidth(dp(hasWallpaper ? 1.3f : 1.0f));
            paint.setColor(hasWallpaper ? 0x1A000000 : 0x24000000);
            canvas.drawRect(screenRect, paint);
        }

        if (hasWallpaper && !online) {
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
            float btnX = bodyRect.right - bw * 0.092f;
            float btnW = Math.max(dp(2.8f), bw * 0.024f);
            float btnH = bh * 0.102f;
            float midY = bodyRect.centerY();
            float halfGap = bh * 0.036f;
            int bHi = Color.parseColor("#32353D");
            int bLo = Color.parseColor("#16181D");
            drawOasisButton(canvas, btnX, midY - btnH - halfGap, btnW, btnH, bHi, bLo);
            drawOasisButton(canvas, btnX, midY + halfGap, btnW, btnH, bHi, bLo);
        } else if (isVoyage) {
            float barH = bh * 0.125f;
            float barW = dp(1.8f);
            float midY = bodyRect.centerY();
            float leftX = bodyRect.left + bw * 0.053f;
            float rightX = bodyRect.right - bw * 0.053f;
            paint.setStyle(Paint.Style.FILL);
            paint.setColor(0x60FFFFFF);
            canvas.drawCircle(leftX, midY - barH * 0.5f - dp(4.5f), dp(1.5f), paint);
            canvas.drawCircle(rightX, midY - barH * 0.5f - dp(4.5f), dp(1.5f), paint);
            tmpRect.set(leftX - barW * 0.5f, midY - barH * 0.5f, leftX + barW * 0.5f, midY + barH * 0.5f);
            canvas.drawRoundRect(tmpRect, barW, barW, paint);
            tmpRect.set(rightX - barW * 0.5f, midY - barH * 0.5f, rightX + barW * 0.5f, midY + barH * 0.5f);
            canvas.drawRoundRect(tmpRect, barW, barW, paint);
        } else if (hardwareSpec.hasScribeSpineLine) {
            paint.setStyle(Paint.Style.STROKE);
            paint.setColor(0x28FFFFFF);
            paint.setStrokeWidth(dp(1.2f));
            float spX = bodyRect.left + bw * 0.102f;
            canvas.drawLine(spX, bodyRect.top + dp(5f), spX, bodyRect.bottom - dp(5f), paint);
        }

        // Chin "kindle" silkscreen wordmark
        if (hardwareSpec.hasFrontKindleLogo) {
            float chinTop = isBasicRecessed ? wellRect.bottom : screenRect.bottom;
            float chinCenterY = (chinTop + bodyRect.bottom) * 0.5f;
            float chinCenterX = bodyRect.centerX();
            float textPx = Math.max(dp(7.2f), Math.min(dp(11.2f), bh * 0.036f));
            textPaint.setTextSize(textPx);
            int chinColor = hardwareSpec.blackFrontGlass ? 0x7CE5E7EB : sc.chin;
            textPaint.setColor(chinColor);
            Paint.FontMetrics fm = textPaint.getFontMetrics();
            canvas.drawText("kindle", chinCenterX, chinCenterY - (fm.ascent + fm.descent) * 0.5f, textPaint);
        }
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
        drawBackFace(canvas, sc, bodyRadius, 0f, sinRx, sinRy);
    }

    private void drawBackFace(Canvas canvas, ShellColor sc, float bodyRadius, float backInset, float sinRx, float sinRy) {
        if (rearProfile.architecture == RearArchitecture.VOYAGE_FACETED) {
            drawVoyageBackFace(canvas, sc, bodyRadius, sinRx, sinRy);
            return;
        }

        RectF backRect = wellRect;
        backRect.set(
                bodyRect.left + backInset,
                bodyRect.top + backInset,
                bodyRect.right - backInset,
                bodyRect.bottom - backInset
        );
        float backRadius = Math.max(dp(4f), bodyRadius - backInset * 0.85f);
        float bw = backRect.width();
        float bh = backRect.height();

        // Matte / anodized rear shell gradient reactive to angle
        int bHi = lerpColor(sc.hi, Color.WHITE, rearProfile.finish == RearFinish.METALLIC_ANODIZED ? 0.10f : 0.06f);
        int bLo = lerpColor(sc.lo, Color.BLACK, 0.14f);
        paint.setStyle(Paint.Style.FILL);
        paint.setColor(Color.WHITE);
        paint.setAlpha(255);
        paint.setShader(new LinearGradient(
                backRect.left + bw * 0.2f * sinRy,
                backRect.top - bh * 0.2f * sinRx,
                backRect.right,
                backRect.bottom,
                new int[]{bHi, sc.mid, bLo},
                new float[]{0f, 0.48f, 1f},
                Shader.TileMode.CLAMP));
        canvas.drawRoundRect(backRect, backRadius, backRadius, paint);
        paint.setShader(null);

        if (!hardwareSpec.flatBack) {
            drawPillowCurvature(canvas, backRect, backRadius, sinRx, sinRy);
        }

        if (rearProfile.finish == RearFinish.METALLIC_ANODIZED) {
            float sheenShift = bw * 0.24f * sinRy;
            paint.setStyle(Paint.Style.FILL);
            paint.setColor(Color.WHITE);
            paint.setAlpha(255);
            paint.setShader(new LinearGradient(
                    backRect.left + sheenShift,
                    backRect.top,
                    backRect.right + sheenShift * 0.5f,
                    backRect.bottom * 0.85f,
                    new int[]{0x00FFFFFF, 0x1AFFFFFF, 0x05FFFFFF, 0x00FFFFFF},
                    new float[]{0.12f, 0.42f, 0.68f, 0.92f},
                    Shader.TileMode.CLAMP));
            canvas.drawRoundRect(backRect, backRadius, backRadius, paint);
            paint.setShader(null);
        }

        // Soft bevel rim
        paint.setStyle(Paint.Style.STROKE);
        paint.setStrokeWidth(dp(1.0f));
        paint.setColor(0x22FFFFFF);
        canvas.drawRoundRect(backRect, backRadius, backRadius, paint);

        if (rearProfile.architecture == RearArchitecture.SCRIBE_FLAT_FEET) {
            float rFoot = rearProfile.hasCornerFeet ? dp(4.2f) : dp(2.2f);
            float insetX = dp(16f);
            float insetY = dp(16f);
            float[] fx = {backRect.left + insetX, backRect.right - insetX, backRect.left + insetX, backRect.right - insetX};
            float[] fy = {backRect.top + insetY, backRect.top + insetY, backRect.bottom - insetY, backRect.bottom - insetY};
            for (int i = 0; i < 4; i++) {
                paint.setShader(null);
                paint.setStyle(Paint.Style.FILL);
                paint.setColor(0x28000000);
                canvas.drawCircle(fx[i] + dp(0.5f), fy[i] + dp(0.8f), rFoot + dp(0.7f), paint);

                paint.setColor(rearProfile.hasCornerFeet ? 0xCC1E2229 : 0x661E2229);
                canvas.drawCircle(fx[i], fy[i], rFoot, paint);

                if (rearProfile.hasCornerFeet) {
                    paint.setColor(0x36FFFFFF);
                    canvas.drawCircle(fx[i] - rFoot * 0.28f, fy[i] - rFoot * 0.28f, rFoot * 0.36f, paint);
                }
            }
        }

        boolean isSmileOnly = rearProfile.branding == RearBranding.SMILE_ONLY
                || rearProfile.branding == RearBranding.SMILE_IRIDESCENT;
        float brandCy = backRect.top + bh * (isSmileOnly ? 0.36f : 0.42f);
        drawRearBrandingBlock(canvas, sc, backRect.centerX(), brandCy, bw, bh, sinRx, sinRy);
        drawLowerBackInfo(canvas, sc, backRect.centerX(), backRect.bottom - bh * 0.11f, bw, bh);
    }

    private void drawOasisThinBackPlane(Canvas canvas, ShellColor sc, float bodyRadius, float sinRx, float sinRy) {
        float bw = bodyRect.width();
        float bh = bodyRect.height();

        int bHi = lerpColor(sc.hi, Color.WHITE, 0.09f);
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

        // Anisotropic diagonal metallic sheen across the anodized unibody back
        float sheenShift = bw * 0.22f * sinRy;
        paint.setShader(new LinearGradient(
                bodyRect.left + sheenShift,
                bodyRect.top,
                bodyRect.right + sheenShift * 0.5f,
                bodyRect.bottom * 0.85f,
                new int[]{0x00FFFFFF, 0x18FFFFFF, 0x05FFFFFF, 0x00FFFFFF},
                new float[]{0.14f, 0.44f, 0.70f, 0.92f},
                Shader.TileMode.CLAMP));
        canvas.drawRoundRect(bodyRect, bodyRadius, bodyRadius, paint);
        paint.setShader(null);

        // Tight sculpted concave step shadow at the foot of the slope (u = 0.36 .. 0.415)
        float footL = bodyRect.left + bw * 0.36f;
        float footM = bodyRect.left + bw * 0.388f;
        float footR = bodyRect.left + bw * 0.415f;
        paint.setShader(new LinearGradient(
                footL, bodyRect.centerY(), footR, bodyRect.centerY(),
                new int[]{0x3A000000, 0x14000000, 0x00000000},
                new float[]{0f, 0.50f, 1f},
                Shader.TileMode.CLAMP));
        canvas.drawRect(footL, bodyRect.top + dp(3f), footR, bodyRect.bottom - dp(3f), paint);
        paint.setShader(null);

        paint.setStyle(Paint.Style.STROKE);
        paint.setStrokeWidth(dp(1.1f));
        paint.setColor(0x28FFFFFF);
        canvas.drawRoundRect(bodyRect, bodyRadius, bodyRadius, paint);

        int oasisEtch = lerpColor(sc.lo, Color.BLACK, 0.55f);
        int oasisEtchStrong = Color.argb(190, Color.red(oasisEtch), Color.green(oasisEtch), Color.blue(oasisEtch));
        int oasisEtchSubtle = Color.argb(115, Color.red(oasisEtch), Color.green(oasisEtch), Color.blue(oasisEtch));

        if (rearProfile.hasOasisPogoPins) {
            float pinX = bodyRect.left + bw * 0.43f;
            float midY = bodyRect.centerY();
            float spacing = dp(5.2f);
            for (int i = -2; i <= 2; i++) {
                float py = midY + i * spacing;
                paint.setStyle(Paint.Style.FILL);
                paint.setColor(0x55000000);
                canvas.drawCircle(pinX, py, dp(1.8f), paint);
                paint.setColor(0xFFD4AF37);
                canvas.drawCircle(pinX, py, dp(1.15f), paint);
            }
        } else {
            // Vertical (+90° CW) regulatory column hugging the foot of the grip slope
            float regX = bodyRect.left + bw * 0.432f;
            float regCy = bodyRect.centerY();
            canvas.save();
            canvas.translate(regX, regCy);
            canvas.rotate(90f);

            microEtchPaint.setColor(oasisEtchSubtle);
            microEtchPaint.setLetterSpacing(0.10f);
            microEtchPaint.setTextSize(dp(5.8f));
            canvas.drawText("FC   CE   BC   R-NZ   NOM", 0f, -dp(7.5f), microEtchPaint);

            microEtchPaint.setLetterSpacing(0.03f);
            microEtchPaint.setTextSize(dp(3.8f));
            String modelReg = "KOA2".equals(modelCode) ? "CW24WI" : "S8IN4O";
            canvas.drawText("MODEL NO: " + modelReg + "  FCC ID: 2AHXB-4396  INPUT: 5.2V 1.5A", 0f, dp(0.5f), microEtchPaint);

            microEtchPaint.setTextSize(dp(3.6f));
            canvas.drawText("Amazon EU L-2338 Luxembourg  ASSEMBLED IN CHINA", 0f, dp(5.5f), microEtchPaint);

            microEtchPaint.setLetterSpacing(0.05f);
            canvas.restore();
        }

        // Vertical (+90° CW) "amazon" + tapered smile arrow centered in the thin flat aluminum panel
        float logoCx = bodyRect.left + bw * 0.655f;
        float logoCy = bodyRect.centerY();
        canvas.save();
        canvas.translate(logoCx, logoCy);
        canvas.rotate(90f);

        float textPx = Math.max(dp(14f), Math.min(dp(23f), bh * 0.088f));
        float smileH = Math.max(dp(4.8f), bh * 0.028f);
        drawAmazonWordmarkWithSmile(canvas, 0f, 0f, textPx, smileH, oasisEtchStrong, 0x26000000, sinRx, sinRy);

        canvas.restore();
    }

    private void drawOasisGripCap(Canvas canvas, ShellColor sc, float bodyRadius, float sinRx, float sinRy) {
        float bw = bodyRect.width();
        float bh = bodyRect.height();
        float gripRightX = bodyRect.left + bw * 0.335f;

        bodyClipPath.reset();
        tmpRect.set(bodyRect.left, bodyRect.top, gripRightX, bodyRect.bottom);
        float outerR = Math.max(dp(3.5f), bodyRadius);
        cornerRadii[0] = outerR;
        cornerRadii[1] = outerR;
        cornerRadii[2] = 0f;
        cornerRadii[3] = 0f;
        cornerRadii[4] = 0f;
        cornerRadii[5] = 0f;
        cornerRadii[6] = outerR;
        cornerRadii[7] = outerR;
        bodyClipPath.addRoundRect(tmpRect, cornerRadii, Path.Direction.CW);

        canvas.save();
        canvas.clipPath(bodyClipPath);

        int gHi = lerpColor(sc.hi, Color.WHITE, 0.10f);
        int gLo = lerpColor(sc.lo, Color.BLACK, 0.10f);
        paint.setStyle(Paint.Style.FILL);
        paint.setColor(Color.WHITE);
        paint.setAlpha(255);
        paint.setShader(new LinearGradient(
                bodyRect.left + bw * 0.08f * sinRy,
                bodyRect.top - bh * 0.15f * sinRx,
                gripRightX,
                bodyRect.bottom,
                new int[]{gHi, sc.mid, gLo},
                new float[]{0f, 0.55f, 1f},
                Shader.TileMode.CLAMP));
        canvas.drawRect(tmpRect, paint);
        paint.setShader(null);

        // Soft specular shoulder-crest roll
        paint.setShader(new LinearGradient(
                gripRightX - dp(9f), bodyRect.centerY(), gripRightX, bodyRect.centerY(),
                new int[]{0x00FFFFFF, 0x20FFFFFF, 0x0A000000},
                new float[]{0f, 0.65f, 1f},
                Shader.TileMode.CLAMP));
        canvas.drawRect(gripRightX - dp(9f), bodyRect.top, gripRightX, bodyRect.bottom, paint);
        paint.setShader(null);

        canvas.restore();
    }

    private void drawVoyageBackFace(Canvas canvas, ShellColor sc, float bodyRadius, float sinRx, float sinRy) {
        float bw = bodyRect.width();
        float bh = bodyRect.height();
        float l = bodyRect.left;
        float r = bodyRect.right;
        float t = bodyRect.top;
        float b = bodyRect.bottom;

        bodyClipPath.reset();
        bodyClipPath.addRoundRect(bodyRect, bodyRadius, bodyRadius, Path.Direction.CW);
        canvas.save();
        canvas.clipPath(bodyClipPath);

        // Top-narrow, bottom-wide raised isosceles trapezoid plateau (real Kindle Voyage origami geometry)
        float topY = t + bh * 0.148f;
        float botY = t + bh * 0.922f;
        float topL = l + bw * 0.195f;
        float topR = r - bw * 0.195f;
        float botL = l + bw * 0.092f;
        float botR = r - bw * 0.092f;

        // 1. Center flat matte magnesium plateau
        drawShadedVoyageFacet(canvas, sc, 0f, 0f, 1f,
                topL, topY, topR, topY, botR, botY, botL, botY);
        // 2. Left continuous matte bevel wing
        drawShadedVoyageFacet(canvas, sc, -0.66f, -0.08f, 0.75f,
                l, t, topL, topY, botL, botY, l, b);
        // 3. Right continuous matte bevel wing
        drawShadedVoyageFacet(canvas, sc, 0.66f, -0.08f, 0.75f,
                r, t, r, b, botR, botY, topR, topY);
        // 4. Bottom narrow dark bevel strip
        drawShadedVoyageFacet(canvas,
                lerpColor(sc.lo, Color.BLACK, 0.35f),
                lerpColor(sc.hi, Color.BLACK, 0.25f),
                0f, 0.68f, 0.73f,
                l, b, botL, botY, botR, botY, r, b);

        // 5. Top glossy piano-black trapezoid strip
        facetPath.reset();
        facetPath.moveTo(l, t);
        facetPath.lineTo(r, t);
        facetPath.lineTo(topR, topY);
        facetPath.lineTo(topL, topY);
        facetPath.close();

        canvas.save();
        canvas.clipPath(facetPath);
        paint.setStyle(Paint.Style.FILL);
        paint.setColor(Color.WHITE);
        paint.setAlpha(255);
        paint.setShader(new LinearGradient(
                l, t, r, topY,
                new int[]{Color.parseColor("#0B0C0F"), Color.parseColor("#050608"), Color.parseColor("#14171D")},
                new float[]{0f, 0.50f, 1f},
                Shader.TileMode.CLAMP));
        canvas.drawRect(l, t, r, topY + dp(1f), paint);
        paint.setShader(null);

        float glareShift = bw * 0.26f * sinRy;
        paint.setShader(new LinearGradient(
                l + glareShift, t, l + bw * 0.72f + glareShift, topY,
                new int[]{0x00FFFFFF, 0x32FFFFFF, 0x0AFFFFFF, 0x00FFFFFF},
                new float[]{0.05f, 0.38f, 0.62f, 0.95f},
                Shader.TileMode.CLAMP));
        canvas.drawRect(l, t, r, topY + dp(1f), paint);
        paint.setShader(null);
        canvas.restore();

        // Crisp thin specular highlight edge along the bottom seam of the glossy top strip
        paint.setStyle(Paint.Style.STROKE);
        paint.setStrokeWidth(dp(0.9f));
        paint.setColor(0x3CFFFFFF);
        canvas.drawLine(topL, topY, topR, topY, paint);

        // 6. Clean origami crease ridges (4 trapezoid edges + 4 corner diagonals)
        ridgePath.reset();
        ridgePath.moveTo(topL, topY);
        ridgePath.lineTo(topR, topY);
        ridgePath.lineTo(botR, botY);
        ridgePath.lineTo(botL, botY);
        ridgePath.close();
        ridgePath.moveTo(l, t);
        ridgePath.lineTo(topL, topY);
        ridgePath.moveTo(r, t);
        ridgePath.lineTo(topR, topY);
        ridgePath.moveTo(l, b);
        ridgePath.lineTo(botL, botY);
        ridgePath.moveTo(r, b);
        ridgePath.lineTo(botR, botY);

        paint.setShader(null);
        paint.setStyle(Paint.Style.STROKE);
        paint.setStrokeWidth(dp(1.15f));
        paint.setColor(0x5A000000);
        canvas.drawPath(ridgePath, paint);

        paint.setStrokeWidth(dp(0.65f));
        paint.setColor(0x26FFFFFF);
        canvas.drawPath(ridgePath, paint);

        // 7. Circular recessed power button on the upper-left matte bevel wing
        float pCx = l + bw * 0.086f;
        float pCy = t + bh * 0.172f;
        float pR = bw * 0.036f;
        paint.setStyle(Paint.Style.FILL);
        paint.setColor(Color.parseColor("#0A0B0D"));
        canvas.drawCircle(pCx, pCy, pR + dp(1.1f), paint);
        paint.setStyle(Paint.Style.STROKE);
        paint.setStrokeWidth(dp(0.75f));
        paint.setColor(0x2EFFFFFF);
        canvas.drawCircle(pCx, pCy, pR + dp(1.1f), paint);

        paint.setStyle(Paint.Style.FILL);
        paint.setColor(Color.WHITE);
        paint.setAlpha(255);
        paint.setShader(new LinearGradient(
                pCx - pR, pCy - pR, pCx + pR, pCy + pR,
                Color.parseColor("#2C2F36"), Color.parseColor("#181A1F"), Shader.TileMode.CLAMP));
        canvas.drawCircle(pCx, pCy, pR, paint);
        paint.setShader(null);

        // Crisp power icon (280° arc open at top + vertical bar at 12 o'clock)
        float iconR = pR * 0.44f;
        tmpRect.set(pCx - iconR, pCy - iconR, pCx + iconR, pCy + iconR);
        paint.setStyle(Paint.Style.STROKE);
        paint.setStrokeWidth(Math.max(dp(0.9f), pR * 0.14f));
        paint.setStrokeCap(Paint.Cap.ROUND);
        paint.setColor(0x9CE0E4EC);
        canvas.drawArc(tmpRect, -50f, 280f, false, paint);
        canvas.drawLine(pCx, pCy - iconR * 1.18f, pCx, pCy - iconR * 0.12f, paint);
        paint.setStrokeCap(Paint.Cap.BUTT);

        // 8. Glossy piano-black "amazon" + smile logo centered on matte central plateau
        float logoCx = bodyRect.centerX();
        float logoCy = t + bh * 0.415f;
        float textPx = Math.max(dp(12.5f), Math.min(dp(20.5f), bw * 0.145f));
        float smileH = Math.max(dp(4.8f), bh * 0.030f);
        drawAmazonWordmarkWithSmile(canvas, logoCx, logoCy, textPx, smileH,
                Color.parseColor("#090A0D"), 0x26FFFFFF, sinRx, sinRy);

        canvas.restore();

        // Outer magnesium chamfer rim
        paint.setStyle(Paint.Style.STROKE);
        paint.setStrokeWidth(dp(1.2f));
        paint.setColor(0x2EFFFFFF);
        canvas.drawRoundRect(bodyRect, bodyRadius, bodyRadius, paint);
    }

    private void drawShadedVoyageFacet(
            Canvas canvas,
            ShellColor sc,
            float nx,
            float ny,
            float nz,
            float... pts
    ) {
        drawShadedVoyageFacet(canvas, sc.lo, sc.hi, nx, ny, nz, pts);
    }

    private void drawShadedVoyageFacet(
            Canvas canvas,
            int loColor,
            int hiColor,
            float nx,
            float ny,
            float nz,
            float... pts
    ) {
        facetPath.reset();
        facetPath.moveTo(pts[0], pts[1]);
        for (int i = 2; i < pts.length; i += 2) {
            facetPath.lineTo(pts[i], pts[i + 1]);
        }
        facetPath.close();

        float shade = computeBackFacetShade(rotMat, nx, ny, nz);
        int darkTone = lerpColor(loColor, Color.BLACK, 0.26f);
        int lightTone = lerpColor(hiColor, Color.WHITE, 0.10f);
        int facetColor = lerpColor(darkTone, lightTone, shade);

        paint.setShader(null);
        paint.setStyle(Paint.Style.FILL);
        paint.setColor(facetColor);
        canvas.drawPath(facetPath, paint);
    }

    private void drawPillowCurvature(Canvas canvas, RectF rect, float radius, float sinRx, float sinRy) {
        bodyClipPath.reset();
        bodyClipPath.addRoundRect(rect, radius, radius, Path.Direction.CW);
        canvas.save();
        canvas.clipPath(bodyClipPath);

        float edgeW = rect.width() * 0.16f;
        float edgeH = rect.height() * 0.12f;
        int leftAlpha = Math.round(24 + 22 * Math.max(0f, sinRy));
        int rightAlpha = Math.round(24 + 22 * Math.max(0f, -sinRy));
        int topAlpha = Math.round(18 + 18 * Math.max(0f, sinRx));
        int botAlpha = Math.round(28 + 20 * Math.max(0f, -sinRx));

        paint.setStyle(Paint.Style.FILL);
        paint.setColor(Color.WHITE);
        paint.setAlpha(255);
        paint.setShader(new LinearGradient(
                rect.left, rect.centerY(), rect.left + edgeW, rect.centerY(),
                Color.argb(leftAlpha, 0, 0, 0), 0x00000000, Shader.TileMode.CLAMP));
        canvas.drawRect(rect.left, rect.top, rect.left + edgeW, rect.bottom, paint);

        paint.setShader(new LinearGradient(
                rect.right, rect.centerY(), rect.right - edgeW, rect.centerY(),
                Color.argb(rightAlpha, 0, 0, 0), 0x00000000, Shader.TileMode.CLAMP));
        canvas.drawRect(rect.right - edgeW, rect.top, rect.right, rect.bottom, paint);

        paint.setShader(new LinearGradient(
                rect.centerX(), rect.top, rect.centerX(), rect.top + edgeH,
                Color.argb(topAlpha, 0, 0, 0), 0x00000000, Shader.TileMode.CLAMP));
        canvas.drawRect(rect.left, rect.top, rect.right, rect.top + edgeH, paint);

        paint.setShader(new LinearGradient(
                rect.centerX(), rect.bottom, rect.centerX(), rect.bottom - edgeH,
                Color.argb(botAlpha, 0, 0, 0), 0x00000000, Shader.TileMode.CLAMP));
        canvas.drawRect(rect.left, rect.bottom - edgeH, rect.right, rect.bottom, paint);

        // Subtle rim specular highlight along the curved shoulder
        paint.setShader(new LinearGradient(
                rect.left, rect.top, rect.left + edgeW * 0.55f, rect.top + edgeH * 0.55f,
                0x20FFFFFF, 0x00FFFFFF, Shader.TileMode.CLAMP));
        canvas.drawRect(rect.left, rect.top, rect.right, rect.bottom, paint);

        paint.setShader(null);
        canvas.restore();
    }

    private void drawRearBrandingBlock(
            Canvas canvas,
            ShellColor sc,
            float cx,
            float cy,
            float availW,
            float bh,
            float sinRx,
            float sinRy
    ) {
        int etchColor = sc.chin;
        int etchBase = Color.argb(185, Color.red(etchColor), Color.green(etchColor), Color.blue(etchColor));

        switch (rearProfile.branding) {
            case KINDLE_LEGACY: {
                float textPx = Math.max(dp(11.5f), Math.min(dp(18.5f), availW * 0.125f));
                brandWordmarkPaint.setTypeface(Typeface.create("sans-serif-medium", Typeface.NORMAL));
                brandWordmarkPaint.setTextScaleX(0.97f);
                brandWordmarkPaint.setLetterSpacing(0.08f);
                brandWordmarkPaint.setTextSize(textPx);

                brandWordmarkPaint.setColor(0x2A000000);
                canvas.drawText("kindle", cx - dp(0.6f), cy - dp(0.6f), brandWordmarkPaint);
                brandWordmarkPaint.setColor(etchBase);
                canvas.drawText("kindle", cx, cy, brandWordmarkPaint);
                brandWordmarkPaint.setTextScaleX(1f);
                break;
            }
            case KINDLE_MODERN: {
                float textPx = Math.max(dp(11f), Math.min(dp(17.5f), availW * 0.118f));
                brandWordmarkPaint.setTypeface(Typeface.create("sans-serif-light", Typeface.NORMAL));
                brandWordmarkPaint.setTextScaleX(0.96f);
                brandWordmarkPaint.setLetterSpacing(0.05f);
                brandWordmarkPaint.setTextSize(textPx);

                brandWordmarkPaint.setColor(0x22000000);
                canvas.drawText("kindle", cx - dp(0.5f), cy - dp(0.5f), brandWordmarkPaint);
                brandWordmarkPaint.setColor(etchBase);
                canvas.drawText("kindle", cx, cy, brandWordmarkPaint);
                brandWordmarkPaint.setTextScaleX(1f);
                break;
            }
            case AMAZON_SMILE: {
                float textPx = Math.max(dp(12f), Math.min(dp(19f), availW * 0.14f));
                float smileH = Math.max(dp(4.5f), bh * 0.028f);
                drawAmazonWordmarkWithSmile(canvas, cx, cy, textPx, smileH, etchBase, 0x28000000, sinRx, sinRy);
                break;
            }
            case SMILE_IRIDESCENT: {
                float smileW = availW * 0.42f;
                float smileH = Math.max(dp(7.8f), smileW * 0.21f);
                drawTaperedSmile(canvas, cx, cy, smileW, smileH, etchBase, true, sinRx, sinRy);
                break;
            }
            case SMILE_ONLY:
            default: {
                float smileW = availW * 0.41f;
                float smileH = Math.max(dp(7.5f), smileW * 0.205f);
                drawTaperedSmile(canvas, cx, cy, smileW, smileH, etchBase, false, sinRx, sinRy);
                break;
            }
        }
    }

    private void drawAmazonWordmarkWithSmile(
            Canvas canvas,
            float cx,
            float cy,
            float textPx,
            float smileH,
            int fillColor,
            int bevelColor,
            float sinRx,
            float sinRy
    ) {
        brandWordmarkPaint.setTypeface(Typeface.create("sans-serif", Typeface.BOLD));
        brandWordmarkPaint.setTextScaleX(1.06f);
        brandWordmarkPaint.setLetterSpacing(-0.045f);
        brandWordmarkPaint.setTextSize(textPx);

        float wordY = cy - textPx * 0.16f;
        brandWordmarkPaint.setColor(bevelColor);
        canvas.drawText("amazon", cx - dp(0.45f), wordY - dp(0.45f), brandWordmarkPaint);
        brandWordmarkPaint.setColor(fillColor);
        canvas.drawText("amazon", cx, wordY, brandWordmarkPaint);

        float wordW = brandWordmarkPaint.measureText("amazon");
        float smileCx = cx - wordW * 0.13f;
        float smileW = wordW * 0.60f;
        float smileCy = wordY + textPx * 0.19f;
        drawTaperedSmile(canvas, smileCx, smileCy, smileW, smileH, fillColor, false, sinRx, sinRy);
        brandWordmarkPaint.setTextScaleX(1f);
    }

    private void drawTaperedSmile(
            Canvas canvas,
            float cx,
            float cy,
            float smileW,
            float smileH,
            int baseColor,
            boolean iridescent,
            float sinRx,
            float sinRy
    ) {
        float x0 = cx - smileW * 0.48f;
        float y0 = cy - smileH * 0.34f;
        float x1 = cx + smileW * 0.38f;
        float y1 = cy - smileH * 0.14f;
        float bellyTopY = cy + smileH * 0.42f;
        float bellyBotY = cy + smileH * 0.94f;

        logoPath.reset();
        logoPath.moveTo(x0, y0);
        logoPath.cubicTo(
                cx - smileW * 0.16f, bellyTopY,
                cx + smileW * 0.13f, bellyTopY,
                x1, y1
        );
        logoPath.lineTo(x1 + smileW * 0.015f, y1 + smileH * 0.16f);
        logoPath.cubicTo(
                cx + smileW * 0.15f, bellyBotY,
                cx - smileW * 0.16f, bellyBotY,
                x0 - smileW * 0.01f, y0 + smileH * 0.09f
        );
        logoPath.close();

        // Sleek curved chevron arrowhead hugging the right tip
        float ax = x1 + smileW * 0.042f;
        float ay = y1 + smileH * 0.03f;
        float arrowBackW = smileW * 0.115f;
        float arrowFwdW = smileW * 0.038f;
        float arrowUpH = smileH * 0.28f;
        float arrowDownH = smileH * 0.62f;
        smilePath.reset();
        smilePath.moveTo(ax - arrowBackW, ay - arrowUpH);
        smilePath.quadTo(ax - arrowBackW * 0.22f, ay - arrowUpH * 0.72f, ax + arrowFwdW, ay - arrowUpH * 0.24f);
        smilePath.quadTo(ax + arrowFwdW * 0.18f, ay + arrowDownH * 0.52f, ax - arrowBackW * 0.36f, ay + arrowDownH);
        smilePath.quadTo(ax - arrowBackW * 0.16f, ay + arrowDownH * 0.32f, ax - arrowFwdW * 0.22f, ay + arrowDownH * 0.06f);
        smilePath.close();

        // Subtle deboss bevel shadow + bottom micro-highlight
        paint.setShader(null);
        paint.setStyle(Paint.Style.FILL);
        paint.setColor(0x28000000);
        canvas.save();
        canvas.translate(-dp(0.45f), -dp(0.45f));
        canvas.drawPath(logoPath, paint);
        canvas.drawPath(smilePath, paint);
        canvas.restore();

        paint.setColor(0x18FFFFFF);
        canvas.save();
        canvas.translate(dp(0.4f), dp(0.45f));
        canvas.drawPath(logoPath, paint);
        canvas.drawPath(smilePath, paint);
        canvas.restore();

        if (iridescent) {
            float shift = smileW * 0.45f * sinRy + smileH * 0.6f * sinRx;
            paint.setColor(Color.WHITE);
            paint.setAlpha(215);
            paint.setShader(new LinearGradient(
                    x0 + shift, cy - smileH, x1 + shift, cy + smileH,
                    new int[]{
                            lerpColor(baseColor, 0xFF60A5FA, 0.55f),
                            lerpColor(baseColor, 0xFFC084FC, 0.58f),
                            lerpColor(baseColor, 0xFFF472B6, 0.55f),
                            lerpColor(baseColor, 0xFF34D399, 0.52f)
                    },
                    new float[]{0f, 0.34f, 0.68f, 1f},
                    Shader.TileMode.CLAMP));
        } else {
            paint.setShader(null);
            paint.setColor(baseColor);
        }
        canvas.drawPath(logoPath, paint);
        canvas.drawPath(smilePath, paint);
        paint.setShader(null);
    }

    private void drawLowerBackInfo(Canvas canvas, ShellColor sc, float cx, float baselineY, float availW, float bh) {
        String regNo = hardwareSpec.realRegulatoryModelNo;
        if (regNo == null || regNo.isEmpty()) {
            return;
        }
        int etchColor = sc.chin;
        if (rearProfile.architecture == RearArchitecture.REPAIRABLE_SEAM) {
            microEtchPaint.setTextSize(dp(4.2f));
            microEtchPaint.setColor(etchColor);
            microEtchPaint.setAlpha(95);
            canvas.drawText("amazon.com/devicesupport  ·  INPUT 5V ⎓ 1.5A", cx, baselineY - dp(6.5f), microEtchPaint);
            drawRegulatorySymbolRow(canvas, cx, baselineY + dp(1.5f), etchColor, 95);
        } else {
            microEtchPaint.setTextSize(dp(4.6f));
            microEtchPaint.setColor(etchColor);
            microEtchPaint.setAlpha(82);
            canvas.drawText("MODEL NO: " + regNo + "  ·  INPUT: 5V 0.5A", cx, baselineY - dp(6.5f), microEtchPaint);
            drawRegulatorySymbolRow(canvas, cx, baselineY + dp(1.5f), etchColor, 82);
        }
    }

    private void drawRegulatorySymbolRow(Canvas canvas, float cx, float cy, int etchColor, int alpha) {
        int col = Color.argb(alpha, Color.red(etchColor), Color.green(etchColor), Color.blue(etchColor));
        microEtchPaint.setTextSize(dp(5.2f));
        microEtchPaint.setColor(col);
        microEtchPaint.setAlpha(alpha);
        canvas.drawText("FC   CE", cx - dp(12f), cy + dp(1.8f), microEtchPaint);

        // Miniature crossed-out wheelie bin (WEEE)
        float bx = cx + dp(5f);
        paint.setShader(null);
        paint.setStyle(Paint.Style.STROKE);
        paint.setStrokeWidth(dp(0.75f));
        paint.setColor(col);
        canvas.drawRect(bx - dp(2.2f), cy - dp(2.6f), bx + dp(2.2f), cy + dp(2.2f), paint);
        canvas.drawLine(bx - dp(2.8f), cy - dp(2.6f), bx + dp(2.8f), cy - dp(2.6f), paint);
        canvas.drawLine(bx - dp(3.0f), cy - dp(3.0f), bx + dp(3.0f), cy + dp(2.6f), paint);
        canvas.drawLine(bx + dp(3.0f), cy - dp(3.0f), bx - dp(3.0f), cy + dp(2.6f), paint);

        // Miniature circular compliance / recycling ring
        float rx = cx + dp(15f);
        canvas.drawCircle(rx, cy - dp(0.2f), dp(2.5f), paint);
        canvas.drawCircle(rx, cy - dp(0.2f), dp(0.9f), paint);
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
