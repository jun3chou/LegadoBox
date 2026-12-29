package cn.legadobox.companion;

import android.Manifest;
import android.animation.Animator;
import android.animation.AnimatorListenerAdapter;
import android.animation.ObjectAnimator;
import android.app.Activity;
import android.app.AlertDialog;
import android.app.Dialog;
import android.app.DownloadManager;
import android.content.ClipData;
import android.content.ClipboardManager;
import android.content.ContentValues;
import android.content.Context;
import android.content.DialogInterface;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.content.res.ColorStateList;
import android.content.res.Configuration;
import android.database.Cursor;
import android.graphics.Bitmap;
import android.graphics.Canvas;
import android.graphics.Color;
import android.graphics.ColorFilter;
import android.graphics.Insets;
import android.graphics.Paint;
import android.graphics.PixelFormat;
import android.graphics.RadialGradient;
import android.graphics.Rect;
import android.graphics.RectF;
import android.graphics.RenderEffect;
import android.graphics.Shader;
import android.graphics.Typeface;
import android.graphics.drawable.ColorDrawable;
import android.graphics.drawable.Drawable;
import android.graphics.drawable.GradientDrawable;
import android.graphics.drawable.RippleDrawable;
import android.media.MediaScannerConnection;
import android.net.ConnectivityManager;
import android.net.Network;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.os.Environment;
import android.os.Handler;
import android.os.Looper;
import android.provider.MediaStore;
import android.provider.OpenableColumns;
import android.provider.Settings;
import android.text.Editable;
import android.text.InputFilter;
import android.text.InputType;
import android.text.TextUtils;
import android.text.TextWatcher;
import android.transition.ChangeBounds;
import android.transition.Fade;
import android.transition.TransitionManager;
import android.transition.TransitionSet;
import android.util.TypedValue;
import android.view.Gravity;
import android.view.KeyEvent;
import android.view.MotionEvent;
import android.view.View;
import android.view.ViewGroup;
import android.view.Window;
import android.view.WindowInsets;
import android.view.WindowInsetsController;
import android.view.animation.AccelerateInterpolator;
import android.view.animation.DecelerateInterpolator;
import android.view.animation.PathInterpolator;
import android.view.inputmethod.EditorInfo;
import android.view.inputmethod.InputMethodManager;
import android.webkit.CookieManager;
import android.webkit.DownloadListener;
import android.webkit.JavascriptInterface;
import android.webkit.URLUtil;
import android.webkit.ValueCallback;
import android.webkit.WebChromeClient;
import android.webkit.WebResourceError;
import android.webkit.WebResourceRequest;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.ArrayAdapter;
import android.widget.Button;
import android.widget.EditText;
import android.widget.FrameLayout;
import android.widget.ImageView;
import android.widget.LinearLayout;
import android.widget.ProgressBar;
import android.widget.ScrollView;
import android.widget.Spinner;
import android.widget.TextView;
import cn.legadobox.companion.model.DeviceModels;
import cn.legadobox.companion.model.DeviceModels.BoundDevice;
import cn.legadobox.companion.model.DeviceModels.DiscoveredDevice;
import cn.legadobox.companion.model.DeviceModels.HubLightState;
import cn.legadobox.companion.model.DeviceModels.QrPayload;
import cn.legadobox.companion.model.DeviceModels.ShareAction;
import cn.legadobox.companion.model.DeviceModels.SharedFileItem;
import cn.legadobox.companion.net.KindleBoxApi;
import cn.legadobox.companion.net.KindleBoxApi.ActionResult;
import cn.legadobox.companion.net.KindleBoxApi.AuthCheckResult;
import cn.legadobox.companion.net.KindleBoxApi.BindResult;
import cn.legadobox.companion.net.KindleBoxApi.SelfUpdateCheckResult;
import cn.legadobox.companion.net.KindleBoxApi.UploadResult;
import cn.legadobox.companion.net.KindleBoxApi.WallpaperDescriptor;
import cn.legadobox.companion.install.ApkInstallResultReceiver;
import cn.legadobox.companion.install.AppReleaseHistory;
import cn.legadobox.companion.install.AppSelfUpdateManager;
import cn.legadobox.companion.install.AppSelfUpdateManager.AppUpdateCheckResult;
import cn.legadobox.companion.install.InstallWizardActivity;
import cn.legadobox.companion.ui.OfflineBoxView;
import cn.legadobox.companion.reader.LocalLibraryStore;
import cn.legadobox.companion.reader.ShelfHomeView;
import cn.legadobox.companion.reader.ReaderActivity;
import cn.legadobox.companion.reader.ReaderModels;
import cn.legadobox.companion.reader.ReaderSyncManager;
import cn.legadobox.companion.net.LanDiscoveryEngine;
import cn.legadobox.companion.net.LanDiscoveryEngine.ScanMode;
import cn.legadobox.companion.remote.RemoteModels.RemoteDeviceTarget;
import cn.legadobox.companion.remote.RemotePrefs;
import cn.legadobox.companion.remote.RemoteTurnActivity;
import cn.legadobox.companion.store.DeviceStore;
import cn.legadobox.companion.store.WallpaperPreviewCache;
import cn.legadobox.companion.ui.Kindle3DInspectView;
import cn.legadobox.companion.ui.KindlePortalTransition;
import cn.legadobox.companion.ui.KindleShellPalette;
import cn.legadobox.companion.ui.KindleShellPalette.ShellColor;
import cn.legadobox.companion.ui.KindleShowcaseViews.KindleSilhouetteView;
import cn.legadobox.companion.ui.KindleShowcaseViews.LayoutModeIconView;
import cn.legadobox.companion.ui.KindleShowcaseViews.MenuIconView;
import cn.legadobox.companion.ui.KindleShowcaseViews.MiniBatteryView;
import cn.legadobox.companion.ui.KindleShowcaseViews.MoreDotsIconView;
import cn.legadobox.companion.ui.KindleShowcaseViews.QrIconView;
import cn.legadobox.companion.ui.KindleShowcaseViews.RadarDotView;
import cn.legadobox.companion.ui.KindleShowcaseViews.RadarShowcaseView;
import cn.legadobox.companion.ui.KindleShowcaseViews.RemoteIconView;
import cn.legadobox.companion.ui.PullToRefreshLayout;
import cn.legadobox.companion.ui.KindleShowcaseViews.UpdateIconView;
import cn.legadobox.companion.ui.ReleaseNotesView;
import cn.legadobox.companion.util.ShareImageProvider;
import cn.legadobox.companion.util.WebDownloadHelper;
import java.io.File;
import java.io.FileInputStream;
import java.io.FileOutputStream;
import java.io.InputStream;
import java.io.OutputStream;
import java.util.ArrayList;
import java.util.Collections;
import java.util.HashMap;
import java.util.HashSet;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.function.Consumer;
import org.json.JSONObject;

public class MainActivity extends Activity {
    final MainHubListController hubListController = new MainHubListController(this);
    final MainReaderSyncController readerSyncController = new MainReaderSyncController(this);
    final MainShareController shareController = new MainShareController(this);
    final MainUpdateCenterController updateController = new MainUpdateCenterController(this);
    final MainDeviceActionsController deviceActionsController = new MainDeviceActionsController(this);

    static final int REQ_SCAN_QR = 1001;
    static final int REQ_FILE_CHOOSER = 1002;
    static final int REQ_CAMERA_PERM = 1003;
    static final int REQ_QUICK_BOOK_PICKER = 1004;
    static final int REQ_BATCH_BOX_ZIP = 1005;
    static final int REQ_BATCH_LEGADO_ZIP = 1006;
    static final int REQ_INSTALL_WIZARD = 1007;
    static final int REQ_UNKNOWN_APP_SOURCES = 1008;
    static final int REQ_LOCAL_READER = 1009;

    DeviceStore store;
    LocalLibraryStore libraryStore;
    WallpaperPreviewCache wallpaperCache;
    final ExecutorService bgExecutor = Executors.newCachedThreadPool();

    final Map<String, DiscoveredDevice> onlineMap = new LinkedHashMap<>();
    final Map<String, KindleSilhouetteView> activeSilhouetteViews = new HashMap<>();
    final Set<String> wallpaperFetching = new HashSet<>();
    final Set<String> firmwareFallbackTried = Collections.synchronizedSet(new HashSet<String>());
    final Set<String> batteryFallbackTried = Collections.synchronizedSet(new HashSet<String>());
    final Map<String, int[]> liveBatteryCache = new HashMap<>();
    final Set<String> removedDeviceIds = Collections.synchronizedSet(new HashSet<>());
    // Explicit connections made during a scan take precedence over its older snapshot.
    final Set<String> scanOverrides = new HashSet<>(); // guarded by onlineMap
    final Map<String, String> sessionShellColors = new HashMap<>();
    final Map<String, String> pendingWebColorSync = new HashMap<>();
    boolean autoStopRunningLegado = false;
    List<DiscoveredDevice> pendingLocalUpdateTargets = null;
    File activeBatchTempZip = null;
    volatile long lastRenameAtMs = 0L;
    DiscoveredDevice activeDevice = null;
    DiscoveredDevice quickBookTarget = null;
    String activeBaseUrl = "";
    volatile boolean scanning = false;
    volatile boolean hubDisposed;
    boolean userInteractedHub = false;
    String retryDeviceId;
    boolean appWentBackground = false;
    boolean awaitingInternalActivityResult = false;

    static final long ACTIVE_PROBE_INTERVAL_MS = 10000L;
    static final long ACTIVE_PROBE_FAST_RETRY_MS = 700L;
    static final int ACTIVE_PROBE_TIMEOUT_MS = 1800;
    final Handler uiHandler = new Handler(Looper.getMainLooper());
    final LocalLibraryStore.TimeListener timeListener = (id, day, seconds) ->
            uiHandler.post(() -> refreshDeviceReadingTime(id, day, seconds));
    final AtomicBoolean activeProbeInFlight = new AtomicBoolean(false);
    final AtomicBoolean offlineReconnectInFlight = new AtomicBoolean(false);
    boolean activeDeviceOnline = true;
    long lastWebPageFinishedAtMs = 0L;
    int activeProbeFailStreak = 0;
    long activeProbeGeneration = 0L;
    ConnectivityManager.NetworkCallback networkCallback = null;
    final Runnable activeProbeTask = new Runnable() {
        @Override
        public void run() {
            triggerActiveDeviceProbe();
        }
    };
    final Runnable netChangeHubRefreshTask = new Runnable() {
        @Override
        public void run() {
            if (!isFinishing() && !isDestroyed() && !appWentBackground
                    && homeHost != null && homeHost.getVisibility() == View.VISIBLE && !scanning) {
                startDiscovery(false);
            }
        }
    };

    ValueCallback<Uri[]> fileUploadCallback;

    // Theme colors
    boolean isDarkTheme = false;
    boolean activeBarDark = false;
    int activeBarBgColor;
    int cBg;
    int cCard;
    int cSurface;
    int cBorder;
    int cInk;
    int cMuted;
    int cOk;
    int cWarn;
    int cPrimary;
    int cPrimaryText;

    // Root views
    FrameLayout rootContainer;
    LinearLayout hubView;
    LinearLayout pairDock;
    FrameLayout homeHost;
    ShelfHomeView shelfHome;
    String shelfReaderDevice;
    LinearLayout hubStatusRow;
    TextView hubStatusText;
    RadarDotView hubRadarDot;
    PullToRefreshLayout hubPull;
    RemoteIconView hubRemoteIcon;
    View hubRemoteActiveDot;
    FrameLayout hubOptions;
    View hubUpdateDot;
    volatile AppUpdateCheckResult cachedAppUpdate;
    File pendingApkInstallFile = null;
    boolean appUpdateCheckInFlight;
    Consumer<AppUpdateCheckResult> pendingAppCheckUi;
    final AtomicBoolean appApkDownloadInFlight = new AtomicBoolean(false);
    LinearLayout hubListContainer;
    TextView hubInstallSep;
    TextView hubInstallLink;
    long scanStartedAtMs = 0L;
    boolean shelfLayoutMode = false;
    final Set<String> animatedHubIds = new HashSet<>();
    String expandedHubDeviceId = "";
    String renderedExpandedDeviceId = "";
    final Map<String, FrameLayout> hubCardSlots = new LinkedHashMap<>();
    final Map<String, HubDeviceEntry> renderedHubEntries = new LinkedHashMap<>();

    static final class HubDeviceEntry {
        final String deviceId;
        final DiscoveredDevice onlineDev;
        final BoundDevice bound;

        HubDeviceEntry(String deviceId, DiscoveredDevice onlineDev, BoundDevice bound) {
            this.deviceId = deviceId;
            this.onlineDev = onlineDev;
            this.bound = bound;
        }
    }

    LinearLayout webContainer;
    FrameLayout webStage;
    LinearLayout webNativeTopBar;
    View webStatusDot;
    TextView webDevicePillText;
    WebView webView;
    LinearLayout webErrorOverlay;
    TextView webErrorMsg;

    int insetLeftPx = 0;
    int insetTopPx = 0;
    int insetRightPx = 0;
    int insetBottomPx = 0;
    int imeBottomPx = 0;
    boolean webBridgeAcked = false;
    boolean webPageReady = false;
    boolean webInsetsInstalled;
    int lastWebTop = -1;
    int lastWebBottom = -1;
    boolean offlinePageStarted;
    boolean pendingWebReveal = false;
    KindlePortalTransition portalTransition;
    final RectF lastPortalAnchorRect = new RectF();
    String lastPortalDeviceId = "";

    FrameLayout modalOverlay;
    View modalScrim;
    LinearLayout modalSheet;
    boolean modalOpen = false;
    boolean modalCancelable = true;
    int updateSheetSessionSeq = 0;

    static final class InlineUpdateRowState {
        String badgeText = "";
        String detailText = "";
        boolean inProgress = false;
        boolean done = false;
        boolean failed = false;
    }
    FrameLayout popoverOverlay;
    LinearLayout popoverCard;
    boolean popoverOpen = false;
    ImageView spotlightBlurView = null;
    Bitmap spotlightBlurBmp = null;
    float lastSpotlightBlurPx = -1f;
    View spotlightScrim;
    FrameLayout spotlightOverlay;
    TextView spotlightDetails;
    Kindle3DInspectView spotlight3DView;
    boolean spotlightOpen = false;
    String spotlightDeviceId = "";
    String spotlightHiddenDeviceId = "";
    View spotlightSourceView = null;
    FrameLayout toastHost;
    TextView toastPill;
    Runnable toastHideTask;

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        store = new DeviceStore(this);
        getLibraryStore().setTimeListener(timeListener);
        shelfLayoutMode = store.isShelfLayoutMode();
        wallpaperCache = new WallpaperPreviewCache(this);
        initThemeColors();
        buildUi();
        View root = createRootContainer();
        setContentView(root);
        applySystemBarStyle();

