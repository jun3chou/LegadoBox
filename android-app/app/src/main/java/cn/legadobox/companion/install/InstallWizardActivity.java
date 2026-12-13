package cn.legadobox.companion.install;

import android.animation.Animator;
import android.animation.AnimatorListenerAdapter;
import android.app.Activity;
import android.app.PendingIntent;
import android.content.BroadcastReceiver;
import android.content.ClipData;
import android.content.ClipboardManager;
import android.content.Context;
import android.content.Intent;
import android.content.IntentFilter;
import android.content.res.ColorStateList;
import android.content.res.Configuration;
import android.graphics.Color;
import android.graphics.Insets;
import android.graphics.Typeface;
import android.graphics.drawable.GradientDrawable;
import android.graphics.drawable.RippleDrawable;
import android.hardware.usb.UsbDevice;
import android.hardware.usb.UsbManager;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.provider.Settings;
import android.text.InputType;
import android.util.TypedValue;
import android.view.Gravity;
import android.view.View;
import android.view.ViewGroup;
import android.view.Window;
import android.view.WindowInsets;
import android.view.WindowInsetsController;
import android.view.animation.AccelerateInterpolator;
import android.view.animation.DecelerateInterpolator;
import android.widget.EditText;
import android.widget.FrameLayout;
import android.widget.LinearLayout;
import android.widget.ProgressBar;
import android.widget.ScrollView;
import android.widget.TextView;
import cn.legadobox.companion.install.InstallPackageManager.PackageSourceMode;
import cn.legadobox.companion.install.InstallPackageManager.PreseedTrust;
import cn.legadobox.companion.install.InstallPackageManager.ProgressCallback;
import cn.legadobox.companion.install.InstallPackageManager.ResolvedPackage;
import cn.legadobox.companion.install.KindleInstallStageView.StagePhase;
import cn.legadobox.companion.install.KindleInstallStageView.VisualCue;
import cn.legadobox.companion.install.SshKindleInstaller.SshTarget;
import cn.legadobox.companion.install.UsbMtpWriter.DetectedUsbKindle;
import cn.legadobox.companion.install.UsbMtpWriter.KindleUsbMode;
import cn.legadobox.companion.model.DeviceModels;
import cn.legadobox.companion.model.DeviceModels.DiscoveredDevice;
import cn.legadobox.companion.net.KindleBoxApi;
import cn.legadobox.companion.net.KindleBoxApi.AuthCheckResult;
import cn.legadobox.companion.net.LanDiscoveryEngine;
import cn.legadobox.companion.store.DeviceStore;
import java.io.IOException;
import java.util.ArrayList;
import java.util.Collections;
import java.util.List;
import java.util.Map;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

public final class InstallWizardActivity extends Activity {
    public static final String EXTRA_CONNECTED_DEVICE_ID = "connected_device_id";

    private static final int REQ_PICK_LOCAL_ZIP = 2001;
    private static final int REQ_PICK_SAF_TREE = 2002;
    private static final String ACTION_USB_PERMISSION = "cn.legadobox.companion.USB_PERMISSION";

    private enum Screen {
        PACKAGE,
        METHOD,
        USB,
        KOREADER,
        KTERM
    }

    private enum UsbStage {
        WAIT,
        READY,
        INSTALLING,
        DONE
    }

    private enum KrStage {
        GUIDE,
        SCANNING,
        RESULTS,
        INSTALLING,
        DONE
    }

    private enum KtStage {
        PREPARING,
        WAIT,
        PULLING,
        DONE
    }

    private DeviceStore store;
    private UsbManager usbManager;
    private final ExecutorService bgExecutor = Executors.newCachedThreadPool();

    private boolean isDarkTheme = false;
    private int cBg, cCard, cSurface, cBorder, cInk, cMuted, cOk, cInfo, cPrimary, cPrimaryText;
    private int insetLeftPx = 0, insetTopPx = 0, insetRightPx = 0, insetBottomPx = 0;

    private FrameLayout rootOverlayHost;
    private LinearLayout pageRoot;
    private LinearLayout headerRow;
    private TextView headerTitle;
    private KindleInstallStageView heroStageView;
    private ScrollView scrollView;
    private LinearLayout bodyColumn;
    private LinearLayout bottomDock;
    private ProgressBar activeProgressBar;
    private TextView activeProgressText;
    private TextView activeProgressPctText;
    private FrameLayout modalOverlay;
    private View modalScrim;
    private LinearLayout modalSheet;
    private boolean modalOpen = false;
    private TextView toastPill;
    private Runnable toastHideTask;

    private Screen currentScreen = Screen.PACKAGE;
    private PackageSourceMode selectedPkgMode = null;
    private Screen selectedMethod = null;
    private boolean navigating = false;
    private String bundledVersionLabel = "";
    private String cachedVersionLabel = "";
    private boolean checkingOnlinePkg = false;

    // USB state
    private UsbStage usbStage = UsbStage.WAIT;
    private DetectedUsbKindle detectedUsb = null;
    private int usbProgressPct = 0;
    private String usbProgressText = "正在准备工具箱…";
    private boolean pendingAutoMtpAfterPerm = false;
    private boolean usbReceiverRegistered = false;
    private boolean lastUsbUsedSaf = false;
    private String usbLastError = "";

    // KOReader SSH state
    private KrStage krStage = KrStage.GUIDE;
    private List<SshTarget> sshTargets = new ArrayList<>();
    private int krProgressPct = 0;
    private String krProgressText = "正在无线传送工具箱…";
    private boolean krManualExpanded = false;
    private String krManualIp = "";
    private String krManualPort = "2222";
    private String krManualPassword = "";

    // kterm LAN HTTP state
    private KtStage ktStage = KtStage.PREPARING;
    private LanInstallHttpServer ktermServer = null;
    private String ktermCommand = "";
    private int ktProgressPct = 0;
    private String ktProgressText = "正在准备无线传输…";
    private volatile boolean waitingKindleOnline = false;

