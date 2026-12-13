package cn.legadobox.companion.remote;

import android.Manifest;
import android.animation.Animator;
import android.animation.AnimatorListenerAdapter;
import android.animation.ObjectAnimator;
import android.animation.ValueAnimator;
import android.app.Activity;
import android.app.AlertDialog;
import android.content.DialogInterface;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.content.res.ColorStateList;
import android.content.res.Configuration;
import android.graphics.Color;
import android.graphics.Insets;
import android.graphics.Typeface;
import android.graphics.drawable.GradientDrawable;
import android.graphics.drawable.RippleDrawable;
import android.os.Build;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.provider.Settings;
import android.text.TextUtils;
import android.util.TypedValue;
import android.view.GestureDetector;
import android.view.Gravity;
import android.view.KeyEvent;
import android.view.MotionEvent;
import android.view.View;
import android.view.ViewGroup;
import android.view.WindowInsets;
import android.view.WindowInsetsController;
import android.view.WindowManager;
import android.view.animation.DecelerateInterpolator;
import android.view.animation.OvershootInterpolator;
import android.view.animation.PathInterpolator;
import android.widget.FrameLayout;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.SeekBar;
import android.widget.TextView;
import cn.legadobox.companion.R;
import cn.legadobox.companion.net.KindleBoxApi;
import cn.legadobox.companion.net.KindleBoxApi.ActionResult;
import cn.legadobox.companion.net.KindleBoxApi.TurnPageResult;
import cn.legadobox.companion.remote.RemoteModels.DeviceTapConfig;
import cn.legadobox.companion.remote.RemoteModels.RemoteDeviceTarget;
import cn.legadobox.companion.ui.KindleShellPalette;
import cn.legadobox.companion.ui.KindleShellPalette.ShellColor;
import java.util.List;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

public class RemoteTurnActivity extends Activity implements RemoteTurnDispatcher.Listener {
    public static final String EXTRA_OPEN_SWITCHER = "open_switcher";
    private static final int REQ_NOTIF_PERM = 2001;

    private static volatile boolean foreground = false;

    public static boolean isForeground() {
        return foreground;
    }

    private final Handler uiHandler = new Handler(Looper.getMainLooper());
    private final ExecutorService bgExecutor = Executors.newCachedThreadPool();

    private boolean isDarkTheme;
    private int cBg;
    private int cCard;
    private int cSurface;
    private int cBorder;
    private int cInk;
    private int cMuted;
    private int cOk;
    private int cWarn;
    private int cPrimary;
    private int cPrimaryText;
    private int cRipple;

    private int insetTopPx = 0;
    private int insetBottomPx = 0;
    private int insetLeftPx = 0;
    private int insetRightPx = 0;

    private FrameLayout rootLayout;
    private LinearLayout mainColumn;
    private LinearLayout topBar;
    private LinearLayout statusRow;
    private LinearLayout prevCard;
    private LinearLayout nextCard;
    private LinearLayout bottomActionRow;

    private View deviceDotView;
    private TextView devicePillNameTv;
    private TextView devicePillChevronTv;
    private TextView statusLeftTv;
    private TextView statusRightTv;

    private TextView prevKeyBadge;
    private TextView nextKeyBadge;
    private TextView nextFeedbackPill;

    private LinearLayout cloakBtn;
    private LinearLayout bgLockBtn;
    private TextView bgLockIconTv;
    private TextView bgLockLabelTv;
    private LinearLayout refreshBtn;

    private FrameLayout cloakOverlay;
    private LinearLayout cloakDriftBox;
    private View cloakDotView;
    private TextView cloakDeviceTv;
    private TextView cloakPulseTv;
    private TextView cloakHintTv;
    private boolean cloakActive = false;
    private float savedBrightness = WindowManager.LayoutParams.BRIGHTNESS_OVERRIDE_NONE;
    private ObjectAnimator cloakDriftAnim;

    private FrameLayout sheetOverlay;
    private boolean sheetClosing = false;
    private int sessionTurnCount = 0;
    private long lastLatencyMs = -1L;

    private final Runnable hideNextFeedbackTask = new Runnable() {
        @Override
        public void run() {
            if (nextFeedbackPill != null) {
                nextFeedbackPill.animate()
                        .alpha(0f)
                        .translationY(dp(6))
                        .setDuration(180L)
                        .withEndAction(new Runnable() {
                            @Override
                            public void run() {
                                if (nextFeedbackPill != null) {
                                    nextFeedbackPill.setVisibility(View.INVISIBLE);
                                }
                            }
                        })
                        .start();
            }
        }
    };

    private final Runnable clearCloakPulseTask = new Runnable() {
        @Override
        public void run() {
            if (cloakPulseTv != null && cloakActive) {
                cloakPulseTv.setText("按侧边音量键翻页");
                cloakPulseTv.setTextColor(Color.parseColor("#9CA3AF"));
            }
        }
    };

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        initThemeColors();
        applySystemBarStyle();
        buildUi();
        setContentView(rootLayout);
        setupWindowInsets();
        bindAllState();
        runEntranceAnimation();