        handleIncomingShareIntent(getIntent());
        startDiscovery(false);
        registerNetworkCallback();
        initAppSelfUpdateAutoCheck();
    }

    @Override
    protected void onNewIntent(Intent intent) {
        super.onNewIntent(intent);
        setIntent(intent);
        handleIncomingShareIntent(intent);
    }

    @Override
    protected void onStart() {
        super.onStart();
        if (appWentBackground) {
            appWentBackground = false;
            if (homeHost != null && homeHost.getVisibility() == View.VISIBLE && !scanning) {
                startDiscovery(false);
            } else if (webContainer != null && webContainer.getVisibility() == View.VISIBLE && activeDevice != null) {
                startActiveDeviceWatch(true);
                if (webView != null && webPageReady) {
                    pushWebConnectionState(true);
                }
            }
        }
    }

    @Override
    protected void onResume() {
        super.onResume();
        if (shelfHome != null) shelfHome.foreground(true);
        awaitingInternalActivityResult = false;
        if (webView != null) {
            webView.onResume();
        }
        if (webContainer != null && webContainer.getVisibility() == View.VISIBLE && activeDevice != null) {
            startActiveDeviceWatch(false);
        }
        updateHubRemoteActiveDotVisibility();
        String remoteExitToast = RemoteTurnActivity.consumePendingExitToast();
        if (!remoteExitToast.isEmpty()) {
            toastOk(remoteExitToast);
        }
        ApkInstallResultReceiver.setListener(new ApkInstallResultReceiver.Listener() {
            @Override
            public void onInstallFailure(int status, String message) {
                toastErr(message);
            }

            @Override
            public void onInstallSuccess() {
                toastOk("更新安装完成");
            }
        });
        if (pendingApkInstallFile == null && AppSelfUpdateManager.canRequestPackageInstalls(this)) {
            File persisted = AppSelfUpdateManager.consumeRecentPendingInstallFile(this, 5L * 60_000L);
            if (persisted != null) {
                launchApkInstaller(persisted);
            }
        }
    }

    @Override
    protected void onPause() {
        if (shelfHome != null) shelfHome.foreground(false);
        stopActiveDeviceWatch();
        if (webView != null) {
            webView.onPause();
        }
        super.onPause();
    }

    @Override
    protected void onStop() {
        super.onStop();
        if (!isChangingConfigurations() && !awaitingInternalActivityResult) {
            appWentBackground = true;
        }
    }

    @Override
    protected void onDestroy() {
        hubDisposed = true;
        ApkInstallResultReceiver.setListener(null);
        stopActiveDeviceWatch();
        unregisterNetworkCallback();
        if (libraryStore != null) libraryStore.removeTimeListener(timeListener);
        uiHandler.removeCallbacksAndMessages(null);
        if (shelfHome != null) shelfHome.dispose();
        super.onDestroy();
        if (portalTransition != null) {
            portalTransition.cancel();
        }
        cleanupBatchTempZip();
        applyModalBackdropBlur(false);
        applySpotlightBackdropBlur(0f);
        if (spotlightBlurBmp != null) {
            if (!spotlightBlurBmp.isRecycled()) spotlightBlurBmp.recycle();
            spotlightBlurBmp = null;
        }
        if (webView != null) {
            webView.destroy();
            webView = null;
        }
        bgExecutor.shutdownNow();
    }

    @Override
    public void onBackPressed() {
        if (popoverOpen) {
            dismissPopoverMenu(null);
            return;
        }
        if (modalOpen) {
            if (modalCancelable) {
                dismissModernModalSheet(null);
            }
            return;
        }
        if (spotlightOpen) {
            dismissShelfSpotlight(null);
            return;
        }
        if (webContainer.getVisibility() == View.VISIBLE && webView != null) {
            if (webView instanceof OfflineBoxView local) {
                local.back();
                return;
            }
            if (webView.canGoBack()) {
                webView.goBack();
                return;
            }
            showHubView();
            return;
        }
        if (shelfHome != null && shelfHome.isReading()) {
            shelfHome.back();
            return;
        }
        super.onBackPressed();
    }

    @Override
    public void onRequestPermissionsResult(int requestCode, String[] permissions, int[] grantResults) {
        awaitingInternalActivityResult = false;
        super.onRequestPermissionsResult(requestCode, permissions, grantResults);
        if (requestCode == REQ_CAMERA_PERM) {
            if (grantResults.length > 0 && grantResults[0] == PackageManager.PERMISSION_GRANTED) {
                launchQrScanner();
            } else {
                toast("需要相机权限才能扫码绑定 Kindle");
            }
        }
    }

    @Override
    protected void onActivityResult(int requestCode, int resultCode, Intent data) {
        awaitingInternalActivityResult = false;
        super.onActivityResult(requestCode, resultCode, data);
        if (requestCode == REQ_FILE_CHOOSER) {
            if (fileUploadCallback == null) return;
            Uri[] results = null;
            if (resultCode == RESULT_OK && data != null) {
                ClipData clip = data.getClipData();
                if (clip != null && clip.getItemCount() > 0) {
                    results = new Uri[clip.getItemCount()];
                    for (int i = 0; i < clip.getItemCount(); i++) {
                        results[i] = clip.getItemAt(i).getUri();
                    }
                } else if (data.getData() != null) {
                    results = new Uri[]{data.getData()};
                }
            }
            fileUploadCallback.onReceiveValue(results);
            fileUploadCallback = null;
        } else if (requestCode == REQ_SCAN_QR && resultCode == RESULT_OK && data != null) {
            String qrText = data.getStringExtra(QrScanActivity.EXTRA_QR_TEXT);
            if (qrText != null && !qrText.trim().isEmpty()) {
                handleScannedQr(qrText);
            }
        } else if (requestCode == REQ_QUICK_BOOK_PICKER) {
            DiscoveredDevice target = quickBookTarget;
            quickBookTarget = null;
            if (resultCode == RESULT_OK && data != null && target != null) {
                List<SharedFileItem> items = new ArrayList<>();
                ClipData clip = data.getClipData();
                if (clip != null && clip.getItemCount() > 0) {
                    for (int i = 0; i < clip.getItemCount(); i++) {
                        Uri u = clip.getItemAt(i).getUri();
                        if (u != null) items.add(resolveSharedFile(u, "application/octet-stream"));
                    }
                } else if (data.getData() != null) {
                    items.add(resolveSharedFile(data.getData(), "application/octet-stream"));
                }
                if (!items.isEmpty()) {
                    executeShareUpload(target, ShareAction.BOOKS, items, false);
                }
            }
        } else if ((requestCode == REQ_BATCH_BOX_ZIP || requestCode == REQ_BATCH_LEGADO_ZIP)
                && resultCode == RESULT_OK && data != null && data.getData() != null) {
            confirmBatchLocalZip(data.getData(), requestCode == REQ_BATCH_BOX_ZIP);
        } else if (requestCode == REQ_BATCH_BOX_ZIP || requestCode == REQ_BATCH_LEGADO_ZIP) {
            pendingLocalUpdateTargets = null;
        } else if (requestCode == REQ_INSTALL_WIZARD) {
            if (resultCode == RESULT_OK && data != null) {
                final String connectedId = data.getStringExtra(InstallWizardActivity.EXTRA_CONNECTED_DEVICE_ID);
                toastOk("Kindle 已就绪并完成免密连接");
                startDiscovery(false);
                if (connectedId != null && !connectedId.isEmpty()) {
                    bgExecutor.submit(new Runnable() {
                        @Override
                        public void run() {
                            Map<String, DiscoveredDevice> map = LanDiscoveryEngine.discoverAll(
                                    MainActivity.this, store.list(), null);
                            final DiscoveredDevice dev = map.get(connectedId);
                            if (dev != null) {
                                final BoundDevice b = store.findById(connectedId);
                                runOnUiThread(new Runnable() {
                                    @Override
                                    public void run() {
                                        openDeviceInWebView(dev, b != null ? b.clientToken : "");
                                    }
                                });
                            }
                        }
                    });
                }
            } else {
                renderHubList();
            }
        } else if (requestCode == REQ_UNKNOWN_APP_SOURCES) {
            File apk = pendingApkInstallFile;
            pendingApkInstallFile = null;
            AppSelfUpdateManager.clearPendingInstallPath(this);
            if (apk != null && apk.exists() && AppSelfUpdateManager.canRequestPackageInstalls(this)) {
                launchApkInstaller(apk);
            } else if (apk != null) {
                toastWarn("未开启安装未知应用权限，请授权后再试");
            }
        } else if (requestCode == REQ_LOCAL_READER) {
            if (shelfReaderDevice != null) {
                String device = shelfReaderDevice;
                shelfReaderDevice = null;
                String book = data == null ? null : data.getStringExtra(ReaderActivity.EXTRA_RESULT_BOOK_ID);
                BoundDevice bound = store.findById(device);
                if (book != null && bound != null && !data.getBooleanExtra(ReaderActivity.EXTRA_SKIP_EXIT_SYNC, false)) {
                    DiscoveredDevice live = shelfOnline(device);
                    // onActivityResult precedes onResume. The exit task owns this book and its toast.
                    if (shelfHome != null) shelfHome.readerReturning(device, book, live != null);
                    syncReaderBookAfterExit(device, live, bound.clientToken, book);
                }
            }
        }
    }

    void initThemeColors() {
        isDarkTheme = (getResources().getConfiguration().uiMode & Configuration.UI_MODE_NIGHT_MASK)
                == Configuration.UI_MODE_NIGHT_YES;
        if (isDarkTheme) {
            cBg = Color.parseColor("#0B0C0E");
            cCard = Color.parseColor("#121418");
            cSurface = Color.parseColor("#1A1D24");
            cBorder = 0x14FFFFFF;
            cInk = Color.parseColor("#CFD1D6");
            cMuted = Color.parseColor("#868B96");
            cOk = Color.parseColor("#3AA96B");
            cWarn = Color.parseColor("#D69628");
            cPrimary = Color.parseColor("#CFD1D6");
            cPrimaryText = Color.parseColor("#111827");
        } else {
            cBg = Color.parseColor("#F3F4F7");
            cCard = Color.parseColor("#FFFFFF");
            cSurface = Color.parseColor("#F2F4F7");
            cBorder = 0x100F172A;
            cInk = Color.parseColor("#111827");
            cMuted = Color.parseColor("#6B7280");
            cOk = Color.parseColor("#16A34A");
            cWarn = Color.parseColor("#D97706");
            cPrimary = Color.parseColor("#111827");
            cPrimaryText = Color.parseColor("#FFFFFF");
        }
        activeBarDark = isDarkTheme;
        activeBarBgColor = cBg;
    }

    void applySystemBarStyle() {
        applySystemBarStyle(activeBarDark, activeBarBgColor);
    }

    @SuppressWarnings("deprecation")
    void applySystemBarStyle(boolean dark, int barBgColor) {
        activeBarDark = dark;
        activeBarBgColor = barBgColor;
        getWindow().setStatusBarColor(Color.TRANSPARENT);
        getWindow().setNavigationBarColor(Color.TRANSPARENT);
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            getWindow().setNavigationBarContrastEnforced(false);
            getWindow().setStatusBarContrastEnforced(false);
        }
        View decor = getWindow().getDecorView();
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            getWindow().setDecorFitsSystemWindows(false);
            WindowInsetsController wic = decor != null ? decor.getWindowInsetsController() : null;
            if (wic != null) {
                int mask = WindowInsetsController.APPEARANCE_LIGHT_STATUS_BARS
                        | WindowInsetsController.APPEARANCE_LIGHT_NAVIGATION_BARS;
                wic.setSystemBarsAppearance(dark ? 0 : mask, mask);
            }
        } else if (decor != null) {
            int flags = View.SYSTEM_UI_FLAG_LAYOUT_STABLE
                    | View.SYSTEM_UI_FLAG_LAYOUT_FULLSCREEN
                    | View.SYSTEM_UI_FLAG_LAYOUT_HIDE_NAVIGATION;
            if (!dark) {
                flags |= View.SYSTEM_UI_FLAG_LIGHT_STATUS_BAR | View.SYSTEM_UI_FLAG_LIGHT_NAVIGATION_BAR;
            }
            decor.setSystemUiVisibility(flags);
        }
        if (rootContainer != null) rootContainer.setBackgroundColor(barBgColor);
        if (webContainer != null) webContainer.setBackgroundColor(barBgColor);
    }

    View createRootContainer() {
        final FrameLayout root = new FrameLayout(this);
        rootContainer = root;
        root.setBackgroundColor(cBg);
        root.setOnApplyWindowInsetsListener(new View.OnApplyWindowInsetsListener() {
            @Override
            @SuppressWarnings("deprecation")
            public WindowInsets onApplyWindowInsets(View v, WindowInsets insets) {
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
                    Insets bars = insets.getInsets(
                            WindowInsets.Type.systemBars() | WindowInsets.Type.displayCutout());
                    Insets ime = insets.getInsets(WindowInsets.Type.ime());
                    insetLeftPx = bars.left;
                    insetTopPx = bars.top;
                    insetRightPx = bars.right;
                    insetBottomPx = bars.bottom;
                    imeBottomPx = ime.bottom;
                } else {
                    insetLeftPx = insets.getSystemWindowInsetLeft();
                    insetTopPx = insets.getSystemWindowInsetTop();
                    insetRightPx = insets.getSystemWindowInsetRight();
                    int bottom = insets.getSystemWindowInsetBottom();
                    int stable = insets.getStableInsetBottom();
                    imeBottomPx = bottom > stable + dp(80) ? bottom : 0;
                    insetBottomPx = imeBottomPx > 0 ? stable : bottom;
                }
                applyContainerInsets();
                pushSafeAreaInsetToWeb();
                return insets;
            }
        });
        homeHost = new FrameLayout(this);
        homeHost.addView(hubView);
        shelfHome = new ShelfHomeView(this, store, this::getReaderSyncManager, this::shelfOnline, reading -> {
            userInteractedHub = true;
            hubView.setImportantForAccessibility(reading ? View.IMPORTANT_FOR_ACCESSIBILITY_NO_HIDE_DESCENDANTS
                    : View.IMPORTANT_FOR_ACCESSIBILITY_AUTO);
            hubView.animate().cancel();
            hubView.animate().alpha(reading ? 0f : 1f).translationX(reading ? -dp(20) : 0)
                    .setDuration(225).setInterpolator(new android.view.animation.DecelerateInterpolator()).start();
        }, (device, book, cover) -> {
            BoundDevice bound = store.findById(device);
            if (bound == null || shelfReaderDevice != null) return;
            shelfReaderDevice = device;
            DiscoveredDevice live = shelfOnline(device);
            launchLocalReader(device, book, live, live == null ? "" : bound.clientToken, cover);
        });
        if (shelfHome.isReading()) {
            hubView.setAlpha(0f);
            hubView.setImportantForAccessibility(View.IMPORTANT_FOR_ACCESSIBILITY_NO_HIDE_DESCENDANTS);
        }
        homeHost.addView(shelfHome);
        root.addView(homeHost, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));
        root.addView(webContainer, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));
        portalTransition = new KindlePortalTransition(this, root, homeHost, webContainer);
        root.addView(portalTransition.getOverlayView(), new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));

        toastHost = new FrameLayout(this);
        toastHost.setClickable(false);
        toastHost.setFocusable(false);
        toastPill = new TextView(this);
        toastPill.setVisibility(View.GONE);
        toastPill.setGravity(Gravity.CENTER);
        toastPill.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13);
        toastPill.setTypeface(Typeface.DEFAULT_BOLD);
        toastPill.setPadding(dp(14), dp(10), dp(14), dp(10));
        toastPill.setElevation(dp(12));
        toastPill.setMaxWidth(Math.min((int) (getResources().getDisplayMetrics().widthPixels * 0.90f), dp(360)));
        FrameLayout.LayoutParams tpLp = new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT,
                Gravity.BOTTOM | Gravity.CENTER_HORIZONTAL);
        tpLp.bottomMargin = dp(86);
        toastHost.addView(toastPill, tpLp);
        root.addView(toastHost, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));
        return root;
    }

    void applyContainerInsets() {
        if (hubView != null) {
            hubView.setPadding(
                    insetLeftPx,
                    dp(14) + insetTopPx,
                    insetRightPx,
                    dp(90) + Math.max(insetBottomPx, imeBottomPx)
            );
        }
        if (shelfHome != null) {
            FrameLayout.LayoutParams lp = (FrameLayout.LayoutParams) shelfHome.getLayoutParams();
            // Draw the page and its scrim behind both system bars. Only the
            // keyboard resizes the viewport. The page insets its own controls.
            if (lp.leftMargin != insetLeftPx || lp.rightMargin != insetRightPx
                    || lp.topMargin != 0 || lp.bottomMargin != imeBottomPx) {
                lp.setMargins(insetLeftPx, 0, insetRightPx, imeBottomPx);
                shelfHome.setLayoutParams(lp);
            }
            shelfHome.setSafeArea(insetTopPx, Math.max(0, insetBottomPx - imeBottomPx));
        }
        if (webContainer != null) {
            boolean drawsBehindStatus = webInsetsInstalled && webNativeTopBar.getVisibility() != View.VISIBLE;
            webContainer.setPadding(insetLeftPx, drawsBehindStatus ? 0 : insetTopPx, insetRightPx, imeBottomPx);
        }
        if (modalOverlay != null) {
            modalOverlay.setPadding(
                    dp(12) + insetLeftPx,
                    dp(20) + insetTopPx,
                    dp(12) + insetRightPx,
                    Math.max(dp(16), Math.max(insetBottomPx, imeBottomPx) + dp(12))
            );
        }
        if (toastPill != null && toastPill.getLayoutParams() instanceof FrameLayout.LayoutParams) {
            FrameLayout.LayoutParams tpLp = (FrameLayout.LayoutParams) toastPill.getLayoutParams();
            int nextBottom = dp(92) + Math.max(insetBottomPx, imeBottomPx);
            if (tpLp.bottomMargin != nextBottom) {
                tpLp.bottomMargin = nextBottom;
                toastPill.setLayoutParams(tpLp);
            }
        }
    }

    int safeDp(int pixels) {
        float density = getResources().getDisplayMetrics().density;
        return density > 0f ? Math.round(pixels / density) : 0;
    }

    int getSafeBottomDp() {
        return safeDp(Math.max(0, insetBottomPx - imeBottomPx));
    }

    // One data callback for both bundled and live Box pages. Older builds use
    // native top padding and their existing notifyBridgeReady handshake.
    void notifyWebPageReady() {
        WebView target = webView;
        DiscoveredDevice device = activeDevice;
        boolean live = device != null && !(target instanceof OfflineBoxView);
        String profile = live ? KindleShellPalette.resolveProfileId(
                device.modelFamily, device.modelCode, device.model) : "";
        String pending = live ? pendingWebColorSync.get(device.deviceId) : null;
        int top = safeDp(insetTopPx), bottom = getSafeBottomDp();
        target.evaluateJavascript("window.onCompanionPageReady && window.onCompanionPageReady("
                + top + "," + bottom + "," + JSONObject.quote(profile) + ","
                + JSONObject.quote(pending == null ? "" : pending) + ")", result -> {
            if (device != activeDevice || target != webView || !webPageReady) return;
            boolean supported = "true".equals(result);
            if (supported) {
                lastWebTop = top;
                lastWebBottom = bottom;
                if (pending != null) pendingWebColorSync.remove(device.deviceId, pending);
            }
            onWebLayoutReady(target, supported);
        });
    }

    void onWebLayoutReady(WebView target, boolean boxPage) {
        if (target != webView || !webPageReady || webErrorOverlay.getVisibility() == View.VISIBLE) return;
        webInsetsInstalled = boxPage;
        boolean nativeBar = !boxPage && !webBridgeAcked && !(target instanceof OfflineBoxView);
        webNativeTopBar.setVisibility(nativeBar ? View.VISIBLE : View.GONE);
        applyContainerInsets();
        pushSafeAreaInsetToWeb();
        completeWebRevealIfPending();
    }

    void pushSafeAreaInsetToWeb() {
        if (webView == null || !webPageReady || !webInsetsInstalled) return;
        int top = safeDp(insetTopPx), bottom = getSafeBottomDp();
        if (top == lastWebTop && bottom == lastWebBottom) return;
        lastWebTop = top;
        lastWebBottom = bottom;
        webView.evaluateJavascript("window.onCompanionInsets && window.onCompanionInsets("
                + top + "," + bottom + ")", null);
    }

    void buildUi() {
        buildHubView();
        buildWebContainer();
        renderHubList();
    }

    void buildHubView() {
        hubView = new LinearLayout(this);
        hubView.setOrientation(LinearLayout.VERTICAL);
        hubView.setBackground(new AmbientGlowDrawable(getResources().getDisplayMetrics().density, isDarkTheme));
        hubView.setPadding(0, dp(14), 0, dp(16));
        final int side = dp(16);

        // Editorial Header
        LinearLayout topBar = new LinearLayout(this);
        topBar.setOrientation(LinearLayout.HORIZONTAL);
        topBar.setGravity(Gravity.CENTER_VERTICAL);
        topBar.setPadding(side + dp(2), dp(6), side + dp(2), dp(6));

        LinearLayout hubTitleArea = new LinearLayout(this);
        hubTitleArea.setOrientation(LinearLayout.HORIZONTAL);
        hubTitleArea.setBaselineAligned(false);
        hubTitleArea.setMinimumHeight(dp(56));
        hubTitleArea.setGravity(Gravity.CENTER_VERTICAL);
        hubTitleArea.setOnClickListener(v -> refreshHub());

        TextView title = new TextView(this);
        title.setText("LegadoBox");
        title.setIncludeFontPadding(false);
        title.setTextColor(cInk);
        title.setTextSize(TypedValue.COMPLEX_UNIT_SP, 26);
        title.setTypeface(Typeface.DEFAULT_BOLD);
        title.setLetterSpacing(-0.03f);
        title.setSingleLine(true);
        title.setEllipsize(TextUtils.TruncateAt.END);
        hubTitleArea.addView(title, ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT);

        hubStatusRow = new LinearLayout(this);
        hubStatusRow.setGravity(Gravity.CENTER_VERTICAL);
        hubStatusRow.setPaddingRelative(dp(8), 0, 0, 0);

        hubRadarDot = new RadarDotView(this);
        LinearLayout.LayoutParams rDotLp = new LinearLayout.LayoutParams(dp(18), dp(18));
        rDotLp.setMarginEnd(dp(6));
        hubStatusRow.addView(hubRadarDot, rDotLp);

        hubStatusText = new TextView(this);
        hubStatusText.setTextColor(cMuted);
        hubStatusText.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13);
        hubStatusText.setIncludeFontPadding(false);
        hubStatusText.setGravity(Gravity.CENTER_VERTICAL);
        hubStatusText.setMaxLines(2);
        hubStatusText.setAutoSizeTextTypeUniformWithConfiguration(10, 13, 1, TypedValue.COMPLEX_UNIT_SP);
        hubStatusText.setEllipsize(TextUtils.TruncateAt.END);
        // The status slot never changes the title or list position.
        hubStatusRow.addView(hubStatusText, new LinearLayout.LayoutParams(0, dp(48), 1f));
        hubTitleArea.addView(hubStatusRow, new LinearLayout.LayoutParams(
                0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
        topBar.addView(hubTitleArea, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        int ripple = isDarkTheme ? 0x26FFFFFF : 0x140F172A;
        LinearLayout topPillGroup = new LinearLayout(this);
        topPillGroup.setOrientation(LinearLayout.HORIZONTAL);
        topPillGroup.setGravity(Gravity.CENTER_VERTICAL);
        topPillGroup.setPadding(dp(1), 0, dp(1), 0);
        topPillGroup.setBackground(makeRoundedBg(cCard, isDarkTheme ? cBorder : 0x0F0F172A, dp(99)));
        topPillGroup.setElevation(isDarkTheme ? 0 : dp(1));

        FrameLayout remote = new FrameLayout(this);
        remote.setBackground(makeRippleRoundedBg(Color.TRANSPARENT, Color.TRANSPARENT, ripple, dp(99)));
        remote.setContentDescription("音量键翻页遥控");
        hubRemoteIcon = new RemoteIconView(this);
        hubRemoteIcon.setIconColor(cInk);
        remote.addView(hubRemoteIcon, new FrameLayout.LayoutParams(dp(19), dp(19), Gravity.CENTER));
        hubRemoteActiveDot = addHubDot(remote, 0xFF10B981);
        remote.setOnClickListener(v -> {
            userInteractedHub = true;
            openRemoteTurnPage();
        });
        topPillGroup.addView(remote, new LinearLayout.LayoutParams(dp(34), dp(34)));

        View topPillSep = new View(this);
        topPillSep.setBackgroundColor(isDarkTheme ? 0x22FFFFFF : 0x140F172A);
        topPillGroup.addView(topPillSep, new LinearLayout.LayoutParams(dp(1), dp(14)));

        hubOptions = new FrameLayout(this);
        hubOptions.setBackground(makeRippleRoundedBg(Color.TRANSPARENT, Color.TRANSPARENT, ripple, dp(99)));
        MenuIconView sliders = new MenuIconView(this);
        sliders.configure(MenuIconView.Kind.SLIDERS, cInk);
        hubOptions.addView(sliders, new FrameLayout.LayoutParams(dp(19), dp(19), Gravity.CENTER));
        hubOptions.setOnClickListener(v -> {
            userInteractedHub = true;
            showHubMenu(v);
        });
        hubUpdateDot = addHubDot(hubOptions, 0xFFEF4444);
        topPillGroup.addView(hubOptions, new LinearLayout.LayoutParams(dp(34), dp(34)));
        topBar.addView(topPillGroup, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, dp(36)));
        hubView.addView(topBar, new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));

        // Scrollable Gallery Body with Pull-To-Refresh
        ScrollView scroll = new ScrollView(this);
        scroll.setFillViewport(true);
        scroll.setOverScrollMode(View.OVER_SCROLL_NEVER);
        scroll.setVerticalScrollBarEnabled(false);
        scroll.setHorizontalScrollBarEnabled(false);
        scroll.setClipToPadding(false);
        scroll.setBackgroundColor(Color.TRANSPARENT);

        hubListContainer = new LinearLayout(this);
        hubListContainer.setOrientation(LinearLayout.VERTICAL);
        // Keep the gutters inside the scroll viewport so the card shadows can extend into them.
        hubListContainer.setPadding(side, dp(14), side, dp(12));
        hubListContainer.setClipToPadding(false);
        scroll.addView(hubListContainer, new ViewGroup.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));

        LinearLayout.LayoutParams scrollLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f);
        hubPull = new PullToRefreshLayout(this, cInk, cMuted, cOk, cBorder, isDarkTheme);
        hubPull.setContentView(scroll);
        hubPull.setRevealBackground(Color.TRANSPARENT, Color.TRANSPARENT);
        hubPull.setOnRefreshListener(() -> {
            if (scanning) {
                hubPull.finishRefreshing();
                return;
            }
            refreshHub();
        });
        hubView.addView(hubPull, scrollLp);

        // Thumb-friendly Bottom Action Dock
        LinearLayout bottomDock = pairDock = new LinearLayout(this);
        bottomDock.setOrientation(LinearLayout.VERTICAL);
        bottomDock.setPadding(side, dp(8), side, dp(2));

        LinearLayout qrCta = new LinearLayout(this);
        qrCta.setOrientation(LinearLayout.HORIZONTAL);
        qrCta.setGravity(Gravity.CENTER);
        qrCta.setElevation(dp(3));
        qrCta.setBackground(makeRippleRoundedBg(
                cPrimary, cPrimary, isDarkTheme ? 0x26111827 : 0x33FFFFFF, dp(99)));
        qrCta.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                userInteractedHub = true;
                openQrScannerWithPermission();
            }
        });

        QrIconView qrIc = new QrIconView(this);
        qrIc.setIconColor(cPrimaryText);
        LinearLayout.LayoutParams qIcLp = new LinearLayout.LayoutParams(dp(18), dp(18));
        qIcLp.setMarginEnd(dp(9));
        qrCta.addView(qrIc, qIcLp);

        TextView qrCtaLabel = new TextView(this);
        qrCtaLabel.setText("扫码直连 Kindle");
        qrCtaLabel.setTextColor(cPrimaryText);
        qrCtaLabel.setTextSize(TypedValue.COMPLEX_UNIT_SP, 15);
        qrCtaLabel.setTypeface(Typeface.DEFAULT_BOLD);
        qrCta.addView(qrCtaLabel);
        bottomDock.addView(qrCta, new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, dp(50)));

        LinearLayout dockLinks = new LinearLayout(this);
        dockLinks.setOrientation(LinearLayout.HORIZONTAL);
        dockLinks.setGravity(Gravity.CENTER);
        dockLinks.setPadding(dp(8), dp(10), dp(8), dp(2));

        TextView manualLink = new TextView(this);
        manualLink.setText("手动输入地址");
        manualLink.setTextColor(cMuted);
        manualLink.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
        manualLink.setPadding(dp(8), dp(4), dp(8), dp(4));
        manualLink.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                userInteractedHub = true;
                showManualIpDialog();
            }
        });
        dockLinks.addView(manualLink);

        TextView linkSep = new TextView(this);
        linkSep.setText("·");
        linkSep.setTextColor(cBorder);
        linkSep.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
        hubInstallSep = linkSep;
        dockLinks.addView(linkSep);

        TextView installLink = new TextView(this);
        installLink.setText("给新 Kindle 装工具箱 ›");
        installLink.setTextColor(cInk);
        installLink.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
        installLink.setTypeface(Typeface.DEFAULT_BOLD);
        installLink.setPadding(dp(8), dp(4), dp(8), dp(4));
        installLink.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                launchInstallWizard();
            }
        });
        hubInstallLink = installLink;
        dockLinks.addView(installLink);
        bottomDock.addView(dockLinks, new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));

        hubView.addView(bottomDock, new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));
    }

    View addHubDot(FrameLayout parent, int color) {
        View dot = new View(this);
        GradientDrawable badge = new GradientDrawable();
        badge.setShape(GradientDrawable.OVAL);
        badge.setColor(color);
        badge.setStroke(Math.max(1, dp(1)), cBg);
        dot.setBackground(badge);
        dot.setVisibility(View.GONE);
        FrameLayout.LayoutParams lp = new FrameLayout.LayoutParams(dp(8), dp(8), Gravity.TOP | Gravity.END);
        lp.topMargin = dp(5);
        lp.setMarginEnd(dp(4));
        parent.addView(dot, lp);
        return dot;
    }

    void refreshHub() {
        if (scanning) return;
        userInteractedHub = true;
        removedDeviceIds.clear();
        startDiscovery(true);
    }

    void switchHubLayout() {
        shelfLayoutMode = !shelfLayoutMode;
        store.setShelfLayoutMode(shelfLayoutMode);
        TransitionManager.endTransitions(hubListContainer);
        TransitionManager.beginDelayedTransition(hubListContainer, new Fade().setDuration(180L));
        renderHubList();
    }

    void buildWebContainer() {
        webContainer = new LinearLayout(this);
        webContainer.setOrientation(LinearLayout.VERTICAL);
        webContainer.setBackgroundColor(cBg);
        webContainer.setVisibility(View.GONE);

        // Slim 48dp Native Switcher Bar (hidden when Box web UI uses unified JS Bridge)
        LinearLayout topBar = new LinearLayout(this);
        webNativeTopBar = topBar;
        topBar.setVisibility(View.GONE);
        topBar.setOrientation(LinearLayout.HORIZONTAL);
        topBar.setGravity(Gravity.CENTER_VERTICAL);
        topBar.setPadding(dp(12), dp(6), dp(12), dp(6));
        topBar.setBackgroundColor(cBg);

        // Device Switcher Pill
        LinearLayout switcherPill = new LinearLayout(this);
        switcherPill.setOrientation(LinearLayout.HORIZONTAL);
        switcherPill.setGravity(Gravity.CENTER_VERTICAL);
        switcherPill.setPadding(dp(10), dp(6), dp(10), dp(6));
        switcherPill.setBackground(makeRoundedBg(cCard, cBorder, dp(12)));

        webStatusDot = new View(this);
        GradientDrawable dotBg = new GradientDrawable();
        dotBg.setShape(GradientDrawable.OVAL);
        dotBg.setColor(cOk);
        webStatusDot.setBackground(dotBg);
        LinearLayout.LayoutParams dotLp = new LinearLayout.LayoutParams(dp(8), dp(8));
        dotLp.setMarginEnd(dp(7));
        switcherPill.addView(webStatusDot, dotLp);

        webDevicePillText = new TextView(this);
        webDevicePillText.setText("Kindle ▾");
        webDevicePillText.setTextColor(cInk);
        webDevicePillText.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13);
        webDevicePillText.setTypeface(Typeface.DEFAULT_BOLD);
        webDevicePillText.setSingleLine(true);
        webDevicePillText.setEllipsize(TextUtils.TruncateAt.END);
        webDevicePillText.setMaxWidth(dp(180));
        switcherPill.addView(webDevicePillText);

        switcherPill.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                showHubView();
            }
        });
        topBar.addView(switcherPill);

        View flexSpace = new View(this);
        topBar.addView(flexSpace, new LinearLayout.LayoutParams(0, 1, 1f));

        Button refreshBtn = makePillButton("刷新", false);
        refreshBtn.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                if (webView != null) {
                    webErrorOverlay.setVisibility(View.GONE);
                    webView.reload();
                }
            }
        });
        topBar.addView(refreshBtn);

        View sp = new View(this);
        topBar.addView(sp, new LinearLayout.LayoutParams(dp(6), 1));

        Button scanBtn = makePillButton("扫码", false);
        scanBtn.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                openQrScannerWithPermission();
            }
        });
        topBar.addView(scanBtn);

        webContainer.addView(topBar, new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, dp(48)));

        webStage = new FrameLayout(this);
        prepareWebView(null);

        // Offline / Error Recovery Overlay
        webErrorOverlay = new LinearLayout(this);
        webErrorOverlay.setOrientation(LinearLayout.VERTICAL);
        webErrorOverlay.setGravity(Gravity.CENTER);
        webErrorOverlay.setBackground(new AmbientGlowDrawable(getResources().getDisplayMetrics().density, isDarkTheme));
        webErrorOverlay.setPadding(dp(28), dp(28), dp(28), dp(28));
        webErrorOverlay.setVisibility(View.GONE);

        webErrorMsg = new TextView(this);
        webErrorMsg.setText("与 Kindle 连接已断开");
        webErrorMsg.setSingleLine(true);
        webErrorMsg.setEllipsize(TextUtils.TruncateAt.END);
        webErrorMsg.setTextColor(cInk);
        webErrorMsg.setTextSize(TypedValue.COMPLEX_UNIT_SP, 15);
        webErrorMsg.setGravity(Gravity.CENTER);
        webErrorOverlay.addView(webErrorMsg);

        LinearLayout errBtns = new LinearLayout(this);
        errBtns.setOrientation(LinearLayout.HORIZONTAL);
        errBtns.setGravity(Gravity.CENTER);
        errBtns.setPadding(0, dp(16), 0, 0);

        Button retryBtn = makePillButton("重新搜索连接", true);
        retryBtn.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                webErrorOverlay.setVisibility(View.GONE);
                retryDeviceId = activeDevice == null ? null : activeDevice.deviceId;
                userInteractedHub = false;
                showHubView();
            }
        });
        errBtns.addView(retryBtn);

        View errSp = new View(this);
        errBtns.addView(errSp, new LinearLayout.LayoutParams(dp(10), 1));

        Button backHubBtn = makePillButton("设备列表", false);
        backHubBtn.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                showHubView();
            }
        });
        errBtns.addView(backHubBtn);
        webErrorOverlay.addView(errBtns);

        webStage.addView(webErrorOverlay, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));

        webContainer.addView(webStage, new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f));
    }

    // The offline WebView never inherits the live page's bridge, history or requests.
    void prepareWebView(BoundDevice offline) {
        if (webView != null) {
            if (offline == null && !(webView instanceof OfflineBoxView)) return;
            webStage.removeView(webView);
            webView.destroy();
        }
        if (offline == null) {
            webView = new WebView(this);
            configureWebView(webView);
        } else {
            final BoundDevice offlineTarget = offline;
            offlineBoundDevice = offline;
            LocalLibraryStore library = getLibraryStore();
            webView = new OfflineBoxView(
                    this, offline, this::showHubView,
                    () -> {
                        webPageReady = true;
                        notifyWebPageReady();
                    },
                    () -> library.buildOfflineLibraryJson(offlineTarget.deviceId),
                    null, () -> reconnectOfflineDevice(offlineTarget),
                    bookId -> library.ensureLocalCoverFile(offlineTarget.deviceId, bookId),
                    null);
        }
        webView.setFocusable(true);
        webView.setFocusableInTouchMode(true);
        webView.setBackgroundColor(isDarkTheme ? Color.parseColor("#0B0C0E") : Color.parseColor("#FFFFFF"));
        webView.setHorizontalScrollBarEnabled(false);
        webStage.addView(webView, 0, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));
    }

    void configureWebView(WebView wv) {
        WebSettings ws = wv.getSettings();
        ws.setJavaScriptEnabled(true);
        ws.setDomStorageEnabled(true);
        ws.setAllowFileAccess(true);
        ws.setMixedContentMode(WebSettings.MIXED_CONTENT_ALWAYS_ALLOW);
        ws.setUseWideViewPort(true);
        ws.setLoadWithOverviewMode(true);
        String defaultUa = ws.getUserAgentString();
        ws.setUserAgentString(defaultUa + " " + KindleBoxApi.USER_AGENT_TAG);

        CookieManager.getInstance().setAcceptCookie(true);
        CookieManager.getInstance().setAcceptThirdPartyCookies(wv, true);
        wv.addJavascriptInterface(new CompanionBridge(), "LegadoCompanion");

        wv.setWebChromeClient(new WebChromeClient() {
            @Override
            public boolean onConsoleMessage(android.webkit.ConsoleMessage cm) {
                if (cm != null && cm.message() != null && cm.message().startsWith("[LBConn]")) {
                    android.util.Log.i("LBWeb", cm.message());
                }
                return super.onConsoleMessage(cm);
            }

            @Override
            public boolean onShowFileChooser(
                    WebView view,
                    ValueCallback<Uri[]> filePathCallback,
                    FileChooserParams fileChooserParams
            ) {
                if (fileUploadCallback != null) {
                    fileUploadCallback.onReceiveValue(null);
                }
                fileUploadCallback = filePathCallback;
                Intent intent = new Intent(Intent.ACTION_GET_CONTENT);
                intent.addCategory(Intent.CATEGORY_OPENABLE);
                intent.setType("*/*");
                if (fileChooserParams != null && fileChooserParams.getMode() == FileChooserParams.MODE_OPEN_MULTIPLE) {
                    intent.putExtra(Intent.EXTRA_ALLOW_MULTIPLE, true);
                }
                try {
                    awaitingInternalActivityResult = true;
                    startActivityForResult(Intent.createChooser(intent, "选择文件"), REQ_FILE_CHOOSER);
                } catch (Exception e) {
                    awaitingInternalActivityResult = false;
                    fileUploadCallback = null;
                    toast("无法打开文件选择器");
                    return false;
                }
                return true;
            }
        });

        wv.setWebViewClient(new WebViewClient() {
            @Override
            public boolean shouldOverrideUrlLoading(WebView view, WebResourceRequest request) {
                Uri u = request.getUrl();
                if (u == null) return false;
                String host = u.getHost();
                if (activeDevice != null && host != null
                        && (host.equals(activeDevice.ip) || (!activeDevice.mdnsHost.isEmpty() && host.equalsIgnoreCase(activeDevice.mdnsHost)))) {
                    return false;
                }
                try {
                    startActivity(new Intent(Intent.ACTION_VIEW, u));
                } catch (Exception ignored) {
                }
                return true;
            }

            @Override
            public void onPageStarted(WebView view, String url, Bitmap favicon) {
                super.onPageStarted(view, url, favicon);
                if (view != webView) return;
                // A fragment-only return to #status keeps the same document and bridge.
                webBridgeAcked = false;
                webPageReady = false;
                webInsetsInstalled = false;
            }

            @Override
            public void onPageCommitVisible(WebView view, String url) {
                if (view != webView) return;
                super.onPageCommitVisible(view, url);
                completeWebRevealIfPending();
                if (webView != null && webView.getAlpha() < 1f) {
                    webView.animate().alpha(1f).setDuration(200L).start();
                }
            }

            @Override
            public void onPageFinished(WebView view, String url) {
                if (view != webView) return;
                super.onPageFinished(view, url);
                // WebView may report several finishes for one document.
                if (!webPageReady) {
                    webPageReady = true;
                    notifyWebPageReady();
                }
                if (activeDevice != null && url != null && !url.startsWith("about:blank")) {
                    if (!activeDeviceOnline) {
                        // Page just (re)loaded successfully: re-probe instead of pushing a stale offline state.
                        startActiveDeviceWatch(true);
                    }
                    lastWebPageFinishedAtMs = android.os.SystemClock.uptimeMillis();
                    android.util.Log.i("LBNative", "onPageFinished url=" + url + " nativeOnline=" + activeDeviceOnline);
                }
            }

            @Override
            public void onReceivedError(WebView view, WebResourceRequest request, WebResourceError error) {
                if (view == webView && request != null && request.isForMainFrame()) {
                    completeWebRevealIfPending();
                    if (webNativeTopBar != null) webNativeTopBar.setVisibility(View.VISIBLE);
                    webInsetsInstalled = false;
                    applyContainerInsets();
                    webErrorOverlay.setVisibility(View.VISIBLE);
                }
            }
        });

        wv.setDownloadListener(new DownloadListener() {
            @Override
            public void onDownloadStart(String url, String userAgent, String contentDisposition, String mimeType, long contentLength) {
                try {
                    if (url == null || url.trim().isEmpty()) {
                        toastErr("无效的下载链接");
                        return;
                    }
                    String trimmedUrl = url.trim();
                    final String fileName = WebDownloadHelper.extractFileName(trimmedUrl, contentDisposition, mimeType);
                    final String resolvedMime = WebDownloadHelper.normalizeMimeType(fileName, mimeType);
                    if (trimmedUrl.startsWith("blob:")) {
                        String js = "(function(){"
                                + "try{"
                                + "fetch(" + JSONObject.quote(trimmedUrl) + ")"
                                + ".then(function(r){if(!r.ok)throw new Error('HTTP '+r.status);return r.blob();})"
                                + ".then(function(b){"
                                + "var rd=new FileReader();"
                                + "rd.onloadend=function(){"
                                + "if(rd.result&&window.LegadoCompanion&&window.LegadoCompanion.saveDownloadedDataUrl){"
                                + "window.LegadoCompanion.saveDownloadedDataUrl(String(rd.result)," + JSONObject.quote(fileName) + ",b.type||" + JSONObject.quote(resolvedMime) + ");"
                                + "}else if(window.LegadoCompanion&&window.LegadoCompanion.onWebDownloadFailed){"
                                + "window.LegadoCompanion.onWebDownloadFailed('读取截图数据失败');"
                                + "}"
                                + "};"
                                + "rd.onerror=function(){"
                                + "if(window.LegadoCompanion&&window.LegadoCompanion.onWebDownloadFailed){"
                                + "window.LegadoCompanion.onWebDownloadFailed('读取文件数据失败');"
                                + "}"
                                + "};"
                                + "rd.readAsDataURL(b);"
                                + "})"
                                + ".catch(function(e){"
                                + "if(window.LegadoCompanion&&window.LegadoCompanion.onWebDownloadFailed){"
                                + "window.LegadoCompanion.onWebDownloadFailed((e&&e.message)?e.message:'导出失败');"
                                + "}"
                                + "});"
                                + "}catch(e){"
                                + "if(window.LegadoCompanion&&window.LegadoCompanion.onWebDownloadFailed){"
                                + "window.LegadoCompanion.onWebDownloadFailed((e&&e.message)?e.message:'导出失败');"
                                + "}"
                                + "}"
                                + "})();";
                        wv.evaluateJavascript(js, null);
                        return;
                    }
                    if (trimmedUrl.startsWith("data:")) {
                        saveDataUrlInBackground(trimmedUrl, fileName, resolvedMime);
                        return;
                    }
                    if (!trimmedUrl.startsWith("http://") && !trimmedUrl.startsWith("https://")) {
                        toastErr("暂不支持保存该类型链接");
                        return;
                    }
                    DownloadManager.Request req = new DownloadManager.Request(Uri.parse(trimmedUrl));
                    String cookies = CookieManager.getInstance().getCookie(trimmedUrl);
                    if (cookies != null) req.addRequestHeader("Cookie", cookies);
                    if (userAgent != null) req.addRequestHeader("User-Agent", userAgent);
                    req.setTitle(fileName);
                    req.setNotificationVisibility(DownloadManager.Request.VISIBILITY_VISIBLE_NOTIFY_COMPLETED);
                    req.setDestinationInExternalPublicDir(Environment.DIRECTORY_DOWNLOADS, fileName);
                    DownloadManager dm = (DownloadManager) getSystemService(Context.DOWNLOAD_SERVICE);
                    if (dm != null) {
                        dm.enqueue(req);
                        toast("开始下载：" + fileName);
                    }
                } catch (Exception e) {
                    toastErr("下载失败：" + e.getMessage());
                }
            }
        });
    }

    void updateHubHeaderState(int onlineCount, int offlineSavedCount) {
        HubLightState light = DeviceModels.resolveHubLightState(scanning, onlineCount, offlineSavedCount);
        if (hubRadarDot != null) {
            hubRadarDot.setState(light, isDarkTheme);
        }
        updateHubUpdateDotVisibility();
        updateHubRemoteActiveDotVisibility();
        if (hubPull != null) hubPull.setEnabled(!scanning);
        if (hubStatusText == null) return;
        boolean single = onlineCount + offlineSavedCount == 1;
        if (single && !scanning) {
            hubStatusRow.setVisibility(View.GONE);
            hubStatusText.setText(null);
            return;
        }
        hubStatusRow.setVisibility(View.VISIBLE);
        boolean compact = getResources().getConfiguration().screenWidthDp < 380;
        String summary;
        switch (light) {
            case SCANNING:
                summary = compact ? "查找中" : "正在查找设备…";
                break;
            case ALL_ONLINE:
                summary = onlineCount + (compact ? " 在线" : " 台设备在线");
                break;
            case PARTIAL_OFFLINE:
                summary = compact
                        ? onlineCount + " 在线\n" + offlineSavedCount + " 离线"
                        : onlineCount + " 台在线 · " + offlineSavedCount + " 台离线";
                break;
            case ALL_OFFLINE:
                summary = offlineSavedCount + (compact ? " 离线" : " 台设备离线");
                break;
            default:
                summary = "未发现设备";
        }
        hubStatusText.setMaxLines(summary.contains("\n") ? 2 : 1);
        hubStatusText.setText(summary);
    }

    void openRetryTarget(DiscoveredDevice dev) {
        if (retryDeviceId == null || !retryDeviceId.equals(dev.deviceId) || userInteractedHub
                || !canOpenFromHub() || connectingFromHub || (portalTransition != null && portalTransition.isAnimating())) return;
        retryDeviceId = null;
        connectToDiscovered(dev);
    }

    void startDiscovery(final boolean manual) {
        if (scanning || hubDisposed || isFinishing()) return;
        scanning = true;
        synchronized (onlineMap) { scanOverrides.clear(); }
        batteryFallbackTried.clear();
        scanStartedAtMs = System.currentTimeMillis();
        final long myScanStart = scanStartedAtMs;
        renderHubList();

        final List<BoundDevice> saved = store.list();
        final ScanMode mode = !manual ? ScanMode.AUTOMATIC
                : retryDeviceId == null ? ScanMode.REFRESH : ScanMode.RECONNECT;
        bgExecutor.submit(new Runnable() {
            @Override
            public void run() {
                Map<String, DiscoveredDevice> found = LanDiscoveryEngine.discoverAll(
                        MainActivity.this,
                        saved,
                        new LanDiscoveryEngine.DeviceFoundCallback() {
                            @Override
                            public void onDeviceFound(final DiscoveredDevice dev) {
                                if (hubDisposed || removedDeviceIds.contains(dev.deviceId)) {
                                    return;
                                }
                                if (lastRenameAtMs > myScanStart) {
                                    BoundDevice fresh = store.findById(dev.deviceId);
                                    if (fresh != null) {
                                        dev.deviceAlias = fresh.deviceAlias;
                                    }
                                }
                                synchronized (liveBatteryCache) {
                                    if (dev.batteryLevel >= 0) {
                                        liveBatteryCache.put(dev.deviceId, new int[]{dev.batteryLevel, dev.batteryCharging ? 1 : 0});
                                    } else {
                                        int[] cachedBat = liveBatteryCache.get(dev.deviceId);
                                        if (cachedBat != null) {
                                            dev.batteryLevel = cachedBat[0];
                                            dev.batteryCharging = cachedBat[1] == 1;
                                        }
                                    }
                                }
                                synchronized (onlineMap) {
                                    if (scanOverrides.contains(dev.deviceId)) return;
                                    onlineMap.put(dev.deviceId, dev);
                                }
                                if (store.findById(dev.deviceId) != null) {
                                    store.upsertDiscovered(dev, false);
                                } else {
                                    tryPendingPreseedAuth(dev);
                                }
                                runOnUiThread(() -> {
                                    renderHubList();
                                    openRetryTarget(dev);
                                });
                            }
                        }, mode
                );

                if (hubDisposed) return;
                Map<String, DiscoveredDevice> filtered = new LinkedHashMap<>();
                for (Map.Entry<String, DiscoveredDevice> entry : found.entrySet()) {
                    if (removedDeviceIds.contains(entry.getKey())) continue;
                    DiscoveredDevice item = entry.getValue();
                    if (lastRenameAtMs > myScanStart) {
                        BoundDevice fresh = store.findById(entry.getKey());
                        if (fresh != null) {
                            item.deviceAlias = fresh.deviceAlias;
                        }
                    }
                    filtered.put(entry.getKey(), item);
                }
                synchronized (liveBatteryCache) {
                    for (DiscoveredDevice item : filtered.values()) {
                        if (item.batteryLevel >= 0) {
                            liveBatteryCache.put(item.deviceId, new int[]{item.batteryLevel, item.batteryCharging ? 1 : 0});
                        } else {
                            int[] cachedBat = liveBatteryCache.get(item.deviceId);
                            if (cachedBat != null) {
                                item.batteryLevel = cachedBat[0];
                                item.batteryCharging = cachedBat[1] == 1;
                            }
                        }
                    }
                    liveBatteryCache.keySet().retainAll(filtered.keySet());
                }
                synchronized (onlineMap) {
                    for (String id : scanOverrides) {
                        DiscoveredDevice current = onlineMap.get(id);
                        if (current == null) filtered.remove(id);
                        else filtered.put(id, current);
                    }
                    onlineMap.clear();
                    onlineMap.putAll(filtered);
                }

                long elapsed = System.currentTimeMillis() - scanStartedAtMs;
                long delay = (elapsed < 650L) ? (650L - elapsed) : 0L;
                // Use the handler cleared by onDestroy, including the minimum scan delay.
                uiHandler.postDelayed(() -> {
                    finishHubDiscovery();
                    if (retryDeviceId != null && canOpenFromHub()
                            && (portalTransition == null || !portalTransition.isAnimating())) {
                        DiscoveredDevice target;
                        synchronized (onlineMap) { target = onlineMap.get(retryDeviceId); }
                        if (target != null) openRetryTarget(target);
                        else if (!userInteractedHub) toastWarn("未找到原设备，请核对 Kindle 当前地址");
                        retryDeviceId = null;
                    } else if (manual && filtered.isEmpty() && canOpenFromHub() && !connectingFromHub) {
                        toastWarn("未找到设备，可手动输入 Kindle 当前地址");
                    }
                }, delay);
            }
        });
    }

    void finishHubDiscovery() {
        if (hubDisposed || isFinishing()) return;
        scanning = false;
        if (hubPull != null) hubPull.finishRefreshing();
        if (shelfHome != null) shelfHome.discoveryComplete();
        renderHubList();
    }

    DiscoveredDevice shelfOnline(String id) {
        if (scanning) return null;
        synchronized (onlineMap) { return onlineMap.get(id); }
    }

    void addPairAction() {
        TextView add = new TextView(this);
        add.setText("＋ 添加设备");
        add.setTextSize(14);
        add.setTextColor(cMuted);
        add.setGravity(Gravity.CENTER);
        add.setOnClickListener(v -> {
            userInteractedHub = true;
            LinearLayout body = new LinearLayout(this);
            body.setOrientation(LinearLayout.VERTICAL);
            Button manual = makePillButton("手动输入地址", false);
            Button install = makePillButton("给新 Kindle 装工具箱", false);
            manual.setOnClickListener(b -> dismissModernModalSheet(this::showManualIpDialog));
            install.setOnClickListener(b -> dismissModernModalSheet(this::launchInstallWizard));
            body.addView(manual, new LinearLayout.LayoutParams(-1, dp(48)));
            LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(-1, dp(48));
            lp.topMargin = dp(10);
            body.addView(install, lp);
            showModernModalSheet("添加设备", "", body, "扫码直连 Kindle", false,
                    b -> dismissModernModalSheet(this::openQrScannerWithPermission),
                    "取消", b -> dismissModernModalSheet(null), null);
        });
        hubListContainer.addView(add, new LinearLayout.LayoutParams(-1, dp(48)));
    }


    boolean connectingFromHub;

    boolean canOpenFromHub() {
        return !hubDisposed && !isFinishing() && !appWentBackground && activeDevice == null
                && (shelfHome == null || !shelfHome.isReading());
    }

    void rememberConnection(DiscoveredDevice dev) {
        synchronized (onlineMap) {
            if (scanning) scanOverrides.add(dev.deviceId);
            onlineMap.put(dev.deviceId, dev);
        }
    }

    void reportConnectionFailure(DiscoveredDevice dev, AuthCheckResult auth) {
        if (auth.discardAddress) {
            synchronized (onlineMap) {
                DiscoveredDevice current = onlineMap.get(dev.deviceId);
                if (current == null || current.baseUrl().equals(dev.baseUrl())) {
                    if (scanning) scanOverrides.add(dev.deviceId);
                    onlineMap.remove(dev.deviceId);
                }
            }
        }
        renderHubList(WallpaperLoad.NONE);
        showToast(auth.failure, "warn", 4000L);
    }

    void enterHubDevice(DiscoveredDevice online, BoundDevice saved, TextView status) {
        if (connectingFromHub || (portalTransition != null && portalTransition.isAnimating())) return;
        if (online != null) {
            connectToDiscovered(online, status);
        } else if (saved != null) {
            if (!LanDiscoveryEngine.canProbeSavedAddress(saved)) {
                openDeviceInWebView(savedTarget(saved), "", saved);
                return;
            }
            // One anonymous check only. Never send a saved token to an unverified old IP.
            connectingFromHub = true;
            if (status != null) status.setText("连接中…");
            else toast("正在连接…");
            bgExecutor.execute(() -> {
                DiscoveredDevice confirmed = LanDiscoveryEngine.confirmSavedAddress(saved);
                runOnUiThread(() -> {
                    connectingFromHub = false;
                    if (status != null) status.setText("离线");
                    if (!canOpenFromHub() || removedDeviceIds.contains(saved.deviceId)) return;
                    DiscoveredDevice latest;
                    synchronized (onlineMap) { latest = onlineMap.get(saved.deviceId); }
                    DiscoveredDevice target = latest != null ? latest : confirmed;
                    if (target == null) {
                        openDeviceInWebView(savedTarget(saved), "", saved);
                    } else {
                        rememberConnection(target);
                        connectToDiscovered(target, status, saved);
                    }
                });
            });
        }
    }

    static DiscoveredDevice savedTarget(BoundDevice bound) {
        DiscoveredDevice fallback = new DiscoveredDevice();
        fallback.deviceId = bound.deviceId;
        fallback.deviceAlias = bound.deviceAlias;
        fallback.deviceName = bound.deviceName;
        fallback.model = bound.model;
        fallback.modelCode = bound.modelCode;
        fallback.modelFamily = bound.modelFamily;
        fallback.firmware = bound.firmware;
        fallback.serialTail = bound.serialTail;
        fallback.mdnsHost = bound.mdnsHost;
        fallback.ip = bound.lastIp;
        fallback.port = bound.port > 0 ? bound.port : 9527;
        fallback.version = bound.boxVersion;
        fallback.legadoVersion = bound.legadoVersion;
        fallback.requirePin = bound.requirePin;
        fallback.shelfCount = bound.shelfCount;
        fallback.todaySec = DeviceStore.effectiveTodaySec(bound.todaySec, bound.lastSeenUnix, System.currentTimeMillis());
        fallback.recentBookName = bound.recentBookName;
        return fallback;
    }

    void connectToDiscovered(final DiscoveredDevice dev) {
        connectToDiscovered(dev, null);
    }

    void connectToDiscovered(DiscoveredDevice dev, TextView connectionLabel) {
        connectToDiscovered(dev, connectionLabel, null);
    }

    void connectToDiscovered(final DiscoveredDevice dev, final TextView connectionLabel, BoundDevice offlineFallback) {
        if (connectingFromHub || !canOpenFromHub()) return;
        if (dev == null || dev.ip == null || dev.ip.trim().isEmpty()) {
            toast("未记录设备地址，请重新扫描或扫码");
            return;
        }
        connectingFromHub = true;
        final CharSequence idleLabel = connectionLabel == null ? null : connectionLabel.getText();
        if (connectionLabel != null) {
            connectionLabel.setText("连接中…");
        } else if (offlineFallback == null) {
            toast("正在连接…");
        }
        final BoundDevice bound = store.findById(dev.deviceId);
        final String savedToken = bound != null ? bound.clientToken : "";
        bgExecutor.submit(new Runnable() {
            @Override
            public void run() {
                AuthCheckResult auth = KindleBoxApi.checkUserConnection(
                        dev, savedToken, resolvePhoneDeviceName(), store.getOrCreateClientKey(), offlineFallback == null);
                String effectiveTok = savedToken;
                if (auth.reachable && auth.requirePin && !auth.authenticated) {
                    String claimedTok = tryPendingPreseedAuth(dev);
                    if (!claimedTok.isEmpty()) {
                        effectiveTok = claimedTok;
                        auth = new AuthCheckResult(true, auth.requirePin, true, true, auth.deviceId, auth.deviceName);
                    }
                }
                final AuthCheckResult finalAuth = auth;
                final String finalTok = effectiveTok;
                runOnUiThread(new Runnable() {
                    @Override
                    public void run() {
                        connectingFromHub = false;
                        if (connectionLabel != null && idleLabel != null) connectionLabel.setText(idleLabel);
                        if (!canOpenFromHub() || removedDeviceIds.contains(dev.deviceId)) return;
                        if (!finalAuth.reachable) {
                            reportConnectionFailure(dev, finalAuth);
                            if (offlineFallback != null) openDeviceInWebView(savedTarget(offlineFallback), "", offlineFallback);
                            return;
                        }
                        rememberConnection(dev);
                        if (!finalAuth.requirePin || finalAuth.authenticated) {
                            store.upsertDiscovered(dev, true);
                            openDeviceInWebView(dev, finalTok);
                            return;
                        }
                        if (!savedToken.isEmpty()) {
                            store.clearClientToken(dev.deviceId);
                        }
                        showPinVerifyDialog(dev, null);
                    }
                });
            }
        });
    }

    void openDeviceInWebView(DiscoveredDevice dev, String clientToken) {
        openDeviceInWebView(dev, clientToken, null);
    }

    void openDeviceInWebView(DiscoveredDevice dev, String clientToken, BoundDevice offline) {
        final boolean markOnline = offline == null;
        stopActiveDeviceWatch();
        prepareWebView(offline);
        activeDevice = dev;
        activeBaseUrl = dev.baseUrl();
        retryDeviceId = null;
        if (markOnline) {
            store.upsertDiscovered(dev, true);
            configureDeviceCookies(clientToken);
        }

        webDevicePillText.setText(dev.displayName() + " ▾");
        activeProbeGeneration++;
        activeDeviceOnline = markOnline;
        activeProbeFailStreak = markOnline ? 0 : 2;
        updateWebNativeStatusDot(markOnline);
        webPageReady = false;
        webInsetsInstalled = false;
        if (webNativeTopBar != null) webNativeTopBar.setVisibility(View.GONE);
        webErrorOverlay.setVisibility(View.GONE);

        int initBg = isDarkTheme ? Color.parseColor("#0B0C0E") : Color.parseColor("#FFFFFF");
        if (webView != null) webView.setBackgroundColor(initBg);
        applySystemBarStyle(isDarkTheme, initBg);
        applyContainerInsets();
        if (rootContainer != null && insetTopPx == 0 && insetBottomPx == 0) {
            rootContainer.requestApplyInsets();
        }

        boolean fromHub = homeHost != null && homeHost.getVisibility() == View.VISIBLE;
        if (fromHub && portalTransition != null && rootContainer != null) {
            pendingWebReveal = true;
            RectF anchorRect = new RectF();
            KindlePortalTransition.resolveAnchorScreenRect(
                    activeSilhouetteViews.get(dev.deviceId), rootContainer, anchorRect);
            lastPortalAnchorRect.set(anchorRect);
            lastPortalDeviceId = dev.deviceId != null ? dev.deviceId : "";
            int accentColor = resolveDeviceAccentColor(dev);
            Bitmap cachedWp = wallpaperCache != null ? wallpaperCache.peek(dev.deviceId) : null;
            if (webView != null) webView.setAlpha(1f);
            // The first offline page's Chromium render can stall RenderThread.
            // Start it under the last part of the veil, once the hub has faded.
            if (!offlinePageStarted && webView instanceof OfflineBoxView local) {
                portalTransition.startEnter(anchorRect, accentColor, isDarkTheme, cachedWp, () -> {
                    if (local != webView || dev != activeDevice) return;
                    offlinePageStarted = true;
                    local.open();
                });
                return;
            }
            portalTransition.startEnter(anchorRect, accentColor, isDarkTheme, cachedWp, null);
        } else {
            webContainer.setVisibility(View.VISIBLE);
            if (webView != null) webView.setAlpha(markOnline ? 0.35f : 1f);
        }

        if (webView instanceof OfflineBoxView local) {
            offlinePageStarted = true;
            local.open();
        } else {
            offlineBoundDevice = null;
            // Explicit device opens always start on status. A foreground resume
            // does not navigate and browser tab preferences stay independent.
            webView.loadUrl(activeBaseUrl + "/#status");
            startActiveDeviceWatch(false);
            triggerPendingReaderSync(dev, clientToken, false);
        }
    }

    void configureDeviceCookies(String clientToken) {
        final CookieManager cm = CookieManager.getInstance();
        cm.setAcceptCookie(true);
        cm.setAcceptThirdPartyCookies(webView, true);
        if (clientToken != null && !clientToken.trim().isEmpty()) {
            cm.setCookie(activeBaseUrl, "lb_trust=" + clientToken.trim() + "; Path=/; Max-Age=15552000; SameSite=Lax");
        }
        bgExecutor.execute(new Runnable() {
            @Override
            public void run() {
                try {
                    cm.flush();
                } catch (Throwable ignored) {
                }
            }
        });
    }

    void completeWebRevealIfPending() {
        if (!pendingWebReveal) return;
        pendingWebReveal = false;
        if (portalTransition != null) {
            portalTransition.notifyWebReady();
        }
        if (webContainer != null && (portalTransition == null || !portalTransition.isAnimating())) {
            webContainer.setVisibility(View.VISIBLE);
            webContainer.setAlpha(1f);
        }
    }

    void showHubView() {
        final DiscoveredDevice exitingDev = activeDevice;
        activeDevice = null;
        activeProbeGeneration++;
        stopActiveDeviceWatch();
        webPageReady = false;
        webInsetsInstalled = false;
        pendingWebReveal = false;
        applySystemBarStyle(isDarkTheme, cBg);
        applyContainerInsets();
        if (rootContainer != null && insetTopPx == 0 && insetBottomPx == 0) {
            rootContainer.requestApplyInsets();
        }

        if (webContainer != null && webContainer.getVisibility() == View.VISIBLE
                && portalTransition != null && hubView != null && rootContainer != null) {
            RectF targetRect = new RectF();
            String devId = exitingDev != null && exitingDev.deviceId != null ? exitingDev.deviceId : "";
            KindleSilhouetteView sil = !devId.isEmpty() ? activeSilhouetteViews.get(devId) : null;
            if (sil != null && sil.isAttachedToWindow() && sil.getWidth() > 0 && sil.getHeight() > 0) {
                KindlePortalTransition.resolveAnchorScreenRect(sil, rootContainer, targetRect);
            } else if (!devId.isEmpty() && devId.equals(lastPortalDeviceId)
                    && lastPortalAnchorRect.width() > 4f && lastPortalAnchorRect.height() > 4f) {
                targetRect.set(lastPortalAnchorRect);
            } else {
                KindlePortalTransition.resolveAnchorScreenRect(null, rootContainer, targetRect);
            }
            int accentColor = resolveDeviceAccentColor(exitingDev);
            Bitmap cachedWp = (!devId.isEmpty() && wallpaperCache != null) ? wallpaperCache.peek(devId) : null;
            portalTransition.startExit(targetRect, accentColor, isDarkTheme, cachedWp, new Runnable() {
                @Override
                public void run() {
                    if (activeDevice == null) {
                        renderHubList();
                        if (!scanning) {
                            startDiscovery(retryDeviceId != null);
                        }
                    }
                }
            });
        } else {
            renderHubList();
            if (!scanning) {
                startDiscovery(retryDeviceId != null);
            }
            if (webContainer != null && webContainer.getVisibility() == View.VISIBLE) {
                webContainer.setVisibility(View.GONE);
            }
            if (homeHost != null) {
                homeHost.setAlpha(1f);
                homeHost.setScaleX(1f);
                homeHost.setScaleY(1f);
                homeHost.setVisibility(View.VISIBLE);
            }
        }
    }

    void startActiveDeviceWatch(boolean immediate) {
        if (webView instanceof OfflineBoxView) return;
        if (activeDevice == null || isFinishing() || isDestroyed()) return;
        uiHandler.removeCallbacks(activeProbeTask);
        if (immediate) {
            uiHandler.post(activeProbeTask);
        } else {
            scheduleNextActiveProbe(ACTIVE_PROBE_INTERVAL_MS);
        }
    }

    void stopActiveDeviceWatch() {
        uiHandler.removeCallbacks(activeProbeTask);
    }

    void scheduleNextActiveProbe(long delayMs) {
        uiHandler.removeCallbacks(activeProbeTask);
        if (activeDevice != null && !appWentBackground && !isFinishing() && !isDestroyed()) {
            uiHandler.postDelayed(activeProbeTask, delayMs);
        }
    }

    void triggerActiveDeviceProbe() {
        if (webView instanceof OfflineBoxView) return;
        final DiscoveredDevice target = activeDevice;
        if (target == null || webContainer == null || webContainer.getVisibility() != View.VISIBLE
                || appWentBackground || isFinishing() || isDestroyed()) {
            return;
        }
        if (!activeProbeInFlight.compareAndSet(false, true)) {
            return;
        }
        final long gen = activeProbeGeneration;
        final long probeStartedAtMs = android.os.SystemClock.uptimeMillis();
        bgExecutor.execute(new Runnable() {
            @Override
            public void run() {
                boolean reachable = false;
                try {
                    reachable = KindleBoxApi.isDeviceReachable(
                            target.ip, target.port, target.deviceId, ACTIVE_PROBE_TIMEOUT_MS);
                } finally {
                    final boolean finalReachable = reachable;
                    runOnUiThread(new Runnable() {
                        @Override
                        public void run() {
                            activeProbeInFlight.set(false);
                            android.util.Log.i("LBNative", "probe reachable=" + finalReachable + " online=" + activeDeviceOnline
                                    + " streak=" + activeProbeFailStreak + " staleVsPage=" + (probeStartedAtMs < lastWebPageFinishedAtMs));
                            if (isFinishing() || isDestroyed() || gen != activeProbeGeneration || activeDevice == null) {
                                return;
                            }
                            if (finalReachable) {
                                boolean wasOffline = !activeDeviceOnline;
                                activeProbeFailStreak = 0;
                                activeDeviceOnline = true;
                                synchronized (onlineMap) {
                                    onlineMap.put(target.deviceId, target);
                                }
                                updateWebNativeStatusDot(true);
                                if (wasOffline) {
                                    if (webErrorOverlay != null && webErrorOverlay.getVisibility() == View.VISIBLE) {
                                        webErrorOverlay.setVisibility(View.GONE);
                                    }
                                    pushWebConnectionState(true);
                                    BoundDevice latest = store != null ? store.findById(target.deviceId) : null;
                                    String tok = latest != null && latest.clientToken != null ? latest.clientToken : "";
                                    triggerPendingReaderSync(target, tok, false);
                                }
                                scheduleNextActiveProbe(ACTIVE_PROBE_INTERVAL_MS);
                            } else {
                                if (probeStartedAtMs < lastWebPageFinishedAtMs) {
                                    // Probe began before the page (re)loaded fine; its failure is stale.
                                    scheduleNextActiveProbe(ACTIVE_PROBE_FAST_RETRY_MS);
                                    return;
                                }
                                activeProbeFailStreak++;
                                if (activeDeviceOnline && activeProbeFailStreak < 2) {
                                    scheduleNextActiveProbe(ACTIVE_PROBE_FAST_RETRY_MS);
                                    return;
                                }
                                boolean wasOnline = activeDeviceOnline;
                                activeDeviceOnline = false;
                                synchronized (onlineMap) {
                                    onlineMap.remove(target.deviceId);
                                }
                                updateWebNativeStatusDot(false);
                                if (wasOnline) {
                                    pushWebConnectionState(false);
                                }
                                scheduleNextActiveProbe(ACTIVE_PROBE_INTERVAL_MS);
                            }
                        }
                    });
                }
            }
        });
    }

    void updateWebNativeStatusDot(boolean online) {
        if (webStatusDot == null) return;
        GradientDrawable dotBg = new GradientDrawable();
        dotBg.setShape(GradientDrawable.OVAL);
        dotBg.setColor(online ? cOk : Color.parseColor("#EF4444"));
        webStatusDot.setBackground(dotBg);
    }

    void pushWebConnectionState(boolean online) {
        if (webView instanceof OfflineBoxView) return;
        android.util.Log.i("LBNative", "pushWebConnectionState online=" + online + " pageReady=" + webPageReady);
        if (webView == null || !webPageReady) return;
        webView.evaluateJavascript("window.onCompanionConnection && window.onCompanionConnection("
                + online + ")", null);
    }

    void registerNetworkCallback() {
        if (networkCallback != null) return;
        try {
            ConnectivityManager cm = (ConnectivityManager) getSystemService(Context.CONNECTIVITY_SERVICE);
            if (cm == null) return;
            ConnectivityManager.NetworkCallback cb = new ConnectivityManager.NetworkCallback() {
                @Override
                public void onAvailable(Network network) {
                    onSystemNetworkChanged();
                }

                @Override
                public void onLost(Network network) {
                    onSystemNetworkChanged();
                }
            };
            cm.registerDefaultNetworkCallback(cb);
            networkCallback = cb;
        } catch (Throwable ignored) {
        }
    }

    void unregisterNetworkCallback() {
        if (networkCallback == null) return;
        try {
            ConnectivityManager cm = (ConnectivityManager) getSystemService(Context.CONNECTIVITY_SERVICE);
            if (cm != null) {
                cm.unregisterNetworkCallback(networkCallback);
            }
        } catch (Throwable ignored) {
        } finally {
            networkCallback = null;
        }
    }

    void onSystemNetworkChanged() {
        uiHandler.post(new Runnable() {
            @Override
            public void run() {
                if (isFinishing() || isDestroyed() || appWentBackground) return;
                if (webContainer != null && webContainer.getVisibility() == View.VISIBLE && activeDevice != null) {
                    if (webView instanceof OfflineBoxView) return;
                    uiHandler.removeCallbacks(activeProbeTask);
                    uiHandler.postDelayed(activeProbeTask, 300L);
                } else if (homeHost != null && homeHost.getVisibility() == View.VISIBLE) {
                    uiHandler.removeCallbacks(netChangeHubRefreshTask);
                    uiHandler.postDelayed(netChangeHubRefreshTask, 500L);
                }
            }
        });
    }

    final class CompanionBridge {
        @JavascriptInterface
        public int getSafeBottomDp() {
            return MainActivity.this.getSafeBottomDp();
        }

        @JavascriptInterface
        public void notifyBridgeReady() {
            runOnUiThread(new Runnable() {
                @Override
                public void run() {
                    webBridgeAcked = true;
                    if (webNativeTopBar != null) {
                        webNativeTopBar.setVisibility(View.GONE);
                        applyContainerInsets();
                        pushSafeAreaInsetToWeb();
                    }
                }
            });
        }

        @JavascriptInterface
        public void openDeviceSwitcher() {
            runOnUiThread(new Runnable() {
                @Override
                public void run() {
                    showHubView();
                }
            });
        }

        @JavascriptInterface
        public void openQrScanner() {
            runOnUiThread(new Runnable() {
                @Override
                public void run() {
                    openQrScannerWithPermission();
                }
            });
        }

        @JavascriptInterface
        public void openHub() {
            runOnUiThread(new Runnable() {
                @Override
                public void run() {
                    showHubView();
                }
            });
        }

        @JavascriptInterface
        public void syncTheme(final String theme) {
            runOnUiThread(new Runnable() {
                @Override
                public void run() {
                    boolean dark = "dark".equalsIgnoreCase(theme);
                    int bg = dark ? Color.parseColor("#0B0C0E") : Color.parseColor("#FFFFFF");
                    if (webContainer != null && webContainer.getVisibility() == View.VISIBLE) {
                        applySystemBarStyle(dark, bg);
                    }
                    if (webView != null) {
                        webView.setBackgroundColor(bg);
                    }
                }
            });
        }

        @JavascriptInterface
        public void syncShellColor(final String colorId) {
            runOnUiThread(new Runnable() {
                @Override
                public void run() {
                    DiscoveredDevice cur = activeDevice;
                    if (cur != null && colorId != null && !colorId.trim().isEmpty()) {
                        String cid = colorId.trim();
                        if (cid.equals(resolveDeviceShellColorId(cur.deviceId))) return;
                        sessionShellColors.put(cur.deviceId, cid);
                        store.updateShellColor(cur.deviceId, cid);
                        if (portalTransition == null || !portalTransition.isAnimating()) renderHubList();
                    }
                }
            });
        }

        @JavascriptInterface
        public String getClientName() {
            return resolvePhoneDeviceName();
        }

        @JavascriptInterface
        public String getClientKey() {
            return store != null ? store.getOrCreateClientKey() : "";
        }

        @JavascriptInterface
        public void onClientTokenBound(final String token) {
            final String cleanTok = token != null ? token.trim() : "";
            if (cleanTok.isEmpty()) return;
            runOnUiThread(new Runnable() {
                @Override
                public void run() {
                    DiscoveredDevice cur = activeDevice;
                    if (cur != null && store != null) {
                        store.saveClientToken(cur.deviceId, cleanTok, cur);
                    }
                }
            });
        }

        @JavascriptInterface
        public void saveDownloadedDataUrl(final String dataUrl, final String fileName, final String mimeType) {
            saveDataUrlInBackground(dataUrl, fileName, mimeType);
        }

        @JavascriptInterface
        public void shareImageDataUrl(final String dataUrl, final String fileName, final String mimeType) {
            shareImageDataUrlInBackground(dataUrl, fileName, mimeType);
        }

        @JavascriptInterface
        public void onWebDownloadFailed(final String reason) {
            runOnUiThread(new Runnable() {
                @Override
                public void run() {
                    String msg = (reason != null && !reason.trim().isEmpty()) ? reason.trim() : "未知错误";
                    toastErr("保存失败：" + msg);
                }
            });
        }

        // Device pages (including older Kindle bundles) use bridge capability
        // checks. Only the isolated ShelfHost owns phone reading and caches.
        @JavascriptInterface
        public void syncLocalReaderNow() {
            final DiscoveredDevice cur = activeDevice;
            if (cur == null) return;
            final BoundDevice bound = store != null ? store.findById(cur.deviceId) : null;
            final String tok = bound != null && bound.clientToken != null ? bound.clientToken : "";
            triggerPendingReaderSync(cur, tok, true);
        }

    }

    BoundDevice offlineBoundDevice = null;



    void updateHubRemoteActiveDotVisibility() {
        if (hubRemoteIcon != null) {
            hubRemoteIcon.setIconColor(cInk);
        }
        if (hubRemoteActiveDot != null) {
            hubRemoteActiveDot.setVisibility(RemotePrefs.isBgActive(this) ? View.VISIBLE : View.GONE);
        }
    }

    void openRemoteTurnPage() {
        List<RemoteDeviceTarget> targets = new ArrayList<>();
        Set<String> seenIds = new HashSet<>();
        List<BoundDevice> saved = store.list();

        // 1. Add online discovered devices first
        for (DiscoveredDevice dev : onlineMap.values()) {
            if (dev == null || dev.deviceId == null || dev.deviceId.trim().isEmpty()) continue;
            seenIds.add(dev.deviceId);
            BoundDevice b = store.findById(dev.deviceId);
            RemoteDeviceTarget t = new RemoteDeviceTarget();
            t.deviceId = dev.deviceId;
            t.displayName = dev.displayName();
            t.model = dev.model;
            t.modelCode = dev.modelCode;
            t.modelFamily = dev.modelFamily;
            t.shellColorId = resolveDeviceShellColorId(dev.deviceId);
            t.ip = dev.ip;
            t.port = dev.port > 0 ? dev.port : 9527;
            t.clientToken = b != null ? b.clientToken : "";
            int bat = dev.batteryLevel;
            if (bat < 0) {
                int[] cached = liveBatteryCache.get(dev.deviceId);
                if (cached != null && cached.length >= 1) bat = cached[0];
            }
            t.batteryLevel = bat;
            t.recentBookName = dev.recentBookName != null ? dev.recentBookName : "";
            t.online = true;
            t.sleeping = false;
            targets.add(t);
        }

        // 2. Append offline saved devices so user can still inspect/switch
        for (BoundDevice b : saved) {
            if (b == null || b.deviceId == null || b.deviceId.trim().isEmpty()) continue;
            if (seenIds.contains(b.deviceId)) continue;
            RemoteDeviceTarget t = new RemoteDeviceTarget();
            t.deviceId = b.deviceId;
            t.displayName = b.displayName();
            t.model = b.model;
            t.modelCode = b.modelCode;
            t.modelFamily = b.modelFamily;
            t.shellColorId = resolveDeviceShellColorId(b.deviceId);
            t.ip = b.lastIp;
            t.port = b.port > 0 ? b.port : 9527;
            t.clientToken = b.clientToken != null ? b.clientToken : "";
            int[] cached = liveBatteryCache.get(b.deviceId);
            t.batteryLevel = (cached != null && cached.length >= 1) ? cached[0] : -1;
            t.recentBookName = b.recentBookName != null ? b.recentBookName : "";
            t.online = false;
            t.sleeping = false;
            targets.add(t);
        }

        RemotePrefs.saveDevices(this, targets);

        // Pick active device: keep current active if still online; else default/lastUsed online; else first online
        String curActiveId = RemotePrefs.getActiveDeviceId(this);
        boolean curStillOnline = false;
        for (RemoteDeviceTarget t : targets) {
            if (t.deviceId.equals(curActiveId) && t.online) {
                curStillOnline = true;
                break;
            }
        }
        if (!curStillOnline) {
            String preferredId = "";
            String defId = store.getDefaultDeviceId();
            if (!defId.isEmpty() && onlineMap.containsKey(defId)) {
                preferredId = defId;
            } else {
                String lastId = store.getLastUsedDeviceId();
                if (!lastId.isEmpty() && onlineMap.containsKey(lastId)) {
                    preferredId = lastId;
                } else if (!targets.isEmpty()) {
                    preferredId = targets.get(0).deviceId;
                }
            }
            if (!preferredId.isEmpty()) {
                RemotePrefs.setActiveDeviceId(this, preferredId);
            }
        }

        awaitingInternalActivityResult = true;
        Intent it = new Intent(this, RemoteTurnActivity.class);
        startActivity(it);
        overridePendingTransition(R.anim.remote_enter, R.anim.remote_parent_out);
    }

    int resolveDeviceAccentColor(DiscoveredDevice dev) {
        if (dev == null) return cOk;
        String profile = KindleShellPalette.resolveProfileId(dev.modelFamily, dev.modelCode, dev.model);
        ShellColor sc = KindleShellPalette.resolveColor(profile, resolveDeviceShellColorId(dev.deviceId));
        return sc != null ? sc.mid : cOk;
    }

    String resolveDeviceShellColorId(String deviceId) {
        if (deviceId == null || deviceId.isEmpty()) return "";
        String mem = sessionShellColors.get(deviceId);
        if (mem != null && !mem.isEmpty()) return mem;
        BoundDevice b = store.findById(deviceId);
        return b != null ? b.shellColorId : "";
    }





    Button makePillButton(String text, boolean primary) {
        Button b = new Button(this);
        b.setAllCaps(false);
        b.setText(text);
        b.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12);
        b.setTypeface(Typeface.DEFAULT_BOLD);
        b.setTextColor(primary ? cPrimaryText : cInk);
        b.setPadding(dp(12), 0, dp(12), 0);
        b.setMinimumHeight(0);
        b.setMinHeight(0);
        b.setMinimumWidth(0);
        b.setMinWidth(0);
        b.setStateListAnimator(null);
        b.setBackground(makeRoundedBg(primary ? cPrimary : cCard, primary ? cPrimary : cBorder, dp(12)));
        b.setLayoutParams(new LinearLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, dp(34)));
        return b;
    }

    RippleDrawable makeRippleRoundedBg(int fillColor, int strokeColor, int rippleColor, int radiusPx) {
        GradientDrawable shape = makeRoundedBg(fillColor, strokeColor, radiusPx);
        GradientDrawable mask = new GradientDrawable();
        mask.setColor(Color.WHITE);
        mask.setCornerRadius(radiusPx);
        return new RippleDrawable(ColorStateList.valueOf(rippleColor), shape, mask);
    }

    GradientDrawable makeRoundedBg(int fillColor, int strokeColor, int radiusPx) {
        GradientDrawable gd = new GradientDrawable();
        gd.setColor(fillColor);
        gd.setStroke(dp(1), strokeColor);
        gd.setCornerRadius(radiusPx);
        return gd;
    }

    int dp(int v) {
        return (int) TypedValue.applyDimension(TypedValue.COMPLEX_UNIT_DIP, v, getResources().getDisplayMetrics());
    }

    void copyFirmwareToClipboard(String fwText) {
        if (fwText == null || fwText.trim().isEmpty()) return;
        String pure = fwText.trim();
        ClipboardManager cm = (ClipboardManager) getSystemService(Context.CLIPBOARD_SERVICE);
        if (cm != null) {
            cm.setPrimaryClip(ClipData.newPlainText("firmware", pure));
            toastOk("已复制 " + pure);
        }
    }

    void toast(String msg) {
        showToast(msg, "", 0L);
    }

    void toastOk(String msg) {
        showToast(msg, "ok", 0L);
    }

    void toastWarn(String msg) {
        showToast(msg, "warn", 0L);
    }

    void toastErr(String msg) {
        showToast(msg, "err", 0L);
    }

    void showToast(final String msg, final String type, final long durationMs) {
        if (msg == null || msg.trim().isEmpty()) return;
        runOnUiThread(new Runnable() {
            @Override
            public void run() {
                if (toastHost == null || toastPill == null) return;
                if (toastHideTask != null) {
                    toastPill.removeCallbacks(toastHideTask);
                    toastHideTask = null;
                }
                toastPill.animate().cancel();

                boolean dark = activeBarDark;
                int bgColor;
                int fgColor;
                int strokeColor;
                if ("ok".equals(type)) {
                    bgColor = 0xDE16A34A;
                    fgColor = Color.WHITE;
                    strokeColor = 0x38FFFFFF;
                } else if ("warn".equals(type)) {
                    bgColor = 0xDED97706;
                    fgColor = Color.WHITE;
                    strokeColor = 0x38FFFFFF;
                } else if ("err".equals(type)) {
                    bgColor = dark ? 0xDEEF4444 : 0xDEDC2626;
                    fgColor = Color.WHITE;
                    strokeColor = 0x38FFFFFF;
                } else {
                    bgColor = dark ? 0xDEF3F4F6 : 0xD4111827;
                    fgColor = dark ? Color.parseColor("#0B0C0E") : Color.WHITE;
                    strokeColor = dark ? 0x8CFFFFFF : 0x29FFFFFF;
                }

                GradientDrawable gd = new GradientDrawable();
                gd.setColor(bgColor);
                gd.setStroke(dp(1), strokeColor);
                gd.setCornerRadius(dp(99));
                toastPill.setBackground(gd);
                toastPill.setTextColor(fgColor);
                toastPill.setText(msg.trim());
                toastPill.setVisibility(View.VISIBLE);
                toastHost.bringToFront();

                toastPill.setAlpha(0f);
                toastPill.setTranslationY(dp(12));
                toastPill.setScaleX(0.96f);
                toastPill.setScaleY(0.96f);
                toastPill.animate()
                        .alpha(1f)
                        .translationY(0f)
                        .scaleX(1f)
                        .scaleY(1f)
                        .setDuration(220L)
                        .setInterpolator(new DecelerateInterpolator(2.0f))
                        .start();

                long stayMs = durationMs > 0L
                        ? durationMs
                        : (("err".equals(type) || "warn".equals(type)) ? 3600L : 1900L);
                toastHideTask = new Runnable() {
                    @Override
                    public void run() {
                        if (toastPill == null) return;
                        toastPill.animate().cancel();
                        toastPill.animate()
                                .alpha(0f)
                                .translationY(dp(8))
                                .scaleX(0.96f)
                                .scaleY(0.96f)
                                .setDuration(200L)
                                .setInterpolator(new AccelerateInterpolator(1.5f))
                                .withEndAction(new Runnable() {
                                    @Override
                                    public void run() {
                                        if (toastPill != null) {
                                            toastPill.setVisibility(View.GONE);
                                        }
                                    }
                                })
                                .start();
                    }
                };
                toastPill.postDelayed(toastHideTask, stayMs);
            }
        });
    }

    String resolvePhoneDeviceName() {
        String globalName = "";
        try {
            String raw = Settings.Global.getString(getContentResolver(), Settings.Global.DEVICE_NAME);
            if (raw != null && !raw.trim().isEmpty()) {
                globalName = raw;
            } else {
                String bt = Settings.Secure.getString(getContentResolver(), "bluetooth_name");
                if (bt != null) {
                    globalName = bt;
                }
            }
        } catch (Throwable ignored) {
        }
        return DeviceModels.formatPhoneClientName(globalName, Build.BRAND, Build.MODEL);
    }

    void launchInstallWizard() {
        userInteractedHub = true;
        awaitingInternalActivityResult = true;
        startActivityForResult(new Intent(this, InstallWizardActivity.class), REQ_INSTALL_WIZARD);
    }

    String tryPendingPreseedAuth(DiscoveredDevice dev) {
        if (dev == null) return "";
        List<String> pending = store.getPendingPreseedTokens();
        if (pending.isEmpty()) return "";
        String phoneName = resolvePhoneDeviceName();
        String clientKey = store.getOrCreateClientKey();
        for (String tok : pending) {
            AuthCheckResult auth = KindleBoxApi.checkAuth(dev, tok, phoneName, clientKey);
            if (auth.reachable && (!auth.requirePin || auth.authenticated)) {
                store.saveClientToken(dev.deviceId, tok, dev);
                store.removePendingPreseedToken(tok);
                return tok;
            }
        }
        return "";
    }

    enum WallpaperLoad { REFRESH, IF_MISSING, NONE }

    // Package-private delegates to split controllers
    void renderHubList() { hubListController.renderHubList(); }
    void renderHubList(WallpaperLoad wallpaperLoad) { hubListController.renderHubList(wallpaperLoad); }
    void renderBookshelfGrid(final List<HubDeviceEntry> orderedEntries, final String defaultId, final int savedCount, WallpaperLoad wallpaperLoad) { hubListController.renderBookshelfGrid(orderedEntries, defaultId, savedCount, wallpaperLoad); }
    void openKindle3DInspect(final String devId, final DiscoveredDevice dev, final BoundDevice bound, final View sourceAnchor) { hubListController.openKindle3DInspect(devId, dev, bound, sourceAnchor); }
    void registerSilhouetteView(String devId, KindleSilhouetteView sil) { hubListController.registerSilhouetteView(devId, sil); }
    void dismissShelfSpotlightImmediate() { hubListController.dismissShelfSpotlightImmediate(); }
    void applyModalBackdropBlur(boolean active) { hubListController.applyModalBackdropBlur(active); }
    void applySpotlightBackdropBlur(float progress) { hubListController.applySpotlightBackdropBlur(progress); }
    Bitmap captureBlurredHubFallback() { return hubListController.captureBlurredHubFallback(); }
    void dismissShelfSpotlight(final Runnable afterAction) { hubListController.dismissShelfSpotlight(afterAction); }
    void applyHubStaggerIfNew(View card, String key, int idx) { hubListController.applyHubStaggerIfNew(card, key, idx); }
    FrameLayout makeBorderlessMoreButton(int iconSizeDp, int iconColor, int rippleColor, View.OnClickListener onClick) { return hubListController.makeBorderlessMoreButton(iconSizeDp, iconColor, rippleColor, onClick); }
    void populateHubCardSlot(final FrameLayout slot, final HubDeviceEntry entry, final boolean expanded, final WallpaperLoad load) { hubListController.populateHubCardSlot(slot, entry, expanded, load); }
    void expandHubDeviceCard(String targetDeviceId) { hubListController.expandHubDeviceCard(targetDeviceId); }
    View makeHeroDeviceCardContent(final FrameLayout slot, final String devId, final DiscoveredDevice dev, final BoundDevice bound, boolean isDefault, TextView status, WallpaperLoad load) { return hubListController.makeHeroDeviceCardContent(slot, devId, dev, bound, isDefault, status, load); }
    LinearLayout makeBatteryIndicator(int level, boolean charging, float iconWdp, float iconHdp, float textSp, boolean boldText) { return hubListController.makeBatteryIndicator(level, charging, iconWdp, iconHdp, textSp, boldText); }
    View makeSecondaryDeviceCardContent(final FrameLayout slot, final String devId, final DiscoveredDevice dev, final BoundDevice bound, boolean isDefault, TextView status, WallpaperLoad load) { return hubListController.makeSecondaryDeviceCardContent(slot, devId, dev, bound, isDefault, status, load); }
    void fetchWallpaperPreviewAsync(final DiscoveredDevice dev, final BoundDevice bound) { hubListController.fetchWallpaperPreviewAsync(dev, bound); }
    synchronized LocalLibraryStore getLibraryStore() { return readerSyncController.getLibraryStore(); }
    ReaderSyncManager getReaderSyncManager() { return readerSyncController.getReaderSyncManager(); }
    void launchLocalReader(String deviceId, String bookId, DiscoveredDevice onlineDev, String token, int cover) { readerSyncController.launchLocalReader(deviceId, bookId, onlineDev, token, cover); }
    void reconnectOfflineDevice(final BoundDevice target) { readerSyncController.reconnectOfflineDevice(target); }
    void switchOfflineToLive(final String targetId, final DiscoveredDevice found) { readerSyncController.switchOfflineToLive(targetId, found); }
    void notifyOfflineReconnectFailed() { readerSyncController.notifyOfflineReconnectFailed(); }
    void refreshDeviceReadingTime(String id, String day, long seconds) { readerSyncController.refreshDeviceReadingTime(id, day, seconds); }
    void syncReaderBookAfterExit(final String device,final DiscoveredDevice dev, final String token, final String bookId) { readerSyncController.syncReaderBookAfterExit(device, dev, token, bookId); }
    void triggerPendingReaderSync(final DiscoveredDevice dev, final String token, final boolean interactive) { readerSyncController.triggerPendingReaderSync(dev, token, interactive); }
    void showSyncConflictDialog(final DiscoveredDevice dev, final String token, final ReaderModels.SyncConflict c) { readerSyncController.showSyncConflictDialog(dev, token, c); }
    static String formatConflictMeta(String title, String fallback, int bookPct, int chapterPct) { return MainReaderSyncController.formatConflictMeta(title, fallback, bookPct, chapterPct); }
    View buildConflictOptionCard(String heading, String tag, String detail, String quote, boolean accent, Runnable onClick) { return readerSyncController.buildConflictOptionCard(heading, tag, detail, quote, accent, onClick); }
    void saveDataUrlInBackground(final String dataUrl, final String rawFileName, final String rawMimeType) { shareController.saveDataUrlInBackground(dataUrl, rawFileName, rawMimeType); }
    void shareImageDataUrlInBackground(final String dataUrl, final String rawFileName, final String rawMimeType) { shareController.shareImageDataUrlInBackground(dataUrl, rawFileName, rawMimeType); }
    boolean saveBytesToDeviceStorage(byte[] bytes, String fileName, String mimeType) throws Exception { return shareController.saveBytesToDeviceStorage(bytes, fileName, mimeType); }
    void handleIncomingShareIntent(Intent intent) { shareController.handleIncomingShareIntent(intent); }
    void showSharePushDialog(final List<SharedFileItem> items) { shareController.showSharePushDialog(items); }
    void executeShareUpload(final DiscoveredDevice dev, final ShareAction action, final List<SharedFileItem> items) { shareController.executeShareUpload(dev, action, items); }
    void executeShareUpload(final DiscoveredDevice dev, final ShareAction action, final List<SharedFileItem> items, final boolean openAfter) { shareController.executeShareUpload(dev, action, items, openAfter); }
    SharedFileItem resolveSharedFile(Uri uri, String fallbackMime) { return shareController.resolveSharedFile(uri, fallbackMime); }
    void cleanupBatchTempZip() { updateController.cleanupBatchTempZip(); }
    void initAppSelfUpdateAutoCheck() { updateController.initAppSelfUpdateAutoCheck(); }
    void checkAppUpdate(String installed) { updateController.checkAppUpdate(installed); }
    void finishAppCheck(AppUpdateCheckResult result) { updateController.finishAppCheck(result); }
    void updateHubUpdateDotVisibility() { updateController.updateHubUpdateDotVisibility(); }
    void launchApkInstaller(File apkFile) { updateController.launchApkInstaller(apkFile); }
    void launchApkInstaller(File apkFile, boolean justDownloaded) { updateController.launchApkInstaller(apkFile, justDownloaded); }
    void showReleaseHistory(String product, List<AppReleaseHistory.Entry> entries, String installed, AppUpdateCheckResult check) { updateController.showReleaseHistory(product, entries, installed, check); }
    TextView updateText(String text, float size, int color, boolean bold) { return updateController.updateText(text, size, color, bold); }
    TextView updateLogLink(int color, int ripple) { return updateController.updateLogLink(color, ripple); }
    void showBatchUpdateDialog() { updateController.showBatchUpdateDialog(); }
    View makeUpdateChecklistRow(String name, String verText, boolean showCheckbox, boolean checked, boolean enabled, String badgeText, int badgeColor, int badgeBgColor, String subErrorText, int errColor, int rowBg, int borderCol, int inkColor, int mutedColor, int priBg, int priFg, View.OnClickListener onClick) { return updateController.makeUpdateChecklistRow(name, verText, showCheckbox, checked, enabled, badgeText, badgeColor, badgeBgColor, subErrorText, errColor, rowBg, borderCol, inkColor, mutedColor, priBg, priFg, onClick); }
    void confirmBatchLocalZip(final Uri fileUri, final boolean isBox) { updateController.confirmBatchLocalZip(fileUri, isBox); }
    void launchBatchZipPicker(int reqCode, String chooserTitle) { updateController.launchBatchZipPicker(reqCode, chooserTitle); }
    List<DiscoveredDevice> collectOrderedOnlineDevices() { return updateController.collectOrderedOnlineDevices(); }
    void executeInlineOnlineBoxBatch(final int sessionId, final List<DiscoveredDevice> targets, final SelfUpdateCheckResult preChecked, final boolean[] batchRunning, final Map<String, InlineUpdateRowState> inlineStates, final List<DiscoveredDevice> failedTargetsOut, final Runnable refreshUi) { updateController.executeInlineOnlineBoxBatch(sessionId, targets, preChecked, batchRunning, inlineStates, failedTargetsOut, refreshUi); }
    void executeInlineOnlineLegadoBatch(final int sessionId, final List<DiscoveredDevice> targets, final SelfUpdateCheckResult preChecked, final boolean[] batchRunning, final Map<String, InlineUpdateRowState> inlineStates, final List<DiscoveredDevice> failedTargetsOut, final Runnable refreshUi) { updateController.executeInlineOnlineLegadoBatch(sessionId, targets, preChecked, batchRunning, inlineStates, failedTargetsOut, refreshUi); }
    void runBatchLocalUpdate(final Uri fileUri, final boolean isBox, final List<DiscoveredDevice> targets) { updateController.runBatchLocalUpdate(fileUri, isBox, targets); }
    void executeLocalZipBatch(final File tmpZip, final String fileName, final boolean isBox, final List<DiscoveredDevice> targets, final List<MainUpdateCenterController.BatchRowUi> rowUis, final TextView doneBtn, final TextView retryBtn) { updateController.executeLocalZipBatch(tmpZip, fileName, isBox, targets, rowUis, doneBtn, retryBtn); }
    DiscoveredDevice waitBoxRestart(DiscoveredDevice dev, String expectedVersion) { return updateController.waitBoxRestart(dev, expectedVersion); }
    View[] openBatchProgressDialog(String title, String subtitle, List<DiscoveredDevice> targets, List<MainUpdateCenterController.BatchRowUi> outRowUis) { return updateController.openBatchProgressDialog(title, subtitle, targets, outRowUis); }
    TextView findSecondaryDialogButton() { return updateController.findSecondaryDialogButton(); }
    void setBatchRowProgress(final MainUpdateCenterController.BatchRowUi ui, final int pct, final String pctText, final String stageText, final boolean isError, final boolean isOk) { updateController.setBatchRowProgress(ui, pct, pctText, stageText, isError, isOk); }
    void finishBatchProgressDialog(final TextView doneBtn, final TextView retryBtn, final int okCount, final int skippedCount, final int failedCount, final String summaryMsg, final Runnable retryAction) { updateController.finishBatchProgressDialog(doneBtn, retryBtn, okCount, skippedCount, failedCount, summaryMsg, retryAction); }
    static String buildBatchSummary(String prefix, int updated, int latest, int skipped, int failed) { return MainUpdateCenterController.buildBatchSummary(prefix, updated, latest, skipped, failed); }
    void showHubMenu(View anchor) { deviceActionsController.showHubMenu(anchor); }
    void beginPopover() { deviceActionsController.beginPopover(); }
    void showDevicePopoverMenu(final View anchorView, final DiscoveredDevice onlineDev, final BoundDevice bound) { deviceActionsController.showDevicePopoverMenu(anchorView, onlineDev, bound); }
    void presentPopover(View anchorView) { deviceActionsController.presentPopover(anchorView); }
    void dismissPopoverMenu(final Runnable afterAction) { deviceActionsController.dismissPopoverMenu(afterAction); }
    View makePopoverActionRow(MenuIconView.Kind iconKind, String title, int titleColor, int rippleColor, View.OnClickListener onClick) { return deviceActionsController.makePopoverActionRow(iconKind, title, titleColor, rippleColor, onClick); }
    LinearLayout makePopoverActionRow(View icon, String title, int titleColor, int rippleColor, View.OnClickListener onClick) { return deviceActionsController.makePopoverActionRow(icon, title, titleColor, rippleColor, onClick); }
    void showShellColorDialog(final DiscoveredDevice onlineDev, final BoundDevice bound) { deviceActionsController.showShellColorDialog(onlineDev, bound); }
    void showRenameDeviceSheet(final DiscoveredDevice onlineDev, final BoundDevice bound) { deviceActionsController.showRenameDeviceSheet(onlineDev, bound); }
    void applyDeviceRename(final DiscoveredDevice onlineDev, final BoundDevice bound, final String nextAlias) { deviceActionsController.applyDeviceRename(onlineDev, bound, nextAlias); }
    void triggerRemoteDeviceLock(final DiscoveredDevice dev) { deviceActionsController.triggerRemoteDeviceLock(dev); }
    void confirmShutdownDevice(final DiscoveredDevice dev) { deviceActionsController.confirmShutdownDevice(dev); }
    void executeRemoteShutdown(final DiscoveredDevice dev) { deviceActionsController.executeRemoteShutdown(dev); }
    TextView makeSheetChipButton(String text, int bgColor, int borderColor, int textColor, int rippleColor, int radiusPx) { return deviceActionsController.makeSheetChipButton(text, bgColor, borderColor, textColor, rippleColor, radiusPx); }
    void openQrScannerWithPermission() { deviceActionsController.openQrScannerWithPermission(); }
    void launchQrScanner() { deviceActionsController.launchQrScanner(); }
    void handleScannedQr(String rawQr) { deviceActionsController.handleScannedQr(rawQr); }
    void showPinVerifyDialog(final DiscoveredDevice dev, final Runnable onBound) { deviceActionsController.showPinVerifyDialog(dev, onBound); }
    void showManualIpDialog() { deviceActionsController.showManualIpDialog(); }
    void confirmRemoveSavedDevice(final BoundDevice b) { deviceActionsController.confirmRemoveSavedDevice(b); }
    void showKeyboardForInput(final EditText target) { deviceActionsController.showKeyboardForInput(target); }
    EditText makeModernSheetInput(String hint, int inputType, int maxLen, boolean dark) { return deviceActionsController.makeModernSheetInput(hint, inputType, maxLen, dark); }
    void showModernModalSheet(String title, String subtitle, View bodyView, String primaryLabel, boolean primaryDanger, View.OnClickListener primaryClick, String secondaryLabel, View.OnClickListener secondaryClick, final EditText focusInput) { deviceActionsController.showModernModalSheet(title, subtitle, bodyView, primaryLabel, primaryDanger, primaryClick, secondaryLabel, secondaryClick, focusInput); }
    void showModernModalSheet(String title, String subtitle, View bodyView, String primaryLabel, boolean primaryDanger, View.OnClickListener primaryClick, String secondaryLabel, View.OnClickListener secondaryClick, final EditText focusInput, boolean cancelable) { deviceActionsController.showModernModalSheet(title, subtitle, bodyView, primaryLabel, primaryDanger, primaryClick, secondaryLabel, secondaryClick, focusInput, cancelable); }
    void dismissModernModalSheet(final Runnable afterAction) { deviceActionsController.dismissModernModalSheet(afterAction); }

    /** Lightweight zero-bitmap ambient three-glow background matching web --bg-ambient. */
    private static final class AmbientGlowDrawable extends Drawable {
        private final int baseColor;
        private final float density;
        private final Paint paint = new Paint(Paint.ANTI_ALIAS_FLAG);
        private final Shader[] shaders = new Shader[3];
        private final float[] cxFrac = { 0.88f, 0.10f, 0.80f };
        private final float[] cyFrac = { 0.08f, 0.24f, 0.82f };
        private final float[] rxDp = { 280f, 250f, 310f };
        private final float[] ryDp = { 210f, 210f, 260f };

        AmbientGlowDrawable(float density, boolean dark) {
            this.density = density > 0f ? density : 1f;
            int[] colors;
            if (dark) {
                this.baseColor = 0xFF0B0C0E;
                colors = new int[]{
                        Color.argb(36, 99, 102, 241),
                        Color.argb(28, 20, 184, 166),
                        Color.argb(20, 245, 158, 11)
                };
            } else {
                this.baseColor = 0xFFF3F4F7;
                colors = new int[]{
                        Color.argb(36, 99, 102, 241),
                        Color.argb(33, 20, 184, 166),
                        Color.argb(28, 245, 158, 11)
                };
            }
            for (int i = 0; i < colors.length; i++) {
                int c = colors[i];
                shaders[i] = new RadialGradient(
                        0f, 0f, 1f,
                        new int[]{ c, c & 0x00FFFFFF },
                        new float[]{ 0f, 0.72f },
                        Shader.TileMode.CLAMP);
            }
        }

        @Override
        public void draw(Canvas canvas) {
            Rect b = getBounds();
            if (b.isEmpty()) return;
            paint.setShader(null);
            paint.setColor(baseColor);
            canvas.drawRect(b, paint);
            for (int i = 0; i < shaders.length; i++) {
                float cx = b.left + b.width() * cxFrac[i];
                float cy = b.top + b.height() * cyFrac[i];
                float rx = rxDp[i] * density;
                float ry = ryDp[i] * density;
                paint.setShader(shaders[i]);
                canvas.save();
                canvas.translate(cx, cy);
                canvas.scale(rx, ry);
                canvas.drawCircle(0f, 0f, 1f, paint);
                canvas.restore();
            }
            paint.setShader(null);
        }

        @Override
        public void setAlpha(int alpha) {
            paint.setAlpha(alpha);
        }

        @Override
        public void setColorFilter(ColorFilter colorFilter) {
            paint.setColorFilter(colorFilter);
        }

        @Override
        @SuppressWarnings("deprecation")
        public int getOpacity() {
            return PixelFormat.OPAQUE;
        }
    }
}