    private final BroadcastReceiver usbReceiver = new BroadcastReceiver() {
        @Override
        public void onReceive(Context context, Intent intent) {
            if (intent == null) return;
            String act = intent.getAction();
            if (ACTION_USB_PERMISSION.equals(act)) {
                boolean granted = intent.getBooleanExtra(UsbManager.EXTRA_PERMISSION_GRANTED, false);
                if (granted && pendingAutoMtpAfterPerm) {
                    pendingAutoMtpAfterPerm = false;
                    refreshUsbDetection(false);
                    runUsbMtpInstall();
                } else {
                    pendingAutoMtpAfterPerm = false;
                    if (!granted) {
                        showToast("请点「允许」后再试一次", "warn");
                    }
                    refreshUsbDetection(true);
                }
            } else if (UsbManager.ACTION_USB_DEVICE_ATTACHED.equals(act)
                    || UsbManager.ACTION_USB_DEVICE_DETACHED.equals(act)) {
                if (currentScreen == Screen.USB && usbStage != UsbStage.INSTALLING && usbStage != UsbStage.DONE) {
                    refreshUsbDetection(true);
                }
            }
        }
    };

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        store = new DeviceStore(this);
        usbManager = (UsbManager) getSystemService(Context.USB_SERVICE);
        bundledVersionLabel = InstallPackageManager.getBundledVersion(this);
        cachedVersionLabel = InstallPackageManager.getCachedLatestVersion(this);
        initThemeColors();
        buildRootView();
        setContentView(rootOverlayHost);
        applySystemBars();
        registerUsbBroadcasts();
        renderScreen();
        if (heroStageView != null) {
            heroStageView.startAnimation();
        }
    }

    @Override
    protected void onResume() {
        super.onResume();
        if (currentScreen == Screen.USB && (usbStage == UsbStage.WAIT || usbStage == UsbStage.READY)) {
            refreshUsbDetection(true);
        }
    }

    @Override
    protected void onDestroy() {
        waitingKindleOnline = false;
        stopKtermServer();
        if (heroStageView != null) {
            heroStageView.stopAnimation();
        }
        if (usbReceiverRegistered) {
            try {
                unregisterReceiver(usbReceiver);
            } catch (Exception ignored) {
            }
            usbReceiverRegistered = false;
        }
        bgExecutor.shutdownNow();
        super.onDestroy();
    }

    @Override
    public void onBackPressed() {
        if (modalOpen) {
            dismissModal(null);
            return;
        }
        if (currentScreen != Screen.PACKAGE) {
            goBackStep();
            return;
        }
        super.onBackPressed();
    }

    @Override
    protected void onActivityResult(int requestCode, int resultCode, Intent data) {
        super.onActivityResult(requestCode, resultCode, data);
        if (requestCode == REQ_PICK_LOCAL_ZIP && resultCode == RESULT_OK && data != null && data.getData() != null) {
            final Uri picked = data.getData();
            showToast("正在校验安装包…", "info");
            bgExecutor.submit(new Runnable() {
                @Override
                public void run() {
                    try {
                        InstallPackageManager.importCustomLocalZip(InstallWizardActivity.this, picked);
                        runOnUiThread(new Runnable() {
                            @Override
                            public void run() {
                                selectedPkgMode = PackageSourceMode.CUSTOM_LOCAL;
                                showToast("已选好本地安装包", "ok");
                                if (heroStageView != null) heroStageView.nudgeHop();
                                renderScreen();
                            }
                        });
                    } catch (final Exception e) {
                        runOnUiThread(new Runnable() {
                            @Override
                            public void run() {
                                showToast(e.getMessage(), "err");
                            }
                        });
                    }
                }
            });
        } else if (requestCode == REQ_PICK_SAF_TREE && resultCode == RESULT_OK && data != null && data.getData() != null) {
            final Uri treeUri = data.getData();
            try {
                getContentResolver().takePersistableUriPermission(
                        treeUri,
                        Intent.FLAG_GRANT_READ_URI_PERMISSION | Intent.FLAG_GRANT_WRITE_URI_PERMISSION);
            } catch (Exception ignored) {
            }
            runSafInstall(treeUri);
        }
    }

    private void registerUsbBroadcasts() {
        IntentFilter filter = new IntentFilter();
        filter.addAction(ACTION_USB_PERMISSION);
        filter.addAction(UsbManager.ACTION_USB_DEVICE_ATTACHED);
        filter.addAction(UsbManager.ACTION_USB_DEVICE_DETACHED);
        if (Build.VERSION.SDK_INT >= 33) {
            registerReceiver(usbReceiver, filter, Context.RECEIVER_NOT_EXPORTED);
        } else {
            registerReceiver(usbReceiver, filter);
        }
        usbReceiverRegistered = true;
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
            cInfo = Color.parseColor("#60A5FA");
            cPrimary = Color.parseColor("#F9FAFB");
            cPrimaryText = Color.parseColor("#0B0C0E");
        } else {
            cBg = Color.parseColor("#F6F7F9");
            cCard = Color.parseColor("#FFFFFF");
            cSurface = Color.parseColor("#F1F3F6");
            cBorder = Color.parseColor("#E5E7EB");
            cInk = Color.parseColor("#111827");
            cMuted = Color.parseColor("#6B7280");
            cOk = Color.parseColor("#16A34A");
            cInfo = Color.parseColor("#2563EB");
            cPrimary = Color.parseColor("#111827");
            cPrimaryText = Color.parseColor("#FFFFFF");
        }
    }

    private void applySystemBars() {
        Window window = getWindow();
        window.setStatusBarColor(Color.TRANSPARENT);
        window.setNavigationBarColor(Color.TRANSPARENT);
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            window.setNavigationBarContrastEnforced(false);
        }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            window.setDecorFitsSystemWindows(false);
            WindowInsetsController ctrl = window.getInsetsController();
            if (ctrl != null) {
                int mask = WindowInsetsController.APPEARANCE_LIGHT_STATUS_BARS
                        | WindowInsetsController.APPEARANCE_LIGHT_NAVIGATION_BARS;
                ctrl.setSystemBarsAppearance(isDarkTheme ? 0 : mask, mask);
            }
        }
    }

    private void buildRootView() {
        rootOverlayHost = new FrameLayout(this);
        rootOverlayHost.setBackgroundColor(cBg);

        pageRoot = new LinearLayout(this);
        pageRoot.setOrientation(LinearLayout.VERTICAL);

        headerRow = new LinearLayout(this);
        headerRow.setOrientation(LinearLayout.HORIZONTAL);
        headerRow.setGravity(Gravity.CENTER_VERTICAL);
        headerRow.setPadding(0, dp(4), 0, dp(12));

        TextView backBtn = new TextView(this);
        backBtn.setText("‹");
        backBtn.setTextSize(TypedValue.COMPLEX_UNIT_SP, 24);
        backBtn.setTextColor(cInk);
        backBtn.setGravity(Gravity.CENTER);
        backBtn.setBackground(makeRippleRounded(cCard, cBorder, isDarkTheme ? 0x22FFFFFF : 0x120F172A, dp(12)));
        backBtn.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                onBackPressed();
            }
        });
        LinearLayout.LayoutParams backLp = new LinearLayout.LayoutParams(dp(38), dp(38));
        backLp.setMarginEnd(dp(10));
        headerRow.addView(backBtn, backLp);

        headerTitle = new TextView(this);
        headerTitle.setTextColor(cInk);
        headerTitle.setTextSize(TypedValue.COMPLEX_UNIT_SP, 19);
        headerTitle.setTypeface(Typeface.DEFAULT_BOLD);
        headerRow.addView(headerTitle, new LinearLayout.LayoutParams(
                0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
        pageRoot.addView(headerRow);

        heroStageView = new KindleInstallStageView(this, isDarkTheme, cOk, cMuted, cSurface, cBorder);
        heroStageView.setVisibility(View.VISIBLE);
        pageRoot.addView(heroStageView, new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));

        scrollView = new ScrollView(this);
        scrollView.setVerticalScrollBarEnabled(false);
        scrollView.setFillViewport(true);
        bodyColumn = new LinearLayout(this);
        bodyColumn.setOrientation(LinearLayout.VERTICAL);
        bodyColumn.setGravity(Gravity.BOTTOM);
        bodyColumn.setPadding(0, 0, 0, dp(12));
        scrollView.addView(bodyColumn, new ViewGroup.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));
        pageRoot.addView(scrollView, new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f));

        bottomDock = new LinearLayout(this);
        bottomDock.setOrientation(LinearLayout.VERTICAL);
        bottomDock.setGravity(Gravity.CENTER_HORIZONTAL);
        pageRoot.addView(bottomDock, new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));

        rootOverlayHost.addView(pageRoot, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));

        // Modal overlay
        modalOverlay = new FrameLayout(this);
        modalOverlay.setVisibility(View.GONE);
        modalScrim = new View(this);
        modalScrim.setBackgroundColor(isDarkTheme ? 0x99000000 : 0x550F172A);
        modalScrim.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                dismissModal(null);
            }
        });
        modalOverlay.addView(modalScrim, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));

        modalSheet = new LinearLayout(this);
        modalSheet.setOrientation(LinearLayout.VERTICAL);
        modalSheet.setPadding(dp(20), dp(20), dp(20), dp(18));
        modalSheet.setBackground(makeRoundedBg(cCard, cBorder, dp(24)));
        modalSheet.setClickable(true);
        FrameLayout.LayoutParams msLp = new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        msLp.gravity = Gravity.BOTTOM | Gravity.CENTER_HORIZONTAL;
        msLp.setMargins(dp(14), dp(14), dp(14), dp(20));
        modalOverlay.addView(modalSheet, msLp);
        rootOverlayHost.addView(modalOverlay, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));

        // Toast pill
        toastPill = new TextView(this);
        toastPill.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13);
        toastPill.setTypeface(Typeface.DEFAULT_BOLD);
        toastPill.setPadding(dp(16), dp(10), dp(16), dp(10));
        toastPill.setVisibility(View.GONE);
        toastPill.setElevation(dp(8));
        FrameLayout.LayoutParams tpLp = new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        tpLp.gravity = Gravity.BOTTOM | Gravity.CENTER_HORIZONTAL;
        tpLp.bottomMargin = dp(76);
        rootOverlayHost.addView(toastPill, tpLp);

        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            rootOverlayHost.setOnApplyWindowInsetsListener(new View.OnApplyWindowInsetsListener() {
                @Override
                public WindowInsets onApplyWindowInsets(View v, WindowInsets insets) {
                    Insets bars = insets.getInsets(WindowInsets.Type.systemBars());
                    insetLeftPx = bars.left;
                    insetTopPx = bars.top;
                    insetRightPx = bars.right;
                    insetBottomPx = bars.bottom;
                    applyContentInsets();
                    return WindowInsets.CONSUMED;
                }
            });
        } else {
            applyContentInsets();
        }
    }

    private void applyContentInsets() {
        if (pageRoot != null) {
            pageRoot.setPadding(
                    dp(18) + insetLeftPx,
                    dp(12) + insetTopPx,
                    dp(18) + insetRightPx,
                    dp(12) + insetBottomPx);
        }
        if (toastPill != null && toastPill.getLayoutParams() instanceof FrameLayout.LayoutParams) {
            FrameLayout.LayoutParams tpLp = (FrameLayout.LayoutParams) toastPill.getLayoutParams();
            tpLp.bottomMargin = dp(72) + insetBottomPx;
            toastPill.setLayoutParams(tpLp);
        }
    }

    private void goBackStep() {
        if (currentScreen == Screen.METHOD) {
            navigateToScreen(Screen.PACKAGE, false);
        } else if (currentScreen == Screen.USB || currentScreen == Screen.KOREADER || currentScreen == Screen.KTERM) {
            navigateToScreen(Screen.METHOD, false);
        }
    }

    private PackageSourceMode effectivePkgMode() {
        return selectedPkgMode != null ? selectedPkgMode : PackageSourceMode.BUNDLED;
    }

    private void prepareScreenBeforeEnter(Screen target) {
        if (target == Screen.PACKAGE || target == Screen.METHOD) {
            waitingKindleOnline = false;
            stopKtermServer();
        } else if (target == Screen.USB) {
            usbStage = UsbStage.WAIT;
            usbLastError = "";
            refreshUsbDetection(false);
        } else if (target == Screen.KOREADER) {
            krStage = KrStage.GUIDE;
            sshTargets.clear();
        } else if (target == Screen.KTERM) {
            startKtermFlowInternal(false);
        }
    }

    private void navigateToScreen(final Screen next, final boolean forward) {
        if (navigating || next == null || next == currentScreen) return;
        navigating = true;
        scrollView.animate().cancel();
        bottomDock.animate().cancel();
        headerTitle.animate().cancel();

        final float outDx = forward ? -dp(24) : dp(24);
        final float inDx = forward ? dp(36) : -dp(36);
        final DecelerateInterpolator easeOut = new DecelerateInterpolator(2.0f);
        final AccelerateInterpolator easeIn = new AccelerateInterpolator(1.3f);

        scrollView.animate()
                .alpha(0f)
                .translationX(outDx)
                .setDuration(110L)
                .setInterpolator(easeIn)
                .start();
        bottomDock.animate()
                .alpha(0f)
                .translationX(outDx)
                .setDuration(110L)
                .setInterpolator(easeIn)
                .setListener(new AnimatorListenerAdapter() {
                    @Override
                    public void onAnimationEnd(Animator animation) {
                        bottomDock.animate().setListener(null);
                        currentScreen = next;
                        prepareScreenBeforeEnter(next);
                        renderScreen();
                        scrollView.scrollTo(0, 0);
                        if (heroStageView != null) {
                            heroStageView.nudgeHop();
                        }

                        scrollView.setTranslationX(inDx);
                        scrollView.setAlpha(0f);
                        bottomDock.setTranslationX(inDx);
                        bottomDock.setAlpha(0f);
                        headerTitle.setAlpha(0.35f);

                        scrollView.animate()
                                .alpha(1f)
                                .translationX(0f)
                                .setDuration(240L)
                                .setInterpolator(easeOut)
                                .start();
                        headerTitle.animate()
                                .alpha(1f)
                                .setDuration(200L)
                                .setInterpolator(easeOut)
                                .start();
                        bottomDock.animate()
                                .alpha(1f)
                                .translationX(0f)
                                .setDuration(240L)
                                .setInterpolator(easeOut)
                                .setListener(new AnimatorListenerAdapter() {
                                    @Override
                                    public void onAnimationEnd(Animator animation) {
                                        bottomDock.animate().setListener(null);
                                        navigating = false;
                                    }
                                })
                                .start();
                    }
                })
                .start();
    }

    private void renderScreen() {
        activeProgressBar = null;
        activeProgressText = null;
        activeProgressPctText = null;
        bodyColumn.removeAllViews();
        bottomDock.removeAllViews();

        scrollView.setFillViewport(true);
        bodyColumn.setGravity(Gravity.BOTTOM);
        heroStageView.setVisibility(View.VISIBLE);
        heroStageView.startAnimation();

        if (currentScreen == Screen.PACKAGE) {
            headerTitle.setText("选择安装包");
            renderPackageScreen();
        } else if (currentScreen == Screen.METHOD) {
            headerTitle.setText("选择安装方式");
            renderMethodScreen();
        } else if (currentScreen == Screen.USB) {
            headerTitle.setText("数据线安装");
            renderUsbScreen();
        } else if (currentScreen == Screen.KOREADER) {
            headerTitle.setText("KOReader 无线安装");
            renderKrScreen();
        } else {
            headerTitle.setText("终端命令行安装");
            renderKtScreen();
        }
        syncHeroStageForCurrentScreen();
    }

    private VisualCue resolveCurrentVisualCue() {
        if (currentScreen == Screen.PACKAGE) {
            return checkingOnlinePkg ? VisualCue.INSTALLING : VisualCue.PACKAGE;
        }
        if (currentScreen == Screen.METHOD) {
            if (selectedMethod == Screen.USB) return VisualCue.USB;
            if (selectedMethod == Screen.KOREADER) return VisualCue.KOREADER;
            if (selectedMethod == Screen.KTERM) return VisualCue.KTERM;
            return VisualCue.PACKAGE;
        }
        if (currentScreen == Screen.USB) {
            if (usbStage == UsbStage.DONE) return VisualCue.SUCCESS;
            if (usbStage == UsbStage.INSTALLING) return VisualCue.INSTALLING;
            return VisualCue.USB;
        }
        if (currentScreen == Screen.KOREADER) {
            if (krStage == KrStage.DONE) return VisualCue.SUCCESS;
            if (krStage == KrStage.INSTALLING) return VisualCue.INSTALLING;
            return VisualCue.KOREADER;
        }
        if (ktStage == KtStage.DONE) return VisualCue.SUCCESS;
        if (ktStage == KtStage.PULLING) return VisualCue.INSTALLING;
        return VisualCue.KTERM;
    }

    private void syncHeroStageForCurrentScreen() {
        VisualCue cue = resolveCurrentVisualCue();
        if (currentScreen == Screen.PACKAGE) {
            if (checkingOnlinePkg) {
                heroStageView.setStageState(StagePhase.ACTIVE, 20, cue, "正在联网拉取最新版…");
            } else {
                heroStageView.setStageState(StagePhase.WAITING, selectedPkgMode != null ? 18 : 0, cue, null);
            }
        } else if (currentScreen == Screen.METHOD) {
            heroStageView.setStageState(StagePhase.WAITING, selectedMethod != null ? 52 : 36, cue, null);
        } else if (currentScreen == Screen.USB) {
            if (usbStage == UsbStage.WAIT) {
                heroStageView.setStageState(StagePhase.WAITING, 60, cue, null);
            } else if (usbStage == UsbStage.READY) {
                heroStageView.setStageState(StagePhase.ACTIVE, 70, cue, null);
            } else if (usbStage == UsbStage.INSTALLING) {
                heroStageView.setStageState(StagePhase.ACTIVE, 70 + (usbProgressPct * 26) / 100, cue, null);
            } else {
                heroStageView.setStageState(StagePhase.SUCCESS, 100, cue, "已保存免密凭证 · 等待启动");
            }
        } else if (currentScreen == Screen.KOREADER) {
            if (krStage == KrStage.GUIDE) {
                heroStageView.setStageState(StagePhase.WAITING, 60, cue, null);
            } else if (krStage == KrStage.SCANNING) {
                heroStageView.setStageState(StagePhase.ACTIVE, 66, cue, null);
            } else if (krStage == KrStage.RESULTS) {
                heroStageView.setStageState(
                        sshTargets.isEmpty() ? StagePhase.WAITING : StagePhase.ACTIVE,
                        sshTargets.isEmpty() ? 60 : 70,
                        cue,
                        null);
            } else if (krStage == KrStage.INSTALLING) {
                heroStageView.setStageState(StagePhase.ACTIVE, 70 + (krProgressPct * 26) / 100, cue, null);
            } else {
                heroStageView.setStageState(StagePhase.SUCCESS, 100, cue, "已安装并自动启动");
            }
        } else if (currentScreen == Screen.KTERM) {
            if (ktStage == KtStage.PREPARING) {
                heroStageView.setStageState(StagePhase.ACTIVE, 62 + (ktProgressPct * 8) / 100, cue, null);
            } else if (ktStage == KtStage.WAIT) {
                heroStageView.setStageState(StagePhase.WAITING, 68, cue, null);
            } else if (ktStage == KtStage.PULLING) {
                heroStageView.setStageState(StagePhase.ACTIVE, 70 + (ktProgressPct * 26) / 100, cue, null);
            } else {
                heroStageView.setStageState(StagePhase.SUCCESS, 100, cue, "已安装并自动启动");
            }
        }
    }

    private void updateProgressInPlace(int percent, String message) {
        if (activeProgressBar != null) {
            activeProgressBar.setProgress(percent);
        }
        if (activeProgressText != null && message != null) {
            activeProgressText.setText(message);
        }
        if (activeProgressPctText != null) {
            activeProgressPctText.setText(percent + "%");
        }
        if (heroStageView != null && heroStageView.getVisibility() == View.VISIBLE) {
            boolean ktPrep = (currentScreen == Screen.KTERM && ktStage == KtStage.PREPARING);
            int stagePct = ktPrep ? (62 + (percent * 8) / 100) : (70 + (percent * 26) / 100);
            VisualCue cue = ktPrep ? VisualCue.KTERM : VisualCue.INSTALLING;
            heroStageView.setStageState(StagePhase.ACTIVE, stagePct, cue, null);
        }
    }

    private void renderPackageScreen() {
        LinearLayout prereq = new LinearLayout(this);
        prereq.setBackground(makeRoundedBg(cSurface, cBorder, dp(14)));
        prereq.setPadding(dp(12), dp(10), dp(12), dp(10));
        TextView prereqTv = new TextView(this);
        prereqTv.setText("前提：Kindle 需已越狱。装好这一次，以后升级都不用再接电脑。");
        prereqTv.setTextColor(cMuted);
        prereqTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12f);
        prereqTv.setLineSpacing(dp(1), 1f);
        prereq.addView(prereqTv);
        bodyColumn.addView(prereq, marginBottomLp(10));

        String bundledSub = bundledVersionLabel.isEmpty()
                ? "直接用 App 自带版本，断网或开热点也能直接秒装。"
                : "自带 v" + bundledVersionLabel + "，断网或开热点也能直接秒装。";
        bodyColumn.addView(buildOptionCard(
                "使用 App 内置包",
                "推荐 · 免联网",
                true,
                selectedPkgMode == PackageSourceMode.BUNDLED,
                bundledSub,
                new View.OnClickListener() {
                    @Override
                    public void onClick(View v) {
                        selectPackageMode(PackageSourceMode.BUNDLED);
                    }
                }
        ), marginBottomLp(8));

        String onlineSub;
        if (checkingOnlinePkg) {
            onlineSub = "正在联网拉取最新版安装包…";
        } else if (!cachedVersionLabel.isEmpty()) {
            onlineSub = "已准备在线新版 v" + cachedVersionLabel + "，点击可选中此版本。";
        } else {
            onlineSub = "联网从在线仓库获取最新正式版。";
        }
        bodyColumn.addView(buildOptionCard(
                "联网获取在线最新版",
                "在线更新",
                false,
                selectedPkgMode == PackageSourceMode.ONLINE_CACHED,
                onlineSub,
                new View.OnClickListener() {
                    @Override
                    public void onClick(View v) {
                        if (checkingOnlinePkg) return;
                        if (!cachedVersionLabel.isEmpty() && InstallPackageManager.getLatestZipFile(InstallWizardActivity.this).exists()) {
                            selectPackageMode(PackageSourceMode.ONLINE_CACHED);
                        } else {
                            fetchOnlineLatestPackage();
                        }
                    }
                }
        ), marginBottomLp(8));

        boolean hasCustom = InstallPackageManager.getCustomZipFile(this).exists();
        String customSub = (selectedPkgMode == PackageSourceMode.CUSTOM_LOCAL && hasCustom)
                ? "已选好本地安装包，点击可重新挑选其他 .zip 文件。"
                : "从手机里选择自己保存的 .zip 工具箱安装包。";
        bodyColumn.addView(buildOptionCard(
                "从手机选本地安装包",
                "本地文件",
                false,
                selectedPkgMode == PackageSourceMode.CUSTOM_LOCAL,
                customSub,
                new View.OnClickListener() {
                    @Override
                    public void onClick(View v) {
                        Intent pick = new Intent(Intent.ACTION_OPEN_DOCUMENT);
                        pick.addCategory(Intent.CATEGORY_OPENABLE);
                        pick.setType("*/*");
                        pick.putExtra(Intent.EXTRA_MIME_TYPES, new String[]{"application/zip", "application/octet-stream"});
                        startActivityForResult(Intent.createChooser(pick, "选择 LegadoBox 安装包 (.zip)"), REQ_PICK_LOCAL_ZIP);
                    }
                }
        ));

        boolean nextEnabled = (selectedPkgMode != null && !checkingOnlinePkg);
        TextView nextBtn = makeNextButton("下一步 ›", nextEnabled, new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                navigateToScreen(Screen.METHOD, true);
            }
        });
        bottomDock.addView(nextBtn, marginBottomLp(4));

        TextView pcLink = new TextView(this);
        pcLink.setText("手头只有电脑？查看电脑拖入方法 ›");
        pcLink.setTextColor(cMuted);
        pcLink.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
        pcLink.setGravity(Gravity.CENTER);
        pcLink.setPadding(dp(12), dp(8), dp(12), dp(4));
        pcLink.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                showPcFallbackSheet();
            }
        });
        bottomDock.addView(pcLink);
    }

    private void selectPackageMode(PackageSourceMode mode) {
        if (navigating) return;
        if (selectedPkgMode == mode) return;
        selectedPkgMode = mode;
        if (heroStageView != null) heroStageView.nudgeHop();
        renderScreen();
    }

    private void renderMethodScreen() {
        bodyColumn.addView(buildOptionCard(
                "用数据线连手机装",
                "推荐 · 最简单",
                true,
                selectedMethod == Screen.USB,
                "一根数据线把手机和 Kindle 连起来，点一下自动装好，装完不用扫码。",
                new View.OnClickListener() {
                    @Override
                    public void onClick(View v) {
                        selectInstallMethod(Screen.USB);
                    }
                }
        ), marginBottomLp(8));

        bodyColumn.addView(buildOptionCard(
                "通过 KOReader 无线装",
                "免数据线",
                false,
                selectedMethod == Screen.KOREADER,
                "Kindle 里装了 KOReader 就能用，在里面开一下无线开关，手机直接隔空装好。",
                new View.OnClickListener() {
                    @Override
                    public void onClick(View v) {
                        selectInstallMethod(Screen.KOREADER);
                    }
                }
        ), marginBottomLp(8));

        bodyColumn.addView(buildOptionCard(
                "在 Kindle 终端敲一行字装",
                "免数据线",
                false,
                selectedMethod == Screen.KTERM,
                "Kindle 里装了终端小工具（kterm）就能用，照着手机抄一行短字回车即可。",
                new View.OnClickListener() {
                    @Override
                    public void onClick(View v) {
                        selectInstallMethod(Screen.KTERM);
                    }
                }
        ));

        TextView nextBtn = makeNextButton("下一步 ›", selectedMethod != null, new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                if (selectedMethod != null) {
                    navigateToScreen(selectedMethod, true);
                }
            }
        });
        bottomDock.addView(nextBtn, marginBottomLp(4));
    }

    private void selectInstallMethod(Screen method) {
        if (navigating) return;
        if (selectedMethod == method) return;
        selectedMethod = method;
        if (heroStageView != null) heroStageView.nudgeHop();
        renderScreen();
    }

    private View buildOptionCard(
            String title,
            String badge,
            boolean recommended,
            boolean selected,
            String desc,
            View.OnClickListener clickListener
    ) {
        LinearLayout card = new LinearLayout(this);
        card.setOrientation(LinearLayout.VERTICAL);
        int fill = selected ? Color.parseColor(isDarkTheme ? "#18231B" : "#F2F8F0") : cCard;
        int border = selected ? cOk : cBorder;
        int strokeDp = selected ? 2 : 1;
        card.setBackground(makeRippleRounded(fill, border, strokeDp, isDarkTheme ? 0x22FFFFFF : 0x100F172A, dp(18)));
        card.setPadding(dp(14), dp(12), dp(14), dp(12));
        card.setOnClickListener(clickListener);

        LinearLayout top = new LinearLayout(this);
        top.setOrientation(LinearLayout.HORIZONTAL);
        top.setGravity(Gravity.CENTER_VERTICAL);

        TextView titleTv = new TextView(this);
        titleTv.setText(title);
        titleTv.setTextColor(cInk);
        titleTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 15f);
        titleTv.setTypeface(Typeface.DEFAULT_BOLD);
        top.addView(titleTv, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        TextView badgeTv = makeBadge(badge,
                recommended ? (isDarkTheme ? 0x2922C55E : 0x1C16A34A) : cSurface,
                recommended ? cOk : cMuted);
        LinearLayout.LayoutParams badgeLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        badgeLp.setMarginEnd(dp(8));
        top.addView(badgeTv, badgeLp);

        TextView checkDot = new TextView(this);
        checkDot.setText(selected ? "✓" : "");
        checkDot.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12);
        checkDot.setTypeface(Typeface.DEFAULT_BOLD);
        checkDot.setIncludeFontPadding(false);
        checkDot.setTextColor(Color.WHITE);
        checkDot.setGravity(Gravity.CENTER);
        checkDot.setBackground(makeRoundedBg(
                selected ? cOk : Color.TRANSPARENT,
                selected ? cOk : cBorder,
                dp(999)));
        top.addView(checkDot, new LinearLayout.LayoutParams(dp(20), dp(20)));
        card.addView(top);

        TextView descTv = new TextView(this);
        descTv.setText(desc);
        descTv.setTextColor(cMuted);
        descTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
        descTv.setLineSpacing(dp(2), 1f);
        descTv.setPadding(0, dp(5), 0, 0);
        card.addView(descTv);
        return card;
    }

    // =========================================================================
    // Screen 1: USB Cable Install (MTP + SAF Mass Storage)
    // =========================================================================

    private void refreshUsbDetection(boolean reRender) {
        UsbStage prev = usbStage;
        detectedUsb = UsbMtpWriter.detectKindleUsb(usbManager);
        if (usbStage == UsbStage.WAIT || usbStage == UsbStage.READY) {
            usbStage = detectedUsb.mode == KindleUsbMode.NONE ? UsbStage.WAIT : UsbStage.READY;
        }
        if (reRender && currentScreen == Screen.USB) {
            if (prev == UsbStage.WAIT && usbStage == UsbStage.READY && heroStageView != null) {
                heroStageView.nudgeHop();
            }
            renderScreen();
        }
    }

    private void renderUsbScreen() {
        int step = usbStage == UsbStage.WAIT ? 1 : (usbStage == UsbStage.DONE ? 3 : 2);
        bodyColumn.addView(buildStepper(step, "1. 插上数据线", "2. 写入工具箱", "3. 点开即用"), marginBottomLp(12));

        LinearLayout card = makeCard();
        if (usbStage == UsbStage.WAIT) {
            if (!usbLastError.isEmpty()) {
                card.addView(buildUsbErrorBox(usbLastError), marginBottomLp(12));
            }
            TextView t = makeTitle("请用数据线把 Kindle 连到手机");
            card.addView(t, marginBottomLp(8));

            TextView sub = makeMuted("接上以后，如果手机弹出「允许访问」或文件夹授权提示，点 允许 就行。");
            card.addView(sub, marginBottomLp(16));

            card.addView(makePrimaryButton("我已插好，重新检测", new View.OnClickListener() {
                @Override
                public void onClick(View v) {
                    refreshUsbDetection(true);
                    if (detectedUsb == null || detectedUsb.mode == KindleUsbMode.NONE) {
                        showToast("暂未识别到 Kindle，请确认数据线支持传输", "warn");
                    }
                }
            }), marginBottomLp(8));

            TextView safAlt = new TextView(this);
            safAlt.setText("手机已把 Kindle 识别成 U 盘？直接选择文件夹安装 ›");
            safAlt.setTextColor(cInfo);
            safAlt.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
            safAlt.setGravity(Gravity.CENTER);
            safAlt.setPadding(dp(8), dp(8), dp(8), dp(2));
            safAlt.setOnClickListener(new View.OnClickListener() {
                @Override
                public void onClick(View v) {
                    launchSafFolderPicker();
                }
            });
            card.addView(safAlt);
        } else if (usbStage == UsbStage.READY) {
            if (!usbLastError.isEmpty()) {
                card.addView(buildUsbErrorBox(usbLastError), marginBottomLp(12));
            }
            boolean isMtp = detectedUsb != null && detectedUsb.mode == KindleUsbMode.MTP;
            LinearLayout top = new LinearLayout(this);
            top.setOrientation(LinearLayout.HORIZONTAL);
            top.setGravity(Gravity.CENTER_VERTICAL);
            top.addView(makeBadge("● 已检测到 Kindle", isDarkTheme ? 0x2922C55E : 0x1C16A34A, cOk));
            View sp = new View(this);
            top.addView(sp, new LinearLayout.LayoutParams(0, 1, 1f));
            TextView modeLabel = makeMuted("已就绪");
            modeLabel.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12);
            top.addView(modeLabel);
            card.addView(top, marginBottomLp(14));

            card.addView(makeTitle("Kindle 已连上手机"), marginBottomLp(4));
            String readySub = isMtp
                    ? "会自动记住这台手机，装完后点开就能免扫码进入。"
                    : "请在打开的文件窗口中，点左上角菜单切到 Kindle 磁盘根目录（能看到 documents 文件夹的那一层），再点「使用此文件夹」。";
            card.addView(makeMuted(readySub), marginBottomLp(16));

            card.addView(makePrimaryButton(isMtp ? "一键安装到 Kindle" : "选择 Kindle 文件夹并安装", new View.OnClickListener() {
                @Override
                public void onClick(View v) {
                    if (detectedUsb != null && detectedUsb.mode == KindleUsbMode.MTP) {
                        requestUsbPermissionOrInstall(detectedUsb.device);
                    } else {
                        launchSafFolderPicker();
                    }
                }
            }));
        } else if (usbStage == UsbStage.INSTALLING) {
            card.addView(makeTitle("正在安装工具箱…"), marginBottomLp(14));
            ProgressBar bar = new ProgressBar(this, null, android.R.attr.progressBarStyleHorizontal);
            bar.setMax(100);
            bar.setProgress(usbProgressPct);
            bar.setProgressTintList(ColorStateList.valueOf(cOk));
            activeProgressBar = bar;
            card.addView(bar, new LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT, dp(10)));

            LinearLayout row = new LinearLayout(this);
            row.setOrientation(LinearLayout.HORIZONTAL);
            row.setPadding(0, dp(10), 0, 0);
            TextView txt = makeMuted(usbProgressText);
            activeProgressText = txt;
            row.addView(txt, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
            TextView pct = makeTitle(usbProgressPct + "%");
            pct.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13.5f);
            activeProgressPctText = pct;
            row.addView(pct);
            card.addView(row);
        } else {
            card.addView(makeBadge("✓ 安装完成", isDarkTheme ? 0x2922C55E : 0x1C16A34A, cOk), marginBottomLp(10));
            card.addView(makeTitle("已保存这台手机的免密凭证"), marginBottomLp(12));
            String[] doneSteps = lastUsbUsedSaf
                    ? new String[]{
                            "先在手机下拉通知栏点「弹出 / 卸载」Kindle U 盘，等提示安全移除后再拔数据线，避免文件未落盘。",
                            "在 Kindle 书库找到并点开「开源阅读工具箱」（未装 Scriptlets 可从 KUAL → LegadoBox 启动）。"
                    }
                    : new String[]{
                            "先拔掉数据线，让 Kindle 回到正常使用状态。",
                            "在 Kindle 书库找到并点开「开源阅读工具箱」（也可从 KUAL → LegadoBox 启动）。"
                    };
            card.addView(buildNumberedBox(doneSteps), marginBottomLp(14));
            TextView waitTv = makeMuted("● 正在等 Kindle 启动，启动后自动连上…");
            waitTv.setTextColor(cOk);
            card.addView(waitTv, marginBottomLp(12));
            card.addView(makeSoftButton("我已点开，立即查找并连接", new View.OnClickListener() {
                @Override
                public void onClick(View v) {
                    probeOnceForNewKindle();
                }
            }));
        }
        bodyColumn.addView(card);
    }

    private View buildUsbErrorBox(String msg) {
        LinearLayout box = new LinearLayout(this);
        box.setOrientation(LinearLayout.VERTICAL);
        int bg = Color.parseColor(isDarkTheme ? "#2B181A" : "#FEF2F2");
        int border = Color.parseColor(isDarkTheme ? "#7F1D1D" : "#FECACA");
        int fg = Color.parseColor(isDarkTheme ? "#FCA5A5" : "#B91C1C");
        box.setBackground(makeRoundedBg(bg, border, dp(14)));
        box.setPadding(dp(12), dp(10), dp(12), dp(10));
        TextView tv = new TextView(this);
        tv.setText(msg);
        tv.setTextColor(fg);
        tv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
        tv.setLineSpacing(dp(2), 1f);
        box.addView(tv);
        return box;
    }

    private void requestUsbPermissionOrInstall(UsbDevice dev) {
        if (dev == null || usbManager == null) {
            refreshUsbDetection(true);
            return;
        }
        if (usbManager.hasPermission(dev)) {
            runUsbMtpInstall();
            return;
        }
        pendingAutoMtpAfterPerm = true;
        Intent permIntent = new Intent(ACTION_USB_PERMISSION);
        permIntent.setPackage(getPackageName());
        int flags = Build.VERSION.SDK_INT >= Build.VERSION_CODES.S
                ? PendingIntent.FLAG_MUTABLE
                : PendingIntent.FLAG_UPDATE_CURRENT;
        PendingIntent pi = PendingIntent.getBroadcast(this, 0, permIntent, flags);
        usbManager.requestPermission(dev, pi);
    }

    private void launchSafFolderPicker() {
        Intent intent = new Intent(Intent.ACTION_OPEN_DOCUMENT_TREE);
        intent.addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION | Intent.FLAG_GRANT_WRITE_URI_PERMISSION | Intent.FLAG_GRANT_PERSISTABLE_URI_PERMISSION);
        startActivityForResult(intent, REQ_PICK_SAF_TREE);
    }

    private void runUsbMtpInstall() {
        lastUsbUsedSaf = false;
        usbLastError = "";
        usbStage = UsbStage.INSTALLING;
        usbProgressPct = 6;
        usbProgressText = "正在准备安装包…";
        renderScreen();

        final DetectedUsbKindle target = detectedUsb;
        bgExecutor.submit(new Runnable() {
            @Override
            public void run() {
                try {
                    ProgressCallback cb = new ProgressCallback() {
                        @Override
                        public void onProgress(final int percent, final String message) {
                            runOnUiThread(new Runnable() {
                                @Override
                                public void run() {
                                    usbProgressPct = percent;
                                    usbProgressText = message;
                                    if (currentScreen == Screen.USB && usbStage == UsbStage.INSTALLING) {
                                        updateProgressInPlace(percent, message);
                                    }
                                }
                            });
                        }
                    };
                    ResolvedPackage pkg = InstallPackageManager.resolvePackage(InstallWizardActivity.this, effectivePkgMode(), cb);
                    PreseedTrust trust = InstallPackageManager.generatePreseedTrust(
                            resolvePhoneDeviceName(), store.getOrCreateClientKey());
                    UsbMtpWriter.writePackageToMtpKindle(usbManager, target, pkg.entries, trust, cb);
                    store.addPendingPreseedToken(trust.rawToken);
                    runOnUiThread(new Runnable() {
                        @Override
                        public void run() {
                            usbStage = UsbStage.DONE;
                            renderScreen();
                            startWaitingForKindleLoop();
                        }
                    });
                } catch (final Exception e) {
                    runOnUiThread(new Runnable() {
                        @Override
                        public void run() {
                            String msg = (e.getMessage() != null && !e.getMessage().trim().isEmpty())
                                    ? e.getMessage().trim()
                                    : "写入失败，请重试";
                            usbLastError = msg;
                            usbStage = UsbStage.READY;
                            refreshUsbDetection(false);
                            renderScreen();
                            showToast(msg, "err");
                        }
                    });
                }
            }
        });
    }

    private void runSafInstall(final Uri treeUri) {
        lastUsbUsedSaf = true;
        usbLastError = "";
        usbStage = UsbStage.INSTALLING;
        usbProgressPct = 8;
        usbProgressText = "正在准备安装包…";
        renderScreen();

        bgExecutor.submit(new Runnable() {
            @Override
            public void run() {
                try {
                    ProgressCallback cb = new ProgressCallback() {
                        @Override
                        public void onProgress(final int percent, final String message) {
                            runOnUiThread(new Runnable() {
                                @Override
                                public void run() {
                                    usbProgressPct = percent;
                                    usbProgressText = message;
                                    if (currentScreen == Screen.USB && usbStage == UsbStage.INSTALLING) {
                                        updateProgressInPlace(percent, message);
                                    }
                                }
                            });
                        }
                    };
                    ResolvedPackage pkg = InstallPackageManager.resolvePackage(InstallWizardActivity.this, effectivePkgMode(), cb);
                    PreseedTrust trust = InstallPackageManager.generatePreseedTrust(
                            resolvePhoneDeviceName(), store.getOrCreateClientKey());
                    SafKindleWriter.writePackageToSafTree(InstallWizardActivity.this, treeUri, pkg.entries, trust, cb);
                    store.addPendingPreseedToken(trust.rawToken);
                    runOnUiThread(new Runnable() {
                        @Override
                        public void run() {
                            usbStage = UsbStage.DONE;
                            renderScreen();
                            startWaitingForKindleLoop();
                        }
                    });
                } catch (final Exception e) {
                    runOnUiThread(new Runnable() {
                        @Override
                        public void run() {
                            String msg = (e.getMessage() != null && !e.getMessage().trim().isEmpty())
                                    ? e.getMessage().trim()
                                    : "写入失败，请重试";
                            usbLastError = msg;
                            usbStage = UsbStage.WAIT;
                            refreshUsbDetection(false);
                            renderScreen();
                            showToast(msg, "err");
                        }
                    });
                }
            }
        });
    }

    // =========================================================================
    // Screen 2: KOReader Wireless (SSH)
    // =========================================================================

    private void renderKrScreen() {
        LinearLayout card = makeCard();
        if (krStage == KrStage.GUIDE || krStage == KrStage.SCANNING) {
            card.addView(makeTitle("在 Kindle 上开一下无线开关"), marginBottomLp(12));
            card.addView(buildNumberedBox(new String[]{
                    "打开 Kindle 里的 KOReader，点屏幕上方呼出菜单。",
                    "依次点 网络 → 无线服务 → 开启（确保和手机在同一个 Wi-Fi 或热点）。"
            }), marginBottomLp(14));

            boolean busy = krStage == KrStage.SCANNING;
            View btn = makePrimaryButton(busy ? "正在寻找附近的 Kindle…" : "我已打开，寻找附近的 Kindle", new View.OnClickListener() {
                @Override
                public void onClick(View v) {
                    if (krStage != KrStage.SCANNING) {
                        scanSshTargets();
                    }
                }
            });
            btn.setEnabled(!busy);
            card.addView(btn, marginBottomLp(10));

            TextView manualToggle = new TextView(this);
            manualToggle.setText(krManualExpanded ? "收起手动填写" : "手动填写 Kindle 地址或密码 ›");
            manualToggle.setTextColor(cInfo);
            manualToggle.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
            manualToggle.setGravity(Gravity.CENTER);
            manualToggle.setPadding(dp(8), dp(6), dp(8), dp(4));
            manualToggle.setOnClickListener(new View.OnClickListener() {
                @Override
                public void onClick(View v) {
                    krManualExpanded = !krManualExpanded;
                    renderScreen();
                }
            });
            card.addView(manualToggle);
            if (krManualExpanded) {
                card.addView(buildKrManualBox(), marginTopLp(8));
            }
        } else if (krStage == KrStage.RESULTS) {
            LinearLayout top = new LinearLayout(this);
            top.setOrientation(LinearLayout.HORIZONTAL);
            top.setGravity(Gravity.CENTER_VERTICAL);
            if (!sshTargets.isEmpty()) {
                top.addView(makeBadge("● 已找到 " + sshTargets.size() + " 台设备", isDarkTheme ? 0x2922C55E : 0x1C16A34A, cOk));
            } else {
                top.addView(makeBadge("未自动找到开启开关的 Kindle", cSurface, cMuted));
            }
            card.addView(top, marginBottomLp(12));

            for (final SshTarget t : sshTargets) {
                LinearLayout row = new LinearLayout(this);
                row.setOrientation(LinearLayout.HORIZONTAL);
                row.setGravity(Gravity.CENTER_VERTICAL);
                row.setBackground(makeRoundedBg(cSurface, cBorder, dp(14)));
                row.setPadding(dp(12), dp(10), dp(12), dp(10));

                LinearLayout infoCol = new LinearLayout(this);
                infoCol.setOrientation(LinearLayout.VERTICAL);
                TextView ipTv = makeTitle(t.ip + ":" + t.port);
                ipTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 14.5f);
                infoCol.addView(ipTv);
                infoCol.addView(makeMuted(t.port == 2222 ? "KOReader 无线服务" : "无线终端服务"));
                row.addView(infoCol, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

                TextView goBtn = new TextView(this);
                goBtn.setText("安装并启动");
                goBtn.setTextColor(cPrimaryText);
                goBtn.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
                goBtn.setTypeface(Typeface.DEFAULT_BOLD);
                goBtn.setPadding(dp(12), dp(7), dp(12), dp(7));
                goBtn.setBackground(makeRoundedBg(cPrimary, cPrimary, dp(999)));
                goBtn.setOnClickListener(new View.OnClickListener() {
                    @Override
                    public void onClick(View v) {
                        runKrInstall(t.ip, t.port, krManualPassword);
                    }
                });
                row.addView(goBtn);
                card.addView(row, marginBottomLp(8));
            }

            if (sshTargets.isEmpty()) {
                card.addView(makeMuted("请确认 KOReader「无线服务」已开启且与手机在同一网络，或者在下方直接填地址。"), marginBottomLp(12));
                krManualExpanded = true;
            }
            if (krManualExpanded) {
                card.addView(buildKrManualBox(), marginBottomLp(10));
            }
            card.addView(makeSoftButton("重新寻找", new View.OnClickListener() {
                @Override
                public void onClick(View v) {
                    scanSshTargets();
                }
            }));
        } else if (krStage == KrStage.INSTALLING) {
            card.addView(makeTitle("正在无线安装并启动…"), marginBottomLp(14));
            ProgressBar bar = new ProgressBar(this, null, android.R.attr.progressBarStyleHorizontal);
            bar.setMax(100);
            bar.setProgress(krProgressPct);
            bar.setProgressTintList(ColorStateList.valueOf(cOk));
            activeProgressBar = bar;
            card.addView(bar, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, dp(10)));
            LinearLayout row = new LinearLayout(this);
            row.setOrientation(LinearLayout.HORIZONTAL);
            row.setPadding(0, dp(10), 0, 0);
            TextView txt = makeMuted(krProgressText);
            activeProgressText = txt;
            row.addView(txt, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
            TextView pct = makeTitle(krProgressPct + "%");
            pct.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13.5f);
            activeProgressPctText = pct;
            row.addView(pct);
            card.addView(row);
        } else {
            card.addView(makeBadge("✓ 装好了，已自动启动", isDarkTheme ? 0x2922C55E : 0x1C16A34A, cOk), marginBottomLp(10));
            card.addView(makeTitle("正在为你直接免密连上 Kindle…"), marginBottomLp(12));
            card.addView(makePrimaryButton("立即连接进入", new View.OnClickListener() {
                @Override
                public void onClick(View v) {
                    probeOnceForNewKindle();
                }
            }));
        }
        bodyColumn.addView(card);
    }

    private View buildKrManualBox() {
        LinearLayout box = new LinearLayout(this);
        box.setOrientation(LinearLayout.VERTICAL);
        box.setBackground(makeRoundedBg(cSurface, cBorder, dp(16)));
        box.setPadding(dp(12), dp(12), dp(12), dp(12));

        final EditText ipInput = makeEditText("Kindle 地址（如 192.168.31.88）", krManualIp, InputType.TYPE_CLASS_TEXT);
        final EditText portInput = makeEditText("端口（KOReader 默认 2222）", krManualPort, InputType.TYPE_CLASS_NUMBER);
        final EditText pwdInput = makeEditText("密码（若开启免密可留空）", krManualPassword,
                InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_PASSWORD);
        box.addView(ipInput, marginBottomLp(8));
        box.addView(portInput, marginBottomLp(8));
        box.addView(pwdInput, marginBottomLp(10));

        box.addView(makePrimaryButton("按以上地址无线安装", new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                krManualIp = ipInput.getText().toString().trim();
                krManualPort = portInput.getText().toString().trim();
                krManualPassword = pwdInput.getText().toString();
                int p = 2222;
                try {
                    p = Integer.parseInt(krManualPort);
                } catch (Exception ignored) {
                }
                if (krManualIp.isEmpty()) {
                    showToast("请先填写 Kindle 地址", "warn");
                    return;
                }
                runKrInstall(krManualIp, p, krManualPassword);
            }
        }));
        return box;
    }

    private void scanSshTargets() {
        krStage = KrStage.SCANNING;
        renderScreen();
        bgExecutor.submit(new Runnable() {
            @Override
            public void run() {
                final List<SshTarget> found = SshKindleInstaller.scanSshKindles();
                runOnUiThread(new Runnable() {
                    @Override
                    public void run() {
                        sshTargets = found;
                        krStage = KrStage.RESULTS;
                        if (currentScreen == Screen.KOREADER) {
                            if (!found.isEmpty() && heroStageView != null) {
                                heroStageView.nudgeHop();
                            }
                            renderScreen();
                        }
                    }
                });
            }
        });
    }

    private void runKrInstall(final String ip, final int port, final String password) {
        krStage = KrStage.INSTALLING;
        krProgressPct = 8;
        krProgressText = "正在准备安装包…";
        renderScreen();

        bgExecutor.submit(new Runnable() {
            @Override
            public void run() {
                try {
                    ProgressCallback cb = new ProgressCallback() {
                        @Override
                        public void onProgress(final int percent, final String message) {
                            runOnUiThread(new Runnable() {
                                @Override
                                public void run() {
                                    krProgressPct = percent;
                                    krProgressText = message;
                                    if (currentScreen == Screen.KOREADER && krStage == KrStage.INSTALLING) {
                                        updateProgressInPlace(percent, message);
                                    }
                                }
                            });
                        }
                    };
                    ResolvedPackage pkg = InstallPackageManager.resolvePackage(InstallWizardActivity.this, effectivePkgMode(), cb);
                    PreseedTrust trust = InstallPackageManager.generatePreseedTrust(
                            resolvePhoneDeviceName(), store.getOrCreateClientKey());
                    SshKindleInstaller.installViaSsh(ip, port, password, pkg.entries, trust, cb);
                    store.addPendingPreseedToken(trust.rawToken);
                    runOnUiThread(new Runnable() {
                        @Override
                        public void run() {
                            krStage = KrStage.DONE;
                            renderScreen();
                            startWaitingForKindleLoop();
                        }
                    });
                } catch (final Exception e) {
                    runOnUiThread(new Runnable() {
                        @Override
                        public void run() {
                            krStage = KrStage.RESULTS;
                            renderScreen();
                            showToast(e.getMessage(), "err");
                        }
                    });
                }
            }
        });
    }

    // =========================================================================
    // Screen 3: kterm 1-line Installer
    // =========================================================================

    private void startKtermFlowInternal(boolean renderNow) {
        stopKtermServer();
        ktStage = KtStage.PREPARING;
        ktProgressPct = 10;
        ktProgressText = "正在准备手机传输环境…";
        if (renderNow) {
            renderScreen();
        }

        bgExecutor.submit(new Runnable() {
            @Override
            public void run() {
                try {
                    ProgressCallback cb = new ProgressCallback() {
                        @Override
                        public void onProgress(final int percent, final String message) {
                            runOnUiThread(new Runnable() {
                                @Override
                                public void run() {
                                    ktProgressPct = percent;
                                    ktProgressText = message;
                                    if (currentScreen == Screen.KTERM && ktStage == KtStage.PREPARING) {
                                        updateProgressInPlace(percent, message);
                                    }
                                }
                            });
                        }
                    };
                    ResolvedPackage pkg = InstallPackageManager.resolvePackage(InstallWizardActivity.this, effectivePkgMode(), cb);
                    byte[] tarBytes = InstallPackageManager.buildPosixTar(pkg.entries);
                    final PreseedTrust trust = InstallPackageManager.generatePreseedTrust(
                            resolvePhoneDeviceName(), store.getOrCreateClientKey());
                    String localIp = LanDiscoveryEngine.pickLocalLanIp();
                    LanInstallHttpServer srv = new LanInstallHttpServer(
                            tarBytes, trust, localIp, new LanInstallHttpServer.StageListener() {
                        @Override
                        public void onStageChanged(final String stage) {
                            runOnUiThread(new Runnable() {
                                @Override
                                public void run() {
                                    if (currentScreen != Screen.KTERM) return;
                                    if ("downloading".equals(stage) || "script".equals(stage)) {
                                        boolean wasPulling = (ktStage == KtStage.PULLING);
                                        ktStage = KtStage.PULLING;
                                        ktProgressPct = 42;
                                        ktProgressText = "Kindle 已连上手机，正在接收工具箱…";
                                        if (wasPulling) {
                                            updateProgressInPlace(ktProgressPct, ktProgressText);
                                        } else {
                                            renderScreen();
                                        }
                                    } else if ("configuring".equals(stage)) {
                                        boolean wasPulling = (ktStage == KtStage.PULLING);
                                        ktStage = KtStage.PULLING;
                                        ktProgressPct = 76;
                                        ktProgressText = "正在保存免密记录…";
                                        if (wasPulling) {
                                            updateProgressInPlace(ktProgressPct, ktProgressText);
                                        } else {
                                            renderScreen();
                                        }
                                    } else if ("starting".equals(stage)) {
                                        boolean wasPulling = (ktStage == KtStage.PULLING);
                                        ktStage = KtStage.PULLING;
                                        ktProgressPct = 92;
                                        ktProgressText = "正在自动启动工具箱…";
                                        if (wasPulling) {
                                            updateProgressInPlace(ktProgressPct, ktProgressText);
                                        } else {
                                            renderScreen();
                                        }
                                    } else if ("done".equals(stage)) {
                                        store.addPendingPreseedToken(trust.rawToken);
                                        ktStage = KtStage.DONE;
                                        ktProgressPct = 100;
                                        renderScreen();
                                        startWaitingForKindleLoop();
                                    }
                                }
                            });
                        }
                    });
                    srv.start();
                    ktermServer = srv;
                    ktermCommand = srv.buildShellCommand(localIp);
                    store.addPendingPreseedToken(trust.rawToken);
                    runOnUiThread(new Runnable() {
                        @Override
                        public void run() {
                            ktStage = KtStage.WAIT;
                            if (currentScreen == Screen.KTERM) {
                                renderScreen();
                            }
                        }
                    });
                } catch (final Exception e) {
                    runOnUiThread(new Runnable() {
                        @Override
                        public void run() {
                            showToast(e.getMessage(), "err");
                            goBackStep();
                        }
                    });
                }
            }
        });
    }

    private void stopKtermServer() {
        if (ktermServer != null) {
            ktermServer.stop();
            ktermServer = null;
        }
    }

    private void renderKtScreen() {
        LinearLayout card = makeCard();
        if (ktStage == KtStage.PREPARING) {
            card.addView(makeTitle("正在准备本机安装源…"), marginBottomLp(12));
            ProgressBar bar = new ProgressBar(this, null, android.R.attr.progressBarStyleHorizontal);
            bar.setMax(100);
            bar.setProgress(ktProgressPct);
            bar.setProgressTintList(ColorStateList.valueOf(cOk));
            activeProgressBar = bar;
            card.addView(bar, marginBottomLp(10));
            LinearLayout row = new LinearLayout(this);
            row.setOrientation(LinearLayout.HORIZONTAL);
            TextView txt = makeMuted(ktProgressText);
            activeProgressText = txt;
            row.addView(txt, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
            TextView pct = makeTitle(ktProgressPct + "%");
            pct.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13.5f);
            activeProgressPctText = pct;
            row.addView(pct);
            card.addView(row);
        } else if (ktStage == KtStage.WAIT) {
            LinearLayout top = new LinearLayout(this);
            top.setOrientation(LinearLayout.HORIZONTAL);
            top.setGravity(Gravity.CENTER_VERTICAL);
            top.addView(makeBadge("● 手机传输已就绪", isDarkTheme ? 0x2922C55E : 0x1C16A34A, cOk));
            View sp = new View(this);
            top.addView(sp, new LinearLayout.LayoutParams(0, 1, 1f));
            top.addView(makeMuted("不需要外网"));
            card.addView(top, marginBottomLp(12));

            card.addView(buildNumberedBox(new String[]{
                    "在 Kindle 里打开 kterm 终端（确保和手机连同一个 Wi-Fi 或热点）。",
                    "照着下面敲这行字并回车，就会自动装完并打开工具箱："
            }), marginBottomLp(12));

            LinearLayout cmdBox = new LinearLayout(this);
            cmdBox.setOrientation(LinearLayout.VERTICAL);
            cmdBox.setBackground(makeRoundedBg(cSurface, cBorder, dp(16)));
            cmdBox.setPadding(dp(14), dp(14), dp(14), dp(14));

            TextView cmdTv = new TextView(this);
            cmdTv.setText(ktermCommand);
            cmdTv.setTextColor(cInk);
            cmdTv.setTypeface(Typeface.MONOSPACE, Typeface.BOLD);
            cmdTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 14.5f);
            cmdTv.setTextIsSelectable(true);
            cmdBox.addView(cmdTv, marginBottomLp(10));

            cmdBox.addView(makeSoftButton("复制这行字", new View.OnClickListener() {
                @Override
                public void onClick(View v) {
                    ClipboardManager cm = (ClipboardManager) getSystemService(Context.CLIPBOARD_SERVICE);
                    if (cm != null) {
                        cm.setPrimaryClip(ClipData.newPlainText("cmd", ktermCommand));
                    }
                    showToast("已复制，可发送到 Kindle", "ok");
                }
            }));
            card.addView(cmdBox, marginBottomLp(12));
            card.addView(makeMuted("● 正在等 Kindle 那边回车拉取…"));
        } else if (ktStage == KtStage.PULLING) {
            card.addView(makeTitle("Kindle 正在自己完成安装…"), marginBottomLp(14));
            ProgressBar bar = new ProgressBar(this, null, android.R.attr.progressBarStyleHorizontal);
            bar.setMax(100);
            bar.setProgress(ktProgressPct);
            bar.setProgressTintList(ColorStateList.valueOf(cOk));
            activeProgressBar = bar;
            card.addView(bar, marginBottomLp(10));
            LinearLayout row = new LinearLayout(this);
            row.setOrientation(LinearLayout.HORIZONTAL);
            TextView txt = makeMuted(ktProgressText);
            activeProgressText = txt;
            row.addView(txt, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
            TextView pct = makeTitle(ktProgressPct + "%");
            pct.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13.5f);
            activeProgressPctText = pct;
            row.addView(pct);
            card.addView(row);
        } else {
            card.addView(makeBadge("✓ 安装并启动成功", isDarkTheme ? 0x2922C55E : 0x1C16A34A, cOk), marginBottomLp(10));
            card.addView(makeTitle("已记住这台手机，正在直接连接…"), marginBottomLp(12));
            card.addView(makePrimaryButton("直接进入这台 Kindle", new View.OnClickListener() {
                @Override
                public void onClick(View v) {
                    probeOnceForNewKindle();
                }
            }));
        }
        bodyColumn.addView(card);
    }

    // =========================================================================
    // Auto-Discovery & Zero-QR Connection After Install
    // =========================================================================

    private void startWaitingForKindleLoop() {
        if (waitingKindleOnline) return;
        waitingKindleOnline = true;
        bgExecutor.submit(new Runnable() {
            @Override
            public void run() {
                int attempts = 0;
                while (waitingKindleOnline && attempts < 24 && !isFinishing() && !isDestroyed()) {
                    attempts++;
                    String matchedId = scanAndClaimPreseededKindle();
                    if (!matchedId.isEmpty()) {
                        finishWithConnectedDevice(matchedId);
                        return;
                    }
                    try {
                        Thread.sleep(2500L);
                    } catch (InterruptedException ignored) {
                        return;
                    }
                }
            }
        });
    }

    private void probeOnceForNewKindle() {
        showToast("正在查找刚装好的 Kindle…", "info");
        bgExecutor.submit(new Runnable() {
            @Override
            public void run() {
                String matchedId = scanAndClaimPreseededKindle();
                if (!matchedId.isEmpty()) {
                    finishWithConnectedDevice(matchedId);
                } else {
                    runOnUiThread(new Runnable() {
                        @Override
                        public void run() {
                            showToast("还没搜到它，请先在 Kindle 点开「开源阅读工具箱」或从 KUAL 启动", "warn");
                        }
                    });
                }
            }
        });
    }

    private String scanAndClaimPreseededKindle() {
        Map<String, DiscoveredDevice> found = LanDiscoveryEngine.discoverAll(
                InstallWizardActivity.this,
                Collections.<DeviceModels.BoundDevice>emptyList(),
                null);
        if (found.isEmpty()) return "";

        List<String> pendingTokens = store.getPendingPreseedTokens();
        String phoneName = resolvePhoneDeviceName();
        String clientKey = store.getOrCreateClientKey();

        for (DiscoveredDevice dev : found.values()) {
            for (String tok : pendingTokens) {
                AuthCheckResult auth = KindleBoxApi.checkAuth(dev.ip, dev.port, tok, phoneName, clientKey);
                if (auth.reachable && (!auth.requirePin || auth.authenticated)) {
                    store.saveClientToken(dev.deviceId, tok, dev);
                    store.removePendingPreseedToken(tok);
                    return dev.deviceId;
                }
            }
            if (!dev.requirePin) {
                store.upsertDiscovered(dev, true);
                return dev.deviceId;
            }
        }
        return "";
    }

    private void finishWithConnectedDevice(final String deviceId) {
        waitingKindleOnline = false;
        runOnUiThread(new Runnable() {
            @Override
            public void run() {
                if (isFinishing() || isDestroyed()) return;
                Intent res = new Intent();
                res.putExtra(EXTRA_CONNECTED_DEVICE_ID, deviceId);
                setResult(RESULT_OK, res);
                finish();
            }
        });
    }

    // =========================================================================
    // PC Fallback Bottom Sheet
    // =========================================================================

    private void showPcFallbackSheet() {
        modalSheet.removeAllViews();
        LinearLayout top = new LinearLayout(this);
        top.setOrientation(LinearLayout.HORIZONTAL);
        top.setGravity(Gravity.CENTER_VERTICAL);
        top.addView(makeTitle("手头只有电脑怎么装？"), new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
        TextView close = new TextView(this);
        close.setText("关闭");
        close.setTextColor(cMuted);
        close.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13.5f);
        close.setPadding(dp(8), dp(4), dp(2), dp(4));
        close.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                dismissModal(null);
            }
        });
        top.addView(close);
        modalSheet.addView(top, marginBottomLp(10));

        modalSheet.addView(makeMuted("如果手头既没有能连手机的数据线，Kindle 里也没有终端或 KOReader，只需用电脑传一次："), marginBottomLp(12));
        modalSheet.addView(buildNumberedBox(new String[]{
                "把工具箱安装包发到电脑，解压后把里面的文件夹直接拖进 Kindle 根目录。",
                "先安全弹出再拔掉数据线，在 Kindle 书库点开「开源阅读工具箱」（或在 KUAL 中启动），手机就能自动搜到它了。"
        }), marginBottomLp(14));

        modalSheet.addView(makePrimaryButton("把安装包发给电脑 / 微信", new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                dismissModal(new Runnable() {
                    @Override
                    public void run() {
                        sharePackageToPc();
                    }
                });
            }
        }));

        modalOverlay.setVisibility(View.VISIBLE);
        modalOverlay.setAlpha(0f);
        modalOverlay.animate().alpha(1f).setDuration(180L).start();
        modalSheet.setTranslationY(dp(28));
        modalSheet.animate().translationY(0f).setDuration(220L).setInterpolator(new DecelerateInterpolator(2f)).start();
        modalOpen = true;
    }

    private void fetchOnlineLatestPackage() {
        checkingOnlinePkg = true;
        renderScreen();
        showToast("正在联网获取最新版安装包…", "info");
        bgExecutor.submit(new Runnable() {
            @Override
            public void run() {
                try {
                    final ResolvedPackage pkg = InstallPackageManager.downloadLatestOnlinePackage(
                            InstallWizardActivity.this, null);
                    runOnUiThread(new Runnable() {
                        @Override
                        public void run() {
                            checkingOnlinePkg = false;
                            cachedVersionLabel = pkg.version;
                            selectedPkgMode = PackageSourceMode.ONLINE_CACHED;
                            if (heroStageView != null) heroStageView.nudgeHop();
                            showToast("已准备在线最新版 v" + pkg.version, "ok");
                            if (currentScreen == Screen.PACKAGE) renderScreen();
                        }
                    });
                } catch (final Exception e) {
                    runOnUiThread(new Runnable() {
                        @Override
                        public void run() {
                            checkingOnlinePkg = false;
                            if (currentScreen == Screen.PACKAGE) renderScreen();
                            showToast("暂未连上在线源，可继续选 App 内置包", "warn");
                        }
                    });
                }
            }
        });
    }

    private void sharePackageToPc() {
        showToast("正在准备安装包…", "info");
        bgExecutor.submit(new Runnable() {
            @Override
            public void run() {
                try {
                    ResolvedPackage pkg = InstallPackageManager.resolvePackage(
                            InstallWizardActivity.this, effectivePkgMode(), null);
                    final Uri uri = InstallFileProvider.buildUri(InstallWizardActivity.this, pkg.zipFile);
                    runOnUiThread(new Runnable() {
                        @Override
                        public void run() {
                            Intent share = new Intent(Intent.ACTION_SEND);
                            share.setType("application/zip");
                            share.putExtra(Intent.EXTRA_STREAM, uri);
                            share.addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION);
                            startActivity(Intent.createChooser(share, "发送 LegadoBox 安装包到电脑 / 微信"));
                        }
                    });
                } catch (final Exception e) {
                    runOnUiThread(new Runnable() {
                        @Override
                        public void run() {
                            showToast(e.getMessage(), "err");
                        }
                    });
                }
            }
        });
    }

    private void dismissModal(final Runnable onDone) {
        if (!modalOpen) {
            if (onDone != null) onDone.run();
            return;
        }
        modalOpen = false;
        modalOverlay.animate().alpha(0f).setDuration(160L).setInterpolator(new AccelerateInterpolator(1.4f))
                .setListener(new AnimatorListenerAdapter() {
                    @Override
                    public void onAnimationEnd(Animator animation) {
                        modalOverlay.animate().setListener(null);
                        modalOverlay.setVisibility(View.GONE);
                        if (onDone != null) onDone.run();
                    }
                }).start();
    }

    // =========================================================================
    // UI Builders & Helpers
    // =========================================================================

    private View buildStepper(int activeStep, String s1, String s2, String s3) {
        LinearLayout row = new LinearLayout(this);
        row.setOrientation(LinearLayout.HORIZONTAL);
        String[] labels = new String[]{s1, s2, s3};
        for (int i = 0; i < 3; i++) {
            int num = i + 1;
            LinearLayout col = new LinearLayout(this);
            col.setOrientation(LinearLayout.VERTICAL);
            View bar = new View(this);
            int barColor = num < activeStep ? cOk : (num == activeStep ? cPrimary : cSurface);
            bar.setBackground(makeRoundedBg(barColor, 0, dp(99)));
            col.addView(bar, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, dp(4)));

            TextView tv = new TextView(this);
            tv.setText(labels[i]);
            tv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11.5f);
            tv.setTypeface(num <= activeStep ? Typeface.DEFAULT_BOLD : Typeface.DEFAULT);
            tv.setTextColor(num <= activeStep ? cInk : cMuted);
            tv.setPadding(0, dp(5), 0, 0);
            col.addView(tv);

            LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f);
            if (i < 2) lp.setMarginEnd(dp(8));
            row.addView(col, lp);
        }
        return row;
    }

    private View buildNumberedBox(String[] lines) {
        LinearLayout box = new LinearLayout(this);
        box.setOrientation(LinearLayout.VERTICAL);
        box.setBackground(makeRoundedBg(cSurface, cBorder, dp(16)));
        box.setPadding(dp(14), dp(12), dp(14), dp(12));
        for (int i = 0; i < lines.length; i++) {
            LinearLayout row = new LinearLayout(this);
            row.setOrientation(LinearLayout.HORIZONTAL);
            row.setGravity(Gravity.TOP);

            TextView num = new TextView(this);
            num.setText(String.valueOf(i + 1));
            num.setTextColor(cInk);
            num.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12);
            num.setTypeface(Typeface.DEFAULT_BOLD);
            num.setGravity(Gravity.CENTER);
            num.setBackground(makeRoundedBg(cCard, cBorder, dp(999)));
            LinearLayout.LayoutParams nLp = new LinearLayout.LayoutParams(dp(22), dp(22));
            nLp.setMarginEnd(dp(10));
            nLp.topMargin = dp(1);
            row.addView(num, nLp);

            TextView text = new TextView(this);
            text.setText(lines[i]);
            text.setTextColor(cInk);
            text.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13.5f);
            text.setLineSpacing(dp(2), 1f);
            row.addView(text, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

            LinearLayout.LayoutParams rLp = new LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
            if (i < lines.length - 1) rLp.bottomMargin = dp(10);
            box.addView(row, rLp);
        }
        return box;
    }

    private LinearLayout makeCard() {
        LinearLayout card = new LinearLayout(this);
        card.setOrientation(LinearLayout.VERTICAL);
        card.setBackground(makeRoundedBg(cCard, cBorder, dp(22)));
        card.setPadding(dp(18), dp(18), dp(18), dp(18));
        return card;
    }

    private TextView makeTitle(String text) {
        TextView tv = new TextView(this);
        tv.setText(text);
        tv.setTextColor(cInk);
        tv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 16.5f);
        tv.setTypeface(Typeface.DEFAULT_BOLD);
        return tv;
    }

    private TextView makeMuted(String text) {
        TextView tv = new TextView(this);
        tv.setText(text);
        tv.setTextColor(cMuted);
        tv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13f);
        tv.setLineSpacing(dp(2), 1f);
        return tv;
    }

    private TextView makeBadge(String text, int bgColor, int fgColor) {
        TextView tv = new TextView(this);
        tv.setText(text);
        tv.setTextColor(fgColor);
        tv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11.5f);
        tv.setTypeface(Typeface.DEFAULT_BOLD);
        tv.setPadding(dp(9), dp(4), dp(9), dp(4));
        tv.setBackground(makeRoundedBg(bgColor, 0, dp(999)));
        return tv;
    }

    private TextView makeNextButton(String text, boolean enabled, View.OnClickListener listener) {
        if (enabled) {
            return makePrimaryButton(text, listener);
        }
        TextView btn = new TextView(this);
        btn.setText(text);
        int fill = isDarkTheme ? Color.parseColor("#1D2128") : Color.parseColor("#E5E7EB");
        int textCol = isDarkTheme ? Color.parseColor("#5B6370") : Color.parseColor("#9CA3AF");
        btn.setTextColor(textCol);
        btn.setTextSize(TypedValue.COMPLEX_UNIT_SP, 15);
        btn.setTypeface(Typeface.DEFAULT_BOLD);
        btn.setGravity(Gravity.CENTER);
        btn.setMinimumHeight(dp(48));
        btn.setBackground(makeRoundedBg(fill, cBorder, dp(16)));
        btn.setEnabled(false);
        btn.setClickable(false);
        return btn;
    }

    private TextView makePrimaryButton(String text, View.OnClickListener listener) {
        TextView btn = new TextView(this);
        btn.setText(text);
        btn.setTextColor(cPrimaryText);
        btn.setTextSize(TypedValue.COMPLEX_UNIT_SP, 15);
        btn.setTypeface(Typeface.DEFAULT_BOLD);
        btn.setGravity(Gravity.CENTER);
        btn.setMinimumHeight(dp(48));
        btn.setBackground(makeRippleRounded(cPrimary, cPrimary, isDarkTheme ? 0x26111827 : 0x33FFFFFF, dp(16)));
        btn.setOnClickListener(listener);
        return btn;
    }

    private TextView makeSoftButton(String text, View.OnClickListener listener) {
        TextView btn = new TextView(this);
        btn.setText(text);
        btn.setTextColor(cInk);
        btn.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13.5f);
        btn.setTypeface(Typeface.DEFAULT_BOLD);
        btn.setGravity(Gravity.CENTER);
        btn.setMinimumHeight(dp(42));
        btn.setBackground(makeRippleRounded(cSurface, cBorder, isDarkTheme ? 0x22FFFFFF : 0x100F172A, dp(14)));
        btn.setOnClickListener(listener);
        return btn;
    }

    private EditText makeEditText(String hint, String value, int inputType) {
        EditText et = new EditText(this);
        et.setHint(hint);
        et.setText(value);
        et.setInputType(inputType);
        et.setTextColor(cInk);
        et.setHintTextColor(cMuted);
        et.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13.5f);
        et.setSingleLine(true);
        et.setPadding(dp(12), dp(10), dp(12), dp(10));
        et.setBackground(makeRoundedBg(cCard, cBorder, dp(12)));
        return et;
    }

    private LinearLayout.LayoutParams marginBottomLp(int dpVal) {
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        lp.bottomMargin = dp(dpVal);
        return lp;
    }

    private LinearLayout.LayoutParams marginTopLp(int dpVal) {
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        lp.topMargin = dp(dpVal);
        return lp;
    }

    private GradientDrawable makeRoundedBg(int fill, int stroke, int radiusPx) {
        return makeRoundedBg(fill, stroke, 1, radiusPx);
    }

    private GradientDrawable makeRoundedBg(int fill, int stroke, int strokeDp, int radiusPx) {
        GradientDrawable gd = new GradientDrawable();
        gd.setColor(fill);
        gd.setCornerRadius(radiusPx);
        if (stroke != 0 && strokeDp > 0) gd.setStroke(dp(strokeDp), stroke);
        return gd;
    }

    private RippleDrawable makeRippleRounded(int fill, int stroke, int rippleColor, int radiusPx) {
        return makeRippleRounded(fill, stroke, 1, rippleColor, radiusPx);
    }

    private RippleDrawable makeRippleRounded(int fill, int stroke, int strokeDp, int rippleColor, int radiusPx) {
        return new RippleDrawable(
                ColorStateList.valueOf(rippleColor),
                makeRoundedBg(fill, stroke, strokeDp, radiusPx),
                null);
    }

    private void showToast(final String msg, final String type) {
        if (msg == null || msg.trim().isEmpty()) return;
        runOnUiThread(new Runnable() {
            @Override
            public void run() {
                if (toastPill == null) return;
                if (toastHideTask != null) toastPill.removeCallbacks(toastHideTask);
                int bg = cPrimary;
                int fg = cPrimaryText;
                if ("ok".equals(type)) {
                    bg = cOk;
                    fg = Color.WHITE;
                } else if ("err".equals(type)) {
                    bg = Color.parseColor(isDarkTheme ? "#EF4444" : "#DC2626");
                    fg = Color.WHITE;
                } else if ("warn".equals(type)) {
                    bg = Color.parseColor(isDarkTheme ? "#F59E0B" : "#D97706");
                    fg = Color.WHITE;
                }
                toastPill.setBackground(makeRoundedBg(bg, 0, dp(14)));
                toastPill.setTextColor(fg);
                toastPill.setText(msg.trim());
                toastPill.setVisibility(View.VISIBLE);
                toastPill.setAlpha(0f);
                toastPill.setTranslationY(dp(10));
                toastPill.animate().alpha(1f).translationY(0f).setDuration(200L).start();
                toastHideTask = new Runnable() {
                    @Override
                    public void run() {
                        if (toastPill != null) {
                            toastPill.animate().alpha(0f).setDuration(180L).withEndAction(new Runnable() {
                                @Override
                                public void run() {
                                    if (toastPill != null) toastPill.setVisibility(View.GONE);
                                }
                            }).start();
                        }
                    }
                };
                toastPill.postDelayed(toastHideTask, "err".equals(type) ? 4500L : 2100L);
            }
        });
    }

    private String resolvePhoneDeviceName() {
        String globalName = "";
        try {
            String raw = Settings.Global.getString(getContentResolver(), Settings.Global.DEVICE_NAME);
            if (raw != null && !raw.trim().isEmpty()) {
                globalName = raw;
            } else {
                String bt = Settings.Secure.getString(getContentResolver(), "bluetooth_name");
                if (bt != null) globalName = bt;
            }
        } catch (Throwable ignored) {
        }
        return DeviceModels.formatPhoneClientName(globalName, Build.BRAND, Build.MODEL);
    }

    private int dp(int v) {
        return Math.round(v * getResources().getDisplayMetrics().density);
    }
}