        if (getIntent() != null && getIntent().getBooleanExtra(EXTRA_OPEN_SWITCHER, false)) {
            uiHandler.postDelayed(new Runnable() {
                @Override
                public void run() {
                    showDeviceSwitcherSheet();
                }
            }, 220L);
        }
    }

    @Override
    protected void onNewIntent(Intent intent) {
        super.onNewIntent(intent);
        setIntent(intent);
        bindAllState();
        if (intent != null && intent.getBooleanExtra(EXTRA_OPEN_SWITCHER, false)) {
            showDeviceSwitcherSheet();
        }
    }

    @Override
    protected void onResume() {
        super.onResume();
        foreground = true;
        RemoteTurnDispatcher.getInstance().addListener(this);
        bindAllState();
    }

    @Override
    protected void onPause() {
        foreground = false;
        RemoteTurnDispatcher.getInstance().removeListener(this);
        if (cloakActive) {
            exitCloakMode(false);
        }
        super.onPause();
    }

    @Override
    protected void onDestroy() {
        uiHandler.removeCallbacksAndMessages(null);
        if (cloakDriftAnim != null) {
            cloakDriftAnim.cancel();
            cloakDriftAnim = null;
        }
        bgExecutor.shutdownNow();
        super.onDestroy();
    }

    @Override
    public void finish() {
        super.finish();
        overridePendingTransition(R.anim.remote_parent_in, R.anim.remote_exit);
    }

    @Override
    public void onBackPressed() {
        if (sheetOverlay != null && sheetOverlay.getVisibility() == View.VISIBLE) {
            dismissSheet();
            return;
        }
        if (cloakActive) {
            exitCloakMode(true);
            return;
        }
        super.onBackPressed();
    }

    @Override
    public boolean dispatchKeyEvent(KeyEvent event) {
        if (event != null) {
            int code = event.getKeyCode();
            if (code == KeyEvent.KEYCODE_VOLUME_UP || code == KeyEvent.KEYCODE_VOLUME_DOWN) {
                if (event.getAction() == KeyEvent.ACTION_DOWN && event.getRepeatCount() == 0) {
                    boolean isVolDown = code == KeyEvent.KEYCODE_VOLUME_DOWN;
                    boolean volDownIsNext = RemotePrefs.isVolDownIsNext(this);
                    boolean isNext = (isVolDown == volDownIsNext);

                    RemoteHaptics.vibratePress(this);
                    if (!cloakActive) {
                        playCardKeyPulse(isNext ? nextCard : prevCard);
                    }
                    RemoteTurnDispatcher.getInstance().dispatchVolumeKey(this, isVolDown, false);
                }
                return true;
            }
        }
        return super.dispatchKeyEvent(event);
    }

    @Override
    public void onRequestPermissionsResult(int requestCode, String[] permissions, int[] grantResults) {
        super.onRequestPermissionsResult(requestCode, permissions, grantResults);
        if (requestCode == REQ_NOTIF_PERM) {
            startLockscreenModeInternal();
        }
    }

    private void initThemeColors() {
        isDarkTheme = (getResources().getConfiguration().uiMode & Configuration.UI_MODE_NIGHT_MASK)
                == Configuration.UI_MODE_NIGHT_YES;
        if (isDarkTheme) {
            cBg = Color.parseColor("#0B0C0E");
            cCard = Color.parseColor("#16181C");
            cSurface = Color.parseColor("#1F2329");
            cBorder = Color.parseColor("#2A2F38");
            cInk = Color.parseColor("#F3F4F6");
            cMuted = Color.parseColor("#9CA3AF");
            cOk = Color.parseColor("#22C55E");
            cWarn = Color.parseColor("#F59E0B");
            cPrimary = Color.parseColor("#F3F4F6");
            cPrimaryText = Color.parseColor("#111827");
            cRipple = 0x26FFFFFF;
        } else {
            cBg = Color.parseColor("#F7F8FA");
            cCard = Color.parseColor("#FFFFFF");
            cSurface = Color.parseColor("#F1F3F6");
            cBorder = Color.parseColor("#E5E7EB");
            cInk = Color.parseColor("#111827");
            cMuted = Color.parseColor("#6B7280");
            cOk = Color.parseColor("#16A34A");
            cWarn = Color.parseColor("#D97706");
            cPrimary = Color.parseColor("#111827");
            cPrimaryText = Color.parseColor("#FFFFFF");
            cRipple = 0x160F172A;
        }
    }

    @SuppressWarnings("deprecation")
    private void applySystemBarStyle() {
        getWindow().setStatusBarColor(Color.TRANSPARENT);
        getWindow().setNavigationBarColor(Color.TRANSPARENT);
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            getWindow().setNavigationBarContrastEnforced(false);
            getWindow().setStatusBarContrastEnforced(false);
        }
        View decor = getWindow().getDecorView();
        boolean lightBar = !isDarkTheme && !cloakActive;
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            getWindow().setDecorFitsSystemWindows(false);
            WindowInsetsController wic = decor != null ? decor.getWindowInsetsController() : null;
            if (wic != null) {
                int mask = WindowInsetsController.APPEARANCE_LIGHT_STATUS_BARS
                        | WindowInsetsController.APPEARANCE_LIGHT_NAVIGATION_BARS;
                wic.setSystemBarsAppearance(lightBar ? mask : 0, mask);
            }
        } else if (decor != null) {
            int flags = View.SYSTEM_UI_FLAG_LAYOUT_STABLE
                    | View.SYSTEM_UI_FLAG_LAYOUT_FULLSCREEN
                    | View.SYSTEM_UI_FLAG_LAYOUT_HIDE_NAVIGATION;
            if (lightBar) {
                flags |= View.SYSTEM_UI_FLAG_LIGHT_STATUS_BAR | View.SYSTEM_UI_FLAG_LIGHT_NAVIGATION_BAR;
            }
            decor.setSystemUiVisibility(flags);
        }
    }

    private void setupWindowInsets() {
        rootLayout.setOnApplyWindowInsetsListener(new View.OnApplyWindowInsetsListener() {
            @Override
            public WindowInsets onApplyWindowInsets(View v, WindowInsets insets) {
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
                    Insets sys = insets.getInsets(WindowInsets.Type.systemBars());
                    insetLeftPx = sys.left;
                    insetTopPx = sys.top;
                    insetRightPx = sys.right;
                    insetBottomPx = sys.bottom;
                } else {
                    insetLeftPx = insets.getSystemWindowInsetLeft();
                    insetTopPx = insets.getSystemWindowInsetTop();
                    insetRightPx = insets.getSystemWindowInsetRight();
                    insetBottomPx = insets.getSystemWindowInsetBottom();
                }
                applyInsetsPadding();
                return insets;
            }
        });
        rootLayout.requestApplyInsets();
    }

    private void applyInsetsPadding() {
        if (mainColumn != null) {
            mainColumn.setPadding(
                    dp(18) + insetLeftPx,
                    dp(10) + insetTopPx,
                    dp(18) + insetRightPx,
                    dp(16) + insetBottomPx
            );
        }
        if (cloakOverlay != null) {
            cloakOverlay.setPadding(insetLeftPx, insetTopPx, insetRightPx, insetBottomPx);
        }
    }

    private void buildUi() {
        rootLayout = new FrameLayout(this);
        rootLayout.setBackgroundColor(cBg);

        mainColumn = new LinearLayout(this);
        mainColumn.setOrientation(LinearLayout.VERTICAL);
        mainColumn.setClipToPadding(false);
        mainColumn.setClipChildren(false);

        // 1. Top Bar: [X]   [● My KT7 · 86% ▾]   [⚙]
        topBar = new LinearLayout(this);
        topBar.setOrientation(LinearLayout.HORIZONTAL);
        topBar.setGravity(Gravity.CENTER_VERTICAL);
        topBar.setPadding(0, dp(4), 0, dp(8));

        FrameLayout closeBtn = makeCircleIconBtn("✕", 16f, new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                RemoteHaptics.vibratePress(RemoteTurnActivity.this);
                finish();
            }
        });
        topBar.addView(closeBtn, new LinearLayout.LayoutParams(dp(40), dp(40)));

        LinearLayout centerWrap = new LinearLayout(this);
        centerWrap.setGravity(Gravity.CENTER);

        LinearLayout devicePill = new LinearLayout(this);
        devicePill.setOrientation(LinearLayout.HORIZONTAL);
        devicePill.setGravity(Gravity.CENTER_VERTICAL);
        devicePill.setPadding(dp(13), dp(8), dp(13), dp(8));
        devicePill.setBackground(makeRippleRoundedBg(cCard, cBorder, cRipple, dp(99)));
        devicePill.setElevation(dp(1));

        deviceDotView = new View(this);
        LinearLayout.LayoutParams dotLp = new LinearLayout.LayoutParams(dp(8), dp(8));
        dotLp.setMarginEnd(dp(7));
        devicePill.addView(deviceDotView, dotLp);

        devicePillNameTv = new TextView(this);
        devicePillNameTv.setTextColor(cInk);
        devicePillNameTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13.5f);
        devicePillNameTv.setTypeface(Typeface.DEFAULT_BOLD);
        devicePillNameTv.setSingleLine(true);
        devicePillNameTv.setEllipsize(TextUtils.TruncateAt.END);
        devicePillNameTv.setMaxWidth(dp(175));
        devicePill.addView(devicePillNameTv);

        devicePillChevronTv = new TextView(this);
        devicePillChevronTv.setText("▾");
        devicePillChevronTv.setTextColor(cMuted);
        devicePillChevronTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12f);
        devicePillChevronTv.setPadding(dp(5), 0, 0, 0);
        devicePill.addView(devicePillChevronTv);

        devicePill.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                RemoteHaptics.vibratePress(RemoteTurnActivity.this);
                showDeviceSwitcherSheet();
            }
        });
        centerWrap.addView(devicePill);
        topBar.addView(centerWrap, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        FrameLayout settingsBtn = makeCircleIconBtn("⚙", 17f, new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                RemoteHaptics.vibratePress(RemoteTurnActivity.this);
                showSettingsSheet();
            }
        });
        topBar.addView(settingsBtn, new LinearLayout.LayoutParams(dp(40), dp(40)));
        mainColumn.addView(topBar, new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));

        // 2. Subtle Status Row
        statusRow = new LinearLayout(this);
        statusRow.setOrientation(LinearLayout.HORIZONTAL);
        statusRow.setGravity(Gravity.CENTER_VERTICAL);
        statusRow.setPadding(dp(4), dp(2), dp(4), dp(10));

        statusLeftTv = new TextView(this);
        statusLeftTv.setTextColor(cMuted);
        statusLeftTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
        statusLeftTv.setSingleLine(true);
        statusLeftTv.setEllipsize(TextUtils.TruncateAt.END);
        statusRow.addView(statusLeftTv, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        statusRightTv = new TextView(this);
        statusRightTv.setTextColor(cMuted);
        statusRightTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12f);
        statusRightTv.setTypeface(Typeface.MONOSPACE);
        statusRightTv.setSingleLine(true);
        statusRow.addView(statusRightTv);
        mainColumn.addView(statusRow, new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));

        // 3. Asymmetric Tactile Cards (34% Prev / 66% Next)
        LinearLayout cardsCol = new LinearLayout(this);
        cardsCol.setOrientation(LinearLayout.VERTICAL);
        cardsCol.setClipChildren(false);
        cardsCol.setClipToPadding(false);

        prevCard = buildTactileTurnCard(false);
        LinearLayout.LayoutParams prevLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, 0, 34f);
        prevLp.bottomMargin = dp(12);
        cardsCol.addView(prevCard, prevLp);

        nextCard = buildTactileTurnCard(true);
        LinearLayout.LayoutParams nextLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, 0, 66f);
        cardsCol.addView(nextCard, nextLp);

        LinearLayout.LayoutParams cardsLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f);
        cardsLp.bottomMargin = dp(12);
        mainColumn.addView(cardsCol, cardsLp);

        // 4. Bottom 3 Compact Action Buttons
        bottomActionRow = new LinearLayout(this);
        bottomActionRow.setOrientation(LinearLayout.HORIZONTAL);
        bottomActionRow.setClipChildren(false);

        cloakBtn = buildBottomActionTile("🌙", "伪息屏", new Runnable() {
            @Override
            public void run() {
                enterCloakMode();
            }
        });
        LinearLayout.LayoutParams cLp = new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f);
        cLp.setMarginEnd(dp(10));
        bottomActionRow.addView(cloakBtn, cLp);

        bgLockBtn = buildBottomActionTile("🔒", "锁屏·关", new Runnable() {
            @Override
            public void run() {
                toggleLockscreenMode();
            }
        });
        bgLockIconTv = (TextView) bgLockBtn.getChildAt(0);
        bgLockLabelTv = (TextView) bgLockBtn.getChildAt(1);
        LinearLayout.LayoutParams bLp = new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f);
        bLp.setMarginEnd(dp(10));
        bottomActionRow.addView(bgLockBtn, bLp);

        refreshBtn = buildBottomActionTile("✨", "全刷", new Runnable() {
            @Override
            public void run() {
                triggerKindleRefresh();
            }
        });
        bottomActionRow.addView(refreshBtn, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        mainColumn.addView(bottomActionRow, new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));

        rootLayout.addView(mainColumn, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));

        // 5. OLED Pure-Black Cloak Overlay
        buildCloakOverlay();
        rootLayout.addView(cloakOverlay, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));

        // 6. Bottom Sheet Overlay
        sheetOverlay = new FrameLayout(this);
        sheetOverlay.setBackgroundColor(Color.parseColor("#73000000"));
        sheetOverlay.setVisibility(View.GONE);
        sheetOverlay.setClickable(true);
        sheetOverlay.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                dismissSheet();
            }
        });
        rootLayout.addView(sheetOverlay, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));
    }

    private FrameLayout makeCircleIconBtn(String glyph, float textSp, final View.OnClickListener listener) {
        FrameLayout wrap = new FrameLayout(this);
        wrap.setBackground(makeRippleRoundedBg(cCard, cBorder, cRipple, dp(20)));
        wrap.setElevation(dp(1));
        TextView tv = new TextView(this);
        tv.setText(glyph);
        tv.setTextColor(cInk);
        tv.setTextSize(TypedValue.COMPLEX_UNIT_SP, textSp);
        tv.setGravity(Gravity.CENTER);
        wrap.addView(tv, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));
        wrap.setOnClickListener(listener);
        return wrap;
    }

    private LinearLayout buildTactileTurnCard(final boolean isNext) {
        final LinearLayout card = new LinearLayout(this);
        card.setOrientation(LinearLayout.VERTICAL);
        card.setGravity(Gravity.CENTER);
        card.setPadding(dp(20), dp(18), dp(20), dp(18));
        card.setClickable(true);
        card.setFocusable(false);
        card.setBackground(makeRoundedCardBg(cCard, cBorder, dp(28)));
        card.setElevation(dp(isNext ? 3f : 2f));

        TextView badge = new TextView(this);
        badge.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12f);
        badge.setTypeface(Typeface.DEFAULT_BOLD);
        badge.setPadding(dp(12), dp(5), dp(12), dp(5));
        if (isNext) {
            badge.setTextColor(cPrimaryText);
            badge.setBackground(makeRoundedCardBg(cPrimary, Color.TRANSPARENT, dp(99)));
            nextKeyBadge = badge;
        } else {
            badge.setTextColor(cMuted);
            badge.setBackground(makeRoundedCardBg(cSurface, Color.TRANSPARENT, dp(99)));
            prevKeyBadge = badge;
        }
        LinearLayout.LayoutParams bLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        bLp.bottomMargin = dp(isNext ? 12 : 8);
        card.addView(badge, bLp);

        TextView title = new TextView(this);
        title.setText(isNext ? "下一页" : "上一页");
        title.setTextColor(cInk);
        title.setTextSize(TypedValue.COMPLEX_UNIT_SP, isNext ? 26f : 19f);
        title.setTypeface(Typeface.DEFAULT_BOLD);
        title.setLetterSpacing(-0.02f);
        card.addView(title);

        if (isNext) {
            // Subtle transient feedback pill (only visible right after an action; NO static hint text!)
            nextFeedbackPill = new TextView(this);
            nextFeedbackPill.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12f);
            nextFeedbackPill.setTypeface(Typeface.DEFAULT_BOLD);
            nextFeedbackPill.setTextColor(cPrimaryText);
            nextFeedbackPill.setBackground(makeRoundedCardBg(cPrimary, Color.TRANSPARENT, dp(99)));
            nextFeedbackPill.setPadding(dp(12), dp(5), dp(12), dp(5));
            nextFeedbackPill.setVisibility(View.INVISIBLE);
            nextFeedbackPill.setAlpha(0f);
            LinearLayout.LayoutParams fLp = new LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT);
            fLp.topMargin = dp(18);
            card.addView(nextFeedbackPill, fLp);
        }

        final float baseElev = dp(isNext ? 3f : 2f);
        final float pressedElev = dp(0.5f);
        card.setOnTouchListener(new View.OnTouchListener() {
            private boolean pointerInside = false;

            @Override
            public boolean onTouch(View v, MotionEvent event) {
                switch (event.getActionMasked()) {
                    case MotionEvent.ACTION_DOWN:
                        pointerInside = true;
                        RemoteHaptics.vibratePress(RemoteTurnActivity.this);
                        v.animate().cancel();
                        v.animate()
                                .scaleX(0.955f)
                                .scaleY(0.955f)
                                .setDuration(85L)
                                .setInterpolator(new DecelerateInterpolator(2f))
                                .start();
                        v.setElevation(pressedElev);
                        v.setBackground(makeRoundedCardBg(cSurface, cBorder, dp(28)));
                        return true;
                    case MotionEvent.ACTION_MOVE:
                        boolean nowInside = event.getX() >= 0 && event.getX() <= v.getWidth()
                                && event.getY() >= 0 && event.getY() <= v.getHeight();
                        if (pointerInside && !nowInside) {
                            pointerInside = false;
                            restoreCardVisual(v, baseElev);
                        }
                        return true;
                    case MotionEvent.ACTION_UP:
                        if (pointerInside) {
                            pointerInside = false;
                            restoreCardVisual(v, baseElev);
                            RemoteTurnDispatcher.getInstance().dispatchTurn(
                                    RemoteTurnActivity.this,
                                    isNext ? "next" : "prev",
                                    false,
                                    true
                            );
                        }
                        return true;
                    case MotionEvent.ACTION_CANCEL:
                        pointerInside = false;
                        restoreCardVisual(v, baseElev);
                        return true;
                    default:
                        return false;
                }
            }
        });

        return card;
    }

    private void restoreCardVisual(View v, float baseElev) {
        v.animate().cancel();
        v.animate()
                .scaleX(1f)
                .scaleY(1f)
                .setDuration(220L)
                .setInterpolator(new OvershootInterpolator(1.6f))
                .start();
        v.setElevation(baseElev);
        v.setBackground(makeRoundedCardBg(cCard, cBorder, dp(28)));
    }

    private void playCardKeyPulse(final View card) {
        if (card == null) return;
        final float baseElev = dp(card == nextCard ? 3f : 2f);
        card.animate().cancel();
        card.setElevation(dp(0.5f));
        card.setBackground(makeRoundedCardBg(cSurface, cBorder, dp(28)));
        card.animate()
                .scaleX(0.955f)
                .scaleY(0.955f)
                .setDuration(80L)
                .setInterpolator(new DecelerateInterpolator(2f))
                .withEndAction(new Runnable() {
                    @Override
                    public void run() {
                        restoreCardVisual(card, baseElev);
                    }
                })
                .start();
    }

    private LinearLayout buildBottomActionTile(String emoji, String label, final Runnable action) {
        LinearLayout tile = new LinearLayout(this);
        tile.setOrientation(LinearLayout.VERTICAL);
        tile.setGravity(Gravity.CENTER);
        tile.setPadding(dp(8), dp(12), dp(8), dp(12));
        tile.setBackground(makeRippleRoundedBg(cCard, cBorder, cRipple, dp(20)));
        tile.setElevation(dp(1));

        TextView iconTv = new TextView(this);
        iconTv.setText(emoji);
        iconTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 16f);
        tile.addView(iconTv);

        TextView labelTv = new TextView(this);
        labelTv.setText(label);
        labelTv.setTextColor(cInk);
        labelTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
        labelTv.setTypeface(Typeface.DEFAULT_BOLD);
        labelTv.setPadding(0, dp(4), 0, 0);
        labelTv.setSingleLine(true);
        tile.addView(labelTv);

        tile.setOnTouchListener(new View.OnTouchListener() {
            @Override
            public boolean onTouch(View v, MotionEvent event) {
                if (event.getActionMasked() == MotionEvent.ACTION_DOWN) {
                    v.animate().cancel();
                    v.animate().scaleX(0.95f).scaleY(0.95f).setDuration(75L).start();
                } else if (event.getActionMasked() == MotionEvent.ACTION_UP
                        || event.getActionMasked() == MotionEvent.ACTION_CANCEL) {
                    v.animate().cancel();
                    v.animate().scaleX(1f).scaleY(1f).setDuration(180L).setInterpolator(new OvershootInterpolator(1.4f)).start();
                }
                return false;
            }
        });
        tile.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                RemoteHaptics.vibratePress(RemoteTurnActivity.this);
                action.run();
            }
        });
        return tile;
    }

    private void buildCloakOverlay() {
        cloakOverlay = new FrameLayout(this);
        cloakOverlay.setBackgroundColor(Color.BLACK);
        cloakOverlay.setVisibility(View.GONE);
        cloakOverlay.setAlpha(0f);
        cloakOverlay.setClickable(true);
        cloakOverlay.setKeepScreenOn(true);

        TextView topTag = new TextView(this);
        topTag.setText("伪息屏防误触 · OLED 省电中");
        topTag.setTextColor(Color.parseColor("#374151"));
        topTag.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12f);
        FrameLayout.LayoutParams topLp = new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT,
                Gravity.TOP | Gravity.CENTER_HORIZONTAL);
        topLp.topMargin = dp(34);
        cloakOverlay.addView(topTag, topLp);

        cloakDriftBox = new LinearLayout(this);
        cloakDriftBox.setOrientation(LinearLayout.VERTICAL);
        cloakDriftBox.setGravity(Gravity.CENTER);

        LinearLayout chip = new LinearLayout(this);
        chip.setOrientation(LinearLayout.HORIZONTAL);
        chip.setGravity(Gravity.CENTER_VERTICAL);
        chip.setPadding(dp(12), dp(5), dp(12), dp(5));
        chip.setBackground(makeRoundedCardBg(Color.TRANSPARENT, Color.parseColor("#1F2937"), dp(99)));

        cloakDotView = new View(this);
        LinearLayout.LayoutParams dLp = new LinearLayout.LayoutParams(dp(7), dp(7));
        dLp.setMarginEnd(dp(6));
        chip.addView(cloakDotView, dLp);

        cloakDeviceTv = new TextView(this);
        cloakDeviceTv.setTextColor(Color.parseColor("#6B7280"));
        cloakDeviceTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
        chip.addView(cloakDeviceTv);

        cloakDriftBox.addView(chip, new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT));

        cloakPulseTv = new TextView(this);
        cloakPulseTv.setText("按侧边音量键翻页");
        cloakPulseTv.setTextColor(Color.parseColor("#9CA3AF"));
        cloakPulseTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 15f);
        cloakPulseTv.setTypeface(Typeface.DEFAULT_BOLD);
        cloakPulseTv.setPadding(0, dp(14), 0, dp(6));
        cloakDriftBox.addView(cloakPulseTv);

        cloakHintTv = new TextView(this);
        cloakHintTv.setTextColor(Color.parseColor("#4B5563"));
        cloakHintTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12f);
        cloakDriftBox.addView(cloakHintTv);

        cloakOverlay.addView(cloakDriftBox, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT, Gravity.CENTER));

        TextView bottomWake = new TextView(this);
        bottomWake.setText("双击屏幕任意位置退出伪息屏");
        bottomWake.setTextColor(Color.parseColor("#374151"));
        bottomWake.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
        FrameLayout.LayoutParams botLp = new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT,
                Gravity.BOTTOM | Gravity.CENTER_HORIZONTAL);
        botLp.bottomMargin = dp(40);
        cloakOverlay.addView(bottomWake, botLp);

        final GestureDetector detector = new GestureDetector(this, new GestureDetector.SimpleOnGestureListener() {
            @Override
            public boolean onDoubleTap(MotionEvent e) {
                RemoteHaptics.vibratePress(RemoteTurnActivity.this);
                exitCloakMode(true);
                return true;
            }
        });
        cloakOverlay.setOnTouchListener(new View.OnTouchListener() {
            @Override
            public boolean onTouch(View v, MotionEvent event) {
                detector.onTouchEvent(event);
                return true;
            }
        });
    }

    private void enterCloakMode() {
        if (cloakActive) return;
        cloakActive = true;
        WindowManager.LayoutParams lp = getWindow().getAttributes();
        savedBrightness = lp.screenBrightness;
        lp.screenBrightness = 0.01f;
        getWindow().setAttributes(lp);
        applySystemBarStyle();

        bindCloakInfo();
        cloakOverlay.setVisibility(View.VISIBLE);
        cloakOverlay.animate().cancel();
        cloakOverlay.setAlpha(0f);
        cloakOverlay.animate().alpha(1f).setDuration(220L).start();

        if (cloakDriftAnim != null) cloakDriftAnim.cancel();
        cloakDriftAnim = ObjectAnimator.ofFloat(cloakDriftBox, "translationY", -dp(14), dp(14));
        cloakDriftAnim.setDuration(12000L);
        cloakDriftAnim.setRepeatCount(ValueAnimator.INFINITE);
        cloakDriftAnim.setRepeatMode(ValueAnimator.REVERSE);
        cloakDriftAnim.start();
    }

    private void exitCloakMode(boolean animate) {
        if (!cloakActive) return;
        cloakActive = false;
        WindowManager.LayoutParams lp = getWindow().getAttributes();
        lp.screenBrightness = savedBrightness;
        getWindow().setAttributes(lp);
        applySystemBarStyle();

        if (cloakDriftAnim != null) {
            cloakDriftAnim.cancel();
            cloakDriftAnim = null;
        }
        if (animate) {
            cloakOverlay.animate().cancel();
            cloakOverlay.animate()
                    .alpha(0f)
                    .setDuration(180L)
                    .withEndAction(new Runnable() {
                        @Override
                        public void run() {
                            if (cloakOverlay != null && !cloakActive) {
                                cloakOverlay.setVisibility(View.GONE);
                            }
                        }
                    })
                    .start();
        } else {
            cloakOverlay.setVisibility(View.GONE);
            cloakOverlay.setAlpha(0f);
        }
    }

    private void bindCloakInfo() {
        RemoteDeviceTarget target = RemotePrefs.resolveActiveDevice(this);
        boolean ok = target != null && target.online && !target.sleeping;
        GradientDrawable dot = new GradientDrawable();
        dot.setShape(GradientDrawable.OVAL);
        dot.setColor(ok ? Color.parseColor("#15803D") : Color.parseColor("#B45309"));
        cloakDotView.setBackground(dot);

        if (target != null) {
            String bat = target.batteryLevel >= 0 ? (" · " + target.batteryLevel + "%") : "";
            cloakDeviceTv.setText(target.displayName + bat);
        } else {
            cloakDeviceTv.setText("未选择 Kindle");
        }
        boolean volDownNext = RemotePrefs.isVolDownIsNext(this);
        cloakHintTv.setText(volDownNext ? "音量- 下一页 · 音量+ 上一页" : "音量+ 下一页 · 音量- 上一页");
    }

    private void runEntranceAnimation() {
        View[] sequence = new View[]{topBar, statusRow, prevCard, nextCard, bottomActionRow};
        PathInterpolator interp = new PathInterpolator(0.2f, 0.9f, 0.2f, 1f);
        for (int i = 0; i < sequence.length; i++) {
            View v = sequence[i];
            if (v == null) continue;
            v.setAlpha(0f);
            v.setTranslationY(dp(18));
            v.animate()
                    .alpha(1f)
                    .translationY(0f)
                    .setStartDelay(i * 42L)
                    .setDuration(290L)
                    .setInterpolator(interp)
                    .start();
        }
    }

    private void bindAllState() {
        List<RemoteDeviceTarget> all = RemotePrefs.loadDevices(this);
        RemoteDeviceTarget active = RemotePrefs.resolveActiveDevice(this);

        GradientDrawable dotBg = new GradientDrawable();
        dotBg.setShape(GradientDrawable.OVAL);
        if (active == null || !active.online) {
            dotBg.setColor(cMuted);
        } else if (active.sleeping) {
            dotBg.setColor(cWarn);
        } else {
            dotBg.setColor(cOk);
        }
        deviceDotView.setBackground(dotBg);

        if (active == null) {
            devicePillNameTv.setText("未连接 Kindle");
        } else {
            String bat = active.batteryLevel >= 0 ? (" · " + active.batteryLevel + "%") : "";
            devicePillNameTv.setText(active.displayName + bat);
        }
        devicePillChevronTv.setVisibility(all.size() > 1 ? View.VISIBLE : View.GONE);

        if (active == null) {
            statusLeftTv.setText("请先在设备主页发现或绑定一台 Kindle");
        } else if (!active.online) {
            statusLeftTv.setText("设备当前离线 · 点上方胶囊可切换");
        } else if (active.sleeping) {
            statusLeftTv.setText("Kindle 已休眠 · 翻页指令自动忽略");
        } else if (lastLatencyMs > 0) {
            statusLeftTv.setText("音量键已接管 · 延迟 " + lastLatencyMs + "ms");
        } else {
            statusLeftTv.setText("音量键已接管 · 等待翻页");
        }

        boolean bgOn = RemotePrefs.isBgActive(this);
        String engine = RemotePrefs.getBgEngine(this);
        if (bgOn) {
            statusRightTv.setText(RemotePrefs.ENGINE_ACCESSIBILITY.equals(engine) ? "锁屏盲按·无障" : "锁屏盲按·媒体");
            statusRightTv.setTextColor(cOk);
        } else {
            statusRightTv.setText(sessionTurnCount > 0 ? ("已翻 " + sessionTurnCount + " 页") : "实时直连");
            statusRightTv.setTextColor(cMuted);
        }

        boolean volDownIsNext = RemotePrefs.isVolDownIsNext(this);
        prevKeyBadge.setText(volDownIsNext ? "音量 +" : "音量 -");
        nextKeyBadge.setText(volDownIsNext ? "音量 -" : "音量 +");

        if (bgOn) {
            bgLockBtn.setBackground(makeRippleRoundedBg(cPrimary, Color.TRANSPARENT, cRipple, dp(20)));
            bgLockIconTv.setTextColor(cPrimaryText);
            bgLockLabelTv.setTextColor(cPrimaryText);
            bgLockLabelTv.setText(RemotePrefs.ENGINE_ACCESSIBILITY.equals(engine) ? "锁屏·无障" : "锁屏·媒体");
        } else {
            bgLockBtn.setBackground(makeRippleRoundedBg(cCard, cBorder, cRipple, dp(20)));
            bgLockIconTv.setTextColor(cInk);
            bgLockLabelTv.setTextColor(cInk);
            bgLockLabelTv.setText("锁屏·关");
        }

        if (cloakActive) {
            bindCloakInfo();
        }
    }

    private void toggleLockscreenMode() {
        if (RemotePrefs.isBgActive(this)) {
            RemoteVolumeService.stop(this);
            showInlineToast("已关闭后台锁屏盲按");
            bindAllState();
            return;
        }
        String engine = RemotePrefs.getBgEngine(this);
        if (RemotePrefs.ENGINE_ACCESSIBILITY.equals(engine)
                && !RemoteVolumeAccessibilityService.isServiceEnabled(this)) {
            promptEnableAccessibility();
            return;
        }
        if (Build.VERSION.SDK_INT >= 33
                && checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED) {
            requestPermissions(new String[]{Manifest.permission.POST_NOTIFICATIONS}, REQ_NOTIF_PERM);
            return;
        }
        startLockscreenModeInternal();
    }

    private void startLockscreenModeInternal() {
        String engine = RemotePrefs.getBgEngine(this);
        if (RemotePrefs.ENGINE_ACCESSIBILITY.equals(engine)
                && !RemoteVolumeAccessibilityService.isServiceEnabled(this)) {
            promptEnableAccessibility();
            return;
        }
        RemoteVolumeService.start(this);
        String label = RemotePrefs.ENGINE_ACCESSIBILITY.equals(engine) ? "无障碍通道" : "媒体通道";
        showInlineToast("已开启锁屏盲按（" + label + "）");
        bindAllState();
    }

    private void promptEnableAccessibility() {
        new AlertDialog.Builder(this)
                .setTitle("需要开启无障碍翻页服务")
                .setMessage("您当前选择了「无障碍服务」模式（可边听歌边翻页）。请前往系统无障碍设置，找到并开启「LegadoBox」。\n\n若不想授权无障碍，也可以在设置中切回「媒体通道」模式。")
                .setPositiveButton("去开启", new DialogInterface.OnClickListener() {
                    @Override
                    public void onClick(DialogInterface dialog, int which) {
                        try {
                            startActivity(new Intent(Settings.ACTION_ACCESSIBILITY_SETTINGS));
                        } catch (Exception ignored) {
                            showInlineToast("无法打开无障碍设置，请手动前往系统设置");
                        }
                    }
                })
                .setNeutralButton("切回媒体通道", new DialogInterface.OnClickListener() {
                    @Override
                    public void onClick(DialogInterface dialog, int which) {
                        RemotePrefs.setBgEngine(RemoteTurnActivity.this, RemotePrefs.ENGINE_MEDIA);
                        RemoteVolumeService.start(RemoteTurnActivity.this);
                        showInlineToast("已切至媒体通道并开启锁屏盲按");
                        bindAllState();
                    }
                })
                .setNegativeButton("取消", null)
                .show();
    }

    private void triggerKindleRefresh() {
        final RemoteDeviceTarget target = RemotePrefs.resolveActiveDevice(this);
        if (target == null || target.ip.isEmpty()) {
            RemoteHaptics.vibrateErrorDouble(this);
            showInlineToast("未选择在线 Kindle");
            return;
        }
        showInlineToast("正在发送全刷指令…");
        bgExecutor.execute(new Runnable() {
            @Override
            public void run() {
                final ActionResult res = KindleBoxApi.refreshDevice(target.ip, target.port, target.clientToken);
                uiHandler.post(new Runnable() {
                    @Override
                    public void run() {
                        if (res.ok) {
                            showInlineToast("已全刷清残影");
                        } else {
                            RemoteHaptics.vibrateErrorDouble(RemoteTurnActivity.this);
                            showInlineToast(!res.error.isEmpty() ? res.error : "全刷失败");
                        }
                    }
                });
            }
        });
    }

    private void showInlineToast(String msg) {
        if (nextFeedbackPill == null) return;
        uiHandler.removeCallbacks(hideNextFeedbackTask);
        nextFeedbackPill.setText(msg);
        nextFeedbackPill.setVisibility(View.VISIBLE);
        nextFeedbackPill.animate().cancel();
        nextFeedbackPill.setAlpha(0f);
        nextFeedbackPill.setTranslationY(dp(6));
        nextFeedbackPill.animate()
                .alpha(1f)
                .translationY(0f)
                .setDuration(150L)
                .start();
        uiHandler.postDelayed(hideNextFeedbackTask, 1400L);
    }

    @Override
    public void onTurnResult(String deviceId, String direction, TurnPageResult result) {
        if (result == null) return;
        if (result.ok) {
            sessionTurnCount++;
            lastLatencyMs = result.latencyMs;
            String dirLabel = "prev".equals(direction) ? "上一页" : "下一页";
            showInlineToast(dirLabel + " · " + result.latencyMs + "ms");
            if (cloakActive && cloakPulseTv != null) {
                uiHandler.removeCallbacks(clearCloakPulseTask);
                cloakPulseTv.setText(dirLabel + " · " + result.latencyMs + "ms");
                cloakPulseTv.setTextColor(Color.parseColor("#E5E7EB"));
                uiHandler.postDelayed(clearCloakPulseTask, 900L);
            }
        } else {
            String err = !result.error.isEmpty() ? result.error : "翻页失败";
            showInlineToast(err);
            if (cloakActive && cloakPulseTv != null) {
                uiHandler.removeCallbacks(clearCloakPulseTask);
                cloakPulseTv.setText(result.sleeping ? "Kindle 已休眠，未翻页" : err);
                cloakPulseTv.setTextColor(Color.parseColor("#F59E0B"));
                uiHandler.postDelayed(clearCloakPulseTask, 1200L);
            }
        }
        bindAllState();
    }

    @Override
    public void onTargetChanged(RemoteDeviceTarget target) {
        lastLatencyMs = -1L;
        bindAllState();
    }

    @Override
    public void onBgStateChanged(boolean active, String engine) {
        bindAllState();
    }

    private void showDeviceSwitcherSheet() {
        List<RemoteDeviceTarget> list = RemotePrefs.loadDevices(this);
        String activeId = RemotePrefs.getActiveDeviceId(this);

        LinearLayout sheet = buildBottomSheetContainer();
        LinearLayout header = new LinearLayout(this);
        header.setOrientation(LinearLayout.HORIZONTAL);
        header.setGravity(Gravity.CENTER_VERTICAL);
        header.setPadding(dp(4), dp(4), dp(4), dp(12));

        TextView title = new TextView(this);
        title.setText("切换控制的 Kindle");
        title.setTextColor(cInk);
        title.setTextSize(TypedValue.COMPLEX_UNIT_SP, 16f);
        title.setTypeface(Typeface.DEFAULT_BOLD);
        header.addView(title, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        final TextView refreshLabel = new TextView(this);
        refreshLabel.setText("刷新状态");
        refreshLabel.setTextColor(cMuted);
        refreshLabel.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13f);
        refreshLabel.setPadding(dp(10), dp(6), dp(10), dp(6));
        refreshLabel.setBackground(makeRippleRoundedBg(cSurface, Color.TRANSPARENT, cRipple, dp(99)));
        refreshLabel.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                refreshLabel.setText("探测中…");
                probeAllDevicesOnlineState(new Runnable() {
                    @Override
                    public void run() {
                        if (sheetOverlay.getVisibility() == View.VISIBLE) {
                            showDeviceSwitcherSheet();
                        }
                        bindAllState();
                    }
                });
            }
        });
        header.addView(refreshLabel);
        sheet.addView(header);

        if (list.isEmpty()) {
            TextView empty = new TextView(this);
            empty.setText("暂无已保存的 Kindle 设备，请先在首页扫码或发现设备");
            empty.setTextColor(cMuted);
            empty.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13f);
            empty.setPadding(dp(8), dp(20), dp(8), dp(20));
            sheet.addView(empty);
        } else {
            ScrollView scroll = new ScrollView(this);
            scroll.setOverScrollMode(View.OVER_SCROLL_NEVER);
            LinearLayout itemsCol = new LinearLayout(this);
            itemsCol.setOrientation(LinearLayout.VERTICAL);

            for (int i = 0; i < list.size(); i++) {
                final RemoteDeviceTarget d = list.get(i);
                boolean selected = d.deviceId.equals(activeId);

                LinearLayout row = new LinearLayout(this);
                row.setOrientation(LinearLayout.HORIZONTAL);
                row.setGravity(Gravity.CENTER_VERTICAL);
                row.setPadding(dp(14), dp(12), dp(14), dp(12));
                row.setBackground(makeRippleRoundedBg(
                        selected ? cSurface : cBg,
                        selected ? cInk : cBorder,
                        cRipple,
                        dp(18)
                ));
                if (!d.online) row.setAlpha(0.62f);

                String prof = KindleShellPalette.resolveProfileId(d.modelFamily, d.modelCode, d.model);
                ShellColor sc = KindleShellPalette.resolveColor(prof, d.shellColorId);
                View colorDot = new View(this);
                GradientDrawable cd = new GradientDrawable();
                cd.setShape(GradientDrawable.OVAL);
                cd.setColor(sc.mid);
                cd.setStroke(dp(1), cBorder);
                colorDot.setBackground(cd);
                LinearLayout.LayoutParams cdLp = new LinearLayout.LayoutParams(dp(16), dp(16));
                cdLp.setMarginEnd(dp(12));
                row.addView(colorDot, cdLp);

                LinearLayout infoCol = new LinearLayout(this);
                infoCol.setOrientation(LinearLayout.VERTICAL);

                TextView nameTv = new TextView(this);
                String batStr = d.batteryLevel >= 0 ? (" · " + d.batteryLevel + "%") : "";
                nameTv.setText(d.displayName + batStr);
                nameTv.setTextColor(cInk);
                nameTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 14.5f);
                nameTv.setTypeface(Typeface.DEFAULT_BOLD);
                nameTv.setSingleLine(true);
                nameTv.setEllipsize(TextUtils.TruncateAt.END);
                infoCol.addView(nameTv);

                TextView subTv = new TextView(this);
                String sub;
                if (!d.online) {
                    sub = "离线 / 未启动 LegadoBox";
                } else if (d.sleeping) {
                    sub = "已休眠";
                } else if (!d.recentBookName.isEmpty()) {
                    sub = "在线 · 在读《" + d.recentBookName + "》";
                } else {
                    sub = "在线 · " + d.ip;
                }
                subTv.setText(sub);
                subTv.setTextColor(cMuted);
                subTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12f);
                subTv.setSingleLine(true);
                subTv.setEllipsize(TextUtils.TruncateAt.END);
                subTv.setPadding(0, dp(2), 0, 0);
                infoCol.addView(subTv);

                row.addView(infoCol, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

                TextView tagTv = new TextView(this);
                tagTv.setText(selected ? "✓" : (d.online ? "切换" : "离线"));
                tagTv.setTextColor(selected ? cInk : cMuted);
                tagTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13.5f);
                tagTv.setTypeface(Typeface.DEFAULT_BOLD);
                tagTv.setPadding(dp(8), 0, 0, 0);
                row.addView(tagTv);

                row.setOnClickListener(new View.OnClickListener() {
                    @Override
                    public void onClick(View v) {
                        RemoteHaptics.vibratePress(RemoteTurnActivity.this);
                        RemotePrefs.setActiveDeviceId(RemoteTurnActivity.this, d.deviceId);
                        lastLatencyMs = -1L;
                        RemoteTurnDispatcher.getInstance().notifyTargetChanged(d);
                        if (RemotePrefs.isBgActive(RemoteTurnActivity.this)) {
                            RemoteVolumeService.syncNotification(RemoteTurnActivity.this);
                        }
                        dismissSheet();
                        bindAllState();
                        showInlineToast("已切换至 " + d.displayName);
                    }
                });

                LinearLayout.LayoutParams rLp = new LinearLayout.LayoutParams(
                        ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
                if (i < list.size() - 1) rLp.bottomMargin = dp(8);
                itemsCol.addView(row, rLp);
            }
            scroll.addView(itemsCol);
            sheet.addView(scroll, new LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));
        }

        presentBottomSheet(sheet);
    }

    private void probeAllDevicesOnlineState(final Runnable onDone) {
        final List<RemoteDeviceTarget> list = RemotePrefs.loadDevices(this);
        bgExecutor.execute(new Runnable() {
            @Override
            public void run() {
                for (RemoteDeviceTarget d : list) {
                    if (d.ip == null || d.ip.trim().isEmpty()) {
                        d.online = false;
                        continue;
                    }
                    boolean ok = KindleBoxApi.isDeviceReachable(d.ip, d.port, d.deviceId, 1200);
                    d.online = ok;
                    if (!ok) d.sleeping = false;
                }
                RemotePrefs.saveDevices(RemoteTurnActivity.this, list);
                uiHandler.post(onDone);
            }
        });
    }

    private void showSettingsSheet() {
        final RemoteDeviceTarget active = RemotePrefs.resolveActiveDevice(this);
        final String devId = active != null ? active.deviceId : "";
        final DeviceTapConfig tapCfg = RemotePrefs.getTapConfig(this, devId);

        LinearLayout sheet = buildBottomSheetContainer();

        ScrollView scroll = new ScrollView(this);
        scroll.setOverScrollMode(View.OVER_SCROLL_NEVER);
        LinearLayout content = new LinearLayout(this);
        content.setOrientation(LinearLayout.VERTICAL);

        TextView headerTv = new TextView(this);
        headerTv.setText(active != null ? ("遥控设置 · " + active.displayName) : "遥控设置");
        headerTv.setTextColor(cInk);
        headerTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 16f);
        headerTv.setTypeface(Typeface.DEFAULT_BOLD);
        headerTv.setPadding(dp(4), dp(2), dp(4), dp(12));
        content.addView(headerTv);

        // Card 1: Key mapping & haptics
        LinearLayout keyCard = makeSheetSectionCard();
        LinearLayout mapRow = new LinearLayout(this);
        mapRow.setOrientation(LinearLayout.HORIZONTAL);
        mapRow.setGravity(Gravity.CENTER_VERTICAL);

        LinearLayout mapCol = new LinearLayout(this);
        mapCol.setOrientation(LinearLayout.VERTICAL);
        TextView mapTitle = new TextView(this);
        mapTitle.setText("音量键方向");
        mapTitle.setTextColor(cInk);
        mapTitle.setTextSize(TypedValue.COMPLEX_UNIT_SP, 14f);
        mapTitle.setTypeface(Typeface.DEFAULT_BOLD);
        mapCol.addView(mapTitle);

        final TextView mapSub = new TextView(this);
        mapSub.setText(RemotePrefs.isVolDownIsNext(this) ? "音量- 下一页 · 音量+ 上一页" : "音量+ 下一页 · 音量- 上一页");
        mapSub.setTextColor(cMuted);
        mapSub.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12f);
        mapCol.addView(mapSub);
        mapRow.addView(mapCol, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        TextView swapBtn = makeMiniPill("对调", false);
        swapBtn.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                RemoteHaptics.vibratePress(RemoteTurnActivity.this);
                boolean next = !RemotePrefs.isVolDownIsNext(RemoteTurnActivity.this);
                RemotePrefs.setVolDownIsNext(RemoteTurnActivity.this, next);
                mapSub.setText(next ? "音量- 下一页 · 音量+ 上一页" : "音量+ 下一页 · 音量- 上一页");
                bindAllState();
            }
        });
        mapRow.addView(swapBtn);
        keyCard.addView(mapRow);

        View sep1 = makeHairlineSep();
        keyCard.addView(sep1);

        LinearLayout hapRow = new LinearLayout(this);
        hapRow.setOrientation(LinearLayout.HORIZONTAL);
        hapRow.setGravity(Gravity.CENTER_VERTICAL);
        LinearLayout hapCol = new LinearLayout(this);
        hapCol.setOrientation(LinearLayout.VERTICAL);
        TextView hapTitle = new TextView(this);
        hapTitle.setText("震动反馈");
        hapTitle.setTextColor(cInk);
        hapTitle.setTextSize(TypedValue.COMPLEX_UNIT_SP, 14f);
        hapTitle.setTypeface(Typeface.DEFAULT_BOLD);
        hapCol.addView(hapTitle);
        TextView hapSub = new TextView(this);
        hapSub.setText("按卡片与音量键轻震 · 休眠失败双短震");
        hapSub.setTextColor(cMuted);
        hapSub.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12f);
        hapCol.addView(hapSub);
        hapRow.addView(hapCol, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        final TextView hapToggle = makeMiniPill(
                RemotePrefs.isHapticEnabled(this) ? "开启" : "关闭",
                RemotePrefs.isHapticEnabled(this)
        );
        hapToggle.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                boolean next = !RemotePrefs.isHapticEnabled(RemoteTurnActivity.this);
                RemotePrefs.setHapticEnabled(RemoteTurnActivity.this, next);
                if (next) RemoteHaptics.vibratePress(RemoteTurnActivity.this);
                styleMiniPill(hapToggle, next ? "开启" : "关闭", next);
            }
        });
        hapRow.addView(hapToggle);
        keyCard.addView(hapRow);
        content.addView(keyCard);

        // Card 2: Lockscreen background engine
        LinearLayout bgCard = makeSheetSectionCard();
        TextView bgTitle = new TextView(this);
        bgTitle.setText("真锁屏盲按方式");
        bgTitle.setTextColor(cInk);
        bgTitle.setTextSize(TypedValue.COMPLEX_UNIT_SP, 14f);
        bgTitle.setTypeface(Typeface.DEFAULT_BOLD);
        bgTitle.setPadding(0, 0, 0, dp(8));
        bgCard.addView(bgTitle);

        final LinearLayout[] optRows = new LinearLayout[2];
        final String curEngine = RemotePrefs.getBgEngine(this);
        final boolean accEnabled = RemoteVolumeAccessibilityService.isServiceEnabled(this);

        optRows[0] = buildEngineOptionRow(
                "媒体通道（推荐·免无障碍）",
                "即开即用，锁屏有效；看书时暂不可同步用手机听歌",
                RemotePrefs.ENGINE_MEDIA.equals(curEngine),
                new View.OnClickListener() {
                    @Override
                    public void onClick(View v) {
                        RemoteHaptics.vibratePress(RemoteTurnActivity.this);
                        RemotePrefs.setBgEngine(RemoteTurnActivity.this, RemotePrefs.ENGINE_MEDIA);
                        styleEngineOptionRow(optRows[0], true);
                        styleEngineOptionRow(optRows[1], false);
                        if (RemotePrefs.isBgActive(RemoteTurnActivity.this)) {
                            RemoteVolumeService.start(RemoteTurnActivity.this);
                        }
                        bindAllState();
                    }
                }
        );
        LinearLayout.LayoutParams o0Lp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        o0Lp.bottomMargin = dp(8);
        bgCard.addView(optRows[0], o0Lp);

        optRows[1] = buildEngineOptionRow(
                "无障碍服务" + (accEnabled ? "（已授权）" : "（未开启）"),
                "不抢音乐播放，可边听歌边翻页；需在系统设置开启",
                RemotePrefs.ENGINE_ACCESSIBILITY.equals(curEngine),
                new View.OnClickListener() {
                    @Override
                    public void onClick(View v) {
                        RemoteHaptics.vibratePress(RemoteTurnActivity.this);
                        RemotePrefs.setBgEngine(RemoteTurnActivity.this, RemotePrefs.ENGINE_ACCESSIBILITY);
                        styleEngineOptionRow(optRows[0], false);
                        styleEngineOptionRow(optRows[1], true);
                        if (!RemoteVolumeAccessibilityService.isServiceEnabled(RemoteTurnActivity.this)) {
                            if (RemotePrefs.isBgActive(RemoteTurnActivity.this)) {
                                RemoteVolumeService.stop(RemoteTurnActivity.this);
                            }
                            promptEnableAccessibility();
                        } else if (RemotePrefs.isBgActive(RemoteTurnActivity.this)) {
                            RemoteVolumeService.start(RemoteTurnActivity.this);
                        }
                        bindAllState();
                    }
                }
        );
        bgCard.addView(optRows[1]);
        content.addView(bgCard);

        // Card 3: Tap Calibration per device
        LinearLayout calCard = makeSheetSectionCard();
        LinearLayout calHead = new LinearLayout(this);
        calHead.setOrientation(LinearLayout.HORIZONTAL);
        calHead.setGravity(Gravity.CENTER_VERTICAL);
        TextView calTitle = new TextView(this);
        calTitle.setText("点击位置校准（独立保存）");
        calTitle.setTextColor(cInk);
        calTitle.setTextSize(TypedValue.COMPLEX_UNIT_SP, 14f);
        calTitle.setTypeface(Typeface.DEFAULT_BOLD);
        calHead.addView(calTitle, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        final TextView calValTv = new TextView(this);
        calValTv.setText(tapCfg.marginPct + "% / " + (100 - tapCfg.marginPct) + "%");
        calValTv.setTextColor(cMuted);
        calValTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
        calValTv.setTypeface(Typeface.MONOSPACE);
        calHead.addView(calValTv);
        calCard.addView(calHead);

        SeekBar marginSeek = new SeekBar(this);
        marginSeek.setMax(22); // 10..32
        marginSeek.setProgress(Math.max(0, Math.min(22, tapCfg.marginPct - 10)));
        marginSeek.setPadding(dp(4), dp(10), dp(4), dp(6));
        marginSeek.setOnSeekBarChangeListener(new SeekBar.OnSeekBarChangeListener() {
            @Override
            public void onProgressChanged(SeekBar seekBar, int progress, boolean fromUser) {
                tapCfg.marginPct = 10 + progress;
                calValTv.setText(tapCfg.marginPct + "% / " + (100 - tapCfg.marginPct) + "%");
            }
            @Override
            public void onStartTrackingTouch(SeekBar seekBar) {}
            @Override
            public void onStopTrackingTouch(SeekBar seekBar) {
                RemotePrefs.saveTapConfig(RemoteTurnActivity.this, devId, tapCfg);
            }
        });
        calCard.addView(marginSeek);

        LinearLayout invRow = new LinearLayout(this);
        invRow.setOrientation(LinearLayout.HORIZONTAL);
        invRow.setGravity(Gravity.CENTER_VERTICAL);
        invRow.setPadding(0, dp(4), 0, dp(10));
        TextView invLabel = new TextView(this);
        invLabel.setText("左右方向反转（横屏或左手习惯可用）");
        invLabel.setTextColor(cMuted);
        invLabel.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
        invRow.addView(invLabel, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        final TextView invToggle = makeMiniPill(tapCfg.invertX ? "已反转" : "默认", tapCfg.invertX);
        invToggle.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                RemoteHaptics.vibratePress(RemoteTurnActivity.this);
                tapCfg.invertX = !tapCfg.invertX;
                RemotePrefs.saveTapConfig(RemoteTurnActivity.this, devId, tapCfg);
                styleMiniPill(invToggle, tapCfg.invertX ? "已反转" : "默认", tapCfg.invertX);
            }
        });
        invRow.addView(invToggle);
        calCard.addView(invRow);

        LinearLayout testRow = new LinearLayout(this);
        testRow.setOrientation(LinearLayout.HORIZONTAL);
        TextView testPrev = makeMiniPill("测试上一页", false);
        testPrev.setGravity(Gravity.CENTER);
        testPrev.setPadding(dp(10), dp(9), dp(10), dp(9));
        testPrev.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                RemoteHaptics.vibratePress(RemoteTurnActivity.this);
                RemoteTurnDispatcher.getInstance().dispatchTurn(RemoteTurnActivity.this, "prev", false, true);
            }
        });
        LinearLayout.LayoutParams tpLp = new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f);
        tpLp.setMarginEnd(dp(8));
        testRow.addView(testPrev, tpLp);

        TextView testNext = makeMiniPill("测试下一页", false);
        testNext.setGravity(Gravity.CENTER);
        testNext.setPadding(dp(10), dp(9), dp(10), dp(9));
        testNext.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                RemoteHaptics.vibratePress(RemoteTurnActivity.this);
                RemoteTurnDispatcher.getInstance().dispatchTurn(RemoteTurnActivity.this, "next", false, true);
            }
        });
        testRow.addView(testNext, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
        calCard.addView(testRow);

        content.addView(calCard);
        scroll.addView(content);
        sheet.addView(scroll);
        presentBottomSheet(sheet);
    }

    private LinearLayout makeSheetSectionCard() {
        LinearLayout card = new LinearLayout(this);
        card.setOrientation(LinearLayout.VERTICAL);
        card.setPadding(dp(14), dp(12), dp(14), dp(12));
        card.setBackground(makeRoundedCardBg(cBg, cBorder, dp(18)));
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        lp.bottomMargin = dp(10);
        card.setLayoutParams(lp);
        return card;
    }

    private LinearLayout buildEngineOptionRow(String title, String desc, boolean selected, View.OnClickListener click) {
        LinearLayout row = new LinearLayout(this);
        row.setOrientation(LinearLayout.VERTICAL);
        row.setPadding(dp(12), dp(10), dp(12), dp(10));
        styleEngineOptionRow(row, selected);
        TextView t = new TextView(this);
        t.setText(title);
        t.setTextColor(cInk);
        t.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13f);
        t.setTypeface(Typeface.DEFAULT_BOLD);
        row.addView(t);

        TextView d = new TextView(this);
        d.setText(desc);
        d.setTextColor(cMuted);
        d.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11.5f);
        d.setPadding(0, dp(2), 0, 0);
        row.addView(d);
        row.setOnClickListener(click);
        return row;
    }

    private void styleEngineOptionRow(LinearLayout row, boolean selected) {
        row.setBackground(makeRippleRoundedBg(
                selected ? cSurface : Color.TRANSPARENT,
                selected ? cInk : cBorder,
                cRipple,
                dp(14)
        ));
    }

    private TextView makeMiniPill(String text, boolean active) {
        TextView tv = new TextView(this);
        tv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
        tv.setTypeface(Typeface.DEFAULT_BOLD);
        tv.setPadding(dp(12), dp(6), dp(12), dp(6));
        styleMiniPill(tv, text, active);
        return tv;
    }

    private void styleMiniPill(TextView tv, String text, boolean active) {
        tv.setText(text);
        tv.setTextColor(active ? cPrimaryText : cInk);
        tv.setBackground(makeRippleRoundedBg(
                active ? cPrimary : cSurface,
                active ? Color.TRANSPARENT : cBorder,
                cRipple,
                dp(99)
        ));
    }

    private View makeHairlineSep() {
        View v = new View(this);
        v.setBackgroundColor(cBorder);
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, dp(1));
        lp.topMargin = dp(10);
        lp.bottomMargin = dp(10);
        v.setLayoutParams(lp);
        return v;
    }

    private LinearLayout buildBottomSheetContainer() {
        LinearLayout sheet = new LinearLayout(this);
        sheet.setOrientation(LinearLayout.VERTICAL);
        sheet.setPadding(dp(16), dp(10), dp(16), dp(22) + insetBottomPx);
        sheet.setClickable(true);

        GradientDrawable bg = new GradientDrawable();
        bg.setColor(cCard);
        float r = dp(26);
        bg.setCornerRadii(new float[]{r, r, r, r, 0f, 0f, 0f, 0f});
        bg.setStroke(dp(1), cBorder);
        sheet.setBackground(bg);

        View handle = new View(this);
        GradientDrawable hd = new GradientDrawable();
        hd.setColor(cBorder);
        hd.setCornerRadius(dp(99));
        handle.setBackground(hd);
        LinearLayout.LayoutParams hLp = new LinearLayout.LayoutParams(dp(38), dp(4));
        hLp.gravity = Gravity.CENTER_HORIZONTAL;
        hLp.bottomMargin = dp(10);
        sheet.addView(handle, hLp);
        return sheet;
    }

    private void presentBottomSheet(final LinearLayout sheet) {
        sheetClosing = false;
        sheetOverlay.removeAllViews();
        FrameLayout.LayoutParams lp = new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT, Gravity.BOTTOM);
        sheetOverlay.addView(sheet, lp);
        sheetOverlay.setVisibility(View.VISIBLE);
        sheetOverlay.animate().cancel();
        sheetOverlay.setAlpha(0f);
        sheetOverlay.animate().alpha(1f).setDuration(190L).start();

        sheet.setTranslationY(dp(260));
        sheet.animate()
                .translationY(0f)
                .setDuration(240L)
                .setInterpolator(new PathInterpolator(0.2f, 0.9f, 0.2f, 1f))
                .start();
    }

    private void dismissSheet() {
        if (sheetClosing || sheetOverlay.getVisibility() != View.VISIBLE) return;
        sheetClosing = true;
        View child = sheetOverlay.getChildCount() > 0 ? sheetOverlay.getChildAt(0) : null;
        if (child != null) {
            child.animate().translationY(dp(260)).setDuration(190L).start();
        }
        sheetOverlay.animate().cancel();
        sheetOverlay.animate()
                .alpha(0f)
                .setDuration(190L)
                .setListener(new AnimatorListenerAdapter() {
                    @Override
                    public void onAnimationEnd(Animator animation) {
                        sheetOverlay.setVisibility(View.GONE);
                        sheetOverlay.removeAllViews();
                        sheetOverlay.animate().setListener(null);
                        sheetClosing = false;
                    }
                })
                .start();
    }

    private GradientDrawable makeRoundedCardBg(int fillColor, int strokeColor, int radiusPx) {
        GradientDrawable gd = new GradientDrawable();
        gd.setColor(fillColor);
        gd.setCornerRadius(radiusPx);
        if (strokeColor != Color.TRANSPARENT) {
            gd.setStroke(dp(1), strokeColor);
        }
        return gd;
    }

    private RippleDrawable makeRippleRoundedBg(int fillColor, int strokeColor, int rippleColor, int radiusPx) {
        GradientDrawable content = makeRoundedCardBg(fillColor, strokeColor, radiusPx);
        GradientDrawable mask = new GradientDrawable();
        mask.setColor(Color.WHITE);
        mask.setCornerRadius(radiusPx);
        return new RippleDrawable(ColorStateList.valueOf(rippleColor), content, mask);
    }

    private int dp(float v) {
        return Math.round(v * getResources().getDisplayMetrics().density);
    }
}
