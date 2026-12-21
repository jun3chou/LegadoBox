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
import android.graphics.Insets;
import android.graphics.RectF;
import android.graphics.RenderEffect;
import android.graphics.Shader;
import android.graphics.Typeface;
import android.graphics.drawable.ColorDrawable;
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
import android.text.method.LinkMovementMethod;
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
import cn.legadobox.companion.ui.KindleShowcaseViews.ScanIconView;
import cn.legadobox.companion.ui.KindleShowcaseViews.UpdateIconView;
import cn.legadobox.companion.ui.MarkdownRenderer;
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
import org.json.JSONObject;
import java.util.concurrent.atomic.AtomicBoolean;

public class MainActivity extends Activity {
    private static final int REQ_SCAN_QR = 1001;
    private static final int REQ_FILE_CHOOSER = 1002;
    private static final int REQ_CAMERA_PERM = 1003;
    private static final int REQ_QUICK_BOOK_PICKER = 1004;
    private static final int REQ_BATCH_BOX_ZIP = 1005;
    private static final int REQ_BATCH_LEGADO_ZIP = 1006;
    private static final int REQ_INSTALL_WIZARD = 1007;
    private static final int REQ_UNKNOWN_APP_SOURCES = 1008;
    private static final int REQ_LOCAL_READER = 1009;

    private DeviceStore store;
    private LocalLibraryStore libraryStore;
    private WallpaperPreviewCache wallpaperCache;
    private final Set<String> autoPrecachedKeys = Collections.synchronizedSet(new HashSet<String>());
    private final ExecutorService bgExecutor = Executors.newCachedThreadPool();

    private final Map<String, DiscoveredDevice> onlineMap = new LinkedHashMap<>();
    private final Map<String, KindleSilhouetteView> activeSilhouetteViews = new HashMap<>();
    private final Set<String> wallpaperFetching = new HashSet<>();
    private final Set<String> firmwareFallbackTried = Collections.synchronizedSet(new HashSet<String>());
    private final Set<String> batteryFallbackTried = Collections.synchronizedSet(new HashSet<String>());
    private final Map<String, int[]> liveBatteryCache = new HashMap<>();
    private final Set<String> removedDeviceIds = new HashSet<>();
    private final Map<String, String> sessionShellColors = new HashMap<>();
    private final Map<String, String> pendingWebColorSync = new HashMap<>();
    private boolean autoStopRunningLegado = false;
    private List<DiscoveredDevice> pendingLocalUpdateTargets = null;
    private File activeBatchTempZip = null;
    private volatile long lastRenameAtMs = 0L;
    private DiscoveredDevice activeDevice = null;
    private DiscoveredDevice quickBookTarget = null;
    private String activeBaseUrl = "";
    private volatile boolean scanning = false;
    private boolean userInteractedHub = false;
    private boolean appWentBackground = false;
    private boolean awaitingInternalActivityResult = false;

    private static final long ACTIVE_PROBE_INTERVAL_MS = 10000L;
    private static final long ACTIVE_PROBE_FAST_RETRY_MS = 700L;
    private static final int ACTIVE_PROBE_TIMEOUT_MS = 1800;
    private final Handler uiHandler = new Handler(Looper.getMainLooper());
    private final LocalLibraryStore.TimeListener timeListener = (id, day, seconds) ->
            uiHandler.post(() -> refreshDeviceReadingTime(id, day, seconds));
    private final AtomicBoolean activeProbeInFlight = new AtomicBoolean(false);
    private final AtomicBoolean offlineReconnectInFlight = new AtomicBoolean(false);
    private boolean activeDeviceOnline = true;
    private long lastWebPageFinishedAtMs = 0L;
    private int activeProbeFailStreak = 0;
    private long activeProbeGeneration = 0L;
    private ConnectivityManager.NetworkCallback networkCallback = null;
    private final Runnable activeProbeTask = new Runnable() {
        @Override
        public void run() {
            triggerActiveDeviceProbe();
        }
    };
    private final Runnable netChangeHubRefreshTask = new Runnable() {
        @Override
        public void run() {
            if (!isFinishing() && !isDestroyed() && !appWentBackground
                    && homeHost != null && homeHost.getVisibility() == View.VISIBLE && !scanning) {
                startDiscovery(false);
            }
        }
    };

    private ValueCallback<Uri[]> fileUploadCallback;

    // Theme colors
    private boolean isDarkTheme = false;
    private boolean activeBarDark = false;
    private int activeBarBgColor;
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

    // Root views
    private FrameLayout rootContainer;
    private LinearLayout hubView;
    private LinearLayout pairDock;
    private FrameLayout homeHost;
    private ShelfHomeView shelfHome;
    private String shelfReaderDevice;
    private TextView hubStatusText;
    private RadarDotView hubRadarDot;
    private FrameLayout hubLayoutBtnWrap;
    private LayoutModeIconView hubLayoutIcon;
    private FrameLayout hubRemoteBtnWrap;
    private RemoteIconView hubRemoteIcon;
    private View hubRemoteActiveDot;
    private FrameLayout hubBatchUpdateBtnWrap;
    private UpdateIconView hubBatchUpdateIcon;
    private View hubUpdateDot;
    private volatile AppUpdateCheckResult cachedAppUpdate;
    private File pendingApkInstallFile = null;
    private final AtomicBoolean appUpdateCheckInFlight = new AtomicBoolean(false);
    private final AtomicBoolean appApkDownloadInFlight = new AtomicBoolean(false);
    private FrameLayout hubScanBtnWrap;
    private ScanIconView hubScanIcon;
    private LinearLayout hubListContainer;
    private TextView hubInstallSep;
    private TextView hubInstallLink;
    private long scanStartedAtMs = 0L;
    private boolean shelfLayoutMode = false;
    private final Set<String> animatedHubIds = new HashSet<>();
    private String expandedHubDeviceId = "";
    private String renderedExpandedDeviceId = "";
    private final Map<String, FrameLayout> hubCardSlots = new LinkedHashMap<>();
    private final Map<String, HubDeviceEntry> renderedHubEntries = new LinkedHashMap<>();

    private static final class HubDeviceEntry {
        final String deviceId;
        final DiscoveredDevice onlineDev;
        final BoundDevice bound;

        HubDeviceEntry(String deviceId, DiscoveredDevice onlineDev, BoundDevice bound) {
            this.deviceId = deviceId;
            this.onlineDev = onlineDev;
            this.bound = bound;
        }
    }

    private LinearLayout webContainer;
    private FrameLayout webStage;
    private LinearLayout webNativeTopBar;
    private View webStatusDot;
    private TextView webDevicePillText;
    private WebView webView;
    private LinearLayout webErrorOverlay;
    private TextView webErrorMsg;

    private int insetLeftPx = 0;
    private int insetTopPx = 0;
    private int insetRightPx = 0;
    private int insetBottomPx = 0;
    private int imeBottomPx = 0;
    private boolean webBridgeAcked = false;
    private boolean webPageReady = false;
    private boolean webInsetsInstalled;
    private String webInsetsCss;
    private boolean pendingWebReveal = false;
    private KindlePortalTransition portalTransition;
    private final RectF lastPortalAnchorRect = new RectF();
    private String lastPortalDeviceId = "";

    private FrameLayout modalOverlay;
    private View modalScrim;
    private LinearLayout modalSheet;
    private boolean modalOpen = false;
    private boolean modalCancelable = true;
    private int updateSheetSessionSeq = 0;

    private static final class InlineUpdateRowState {
        String badgeText = "";
        String detailText = "";
        boolean inProgress = false;
        boolean done = false;
        boolean failed = false;
    }
    private FrameLayout popoverOverlay;
    private LinearLayout popoverCard;
    private boolean popoverOpen = false;
    private ImageView spotlightBlurView = null;
    private Bitmap spotlightBlurBmp = null;
    private float lastSpotlightBlurPx = -1f;
    private View spotlightScrim;
    private FrameLayout spotlightOverlay;
    private Kindle3DInspectView spotlight3DView;
    private boolean spotlightOpen = false;
    private String spotlightDeviceId = "";
    private String spotlightHiddenDeviceId = "";
    private View spotlightSourceView = null;
    private FrameLayout toastHost;
    private TextView toastPill;
    private Runnable toastHideTask;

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
                    syncReaderBookAfterExit(shelfOnline(device), bound.clientToken, book);
                }
            } else if (webView instanceof OfflineBoxView && offlineBoundDevice != null) {
                String freshLib = getLibraryStore().buildOfflineLibraryJson(offlineBoundDevice.deviceId);
                webView.evaluateJavascript("window.__refreshOfflineLibrary && window.__refreshOfflineLibrary(" + freshLib + ");", null);
            } else if (webView != null) {
                webView.evaluateJavascript("window.onLocalReaderStateChanged && window.onLocalReaderStateChanged();", null);
                final String returnedBookId = data != null ? data.getStringExtra(ReaderActivity.EXTRA_RESULT_BOOK_ID) : null;
                final boolean skipExitSync = data != null && data.getBooleanExtra(ReaderActivity.EXTRA_SKIP_EXIT_SYNC, false);
                if (!skipExitSync && activeDevice != null && returnedBookId != null && !returnedBookId.trim().isEmpty()) {
                    final BoundDevice bound = store != null ? store.findById(activeDevice.deviceId) : null;
                    final String tok = bound != null && bound.clientToken != null ? bound.clientToken : "";
                    syncReaderBookAfterExit(activeDevice, tok, returnedBookId.trim());
                }
            }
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
        }
        activeBarDark = isDarkTheme;
        activeBarBgColor = cBg;
    }

    private void applySystemBarStyle() {
        applySystemBarStyle(activeBarDark, activeBarBgColor);
    }

    @SuppressWarnings("deprecation")
    private void applySystemBarStyle(boolean dark, int barBgColor) {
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

    private View createRootContainer() {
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
        }, (device, book) -> {
            BoundDevice bound = store.findById(device);
            if (bound == null || shelfReaderDevice != null) return;
            shelfReaderDevice = device;
            DiscoveredDevice live = shelfOnline(device);
            launchLocalReader(device, book, live, live == null ? "" : bound.clientToken);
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

    private void applyContainerInsets() {
        if (hubView != null) {
            hubView.setPadding(
                    dp(16) + insetLeftPx,
                    dp(14) + insetTopPx,
                    dp(16) + insetRightPx,
                    dp(84) + Math.max(insetBottomPx, imeBottomPx)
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
                    dp(24) + insetLeftPx,
                    dp(20) + insetTopPx,
                    dp(24) + insetRightPx,
                    dp(20) + Math.max(insetBottomPx, imeBottomPx)
            );
        }
        if (toastPill != null && toastPill.getLayoutParams() instanceof FrameLayout.LayoutParams) {
            FrameLayout.LayoutParams tpLp = (FrameLayout.LayoutParams) toastPill.getLayoutParams();
            int nextBottom = dp(86) + Math.max(insetBottomPx, imeBottomPx);
            if (tpLp.bottomMargin != nextBottom) {
                tpLp.bottomMargin = nextBottom;
                toastPill.setLayoutParams(tpLp);
            }
        }
    }

    private int safeDp(int pixels) {
        float density = getResources().getDisplayMetrics().density;
        return density > 0f ? Math.round(pixels / density) : 0;
    }

    private int getSafeBottomDp() {
        return safeDp(Math.max(0, insetBottomPx - imeBottomPx));
    }

    // The connected Kindle may still serve an older page. Install the same
    // layout in both WebViews and retain native padding for non-Box pages.
    private void installWebInsets() {
        WebView target = webView;
        if (webInsetsCss == null) {
            try (java.util.Scanner css = new java.util.Scanner(getAssets().open("box-insets.css"), "UTF-8")) {
                webInsetsCss = css.useDelimiter("\\A").next();
            } catch (java.io.IOException e) {
                pushSafeAreaInsetToWeb();
                completeWebRevealIfPending();
                return;
            }
        }
        target.evaluateJavascript("(()=>{if(!document.querySelector('.shell .topbar'))return false;"
                + "if(!document.getElementById('box-android-insets')){"
                + "const el=document.createElement('style');el.id='box-android-insets';"
                + "el.textContent=" + JSONObject.quote(webInsetsCss) + ";document.head.appendChild(el);}"
                + webInsetProperties(true) + "return true})()", result -> {
            if (target != webView || !webPageReady) return;
            webInsetsInstalled = "true".equals(result);
            applyContainerInsets();
            pushSafeAreaInsetToWeb();
            completeWebRevealIfPending();
        });
    }

    private String webInsetProperties(boolean fullHeight) {
        int top = fullHeight ? safeDp(insetTopPx) : 0;
        return "document.documentElement.style.setProperty('--companion-safe-top','" + top + "px');"
                + "document.documentElement.style.setProperty('--companion-safe-bottom','" + getSafeBottomDp() + "px');";
    }

    private void pushSafeAreaInsetToWeb() {
        if (webView != null && webPageReady) {
            webView.evaluateJavascript(webInsetProperties(webInsetsInstalled
                    && webNativeTopBar.getVisibility() != View.VISIBLE), null);
        }
    }

    private void buildUi() {
        buildHubView();
        buildWebContainer();
        renderHubList();
    }

    private void buildHubView() {
        hubView = new LinearLayout(this);
        hubView.setOrientation(LinearLayout.VERTICAL);
        hubView.setBackgroundColor(cBg);
        hubView.setPadding(dp(18), dp(14), dp(18), dp(16));

        // Editorial Header
        LinearLayout topBar = new LinearLayout(this);
        topBar.setOrientation(LinearLayout.HORIZONTAL);
        topBar.setGravity(Gravity.CENTER_VERTICAL);
        topBar.setPadding(dp(2), dp(6), dp(2), dp(6));

        LinearLayout titleCol = new LinearLayout(this);
        titleCol.setOrientation(LinearLayout.VERTICAL);

        TextView title = new TextView(this);
        title.setText("LegadoBox");
        title.setTextColor(cInk);
        title.setTextSize(TypedValue.COMPLEX_UNIT_SP, 26);
        title.setTypeface(Typeface.DEFAULT_BOLD);
        title.setLetterSpacing(-0.03f);
        titleCol.addView(title);

        LinearLayout statusRow = new LinearLayout(this);
        statusRow.setOrientation(LinearLayout.HORIZONTAL);
        statusRow.setGravity(Gravity.CENTER_VERTICAL);
        statusRow.setPadding(0, dp(4), 0, 0);

        hubRadarDot = new RadarDotView(this);
        LinearLayout.LayoutParams rDotLp = new LinearLayout.LayoutParams(dp(18), dp(18));
        rDotLp.setMarginEnd(dp(6));
        statusRow.addView(hubRadarDot, rDotLp);

        hubStatusText = new TextView(this);
        hubStatusText.setTextColor(cMuted);
        hubStatusText.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13);
        hubStatusText.setSingleLine(true);
        hubStatusText.setEllipsize(TextUtils.TruncateAt.END);
        hubStatusText.setText("正在寻找同 Wi-Fi / 热点下的 Kindle…");
        statusRow.addView(hubStatusText);
        titleCol.addView(statusRow);

        topBar.addView(titleCol, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        hubLayoutBtnWrap = new FrameLayout(this);
        hubLayoutBtnWrap.setBackground(makeRippleRoundedBg(cCard, cBorder, isDarkTheme ? 0x26FFFFFF : 0x140F172A, dp(19)));
        hubLayoutBtnWrap.setElevation(dp(1));
        hubLayoutBtnWrap.setVisibility(View.GONE);
        hubLayoutIcon = new LayoutModeIconView(this);
        hubLayoutIcon.setMode(shelfLayoutMode, cInk);
        hubLayoutBtnWrap.addView(hubLayoutIcon, new FrameLayout.LayoutParams(dp(19), dp(19), Gravity.CENTER));
        hubLayoutBtnWrap.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                userInteractedHub = true;
                if (spotlightOpen) {
                    dismissShelfSpotlightImmediate();
                }
                shelfLayoutMode = !shelfLayoutMode;
                store.setShelfLayoutMode(shelfLayoutMode);
                if (hubListContainer != null) {
                    TransitionManager.endTransitions(hubListContainer);
                    Fade fade = new Fade();
                    fade.setDuration(180L);
                    TransitionManager.beginDelayedTransition(hubListContainer, fade);
                }
                renderHubList();
            }
        });
        LinearLayout.LayoutParams lmLp = new LinearLayout.LayoutParams(dp(38), dp(38));
        lmLp.setMarginEnd(dp(6));
        topBar.addView(hubLayoutBtnWrap, lmLp);

        hubRemoteBtnWrap = new FrameLayout(this);
        hubRemoteBtnWrap.setBackground(makeRippleRoundedBg(cCard, cBorder, isDarkTheme ? 0x26FFFFFF : 0x140F172A, dp(19)));
        hubRemoteBtnWrap.setElevation(dp(1));
        hubRemoteBtnWrap.setContentDescription("音量键翻页遥控");
        hubRemoteIcon = new RemoteIconView(this);
        hubRemoteIcon.setIconColor(cInk);
        hubRemoteBtnWrap.addView(hubRemoteIcon, new FrameLayout.LayoutParams(dp(19), dp(19), Gravity.CENTER));
        hubRemoteActiveDot = new View(this);
        GradientDrawable rDotBg = new GradientDrawable();
        rDotBg.setShape(GradientDrawable.OVAL);
        rDotBg.setColor(Color.parseColor("#10B981"));
        rDotBg.setStroke(Math.max(1, dp(1)), cCard);
        hubRemoteActiveDot.setBackground(rDotBg);
        hubRemoteActiveDot.setVisibility(RemotePrefs.isBgActive(this) ? View.VISIBLE : View.GONE);
        FrameLayout.LayoutParams rdLp = new FrameLayout.LayoutParams(dp(8), dp(8), Gravity.TOP | Gravity.END);
        rdLp.topMargin = dp(5);
        rdLp.rightMargin = dp(5);
        hubRemoteBtnWrap.addView(hubRemoteActiveDot, rdLp);
        hubRemoteBtnWrap.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                userInteractedHub = true;
                openRemoteTurnPage();
            }
        });
        LinearLayout.LayoutParams rmLp = new LinearLayout.LayoutParams(dp(38), dp(38));
        rmLp.setMarginEnd(dp(6));
        topBar.addView(hubRemoteBtnWrap, rmLp);

        hubBatchUpdateBtnWrap = new FrameLayout(this);
        hubBatchUpdateBtnWrap.setBackground(makeRippleRoundedBg(cCard, cBorder, isDarkTheme ? 0x26FFFFFF : 0x140F172A, dp(19)));
        hubBatchUpdateBtnWrap.setElevation(dp(1));
        hubBatchUpdateBtnWrap.setVisibility(View.VISIBLE);
        hubBatchUpdateIcon = new UpdateIconView(this);
        hubBatchUpdateIcon.setIconColor(cInk);
        hubBatchUpdateBtnWrap.addView(hubBatchUpdateIcon, new FrameLayout.LayoutParams(dp(19), dp(19), Gravity.CENTER));
        hubUpdateDot = new View(this);
        GradientDrawable dotBg = new GradientDrawable();
        dotBg.setShape(GradientDrawable.OVAL);
        dotBg.setColor(Color.parseColor("#EF4444"));
        dotBg.setStroke(Math.max(1, dp(1)), cCard);
        hubUpdateDot.setBackground(dotBg);
        hubUpdateDot.setVisibility(View.GONE);
        FrameLayout.LayoutParams udLp = new FrameLayout.LayoutParams(dp(8), dp(8), Gravity.TOP | Gravity.END);
        udLp.topMargin = dp(5);
        udLp.rightMargin = dp(5);
        hubBatchUpdateBtnWrap.addView(hubUpdateDot, udLp);
        hubBatchUpdateBtnWrap.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                userInteractedHub = true;
                showBatchUpdateDialog();
            }
        });
        LinearLayout.LayoutParams buLp = new LinearLayout.LayoutParams(dp(38), dp(38));
        buLp.setMarginEnd(dp(6));
        topBar.addView(hubBatchUpdateBtnWrap, buLp);

        hubScanBtnWrap = new FrameLayout(this);
        hubScanBtnWrap.setBackground(makeRippleRoundedBg(cCard, cBorder, isDarkTheme ? 0x26FFFFFF : 0x140F172A, dp(19)));
        hubScanBtnWrap.setElevation(dp(1));
        hubScanIcon = new ScanIconView(this);
        hubScanIcon.setIconColor(cInk);
        hubScanBtnWrap.addView(hubScanIcon, new FrameLayout.LayoutParams(dp(19), dp(19), Gravity.CENTER));
        hubScanBtnWrap.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                userInteractedHub = true;
                removedDeviceIds.clear();
                startDiscovery(false);
            }
        });
        topBar.addView(hubScanBtnWrap, new LinearLayout.LayoutParams(dp(38), dp(38)));
        hubView.addView(topBar, new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));

        // Scrollable Gallery Body with Pull-To-Refresh
        ScrollView scroll = new ScrollView(this);
        scroll.setFillViewport(false);
        scroll.setOverScrollMode(View.OVER_SCROLL_NEVER);
        scroll.setVerticalScrollBarEnabled(false);
        scroll.setClipToPadding(false);
        scroll.setBackgroundColor(cBg);

        hubListContainer = new LinearLayout(this);
        hubListContainer.setOrientation(LinearLayout.VERTICAL);
        hubListContainer.setPadding(0, dp(14), 0, dp(12));
        scroll.addView(hubListContainer, new ViewGroup.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));

        LinearLayout.LayoutParams scrollLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f);
        hubView.addView(scroll, scrollLp);

        // Thumb-friendly Bottom Action Dock
        LinearLayout bottomDock = pairDock = new LinearLayout(this);
        bottomDock.setOrientation(LinearLayout.VERTICAL);
        bottomDock.setPadding(0, dp(8), 0, dp(2));

        LinearLayout qrCta = new LinearLayout(this);
        qrCta.setOrientation(LinearLayout.HORIZONTAL);
        qrCta.setGravity(Gravity.CENTER);
        qrCta.setElevation(dp(3));
        qrCta.setBackground(makeRippleRoundedBg(
                cPrimary, cPrimary, isDarkTheme ? 0x26111827 : 0x33FFFFFF, dp(16)));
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

    private void buildWebContainer() {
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
        webErrorOverlay.setBackgroundColor(cBg);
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
                showHubView();
                startDiscovery(true);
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
    private void prepareWebView(BoundDevice offline) {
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
            webView = new OfflineBoxView(
                    this,
                    offline,
                    this::showHubView,
                    () -> {
                        webPageReady = true;
                        installWebInsets();
                    },
                    getLibraryStore().buildOfflineLibraryJson(offline.deviceId),
                    bookId -> launchLocalReader(offlineTarget.deviceId, bookId, null, ""),
                    () -> reconnectOfflineDevice(offlineTarget),
                    bookId -> getLibraryStore().ensureLocalCoverFile(offlineTarget.deviceId, bookId),
                    new OfflineBoxView.CacheActionHandler() {
                        @Override
                        public void deleteBook(String bookId) {
                            bgExecutor.submit(() -> {
                                boolean ok = getLibraryStore().deleteCachedBook(offlineTarget.deviceId, bookId);
                                final String freshLib = getLibraryStore().buildOfflineLibraryJson(offlineTarget.deviceId);
                                runOnUiThread(() -> {
                                    if (ok) toastOk("已清理本地缓存");
                                    else toastErr("清理缓存失败");
                                    if (webView instanceof OfflineBoxView) {
                                        webView.evaluateJavascript("window.__refreshOfflineLibrary && window.__refreshOfflineLibrary(" + freshLib + ");", null);
                                    }
                                });
                            });
                        }

                        @Override
                        public void deleteFont(String fontName) {
                            bgExecutor.submit(() -> {
                                boolean ok = getLibraryStore().deleteCachedFont(fontName);
                                final String freshLib = getLibraryStore().buildOfflineLibraryJson(offlineTarget.deviceId);
                                runOnUiThread(() -> {
                                    if (ok) toastOk("已清理离线字体");
                                    else toastErr("清理字体失败");
                                    if (webView instanceof OfflineBoxView) {
                                        webView.evaluateJavascript("window.__refreshOfflineLibrary && window.__refreshOfflineLibrary(" + freshLib + ");", null);
                                    }
                                });
                            });
                        }
                    }
            );
        }
        webView.setFocusable(true);
        webView.setFocusableInTouchMode(true);
        webView.setBackgroundColor(isDarkTheme ? Color.parseColor("#0B0C0E") : Color.parseColor("#FFFFFF"));
        webStage.addView(webView, 0, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));
    }

    private void configureWebView(WebView wv) {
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
                webPageReady = true;
                installWebInsets();
                if (activeDevice != null && url != null && !url.startsWith("about:blank")) {
                    String pendingColor = pendingWebColorSync.remove(activeDevice.deviceId);
                    if (pendingColor != null && !pendingColor.isEmpty()) {
                        pushShellColorToWebView(activeDevice, pendingColor);
                    } else {
                        syncShellColorFromWebView(activeDevice);
                    }
                    if (!activeDeviceOnline) {
                        // Page just (re)loaded successfully: re-probe instead of pushing a stale offline state.
                        startActiveDeviceWatch(true);
                    }
                    lastWebPageFinishedAtMs = android.os.SystemClock.uptimeMillis();
                    android.util.Log.i("LBNative", "onPageFinished url=" + url + " nativeOnline=" + activeDeviceOnline);
                }
                if (url != null && !url.startsWith("about:blank")) {
                    view.postDelayed(new Runnable() {
                        @Override
                        public void run() {
                            if (view == webView && activeDevice != null && !webBridgeAcked
                                    && webErrorOverlay != null
                                    && webErrorOverlay.getVisibility() != View.VISIBLE
                                    && webNativeTopBar != null) {
                                webNativeTopBar.setVisibility(View.VISIBLE);
                                applyContainerInsets();
                                pushSafeAreaInsetToWeb();
                            }
                        }
                    }, 350L);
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

    private void updateHubHeaderState() {
        int onlineCount;
        int offlineSavedCount = 0;
        List<BoundDevice> saved = store.list();
        synchronized (onlineMap) {
            onlineCount = onlineMap.size();
            for (BoundDevice b : saved) {
                if (!onlineMap.containsKey(b.deviceId)) {
                    offlineSavedCount++;
                }
            }
        }
        HubLightState light = DeviceModels.resolveHubLightState(scanning, onlineCount, offlineSavedCount);
        if (hubRadarDot != null) {
            hubRadarDot.setState(light, isDarkTheme);
        }
        if (hubScanIcon != null) {
            hubScanIcon.setSpinning(scanning);
            hubScanIcon.setIconColor(scanning
                    ? (isDarkTheme ? Color.parseColor("#60A5FA") : Color.parseColor("#2563EB"))
                    : cInk);
        }
        if (hubScanBtnWrap != null) {
            hubScanBtnWrap.setEnabled(!scanning);
            hubScanBtnWrap.setAlpha(1f);
        }
        if (hubBatchUpdateBtnWrap != null) {
            hubBatchUpdateBtnWrap.setVisibility(View.VISIBLE);
        }
        if (hubBatchUpdateIcon != null) {
            hubBatchUpdateIcon.setIconColor(cInk);
        }
        updateHubUpdateDotVisibility();
        updateHubRemoteActiveDotVisibility();
        if (hubLayoutBtnWrap != null) {
            hubLayoutBtnWrap.setVisibility((onlineCount + offlineSavedCount) > 0 ? View.VISIBLE : View.GONE);
        }
        if (hubLayoutIcon != null) {
            hubLayoutIcon.setMode(shelfLayoutMode, cInk);
        }
        if (hubStatusText != null) {
            switch (light) {
                case SCANNING:
                    if (onlineCount == 0) {
                        hubStatusText.setText("正在寻找同 Wi-Fi / 热点下的 Kindle…");
                    } else {
                        hubStatusText.setText("正在刷新 · 已发现 " + onlineCount + " 台设备");
                    }
                    break;
                case ALL_ONLINE:
                    hubStatusText.setText("已就绪 · " + onlineCount + " 台 Kindle 在线");
                    break;
                case PARTIAL_OFFLINE:
                    hubStatusText.setText("部分在线 · " + onlineCount + " 台在线，" + offlineSavedCount + " 台离线");
                    break;
                case ALL_OFFLINE:
                    hubStatusText.setText(offlineSavedCount + " 台 Kindle 已离线");
                    break;
                case EMPTY:
                default:
                    hubStatusText.setText("暂未发现同网段 Kindle");
                    break;
            }
        }
    }

    private void startDiscovery(final boolean autoOpen) {
        if (scanning) return;
        scanning = true;
        batteryFallbackTried.clear();
        scanStartedAtMs = System.currentTimeMillis();
        final long myScanStart = scanStartedAtMs;
        if (autoOpen) userInteractedHub = false;
        updateHubHeaderState();
        renderHubList();

        final List<BoundDevice> saved = store.list();
        final String lastUsedId = store.getLastUsedDeviceId();
        final String defaultId = store.getDefaultDeviceId();
        final String preferredId = !defaultId.isEmpty() ? defaultId : lastUsedId;

        bgExecutor.submit(new Runnable() {
            @Override
            public void run() {
                final boolean[] openedEarly = new boolean[]{false};
                Map<String, DiscoveredDevice> found = LanDiscoveryEngine.discoverAll(
                        MainActivity.this,
                        saved,
                        new LanDiscoveryEngine.DeviceFoundCallback() {
                            @Override
                            public void onDeviceFound(final DiscoveredDevice dev) {
                                if (removedDeviceIds.contains(dev.deviceId)) {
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
                                    onlineMap.put(dev.deviceId, dev);
                                }
                                if (store.findById(dev.deviceId) != null) {
                                    store.upsertDiscovered(dev, false);
                                } else {
                                    tryPendingPreseedAuth(dev);
                                }
                                runOnUiThread(new Runnable() {
                                    @Override
                                    public void run() {
                                        renderHubList();
                                    }
                                });
                                if (autoOpen && !userInteractedHub && !openedEarly[0]) {
                                    BoundDevice bound = store.findById(dev.deviceId);
                                    boolean isTarget = bound != null && (preferredId.isEmpty() || preferredId.equals(dev.deviceId) || saved.size() == 1);
                                    if (isTarget) {
                                        AuthCheckResult auth = KindleBoxApi.checkAuth(
                                                dev, bound.clientToken, resolvePhoneDeviceName(), store.getOrCreateClientKey());
                                        if (auth.reachable && (!auth.requirePin || auth.authenticated)) {
                                            openedEarly[0] = true;
                                            final String tokenToUse = bound.clientToken;
                                            runOnUiThread(new Runnable() {
                                                @Override
                                                public void run() {
                                                    if (!userInteractedHub && activeDevice == null) {
                                                        openDeviceInWebView(dev, tokenToUse);
                                                    }
                                                }
                                            });
                                        }
                                    }
                                }
                            }
                        }
                );

                // If early fast-path didn't trigger, check all found devices after discovery finishes.
                if (autoOpen && !userInteractedHub && !openedEarly[0]) {
                    DiscoveredDevice autoCandidate = null;
                    String autoToken = "";
                    for (BoundDevice b : saved) {
                        DiscoveredDevice d = found.get(b.deviceId);
                        if (d == null) continue;
                        AuthCheckResult auth = KindleBoxApi.checkAuth(
                                d, b.clientToken, resolvePhoneDeviceName(), store.getOrCreateClientKey());
                        if (auth.reachable && (!auth.requirePin || auth.authenticated)) {
                            autoCandidate = d;
                            autoToken = b.clientToken;
                            break;
                        }
                    }
                    if (autoCandidate != null) {
                        final DiscoveredDevice finalDev = autoCandidate;
                        final String finalTok = autoToken;
                        runOnUiThread(new Runnable() {
                            @Override
                            public void run() {
                                if (!userInteractedHub && activeDevice == null) {
                                    openDeviceInWebView(finalDev, finalTok);
                                }
                            }
                        });
                    }
                }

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
                    onlineMap.clear();
                    onlineMap.putAll(filtered);
                }

                long elapsed = System.currentTimeMillis() - scanStartedAtMs;
                long delay = (!autoOpen && elapsed < 650L) ? (650L - elapsed) : 0L;
                final Runnable finishUi = new Runnable() {
                    @Override
                    public void run() {
                        scanning = false;
                        if (shelfHome != null) shelfHome.discoveryComplete();
                        updateHubHeaderState();
                        renderHubList();
                    }
                };
                if (delay > 0L && hubView != null) {
                    hubView.postDelayed(finishUi, delay);
                } else {
                    runOnUiThread(finishUi);
                }
            }
        });
    }

    private DiscoveredDevice shelfOnline(String id) {
        if (scanning) return null;
        synchronized (onlineMap) { return onlineMap.get(id); }
    }

    private void addPairAction() {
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

    private void renderHubList() {
        activeSilhouetteViews.clear();
        hubCardSlots.clear();
        renderedHubEntries.clear();
        hubListContainer.removeAllViews();
        updateHubHeaderState();
        List<BoundDevice> saved = store.list();
        Map<String, DiscoveredDevice> snapshot;
        synchronized (onlineMap) {
            snapshot = new LinkedHashMap<>(onlineMap);
        }

        // Unified device list: saved devices first (online or offline), then newly discovered online devices
        List<HubDeviceEntry> orderedEntries = new ArrayList<>();
        List<String> orderedIds = new ArrayList<>();
        for (BoundDevice b : saved) {
            DiscoveredDevice on = snapshot.remove(b.deviceId);
            orderedEntries.add(new HubDeviceEntry(b.deviceId, on, b));
            orderedIds.add(b.deviceId);
        }
        for (DiscoveredDevice on : snapshot.values()) {
            orderedEntries.add(new HubDeviceEntry(on.deviceId, on, null));
            orderedIds.add(on.deviceId);
        }

        final String defaultId = store.getDefaultDeviceId();
        final int savedCount = saved.size();
        final String effectiveExpandedId = DeviceModels.resolveExpandedHubDeviceId(
                orderedIds, expandedHubDeviceId, defaultId);
        if (!expandedHubDeviceId.isEmpty() && !expandedHubDeviceId.equals(effectiveExpandedId)) {
            expandedHubDeviceId = "";
        }
        renderedExpandedDeviceId = effectiveExpandedId;

        pairDock.setVisibility(savedCount == 0 ? View.VISIBLE : View.GONE);
        int installLinkVis = orderedEntries.isEmpty() ? View.GONE : View.VISIBLE;
        if (hubInstallSep != null) hubInstallSep.setVisibility(installLinkVis);
        if (hubInstallLink != null) hubInstallLink.setVisibility(installLinkVis);

        if (!orderedEntries.isEmpty() && shelfLayoutMode) {
            renderBookshelfGrid(orderedEntries, defaultId, savedCount);
            if (savedCount > 0) addPairAction();
            return;
        }

        int staggerIdx = 0;
        for (int i = 0; i < orderedEntries.size(); i++) {
            final HubDeviceEntry entry = orderedEntries.get(i);
            final boolean isExpanded = entry.deviceId.equals(effectiveExpandedId);

            FrameLayout slot = new FrameLayout(this);
            slot.setClipChildren(true);
            slot.setClipToPadding(true);
            slot.setClipToOutline(true);
            slot.setLayoutParams(new LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));
            populateHubCardSlot(slot, entry, isExpanded, WallpaperLoad.REFRESH);
            hubCardSlots.put(entry.deviceId, slot);
            renderedHubEntries.put(entry.deviceId, entry);

            applyHubStaggerIfNew(slot, entry.deviceId, staggerIdx++);
            hubListContainer.addView(slot);
        }
        if (savedCount > 0) addPairAction();

        // Editorial Empty Showcase Card
        if (orderedEntries.isEmpty()) {
            LinearLayout emptyCard = new LinearLayout(this);
            emptyCard.setOrientation(LinearLayout.VERTICAL);
            emptyCard.setGravity(Gravity.CENTER_HORIZONTAL);
            emptyCard.setPadding(dp(24), dp(34), dp(24), dp(30));
            emptyCard.setBackground(makeRoundedBg(cCard, cBorder, dp(24)));
            LinearLayout.LayoutParams eLp = new LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
            eLp.topMargin = dp(8);
            emptyCard.setLayoutParams(eLp);

            RadarShowcaseView radarView = new RadarShowcaseView(this);
            radarView.configure(scanning, isDarkTheme);
            LinearLayout.LayoutParams radLp = new LinearLayout.LayoutParams(dp(132), dp(132));
            radLp.bottomMargin = dp(18);
            emptyCard.addView(radarView, radLp);

            TextView emptyTitle = new TextView(this);
            emptyTitle.setText(scanning ? "正在寻找附近的 Kindle" : "连接你的第一台 Kindle");
            emptyTitle.setTextColor(cInk);
            emptyTitle.setTextSize(TypedValue.COMPLEX_UNIT_SP, 17);
            emptyTitle.setTypeface(Typeface.DEFAULT_BOLD);
            emptyTitle.setGravity(Gravity.CENTER);
            emptyCard.addView(emptyTitle);

            TextView emptySub = new TextView(this);
            emptySub.setText("确保 Kindle 已开启 LegadoBox 且与手机在同一 Wi-Fi 或热点下");
            emptySub.setTextColor(cMuted);
            emptySub.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13);
            emptySub.setGravity(Gravity.CENTER);
            emptySub.setPadding(dp(8), dp(8), dp(8), 0);
            emptyCard.addView(emptySub);

            hubListContainer.addView(emptyCard);

            LinearLayout installGuideCard = new LinearLayout(this);
            installGuideCard.setOrientation(LinearLayout.HORIZONTAL);
            installGuideCard.setGravity(Gravity.CENTER_VERTICAL);
            installGuideCard.setPadding(dp(16), dp(14), dp(16), dp(14));
            int guideBg = isDarkTheme ? Color.parseColor("#18211A") : Color.parseColor("#F3F8F1");
            int guideBorder = isDarkTheme ? Color.parseColor("#2E4431") : Color.parseColor("#CFE0C9");
            installGuideCard.setBackground(makeRippleRoundedBg(
                    guideBg, guideBorder, isDarkTheme ? 0x22FFFFFF : 0x100F172A, dp(20)));
            installGuideCard.setOnClickListener(new View.OnClickListener() {
                @Override
                public void onClick(View v) {
                    launchInstallWizard();
                }
            });

            LinearLayout gCol = new LinearLayout(this);
            gCol.setOrientation(LinearLayout.VERTICAL);
            TextView gTitle = new TextView(this);
            gTitle.setText("第一次用？还没给 Kindle 装工具箱");
            gTitle.setTextColor(cInk);
            gTitle.setTextSize(TypedValue.COMPLEX_UNIT_SP, 14.5f);
            gTitle.setTypeface(Typeface.DEFAULT_BOLD);
            gCol.addView(gTitle);

            TextView gSub = new TextView(this);
            gSub.setText("不用开电脑，跟着几步就能装好，装完直接免密连上");
            gSub.setTextColor(cMuted);
            gSub.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12f);
            gSub.setPadding(0, dp(3), 0, 0);
            gCol.addView(gSub);
            installGuideCard.addView(gCol, new LinearLayout.LayoutParams(
                    0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

            TextView gArrow = new TextView(this);
            gArrow.setText("去安装 ›");
            gArrow.setTextColor(cOk);
            gArrow.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
            gArrow.setTypeface(Typeface.DEFAULT_BOLD);
            gArrow.setPadding(dp(8), 0, 0, 0);
            installGuideCard.addView(gArrow);

            LinearLayout.LayoutParams gLp = new LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
            gLp.topMargin = dp(12);
            hubListContainer.addView(installGuideCard, gLp);
        }
    }

    private void renderBookshelfGrid(
            final List<HubDeviceEntry> orderedEntries,
            final String defaultId,
            final int savedCount
    ) {
        final int cols = 3;
        final int rippleColor = isDarkTheme ? 0x22FFFFFF : 0x120F172A;
        final int dangerColor = isDarkTheme ? Color.parseColor("#F87171") : Color.parseColor("#DC2626");
        final int infoColor = isDarkTheme ? Color.parseColor("#60A5FA") : Color.parseColor("#2563EB");

        LinearLayout gridCard = new LinearLayout(this);
        gridCard.setOrientation(LinearLayout.VERTICAL);
        gridCard.setPadding(dp(14), dp(18), dp(14), dp(16));
        gridCard.setElevation(dp(2));
        gridCard.setBackground(makeRoundedBg(cCard, cBorder, dp(22)));
        LinearLayout.LayoutParams gcLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        gcLp.bottomMargin = dp(12);
        gridCard.setLayoutParams(gcLp);

        for (int start = 0; start < orderedEntries.size(); start += cols) {
            boolean isLastRow = (start + cols) >= orderedEntries.size();
            LinearLayout row = new LinearLayout(this);
            row.setOrientation(LinearLayout.HORIZONTAL);
            row.setGravity(Gravity.TOP);
            LinearLayout.LayoutParams rowLp = new LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
            if (!isLastRow) {
                rowLp.bottomMargin = dp(16);
            }
            row.setLayoutParams(rowLp);

            for (int c = 0; c < cols; c++) {
                int idx = start + c;
                if (idx >= orderedEntries.size()) {
                    row.addView(new View(this), new LinearLayout.LayoutParams(0, dp(1), 1f));
                    continue;
                }

                final HubDeviceEntry entry = orderedEntries.get(idx);
                final DiscoveredDevice dev = entry.onlineDev;
                final BoundDevice bound = entry.bound != null ? entry.bound : store.findById(entry.deviceId);
                final boolean isOnline = dev != null;
                final boolean isDef = savedCount >= 2 && !defaultId.isEmpty() && defaultId.equals(entry.deviceId);
                final String dispName = isOnline ? dev.displayName() : (bound != null ? bound.displayName() : "Kindle");
                final String family = isOnline ? dev.modelFamily : (bound != null ? bound.modelFamily : "");
                final String code = isOnline ? dev.modelCode : (bound != null ? bound.modelCode : "");
                final String model = isOnline ? dev.model : (bound != null ? bound.model : "");
                final String recentBook = isOnline ? dev.recentBookName : (bound != null ? bound.recentBookName : "");

                LinearLayout cell = new LinearLayout(this);
                cell.setOrientation(LinearLayout.VERTICAL);
                cell.setGravity(Gravity.CENTER_HORIZONTAL);
                cell.setPadding(dp(4), dp(6), dp(4), dp(6));
                cell.setBackground(makeRippleRoundedBg(Color.TRANSPARENT, Color.TRANSPARENT, rippleColor, dp(14)));

                final KindleSilhouetteView sil = new KindleSilhouetteView(this);
                Bitmap cachedWp = wallpaperCache != null ? wallpaperCache.getCachedSync(entry.deviceId) : null;
                sil.configure(family, code, model, resolveDeviceShellColorId(entry.deviceId),
                        isDarkTheme, isOnline, !recentBook.isEmpty(), cachedWp);
                registerSilhouetteView(entry.deviceId, sil);
                if (dev != null) {
                    fetchWallpaperPreviewAsync(dev, bound);
                }
                cell.addView(sil, new LinearLayout.LayoutParams(dp(76), dp(104)));

                LinearLayout labelBox = new LinearLayout(this);
                labelBox.setOrientation(LinearLayout.VERTICAL);
                labelBox.setGravity(Gravity.CENTER_HORIZONTAL);
                labelBox.setPadding(dp(4), dp(6), dp(4), dp(4));
                labelBox.setBackground(makeRippleRoundedBg(Color.TRANSPARENT, Color.TRANSPARENT, rippleColor, dp(10)));

                TextView nameTv = new TextView(this);
                nameTv.setText(dispName);
                nameTv.setTextColor(cInk);
                nameTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13);
                nameTv.setTypeface(Typeface.DEFAULT_BOLD);
                nameTv.setIncludeFontPadding(false);
                nameTv.setGravity(Gravity.CENTER);
                nameTv.setSingleLine(true);
                nameTv.setEllipsize(TextUtils.TruncateAt.END);
                LinearLayout.LayoutParams nLp = new LinearLayout.LayoutParams(
                        ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
                labelBox.addView(nameTv, nLp);

                String statusStr = !isOnline
                        ? "离线"
                        : (dev.legadoRunning ? "阅读中" : "在线");
                int capColor = !isOnline ? dangerColor
                        : (dev.legadoRunning ? cWarn : (bound == null ? infoColor : cMuted));
                if (isOnline && dev.batteryLevel >= 0) {
                    LinearLayout capRow = new LinearLayout(this);
                    capRow.setOrientation(LinearLayout.HORIZONTAL);
                    capRow.setGravity(Gravity.CENTER);

                    TextView capTv = new TextView(this);
                    capTv.setText((bound == null ? "新发现" : statusStr) + " · ");
                    capTv.setTextColor(capColor);
                    capTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11);
                    capTv.setTypeface(Typeface.DEFAULT_BOLD);
                    capTv.setIncludeFontPadding(false);
                    capTv.setSingleLine(true);
                    capRow.addView(capTv);

                    capRow.addView(makeBatteryIndicator(dev.batteryLevel, dev.batteryCharging, 14f, 8f, 11f, true));
                    LinearLayout.LayoutParams cLp = new LinearLayout.LayoutParams(
                            ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
                    cLp.topMargin = dp(2);
                    labelBox.addView(capRow, cLp);
                } else {
                    String cap = statusStr
                            + (isOnline && bound == null ? " · 新发现" : (isDef ? " · 默认" : ""));
                    TextView capTv = new TextView(this);
                    capTv.setText(cap);
                    capTv.setTextColor(capColor);
                    capTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11);
                    capTv.setTypeface(Typeface.DEFAULT_BOLD);
                    capTv.setIncludeFontPadding(false);
                    capTv.setGravity(Gravity.CENTER);
                    capTv.setSingleLine(true);
                    capTv.setEllipsize(TextUtils.TruncateAt.END);
                    LinearLayout.LayoutParams cLp = new LinearLayout.LayoutParams(
                            ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
                    cLp.topMargin = dp(2);
                    labelBox.addView(capTv, cLp);
                }

                LinearLayout.LayoutParams lbLp = new LinearLayout.LayoutParams(
                        ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
                lbLp.topMargin = dp(2);
                cell.addView(labelBox, lbLp);

                View.OnClickListener openDeviceClick = new View.OnClickListener() {
                    @Override
                    public void onClick(View v) {
                        userInteractedHub = true;
                        enterHubDevice(dev, bound, null, null);
                    }
                };
                View.OnClickListener inspect3DClick = new View.OnClickListener() {
                    @Override
                    public void onClick(View v) {
                        userInteractedHub = true;
                        openKindle3DInspect(entry.deviceId, dev, bound, sil);
                    }
                };
                View.OnLongClickListener popoverLongClick = new View.OnLongClickListener() {
                    @Override
                    public boolean onLongClick(View v) {
                        userInteractedHub = true;
                        showDevicePopoverMenu(cell, dev, bound);
                        return true;
                    }
                };
                sil.setOnClickListener(inspect3DClick);
                sil.setOnLongClickListener(popoverLongClick);
                labelBox.setOnClickListener(openDeviceClick);
                labelBox.setOnLongClickListener(popoverLongClick);
                cell.setOnClickListener(openDeviceClick);
                cell.setOnLongClickListener(popoverLongClick);
                row.addView(cell, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
            }
            gridCard.addView(row);
        }

        applyHubStaggerIfNew(gridCard, "shelf_grid_card", 0);
        hubListContainer.addView(gridCard);
    }

    private void openKindle3DInspect(
            final String devId,
            final DiscoveredDevice dev,
            final BoundDevice bound,
            final View sourceAnchor
    ) {
        if (rootContainer == null || devId == null || devId.isEmpty()) return;
        dismissShelfSpotlightImmediate();

        final boolean isOnline = dev != null;
        final String family = isOnline ? dev.modelFamily : (bound != null ? bound.modelFamily : "");
        final String code = isOnline ? dev.modelCode : (bound != null ? bound.modelCode : "");
        final String model = isOnline ? dev.model : (bound != null ? bound.model : "");
        final String recentBook = isOnline ? dev.recentBookName : (bound != null ? bound.recentBookName : "");

        spotlightDeviceId = devId;
        spotlightHiddenDeviceId = devId;
        spotlightSourceView = sourceAnchor;

        RectF anchorRect = new RectF();
        if (sourceAnchor != null && sourceAnchor.isAttachedToWindow()) {
            KindleSilhouetteView.resolveBodyAnchorInRoot(sourceAnchor, rootContainer, anchorRect);
        }

        final int scrimColor = isDarkTheme ? 0x7A000000 : 0x460F172A;
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.S) {
            Bitmap blurred = captureBlurredHubFallback();
            if (blurred != null) {
                spotlightBlurBmp = blurred;
                spotlightBlurView = new ImageView(this);
                spotlightBlurView.setScaleType(ImageView.ScaleType.FIT_XY);
                spotlightBlurView.setImageBitmap(blurred);
                spotlightBlurView.setAlpha(0f);
                rootContainer.addView(spotlightBlurView, new FrameLayout.LayoutParams(
                        ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));
            }
        }
        spotlightScrim = new View(this);
        spotlightScrim.setBackgroundColor(scrimColor);
        spotlightScrim.setAlpha(0f);
        rootContainer.addView(spotlightScrim, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));

        spotlightOverlay = new FrameLayout(this);
        spotlight3DView = new Kindle3DInspectView(this);
        Bitmap cachedWp = wallpaperCache != null ? wallpaperCache.getCachedSync(devId) : null;
        if (dev != null && (cachedWp == null || (wallpaperCache != null && wallpaperCache.isLowResCached(devId)))) {
            fetchWallpaperPreviewAsync(dev, bound);
        }
        spotlight3DView.configure(
                family,
                code,
                model,
                resolveDeviceShellColorId(devId),
                isDarkTheme,
                isOnline,
                !recentBook.isEmpty(),
                cachedWp
        );
        spotlight3DView.setProgressListener(new Kindle3DInspectView.ProgressListener() {
            @Override
            public void onExpandProgress(float progress) {
                if (spotlightScrim != null) {
                    spotlightScrim.setAlpha(progress);
                }
                applySpotlightBackdropBlur(progress);
            }
        });
        spotlight3DView.setDismissListener(new Kindle3DInspectView.DismissListener() {
            @Override
            public void onBlankSpaceTap() {
                dismissShelfSpotlight(null);
            }
        });

        spotlightOverlay.addView(spotlight3DView, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));

        rootContainer.addView(spotlightOverlay, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));
        if (toastHost != null) {
            toastHost.bringToFront();
        }

        spotlightOpen = true;
        spotlight3DView.animateEnter(anchorRect, new Runnable() {
            @Override
            public void run() {
                if (spotlightOpen && spotlightSourceView != null) {
                    spotlightSourceView.setVisibility(View.INVISIBLE);
                }
            }
        });
    }

    private void registerSilhouetteView(String devId, KindleSilhouetteView sil) {
        activeSilhouetteViews.put(devId, sil);
        if (!spotlightHiddenDeviceId.isEmpty() && spotlightHiddenDeviceId.equals(devId)) {
            sil.setVisibility(View.INVISIBLE);
            spotlightSourceView = sil;
        }
    }

    private void dismissShelfSpotlightImmediate() {
        spotlightOpen = false;
        String prevHiddenId = spotlightHiddenDeviceId;
        spotlightHiddenDeviceId = "";
        if (spotlightSourceView != null) {
            spotlightSourceView.setVisibility(View.VISIBLE);
            spotlightSourceView = null;
        }
        if (!prevHiddenId.isEmpty()) {
            KindleSilhouetteView liveSil = activeSilhouetteViews.get(prevHiddenId);
            if (liveSil != null) {
                liveSil.setVisibility(View.VISIBLE);
            }
        }
        spotlightDeviceId = "";
        if (spotlight3DView != null) {
            spotlight3DView.cancelAllAnimations();
            spotlight3DView = null;
        }
        if (spotlightScrim != null) {
            spotlightScrim.animate().cancel();
            if (rootContainer != null) rootContainer.removeView(spotlightScrim);
            spotlightScrim = null;
        }
        if (spotlightBlurView != null) {
            if (rootContainer != null) rootContainer.removeView(spotlightBlurView);
            spotlightBlurView = null;
        }
        if (spotlightBlurBmp != null) {
            if (!spotlightBlurBmp.isRecycled()) spotlightBlurBmp.recycle();
            spotlightBlurBmp = null;
        }
        applySpotlightBackdropBlur(0f);
        if (spotlightOverlay != null) {
            if (rootContainer != null) rootContainer.removeView(spotlightOverlay);
            spotlightOverlay = null;
        }
    }

    private void applySpotlightBackdropBlur(float progress) {
        float p = Math.max(0f, Math.min(1f, progress));
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            float radiusPx = p * dp(20);
            if (radiusPx < 0.8f) {
                if (lastSpotlightBlurPx != 0f) {
                    if (hubView != null) hubView.setRenderEffect(null);
                    lastSpotlightBlurPx = 0f;
                }
            } else {
                float q = Math.round(radiusPx * 2f) * 0.5f;
                if (Math.abs(q - lastSpotlightBlurPx) >= 0.49f) {
                    if (hubView != null) {
                        hubView.setRenderEffect(RenderEffect.createBlurEffect(q, q, Shader.TileMode.CLAMP));
                    }
                    lastSpotlightBlurPx = q;
                }
            }
        } else if (spotlightBlurView != null) {
            spotlightBlurView.setAlpha(p);
        }
    }

    private Bitmap captureBlurredHubFallback() {
        if (hubView == null || hubView.getWidth() <= 8 || hubView.getHeight() <= 8) return null;
        int w = Math.max(24, hubView.getWidth() / 8);
        int h = Math.max(24, hubView.getHeight() / 8);
        try {
            Bitmap bmp = Bitmap.createBitmap(w, h, Bitmap.Config.ARGB_8888);
            Canvas c = new Canvas(bmp);
            c.scale((float) w / hubView.getWidth(), (float) h / hubView.getHeight());
            hubView.draw(c);

            int[] px = new int[w * h];
            int[] tmp = new int[w * h];
            bmp.getPixels(px, 0, w, 0, 0, w, h);
            final int radius = 5;
            final int div = radius * 2 + 1;
            for (int y = 0; y < h; y++) {
                int row = y * w;
                for (int x = 0; x < w; x++) {
                    int sr = 0, sg = 0, sb = 0, sa = 0;
                    for (int k = -radius; k <= radius; k++) {
                        int sx = Math.max(0, Math.min(w - 1, x + k));
                        int col = px[row + sx];
                        sa += (col >>> 24) & 0xff;
                        sr += (col >>> 16) & 0xff;
                        sg += (col >>> 8) & 0xff;
                        sb += col & 0xff;
                    }
                    tmp[row + x] = ((sa / div) << 24) | ((sr / div) << 16) | ((sg / div) << 8) | (sb / div);
                }
            }
            for (int x = 0; x < w; x++) {
                for (int y = 0; y < h; y++) {
                    int sr = 0, sg = 0, sb = 0, sa = 0;
                    for (int k = -radius; k <= radius; k++) {
                        int sy = Math.max(0, Math.min(h - 1, y + k));
                        int col = tmp[sy * w + x];
                        sa += (col >>> 24) & 0xff;
                        sr += (col >>> 16) & 0xff;
                        sg += (col >>> 8) & 0xff;
                        sb += col & 0xff;
                    }
                    px[y * w + x] = ((sa / div) << 24) | ((sr / div) << 16) | ((sg / div) << 8) | (sb / div);
                }
            }
            bmp.setPixels(px, 0, w, 0, 0, w, h);
            return bmp;
        } catch (Throwable ignored) {
            return null;
        }
    }

    private void dismissShelfSpotlight(final Runnable afterAction) {
        if (!spotlightOpen || spotlightOverlay == null || spotlight3DView == null) {
            dismissShelfSpotlightImmediate();
            if (afterAction != null) afterAction.run();
            return;
        }
        spotlightOpen = false;
        final String closingDevId = !spotlightHiddenDeviceId.isEmpty() ? spotlightHiddenDeviceId : spotlightDeviceId;
        spotlightDeviceId = "";

        final View srcRef = spotlightSourceView;
        final View scrimRef = spotlightScrim;
        final ImageView blurViewRef = spotlightBlurView;
        final Bitmap blurBmpRef = spotlightBlurBmp;
        final FrameLayout overlayRef = spotlightOverlay;
        final Kindle3DInspectView view3dRef = spotlight3DView;
        spotlightSourceView = null;
        spotlightScrim = null;
        spotlightBlurView = null;
        spotlightBlurBmp = null;
        spotlightOverlay = null;
        spotlight3DView = null;

        if (srcRef != null && srcRef.isAttachedToWindow() && srcRef.getWidth() > 0 && rootContainer != null) {
            RectF freshAnchor = new RectF();
            if (KindleSilhouetteView.resolveBodyAnchorInRoot(srcRef, rootContainer, freshAnchor)) {
                view3dRef.updateSourceAnchor(freshAnchor);
            }
        }

        view3dRef.setProgressListener(new Kindle3DInspectView.ProgressListener() {
            @Override
            public void onExpandProgress(float progress) {
                if (scrimRef != null) {
                    scrimRef.setAlpha(progress);
                }
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
                    applySpotlightBackdropBlur(progress);
                } else if (blurViewRef != null) {
                    blurViewRef.setAlpha(Math.max(0f, Math.min(1f, progress)));
                }
            }
        });
        view3dRef.animateExit(new Runnable() {
            @Override
            public void run() {
                if (closingDevId.equals(spotlightHiddenDeviceId)) {
                    spotlightHiddenDeviceId = "";
                }
                applySpotlightBackdropBlur(0f);
                if (srcRef != null) {
                    srcRef.setVisibility(View.VISIBLE);
                }
                if (!closingDevId.isEmpty()) {
                    KindleSilhouetteView liveSil = activeSilhouetteViews.get(closingDevId);
                    if (liveSil != null) {
                        liveSil.setVisibility(View.VISIBLE);
                    }
                }
                if (spotlightSourceView != null) {
                    spotlightSourceView.setVisibility(View.VISIBLE);
                }
                if (rootContainer != null) {
                    if (blurViewRef != null) rootContainer.removeView(blurViewRef);
                    if (scrimRef != null) rootContainer.removeView(scrimRef);
                    rootContainer.removeView(overlayRef);
                }
                if (blurBmpRef != null && !blurBmpRef.isRecycled()) {
                    blurBmpRef.recycle();
                }
                if (afterAction != null) afterAction.run();
            }
        });
    }

    private void applyHubStaggerIfNew(View card, String key, int idx) {
        if (key == null || animatedHubIds.contains(key)) return;
        animatedHubIds.add(key);
        card.setAlpha(0f);
        card.setTranslationY(dp(14));
        card.animate()
                .alpha(1f)
                .translationY(0f)
                .setStartDelay(Math.min(idx * 45L, 220L))
                .setDuration(250L)
                .setInterpolator(new DecelerateInterpolator(2.0f))
                .start();
    }

    private static final class TopBottomColumn extends ViewGroup {
        private final int minHeightPx;
        private final int minGapPx;

        TopBottomColumn(Context ctx, int minHeightPx, int minGapPx) {
            super(ctx);
            this.minHeightPx = minHeightPx;
            this.minGapPx = minGapPx;
        }

        @Override
        protected void onMeasure(int widthMeasureSpec, int heightMeasureSpec) {
            int w = MeasureSpec.getSize(widthMeasureSpec);
            int wSpec = MeasureSpec.makeMeasureSpec(w, MeasureSpec.EXACTLY);
            int hSpec = MeasureSpec.makeMeasureSpec(0, MeasureSpec.UNSPECIFIED);
            View top = getChildCount() > 0 ? getChildAt(0) : null;
            View bot = getChildCount() > 1 ? getChildAt(1) : null;
            int topH = 0;
            int botH = 0;
            if (top != null && top.getVisibility() != GONE) {
                top.measure(wSpec, hSpec);
                topH = top.getMeasuredHeight();
            }
            if (bot != null && bot.getVisibility() != GONE) {
                bot.measure(wSpec, hSpec);
                botH = bot.getMeasuredHeight();
            }
            int h = Math.max(minHeightPx, topH + minGapPx + botH);
            setMeasuredDimension(w, h);
        }

        @Override
        protected void onLayout(boolean changed, int l, int t, int r, int b) {
            int w = r - l;
            int h = b - t;
            View top = getChildCount() > 0 ? getChildAt(0) : null;
            View bot = getChildCount() > 1 ? getChildAt(1) : null;
            if (top != null && top.getVisibility() != GONE) {
                top.layout(0, 0, Math.min(w, top.getMeasuredWidth()), top.getMeasuredHeight());
            }
            if (bot != null && bot.getVisibility() != GONE) {
                int bh = bot.getMeasuredHeight();
                bot.layout(0, Math.max(0, h - bh), Math.min(w, bot.getMeasuredWidth()), h);
            }
        }
    }

    private FrameLayout makeBorderlessMoreButton(
            int sizeDp,
            int iconSizeDp,
            int iconColor,
            int rippleColor,
            View.OnClickListener onClick
    ) {
        FrameLayout btn = new FrameLayout(this);
        MoreDotsIconView dots = new MoreDotsIconView(this);
        dots.setIconColor(iconColor);
        btn.addView(dots, new FrameLayout.LayoutParams(dp(iconSizeDp), dp(iconSizeDp), Gravity.CENTER));
        btn.setBackground(makeRippleRoundedBg(Color.TRANSPARENT, Color.TRANSPARENT, rippleColor, dp(99)));
        btn.setOnClickListener(onClick);
        return btn;
    }

    private enum WallpaperLoad { REFRESH, IF_MISSING, NONE }

    private void populateHubCardSlot(
            final FrameLayout slot,
            final HubDeviceEntry entry,
            final boolean expanded,
            final WallpaperLoad load
    ) {
        final DiscoveredDevice dev = entry.onlineDev;
        final BoundDevice bound = entry.bound != null ? entry.bound : store.findById(entry.deviceId);
        final int savedCount = store.list().size();
        final String defaultId = store.getDefaultDeviceId();
        final boolean hasToken = bound != null && !bound.clientToken.isEmpty();
        final boolean isOnline = dev != null;
        final boolean needPair = isOnline && dev.requirePin && !hasToken;
        final boolean isDef = savedCount >= 2 && !defaultId.isEmpty() && defaultId.equals(entry.deviceId);
        final String idlePill = (isOnline && needPair) ? "绑定 ›" : "进入 ›";
        final int rippleColor = isDarkTheme ? 0x26FFFFFF : 0x140F172A;

        slot.setElevation(expanded ? dp(3) : dp(1));
        LinearLayout.LayoutParams lp = slot.getLayoutParams() instanceof LinearLayout.LayoutParams
                ? (LinearLayout.LayoutParams) slot.getLayoutParams()
                : new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        lp.bottomMargin = expanded ? dp(12) : dp(10);
        slot.setLayoutParams(lp);
        slot.removeAllViews();

        if (expanded) {
            slot.setBackground(makeRoundedBg(cCard, cBorder, dp(22)));
            slot.setOnClickListener(null);
            slot.setClickable(false);
        } else {
            slot.setBackground(makeRippleRoundedBg(cCard, cBorder, rippleColor, dp(18)));
            slot.setOnClickListener(new View.OnClickListener() {
                @Override
                public void onClick(View v) {
                    userInteractedHub = true;
                    expandHubDeviceCard(entry.deviceId);
                }
            });
        }

        final View content;
        if (expanded) {
            content = makeHeroDeviceCardContent(slot, entry.deviceId, dev, bound, isDef, needPair, idlePill, load);
        } else {
            content = makeSecondaryDeviceCardContent(slot, entry.deviceId, dev, bound, isDef, needPair, idlePill, load);
        }

        slot.addView(content, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));
    }

    private void expandHubDeviceCard(String targetDeviceId) {
        if (targetDeviceId == null || targetDeviceId.isEmpty() || targetDeviceId.equals(renderedExpandedDeviceId)) {
            return;
        }
        final String oldId = renderedExpandedDeviceId;
        final FrameLayout oldSlot = hubCardSlots.get(oldId);
        final HubDeviceEntry oldEntry = renderedHubEntries.get(oldId);
        final FrameLayout newSlot = hubCardSlots.get(targetDeviceId);
        final HubDeviceEntry newEntry = renderedHubEntries.get(targetDeviceId);

        expandedHubDeviceId = targetDeviceId;
        renderedExpandedDeviceId = targetDeviceId;

        if (newSlot == null || newEntry == null || hubListContainer == null) {
            renderHubList();
            return;
        }

        TransitionManager.endTransitions(hubListContainer);
        TransitionSet ts = new TransitionSet();
        ts.setOrdering(TransitionSet.ORDERING_TOGETHER);

        ChangeBounds bounds = new ChangeBounds();
        bounds.setDuration(280L);
        bounds.setInterpolator(new PathInterpolator(0.22f, 1f, 0.36f, 1f));
        ts.addTransition(bounds);

        Fade fadeOut = new Fade(Fade.OUT);
        fadeOut.setDuration(100L);
        fadeOut.setInterpolator(new AccelerateInterpolator());
        ts.addTransition(fadeOut);

        Fade fadeIn = new Fade(Fade.IN);
        fadeIn.setStartDelay(70L);
        fadeIn.setDuration(190L);
        fadeIn.setInterpolator(new DecelerateInterpolator());
        ts.addTransition(fadeIn);

        TransitionManager.beginDelayedTransition(hubListContainer, ts);
        if (oldSlot != null && oldEntry != null) {
            populateHubCardSlot(oldSlot, oldEntry, false, WallpaperLoad.IF_MISSING);
        }
        populateHubCardSlot(newSlot, newEntry, true, WallpaperLoad.IF_MISSING);
    }

    private View makeHeroDeviceCardContent(
            final FrameLayout slot,
            final String devId,
            final DiscoveredDevice dev,
            final BoundDevice bound,
            boolean isDefault,
            boolean needPair,
            final String actionLabel,
            WallpaperLoad load
    ) {
        final boolean isOnline = dev != null;
        final String dispName = isOnline ? dev.displayName() : (bound != null ? bound.displayName() : "Kindle");
        final String family = isOnline ? dev.modelFamily : (bound != null ? bound.modelFamily : "");
        final String code = isOnline ? dev.modelCode : (bound != null ? bound.modelCode : "");
        final String model = isOnline ? dev.model : (bound != null ? bound.model : "");
        final String firmware = isOnline && !dev.firmware.isEmpty() ? dev.firmware : (bound != null ? bound.firmware : "");
        final String recentBook = isOnline ? dev.recentBookName : (bound != null ? bound.recentBookName : "");
        final long todaySec = isOnline ? dev.todaySec : (bound != null ? bound.todaySec : 0L);
        final int shelfCount = isOnline ? dev.shelfCount : (bound != null ? bound.shelfCount : 0);

        final int rippleColor = isDarkTheme ? 0x26FFFFFF : 0x140F172A;
        final int okSoft = isDarkTheme ? 0x2922C55E : 0x1C16A34A;
        final int warnSoft = isDarkTheme ? 0x29F59E0B : 0x1CD97706;
        final int dangerSoft = isDarkTheme ? 0x29EF4444 : 0x18DC2626;
        final int dangerColor = isDarkTheme ? Color.parseColor("#F87171") : Color.parseColor("#DC2626");
        final int softFill = isDarkTheme ? Color.parseColor("#22262E") : Color.parseColor("#F1F3F5");
        final int infoSoft = isDarkTheme ? 0x2960A5FA : 0x1A2563EB;
        final int infoColor = isDarkTheme ? Color.parseColor("#60A5FA") : Color.parseColor("#2563EB");

        LinearLayout card = new LinearLayout(this);
        card.setOrientation(LinearLayout.VERTICAL);
        card.setPadding(dp(18), dp(16), dp(18), dp(18));

        // Row 1: Status + New/Default chip on left, borderless bold ··· on top-right
        LinearLayout topRow = new LinearLayout(this);
        topRow.setOrientation(LinearLayout.HORIZONTAL);
        topRow.setGravity(Gravity.CENTER_VERTICAL);

        LinearLayout badgeRow = new LinearLayout(this);
        badgeRow.setOrientation(LinearLayout.HORIZONTAL);
        badgeRow.setGravity(Gravity.CENTER_VERTICAL);

        LinearLayout statusChip = new LinearLayout(this);
        statusChip.setOrientation(LinearLayout.HORIZONTAL);
        statusChip.setGravity(Gravity.CENTER_VERTICAL);
        statusChip.setPadding(dp(8), dp(3), dp(9), dp(3));
        GradientDrawable stBg = new GradientDrawable();
        final int stColor = !isOnline ? dangerColor : (dev.legadoRunning ? cWarn : cOk);
        final int stFill = !isOnline ? dangerSoft : (dev.legadoRunning ? warnSoft : okSoft);
        stBg.setColor(stFill);
        stBg.setCornerRadius(dp(99));
        statusChip.setBackground(stBg);

        View stDot = new View(this);
        GradientDrawable stDotBg = new GradientDrawable();
        stDotBg.setShape(GradientDrawable.OVAL);
        stDotBg.setColor(stColor);
        stDot.setBackground(stDotBg);
        LinearLayout.LayoutParams stDotLp = new LinearLayout.LayoutParams(dp(6), dp(6));
        stDotLp.setMarginEnd(dp(5));
        statusChip.addView(stDot, stDotLp);

        TextView stText = new TextView(this);
        stText.setText(!isOnline ? "离线" : (dev.legadoRunning ? "阅读中" : "在线"));
        stText.setTextColor(stColor);
        stText.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11);
        stText.setTypeface(Typeface.DEFAULT_BOLD);
        statusChip.addView(stText);
        badgeRow.addView(statusChip);

        if (isOnline && bound == null) {
            TextView newChip = new TextView(this);
            newChip.setText("新发现");
            newChip.setTextColor(infoColor);
            newChip.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11);
            newChip.setTypeface(Typeface.DEFAULT_BOLD);
            newChip.setPadding(dp(8), dp(2), dp(8), dp(2));
            GradientDrawable nBgShape = new GradientDrawable();
            nBgShape.setColor(infoSoft);
            nBgShape.setCornerRadius(dp(99));
            newChip.setBackground(nBgShape);
            LinearLayout.LayoutParams nLp = new LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT);
            nLp.setMarginStart(dp(6));
            badgeRow.addView(newChip, nLp);
        }

        if (isDefault) {
            TextView defChip = new TextView(this);
            defChip.setText("默认");
            defChip.setTextColor(cInk);
            defChip.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11);
            defChip.setTypeface(Typeface.DEFAULT_BOLD);
            defChip.setPadding(dp(8), dp(2), dp(8), dp(2));
            GradientDrawable dBgShape = new GradientDrawable();
            dBgShape.setColor(softFill);
            dBgShape.setCornerRadius(dp(99));
            defChip.setBackground(dBgShape);
            LinearLayout.LayoutParams dLp = new LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT);
            dLp.setMarginStart(dp(6));
            badgeRow.addView(defChip, dLp);
        }
        topRow.addView(badgeRow, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        if (isOnline && dev.batteryLevel >= 0) {
            LinearLayout batView = makeBatteryIndicator(dev.batteryLevel, dev.batteryCharging, 18f, 10f, 11.5f, true);
            LinearLayout.LayoutParams bLp = new LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT);
            bLp.setMarginEnd(dp(8));
            topRow.addView(batView, bLp);
        }

        final FrameLayout[] moreBtnRef = new FrameLayout[1];
        moreBtnRef[0] = makeBorderlessMoreButton(32, 22, cMuted, rippleColor, new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                userInteractedHub = true;
                showDevicePopoverMenu(moreBtnRef[0], dev, bound);
            }
        });
        slot.setOnLongClickListener(new View.OnLongClickListener() {
            @Override
            public boolean onLongClick(View v) {
                userInteractedHub = true;
                showDevicePopoverMenu(moreBtnRef[0], dev, bound);
                return true;
            }
        });
        LinearLayout.LayoutParams moreLp = new LinearLayout.LayoutParams(dp(32), dp(32));
        moreLp.setMarginEnd(-dp(5));
        topRow.addView(moreBtnRef[0], moreLp);

        card.addView(topRow);

        // Row 2: Kindle Silhouette + aligned Top/Bottom info column
        LinearLayout heroRow = new LinearLayout(this);
        heroRow.setOrientation(LinearLayout.HORIZONTAL);
        heroRow.setGravity(Gravity.TOP);
        LinearLayout.LayoutParams heroLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        heroLp.topMargin = dp(12);

        final KindleSilhouetteView sil = new KindleSilhouetteView(this);
        Bitmap cachedWp = wallpaperCache != null ? wallpaperCache.getCachedSync(devId) : null;
        sil.configure(family, code, model, resolveDeviceShellColorId(devId),
                isDarkTheme, isOnline, !recentBook.isEmpty(), cachedWp);
        registerSilhouetteView(devId, sil);
        sil.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                userInteractedHub = true;
                openKindle3DInspect(devId, dev, bound, sil);
            }
        });
        if (dev != null && (load == WallpaperLoad.REFRESH || (load == WallpaperLoad.IF_MISSING && cachedWp == null))) {
            fetchWallpaperPreviewAsync(dev, bound);
        }
        LinearLayout.LayoutParams silLp = new LinearLayout.LayoutParams(dp(76), dp(104));
        silLp.setMarginStart(-dp(2));
        silLp.setMarginEnd(dp(14));
        heroRow.addView(sil, silLp);

        TopBottomColumn info = new TopBottomColumn(this, dp(99), dp(10));
        LinearLayout topBlock = new LinearLayout(this);
        topBlock.setOrientation(LinearLayout.VERTICAL);

        TextView nameTv = new TextView(this);
        nameTv.setText(dispName);
        nameTv.setTextColor(cInk);
        nameTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 19);
        nameTv.setTypeface(Typeface.DEFAULT_BOLD);
        nameTv.setIncludeFontPadding(false);
        nameTv.setLetterSpacing(-0.02f);
        nameTv.setSingleLine(true);
        nameTv.setEllipsize(TextUtils.TruncateAt.END);
        topBlock.addView(nameTv);

        final String fwLabel = DeviceModels.formatFirmwareLabel(firmware);
        final String verText = !fwLabel.isEmpty() ? fwLabel : model;
        if (!verText.isEmpty()) {
            TextView verTv = new TextView(this);
            verTv.setText(verText);
            verTv.setTextColor(cMuted);
            verTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12);
            verTv.setIncludeFontPadding(false);
            verTv.setSingleLine(true);
            verTv.setEllipsize(TextUtils.TruncateAt.END);
            LinearLayout.LayoutParams vLp = new LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT);
            vLp.topMargin = dp(2);
            if (!fwLabel.isEmpty()) {
                vLp.setMarginStart(-dp(4));
                verTv.setPadding(dp(4), dp(3), dp(6), dp(3));
                verTv.setBackground(makeRippleRoundedBg(Color.TRANSPARENT, Color.TRANSPARENT, rippleColor, dp(6)));
                verTv.setOnClickListener(new View.OnClickListener() {
                    @Override
                    public void onClick(View v) {
                        copyFirmwareToClipboard(fwLabel);
                    }
                });
            } else {
                verTv.setPadding(0, dp(2), 0, 0);
            }
            topBlock.addView(verTv, vLp);
        }
        info.addView(topBlock);

        LinearLayout bottomRow = new LinearLayout(this);
        bottomRow.setOrientation(LinearLayout.HORIZONTAL);
        bottomRow.setGravity(Gravity.BOTTOM);

        LinearLayout statsCol = new LinearLayout(this);
        statsCol.setOrientation(LinearLayout.VERTICAL);

        if (!recentBook.isEmpty()) {
            TextView bookTv = new TextView(this);
            bookTv.setText("在读《" + recentBook + "》");
            bookTv.setTextColor(cInk);
            bookTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
            bookTv.setIncludeFontPadding(false);
            bookTv.setSingleLine(true);
            bookTv.setEllipsize(TextUtils.TruncateAt.END);
            statsCol.addView(bookTv);
        }

        StringBuilder meta = new StringBuilder();
        if (todaySec > 0) {
            meta.append("今日 ").append(DeviceModels.formatReadingSeconds(todaySec));
        }
        if (shelfCount > 0) {
            if (meta.length() > 0) meta.append(" · ");
            meta.append(shelfCount).append(" 本书");
        }
        if (meta.length() > 0) {
            TextView metaTv = new TextView(this);
            metaTv.setText(meta.toString());
            metaTv.setTextColor(cMuted);
            metaTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11.5f);
            metaTv.setIncludeFontPadding(false);
            metaTv.setSingleLine(true);
            metaTv.setEllipsize(TextUtils.TruncateAt.END);
            metaTv.setPadding(0, recentBook.isEmpty() ? 0 : dp(3), 0, 0);
            statsCol.addView(metaTv);
        }

        LinearLayout.LayoutParams scLp = new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f);
        scLp.setMarginEnd(dp(10));
        bottomRow.addView(statsCol, scLp);

        final TextView pill = new TextView(this);
        pill.setText(actionLabel);
        final boolean showPairStyle = isOnline && needPair;
        pill.setTextColor(showPairStyle ? cWarn : cPrimaryText);
        pill.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
        pill.setTypeface(Typeface.DEFAULT_BOLD);
        pill.setPadding(dp(14), dp(6), dp(14), dp(6));
        final int pillRipple = showPairStyle ? rippleColor : (isDarkTheme ? 0x26111827 : 0x33FFFFFF);
        pill.setBackground(makeRippleRoundedBg(
                showPairStyle ? warnSoft : cPrimary, Color.TRANSPARENT, pillRipple, dp(99)));
        pill.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                userInteractedHub = true;
                enterHubDevice(dev, bound, pill, actionLabel);
            }
        });
        bottomRow.addView(pill);
        info.addView(bottomRow);

        LinearLayout.LayoutParams infoLp = new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f);
        infoLp.topMargin = dp(2);
        heroRow.addView(info, infoLp);
        card.addView(heroRow, heroLp);
        card.setTag(pill);
        return card;
    }

    private LinearLayout makeBatteryIndicator(
            int level,
            boolean charging,
            float iconWdp,
            float iconHdp,
            float textSp,
            boolean boldText
    ) {
        int clamped = Math.max(0, Math.min(100, level));
        int dangerColor = isDarkTheme ? Color.parseColor("#F87171") : Color.parseColor("#DC2626");
        int fgColor;
        int strokeColor;
        int fillColor;
        int boltColor = isDarkTheme ? Color.parseColor("#0B0F17") : Color.WHITE;
        if (charging) {
            fgColor = cOk;
            strokeColor = cOk;
            fillColor = cOk;
        } else if (clamped <= 20) {
            fgColor = dangerColor;
            strokeColor = dangerColor;
            fillColor = dangerColor;
        } else {
            fgColor = cMuted;
            strokeColor = cMuted;
            fillColor = isDarkTheme ? Color.parseColor("#CBD5E1") : Color.parseColor("#475569");
        }

        LinearLayout row = new LinearLayout(this);
        row.setOrientation(LinearLayout.HORIZONTAL);
        row.setGravity(Gravity.CENTER_VERTICAL);

        MiniBatteryView icon = new MiniBatteryView(this);
        icon.configure(clamped, charging, strokeColor, fillColor, boltColor);
        float density = getResources().getDisplayMetrics().density;
        LinearLayout.LayoutParams iconLp = new LinearLayout.LayoutParams(
                Math.round(iconWdp * density), Math.round(iconHdp * density));
        iconLp.setMarginEnd(dp(4));
        row.addView(icon, iconLp);

        TextView pct = new TextView(this);
        pct.setText(clamped + "%");
        pct.setTextColor(fgColor);
        pct.setTextSize(TypedValue.COMPLEX_UNIT_SP, textSp);
        pct.setTypeface(boldText ? Typeface.DEFAULT_BOLD : Typeface.DEFAULT);
        pct.setIncludeFontPadding(false);
        pct.setSingleLine(true);
        row.addView(pct);
        return row;
    }

    private View makeSecondaryDeviceCardContent(
            final FrameLayout slot,
            final String devId,
            final DiscoveredDevice dev,
            final BoundDevice bound,
            boolean isDefault,
            boolean needPair,
            final String actionLabel,
            WallpaperLoad load
    ) {
        final boolean isOnline = dev != null;
        final String dispName = isOnline ? dev.displayName() : (bound != null ? bound.displayName() : "Kindle");
        final String family = isOnline ? dev.modelFamily : (bound != null ? bound.modelFamily : "");
        final String code = isOnline ? dev.modelCode : (bound != null ? bound.modelCode : "");
        final String model = isOnline ? dev.model : (bound != null ? bound.model : "");
        final String firmware = isOnline && !dev.firmware.isEmpty() ? dev.firmware : (bound != null ? bound.firmware : "");
        final String recentBook = isOnline ? dev.recentBookName : (bound != null ? bound.recentBookName : "");
        final long todaySec = isOnline ? dev.todaySec : (bound != null ? bound.todaySec : 0L);

        final int rippleColor = isDarkTheme ? 0x26FFFFFF : 0x140F172A;

        LinearLayout card = new LinearLayout(this);
        card.setOrientation(LinearLayout.HORIZONTAL);
        card.setGravity(Gravity.CENTER_VERTICAL);
        card.setPadding(dp(14), dp(12), dp(14), dp(12));

        final KindleSilhouetteView sil = new KindleSilhouetteView(this);
        Bitmap cachedWp = wallpaperCache != null ? wallpaperCache.getCachedSync(devId) : null;
        sil.configure(family, code, model, resolveDeviceShellColorId(devId),
                isDarkTheme, isOnline, !recentBook.isEmpty(), cachedWp);
        registerSilhouetteView(devId, sil);
        sil.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                userInteractedHub = true;
                openKindle3DInspect(devId, dev, bound, sil);
            }
        });
        if (dev != null && (load == WallpaperLoad.REFRESH || (load == WallpaperLoad.IF_MISSING && cachedWp == null))) {
            fetchWallpaperPreviewAsync(dev, bound);
        }
        LinearLayout.LayoutParams silLp = new LinearLayout.LayoutParams(dp(48), dp(66));
        silLp.setMarginEnd(dp(12));
        card.addView(sil, silLp);

        LinearLayout info = new LinearLayout(this);
        info.setOrientation(LinearLayout.VERTICAL);

        TextView nameTv = new TextView(this);
        String displayNameLine = dispName + (isOnline && bound == null ? " · 新发现" : (isDefault ? " · 默认" : ""));
        nameTv.setText(displayNameLine);
        nameTv.setTextColor(cInk);
        nameTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 15.5f);
        nameTv.setTypeface(Typeface.DEFAULT_BOLD);
        nameTv.setSingleLine(true);
        nameTv.setEllipsize(TextUtils.TruncateAt.END);
        info.addView(nameTv);


        String fwLabel = DeviceModels.formatFirmwareLabel(firmware);
        if (fwLabel.isEmpty() && !model.isEmpty()) {
            fwLabel = model;
        }
        StringBuilder subSb = new StringBuilder();
        if (!isOnline) {
            subSb.append("离线");
        }
        if (!fwLabel.isEmpty()) {
            if (subSb.length() > 0) subSb.append(" · ");
            subSb.append(fwLabel);
        }
        if (todaySec > 0) {
            if (subSb.length() > 0) subSb.append(" · ");
            subSb.append("今日 ").append(DeviceModels.formatReadingSeconds(todaySec));
        }
        if (isOnline && dev.batteryLevel >= 0) {
            LinearLayout subRow = new LinearLayout(this);
            subRow.setOrientation(LinearLayout.HORIZONTAL);
            subRow.setGravity(Gravity.CENTER_VERTICAL);
            LinearLayout.LayoutParams srLp = new LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
            srLp.topMargin = dp(3);

            subRow.addView(makeBatteryIndicator(dev.batteryLevel, dev.batteryCharging, 15f, 8.5f, 11.5f, false));
            if (subSb.length() > 0) {
                TextView subTv = new TextView(this);
                subTv.setText(" · " + subSb.toString());
                subTv.setTextColor(cMuted);
                subTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12);
                subTv.setIncludeFontPadding(false);
                subTv.setSingleLine(true);
                subTv.setEllipsize(TextUtils.TruncateAt.END);
                subRow.addView(subTv, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
            }
            info.addView(subRow, srLp);
        } else if (subSb.length() > 0) {
            TextView subTv = new TextView(this);
            subTv.setText(subSb.toString());
            subTv.setTextColor(cMuted);
            subTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12);
            subTv.setSingleLine(true);
            subTv.setEllipsize(TextUtils.TruncateAt.END);
            subTv.setPadding(0, dp(3), 0, 0);
            info.addView(subTv);
        }
        card.addView(info, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        final FrameLayout[] moreBtnRef = new FrameLayout[1];
        moreBtnRef[0] = makeBorderlessMoreButton(30, 20, cMuted, rippleColor, new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                userInteractedHub = true;
                showDevicePopoverMenu(moreBtnRef[0], dev, bound);
            }
        });
        slot.setOnLongClickListener(new View.OnLongClickListener() {
            @Override
            public boolean onLongClick(View v) {
                userInteractedHub = true;
                showDevicePopoverMenu(moreBtnRef[0], dev, bound);
                return true;
            }
        });
        LinearLayout.LayoutParams mLp = new LinearLayout.LayoutParams(dp(30), dp(30));
        mLp.setMarginStart(dp(8));
        card.addView(moreBtnRef[0], mLp);

        return card;
    }

    private void enterHubDevice(DiscoveredDevice online, BoundDevice saved, TextView pill, String label) {
        if (online != null) {
            connectToDiscovered(online, pill, label);
        } else if (saved != null) {
            openDeviceInWebView(savedTarget(saved), "", saved);
        }
    }

    private static DiscoveredDevice savedTarget(BoundDevice bound) {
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
        fallback.todaySec = bound.todaySec;
        fallback.recentBookName = bound.recentBookName;
        return fallback;
    }

    private void connectToDiscovered(final DiscoveredDevice dev) {
        connectToDiscovered(dev, null, null);
    }

    private void connectToDiscovered(final DiscoveredDevice dev, final TextView statusPill, final String idleLabel) {
        if (dev == null || dev.ip == null || dev.ip.trim().isEmpty()) {
            toast("未记录设备地址，请重新扫描或扫码");
            return;
        }
        if (statusPill != null) {
            statusPill.setText("连接中…");
        }
        final BoundDevice bound = store.findById(dev.deviceId);
        final String savedToken = bound != null ? bound.clientToken : "";
        bgExecutor.submit(new Runnable() {
            @Override
            public void run() {
                AuthCheckResult auth = KindleBoxApi.checkAuth(
                        dev, savedToken, resolvePhoneDeviceName(), store.getOrCreateClientKey());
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
                        if (!finalAuth.reachable) {
                            synchronized (onlineMap) {
                                onlineMap.remove(dev.deviceId);
                            }
                            if (statusPill != null && idleLabel != null) statusPill.setText(idleLabel);
                            renderHubList();
                            toast("无法连接 " + dev.displayName() + "，设备可能已离线");
                            return;
                        }
                        if (!finalAuth.requirePin || finalAuth.authenticated) {
                            store.upsertDiscovered(dev, true);
                            openDeviceInWebView(dev, finalTok);
                            return;
                        }
                        if (statusPill != null && idleLabel != null) statusPill.setText(idleLabel);
                        if (!savedToken.isEmpty()) {
                            store.clearClientToken(dev.deviceId);
                        }
                        showPinVerifyDialog(dev, null);
                    }
                });
            }
        });
    }

    private void openDeviceInWebView(DiscoveredDevice dev, String clientToken) {
        openDeviceInWebView(dev, clientToken, null);
    }

    private void openDeviceInWebView(DiscoveredDevice dev, String clientToken, BoundDevice offline) {
        final boolean markOnline = offline == null;
        stopActiveDeviceWatch();
        prepareWebView(offline);
        activeDevice = dev;
        activeBaseUrl = dev.baseUrl();
        if (markOnline) {
            store.upsertDiscovered(dev, true);
            configureDeviceCookies(clientToken);
        }

        webDevicePillText.setText(dev.displayName() + " ▾");
        activeProbeGeneration++;
        activeDeviceOnline = markOnline;
        activeProbeFailStreak = markOnline ? 0 : 2;
        updateWebNativeStatusDot(markOnline);
        webBridgeAcked = false;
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
            Bitmap cachedWp = wallpaperCache != null ? wallpaperCache.getCachedSync(dev.deviceId) : null;
            if (webView != null) webView.setAlpha(1f);
            portalTransition.startEnter(anchorRect, accentColor, isDarkTheme, cachedWp, null);
        } else {
            webContainer.setVisibility(View.VISIBLE);
            if (webView != null) webView.setAlpha(markOnline ? 0.35f : 1f);
        }

        if (webView instanceof OfflineBoxView local) {
            local.open();
        } else {
            offlineBoundDevice = null;
            webView.loadUrl(activeBaseUrl);
            startActiveDeviceWatch(false);
            triggerPendingReaderSync(dev, clientToken, false);
        }
    }

    private void configureDeviceCookies(String clientToken) {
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

    private void completeWebRevealIfPending() {
        if (!pendingWebReveal) return;
        pendingWebReveal = false;
        if (portalTransition != null) {
            portalTransition.notifyWebReady();
        }
        if (webContainer != null) {
            webContainer.setVisibility(View.VISIBLE);
            webContainer.setAlpha(1f);
        }
    }

    private void showHubView() {
        final DiscoveredDevice exitingDev = activeDevice;
        if (exitingDev != null && webView != null && !(webView instanceof OfflineBoxView) && webPageReady) {
            syncShellColorFromWebView(exitingDev);
        }
        activeDevice = null;
        activeProbeGeneration++;
        stopActiveDeviceWatch();
        webBridgeAcked = false;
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
            Bitmap cachedWp = (!devId.isEmpty() && wallpaperCache != null) ? wallpaperCache.getCachedSync(devId) : null;
            portalTransition.startExit(targetRect, accentColor, isDarkTheme, cachedWp, new Runnable() {
                @Override
                public void run() {
                    if (activeDevice == null) {
                        renderHubList();
                        if (!scanning) {
                            startDiscovery(false);
                        }
                    }
                }
            });
        } else {
            renderHubList();
            if (!scanning) {
                startDiscovery(false);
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

    private void startActiveDeviceWatch(boolean immediate) {
        if (webView instanceof OfflineBoxView) return;
        if (activeDevice == null || isFinishing() || isDestroyed()) return;
        uiHandler.removeCallbacks(activeProbeTask);
        if (immediate) {
            uiHandler.post(activeProbeTask);
        } else {
            scheduleNextActiveProbe(ACTIVE_PROBE_INTERVAL_MS);
        }
    }

    private void stopActiveDeviceWatch() {
        uiHandler.removeCallbacks(activeProbeTask);
    }

    private void scheduleNextActiveProbe(long delayMs) {
        uiHandler.removeCallbacks(activeProbeTask);
        if (activeDevice != null && !appWentBackground && !isFinishing() && !isDestroyed()) {
            uiHandler.postDelayed(activeProbeTask, delayMs);
        }
    }

    private void triggerActiveDeviceProbe() {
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

    private void updateWebNativeStatusDot(boolean online) {
        if (webStatusDot == null) return;
        GradientDrawable dotBg = new GradientDrawable();
        dotBg.setShape(GradientDrawable.OVAL);
        dotBg.setColor(online ? cOk : Color.parseColor("#EF4444"));
        webStatusDot.setBackground(dotBg);
    }

    private void pushWebConnectionState(boolean online) {
        if (webView instanceof OfflineBoxView) return;
        android.util.Log.i("LBNative", "pushWebConnectionState online=" + online + " pageReady=" + webPageReady);
        if (webView == null || !webPageReady) return;
        final String js;
        if (online) {
            js = "(function(){try{"
                    + "if(typeof refreshStatus==='function'){refreshStatus(2000);}"
                    + "if(typeof startPolling==='function'){startPolling();}"
                    + "}catch(_){}})();";
        } else {
            js = "(function(){try{"
                    + "if(typeof S==='object'&&S&&S.restarting)return;"
                    + "if(typeof S==='object'&&S){S.online=false;S.statusFailStreak=2;}"
                    + "var dot=document.getElementById('connDot');"
                    + "if(dot){dot.classList.remove('warn');dot.classList.add('offline');}"
                    + "var txt=document.getElementById('connText');"
                    + "if(txt){txt.textContent='离线';}"
                    + "var b=document.getElementById('offlineBanner');"
                    + "if(b){"
                    + "var bt=document.getElementById('offlineBannerText');"
                    + "if(bt){bt.textContent='与 Kindle 连接已断开';}"
                    + "b.classList.add('is-open');"
                    + "}"
                    + "}catch(_){}})();";
        }
        webView.evaluateJavascript(js, null);
    }

    private void registerNetworkCallback() {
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

    private void unregisterNetworkCallback() {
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

    private void onSystemNetworkChanged() {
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

    private final class CompanionBridge {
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
                        sessionShellColors.put(cur.deviceId, cid);
                        store.updateShellColor(cur.deviceId, cid);
                        renderHubList();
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
        public void onWebDownloadFailed(final String reason) {
            runOnUiThread(new Runnable() {
                @Override
                public void run() {
                    String msg = (reason != null && !reason.trim().isEmpty()) ? reason.trim() : "未知错误";
                    toastErr("保存失败：" + msg);
                }
            });
        }

        @JavascriptInterface
        public String getLocalReaderStateJson() {
            DiscoveredDevice cur = activeDevice;
            if (cur == null || cur.deviceId == null) return "{\"books\":{}}";
            return getLibraryStore().buildOfflineLibraryJson(cur.deviceId);
        }

        @JavascriptInterface
        public void openLocalReader(final String bookId) {
            if (bookId == null || bookId.trim().isEmpty()) return;
            final String bid = bookId.trim();
            final DiscoveredDevice cur = activeDevice;
            if (cur == null) return;
            final String devId = cur.deviceId != null ? cur.deviceId : "";
            final BoundDevice bound = store != null && !devId.isEmpty() ? store.findById(devId) : null;
            final String tok = bound != null && bound.clientToken != null ? bound.clientToken : "";
            if (getLibraryStore().getBookFileIfPresent(devId, bid) != null) {
                runOnUiThread(() -> launchLocalReader(devId, bid, cur, tok));
                return;
            }
            runOnUiThread(() -> toastOk("正在缓存书籍到手机…"));
            bgExecutor.submit(() -> {
                try {
                    ReaderSyncManager.CacheResult res = getReaderSyncManager().cacheBookFromKindle(cur, tok, bid);
                    runOnUiThread(() -> {
                        if (res.ok) {
                            if (webView != null) {
                                webView.evaluateJavascript("window.onLocalReaderStateChanged && window.onLocalReaderStateChanged();", null);
                            }
                            launchLocalReader(devId, bid, cur, tok);
                        } else {
                            toastErr(res.error.isEmpty() ? "缓存书籍失败" : res.error);
                        }
                    });
                } catch (Throwable t) {
                    final String msg = t.getMessage() != null && !t.getMessage().isEmpty() ? t.getMessage() : t.getClass().getSimpleName();
                    runOnUiThread(() -> toastErr("缓存书籍失败：" + msg));
                }
            });
        }

        @JavascriptInterface
        public void cacheBookForOffline(final String bookId) {
            if (bookId == null || bookId.trim().isEmpty()) return;
            final String bid = bookId.trim();
            final DiscoveredDevice cur = activeDevice;
            if (cur == null) return;
            final BoundDevice bound = store != null ? store.findById(cur.deviceId) : null;
            final String tok = bound != null && bound.clientToken != null ? bound.clientToken : "";
            runOnUiThread(() -> toastOk("正在缓存书籍到手机…"));
            bgExecutor.submit(() -> {
                ReaderSyncManager.CacheResult res = getReaderSyncManager().cacheBookFromKindle(cur, tok, bid);
                runOnUiThread(() -> {
                    if (res.ok) {
                        toastOk("已缓存，离线也可阅读");
                        if (webView != null) {
                            webView.evaluateJavascript("window.onLocalReaderStateChanged && window.onLocalReaderStateChanged();", null);
                        }
                    } else {
                        toastErr(res.error.isEmpty() ? "缓存失败" : res.error);
                    }
                });
            });
        }

        @JavascriptInterface
        public void deleteCachedBook(final String bookId) {
            if (bookId == null || bookId.trim().isEmpty()) return;
            final DiscoveredDevice cur = activeDevice;
            if (cur == null || cur.deviceId == null) return;
            final String devId = cur.deviceId;
            final String bid = bookId.trim();
            bgExecutor.submit(() -> {
                boolean ok = getLibraryStore().deleteCachedBook(devId, bid);
                runOnUiThread(() -> {
                    if (ok) toastOk("已清理本地缓存");
                    else toastErr("清理缓存失败");
                    if (webView != null && !(webView instanceof OfflineBoxView)) {
                        webView.evaluateJavascript("window.onLocalReaderStateChanged && window.onLocalReaderStateChanged();", null);
                    }
                });
            });
        }

        @JavascriptInterface
        public void deleteCachedFont(final String fontName) {
            if (fontName == null || fontName.trim().isEmpty()) return;
            final String fn = fontName.trim();
            bgExecutor.submit(() -> {
                boolean ok = getLibraryStore().deleteCachedFont(fn);
                runOnUiThread(() -> {
                    if (ok) toastOk("已清理离线字体");
                    else toastErr("清理字体失败");
                    if (webView != null && !(webView instanceof OfflineBoxView)) {
                        webView.evaluateJavascript("window.onLocalReaderStateChanged && window.onLocalReaderStateChanged();", null);
                    }
                });
            });
        }

        @JavascriptInterface
        public void syncLocalReaderNow() {
            final DiscoveredDevice cur = activeDevice;
            if (cur == null) return;
            final BoundDevice bound = store != null ? store.findById(cur.deviceId) : null;
            final String tok = bound != null && bound.clientToken != null ? bound.clientToken : "";
            triggerPendingReaderSync(cur, tok, true);
        }

        @JavascriptInterface
        public void notifyRecentLocalBook(final String bookId) {
            if (bookId == null || bookId.trim().isEmpty()) return;
            final DiscoveredDevice cur = activeDevice;
            if (cur == null) return;
            final String key = cur.deviceId + "|" + bookId.trim();
            if (!autoPrecachedKeys.add(key)) return;
            final BoundDevice bound = store != null ? store.findById(cur.deviceId) : null;
            final String tok = bound != null && bound.clientToken != null ? bound.clientToken : "";
            bgExecutor.submit(() -> {
                // The home shelf owns automatic downloads. The old recent-book
                // callback may only refresh an existing local copy.
                getReaderSyncManager().refreshCachedRecentBook(cur, tok, bookId.trim());
                runOnUiThread(() -> {
                    if (webView != null && !(webView instanceof OfflineBoxView)) {
                        webView.evaluateJavascript("window.onLocalReaderStateChanged && window.onLocalReaderStateChanged();", null);
                    }
                });
            });
        }
    }

    private BoundDevice offlineBoundDevice = null;

    private synchronized LocalLibraryStore getLibraryStore() {
        if (libraryStore == null) {
            libraryStore = LocalLibraryStore.shared(getApplicationContext());
        }
        return libraryStore;
    }

    private ReaderSyncManager getReaderSyncManager() {
        String key = store != null ? store.getOrCreateClientKey() : "android-reader";
        return new ReaderSyncManager(getLibraryStore(), key, resolvePhoneDeviceName());
    }

    private void launchLocalReader(String deviceId, String bookId, DiscoveredDevice onlineDev, String token) {
        Intent it = new Intent(this, ReaderActivity.class);
        it.putExtra(ReaderActivity.EXTRA_DEVICE_ID, deviceId);
        it.putExtra(ReaderActivity.EXTRA_BOOK_ID, bookId);
        it.putExtra(ReaderActivity.EXTRA_ONLINE, onlineDev != null);
        if (onlineDev != null) {
            it.putExtra(ReaderActivity.EXTRA_DEVICE_IP, onlineDev.ip);
            it.putExtra(ReaderActivity.EXTRA_DEVICE_PORT, onlineDev.port);
            it.putExtra(ReaderActivity.EXTRA_DEVICE_NAME, onlineDev.displayName());
        }
        if (token != null && !token.isEmpty()) {
            it.putExtra(ReaderActivity.EXTRA_CLIENT_TOKEN, token);
        }
        try {
            awaitingInternalActivityResult = true;
            startActivityForResult(it, REQ_LOCAL_READER);
            overridePendingTransition(R.anim.remote_enter, R.anim.remote_parent_out);
        } catch (Throwable t) {
            awaitingInternalActivityResult = false;
            shelfReaderDevice = null;
            toastErr("无法打开阅读器：" + t.getClass().getSimpleName());
        }
    }

    private void reconnectOfflineDevice(final BoundDevice target) {
        if (target == null || !offlineReconnectInFlight.compareAndSet(false, true)) {
            notifyOfflineReconnectFailed();
            return;
        }
        final String targetId = target.deviceId != null ? target.deviceId : "";
        final AtomicBoolean switched = new AtomicBoolean(false);
        bgExecutor.submit(() -> {
            try {
                // 1. Fast direct probe against the last known IP.
                if (target.lastIp != null && !target.lastIp.trim().isEmpty()) {
                    try {
                        DiscoveredDevice probed = KindleBoxApi.probeInfo(target.lastIp.trim(), target.port > 0 ? target.port : 9527, 1200);
                        if (probed != null && (targetId.isEmpty() || targetId.equals(probed.deviceId))) {
                            if (switched.compareAndSet(false, true)) {
                                switchOfflineToLive(targetId, probed);
                            }
                            return;
                        }
                    } catch (Throwable ignored) {
                    }
                }
                // 2. Fall back to short LAN discovery if the Kindle IP changed.
                Map<String, DiscoveredDevice> map = LanDiscoveryEngine.discoverAll(
                        MainActivity.this,
                        Collections.singletonList(target),
                        dev -> {
                            if (dev != null && !targetId.isEmpty() && targetId.equals(dev.deviceId)
                                    && switched.compareAndSet(false, true)) {
                                switchOfflineToLive(targetId, dev);
                            }
                        });
                if (!switched.get() && !targetId.isEmpty()) {
                    DiscoveredDevice dev = map.get(targetId);
                    if (dev != null && switched.compareAndSet(false, true)) {
                        switchOfflineToLive(targetId, dev);
                    }
                }
            } finally {
                offlineReconnectInFlight.set(false);
                if (!switched.get()) {
                    notifyOfflineReconnectFailed();
                }
            }
        });
    }

    private void switchOfflineToLive(final String targetId, final DiscoveredDevice found) {
        runOnUiThread(() -> {
            if (isFinishing() || isDestroyed() || !(webView instanceof OfflineBoxView)
                    || offlineBoundDevice == null || !targetId.equals(offlineBoundDevice.deviceId)) {
                return;
            }
            synchronized (onlineMap) {
                onlineMap.put(found.deviceId, found);
            }
            if (store != null) {
                store.upsertDiscovered(found, true);
            }
            BoundDevice latest = store != null ? store.findById(found.deviceId) : null;
            String tok = latest != null && latest.clientToken != null ? latest.clientToken : "";
            openDeviceInWebView(found, tok);
            toastOk("已重新连接 " + found.displayName());
        });
    }

    private void notifyOfflineReconnectFailed() {
        runOnUiThread(() -> {
            if (!isFinishing() && !isDestroyed() && webView instanceof OfflineBoxView) {
                webView.evaluateJavascript("window.__onOfflineReconnectResult && window.__onOfflineReconnectResult(false);", null);
            }
        });
    }

    private void refreshDeviceReadingTime(String id, String day, long seconds) {
        if (isFinishing() || isDestroyed() || removedDeviceIds.contains(id)) return;
        long today = store.addConfirmedToday(id, day, seconds);
        if (today < 0) return;
        synchronized (onlineMap) {
            DiscoveredDevice online = onlineMap.get(id);
            if (online != null) online.todaySec = today;
        }
        if (activeDevice != null && id.equals(activeDevice.deviceId)) activeDevice.todaySec = today;
        HubDeviceEntry entry = renderedHubEntries.get(id);
        FrameLayout slot = hubCardSlots.get(id);
        if (entry == null || slot == null) return;
        if (entry.bound != null) entry.bound.todaySec = today;
        if (entry.onlineDev != null) entry.onlineDev.todaySec = today;
        // Rebind just this card without discovery, battery or wallpaper requests.
        populateHubCardSlot(slot, entry, id.equals(renderedExpandedDeviceId), WallpaperLoad.NONE);
    }

    private void syncReaderBookAfterExit(final DiscoveredDevice dev, final String token, final String bookId) {
        if (dev == null || bookId == null || bookId.isEmpty()) return;
        bgExecutor.submit(() -> {
            LocalLibraryStore ls = getLibraryStore();
            ReaderModels.CachedBookMeta meta = ls.getBookMeta(dev.deviceId, bookId);
            if (meta == null) return;
            boolean dirtyPos = meta.progressDirty && meta.localProgress != null && !meta.localProgress.samePosition(meta.baseProgress);
            boolean dirtyTime = ls.hasDirtyReadingTime(dev.deviceId, bookId);
            if (!dirtyPos && !meta.annotationsDirty && !dirtyTime) {
                return;
            }
            ReaderModels.SyncResult res = getReaderSyncManager().syncBookWithKindle(dev, token, bookId, null, true);
            runOnUiThread(() -> {
                if (isFinishing() || isDestroyed()) return;
                if (res.ok) {
                    if (shelfHome != null && shelfHome.isReading()) shelfHome.discoveryComplete();
                    final String msg;
                    if (res.legadoRunning && (res.message.contains("书架") || res.message.contains("重进"))) {
                        msg = "已同步，Kindle 退回书架重进生效";
                    } else if (!res.message.isEmpty()) {
                        msg = res.message;
                    } else {
                        msg = "已同步最新进度";
                    }
                    toastOk(msg);
                    if (webView != null && !(webView instanceof OfflineBoxView)) {
                        webView.evaluateJavascript("window.onLocalReaderStateChanged && window.onLocalReaderStateChanged();", null);
                    }
                } else if (res.conflict != null) {
                    toastWarn("两端均有新进度，下次阅读或点同步可选择");
                } else if (res.unreachable) {
                    toastWarn(res.message.isEmpty() ? "Kindle 当前离线，进度已暂存本地" : res.message);
                } else if (!res.message.isEmpty()) {
                    toastErr(res.message);
                }
            });
        });
    }

    private void triggerPendingReaderSync(final DiscoveredDevice dev, final String token, final boolean interactive) {
        if (dev == null) return;
        bgExecutor.submit(() -> {
            List<ReaderModels.SyncResult> results = getReaderSyncManager().syncAllPending(dev, token);
            for (final ReaderModels.SyncResult r : results) {
                if (r.conflict != null) {
                    if (interactive) {
                        runOnUiThread(() -> showSyncConflictDialog(dev, token, r.conflict));
                        return;
                    }
                    // Defer conflict resolution until the user actually opens the book to read.
                    continue;
                }
                if (!r.ok && r.legadoRunning) {
                    if (interactive) {
                        runOnUiThread(() -> toastErr("Kindle 正在运行开源阅读，请退出后再同步手机进度"));
                        return;
                    }
                    continue;
                }
            }
            long totalDelta = 0;
            boolean anyOk = false;
            boolean anyLegadoRunning = false;
            for (ReaderModels.SyncResult r : results) {
                if (r.ok) {
                    anyOk = true;
                    if (r.legadoRunning) anyLegadoRunning = true;
                    totalDelta += r.readingTimeDeltaSec;
                }
            }
            if (anyOk && (totalDelta > 0 || interactive)) {
                final String msg = anyLegadoRunning ? "已同步，Kindle 退回书架重进生效" : "已同步最新进度";
                runOnUiThread(() -> {
                    toastOk(msg);
                    if (webView != null && !(webView instanceof OfflineBoxView)) {
                        webView.evaluateJavascript("window.onLocalReaderStateChanged && window.onLocalReaderStateChanged();", null);
                    }
                });
            }
        });
    }

    private void showSyncConflictDialog(final DiscoveredDevice dev, final String token, final ReaderModels.SyncConflict c) {
        if (isFinishing() || isDestroyed()) return;
        final Dialog dlg = new Dialog(this);
        dlg.requestWindowFeature(Window.FEATURE_NO_TITLE);
        dlg.setCancelable(true);
        dlg.setCanceledOnTouchOutside(true);

        LinearLayout card = new LinearLayout(this);
        card.setOrientation(LinearLayout.VERTICAL);
        card.setPadding(dp(20), dp(20), dp(20), dp(16));
        GradientDrawable cardBg = new GradientDrawable();
        cardBg.setColor(cCard);
        cardBg.setCornerRadius(dp(20));
        cardBg.setStroke(dp(1), cBorder);
        card.setBackground(cardBg);

        TextView title = new TextView(this);
        title.setText("发现双端进度更新");
        title.setTextColor(cInk);
        title.setTextSize(TypedValue.COMPLEX_UNIT_SP, 17);
        title.setTypeface(Typeface.DEFAULT_BOLD);
        card.addView(title);

        TextView bookSub = new TextView(this);
        bookSub.setText("《" + c.bookName + "》 · 双端划线与阅读时长都会保留");
        bookSub.setTextColor(cMuted);
        bookSub.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
        bookSub.setPadding(0, dp(5), 0, dp(14));
        bookSub.setLineSpacing(dp(2), 1.0f);
        card.addView(bookSub);

        String localText = formatConflictMeta(c.localChapterTitle, "当前章", c.localPct, c.localChapterPct);
        String remoteText = formatConflictMeta(c.remoteChapterTitle, "当前章", c.remotePct, c.remoteChapterPct);
        String localQuote = c.localProgress != null ? c.localProgress.context.trim() : "";
        String remoteQuote = c.remoteProgress != null ? c.remoteProgress.context.trim() : "";

        View localCard = buildConflictOptionCard("保留手机进度", "手机", localText, localQuote, true, () -> {
            dlg.dismiss();
            bgExecutor.submit(() -> {
                ReaderModels.SyncResult res = getReaderSyncManager().syncBookWithKindle(dev, token, c.bookId, "local");
                runOnUiThread(() -> {
                    if (res.ok) {
                        String msg = res.legadoRunning
                                ? (res.message.isEmpty() ? "已将手机进度同步到 Kindle（若正在正文页请先退回书架再点一次同步）" : res.message)
                                : "已将手机进度同步到 Kindle";
                        toastOk(msg);
                        if (webView != null && !(webView instanceof OfflineBoxView)) {
                            webView.evaluateJavascript("window.onLocalReaderStateChanged && window.onLocalReaderStateChanged();", null);
                        }
                    } else {
                        toastErr(res.message);
                    }
                });
            });
        });
        LinearLayout.LayoutParams lLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        lLp.bottomMargin = dp(10);
        card.addView(localCard, lLp);

        View remoteCard = buildConflictOptionCard("使用 Kindle 进度", "Kindle", remoteText, remoteQuote, false, () -> {
            dlg.dismiss();
            bgExecutor.submit(() -> {
                ReaderModels.SyncResult res = getReaderSyncManager().syncBookWithKindle(dev, token, c.bookId, "remote");
                runOnUiThread(() -> {
                    if (res.ok) {
                        toastOk("已同步 Kindle 最新进度");
                        if (webView != null && !(webView instanceof OfflineBoxView)) {
                            webView.evaluateJavascript("window.onLocalReaderStateChanged && window.onLocalReaderStateChanged();", null);
                        }
                    } else {
                        toastErr(res.message);
                    }
                });
            });
        });
        LinearLayout.LayoutParams rLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        rLp.bottomMargin = dp(14);
        card.addView(remoteCard, rLp);

        TextView laterBtn = new TextView(this);
        laterBtn.setText("稍后处理");
        laterBtn.setTextColor(cMuted);
        laterBtn.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13.5f);
        laterBtn.setGravity(Gravity.CENTER);
        laterBtn.setPadding(0, dp(10), 0, dp(10));
        GradientDrawable laterBg = new GradientDrawable();
        laterBg.setColor(cSurface);
        laterBg.setCornerRadius(dp(12));
        laterBtn.setBackground(laterBg);
        laterBtn.setOnClickListener(v -> dlg.dismiss());
        card.addView(laterBtn, new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));

        FrameLayout wrap = new FrameLayout(this);
        wrap.setPadding(dp(20), 0, dp(20), 0);
        wrap.addView(card, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));
        dlg.setContentView(wrap);
        Window win = dlg.getWindow();
        if (win != null) {
            win.setBackgroundDrawable(new ColorDrawable(Color.TRANSPARENT));
            win.setLayout(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
            win.setGravity(Gravity.CENTER);
        }
        dlg.show();
    }

    private static String formatConflictMeta(String title, String fallback, int bookPct, int chapterPct) {
        String base = (title == null || title.isEmpty() ? fallback : title) + " · " + bookPct + "%";
        return chapterPct >= 0 ? base + "（本章 " + chapterPct + "%）" : base;
    }

    private View buildConflictOptionCard(String heading, String tag, String detail, String quote, boolean accent, Runnable onClick) {
        LinearLayout row = new LinearLayout(this);
        row.setOrientation(LinearLayout.VERTICAL);
        row.setPadding(dp(14), dp(12), dp(14), dp(12));
        GradientDrawable bg = new GradientDrawable();
        bg.setColor(accent ? (isDarkTheme ? Color.parseColor("#132A1C") : Color.parseColor("#EEF8F1")) : cSurface);
        bg.setCornerRadius(dp(14));
        bg.setStroke(dp(1), accent ? cOk : cBorder);
        row.setBackground(new RippleDrawable(
                ColorStateList.valueOf(isDarkTheme ? Color.parseColor("#22FFFFFF") : Color.parseColor("#14000000")),
                bg, null));
        row.setClickable(true);
        row.setFocusable(true);
        row.setOnClickListener(v -> onClick.run());

        LinearLayout top = new LinearLayout(this);
        top.setOrientation(LinearLayout.HORIZONTAL);
        top.setGravity(Gravity.CENTER_VERTICAL);

        TextView head = new TextView(this);
        head.setText(heading);
        head.setTextColor(accent ? cOk : cInk);
        head.setTextSize(TypedValue.COMPLEX_UNIT_SP, 14.5f);
        head.setTypeface(Typeface.DEFAULT_BOLD);
        top.addView(head, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        TextView pill = new TextView(this);
        pill.setText(tag);
        pill.setTextColor(accent ? cOk : cMuted);
        pill.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11f);
        pill.setPadding(dp(8), dp(2), dp(8), dp(2));
        GradientDrawable pillBg = new GradientDrawable();
        pillBg.setColor(accent ? (isDarkTheme ? Color.parseColor("#1F3F2B") : Color.parseColor("#DCF2E3")) : cCard);
        pillBg.setCornerRadius(dp(999));
        pill.setBackground(pillBg);
        top.addView(pill);

        row.addView(top);

        TextView sub = new TextView(this);
        sub.setText(detail);
        sub.setTextColor(cMuted);
        sub.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
        sub.setSingleLine(true);
        sub.setEllipsize(android.text.TextUtils.TruncateAt.END);
        sub.setPadding(0, dp(4), 0, 0);
        row.addView(sub);

        if (quote != null && !quote.isEmpty()) {
            LinearLayout quoteRow = new LinearLayout(this);
            quoteRow.setOrientation(LinearLayout.HORIZONTAL);
            quoteRow.setGravity(Gravity.CENTER_VERTICAL);
            LinearLayout.LayoutParams qrLp = new LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
            qrLp.topMargin = dp(5);

            View bar = new View(this);
            bar.setBackgroundColor(accent ? cOk : cBorder);
            LinearLayout.LayoutParams barLp = new LinearLayout.LayoutParams(dp(2), dp(13));
            barLp.rightMargin = dp(6);
            quoteRow.addView(bar, barLp);

            TextView qt = new TextView(this);
            qt.setText("“" + quote + "”");
            qt.setTextColor(cMuted);
            qt.setAlpha(0.9f);
            qt.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12f);
            qt.setSingleLine(true);
            qt.setEllipsize(TextUtils.TruncateAt.END);
            quoteRow.addView(qt, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

            row.addView(quoteRow, qrLp);
        }
        return row;
    }

    private void saveDataUrlInBackground(final String dataUrl, final String rawFileName, final String rawMimeType) {
        bgExecutor.submit(new Runnable() {
            @Override
            public void run() {
                try {
                    WebDownloadHelper.DecodedDataUrl decoded = WebDownloadHelper.decodeDataUrl(dataUrl);
                    String chosenMime = (rawMimeType != null && !rawMimeType.trim().isEmpty())
                            ? rawMimeType
                            : decoded.mimeType;
                    final String finalName = WebDownloadHelper.extractFileName(
                            "", "filename=\"" + rawFileName + "\"", chosenMime);
                    final String finalMime = WebDownloadHelper.normalizeMimeType(finalName, chosenMime);
                    final boolean isImage = saveBytesToDeviceStorage(decoded.bytes, finalName, finalMime);
                    runOnUiThread(new Runnable() {
                        @Override
                        public void run() {
                            if (isImage) {
                                toastOk("已保存到相册：" + finalName);
                            } else {
                                toastOk("已保存到下载：" + finalName);
                            }
                        }
                    });
                } catch (final Exception e) {
                    runOnUiThread(new Runnable() {
                        @Override
                        public void run() {
                            String msg = e.getMessage() != null ? e.getMessage() : "写入失败";
                            toastErr("保存失败：" + msg);
                        }
                    });
                }
            }
        });
    }

    private boolean saveBytesToDeviceStorage(byte[] bytes, String fileName, String mimeType) throws Exception {
        boolean isImage = WebDownloadHelper.isImageDownload(fileName, mimeType);
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            ContentValues values = new ContentValues();
            values.put(MediaStore.MediaColumns.DISPLAY_NAME, fileName);
            values.put(MediaStore.MediaColumns.MIME_TYPE, mimeType);
            values.put(MediaStore.MediaColumns.RELATIVE_PATH,
                    (isImage ? Environment.DIRECTORY_PICTURES : Environment.DIRECTORY_DOWNLOADS) + "/LegadoBox");
            values.put(MediaStore.MediaColumns.IS_PENDING, 1);
            Uri collection = isImage
                    ? MediaStore.Images.Media.EXTERNAL_CONTENT_URI
                    : MediaStore.Downloads.EXTERNAL_CONTENT_URI;
            Uri itemUri = getContentResolver().insert(collection, values);
            if (itemUri == null) {
                throw new IllegalStateException("无法创建系统媒体文件");
            }
            try {
                try (OutputStream out = getContentResolver().openOutputStream(itemUri)) {
                    if (out == null) {
                        throw new IllegalStateException("无法打开输出流");
                    }
                    out.write(bytes);
                    out.flush();
                }
                ContentValues done = new ContentValues();
                done.put(MediaStore.MediaColumns.IS_PENDING, 0);
                getContentResolver().update(itemUri, done, null, null);
            } catch (Exception e) {
                getContentResolver().delete(itemUri, null, null);
                throw e;
            }
            return isImage;
        }

        String dirType = isImage ? Environment.DIRECTORY_PICTURES : Environment.DIRECTORY_DOWNLOADS;
        File baseDir = Environment.getExternalStoragePublicDirectory(dirType);
        File targetDir = new File(baseDir, "LegadoBox");
        if (!targetDir.exists() && !targetDir.mkdirs()) {
            File appDir = getExternalFilesDir(dirType);
            if (appDir == null) {
                throw new IllegalStateException("存储目录不可用");
            }
            targetDir = new File(appDir, "LegadoBox");
            if (!targetDir.exists() && !targetDir.mkdirs()) {
                throw new IllegalStateException("无法创建保存目录");
            }
        }
        File outFile = new File(targetDir, fileName);
        if (outFile.exists()) {
            int dot = fileName.lastIndexOf('.');
            String stem = dot > 0 ? fileName.substring(0, dot) : fileName;
            String ext = dot > 0 ? fileName.substring(dot) : "";
            outFile = new File(targetDir, stem + "-" + System.currentTimeMillis() + ext);
        }
        try (FileOutputStream fos = new FileOutputStream(outFile)) {
            fos.write(bytes);
            fos.flush();
        }
        if (isImage) {
            MediaScannerConnection.scanFile(
                    getApplicationContext(),
                    new String[]{outFile.getAbsolutePath()},
                    new String[]{mimeType},
                    null
            );
        }
        return isImage;
    }

    private void updateHubRemoteActiveDotVisibility() {
        if (hubRemoteIcon != null) {
            hubRemoteIcon.setIconColor(cInk);
        }
        if (hubRemoteActiveDot != null) {
            hubRemoteActiveDot.setVisibility(RemotePrefs.isBgActive(this) ? View.VISIBLE : View.GONE);
        }
    }

    private void openRemoteTurnPage() {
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

    private int resolveDeviceAccentColor(DiscoveredDevice dev) {
        if (dev == null) return cOk;
        String profile = KindleShellPalette.resolveProfileId(dev.modelFamily, dev.modelCode, dev.model);
        ShellColor sc = KindleShellPalette.resolveColor(profile, resolveDeviceShellColorId(dev.deviceId));
        return sc != null ? sc.mid : cOk;
    }

    private String resolveDeviceShellColorId(String deviceId) {
        if (deviceId == null || deviceId.isEmpty()) return "";
        String mem = sessionShellColors.get(deviceId);
        if (mem != null && !mem.isEmpty()) return mem;
        BoundDevice b = store.findById(deviceId);
        return b != null ? b.shellColorId : "";
    }

    private void pushShellColorToWebView(final DiscoveredDevice dev, final String colorId) {
        if (webView == null || dev == null || colorId == null || colorId.isEmpty()) return;
        final String profileId = KindleShellPalette.resolveProfileId(dev.modelFamily, dev.modelCode, dev.model);
        String safeProfile = profileId.replace("'", "");
        String safeColor = colorId.replace("'", "");
        String js = "try{var k='kd_shell_appearance_v1',o=JSON.parse(localStorage.getItem(k)||'{}');"
                + "if(!o||typeof o!=='object')o={};"
                + "if(!o.byProfile||typeof o.byProfile!=='object')o.byProfile={};"
                + "var p=o.byProfile['" + safeProfile + "']||{};p.colorId='" + safeColor + "';"
                + "o.byProfile['" + safeProfile + "']=p;localStorage.setItem(k,JSON.stringify(o));"
                + "if(typeof renderWallpaperShowcase==='function')renderWallpaperShowcase(false);"
                + "}catch(e){}";
        webView.evaluateJavascript(js, null);
    }

    private void syncShellColorFromWebView(final DiscoveredDevice dev) {
        if (webView == null || dev == null || dev.deviceId.isEmpty()) return;
        final String devId = dev.deviceId;
        final String profileId = KindleShellPalette.resolveProfileId(dev.modelFamily, dev.modelCode, dev.model);
        webView.evaluateJavascript("try{localStorage.getItem('kd_shell_appearance_v1')}catch(e){''}", new ValueCallback<String>() {
            @Override
            public void onReceiveValue(String value) {
                if (value == null || value.isEmpty() || "null".equals(value)) return;
                String unquoted = value;
                try {
                    Object parsed = new org.json.JSONTokener(value).nextValue();
                    if (parsed instanceof String) {
                        unquoted = (String) parsed;
                    }
                } catch (Exception ignored) {
                }
                String cid = KindleShellPalette.extractColorIdFromWebAppearanceJson(unquoted, profileId);
                if (!cid.isEmpty() && !cid.equals(resolveDeviceShellColorId(devId))) {
                    sessionShellColors.put(devId, cid);
                    store.updateShellColor(devId, cid);
                    if (portalTransition == null || !portalTransition.isAnimating()) {
                        renderHubList();
                    }
                }
            }
        });
    }

    private void cleanupBatchTempZip() {
        if (activeBatchTempZip != null) {
            if (activeBatchTempZip.exists()) {
                //noinspection ResultOfMethodCallIgnored
                activeBatchTempZip.delete();
            }
            activeBatchTempZip = null;
        }
    }

    private void initAppSelfUpdateAutoCheck() {
        final AppUpdateCheckResult cached = AppSelfUpdateManager.loadCachedResult(this);
        if (cached != null) {
            cachedAppUpdate = cached;
            updateHubUpdateDotVisibility();
        }
        if (!AppSelfUpdateManager.shouldAutoCheckNow(this)) {
            return;
        }
        if (!appUpdateCheckInFlight.compareAndSet(false, true)) {
            return;
        }
        bgExecutor.submit(new Runnable() {
            @Override
            public void run() {
                try {
                    final AppUpdateCheckResult res = AppSelfUpdateManager.checkForUpdate(
                            MainActivity.this,
                            AppSelfUpdateManager.getInstalledVersionName(MainActivity.this),
                            true
                    );
                    if (res != null && res.ok) {
                        cachedAppUpdate = res;
                        runOnUiThread(new Runnable() {
                            @Override
                            public void run() {
                                updateHubUpdateDotVisibility();
                            }
                        });
                    }
                } finally {
                    appUpdateCheckInFlight.set(false);
                }
            }
        });
    }

    private void updateHubUpdateDotVisibility() {
        if (hubUpdateDot == null) return;
        AppUpdateCheckResult res = cachedAppUpdate;
        boolean show = res != null && res.ok && res.hasUpdate;
        hubUpdateDot.setVisibility(show ? View.VISIBLE : View.GONE);
    }

    private void launchApkInstaller(final File apkFile) {
        if (apkFile == null || !apkFile.exists()) {
            toastErr("安装包文件不存在");
            return;
        }
        if (!AppSelfUpdateManager.isValidApkArchive(apkFile)) {
            AppSelfUpdateManager.clearCachedApk(this);
            toastErr("安装包缓存损坏，请重新点击更新");
            return;
        }
        if (!AppSelfUpdateManager.canRequestPackageInstalls(this)) {
            pendingApkInstallFile = apkFile;
            AppSelfUpdateManager.savePendingInstallPath(this, apkFile.getAbsolutePath());
            awaitingInternalActivityResult = true;
            try {
                startActivityForResult(AppSelfUpdateManager.buildUnknownSourcesIntent(this), REQ_UNKNOWN_APP_SOURCES);
                toastWarn("请允许「安装未知应用」权限以完成更新");
            } catch (Exception e) {
                awaitingInternalActivityResult = false;
                pendingApkInstallFile = null;
                AppSelfUpdateManager.clearPendingInstallPath(this);
                toastErr("无法打开安装授权页面：" + e.getMessage());
            }
            return;
        }
        AppSelfUpdateManager.clearPendingInstallPath(this);
        bgExecutor.submit(new Runnable() {
            @Override
            public void run() {
                try {
                    AppSelfUpdateManager.installApkViaSession(MainActivity.this, apkFile);
                } catch (Exception e) {
                    runOnUiThread(new Runnable() {
                        @Override
                        public void run() {
                            try {
                                startActivity(AppSelfUpdateManager.buildInstallIntent(MainActivity.this, apkFile));
                            } catch (Exception ex) {
                                toastErr("无法启动系统安装程序：" + ex.getMessage());
                            }
                        }
                    });
                }
            }
        });
    }

    private void showBatchUpdateDialog() {
        final int sessionId = ++updateSheetSessionSeq;
        final List<DiscoveredDevice> onlineList = collectOrderedOnlineDevices();
        final String installedAppVer = AppSelfUpdateManager.getInstalledVersionName(this);
        final String appVerTag = DeviceModels.formatVersionTag(installedAppVer);
        final String appVersionLabel = "box安卓端 " + (appVerTag.isEmpty() ? "当前版" : appVerTag);
        final String appVersionSuffix = appVerTag.isEmpty() ? "" : " · " + appVersionLabel;

        final boolean dark = activeBarDark;
        final int inkColor = dark ? Color.parseColor("#F3F4F6") : Color.parseColor("#111827");
        final int mutedColor = dark ? Color.parseColor("#9CA3AF") : Color.parseColor("#6B7280");
        final int cardBg = dark ? Color.parseColor("#1F232B") : Color.parseColor("#F6F7F9");
        final int rowBg = dark ? Color.parseColor("#161920") : Color.parseColor("#FFFFFF");
        final int borderCol = dark ? 0x1EFFFFFF : 0x120F172A;
        final int okColor = dark ? Color.parseColor("#22C55E") : Color.parseColor("#16A34A");
        final int okSoft = dark ? 0x2622C55E : 0x1C16A34A;
        final int warnColor = dark ? Color.parseColor("#F59E0B") : Color.parseColor("#D97706");
        final int warnSoft = dark ? 0x26F59E0B : 0x1CD97706;
        final int errColor = dark ? Color.parseColor("#F87171") : Color.parseColor("#DC2626");
        final int errSoft = dark ? 0x26F87171 : 0x18DC2626;
        final int infoColor = dark ? Color.parseColor("#60A5FA") : Color.parseColor("#2563EB");
        final int infoSoft = dark ? 0x2660A5FA : 0x1A2563EB;
        final int softBg = dark ? Color.parseColor("#2A2F3A") : Color.parseColor("#EBEEF2");
        final int priBg = dark ? Color.parseColor("#F3F4F6") : Color.parseColor("#111827");
        final int priFg = dark ? Color.parseColor("#111827") : Color.WHITE;
        final int rippleCol = dark ? 0x26FFFFFF : 0x140F172A;

        final int n = onlineList.size();
        final boolean[] boxBound = new boolean[n];
        final boolean[] boxChecked = new boolean[n];
        final boolean[] legChecked = new boolean[n];
        boolean hasRunningLegado = false;
        for (int i = 0; i < n; i++) {
            DiscoveredDevice d = onlineList.get(i);
            BoundDevice b = store.findById(d.deviceId);
            boolean boundOk = !d.requirePin || (b != null && !b.clientToken.isEmpty());
            boxBound[i] = boundOk;
            boxChecked[i] = boundOk;
            legChecked[i] = boundOk && (!d.legadoRunning || autoStopRunningLegado);
            if (boundOk && d.legadoRunning) {
                hasRunningLegado = true;
            }
        }

        final SelfUpdateCheckResult[] latestCheck = new SelfUpdateCheckResult[1];
        final boolean[] boxChecking = new boolean[]{!onlineList.isEmpty()};
        final boolean[] changelogExpanded = new boolean[]{false};
        final SelfUpdateCheckResult[] latestLegCheck = new SelfUpdateCheckResult[1];
        final boolean[] legChecking = new boolean[]{!onlineList.isEmpty()};
        final boolean[] legChangelogExpanded = new boolean[]{false};
        final AppUpdateCheckResult[] appCheckHolder = new AppUpdateCheckResult[]{cachedAppUpdate};
        final boolean[] appChangelogExpanded = new boolean[]{false};
        final int[] activeTab = new int[]{0}; // 0 = LegadoBox, 1 = 开源阅读
        final boolean[] batchRunning = new boolean[]{false};
        final Map<String, InlineUpdateRowState> inlineBoxStates = new LinkedHashMap<>();
        final List<DiscoveredDevice> lastFailedBoxTargets = new ArrayList<>();
        final Map<String, InlineUpdateRowState> inlineLegStates = new LinkedHashMap<>();
        final List<DiscoveredDevice> lastFailedLegTargets = new ArrayList<>();

        LinearLayout sheetRoot = new LinearLayout(this);
        sheetRoot.setOrientation(LinearLayout.VERTICAL);

        // ===== Unified Minimal Top Bar (Title + Subtitle + Single Global Check Button) =====
        LinearLayout topHeader = new LinearLayout(this);
        topHeader.setOrientation(LinearLayout.HORIZONTAL);
        topHeader.setGravity(Gravity.CENTER_VERTICAL);
        LinearLayout.LayoutParams thLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        thLp.bottomMargin = dp(12);
        sheetRoot.addView(topHeader, thLp);

        LinearLayout titleCol = new LinearLayout(this);
        titleCol.setOrientation(LinearLayout.VERTICAL);
        TextView titleTv = new TextView(this);
        titleTv.setText("更新中心");
        titleTv.setTextColor(inkColor);
        titleTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 17);
        titleTv.setTypeface(Typeface.DEFAULT_BOLD);
        titleCol.addView(titleTv);

        final TextView subtitleTv = new TextView(this);
        subtitleTv.setText((n > 0 ? ("在线 " + n + " 台 Kindle") : "暂无在线 Kindle")
                + appVersionSuffix);
        subtitleTv.setTextColor(mutedColor);
        subtitleTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
        subtitleTv.setPadding(0, dp(3), 0, 0);
        titleCol.addView(subtitleTv);
        topHeader.addView(titleCol, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        final TextView globalCheckBtn = makeSheetChipButton("检查", softBg, borderCol, inkColor, rippleCol, dp(99));
        globalCheckBtn.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12f);
        globalCheckBtn.setPadding(dp(12), dp(6), dp(12), dp(6));
        topHeader.addView(globalCheckBtn);

        final int maxScrollH = Math.min(dp(490), Math.round(getResources().getDisplayMetrics().heightPixels * 0.62f));
        ScrollView bodyScroll = new ScrollView(this) {
            @Override
            protected void onMeasure(int widthMeasureSpec, int heightMeasureSpec) {
                int capped = View.MeasureSpec.makeMeasureSpec(maxScrollH, View.MeasureSpec.AT_MOST);
                super.onMeasure(widthMeasureSpec, capped);
            }
        };
        bodyScroll.setOverScrollMode(View.OVER_SCROLL_IF_CONTENT_SCROLLS);
        bodyScroll.setVerticalScrollBarEnabled(false);
        sheetRoot.addView(bodyScroll, new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));

        LinearLayout body = new LinearLayout(this);
        body.setOrientation(LinearLayout.VERTICAL);
        bodyScroll.addView(body);

        // ===== 1. box安卓端更新卡片 =====
        LinearLayout androidCard = new LinearLayout(this);
        androidCard.setOrientation(LinearLayout.VERTICAL);
        androidCard.setPadding(dp(12), dp(10), dp(12), dp(10));
        androidCard.setBackground(makeRoundedBg(cardBg, borderCol, dp(14)));
        LinearLayout.LayoutParams acLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        acLp.bottomMargin = dp(10);
        body.addView(androidCard, acLp);

        LinearLayout androidTopRow = new LinearLayout(this);
        androidTopRow.setOrientation(LinearLayout.HORIZONTAL);
        androidTopRow.setGravity(Gravity.CENTER_VERTICAL);
        androidCard.addView(androidTopRow);

        LinearLayout androidLeftCol = new LinearLayout(this);
        androidLeftCol.setOrientation(LinearLayout.VERTICAL);
        androidTopRow.addView(androidLeftCol, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        final TextView appHeadline = new TextView(this);
        appHeadline.setTextColor(inkColor);
        appHeadline.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
        appHeadline.setTypeface(Typeface.DEFAULT_BOLD);
        androidLeftCol.addView(appHeadline);

        final TextView appChangelogToggle = new TextView(this);
        appChangelogToggle.setText("更新日志 ▾");
        appChangelogToggle.setTextColor(infoColor);
        appChangelogToggle.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11.5f);
        appChangelogToggle.setTypeface(Typeface.DEFAULT_BOLD);
        appChangelogToggle.setPadding(0, dp(3), dp(8), 0);
        appChangelogToggle.setVisibility(View.GONE);
        androidLeftCol.addView(appChangelogToggle);

        final TextView appStatusPill = new TextView(this);
        appStatusPill.setTextColor(mutedColor);
        appStatusPill.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11f);
        appStatusPill.setTypeface(Typeface.DEFAULT_BOLD);
        appStatusPill.setPadding(dp(8), dp(3), dp(8), dp(3));
        final GradientDrawable appPillBg = new GradientDrawable();
        appPillBg.setColor(softBg);
        appPillBg.setCornerRadius(dp(99));
        appStatusPill.setBackground(appPillBg);
        androidTopRow.addView(appStatusPill);

        final FrameLayout appActionPill = new FrameLayout(this);
        appActionPill.setBackground(makeRippleRoundedBg(priBg, 0, dark ? 0x26111827 : 0x33FFFFFF, dp(99)));
        appActionPill.setClipToOutline(true);
        appActionPill.setVisibility(View.GONE);
        LinearLayout.LayoutParams aapLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT, dp(30));
        aapLp.setMarginStart(dp(8));
        androidTopRow.addView(appActionPill, aapLp);

        final View appProgressFill = new View(this);
        appProgressFill.setBackgroundColor(okColor);
        appProgressFill.setAlpha(0.32f);
        appActionPill.addView(appProgressFill, new FrameLayout.LayoutParams(
                0, ViewGroup.LayoutParams.MATCH_PARENT, Gravity.START));

        final TextView appActionText = new TextView(this);
        appActionText.setText("更新");
        appActionText.setTextColor(priFg);
        appActionText.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12f);
        appActionText.setTypeface(Typeface.DEFAULT_BOLD);
        appActionText.setGravity(Gravity.CENTER);
        appActionText.setMinWidth(dp(64));
        appActionText.setPadding(dp(12), 0, dp(12), 0);
        appActionPill.addView(appActionText, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.MATCH_PARENT));

        final TextView appChangelogBody = new TextView(this);
        appChangelogBody.setTextColor(mutedColor);
        appChangelogBody.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11.5f);
        appChangelogBody.setLineSpacing(dp(3), 1.0f);
        appChangelogBody.setMovementMethod(LinkMovementMethod.getInstance());
        appChangelogBody.setPadding(dp(10), dp(8), dp(10), dp(8));
        appChangelogBody.setBackground(makeRoundedBg(rowBg, borderCol, dp(10)));
        appChangelogBody.setVisibility(View.GONE);
        LinearLayout.LayoutParams acbLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        acbLp.topMargin = dp(8);
        androidCard.addView(appChangelogBody, acbLp);

        appChangelogToggle.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                appChangelogExpanded[0] = !appChangelogExpanded[0];
                appChangelogBody.setVisibility(appChangelogExpanded[0] ? View.VISIBLE : View.GONE);
                appChangelogToggle.setText(appChangelogExpanded[0] ? "收起日志 ▴" : "更新日志 ▾");
            }
        });

        final Runnable refreshGlobalCheckBtn = new Runnable() {
            @Override
            public void run() {
                boolean busy = appUpdateCheckInFlight.get() || boxChecking[0] || legChecking[0];
                globalCheckBtn.setText(busy ? "检查中…" : "检查");
                globalCheckBtn.setEnabled(!busy);
                globalCheckBtn.setAlpha(busy ? 0.55f : 1f);
            }
        };

        final Runnable refreshAppCardState = new Runnable() {
            @Override
            public void run() {
                refreshGlobalCheckBtn.run();
                AppUpdateCheckResult res = appCheckHolder[0];
                if (res == null) {
                    appHeadline.setText(appVersionLabel);
                    appStatusPill.setText("检查中…");
                    appStatusPill.setTextColor(mutedColor);
                    appPillBg.setColor(softBg);
                    appStatusPill.setVisibility(View.VISIBLE);
                    appActionPill.setVisibility(View.GONE);
                    appChangelogToggle.setVisibility(View.GONE);
                    appChangelogBody.setVisibility(View.GONE);
                    return;
                }
                if (!res.ok) {
                    appHeadline.setText(appVersionLabel);
                    appStatusPill.setText("检查失败");
                    appStatusPill.setTextColor(warnColor);
                    appPillBg.setColor(warnSoft);
                    appStatusPill.setVisibility(View.VISIBLE);
                    appActionPill.setVisibility(View.GONE);
                    appChangelogToggle.setVisibility(View.GONE);
                    appChangelogBody.setVisibility(View.GONE);
                    return;
                }
                if (res.hasUpdate) {
                    String latestTag = DeviceModels.formatVersionTag(res.latestVersion);
                    String sizeStr = res.assetSize > 0 ? (" · " + DeviceModels.formatBytes(res.assetSize)) : "";
                    appHeadline.setText(appVersionLabel + " → " + latestTag + sizeStr);
                    appStatusPill.setVisibility(View.GONE);
                    appActionPill.setVisibility(View.VISIBLE);
                    if (!res.releaseNotes.isEmpty()) {
                        appChangelogToggle.setVisibility(View.VISIBLE);
                        appChangelogBody.setText(MarkdownRenderer.render(
                                MainActivity.this,
                                res.releaseNotes.trim(),
                                inkColor,
                                mutedColor,
                                infoColor,
                                softBg
                        ));
                        appChangelogBody.setVisibility(appChangelogExpanded[0] ? View.VISIBLE : View.GONE);
                    } else {
                        appChangelogToggle.setVisibility(View.GONE);
                        appChangelogBody.setVisibility(View.GONE);
                    }
                    if (!appApkDownloadInFlight.get()) {
                        File cachedApk = AppSelfUpdateManager.findVerifiedCachedApk(MainActivity.this, res);
                        appActionText.setText(cachedApk != null ? "安装" : "更新");
                        appActionPill.setEnabled(true);
                        appActionPill.setAlpha(1f);
                        ViewGroup.LayoutParams lp = appProgressFill.getLayoutParams();
                        lp.width = 0;
                        appProgressFill.setLayoutParams(lp);
                    }
                } else {
                    appHeadline.setText(appVersionLabel);
                    appStatusPill.setText("已是最新");
                    appStatusPill.setTextColor(mutedColor);
                    appPillBg.setColor(softBg);
                    appStatusPill.setVisibility(View.VISIBLE);
                    appActionPill.setVisibility(View.GONE);
                    appChangelogToggle.setVisibility(View.GONE);
                    appChangelogBody.setVisibility(View.GONE);
                }
            }
        };

        final Runnable triggerAppReleaseCheck = new Runnable() {
            @Override
            public void run() {
                if (appUpdateCheckInFlight.get()) return;
                appUpdateCheckInFlight.set(true);
                appCheckHolder[0] = null;
                refreshAppCardState.run();
                bgExecutor.submit(new Runnable() {
                    @Override
                    public void run() {
                        final AppUpdateCheckResult res;
                        try {
                            res = AppSelfUpdateManager.checkForUpdate(MainActivity.this, installedAppVer, true);
                        } finally {
                            appUpdateCheckInFlight.set(false);
                        }
                        if (res != null && res.ok) {
                            cachedAppUpdate = res;
                        }
                        runOnUiThread(new Runnable() {
                            @Override
                            public void run() {
                                updateHubUpdateDotVisibility();
                                if (!modalOpen || updateSheetSessionSeq != sessionId) return;
                                appCheckHolder[0] = res;
                                refreshAppCardState.run();
                            }
                        });
                    }
                });
            }
        };

        appActionPill.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                final AppUpdateCheckResult chk = appCheckHolder[0];
                if (chk == null || !chk.ok || !chk.hasUpdate || chk.downloadUrl.isEmpty()) return;
                if (appApkDownloadInFlight.get()) return;
                File cachedApk = AppSelfUpdateManager.findVerifiedCachedApk(MainActivity.this, chk);
                if (cachedApk != null) {
                    launchApkInstaller(cachedApk);
                    return;
                }
                appApkDownloadInFlight.set(true);
                appActionPill.setEnabled(false);
                appActionText.setText("连接中");
                bgExecutor.submit(new Runnable() {
                    @Override
                    public void run() {
                        try {
                            final File apk = AppSelfUpdateManager.downloadApkWithMirrors(
                                    MainActivity.this,
                                    chk,
                                    new AppSelfUpdateManager.DownloadCallback() {
                                        @Override
                                        public void onProgress(final int percent, final long downloadedBytes, final long totalBytes, final String viaMirror) {
                                            runOnUiThread(new Runnable() {
                                                @Override
                                                public void run() {
                                                    if (!modalOpen || updateSheetSessionSeq != sessionId) return;
                                                    int btnW = appActionPill.getWidth();
                                                    if (btnW > 0) {
                                                        ViewGroup.LayoutParams lp = appProgressFill.getLayoutParams();
                                                        lp.width = Math.round(btnW * (Math.max(0, Math.min(100, percent)) / 100f));
                                                        appProgressFill.setLayoutParams(lp);
                                                    }
                                                    appActionText.setText(percent >= 100 ? "校验中" : (percent + "%"));
                                                }
                                            });
                                        }
                                    }
                            );
                            runOnUiThread(new Runnable() {
                                @Override
                                public void run() {
                                    appApkDownloadInFlight.set(false);
                                    if (modalOpen && updateSheetSessionSeq == sessionId) {
                                        refreshAppCardState.run();
                                    }
                                    launchApkInstaller(apk);
                                }
                            });
                        } catch (final Exception e) {
                            runOnUiThread(new Runnable() {
                                @Override
                                public void run() {
                                    appApkDownloadInFlight.set(false);
                                    if (modalOpen && updateSheetSessionSeq == sessionId) {
                                        refreshAppCardState.run();
                                    }
                                    toastErr("下载失败：" + e.getMessage());
                                }
                            });
                        }
                    }
                });
            }
        });

        refreshAppCardState.run();

        if (onlineList.isEmpty()) {
            LinearLayout emptyNotice = new LinearLayout(this);
            emptyNotice.setOrientation(LinearLayout.VERTICAL);
            emptyNotice.setGravity(Gravity.CENTER);
            emptyNotice.setPadding(dp(14), dp(18), dp(14), dp(18));
            emptyNotice.setBackground(makeRoundedBg(cardBg, borderCol, dp(14)));
            TextView emptyTitle = new TextView(this);
            emptyTitle.setText("暂无在线 Kindle");
            emptyTitle.setTextColor(inkColor);
            emptyTitle.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13f);
            emptyTitle.setTypeface(Typeface.DEFAULT_BOLD);
            emptyNotice.addView(emptyTitle);

            TextView emptyTv = new TextView(this);
            emptyTv.setText("连接同一 Wi-Fi 后可在此批量更新 Kindle 端");
            emptyTv.setTextColor(mutedColor);
            emptyTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12f);
            emptyTv.setPadding(0, dp(4), 0, 0);
            emptyNotice.addView(emptyTv);
            body.addView(emptyNotice);

            globalCheckBtn.setOnClickListener(new View.OnClickListener() {
                @Override
                public void onClick(View v) {
                    if (appApkDownloadInFlight.get()) {
                        toastWarn("正在下载安装包，请稍候");
                        return;
                    }
                    triggerAppReleaseCheck.run();
                }
            });

            showModernModalSheet(
                    null,
                    null,
                    sheetRoot,
                    null,
                    false,
                    null,
                    "关闭",
                    new View.OnClickListener() {
                        @Override
                        public void onClick(View v) {
                            dismissModernModalSheet(null);
                        }
                    },
                    null,
                    true
            );
            triggerAppReleaseCheck.run();
            return;
        }

        // ===== 2. Segmented Tab Bar (LegadoBox | 开源阅读) =====
        LinearLayout tabBar = new LinearLayout(this);
        tabBar.setOrientation(LinearLayout.HORIZONTAL);
        tabBar.setPadding(dp(3), dp(3), dp(3), dp(3));
        tabBar.setBackground(makeRoundedBg(cardBg, borderCol, dp(12)));
        LinearLayout.LayoutParams tbLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        tbLp.bottomMargin = dp(10);
        body.addView(tabBar, tbLp);

        final TextView tabBoxBtn = new TextView(this);
        tabBoxBtn.setText("LegadoBox");
        tabBoxBtn.setGravity(Gravity.CENTER);
        tabBoxBtn.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
        tabBoxBtn.setTypeface(Typeface.DEFAULT_BOLD);
        tabBoxBtn.setPadding(dp(8), dp(7), dp(8), dp(7));
        tabBar.addView(tabBoxBtn, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        final TextView tabLegBtn = new TextView(this);
        tabLegBtn.setText("开源阅读");
        tabLegBtn.setGravity(Gravity.CENTER);
        tabLegBtn.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
        tabLegBtn.setTypeface(Typeface.DEFAULT_BOLD);
        tabLegBtn.setPadding(dp(8), dp(7), dp(8), dp(7));
        tabBar.addView(tabLegBtn, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        // ===== 3. Shared Kindle Card Panel =====
        LinearLayout kindlePanel = new LinearLayout(this);
        kindlePanel.setOrientation(LinearLayout.VERTICAL);
        kindlePanel.setPadding(dp(12), dp(12), dp(12), dp(12));
        kindlePanel.setBackground(makeRoundedBg(cardBg, borderCol, dp(14)));
        body.addView(kindlePanel);

        // Box summary row (Tab 0 only)
        final LinearLayout boxMetaWrap = new LinearLayout(this);
        boxMetaWrap.setOrientation(LinearLayout.VERTICAL);
        kindlePanel.addView(boxMetaWrap);

        LinearLayout boxSummaryRow = new LinearLayout(this);
        boxSummaryRow.setOrientation(LinearLayout.HORIZONTAL);
        boxSummaryRow.setGravity(Gravity.CENTER_VERTICAL);
        boxMetaWrap.addView(boxSummaryRow);

        final TextView boxLatestLabel = new TextView(this);
        boxLatestLabel.setText("正在检查版本…");
        boxLatestLabel.setTextColor(mutedColor);
        boxLatestLabel.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12f);
        boxLatestLabel.setTypeface(Typeface.DEFAULT_BOLD);
        boxSummaryRow.addView(boxLatestLabel);

        final TextView boxSummaryBadge = new TextView(this);
        boxSummaryBadge.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11f);
        boxSummaryBadge.setTypeface(Typeface.DEFAULT_BOLD);
        boxSummaryBadge.setPadding(dp(7), dp(2), dp(7), dp(2));
        final GradientDrawable boxSummaryBadgeBg = new GradientDrawable();
        boxSummaryBadgeBg.setCornerRadius(dp(99));
        boxSummaryBadge.setBackground(boxSummaryBadgeBg);
        boxSummaryBadge.setVisibility(View.GONE);
        LinearLayout.LayoutParams bsbLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        bsbLp.setMarginStart(dp(6));
        boxSummaryRow.addView(boxSummaryBadge, bsbLp);

        boxSummaryRow.addView(new View(this), new LinearLayout.LayoutParams(0, 1, 1f));

        final TextView changelogToggle = new TextView(this);
        changelogToggle.setText("日志 ▾");
        changelogToggle.setTextColor(infoColor);
        changelogToggle.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11.5f);
        changelogToggle.setTypeface(Typeface.DEFAULT_BOLD);
        changelogToggle.setPadding(dp(6), dp(2), 0, dp(2));
        changelogToggle.setVisibility(View.GONE);
        boxSummaryRow.addView(changelogToggle);

        final TextView changelogBody = new TextView(this);
        changelogBody.setTextColor(mutedColor);
        changelogBody.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11.5f);
        changelogBody.setLineSpacing(dp(3), 1.0f);
        changelogBody.setMovementMethod(LinkMovementMethod.getInstance());
        changelogBody.setPadding(dp(10), dp(8), dp(10), dp(8));
        changelogBody.setBackground(makeRoundedBg(rowBg, borderCol, dp(10)));
        changelogBody.setVisibility(View.GONE);
        LinearLayout.LayoutParams cbLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        cbLp.topMargin = dp(8);
        boxMetaWrap.addView(changelogBody, cbLp);

        // Conditional Auto-stop Switch Row (Tab 1 only, visible ONLY if at least 1 bound device is running Legado)
        final LinearLayout stopRow = new LinearLayout(this);
        stopRow.setOrientation(LinearLayout.HORIZONTAL);
        stopRow.setGravity(Gravity.CENTER_VERTICAL);
        stopRow.setPadding(dp(10), dp(8), dp(10), dp(8));
        stopRow.setBackground(makeRippleRoundedBg(rowBg, borderCol, rippleCol, dp(11)));
        LinearLayout.LayoutParams srLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        srLp.bottomMargin = dp(8);
        stopRow.setVisibility(View.GONE);
        kindlePanel.addView(stopRow, srLp);

        LinearLayout stopTextCol = new LinearLayout(this);
        stopTextCol.setOrientation(LinearLayout.VERTICAL);
        TextView stopTitleTv = new TextView(this);
        stopTitleTv.setText("更新前自动停止阅读");
        stopTitleTv.setTextColor(inkColor);
        stopTitleTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
        stopTitleTv.setTypeface(Typeface.DEFAULT_BOLD);
        stopTextCol.addView(stopTitleTv);
        final TextView stopHintTv = new TextView(this);
        stopHintTv.setTextColor(mutedColor);
        stopHintTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11f);
        stopTextCol.addView(stopHintTv);
        stopRow.addView(stopTextCol, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        final FrameLayout switchTrack = new FrameLayout(this);
        final GradientDrawable switchTrackBg = new GradientDrawable();
        switchTrackBg.setCornerRadius(dp(99));
        switchTrack.setBackground(switchTrackBg);
        final View switchKnob = new View(this);
        GradientDrawable knobBg = new GradientDrawable();
        knobBg.setShape(GradientDrawable.OVAL);
        knobBg.setColor(Color.WHITE);
        switchKnob.setBackground(knobBg);
        switchKnob.setElevation(dp(2));
        FrameLayout.LayoutParams skLp = new FrameLayout.LayoutParams(dp(18), dp(18), Gravity.CENTER_VERTICAL | Gravity.START);
        skLp.leftMargin = dp(2);
        switchTrack.addView(switchKnob, skLp);
        stopRow.addView(switchTrack, new LinearLayout.LayoutParams(dp(40), dp(22)));

        // Shared Select Toolbar (hidden when only 1 Kindle is online)
        final LinearLayout selectToolbar = new LinearLayout(this);
        selectToolbar.setOrientation(LinearLayout.HORIZONTAL);
        selectToolbar.setGravity(Gravity.CENTER_VERTICAL);
        LinearLayout.LayoutParams stLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        stLp.topMargin = dp(8);
        stLp.bottomMargin = dp(6);
        selectToolbar.setVisibility(n > 1 ? View.VISIBLE : View.GONE);
        kindlePanel.addView(selectToolbar, stLp);

        final TextView selectCountTv = new TextView(this);
        selectCountTv.setTextColor(mutedColor);
        selectCountTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11.5f);
        selectToolbar.addView(selectCountTv, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        final TextView selectAllBtn = new TextView(this);
        selectAllBtn.setTextColor(infoColor);
        selectAllBtn.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11.5f);
        selectAllBtn.setTypeface(Typeface.DEFAULT_BOLD);
        selectAllBtn.setPadding(dp(6), dp(2), dp(2), dp(2));
        selectToolbar.addView(selectAllBtn);

        // Unified Device Rows Container
        final LinearLayout rowsWrap = new LinearLayout(this);
        rowsWrap.setOrientation(LinearLayout.VERTICAL);
        LinearLayout.LayoutParams rwLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        rwLp.topMargin = n > 1 ? 0 : dp(8);
        kindlePanel.addView(rowsWrap, rwLp);

        // Single Primary Action Button
        final TextView panelPrimaryBtn = makeSheetChipButton("一键更新", priBg, 0, priFg,
                dark ? 0x26111827 : 0x33FFFFFF, dp(12));
        panelPrimaryBtn.setGravity(Gravity.CENTER);
        panelPrimaryBtn.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13.5f);
        LinearLayout.LayoutParams ppLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, dp(42));
        ppLp.topMargin = dp(10);
        kindlePanel.addView(panelPrimaryBtn, ppLp);

        // Subtle Secondary Link (Tab 0 only)
        final TextView boxLocalLink = new TextView(this);
        boxLocalLink.setText("使用本地安装包 (.zip) ›");
        boxLocalLink.setTextColor(mutedColor);
        boxLocalLink.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11.5f);
        boxLocalLink.setGravity(Gravity.CENTER);
        boxLocalLink.setPadding(dp(8), dp(9), dp(8), dp(2));
        kindlePanel.addView(boxLocalLink);

        final boolean showCheckboxes = n > 1;
        final boolean showStopRow = hasRunningLegado;

        final Runnable refreshDialogState = new Runnable() {
            @Override
            public void run() {
                refreshGlobalCheckBtn.run();
                subtitleTv.setText("在线 " + n + " 台 Kindle" + appVersionSuffix);

                SelfUpdateCheckResult chk = latestCheck[0];
                String targetVer = (chk != null && chk.ok) ? chk.latestVersion : "";
                boolean hasDownload = chk != null && chk.ok && !chk.downloadUrl.isEmpty();

                int updatableBoundCount = 0;
                for (int i = 0; i < n; i++) {
                    if (boxBound[i] && !targetVer.isEmpty()
                            && DeviceModels.compareSemver(onlineList.get(i).version, targetVer) < 0) {
                        updatableBoundCount++;
                    }
                }

                SelfUpdateCheckResult legChk = latestLegCheck[0];
                String legTargetVer = (legChk != null && legChk.ok) ? legChk.latestVersion : "";
                boolean legHasDownload = legChk != null && legChk.ok && !legChk.downloadUrl.isEmpty();

                int legUpdatableBoundCount = 0;
                for (int i = 0; i < n; i++) {
                    if (!boxBound[i] || legTargetVer.isEmpty()) continue;
                    String curLeg = onlineList.get(i).legadoVersion;
                    if (curLeg == null || curLeg.trim().isEmpty()
                            || DeviceModels.compareSemver(curLeg, legTargetVer) < 0) {
                        legUpdatableBoundCount++;
                    }
                }

                // Tab styling
                boolean isBoxTab = activeTab[0] == 0;
                tabBoxBtn.setText(updatableBoundCount > 0 ? ("LegadoBox · " + updatableBoundCount + " 可更") : "LegadoBox");
                tabBoxBtn.setTextColor(isBoxTab ? inkColor : mutedColor);
                tabBoxBtn.setBackground(isBoxTab ? makeRoundedBg(rowBg, borderCol, dp(9)) : null);
                tabLegBtn.setText(legUpdatableBoundCount > 0 ? ("开源阅读 · " + legUpdatableBoundCount + " 可更") : "开源阅读");
                tabLegBtn.setTextColor(!isBoxTab ? inkColor : mutedColor);
                tabLegBtn.setBackground(!isBoxTab ? makeRoundedBg(rowBg, borderCol, dp(9)) : null);

                SelfUpdateCheckResult activeChk = isBoxTab ? chk : legChk;
                boolean activeExpanded = isBoxTab ? changelogExpanded[0] : legChangelogExpanded[0];
                if (activeChk != null && activeChk.ok && !activeChk.releaseNotes.isEmpty()) {
                    changelogToggle.setVisibility(View.VISIBLE);
                    changelogToggle.setText(activeExpanded ? "收起 ▴" : "日志 ▾");
                    changelogBody.setText(MarkdownRenderer.render(
                            MainActivity.this,
                            activeChk.releaseNotes.trim(),
                            inkColor,
                            mutedColor,
                            infoColor,
                            softBg
                    ));
                    changelogBody.setVisibility(activeExpanded ? View.VISIBLE : View.GONE);
                } else {
                    changelogToggle.setVisibility(View.GONE);
                    changelogBody.setVisibility(View.GONE);
                }

                rowsWrap.removeAllViews();

                if (isBoxTab) {
                    boxMetaWrap.setVisibility(View.VISIBLE);
                    stopRow.setVisibility(View.GONE);
                    boxLocalLink.setVisibility(View.VISIBLE);

                    if (boxChecking[0]) {
                        boxLatestLabel.setText("正在检查版本…");
                        boxLatestLabel.setTextColor(mutedColor);
                        boxSummaryBadge.setVisibility(View.GONE);
                    } else if (chk != null && chk.ok && !chk.latestVersion.isEmpty()) {
                        boxLatestLabel.setText("最新 " + DeviceModels.formatVersionTag(chk.latestVersion));
                        boxLatestLabel.setTextColor(inkColor);
                        if (updatableBoundCount == 0) {
                            boxSummaryBadge.setText("均已最新");
                            boxSummaryBadge.setTextColor(mutedColor);
                            boxSummaryBadgeBg.setColor(softBg);
                            boxSummaryBadge.setVisibility(View.VISIBLE);
                        } else {
                            boxSummaryBadge.setVisibility(View.GONE);
                        }
                    } else {
                        boxLatestLabel.setText("版本检查失败");
                        boxLatestLabel.setTextColor(warnColor);
                        boxSummaryBadge.setVisibility(View.GONE);
                    }

                    int boundCount = 0;
                    int checkedCount = 0;
                    int updatableCheckedCount = 0;
                    for (int i = 0; i < n; i++) {
                        final int idx = i;
                        final DiscoveredDevice d = onlineList.get(i);
                        final boolean enabled = boxBound[i];
                        final boolean effectiveChecked = showCheckboxes ? boxChecked[i] : enabled;
                        if (enabled) boundCount++;
                        if (enabled && effectiveChecked) checkedCount++;

                        InlineUpdateRowState inlineSt = inlineBoxStates.get(d.deviceId);
                        String badgeText;
                        int badgeColor;
                        int badgeBgCol;
                        String subErr = "";

                        if (inlineSt != null) {
                            badgeText = inlineSt.badgeText;
                            if (inlineSt.failed) {
                                badgeColor = errColor;
                                badgeBgCol = errSoft;
                                subErr = inlineSt.detailText;
                            } else if (inlineSt.done) {
                                badgeColor = okColor;
                                badgeBgCol = okSoft;
                            } else {
                                badgeColor = infoColor;
                                badgeBgCol = infoSoft;
                            }
                        } else if (!enabled) {
                            badgeText = "未绑定";
                            badgeColor = mutedColor;
                            badgeBgCol = softBg;
                        } else if (!targetVer.isEmpty() && DeviceModels.compareSemver(d.version, targetVer) < 0) {
                            badgeText = "可更新";
                            badgeColor = okColor;
                            badgeBgCol = okSoft;
                            if (effectiveChecked) updatableCheckedCount++;
                        } else if (!targetVer.isEmpty()) {
                            badgeText = "已最新";
                            badgeColor = mutedColor;
                            badgeBgCol = softBg;
                        } else {
                            badgeText = "就绪";
                            badgeColor = okColor;
                            badgeBgCol = okSoft;
                        }

                        if (inlineSt == null && enabled && !targetVer.isEmpty()
                                && DeviceModels.compareSemver(d.version, targetVer) < 0 && effectiveChecked) {
                            // counted above
                        }

                        String verLabel = DeviceModels.formatVersionTag(d.version);
                        View row = makeUpdateChecklistRow(
                                d.displayName(),
                                verLabel,
                                showCheckboxes,
                                effectiveChecked && enabled,
                                enabled && !batchRunning[0],
                                badgeText,
                                badgeColor,
                                badgeBgCol,
                                subErr,
                                errColor,
                                rowBg,
                                borderCol,
                                inkColor,
                                mutedColor,
                                priBg,
                                priFg,
                                new View.OnClickListener() {
                                    @Override
                                    public void onClick(View v) {
                                        if (batchRunning[0] || !showCheckboxes) return;
                                        if (!enabled) {
                                            toastWarn("请先点击该设备卡片完成绑定");
                                            return;
                                        }
                                        boxChecked[idx] = !boxChecked[idx];
                                        run();
                                    }
                                }
                        );
                        if (i == n - 1 && row.getLayoutParams() instanceof LinearLayout.LayoutParams) {
                            ((LinearLayout.LayoutParams) row.getLayoutParams()).bottomMargin = 0;
                        }
                        rowsWrap.addView(row);
                    }

                    boolean allBoxChecked = boundCount > 0 && checkedCount == boundCount;
                    selectToolbar.setVisibility(showCheckboxes ? View.VISIBLE : View.GONE);
                    selectCountTv.setText("已选 " + checkedCount + "/" + boundCount + " 台");
                    selectAllBtn.setText(allBoxChecked ? "取消全选" : "全选");
                    selectAllBtn.setEnabled(boundCount > 0 && !batchRunning[0]);
                    selectAllBtn.setAlpha(boundCount > 0 && !batchRunning[0] ? 1f : 0.45f);

                    if (batchRunning[0]) {
                        panelPrimaryBtn.setText("正在更新中…");
                        panelPrimaryBtn.setEnabled(false);
                        panelPrimaryBtn.setAlpha(0.55f);
                    } else if (!lastFailedBoxTargets.isEmpty() && hasDownload) {
                        panelPrimaryBtn.setText("重试失败项 (" + lastFailedBoxTargets.size() + " 台)");
                        panelPrimaryBtn.setEnabled(true);
                        panelPrimaryBtn.setAlpha(1f);
                    } else if (hasDownload && updatableCheckedCount > 0) {
                        panelPrimaryBtn.setText(showCheckboxes
                                ? ("一键更新 (" + updatableCheckedCount + " 台)")
                                : ("一键更新至 " + DeviceModels.formatVersionTag(targetVer)));
                        panelPrimaryBtn.setEnabled(true);
                        panelPrimaryBtn.setAlpha(1f);
                    } else if (hasDownload && checkedCount > 0) {
                        panelPrimaryBtn.setText("所选设备已是最新");
                        panelPrimaryBtn.setEnabled(false);
                        panelPrimaryBtn.setAlpha(0.45f);
                    } else {
                        panelPrimaryBtn.setText("一键更新");
                        panelPrimaryBtn.setEnabled(false);
                        panelPrimaryBtn.setAlpha(0.45f);
                    }
                    boxLocalLink.setAlpha(boundCount > 0 && !batchRunning[0] ? 1f : 0.45f);
                } else {
                    boxMetaWrap.setVisibility(View.VISIBLE);
                    stopRow.setVisibility(showStopRow ? View.VISIBLE : View.GONE);
                    if (showStopRow) {
                        switchTrackBg.setColor(autoStopRunningLegado ? okColor : (dark ? 0x38FFFFFF : 0x336B7280));
                        switchKnob.setTranslationX(autoStopRunningLegado ? dp(18) : 0f);
                        stopHintTv.setText(autoStopRunningLegado ? "推送前将自动退出运行中的开源阅读" : "检测到设备正在阅读，开启后可一并更新");
                    }

                    if (legChecking[0]) {
                        boxLatestLabel.setText("正在检查 CNB 版本…");
                        boxLatestLabel.setTextColor(mutedColor);
                        boxSummaryBadge.setVisibility(View.GONE);
                    } else if (legChk != null && legChk.ok && !legChk.latestVersion.isEmpty()) {
                        boxLatestLabel.setText("最新 " + DeviceModels.formatVersionTag(legChk.latestVersion));
                        boxLatestLabel.setTextColor(inkColor);
                        if (legUpdatableBoundCount == 0) {
                            boxSummaryBadge.setText("均已最新");
                            boxSummaryBadge.setTextColor(mutedColor);
                            boxSummaryBadgeBg.setColor(softBg);
                            boxSummaryBadge.setVisibility(View.VISIBLE);
                        } else {
                            boxSummaryBadge.setVisibility(View.GONE);
                        }
                    } else {
                        boxLatestLabel.setText("CNB 不可达 · 可用本地包");
                        boxLatestLabel.setTextColor(warnColor);
                        boxSummaryBadge.setVisibility(View.GONE);
                    }

                    int legEligibleCount = 0;
                    int legSelectedCount = 0;
                    int legUpdatableCheckedCount = 0;
                    boolean singleCheckedUninstalled = false;
                    for (int i = 0; i < n; i++) {
                        final int idx = i;
                        final DiscoveredDevice d = onlineList.get(i);
                        final boolean eligible = boxBound[i] && (!d.legadoRunning || autoStopRunningLegado);
                        final boolean effectiveChecked = showCheckboxes ? legChecked[i] : eligible;
                        if (eligible) legEligibleCount++;
                        if (eligible && effectiveChecked) legSelectedCount++;

                        String curLeg = d.legadoVersion != null ? d.legadoVersion.trim() : "";
                        boolean isUninstalled = curLeg.isEmpty();
                        boolean needsLegUpdate = !legTargetVer.isEmpty()
                                && (isUninstalled || DeviceModels.compareSemver(curLeg, legTargetVer) < 0);

                        InlineUpdateRowState inlineSt = inlineLegStates.get(d.deviceId);
                        String badgeText;
                        int badgeColor;
                        int badgeBgCol;
                        String subErr = "";
                        if (inlineSt != null) {
                            badgeText = inlineSt.badgeText;
                            if (inlineSt.failed) {
                                badgeColor = errColor;
                                badgeBgCol = errSoft;
                                subErr = inlineSt.detailText;
                            } else if (inlineSt.done) {
                                badgeColor = okColor;
                                badgeBgCol = okSoft;
                            } else {
                                badgeColor = infoColor;
                                badgeBgCol = infoSoft;
                            }
                        } else if (!boxBound[i]) {
                            badgeText = "未绑定";
                            badgeColor = mutedColor;
                            badgeBgCol = softBg;
                        } else if (d.legadoRunning) {
                            badgeText = autoStopRunningLegado ? "将先停止" : "阅读中";
                            badgeColor = autoStopRunningLegado ? infoColor : warnColor;
                            badgeBgCol = autoStopRunningLegado ? infoSoft : warnSoft;
                        } else if (needsLegUpdate) {
                            badgeText = isUninstalled ? "可安装" : "可更新";
                            badgeColor = okColor;
                            badgeBgCol = okSoft;
                        } else if (!legTargetVer.isEmpty()) {
                            badgeText = "已最新";
                            badgeColor = mutedColor;
                            badgeBgCol = softBg;
                        } else {
                            badgeText = "就绪";
                            badgeColor = okColor;
                            badgeBgCol = okSoft;
                        }

                        if (eligible && effectiveChecked && needsLegUpdate) {
                            legUpdatableCheckedCount++;
                            if (legUpdatableCheckedCount == 1 && isUninstalled) {
                                singleCheckedUninstalled = true;
                            } else {
                                singleCheckedUninstalled = false;
                            }
                        }

                        String legLabel = DeviceModels.formatVersionTag(d.legadoVersion);
                        if (legLabel.isEmpty()) legLabel = "未安装";
                        View row = makeUpdateChecklistRow(
                                d.displayName(),
                                legLabel,
                                showCheckboxes,
                                effectiveChecked && eligible,
                                eligible && !batchRunning[0],
                                badgeText,
                                badgeColor,
                                badgeBgCol,
                                subErr,
                                errColor,
                                rowBg,
                                borderCol,
                                inkColor,
                                mutedColor,
                                priBg,
                                priFg,
                                new View.OnClickListener() {
                                    @Override
                                    public void onClick(View v) {
                                        if (batchRunning[0]) return;
                                        if (!boxBound[idx]) {
                                            toastWarn("请先点击该设备卡片完成绑定");
                                            return;
                                        }
                                        if (d.legadoRunning && !autoStopRunningLegado) {
                                            toastWarn("开源阅读运行中，可开启上方「自动停止」开关");
                                            return;
                                        }
                                        if (!showCheckboxes) return;
                                        legChecked[idx] = !legChecked[idx];
                                        run();
                                    }
                                }
                        );
                        if (i == n - 1 && row.getLayoutParams() instanceof LinearLayout.LayoutParams) {
                            ((LinearLayout.LayoutParams) row.getLayoutParams()).bottomMargin = 0;
                        }
                        rowsWrap.addView(row);
                    }

                    boolean allLegChecked = legEligibleCount > 0 && legSelectedCount == legEligibleCount;
                    selectToolbar.setVisibility(showCheckboxes ? View.VISIBLE : View.GONE);
                    selectCountTv.setText("可选 " + legSelectedCount + "/" + legEligibleCount + " 台");
                    selectAllBtn.setText(allLegChecked ? "取消全选" : "全选");
                    selectAllBtn.setEnabled(legEligibleCount > 0 && !batchRunning[0]);
                    selectAllBtn.setAlpha(legEligibleCount > 0 && !batchRunning[0] ? 1f : 0.45f);

                    if (batchRunning[0]) {
                        panelPrimaryBtn.setText("正在更新中…");
                        panelPrimaryBtn.setEnabled(false);
                        panelPrimaryBtn.setAlpha(0.55f);
                        boxLocalLink.setVisibility(View.VISIBLE);
                        boxLocalLink.setAlpha(0.45f);
                    } else if (!lastFailedLegTargets.isEmpty() && legHasDownload) {
                        panelPrimaryBtn.setText("重试失败项 (" + lastFailedLegTargets.size() + " 台)");
                        panelPrimaryBtn.setEnabled(true);
                        panelPrimaryBtn.setAlpha(1f);
                        boxLocalLink.setVisibility(View.VISIBLE);
                        boxLocalLink.setAlpha(legSelectedCount > 0 ? 1f : 0.45f);
                    } else if (legHasDownload && legUpdatableCheckedCount > 0) {
                        if (legUpdatableCheckedCount == 1 && singleCheckedUninstalled) {
                            panelPrimaryBtn.setText("一键在线安装 " + DeviceModels.formatVersionTag(legTargetVer));
                        } else if (showCheckboxes) {
                            panelPrimaryBtn.setText("一键在线更新 (" + legUpdatableCheckedCount + " 台)");
                        } else {
                            panelPrimaryBtn.setText("一键更新至 " + DeviceModels.formatVersionTag(legTargetVer));
                        }
                        panelPrimaryBtn.setEnabled(true);
                        panelPrimaryBtn.setAlpha(1f);
                        boxLocalLink.setVisibility(View.VISIBLE);
                        boxLocalLink.setAlpha(legSelectedCount > 0 ? 1f : 0.45f);
                    } else if (legHasDownload && legSelectedCount > 0) {
                        panelPrimaryBtn.setText("所选设备已是最新");
                        panelPrimaryBtn.setEnabled(false);
                        panelPrimaryBtn.setAlpha(0.45f);
                        boxLocalLink.setVisibility(View.VISIBLE);
                        boxLocalLink.setAlpha(1f);
                    } else if (!legHasDownload && legSelectedCount > 0) {
                        panelPrimaryBtn.setText(showCheckboxes
                                ? ("选择本地安装包并更新 (" + legSelectedCount + " 台)")
                                : "选择本地安装包 (.zip)");
                        panelPrimaryBtn.setEnabled(true);
                        panelPrimaryBtn.setAlpha(1f);
                        boxLocalLink.setVisibility(View.GONE);
                    } else {
                        panelPrimaryBtn.setText("暂无可更新设备");
                        panelPrimaryBtn.setEnabled(false);
                        panelPrimaryBtn.setAlpha(0.45f);
                        boxLocalLink.setVisibility(View.GONE);
                    }
                }
            }
        };

        tabBoxBtn.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                if (activeTab[0] == 0) return;
                activeTab[0] = 0;
                refreshDialogState.run();
            }
        });
        tabLegBtn.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                if (activeTab[0] == 1) return;
                activeTab[0] = 1;
                refreshDialogState.run();
            }
        });

        changelogToggle.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                if (activeTab[0] == 0) {
                    changelogExpanded[0] = !changelogExpanded[0];
                } else {
                    legChangelogExpanded[0] = !legChangelogExpanded[0];
                }
                refreshDialogState.run();
            }
        });

        selectAllBtn.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                if (activeTab[0] == 0) {
                    if (batchRunning[0]) return;
                    int boundTotal = 0;
                    int curChecked = 0;
                    for (int i = 0; i < n; i++) {
                        if (boxBound[i]) {
                            boundTotal++;
                            if (boxChecked[i]) curChecked++;
                        }
                    }
                    boolean next = curChecked < boundTotal;
                    for (int i = 0; i < n; i++) {
                        if (boxBound[i]) boxChecked[i] = next;
                    }
                } else {
                    int elTotal = 0;
                    int curChecked = 0;
                    for (int i = 0; i < n; i++) {
                        boolean el = boxBound[i] && (!onlineList.get(i).legadoRunning || autoStopRunningLegado);
                        if (el) {
                            elTotal++;
                            if (legChecked[i]) curChecked++;
                        }
                    }
                    boolean next = curChecked < elTotal;
                    for (int i = 0; i < n; i++) {
                        boolean el = boxBound[i] && (!onlineList.get(i).legadoRunning || autoStopRunningLegado);
                        if (el) legChecked[i] = next;
                    }
                }
                refreshDialogState.run();
            }
        });

        stopRow.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                autoStopRunningLegado = !autoStopRunningLegado;
                for (int i = 0; i < n; i++) {
                    DiscoveredDevice d = onlineList.get(i);
                    if (boxBound[i] && d.legadoRunning) {
                        legChecked[i] = autoStopRunningLegado;
                    }
                }
                refreshDialogState.run();
            }
        });

        panelPrimaryBtn.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                if (activeTab[0] == 0) {
                    if (batchRunning[0]) return;
                    SelfUpdateCheckResult chk = latestCheck[0];
                    if (chk == null || !chk.ok || chk.downloadUrl.isEmpty()) return;
                    final List<DiscoveredDevice> chosen;
                    if (!lastFailedBoxTargets.isEmpty()) {
                        chosen = new ArrayList<>(lastFailedBoxTargets);
                    } else {
                        chosen = new ArrayList<>();
                        for (int i = 0; i < n; i++) {
                            DiscoveredDevice d = onlineList.get(i);
                            boolean isSelected = !showCheckboxes || boxChecked[i];
                            if (boxBound[i] && isSelected
                                    && DeviceModels.compareSemver(d.version, chk.latestVersion) < 0) {
                                chosen.add(d);
                            }
                        }
                    }
                    if (chosen.isEmpty()) return;
                    executeInlineOnlineBoxBatch(
                            sessionId,
                            chosen,
                            chk,
                            batchRunning,
                            inlineBoxStates,
                            lastFailedBoxTargets,
                            refreshDialogState
                    );
                } else {
                    if (batchRunning[0]) return;
                    SelfUpdateCheckResult legChk = latestLegCheck[0];
                    boolean legHasDownload = legChk != null && legChk.ok && !legChk.downloadUrl.isEmpty();
                    if (legHasDownload && !lastFailedLegTargets.isEmpty()) {
                        executeInlineOnlineLegadoBatch(
                                sessionId,
                                new ArrayList<>(lastFailedLegTargets),
                                legChk,
                                batchRunning,
                                inlineLegStates,
                                lastFailedLegTargets,
                                refreshDialogState
                        );
                        return;
                    }
                    if (legHasDownload) {
                        final List<DiscoveredDevice> remoteChosen = new ArrayList<>();
                        for (int i = 0; i < n; i++) {
                            DiscoveredDevice d = onlineList.get(i);
                            boolean el = boxBound[i] && (!d.legadoRunning || autoStopRunningLegado);
                            boolean isSelected = !showCheckboxes || legChecked[i];
                            String curLeg = d.legadoVersion != null ? d.legadoVersion.trim() : "";
                            boolean needs = !legChk.latestVersion.isEmpty()
                                    && (curLeg.isEmpty() || DeviceModels.compareSemver(curLeg, legChk.latestVersion) < 0);
                            if (el && isSelected && needs) {
                                remoteChosen.add(d);
                            }
                        }
                        if (!remoteChosen.isEmpty()) {
                            executeInlineOnlineLegadoBatch(
                                    sessionId,
                                    remoteChosen,
                                    legChk,
                                    batchRunning,
                                    inlineLegStates,
                                    lastFailedLegTargets,
                                    refreshDialogState
                            );
                            return;
                        }
                    }
                    final List<DiscoveredDevice> chosen = new ArrayList<>();
                    for (int i = 0; i < n; i++) {
                        DiscoveredDevice d = onlineList.get(i);
                        boolean el = boxBound[i] && (!d.legadoRunning || autoStopRunningLegado);
                        boolean isSelected = !showCheckboxes || legChecked[i];
                        if (el && isSelected) chosen.add(d);
                    }
                    if (chosen.isEmpty()) return;
                    pendingLocalUpdateTargets = chosen;
                    dismissModernModalSheet(new Runnable() {
                        @Override
                        public void run() {
                            launchBatchZipPicker(REQ_BATCH_LEGADO_ZIP, "选择开源阅读安装包 (.zip)");
                        }
                    });
                }
            }
        });

        boxLocalLink.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                if (batchRunning[0]) {
                    toastWarn("正在在线更新中，请稍候");
                    return;
                }
                final boolean isBoxTab = activeTab[0] == 0;
                final List<DiscoveredDevice> chosen = new ArrayList<>();
                for (int i = 0; i < n; i++) {
                    boolean el = isBoxTab ? boxBound[i] : (boxBound[i] && (!onlineList.get(i).legadoRunning || autoStopRunningLegado));
                    boolean isSelected = !showCheckboxes || (isBoxTab ? boxChecked[i] : legChecked[i]);
                    if (el && isSelected) chosen.add(onlineList.get(i));
                }
                if (chosen.isEmpty()) {
                    for (int i = 0; i < n; i++) {
                        boolean el = isBoxTab ? boxBound[i] : (boxBound[i] && (!onlineList.get(i).legadoRunning || autoStopRunningLegado));
                        if (el) chosen.add(onlineList.get(i));
                    }
                }
                if (chosen.isEmpty()) {
                    toastWarn(isBoxTab ? "请先绑定至少一台在线 Kindle" : "暂无可执行更新的在线 Kindle");
                    return;
                }
                pendingLocalUpdateTargets = chosen;
                dismissModernModalSheet(new Runnable() {
                    @Override
                    public void run() {
                        launchBatchZipPicker(
                                isBoxTab ? REQ_BATCH_BOX_ZIP : REQ_BATCH_LEGADO_ZIP,
                                isBoxTab ? "选择 LegadoBox 安装包 (.zip)" : "选择开源阅读安装包 (.zip)"
                        );
                    }
                });
            }
        });

        final Runnable triggerReleaseCheck = new Runnable() {
            @Override
            public void run() {
                boxChecking[0] = true;
                refreshDialogState.run();
                bgExecutor.submit(new Runnable() {
                    @Override
                    public void run() {
                        SelfUpdateCheckResult found = null;
                        for (int i = 0; i < n; i++) {
                            if (!boxBound[i]) continue;
                            DiscoveredDevice d = onlineList.get(i);
                            BoundDevice b = store.findById(d.deviceId);
                            String tok = b != null ? b.clientToken : "";
                            SelfUpdateCheckResult res = KindleBoxApi.checkBoxSelfUpdate(d.ip, d.port, tok);
                            if (res.ok) {
                                found = res;
                                break;
                            }
                            if (found == null) found = res;
                        }
                        final SelfUpdateCheckResult finalRes = found;
                        runOnUiThread(new Runnable() {
                            @Override
                            public void run() {
                                if (!modalOpen || updateSheetSessionSeq != sessionId) return;
                                boxChecking[0] = false;
                                latestCheck[0] = finalRes;
                                if (finalRes != null && finalRes.ok && !finalRes.latestVersion.isEmpty()) {
                                    boolean anyUp = false;
                                    for (int i = 0; i < n; i++) {
                                        boolean up = boxBound[i]
                                                && DeviceModels.compareSemver(onlineList.get(i).version, finalRes.latestVersion) < 0;
                                        if (up) anyUp = true;
                                    }
                                    if (anyUp) {
                                        for (int i = 0; i < n; i++) {
                                            boxChecked[i] = boxBound[i]
                                                    && DeviceModels.compareSemver(onlineList.get(i).version, finalRes.latestVersion) < 0;
                                        }
                                    }
                                    if (!finalRes.releaseNotes.isEmpty()) {
                                        changelogToggle.setVisibility(View.VISIBLE);
                                        changelogBody.setText(MarkdownRenderer.render(
                                                MainActivity.this,
                                                finalRes.releaseNotes.trim(),
                                                inkColor,
                                                mutedColor,
                                                infoColor,
                                                softBg
                                        ));
                                        changelogBody.setVisibility(changelogExpanded[0] ? View.VISIBLE : View.GONE);
                                    } else {
                                        changelogToggle.setVisibility(View.GONE);
                                        changelogBody.setVisibility(View.GONE);
                                    }
                                }
                                refreshDialogState.run();
                            }
                        });
                    }
                });
            }
        };

        final boolean[] legForceNext = new boolean[]{false};
        final Runnable triggerLegadoReleaseCheck = new Runnable() {
            @Override
            public void run() {
                final boolean force = legForceNext[0];
                legForceNext[0] = false;
                legChecking[0] = true;
                refreshDialogState.run();
                bgExecutor.submit(new Runnable() {
                    @Override
                    public void run() {
                        SelfUpdateCheckResult found = null;
                        for (int i = 0; i < n; i++) {
                            if (!boxBound[i]) continue;
                            DiscoveredDevice d = onlineList.get(i);
                            BoundDevice b = store.findById(d.deviceId);
                            String tok = b != null ? b.clientToken : "";
                            SelfUpdateCheckResult res = KindleBoxApi.checkLegadoRemoteUpdate(d.ip, d.port, tok, force);
                            if (res.ok) {
                                found = res;
                                break;
                            }
                            if (found == null) found = res;
                        }
                        final SelfUpdateCheckResult finalRes = found;
                        runOnUiThread(new Runnable() {
                            @Override
                            public void run() {
                                if (!modalOpen || updateSheetSessionSeq != sessionId) return;
                                legChecking[0] = false;
                                latestLegCheck[0] = finalRes;
                                if (finalRes != null && finalRes.ok && !finalRes.latestVersion.isEmpty()) {
                                    boolean anyUp = false;
                                    for (int i = 0; i < n; i++) {
                                        DiscoveredDevice d = onlineList.get(i);
                                        String curLeg = d.legadoVersion != null ? d.legadoVersion.trim() : "";
                                        boolean up = boxBound[i]
                                                && (!d.legadoRunning || autoStopRunningLegado)
                                                && (curLeg.isEmpty() || DeviceModels.compareSemver(curLeg, finalRes.latestVersion) < 0);
                                        if (up) anyUp = true;
                                    }
                                    if (anyUp) {
                                        for (int i = 0; i < n; i++) {
                                            DiscoveredDevice d = onlineList.get(i);
                                            String curLeg = d.legadoVersion != null ? d.legadoVersion.trim() : "";
                                            legChecked[i] = boxBound[i]
                                                    && (!d.legadoRunning || autoStopRunningLegado)
                                                    && (curLeg.isEmpty() || DeviceModels.compareSemver(curLeg, finalRes.latestVersion) < 0);
                                        }
                                    }
                                }
                                refreshDialogState.run();
                            }
                        });
                    }
                });
            }
        };

        globalCheckBtn.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                if (appApkDownloadInFlight.get() || batchRunning[0]) {
                    toastWarn("更新进行中，请稍候");
                    return;
                }
                triggerAppReleaseCheck.run();
                triggerReleaseCheck.run();
                legForceNext[0] = true;
                triggerLegadoReleaseCheck.run();
            }
        });

        refreshDialogState.run();
        showModernModalSheet(
                null,
                null,
                sheetRoot,
                null,
                false,
                null,
                "关闭",
                new View.OnClickListener() {
                    @Override
                    public void onClick(View v) {
                        if (modalCancelable) {
                            dismissModernModalSheet(null);
                        }
                    }
                },
                null,
                true
        );
        triggerAppReleaseCheck.run();
        triggerReleaseCheck.run();
        legForceNext[0] = true;
        triggerLegadoReleaseCheck.run();
    }

    private View makeUpdateChecklistRow(
            String name,
            String verText,
            boolean showCheckbox,
            boolean checked,
            boolean enabled,
            String badgeText,
            int badgeColor,
            int badgeBgColor,
            String subErrorText,
            int errColor,
            int rowBg,
            int borderCol,
            int inkColor,
            int mutedColor,
            int priBg,
            int priFg,
            View.OnClickListener onClick
    ) {
        LinearLayout row = new LinearLayout(this);
        row.setOrientation(LinearLayout.HORIZONTAL);
        row.setGravity(Gravity.CENTER_VERTICAL);
        row.setPadding(dp(10), dp(8), dp(10), dp(8));
        row.setBackground(makeRoundedBg(rowBg, borderCol, dp(11)));
        row.setAlpha(enabled ? 1f : 0.62f);
        row.setOnClickListener(onClick);
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        lp.bottomMargin = dp(6);
        row.setLayoutParams(lp);

        if (showCheckbox) {
            TextView cb = new TextView(this);
            cb.setGravity(Gravity.CENTER);
            cb.setText(checked ? "✓" : "");
            cb.setTextColor(priFg);
            cb.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11);
            cb.setTypeface(Typeface.DEFAULT_BOLD);
            GradientDrawable cbBg = new GradientDrawable();
            cbBg.setCornerRadius(dp(5));
            cbBg.setColor(checked ? priBg : Color.TRANSPARENT);
            cbBg.setStroke(dp(1), checked ? priBg : (0x44888888));
            cb.setBackground(cbBg);
            LinearLayout.LayoutParams cbLp = new LinearLayout.LayoutParams(dp(18), dp(18));
            cbLp.setMarginEnd(dp(9));
            row.addView(cb, cbLp);
        }

        LinearLayout infoCol = new LinearLayout(this);
        infoCol.setOrientation(LinearLayout.VERTICAL);

        LinearLayout nameLine = new LinearLayout(this);
        nameLine.setOrientation(LinearLayout.HORIZONTAL);
        nameLine.setGravity(Gravity.CENTER_VERTICAL);

        TextView nameTv = new TextView(this);
        nameTv.setText(name);
        nameTv.setTextColor(inkColor);
        nameTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
        nameTv.setTypeface(Typeface.DEFAULT_BOLD);
        nameTv.setSingleLine(true);
        nameTv.setEllipsize(TextUtils.TruncateAt.END);
        nameLine.addView(nameTv, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        if (verText != null && !verText.isEmpty()) {
            TextView verTv = new TextView(this);
            verTv.setText(verText);
            verTv.setTextColor(mutedColor);
            verTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11.5f);
            verTv.setPadding(dp(6), 0, dp(6), 0);
            nameLine.addView(verTv);
        }
        infoCol.addView(nameLine);

        if (subErrorText != null && !subErrorText.isEmpty()) {
            TextView errTv = new TextView(this);
            errTv.setText(subErrorText);
            errTv.setTextColor(errColor);
            errTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11f);
            errTv.setPadding(0, dp(2), dp(6), 0);
            infoCol.addView(errTv);
        }

        row.addView(infoCol, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        TextView badge = new TextView(this);
        badge.setText(badgeText);
        badge.setTextColor(badgeColor);
        badge.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11);
        badge.setTypeface(Typeface.DEFAULT_BOLD);
        badge.setPadding(dp(8), dp(3), dp(8), dp(3));
        GradientDrawable bBg = new GradientDrawable();
        bBg.setColor(badgeBgColor);
        bBg.setCornerRadius(dp(99));
        badge.setBackground(bBg);
        row.addView(badge);
        return row;
    }

    private void confirmBatchLocalZip(final Uri fileUri, final boolean isBox) {
        List<DiscoveredDevice> chosen = pendingLocalUpdateTargets;
        pendingLocalUpdateTargets = null;
        if (chosen == null || chosen.isEmpty()) {
            chosen = new ArrayList<>();
            for (DiscoveredDevice d : collectOrderedOnlineDevices()) {
                BoundDevice b = store.findById(d.deviceId);
                boolean boundOk = !d.requirePin || (b != null && !b.clientToken.isEmpty());
                if (!boundOk) continue;
                if (!isBox && d.legadoRunning && !autoStopRunningLegado) continue;
                chosen.add(d);
            }
        }
        if (chosen.isEmpty()) {
            toastWarn("暂无可执行更新的在线设备");
            return;
        }
        final List<DiscoveredDevice> targets = chosen;
        SharedFileItem meta = resolveSharedFile(fileUri, "application/zip");
        final boolean dark = activeBarDark;
        int inkCol = dark ? Color.parseColor("#F3F4F6") : Color.parseColor("#111827");
        int mutedCol = dark ? Color.parseColor("#9CA3AF") : Color.parseColor("#6B7280");
        int infoCol = dark ? Color.parseColor("#60A5FA") : Color.parseColor("#2563EB");
        int boxBg = dark ? Color.parseColor("#1F232B") : Color.parseColor("#F5F6F8");

        LinearLayout infoBox = new LinearLayout(this);
        infoBox.setOrientation(LinearLayout.VERTICAL);
        infoBox.setPadding(dp(12), dp(11), dp(12), dp(11));
        infoBox.setBackground(makeRoundedBg(boxBg, dark ? 0x1EFFFFFF : 0x120F172A, dp(12)));

        TextView pkgTv = new TextView(this);
        pkgTv.setText("安装包：" + meta.fileName);
        pkgTv.setTextColor(inkCol);
        pkgTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
        pkgTv.setTypeface(Typeface.DEFAULT_BOLD);
        infoBox.addView(pkgTv);

        StringBuilder names = new StringBuilder();
        boolean hasRunningTarget = false;
        for (int i = 0; i < targets.size(); i++) {
            if (i > 0) names.append("、");
            names.append(targets.get(i).displayName());
            if (targets.get(i).legadoRunning) hasRunningTarget = true;
        }
        TextView devTv = new TextView(this);
        devTv.setText("目标设备：" + names);
        devTv.setTextColor(mutedCol);
        devTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12);
        devTv.setPadding(0, dp(4), 0, 0);
        infoBox.addView(devTv);

        if (!isBox && autoStopRunningLegado && hasRunningTarget) {
            TextView noteTv = new TextView(this);
            noteTv.setText("• 推送前将自动停止运行中的开源阅读");
            noteTv.setTextColor(infoCol);
            noteTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11.5f);
            noteTv.setPadding(0, dp(5), 0, 0);
            infoBox.addView(noteTv);
        }

        showModernModalSheet(
                isBox ? "确认本地更新 LegadoBox" : "确认更新开源阅读",
                "共选中 " + targets.size() + " 台设备",
                infoBox,
                "立即推送",
                false,
                new View.OnClickListener() {
                    @Override
                    public void onClick(View v) {
                        dismissModernModalSheet(new Runnable() {
                            @Override
                            public void run() {
                                runBatchLocalUpdate(fileUri, isBox, targets);
                            }
                        });
                    }
                },
                "取消",
                new View.OnClickListener() {
                    @Override
                    public void onClick(View v) {
                        dismissModernModalSheet(null);
                    }
                },
                null,
                true
        );
    }

    private static final class BatchRowUi {
        final TextView pctTv;
        final View barFill;
        final View barTrack;
        final TextView stageTv;

        BatchRowUi(TextView pctTv, View barFill, View barTrack, TextView stageTv) {
            this.pctTv = pctTv;
            this.barFill = barFill;
            this.barTrack = barTrack;
            this.stageTv = stageTv;
        }
    }

    private void launchBatchZipPicker(int reqCode, String chooserTitle) {
        Intent intent = new Intent(Intent.ACTION_GET_CONTENT);
        intent.addCategory(Intent.CATEGORY_OPENABLE);
        intent.setType("*/*");
        intent.putExtra(Intent.EXTRA_MIME_TYPES, new String[]{"application/zip", "application/x-zip-compressed", "application/octet-stream"});
        try {
            awaitingInternalActivityResult = true;
            startActivityForResult(Intent.createChooser(intent, chooserTitle), reqCode);
        } catch (Exception e) {
            awaitingInternalActivityResult = false;
            toastErr("无法打开文件选择器");
        }
    }

    private List<DiscoveredDevice> collectOrderedOnlineDevices() {
        List<BoundDevice> saved = store.list();
        Map<String, DiscoveredDevice> snapshot;
        synchronized (onlineMap) {
            snapshot = new LinkedHashMap<>(onlineMap);
        }
        List<DiscoveredDevice> out = new ArrayList<>();
        for (BoundDevice b : saved) {
            DiscoveredDevice on = snapshot.remove(b.deviceId);
            if (on != null) out.add(on);
        }
        out.addAll(snapshot.values());
        return out;
    }

    private void executeInlineOnlineBoxBatch(
            final int sessionId,
            final List<DiscoveredDevice> targets,
            final SelfUpdateCheckResult preChecked,
            final boolean[] batchRunning,
            final Map<String, InlineUpdateRowState> inlineStates,
            final List<DiscoveredDevice> failedTargetsOut,
            final Runnable refreshUi
    ) {
        batchRunning[0] = true;
        modalCancelable = false;
        failedTargetsOut.clear();
        for (DiscoveredDevice d : targets) {
            InlineUpdateRowState st = new InlineUpdateRowState();
            st.badgeText = "等待";
            st.inProgress = true;
            inlineStates.put(d.deviceId, st);
        }
        refreshUi.run();

        bgExecutor.submit(new Runnable() {
            @Override
            public void run() {
                int updated = 0;
                int latestCnt = 0;
                int skipped = 0;
                final List<DiscoveredDevice> failed = new ArrayList<>();

                SelfUpdateCheckResult check = preChecked;
                if (check == null || check.downloadUrl.isEmpty()) {
                    for (DiscoveredDevice dev : targets) {
                        BoundDevice b = store.findById(dev.deviceId);
                        String tok = b != null ? b.clientToken : "";
                        if (dev.requirePin && tok.isEmpty()) continue;
                        SelfUpdateCheckResult res = KindleBoxApi.checkBoxSelfUpdate(dev.ip, dev.port, tok);
                        if (res.ok) {
                            check = res;
                            break;
                        }
                    }
                }

                if (check == null || !check.ok || check.downloadUrl.isEmpty()) {
                    final String err = (check != null && !check.error.isEmpty()) ? check.error : "未获取到可用更新包，请确认 Kindle 可访问网络";
                    runOnUiThread(new Runnable() {
                        @Override
                        public void run() {
                            for (DiscoveredDevice d : targets) {
                                InlineUpdateRowState st = new InlineUpdateRowState();
                                st.badgeText = "失败";
                                st.detailText = err;
                                st.failed = true;
                                inlineStates.put(d.deviceId, st);
                                failedTargetsOut.add(d);
                            }
                            batchRunning[0] = false;
                            modalCancelable = true;
                            if (modalOpen && updateSheetSessionSeq == sessionId) {
                                refreshUi.run();
                            }
                            toastWarn("检查失败：" + err);
                        }
                    });
                    return;
                }

                final String dlUrl = check.downloadUrl;
                final String sha = check.expectedSha256;
                final String targetVer = check.latestVersion;

                for (int i = 0; i < targets.size(); i++) {
                    final DiscoveredDevice dev = targets.get(i);
                    BoundDevice b = store.findById(dev.deviceId);
                    String tok = b != null ? b.clientToken : "";

                    if (dev.requirePin && tok.isEmpty()) {
                        skipped++;
                        runOnUiThread(new Runnable() {
                            @Override
                            public void run() {
                                InlineUpdateRowState st = new InlineUpdateRowState();
                                st.badgeText = "未绑定";
                                inlineStates.put(dev.deviceId, st);
                                if (modalOpen && updateSheetSessionSeq == sessionId) refreshUi.run();
                            }
                        });
                        continue;
                    }
                    if (!targetVer.isEmpty() && DeviceModels.compareSemver(dev.version, targetVer) >= 0) {
                        latestCnt++;
                        runOnUiThread(new Runnable() {
                            @Override
                            public void run() {
                                InlineUpdateRowState st = new InlineUpdateRowState();
                                st.badgeText = "已最新";
                                st.done = true;
                                inlineStates.put(dev.deviceId, st);
                                if (modalOpen && updateSheetSessionSeq == sessionId) refreshUi.run();
                            }
                        });
                        continue;
                    }

                    runOnUiThread(new Runnable() {
                        @Override
                        public void run() {
                            InlineUpdateRowState st = new InlineUpdateRowState();
                            st.badgeText = "下载中…";
                            st.inProgress = true;
                            inlineStates.put(dev.deviceId, st);
                            if (modalOpen && updateSheetSessionSeq == sessionId) refreshUi.run();
                        }
                    });

                    ActionResult res = KindleBoxApi.triggerBoxRemoteUpdate(dev.ip, dev.port, tok, dlUrl, sha);
                    if (!res.ok) {
                        failed.add(dev);
                        final String err = res.error.isEmpty() ? "更新失败" : res.error;
                        runOnUiThread(new Runnable() {
                            @Override
                            public void run() {
                                InlineUpdateRowState st = new InlineUpdateRowState();
                                st.badgeText = "失败";
                                st.detailText = err;
                                st.failed = true;
                                inlineStates.put(dev.deviceId, st);
                                if (modalOpen && updateSheetSessionSeq == sessionId) refreshUi.run();
                            }
                        });
                        continue;
                    }

                    runOnUiThread(new Runnable() {
                        @Override
                        public void run() {
                            InlineUpdateRowState st = new InlineUpdateRowState();
                            st.badgeText = "重启中…";
                            st.inProgress = true;
                            inlineStates.put(dev.deviceId, st);
                            if (modalOpen && updateSheetSessionSeq == sessionId) refreshUi.run();
                        }
                    });

                    DiscoveredDevice refreshed = waitBoxRestart(dev, targetVer);
                    if (refreshed != null) {
                        synchronized (onlineMap) {
                            onlineMap.put(refreshed.deviceId, refreshed);
                        }
                        if (store.findById(refreshed.deviceId) != null) {
                            store.upsertDiscovered(refreshed, false);
                        }
                        dev.version = refreshed.version;
                    } else if (!targetVer.isEmpty()) {
                        dev.version = targetVer;
                        if (store.findById(dev.deviceId) != null) {
                            store.upsertDiscovered(dev, false);
                        }
                    }
                    updated++;
                    runOnUiThread(new Runnable() {
                        @Override
                        public void run() {
                            InlineUpdateRowState st = new InlineUpdateRowState();
                            st.badgeText = "已更新";
                            st.done = true;
                            inlineStates.put(dev.deviceId, st);
                            if (modalOpen && updateSheetSessionSeq == sessionId) refreshUi.run();
                        }
                    });
                }

                final int fUpdated = updated;
                final int fLatest = latestCnt;
                final int fSkipped = skipped;
                final String summary = buildBatchSummary("Box 更新完成", updated, latestCnt, skipped, failed.size());
                runOnUiThread(new Runnable() {
                    @Override
                    public void run() {
                        failedTargetsOut.clear();
                        failedTargetsOut.addAll(failed);
                        batchRunning[0] = false;
                        modalCancelable = true;
                        if (modalOpen && updateSheetSessionSeq == sessionId) {
                            refreshUi.run();
                        }
                        renderHubList();
                        if (!failed.isEmpty()) {
                            toastWarn(summary);
                        } else if (fUpdated + fLatest > 0) {
                            toastOk(summary);
                        } else if (fSkipped > 0) {
                            toast(summary);
                        }
                    }
                });
            }
        });
    }

    private void executeInlineOnlineLegadoBatch(
            final int sessionId,
            final List<DiscoveredDevice> targets,
            final SelfUpdateCheckResult preChecked,
            final boolean[] batchRunning,
            final Map<String, InlineUpdateRowState> inlineStates,
            final List<DiscoveredDevice> failedTargetsOut,
            final Runnable refreshUi
    ) {
        batchRunning[0] = true;
        modalCancelable = false;
        failedTargetsOut.clear();
        for (DiscoveredDevice d : targets) {
            InlineUpdateRowState st = new InlineUpdateRowState();
            st.badgeText = "等待";
            st.inProgress = true;
            inlineStates.put(d.deviceId, st);
        }
        refreshUi.run();

        bgExecutor.submit(new Runnable() {
            @Override
            public void run() {
                int updated = 0;
                int latestCnt = 0;
                int skipped = 0;
                final List<DiscoveredDevice> failed = new ArrayList<>();

                SelfUpdateCheckResult check = preChecked;
                if (check == null || check.downloadUrl.isEmpty()) {
                    for (DiscoveredDevice dev : targets) {
                        BoundDevice b = store.findById(dev.deviceId);
                        String tok = b != null ? b.clientToken : "";
                        if (dev.requirePin && tok.isEmpty()) continue;
                        SelfUpdateCheckResult res = KindleBoxApi.checkLegadoRemoteUpdate(dev.ip, dev.port, tok, false);
                        if (res.ok) {
                            check = res;
                            break;
                        }
                    }
                }

                if (check == null || !check.ok || check.downloadUrl.isEmpty()) {
                    final String err = (check != null && !check.error.isEmpty())
                            ? check.error
                            : "无法连接 CNB 下载源，请改用本地安装包更新";
                    runOnUiThread(new Runnable() {
                        @Override
                        public void run() {
                            for (DiscoveredDevice d : targets) {
                                InlineUpdateRowState st = new InlineUpdateRowState();
                                st.badgeText = "失败";
                                st.detailText = err;
                                st.failed = true;
                                inlineStates.put(d.deviceId, st);
                                failedTargetsOut.add(d);
                            }
                            batchRunning[0] = false;
                            modalCancelable = true;
                            if (modalOpen && updateSheetSessionSeq == sessionId) {
                                refreshUi.run();
                            }
                            toastWarn("检查失败：" + err);
                        }
                    });
                    return;
                }

                final String dlUrl = check.downloadUrl;
                final String sha = check.expectedSha256;
                final String targetVer = check.latestVersion;

                for (int i = 0; i < targets.size(); i++) {
                    final DiscoveredDevice dev = targets.get(i);
                    BoundDevice b = store.findById(dev.deviceId);
                    String tok = b != null ? b.clientToken : "";

                    if (dev.requirePin && tok.isEmpty()) {
                        skipped++;
                        runOnUiThread(new Runnable() {
                            @Override
                            public void run() {
                                InlineUpdateRowState st = new InlineUpdateRowState();
                                st.badgeText = "未绑定";
                                inlineStates.put(dev.deviceId, st);
                                if (modalOpen && updateSheetSessionSeq == sessionId) refreshUi.run();
                            }
                        });
                        continue;
                    }
                    final String curLeg = dev.legadoVersion != null ? dev.legadoVersion.trim() : "";
                    final boolean wasUninstalled = curLeg.isEmpty();
                    if (!targetVer.isEmpty() && !wasUninstalled && DeviceModels.compareSemver(curLeg, targetVer) >= 0) {
                        latestCnt++;
                        runOnUiThread(new Runnable() {
                            @Override
                            public void run() {
                                InlineUpdateRowState st = new InlineUpdateRowState();
                                st.badgeText = "已最新";
                                st.done = true;
                                inlineStates.put(dev.deviceId, st);
                                if (modalOpen && updateSheetSessionSeq == sessionId) refreshUi.run();
                            }
                        });
                        continue;
                    }

                    if (dev.legadoRunning) {
                        if (!autoStopRunningLegado) {
                            skipped++;
                            runOnUiThread(new Runnable() {
                                @Override
                                public void run() {
                                    InlineUpdateRowState st = new InlineUpdateRowState();
                                    st.badgeText = "阅读中跳过";
                                    inlineStates.put(dev.deviceId, st);
                                    if (modalOpen && updateSheetSessionSeq == sessionId) refreshUi.run();
                                }
                            });
                            continue;
                        }
                        runOnUiThread(new Runnable() {
                            @Override
                            public void run() {
                                InlineUpdateRowState st = new InlineUpdateRowState();
                                st.badgeText = "停止阅读…";
                                st.inProgress = true;
                                inlineStates.put(dev.deviceId, st);
                                if (modalOpen && updateSheetSessionSeq == sessionId) refreshUi.run();
                            }
                        });
                        ActionResult stopRes = KindleBoxApi.stopLegado(dev.ip, dev.port, tok);
                        if (!stopRes.ok) {
                            failed.add(dev);
                            final String stopErr = stopRes.error.isEmpty() ? "退出开源阅读失败" : stopRes.error;
                            runOnUiThread(new Runnable() {
                                @Override
                                public void run() {
                                    InlineUpdateRowState st = new InlineUpdateRowState();
                                    st.badgeText = "失败";
                                    st.detailText = stopErr;
                                    st.failed = true;
                                    inlineStates.put(dev.deviceId, st);
                                    if (modalOpen && updateSheetSessionSeq == sessionId) refreshUi.run();
                                }
                            });
                            continue;
                        }
                        dev.legadoRunning = false;
                        try {
                            Thread.sleep(500L);
                        } catch (InterruptedException ignored) {
                        }
                    }

                    runOnUiThread(new Runnable() {
                        @Override
                        public void run() {
                            InlineUpdateRowState st = new InlineUpdateRowState();
                            st.badgeText = wasUninstalled ? "下载安装中…" : "下载更新中…";
                            st.inProgress = true;
                            inlineStates.put(dev.deviceId, st);
                            if (modalOpen && updateSheetSessionSeq == sessionId) refreshUi.run();
                        }
                    });

                    ActionResult res = KindleBoxApi.triggerLegadoRemoteUpdate(dev.ip, dev.port, tok, dlUrl, sha);
                    if (!res.ok) {
                        failed.add(dev);
                        final String err = res.error.isEmpty() ? (wasUninstalled ? "在线安装失败" : "在线更新失败") : res.error;
                        runOnUiThread(new Runnable() {
                            @Override
                            public void run() {
                                InlineUpdateRowState st = new InlineUpdateRowState();
                                st.badgeText = "失败";
                                st.detailText = err;
                                st.failed = true;
                                inlineStates.put(dev.deviceId, st);
                                if (modalOpen && updateSheetSessionSeq == sessionId) refreshUi.run();
                            }
                        });
                        continue;
                    }

                    if (!targetVer.isEmpty()) {
                        dev.legadoVersion = targetVer;
                        synchronized (onlineMap) {
                            DiscoveredDevice cachedDev = onlineMap.get(dev.deviceId);
                            if (cachedDev != null) cachedDev.legadoVersion = targetVer;
                        }
                        if (store.findById(dev.deviceId) != null) {
                            store.upsertDiscovered(dev, false);
                        }
                    }
                    updated++;
                    runOnUiThread(new Runnable() {
                        @Override
                        public void run() {
                            InlineUpdateRowState st = new InlineUpdateRowState();
                            st.badgeText = wasUninstalled ? "已安装" : "已更新";
                            st.done = true;
                            inlineStates.put(dev.deviceId, st);
                            if (modalOpen && updateSheetSessionSeq == sessionId) refreshUi.run();
                        }
                    });
                }

                final int fUpdated = updated;
                final int fLatest = latestCnt;
                final int fSkipped = skipped;
                final String summary = buildBatchSummary("开源阅读更新完成", updated, latestCnt, skipped, failed.size());
                runOnUiThread(new Runnable() {
                    @Override
                    public void run() {
                        failedTargetsOut.clear();
                        failedTargetsOut.addAll(failed);
                        batchRunning[0] = false;
                        modalCancelable = true;
                        if (modalOpen && updateSheetSessionSeq == sessionId) {
                            refreshUi.run();
                        }
                        renderHubList();
                        if (!failed.isEmpty()) {
                            toastWarn(summary);
                        } else if (fUpdated + fLatest > 0) {
                            toastOk(summary);
                        } else if (fSkipped > 0) {
                            toast(summary);
                        }
                    }
                });
            }
        });
    }

    private void runBatchLocalUpdate(final Uri fileUri, final boolean isBox, final List<DiscoveredDevice> targets) {
        if (targets == null || targets.isEmpty()) {
            toastWarn("暂无可执行更新的在线 Kindle");
            return;
        }
        SharedFileItem meta = resolveSharedFile(fileUri, "application/zip");
        final String fileName = meta.fileName;
        final List<BatchRowUi> rowUis = new ArrayList<>();
        final View[] dlgBtns = openBatchProgressDialog(
                isBox ? "批量本地更新 Box" : "批量更新开源阅读",
                fileName + " · " + targets.size() + " 台设备",
                targets,
                rowUis
        );
        final TextView doneBtn = (TextView) dlgBtns[0];
        final TextView retryBtn = (TextView) dlgBtns[1];

        bgExecutor.submit(new Runnable() {
            @Override
            public void run() {
                try {
                    cleanupBatchTempZip();
                    File tmpZip = new File(getCacheDir(), "batch_update_" + System.currentTimeMillis() + ".zip");
                    try (InputStream in = getContentResolver().openInputStream(fileUri);
                         FileOutputStream out = new FileOutputStream(tmpZip)) {
                        if (in == null) {
                            throw new java.io.IOException("无法读取所选文件");
                        }
                        byte[] buf = new byte[32 * 1024];
                        int n;
                        while ((n = in.read(buf)) != -1) {
                            out.write(buf, 0, n);
                        }
                        out.flush();
                    }
                    activeBatchTempZip = tmpZip;
                    executeLocalZipBatch(tmpZip, fileName, isBox, targets, rowUis, doneBtn, retryBtn);
                } catch (Exception e) {
                    cleanupBatchTempZip();
                    String err = e.getMessage() != null ? e.getMessage() : "读取更新包失败";
                    for (int i = 0; i < rowUis.size(); i++) {
                        setBatchRowProgress(rowUis.get(i), 0, "失败", "✗ " + err, true, false);
                    }
                    finishBatchProgressDialog(doneBtn, retryBtn, 0, 0, targets.size(), err, null);
                }
            }
        });
    }

    private void executeLocalZipBatch(
            final File tmpZip,
            final String fileName,
            final boolean isBox,
            final List<DiscoveredDevice> targets,
            final List<BatchRowUi> rowUis,
            final TextView doneBtn,
            final TextView retryBtn
    ) {
        bgExecutor.submit(new Runnable() {
            @Override
            public void run() {
                int updated = 0;
                int skipped = 0;
                final List<DiscoveredDevice> failedList = new ArrayList<>();
                final List<BatchRowUi> failedRowUis = new ArrayList<>();
                final long fileSize = tmpZip != null ? tmpZip.length() : 0L;

                if (tmpZip == null || !tmpZip.exists() || fileSize <= 0L) {
                    for (int i = 0; i < targets.size(); i++) {
                        setBatchRowProgress(rowUis.get(i), 0, "失败", "✗ 安装包临时文件已失效", true, false);
                    }
                    finishBatchProgressDialog(doneBtn, retryBtn, 0, 0, targets.size(), "安装包已失效，请重新选择", null);
                    return;
                }

                for (int i = 0; i < targets.size(); i++) {
                    final DiscoveredDevice dev = targets.get(i);
                    final BatchRowUi rowUi = rowUis.get(i);
                    BoundDevice b = store.findById(dev.deviceId);
                    String tok = b != null ? b.clientToken : "";

                    if (dev.requirePin && tok.isEmpty()) {
                        setBatchRowProgress(rowUi, 100, "跳过", "已跳过（未绑定）", false, false);
                        skipped++;
                        continue;
                    }
                    if (!isBox && dev.legadoRunning) {
                        if (autoStopRunningLegado) {
                            setBatchRowProgress(rowUi, 8, "停止中", "正在停止开源阅读…", false, false);
                            ActionResult stopRes = KindleBoxApi.stopLegado(dev.ip, dev.port, tok);
                            if (!stopRes.ok) {
                                setBatchRowProgress(rowUi, 8, "失败",
                                        "✗ 停止开源阅读失败：" + (stopRes.error.isEmpty() ? "请手动关闭" : stopRes.error),
                                        true, false);
                                failedList.add(dev);
                                failedRowUis.add(rowUi);
                                continue;
                            }
                            dev.legadoRunning = false;
                            try {
                                Thread.sleep(500L);
                            } catch (InterruptedException ignored) {
                            }
                        } else {
                            setBatchRowProgress(rowUi, 100, "跳过", "已跳过（开源阅读运行中）", false, false);
                            skipped++;
                            continue;
                        }
                    }

                    final int[] lastReportedPct = new int[]{-1};
                    setBatchRowProgress(rowUi, 10, "上传中", "准备上传安装包…", false, false);
                    UploadResult res;
                    try (FileInputStream fis = new FileInputStream(tmpZip)) {
                        KindleBoxApi.ProgressListener progListener = new KindleBoxApi.ProgressListener() {
                            @Override
                            public void onProgress(long sentBytes, long totalBytes) {
                                if (totalBytes <= 0) return;
                                int rawPct = (int) Math.min(100L, Math.round((sentBytes * 100.0) / totalBytes));
                                int mappedPct = 10 + Math.round(rawPct * 0.65f);
                                if (rawPct - lastReportedPct[0] >= 6 || rawPct >= 100) {
                                    lastReportedPct[0] = rawPct;
                                    setBatchRowProgress(rowUi, mappedPct, rawPct + "%",
                                            rawPct >= 100 ? "正在校验解压安装…" : ("上传安装包 " + rawPct + "%"),
                                            false, false);
                                }
                            }
                        };
                        if (isBox) {
                            res = KindleBoxApi.uploadBoxSelfUpdate(dev.ip, dev.port, tok, fileName, fis, fileSize, progListener);
                        } else {
                            res = KindleBoxApi.uploadFile(dev.ip, dev.port, tok, ShareAction.UPDATE, fileName, fis, fileSize, progListener);
                        }
                    } catch (Exception e) {
                        res = new UploadResult(false, "", e.getMessage(), false);
                    }

                    if (!res.ok) {
                        setBatchRowProgress(rowUi, 40, "失败", "✗ " + (res.error.isEmpty() ? "更新失败" : res.error), true, false);
                        failedList.add(dev);
                        failedRowUis.add(rowUi);
                        continue;
                    }

                    if (isBox) {
                        setBatchRowProgress(rowUi, 85, "重启中", "服务重启恢复中…", false, false);
                        DiscoveredDevice refreshed = waitBoxRestart(dev, "");
                        if (refreshed != null) {
                            synchronized (onlineMap) {
                                onlineMap.put(refreshed.deviceId, refreshed);
                            }
                            if (store.findById(refreshed.deviceId) != null) {
                                store.upsertDiscovered(refreshed, false);
                            }
                            String verTag = DeviceModels.formatVersionTag(refreshed.version);
                            setBatchRowProgress(rowUi, 100, "完成", "✓ 已更新" + (verTag.isEmpty() ? "" : ("至 " + verTag)), false, true);
                        } else {
                            setBatchRowProgress(rowUi, 100, "完成", "✓ 已上传并重启", false, true);
                        }
                    } else {
                        if (!res.newVersion.isEmpty()) {
                            dev.legadoVersion = res.newVersion;
                            if (store.findById(dev.deviceId) != null) store.upsertDiscovered(dev, false);
                        }
                        String legTag = DeviceModels.formatVersionTag(res.newVersion);
                        setBatchRowProgress(rowUi, 100, "完成", "✓ 已更新" + (legTag.isEmpty() ? "" : ("至 " + legTag)), false, true);
                    }
                    updated++;
                }

                String summary = buildBatchSummary(isBox ? "Box 更新完成" : "开源阅读更新完成", updated, 0, skipped, failedList.size());
                finishBatchProgressDialog(doneBtn, retryBtn, updated, skipped, failedList.size(), summary, new Runnable() {
                    @Override
                    public void run() {
                        executeLocalZipBatch(tmpZip, fileName, isBox, failedList, failedRowUis, doneBtn, retryBtn);
                    }
                });
            }
        });
    }

    private DiscoveredDevice waitBoxRestart(DiscoveredDevice dev, String expectedVersion) {
        String prevVer = dev.version != null ? dev.version : "";
        for (int attempt = 0; attempt < 8; attempt++) {
            try {
                Thread.sleep(attempt == 0 ? 1800L : 1100L);
            } catch (InterruptedException ignored) {
                return null;
            }
            try {
                DiscoveredDevice probed = KindleBoxApi.probeInfo(dev.ip, dev.port, 1600);
                if (probed != null && probed.deviceId.equals(dev.deviceId)) {
                    if (!expectedVersion.isEmpty() && DeviceModels.compareSemver(probed.version, expectedVersion) >= 0) {
                        return probed;
                    }
                    if (!prevVer.isEmpty() && !probed.version.equals(prevVer)) {
                        return probed;
                    }
                    if (attempt >= 3) {
                        return probed;
                    }
                }
            } catch (Exception ignored) {
            }
        }
        return null;
    }

    private View[] openBatchProgressDialog(
            String title,
            String subtitle,
            List<DiscoveredDevice> targets,
            List<BatchRowUi> outRowUis
    ) {
        final boolean dark = activeBarDark;
        final int inkColor = dark ? Color.parseColor("#F3F4F6") : Color.parseColor("#111827");
        final int mutedColor = dark ? Color.parseColor("#9CA3AF") : Color.parseColor("#6B7280");
        final int rowBg = dark ? Color.parseColor("#1F232B") : Color.parseColor("#F5F6F8");
        final int trackCol = dark ? 0x22FFFFFF : 0x160F172A;
        final int fillCol = dark ? Color.parseColor("#60A5FA") : Color.parseColor("#2563EB");

        ScrollView sc = new ScrollView(this);
        sc.setOverScrollMode(View.OVER_SCROLL_IF_CONTENT_SCROLLS);
        LinearLayout list = new LinearLayout(this);
        list.setOrientation(LinearLayout.VERTICAL);

        for (int i = 0; i < targets.size(); i++) {
            DiscoveredDevice dev = targets.get(i);
            LinearLayout row = new LinearLayout(this);
            row.setOrientation(LinearLayout.VERTICAL);
            row.setPadding(dp(12), dp(10), dp(12), dp(10));
            GradientDrawable bg = new GradientDrawable();
            bg.setColor(rowBg);
            bg.setCornerRadius(dp(12));
            row.setBackground(bg);
            LinearLayout.LayoutParams rLp = new LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
            if (i < targets.size() - 1) rLp.bottomMargin = dp(8);
            row.setLayoutParams(rLp);

            LinearLayout top = new LinearLayout(this);
            top.setOrientation(LinearLayout.HORIZONTAL);
            top.setGravity(Gravity.CENTER_VERTICAL);

            TextView nameTv = new TextView(this);
            nameTv.setText(dev.displayName());
            nameTv.setTextColor(inkColor);
            nameTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13);
            nameTv.setTypeface(Typeface.DEFAULT_BOLD);
            nameTv.setSingleLine(true);
            nameTv.setEllipsize(TextUtils.TruncateAt.END);
            top.addView(nameTv, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

            TextView pctTv = new TextView(this);
            pctTv.setText("等待");
            pctTv.setTextColor(mutedColor);
            pctTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11.5f);
            pctTv.setTypeface(Typeface.MONOSPACE);
            top.addView(pctTv);
            row.addView(top);

            FrameLayout track = new FrameLayout(this);
            GradientDrawable trBg = new GradientDrawable();
            trBg.setColor(trackCol);
            trBg.setCornerRadius(dp(99));
            track.setBackground(trBg);
            LinearLayout.LayoutParams trLp = new LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT, dp(4));
            trLp.topMargin = dp(7);
            trLp.bottomMargin = dp(6);
            row.addView(track, trLp);

            View fill = new View(this);
            GradientDrawable flBg = new GradientDrawable();
            flBg.setColor(fillCol);
            flBg.setCornerRadius(dp(99));
            fill.setBackground(flBg);
            track.addView(fill, new FrameLayout.LayoutParams(0, ViewGroup.LayoutParams.MATCH_PARENT));

            TextView stTv = new TextView(this);
            stTv.setText("排队等待中…");
            stTv.setTextColor(mutedColor);
            stTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11.5f);
            row.addView(stTv);

            outRowUis.add(new BatchRowUi(pctTv, fill, track, stTv));
            list.addView(row);
        }
        sc.addView(list);

        LinearLayout.LayoutParams scLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        if (targets.size() > 4) {
            scLp.height = dp(260);
        }
        sc.setLayoutParams(scLp);

        showModernModalSheet(
                title,
                subtitle,
                sc,
                "更新中…",
                false,
                new View.OnClickListener() {
                    @Override
                    public void onClick(View v) {
                        if (modalCancelable) {
                            cleanupBatchTempZip();
                            dismissModernModalSheet(null);
                        }
                    }
                },
                "重试失败项",
                null,
                null,
                false
        );

        TextView priBtn = modalSheet != null && modalSheet.getTag() instanceof TextView
                ? (TextView) modalSheet.getTag()
                : null;
        TextView secBtn = findSecondaryDialogButton();
        if (priBtn != null) {
            priBtn.setEnabled(false);
            priBtn.setAlpha(0.48f);
        }
        if (secBtn != null) {
            secBtn.setVisibility(View.GONE);
        }
        return new View[]{priBtn, secBtn};
    }

    private TextView findSecondaryDialogButton() {
        if (modalSheet == null || modalSheet.getChildCount() == 0) return null;
        View last = modalSheet.getChildAt(modalSheet.getChildCount() - 1);
        if (last instanceof LinearLayout) {
            LinearLayout row = (LinearLayout) last;
            if (row.getChildCount() >= 2 && row.getChildAt(0) instanceof TextView) {
                return (TextView) row.getChildAt(0);
            }
        }
        return null;
    }

    private void setBatchRowProgress(
            final BatchRowUi ui,
            final int pct,
            final String pctText,
            final String stageText,
            final boolean isError,
            final boolean isOk
    ) {
        if (ui == null) return;
        runOnUiThread(new Runnable() {
            @Override
            public void run() {
                ui.pctTv.setText(pctText);
                ui.stageTv.setText(stageText);
                int statusCol;
                int barCol;
                if (isError) {
                    statusCol = activeBarDark ? Color.parseColor("#F87171") : Color.parseColor("#DC2626");
                    barCol = statusCol;
                } else if (isOk) {
                    statusCol = activeBarDark ? Color.parseColor("#22C55E") : Color.parseColor("#16A34A");
                    barCol = statusCol;
                } else {
                    statusCol = activeBarDark ? Color.parseColor("#9CA3AF") : Color.parseColor("#6B7280");
                    barCol = activeBarDark ? Color.parseColor("#60A5FA") : Color.parseColor("#2563EB");
                }
                ui.stageTv.setTextColor(statusCol);
                ui.pctTv.setTextColor(isError || isOk ? statusCol : (activeBarDark ? Color.parseColor("#9CA3AF") : Color.parseColor("#6B7280")));
                if (ui.barFill.getBackground() instanceof GradientDrawable) {
                    ((GradientDrawable) ui.barFill.getBackground()).setColor(barCol);
                }
                final int clamped = Math.max(0, Math.min(100, pct));
                ui.barTrack.post(new Runnable() {
                    @Override
                    public void run() {
                        int totalW = ui.barTrack.getWidth();
                        if (totalW > 0) {
                            ViewGroup.LayoutParams lp = ui.barFill.getLayoutParams();
                            lp.width = Math.round(totalW * (clamped / 100f));
                            ui.barFill.setLayoutParams(lp);
                        }
                    }
                });
            }
        });
    }

    private void finishBatchProgressDialog(
            final TextView doneBtn,
            final TextView retryBtn,
            final int okCount,
            final int skippedCount,
            final int failedCount,
            final String summaryMsg,
            final Runnable retryAction
    ) {
        runOnUiThread(new Runnable() {
            @Override
            public void run() {
                modalCancelable = true;
                if (failedCount == 0 || retryAction == null) {
                    cleanupBatchTempZip();
                }
                if (doneBtn != null) {
                    doneBtn.setEnabled(true);
                    doneBtn.setAlpha(1f);
                    doneBtn.setText("完成");
                }
                if (retryBtn != null) {
                    if (failedCount > 0 && retryAction != null) {
                        retryBtn.setVisibility(View.VISIBLE);
                        retryBtn.setEnabled(true);
                        retryBtn.setAlpha(1f);
                        retryBtn.setOnClickListener(new View.OnClickListener() {
                            @Override
                            public void onClick(View v) {
                                modalCancelable = false;
                                if (doneBtn != null) {
                                    doneBtn.setEnabled(false);
                                    doneBtn.setAlpha(0.48f);
                                    doneBtn.setText("重试中…");
                                }
                                retryBtn.setVisibility(View.GONE);
                                retryAction.run();
                            }
                        });
                    } else {
                        retryBtn.setVisibility(View.GONE);
                    }
                }
                renderHubList();
                if (failedCount > 0) {
                    toastWarn(summaryMsg);
                } else if (okCount > 0) {
                    toastOk(summaryMsg);
                } else {
                    toast(summaryMsg);
                }
            }
        });
    }

    private static String buildBatchSummary(String prefix, int updated, int latest, int skipped, int failed) {
        StringBuilder sb = new StringBuilder(prefix).append("：");
        List<String> parts = new ArrayList<>();
        if (updated > 0) parts.add("已更新 " + updated + " 台");
        if (latest > 0) parts.add("已是最新 " + latest + " 台");
        if (skipped > 0) parts.add("跳过 " + skipped + " 台");
        if (failed > 0) parts.add("失败 " + failed + " 台");
        if (parts.isEmpty()) parts.add("无设备处理");
        for (int i = 0; i < parts.size(); i++) {
            if (i > 0) sb.append("，");
            sb.append(parts.get(i));
        }
        return sb.toString();
    }

    private void fetchWallpaperPreviewAsync(final DiscoveredDevice dev, final BoundDevice bound) {
        if (wallpaperCache == null || dev == null || dev.deviceId.isEmpty()) return;
        final String token = bound != null ? bound.clientToken : "";
        if (dev.requirePin && token.isEmpty()) return;

        synchronized (wallpaperFetching) {
            if (wallpaperFetching.contains(dev.deviceId)) return;
            wallpaperFetching.add(dev.deviceId);
        }

        bgExecutor.submit(new Runnable() {
            @Override
            public void run() {
                try {
                    boolean needFw = dev.firmware.isEmpty() && !firmwareFallbackTried.contains(dev.deviceId);
                    boolean needBat = !dev.batteryFromDiscovery && !batteryFallbackTried.contains(dev.deviceId);
                    if (needFw || needBat) {
                        if (needFw) firmwareFallbackTried.add(dev.deviceId);
                        if (needBat) batteryFallbackTried.add(dev.deviceId);
                        KindleBoxApi.StatusExtras extras = KindleBoxApi.fetchStatusExtras(dev.ip, dev.port, token);
                        if (extras != null) {
                            boolean changed = false;
                            if (!extras.firmware.isEmpty() && !extras.firmware.equals(dev.firmware)) {
                                dev.firmware = extras.firmware;
                                store.updateFirmware(dev.deviceId, extras.firmware);
                                changed = true;
                            }
                            if (extras.batteryLevel >= 0) {
                                if (dev.batteryLevel != extras.batteryLevel || dev.batteryCharging != extras.batteryCharging) {
                                    changed = true;
                                }
                                dev.batteryLevel = extras.batteryLevel;
                                dev.batteryCharging = extras.batteryCharging;
                                synchronized (liveBatteryCache) {
                                    liveBatteryCache.put(dev.deviceId, new int[]{extras.batteryLevel, extras.batteryCharging ? 1 : 0});
                                }
                                synchronized (onlineMap) {
                                    DiscoveredDevice live = onlineMap.get(dev.deviceId);
                                    if (live != null && live != dev) {
                                        live.batteryLevel = extras.batteryLevel;
                                        live.batteryCharging = extras.batteryCharging;
                                    }
                                }
                            }
                            if (changed) {
                                runOnUiThread(new Runnable() {
                                    @Override
                                    public void run() {
                                        renderHubList();
                                    }
                                });
                            }
                        }
                    }
                    final WallpaperDescriptor meta = KindleBoxApi.fetchActiveWallpaperMeta(dev.ip, dev.port, token);
                    if (meta == null) {
                        if (!wallpaperCache.getCachedVersion(dev.deviceId).isEmpty()
                                || wallpaperCache.getCachedSync(dev.deviceId) != null) {
                            wallpaperCache.clearDevice(dev.deviceId);
                            runOnUiThread(new Runnable() {
                                @Override
                                public void run() {
                                    KindleSilhouetteView v = activeSilhouetteViews.get(dev.deviceId);
                                    if (v != null) {
                                        v.setWallpaperBitmap(null, false);
                                    }
                                }
                            });
                        }
                        return;
                    }

                    String curVer = wallpaperCache.getCachedVersion(dev.deviceId);
                    Bitmap existingBmp = wallpaperCache.getCachedSync(dev.deviceId);
                    if (meta.versionKey.equals(curVer) && existingBmp != null) {
                        return;
                    }

                    byte[] bytes = KindleBoxApi.downloadImageBytes(dev.ip, dev.port, meta.path, token);
                    if (bytes == null || bytes.length == 0) return;
                    final Bitmap bmp = wallpaperCache.putFromBytes(dev.deviceId, meta.versionKey, bytes);
                    if (bmp == null) return;

                    runOnUiThread(new Runnable() {
                        @Override
                        public void run() {
                            KindleSilhouetteView v = activeSilhouetteViews.get(dev.deviceId);
                            if (v != null) {
                                v.setWallpaperBitmap(bmp, true);
                            }
                            if (spotlightOpen && spotlight3DView != null && dev.deviceId.equals(spotlightDeviceId)) {
                                spotlight3DView.setWallpaperBitmap(bmp);
                            }
                        }
                    });
                } finally {
                    synchronized (wallpaperFetching) {
                        wallpaperFetching.remove(dev.deviceId);
                    }
                }
            }
        });
    }

    private void showDevicePopoverMenu(final View anchorView, final DiscoveredDevice onlineDev, final BoundDevice bound) {
        if (rootContainer == null || anchorView == null) return;
        if (popoverOpen && popoverOverlay != null) {
            dismissPopoverMenu(new Runnable() {
                @Override
                public void run() {
                    showDevicePopoverMenu(anchorView, onlineDev, bound);
                }
            });
            return;
        }

        final String dispName = onlineDev != null
                ? onlineDev.displayName()
                : (bound != null ? bound.displayName() : "Kindle");
        final String devId = onlineDev != null
                ? onlineDev.deviceId
                : (bound != null ? bound.deviceId : "");
        final boolean dark = isDarkTheme;
        final int cardBg = dark ? Color.parseColor("#181B21") : Color.parseColor("#FFFFFF");
        final int borderCol = dark ? 0x26FFFFFF : 0x160F172A;
        final int sepCol = dark ? 0x16FFFFFF : 0x100F172A;
        final int inkCol = dark ? Color.parseColor("#F3F4F6") : Color.parseColor("#111827");
        final int dangerCol = dark ? Color.parseColor("#F87171") : Color.parseColor("#DC2626");
        final int rippleCol = dark ? 0x22FFFFFF : 0x120F172A;

        popoverOverlay = new FrameLayout(this);
        View scrim = new View(this);
        scrim.setBackgroundColor(dark ? 0x33000000 : 0x120F172A);
        scrim.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                dismissPopoverMenu(null);
            }
        });
        popoverOverlay.addView(scrim, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));

        popoverCard = new LinearLayout(this);
        popoverCard.setOrientation(LinearLayout.VERTICAL);
        popoverCard.setPadding(dp(6), dp(6), dp(6), dp(6));
        popoverCard.setElevation(dp(14));
        GradientDrawable cardBgDraw = new GradientDrawable();
        cardBgDraw.setColor(cardBg);
        cardBgDraw.setStroke(dp(1), borderCol);
        cardBgDraw.setCornerRadius(dp(16));
        popoverCard.setBackground(cardBgDraw);

        popoverCard.addView(makePopoverActionRow(MenuIconView.Kind.RENAME, "修改备注", inkCol, rippleCol, new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                dismissPopoverMenu(new Runnable() {
                    @Override
                    public void run() {
                        showRenameDeviceSheet(onlineDev, bound);
                    }
                });
            }
        }));

        popoverCard.addView(makePopoverActionRow(MenuIconView.Kind.PALETTE, "修改配色", inkCol, rippleCol, new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                dismissPopoverMenu(new Runnable() {
                    @Override
                    public void run() {
                        showShellColorDialog(onlineDev, bound);
                    }
                });
            }
        }));

        final List<BoundDevice> allSaved = store.list();
        if (bound != null && allSaved.size() >= 2) {
            final boolean isDef = devId.equals(store.getDefaultDeviceId());
            popoverCard.addView(makePopoverActionRow(
                    MenuIconView.Kind.STAR,
                    isDef ? "取消默认设备" : "设为默认设备",
                    inkCol,
                    rippleCol,
                    new View.OnClickListener() {
                        @Override
                        public void onClick(View v) {
                            dismissPopoverMenu(new Runnable() {
                                @Override
                                public void run() {
                                    store.setDefaultDeviceId(isDef ? "" : devId);
                                    expandedHubDeviceId = "";
                                    if (spotlightOpen) {
                                        dismissShelfSpotlightImmediate();
                                    }
                                    renderHubList();
                                    toast(isDef ? "已取消默认设备" : ("已设「" + dispName + "」为默认设备"));
                                }
                            });
                        }
                    }
            ));
        }

        if (onlineDev != null) {
            popoverCard.addView(makePopoverActionRow(MenuIconView.Kind.LOCK, "锁屏休眠", inkCol, rippleCol, new View.OnClickListener() {
                @Override
                public void onClick(View v) {
                    dismissPopoverMenu(new Runnable() {
                        @Override
                        public void run() {
                            triggerRemoteDeviceLock(onlineDev);
                        }
                    });
                }
            }));
        }

        if (onlineDev != null || bound != null) {
            View sep = new View(this);
            sep.setBackgroundColor(sepCol);
            LinearLayout.LayoutParams sLp = new LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT, dp(1));
            sLp.setMargins(dp(8), dp(4), dp(8), dp(4));
            popoverCard.addView(sep, sLp);
        }

        if (onlineDev != null) {
            popoverCard.addView(makePopoverActionRow(MenuIconView.Kind.POWER, "关闭服务", dangerCol, rippleCol, new View.OnClickListener() {
                @Override
                public void onClick(View v) {
                    dismissPopoverMenu(new Runnable() {
                        @Override
                        public void run() {
                            confirmShutdownDevice(onlineDev);
                        }
                    });
                }
            }));
        }

        if (bound != null) {
            popoverCard.addView(makePopoverActionRow(MenuIconView.Kind.TRASH, "移除设备", dangerCol, rippleCol, new View.OnClickListener() {
                @Override
                public void onClick(View v) {
                    dismissPopoverMenu(new Runnable() {
                        @Override
                        public void run() {
                            confirmRemoveSavedDevice(bound);
                        }
                    });
                }
            }));
        }

        int popW = dp(192);
        popoverCard.measure(
                View.MeasureSpec.makeMeasureSpec(popW, View.MeasureSpec.EXACTLY),
                View.MeasureSpec.makeMeasureSpec(0, View.MeasureSpec.UNSPECIFIED)
        );
        int popH = popoverCard.getMeasuredHeight();

        int[] anchorLoc = new int[2];
        int[] rootLoc = new int[2];
        anchorView.getLocationInWindow(anchorLoc);
        rootContainer.getLocationInWindow(rootLoc);
        int rootW = rootContainer.getWidth();
        int rootH = rootContainer.getHeight();

        int anchorLeft = anchorLoc[0] - rootLoc[0];
        int anchorTop = anchorLoc[1] - rootLoc[1];
        int anchorRight = anchorLeft + anchorView.getWidth();
        int anchorBottom = anchorTop + anchorView.getHeight();

        int left = anchorRight - popW;
        int minLeft = insetLeftPx + dp(12);
        int maxLeft = Math.max(minLeft, rootW - insetRightPx - dp(12) - popW);
        left = Math.max(minLeft, Math.min(left, maxLeft));

        int minTop = insetTopPx + dp(8);
        int maxBottom = rootH - Math.max(insetBottomPx, imeBottomPx) - dp(14);
        int spaceBelow = maxBottom - (anchorBottom + dp(6));
        int spaceAbove = (anchorTop - dp(6)) - minTop;
        boolean showAbove = spaceBelow < popH && spaceAbove > spaceBelow;
        int top = showAbove
                ? Math.max(minTop, anchorTop - dp(6) - popH)
                : Math.min(anchorBottom + dp(6), Math.max(minTop, maxBottom - popH));

        FrameLayout.LayoutParams pLp = new FrameLayout.LayoutParams(popW, ViewGroup.LayoutParams.WRAP_CONTENT);
        pLp.leftMargin = left;
        pLp.topMargin = top;
        popoverOverlay.addView(popoverCard, pLp);

        rootContainer.addView(popoverOverlay, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));
        if (toastHost != null) {
            toastHost.bringToFront();
        }

        popoverOpen = true;
        popoverCard.setPivotX(Math.max(0f, Math.min(popW, anchorRight - left)));
        popoverCard.setPivotY(showAbove ? popH : 0f);
        popoverCard.setAlpha(0f);
        popoverCard.setScaleX(0.90f);
        popoverCard.setScaleY(0.90f);
        popoverCard.animate()
                .alpha(1f)
                .scaleX(1f)
                .scaleY(1f)
                .setDuration(160L)
                .setInterpolator(new DecelerateInterpolator(2.2f))
                .start();
    }

    private void dismissPopoverMenu(final Runnable afterAction) {
        if (!popoverOpen || popoverOverlay == null || popoverCard == null) {
            if (afterAction != null) afterAction.run();
            return;
        }
        popoverOpen = false;
        final FrameLayout overlayRef = popoverOverlay;
        final LinearLayout cardRef = popoverCard;
        popoverOverlay = null;
        popoverCard = null;
        cardRef.animate().cancel();
        cardRef.animate()
                .alpha(0f)
                .scaleX(0.92f)
                .scaleY(0.92f)
                .setDuration(120L)
                .setInterpolator(new AccelerateInterpolator(1.5f))
                .withEndAction(new Runnable() {
                    @Override
                    public void run() {
                        if (rootContainer != null) rootContainer.removeView(overlayRef);
                        if (afterAction != null) afterAction.run();
                    }
                })
                .start();
    }

    private View makePopoverActionRow(
            MenuIconView.Kind iconKind,
            String title,
            int titleColor,
            int rippleColor,
            View.OnClickListener onClick
    ) {
        LinearLayout row = new LinearLayout(this);
        row.setOrientation(LinearLayout.HORIZONTAL);
        row.setGravity(Gravity.CENTER_VERTICAL);
        row.setPadding(dp(12), dp(0), dp(12), dp(0));
        row.setBackground(makeRippleRoundedBg(Color.TRANSPARENT, Color.TRANSPARENT, rippleColor, dp(10)));
        row.setOnClickListener(onClick);
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, dp(42));
        row.setLayoutParams(lp);

        MenuIconView iv = new MenuIconView(this);
        iv.configure(iconKind, titleColor);
        LinearLayout.LayoutParams iLp = new LinearLayout.LayoutParams(dp(17), dp(17));
        iLp.setMarginEnd(dp(10));
        row.addView(iv, iLp);

        TextView tv = new TextView(this);
        tv.setText(title);
        tv.setTextColor(titleColor);
        tv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 14);
        tv.setTypeface(Typeface.DEFAULT_BOLD);
        tv.setSingleLine(true);
        row.addView(tv);
        return row;
    }

    private void showShellColorDialog(final DiscoveredDevice onlineDev, final BoundDevice bound) {
        final String devId = onlineDev != null
                ? onlineDev.deviceId
                : (bound != null ? bound.deviceId : "");
        if (devId.isEmpty()) return;
        final String family = onlineDev != null ? onlineDev.modelFamily : (bound != null ? bound.modelFamily : "");
        final String code = onlineDev != null ? onlineDev.modelCode : (bound != null ? bound.modelCode : "");
        final String model = onlineDev != null ? onlineDev.model : (bound != null ? bound.model : "");
        final String profileId = KindleShellPalette.resolveProfileId(family, code, model);
        final List<ShellColor> colors = KindleShellPalette.colorsForProfile(profileId);
        final String currentId = resolveDeviceShellColorId(devId);
        final ShellColor resolved = KindleShellPalette.resolveColor(profileId, currentId);

        final boolean dark = activeBarDark;
        final int inkCol = dark ? Color.parseColor("#F3F4F6") : Color.parseColor("#111827");
        final int mutedCol = dark ? Color.parseColor("#9CA3AF") : Color.parseColor("#6B7280");
        final int rowBg = dark ? Color.parseColor("#1F232B") : Color.parseColor("#F6F7F9");
        final int borderCol = dark ? 0x1EFFFFFF : 0x120F172A;
        final int rippleCol = dark ? 0x26FFFFFF : 0x140F172A;
        final int okCol = dark ? Color.parseColor("#22C55E") : Color.parseColor("#16A34A");

        LinearLayout list = new LinearLayout(this);
        list.setOrientation(LinearLayout.VERTICAL);

        for (int i = 0; i < colors.size(); i++) {
            final ShellColor c = colors.get(i);
            final boolean isSel = c.id.equalsIgnoreCase(resolved.id);

            LinearLayout row = new LinearLayout(this);
            row.setOrientation(LinearLayout.HORIZONTAL);
            row.setGravity(Gravity.CENTER_VERTICAL);
            row.setPadding(dp(12), dp(11), dp(12), dp(11));
            row.setBackground(makeRippleRoundedBg(rowBg, isSel ? okCol : borderCol, rippleCol, dp(13)));
            LinearLayout.LayoutParams rLp = new LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
            if (i < colors.size() - 1) rLp.bottomMargin = dp(8);
            row.setLayoutParams(rLp);

            View swatch = new View(this);
            GradientDrawable swBg = new GradientDrawable(
                    GradientDrawable.Orientation.TL_BR, new int[]{c.hi, c.mid, c.lo});
            swBg.setShape(GradientDrawable.OVAL);
            swBg.setStroke(dp(1), dark ? 0x40FFFFFF : 0x260F172A);
            swatch.setBackground(swBg);
            LinearLayout.LayoutParams swLp = new LinearLayout.LayoutParams(dp(24), dp(24));
            swLp.setMarginEnd(dp(12));
            row.addView(swatch, swLp);

            TextView nameTv = new TextView(this);
            nameTv.setText(c.name);
            nameTv.setTextColor(inkCol);
            nameTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 14);
            nameTv.setTypeface(Typeface.DEFAULT_BOLD);
            row.addView(nameTv, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

            if (isSel) {
                TextView curTv = new TextView(this);
                curTv.setText("当前");
                curTv.setTextColor(okCol);
                curTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11.5f);
                curTv.setTypeface(Typeface.DEFAULT_BOLD);
                row.addView(curTv);
            }

            row.setOnClickListener(new View.OnClickListener() {
                @Override
                public void onClick(View v) {
                    sessionShellColors.put(devId, c.id);
                    pendingWebColorSync.put(devId, c.id);
                    store.updateShellColor(devId, c.id);
                    dismissModernModalSheet(new Runnable() {
                        @Override
                        public void run() {
                            renderHubList();
                            toastOk("已切换配色：" + c.name);
                        }
                    });
                }
            });
            list.addView(row);
        }

        String disp = onlineDev != null ? onlineDev.displayName() : (bound != null ? bound.displayName() : "Kindle");
        showModernModalSheet(
                "修改配色",
                disp + " · 会与网页端壁纸页联动",
                list,
                null,
                false,
                null,
                "关闭",
                new View.OnClickListener() {
                    @Override
                    public void onClick(View v) {
                        dismissModernModalSheet(null);
                    }
                },
                null,
                true
        );
    }

    private void showRenameDeviceSheet(final DiscoveredDevice onlineDev, final BoundDevice bound) {
        final boolean dark = activeBarDark;
        final String curDisplay = onlineDev != null
                ? onlineDev.displayName()
                : (bound != null ? bound.displayName() : "");
        final EditText input = makeModernSheetInput("留空恢复默认机型名（最多 40 字）", InputType.TYPE_CLASS_TEXT, 40, dark);
        if (curDisplay != null && !curDisplay.isEmpty()) {
            input.setText(curDisplay);
            input.selectAll();
        }
        String subtitle = onlineDev != null
                ? "仅修改 LegadoBox 内显示名称，多端同步"
                : "设备离线，将先更新手机本地备注名";
        showModernModalSheet(
                "修改备注",
                subtitle,
                input,
                "保存",
                false,
                new View.OnClickListener() {
                    @Override
                    public void onClick(View v) {
                        final String nextAlias = input.getText().toString().trim();
                        dismissModernModalSheet(new Runnable() {
                            @Override
                            public void run() {
                                applyDeviceRename(onlineDev, bound, nextAlias);
                            }
                        });
                    }
                },
                "取消",
                new View.OnClickListener() {
                    @Override
                    public void onClick(View v) {
                        dismissModernModalSheet(null);
                    }
                },
                input
        );
    }

    private void applyDeviceRename(final DiscoveredDevice onlineDev, final BoundDevice bound, final String nextAlias) {
        if (onlineDev == null) {
            if (bound != null) {
                lastRenameAtMs = System.currentTimeMillis();
                store.updateAlias(bound.deviceId, nextAlias);
                renderHubList();
                toast("已更新本地名称");
            }
            return;
        }
        final BoundDevice b = bound != null ? bound : store.findById(onlineDev.deviceId);
        final String token = b != null ? b.clientToken : "";
        bgExecutor.submit(new Runnable() {
            @Override
            public void run() {
                final ActionResult res = KindleBoxApi.updateDeviceAlias(onlineDev.ip, onlineDev.port, token, nextAlias);
                runOnUiThread(new Runnable() {
                    @Override
                    public void run() {
                        if (res.needsAuth) {
                            showPinVerifyDialog(onlineDev, new Runnable() {
                                @Override
                                public void run() {
                                    applyDeviceRename(onlineDev, store.findById(onlineDev.deviceId), nextAlias);
                                }
                            });
                            return;
                        }
                        if (!res.ok) {
                            toast(res.error);
                            return;
                        }
                        lastRenameAtMs = System.currentTimeMillis();
                        onlineDev.deviceAlias = nextAlias;
                        if (nextAlias.isEmpty() && !res.deviceName.isEmpty()) {
                            onlineDev.deviceName = res.deviceName;
                        }
                        synchronized (onlineMap) {
                            DiscoveredDevice inMap = onlineMap.get(onlineDev.deviceId);
                            if (inMap != null) {
                                inMap.deviceAlias = nextAlias;
                                if (nextAlias.isEmpty() && !res.deviceName.isEmpty()) {
                                    inMap.deviceName = res.deviceName;
                                }
                            }
                        }
                        store.updateAlias(onlineDev.deviceId, nextAlias);
                        renderHubList();
                        toast(nextAlias.isEmpty() ? "已恢复默认设备名" : "设备名称已更新");
                    }
                });
            }
        });
    }

    private void triggerRemoteDeviceLock(final DiscoveredDevice dev) {
        final BoundDevice b = store.findById(dev.deviceId);
        final String token = b != null ? b.clientToken : "";
        bgExecutor.submit(new Runnable() {
            @Override
            public void run() {
                final ActionResult res = KindleBoxApi.lockDevice(dev.ip, dev.port, token);
                runOnUiThread(new Runnable() {
                    @Override
                    public void run() {
                        if (res.needsAuth) {
                            showPinVerifyDialog(dev, new Runnable() {
                                @Override
                                public void run() {
                                    triggerRemoteDeviceLock(dev);
                                }
                            });
                            return;
                        }
                        toast(res.ok ? "已触发锁屏休眠" : res.error);
                    }
                });
            }
        });
    }

    private void confirmShutdownDevice(final DiscoveredDevice dev) {
        showModernModalSheet(
                "关闭「" + dev.displayName() + "」服务",
                "关闭后这台 Kindle 上的 LegadoBox 将退出，下次需在 Kindle 重新启动才能连接。",
                null,
                "关闭服务",
                true,
                new View.OnClickListener() {
                    @Override
                    public void onClick(View v) {
                        dismissModernModalSheet(new Runnable() {
                            @Override
                            public void run() {
                                executeRemoteShutdown(dev);
                            }
                        });
                    }
                },
                "取消",
                new View.OnClickListener() {
                    @Override
                    public void onClick(View v) {
                        dismissModernModalSheet(null);
                    }
                },
                null
        );
    }

    private void executeRemoteShutdown(final DiscoveredDevice dev) {
        final BoundDevice b = store.findById(dev.deviceId);
        final String token = b != null ? b.clientToken : "";
        bgExecutor.submit(new Runnable() {
            @Override
            public void run() {
                final ActionResult res = KindleBoxApi.shutdownService(dev.ip, dev.port, token);
                runOnUiThread(new Runnable() {
                    @Override
                    public void run() {
                        if (res.needsAuth) {
                            showPinVerifyDialog(dev, new Runnable() {
                                @Override
                                public void run() {
                                    executeRemoteShutdown(dev);
                                }
                            });
                            return;
                        }
                        if (!res.ok) {
                            toast(res.error);
                            return;
                        }
                        synchronized (onlineMap) {
                            onlineMap.remove(dev.deviceId);
                        }
                        renderHubList();
                        toast("已关闭服务");
                    }
                });
            }
        });
    }

    private TextView makeSheetChipButton(
            String text,
            int bgColor,
            int borderColor,
            int textColor,
            int rippleColor,
            int radiusPx
    ) {
        TextView tv = new TextView(this);
        tv.setText(text);
        tv.setTextColor(textColor);
        tv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12);
        tv.setTypeface(Typeface.DEFAULT_BOLD);
        GradientDrawable bg = new GradientDrawable();
        bg.setColor(bgColor);
        if (borderColor != 0) bg.setStroke(dp(1), borderColor);
        bg.setCornerRadius(radiusPx);
        GradientDrawable mask = new GradientDrawable();
        mask.setColor(Color.WHITE);
        mask.setCornerRadius(radiusPx);
        tv.setBackground(new RippleDrawable(ColorStateList.valueOf(rippleColor), bg, mask));
        return tv;
    }

    private void openQrScannerWithPermission() {
        if (checkSelfPermission(Manifest.permission.CAMERA) == PackageManager.PERMISSION_GRANTED) {
            launchQrScanner();
        } else {
            awaitingInternalActivityResult = true;
            requestPermissions(new String[]{Manifest.permission.CAMERA}, REQ_CAMERA_PERM);
        }
    }

    private void launchQrScanner() {
        try {
            awaitingInternalActivityResult = true;
            startActivityForResult(new Intent(this, QrScanActivity.class), REQ_SCAN_QR);
        } catch (Exception e) {
            awaitingInternalActivityResult = false;
            toastErr("无法打开扫码界面");
        }
    }

    private void handleScannedQr(String rawQr) {
        final QrPayload qr = QrPayload.parseQrUrl(rawQr);
        if (qr == null) {
            toast("无法识别的二维码：" + rawQr);
            return;
        }
        toast("正在连接 " + qr.host + "…");
        bgExecutor.submit(new Runnable() {
            @Override
            public void run() {
                DiscoveredDevice probed;
                try {
                    probed = KindleBoxApi.probeInfo(qr.host, qr.port, 2500);
                } catch (final Exception e) {
                    runOnUiThread(new Runnable() {
                        @Override
                        public void run() {
                            toast("连接失败，请确认与 Kindle 在同一 Wi-Fi/热点");
                        }
                    });
                    return;
                }
                final DiscoveredDevice dev = probed;
                removedDeviceIds.remove(dev.deviceId);
                synchronized (onlineMap) {
                    onlineMap.put(dev.deviceId, dev);
                }

                if (!qr.pairCode.isEmpty()) {
                    final BindResult res = KindleBoxApi.pairWithCode(
                            qr.host, qr.port, qr.pairCode, resolvePhoneDeviceName(), store.getOrCreateClientKey());
                    if (res.ok) {
                        store.saveClientToken(dev.deviceId, res.clientToken, dev);
                        runOnUiThread(new Runnable() {
                            @Override
                            public void run() {
                                toastOk("已绑定「" + dev.displayName() + "」");
                                if (webContainer != null && webContainer.getVisibility() == View.VISIBLE) {
                                    showHubView();
                                } else {
                                    renderHubList();
                                }
                            }
                        });
                        return;
                    }
                    runOnUiThread(new Runnable() {
                        @Override
                        public void run() {
                            toastErr(res.error);
                            showPinVerifyDialog(dev, null);
                        }
                    });
                    return;
                }

                BoundDevice existing = store.findById(dev.deviceId);
                final String existingTok = existing != null ? existing.clientToken : "";
                final AuthCheckResult auth = KindleBoxApi.checkAuth(
                        dev.ip, dev.port, existingTok, resolvePhoneDeviceName(), store.getOrCreateClientKey());
                runOnUiThread(new Runnable() {
                    @Override
                    public void run() {
                        if (!auth.requirePin || auth.authenticated) {
                            store.upsertDiscovered(dev, true);
                            toastOk("已添加设备「" + dev.displayName() + "」");
                            if (webContainer != null && webContainer.getVisibility() == View.VISIBLE) {
                                showHubView();
                            } else {
                                renderHubList();
                            }
                        } else {
                            showPinVerifyDialog(dev, null);
                        }
                    }
                });
            }
        });
    }

    private void showPinVerifyDialog(final DiscoveredDevice dev, final Runnable onBound) {
        final boolean dark = activeBarDark;
        final int errCol = dark ? Color.parseColor("#F87171") : Color.parseColor("#DC2626");
        final int normalFill = dark ? Color.parseColor("#1A1D24") : Color.parseColor("#F7F8FA");
        final int focusFill = dark ? Color.parseColor("#20242D") : Color.WHITE;
        final int normalStroke = dark ? 0x1FFFFFFF : 0x160F172A;
        final int focusStroke = dark ? Color.parseColor("#F3F4F6") : Color.parseColor("#111827");
        final int errFill = dark ? Color.parseColor("#24181A") : Color.parseColor("#FEF2F2");
        final int inkColor = dark ? Color.parseColor("#F3F4F6") : Color.parseColor("#111827");

        LinearLayout wrap = new LinearLayout(this);
        wrap.setOrientation(LinearLayout.VERTICAL);
        wrap.setGravity(Gravity.CENTER_HORIZONTAL);

        final int pinRowW = dp(52) * 4 + dp(10) * 3;
        final int pinRowH = dp(60);

        final FrameLayout pinBoxHost = new FrameLayout(this);
        pinBoxHost.setClickable(true);
        LinearLayout boxesRow = new LinearLayout(this);
        boxesRow.setOrientation(LinearLayout.HORIZONTAL);
        boxesRow.setGravity(Gravity.CENTER);

        final TextView[] pinCells = new TextView[4];
        for (int i = 0; i < 4; i++) {
            TextView cell = new TextView(this);
            cell.setGravity(Gravity.CENTER);
            cell.setTextSize(TypedValue.COMPLEX_UNIT_SP, 24);
            cell.setTypeface(Typeface.MONOSPACE, Typeface.BOLD);
            cell.setTextColor(inkColor);
            pinCells[i] = cell;
            LinearLayout.LayoutParams cellLp = new LinearLayout.LayoutParams(dp(52), pinRowH);
            if (i < 3) cellLp.setMarginEnd(dp(10));
            boxesRow.addView(cell, cellLp);
        }
        pinBoxHost.addView(boxesRow, new FrameLayout.LayoutParams(
                pinRowW, pinRowH, Gravity.CENTER));

        final EditText input = new EditText(this);
        input.setInputType(InputType.TYPE_CLASS_NUMBER);
        input.setFilters(new InputFilter[]{new InputFilter.LengthFilter(4)});
        input.setBackground(null);
        input.setTextColor(Color.TRANSPARENT);
        input.setHintTextColor(Color.TRANSPARENT);
        input.setCursorVisible(false);
        input.setLongClickable(true);
        input.setFocusable(true);
        input.setFocusableInTouchMode(true);
        input.setClickable(true);
        input.setShowSoftInputOnFocus(true);
        input.setMinWidth(pinRowW);
        input.setMinimumWidth(pinRowW);
        input.setMinHeight(pinRowH);
        input.setMinimumHeight(pinRowH);
        input.setImeOptions(EditorInfo.IME_ACTION_DONE | EditorInfo.IME_FLAG_NO_EXTRACT_UI);
        input.setGravity(Gravity.CENTER);
        input.setPadding(0, 0, 0, 0);
        pinBoxHost.addView(input, new FrameLayout.LayoutParams(
                pinRowW, pinRowH, Gravity.CENTER));

        wrap.addView(pinBoxHost, new LinearLayout.LayoutParams(pinRowW, pinRowH));

        View.OnClickListener openPinImeClick = new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                showKeyboardForInput(input);
            }
        };
        pinBoxHost.setOnClickListener(openPinImeClick);
        input.setOnClickListener(openPinImeClick);

        final TextView errorTv = new TextView(this);
        errorTv.setTextColor(errCol);
        errorTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12);
        errorTv.setGravity(Gravity.CENTER);
        errorTv.setVisibility(View.GONE);
        LinearLayout.LayoutParams errLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        errLp.topMargin = dp(8);
        wrap.addView(errorTv, errLp);

        final boolean[] inErrorState = {false};
        final int strokeFocusPx = Math.max(2, Math.round(1.5f * getResources().getDisplayMetrics().density));
        final int strokeNormalPx = dp(1);
        final Runnable renderPinCells = new Runnable() {
            @Override
            public void run() {
                String raw = input.getText() != null ? input.getText().toString() : "";
                int activeIdx = Math.min(raw.length(), 3);
                boolean focused = input.hasFocus();
                for (int i = 0; i < 4; i++) {
                    pinCells[i].setText(i < raw.length() ? String.valueOf(raw.charAt(i)) : "");
                    GradientDrawable bg = new GradientDrawable();
                    bg.setCornerRadius(dp(14));
                    if (inErrorState[0]) {
                        bg.setColor(errFill);
                        bg.setStroke(strokeFocusPx, errCol);
                    } else if (focused && i == activeIdx) {
                        bg.setColor(focusFill);
                        bg.setStroke(strokeFocusPx, focusStroke);
                    } else {
                        bg.setColor(normalFill);
                        bg.setStroke(strokeNormalPx, normalStroke);
                    }
                    pinCells[i].setBackground(bg);
                }
            }
        };
        final Runnable applyNormalBorder = new Runnable() {
            @Override
            public void run() {
                inErrorState[0] = false;
                renderPinCells.run();
            }
        };
        final Runnable applyErrorBorder = new Runnable() {
            @Override
            public void run() {
                inErrorState[0] = true;
                renderPinCells.run();
            }
        };
        renderPinCells.run();
        input.setOnFocusChangeListener(new View.OnFocusChangeListener() {
            @Override
            public void onFocusChange(View v, boolean hasFocus) {
                renderPinCells.run();
            }
        });

        final boolean[] verifying = {false};
        final boolean[] clearing = {false};

        final Runnable shakeSheet = new Runnable() {
            @Override
            public void run() {
                if (modalSheet == null) return;
                float d = getResources().getDisplayMetrics().density;
                ObjectAnimator shake = ObjectAnimator.ofFloat(
                        modalSheet,
                        "translationX",
                        0f, -11f * d, 11f * d, -8f * d, 8f * d, -5f * d, 5f * d, -2f * d, 2f * d, 0f
                );
                shake.setDuration(380L);
                shake.start();
            }
        };

        final Runnable attemptVerify = new Runnable() {
            @Override
            public void run() {
                if (verifying[0]) return;
                final String pin = input.getText().toString().trim();
                if (pin.length() != 4) {
                    applyErrorBorder.run();
                    errorTv.setText("请输入 4 位数字验证码");
                    errorTv.setVisibility(View.VISIBLE);
                    shakeSheet.run();
                    return;
                }
                final LinearLayout sheetRef = modalSheet;
                final TextView priBtn = (sheetRef != null && sheetRef.getTag() instanceof TextView)
                        ? (TextView) sheetRef.getTag()
                        : null;
                verifying[0] = true;
                input.setEnabled(false);
                if (priBtn != null) {
                    priBtn.setText("验证中…");
                    priBtn.setEnabled(false);
                }
                bgExecutor.submit(new Runnable() {
                    @Override
                    public void run() {
                        final BindResult res = KindleBoxApi.verifyPin(
                                dev.ip, dev.port, pin, resolvePhoneDeviceName(), store.getOrCreateClientKey());
                        runOnUiThread(new Runnable() {
                            @Override
                            public void run() {
                                verifying[0] = false;
                                if (res.ok) {
                                    store.saveClientToken(dev.deviceId, res.clientToken, dev);
                                    if (modalOpen && modalSheet == sheetRef) {
                                        dismissModernModalSheet(new Runnable() {
                                            @Override
                                            public void run() {
                                                toastOk("已绑定「" + dev.displayName() + "」");
                                                if (onBound != null) {
                                                    onBound.run();
                                                } else if (webContainer != null && webContainer.getVisibility() == View.VISIBLE) {
                                                    showHubView();
                                                } else {
                                                    renderHubList();
                                                }
                                            }
                                        });
                                    }
                                    return;
                                }
                                if (!modalOpen || modalSheet != sheetRef) {
                                    return;
                                }
                                input.setEnabled(true);
                                if (priBtn != null) {
                                    priBtn.setText("验证并绑定");
                                    priBtn.setEnabled(true);
                                }
                                clearing[0] = true;
                                input.setText("");
                                clearing[0] = false;
                                applyErrorBorder.run();
                                showKeyboardForInput(input);
                                String errMsg = (res.error != null && !res.error.trim().isEmpty())
                                        ? res.error.trim()
                                        : "验证码错误";
                                if (!errMsg.contains("重新输入")) {
                                    errMsg = errMsg + "，请重新输入";
                                }
                                errorTv.setText(errMsg);
                                errorTv.setVisibility(View.VISIBLE);
                                shakeSheet.run();
                            }
                        });
                    }
                });
            }
        };

        input.addTextChangedListener(new TextWatcher() {
            @Override
            public void beforeTextChanged(CharSequence s, int start, int count, int after) {}

            @Override
            public void onTextChanged(CharSequence s, int start, int before, int count) {}

            @Override
            public void afterTextChanged(Editable s) {
                if (clearing[0]) return;
                String raw = s != null ? s.toString() : "";
                String digits = raw.replaceAll("\\D", "");
                if (!digits.equals(raw) && s != null) {
                    clearing[0] = true;
                    s.replace(0, s.length(), digits);
                    clearing[0] = false;
                }
                if (!digits.isEmpty() && errorTv.getVisibility() == View.VISIBLE) {
                    errorTv.setVisibility(View.GONE);
                    errorTv.setText("");
                    inErrorState[0] = false;
                }
                renderPinCells.run();
                if (digits.length() == 4 && !verifying[0]) {
                    attemptVerify.run();
                }
            }
        });
        input.setOnEditorActionListener(new TextView.OnEditorActionListener() {
            @Override
            public boolean onEditorAction(TextView v, int actionId, KeyEvent event) {
                if (actionId == EditorInfo.IME_ACTION_DONE
                        || (event != null && event.getKeyCode() == KeyEvent.KEYCODE_ENTER
                        && event.getAction() == KeyEvent.ACTION_DOWN)) {
                    attemptVerify.run();
                    return true;
                }
                return false;
            }
        });

        showModernModalSheet(
                "绑定「" + dev.displayName() + "」",
                "输入 Kindle 屏幕二维码上的 4 位数字验证码，绑定后永久免输",
                wrap,
                "验证并绑定",
                false,
                new View.OnClickListener() {
                    @Override
                    public void onClick(View v) {
                        attemptVerify.run();
                    }
                },
                "扫码直绑",
                new View.OnClickListener() {
                    @Override
                    public void onClick(View v) {
                        dismissModernModalSheet(new Runnable() {
                            @Override
                            public void run() {
                                openQrScannerWithPermission();
                            }
                        });
                    }
                },
                input
        );
    }

    private void showManualIpDialog() {
        final boolean dark = activeBarDark;
        final EditText input = makeModernSheetInput("例如 192.168.31.150", InputType.TYPE_CLASS_TEXT, 64, dark);
        showModernModalSheet(
                "手动输入 Kindle IP",
                "输入同一局域网下 Kindle 的 IP 或端口地址",
                input,
                "立即连接",
                false,
                new View.OnClickListener() {
                    @Override
                    public void onClick(View v) {
                        String raw = input.getText().toString().trim();
                        final QrPayload parsed = QrPayload.parseQrUrl(raw);
                        if (parsed == null) {
                            toast("请输入有效 IP 或地址");
                            return;
                        }
                        dismissModernModalSheet(new Runnable() {
                            @Override
                            public void run() {
                                bgExecutor.submit(new Runnable() {
                                    @Override
                                    public void run() {
                                        try {
                                            final DiscoveredDevice dev = KindleBoxApi.probeInfo(parsed.host, parsed.port, 2500);
                                            removedDeviceIds.remove(dev.deviceId);
                                            synchronized (onlineMap) {
                                                onlineMap.put(dev.deviceId, dev);
                                            }
                                            runOnUiThread(new Runnable() {
                                                @Override
                                                public void run() {
                                                    renderHubList();
                                                    connectToDiscovered(dev);
                                                }
                                            });
                                        } catch (Exception e) {
                                            runOnUiThread(new Runnable() {
                                                @Override
                                                public void run() {
                                                    toast("无法连接 " + parsed.host + ":" + parsed.port);
                                                }
                                            });
                                        }
                                    }
                                });
                            }
                        });
                    }
                },
                "取消",
                new View.OnClickListener() {
                    @Override
                    public void onClick(View v) {
                        dismissModernModalSheet(null);
                    }
                },
                input
        );
    }

    private void confirmRemoveSavedDevice(final BoundDevice b) {
        showModernModalSheet(
                "移除设备",
                "确定从本机移除「" + b.displayName() + "」吗？下次连接需要重新验证，点击右上角扫描可重新发现。",
                null,
                "移除",
                true,
                new View.OnClickListener() {
                    @Override
                    public void onClick(View v) {
                        dismissModernModalSheet(new Runnable() {
                            @Override
                            public void run() {
                                store.remove(b.deviceId);
                                if (shelfHome != null) shelfHome.forgetDevice(b.deviceId);
                                if (b.deviceId.equals(expandedHubDeviceId)) {
                                    expandedHubDeviceId = "";
                                }
                                synchronized (onlineMap) {
                                    onlineMap.remove(b.deviceId);
                                }
                                removedDeviceIds.add(b.deviceId);
                                animatedHubIds.remove(b.deviceId);
                                animatedHubIds.remove("off:" + b.deviceId);
                                if (wallpaperCache != null) {
                                    wallpaperCache.clearDevice(b.deviceId);
                                }
                                if (b.lastIp != null && !b.lastIp.isEmpty()) {
                                    CookieManager cm = CookieManager.getInstance();
                                    cm.setCookie(b.baseUrl(), "lb_trust=; Path=/; Max-Age=0");
                                    cm.flush();
                                }
                                renderHubList();
                                toast("已移除");
                            }
                        });
                    }
                },
                "取消",
                new View.OnClickListener() {
                    @Override
                    public void onClick(View v) {
                        dismissModernModalSheet(null);
                    }
                },
                null
        );
    }

    private void showKeyboardForInput(final EditText target) {
        if (target == null || isFinishing() || isDestroyed()) {
            return;
        }
        target.setFocusable(true);
        target.setFocusableInTouchMode(true);
        target.setShowSoftInputOnFocus(true);
        if (!target.hasFocus()) {
            target.requestFocus();
        }
        Editable txt = target.getText();
        if (txt != null) {
            target.setSelection(txt.length());
        }
        final Runnable showNow = new Runnable() {
            @Override
            public void run() {
                if (isFinishing() || isDestroyed() || !target.isAttachedToWindow()) {
                    return;
                }
                if (!target.hasFocus()) {
                    target.requestFocus();
                }
                InputMethodManager imm = (InputMethodManager) getSystemService(Context.INPUT_METHOD_SERVICE);
                boolean shown = false;
                if (imm != null) {
                    shown = imm.showSoftInput(target, 0);
                    if (!shown) {
                        shown = imm.showSoftInput(target, InputMethodManager.SHOW_IMPLICIT);
                    }
                }
                if (!shown && Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
                    WindowInsetsController wic = target.getWindowInsetsController();
                    if (wic != null) {
                        wic.show(WindowInsets.Type.ime());
                    }
                }
            }
        };
        target.post(showNow);
        target.postDelayed(new Runnable() {
            @Override
            public void run() {
                if (modalOpen && target.isAttachedToWindow() && target.hasFocus() && imeBottomPx <= 0) {
                    showNow.run();
                }
            }
        }, 120L);
    }

    private EditText makeModernSheetInput(String hint, int inputType, int maxLen, boolean dark) {
        final EditText et = new EditText(this);
        et.setHint(hint);
        et.setInputType(inputType);
        et.setSingleLine(true);
        et.setFocusable(true);
        et.setFocusableInTouchMode(true);
        et.setShowSoftInputOnFocus(true);
        et.setImeOptions(EditorInfo.IME_FLAG_NO_EXTRACT_UI);
        et.setFilters(new InputFilter[]{new InputFilter.LengthFilter(maxLen)});
        et.setTextColor(dark ? Color.parseColor("#F3F4F6") : Color.parseColor("#111827"));
        et.setHintTextColor(dark ? Color.parseColor("#6B7280") : Color.parseColor("#9CA3AF"));
        et.setTextSize(TypedValue.COMPLEX_UNIT_SP, 15);
        et.setPadding(dp(14), dp(12), dp(14), dp(12));
        GradientDrawable bg = new GradientDrawable();
        bg.setColor(dark ? Color.parseColor("#1A1D24") : Color.parseColor("#F7F8FA"));
        bg.setStroke(dp(1), dark ? 0x1FFFFFFF : 0x160F172A);
        bg.setCornerRadius(dp(14));
        et.setBackground(bg);
        et.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                showKeyboardForInput(et);
            }
        });
        return et;
    }

    private void showModernModalSheet(
            String title,
            String subtitle,
            View bodyView,
            String primaryLabel,
            boolean primaryDanger,
            View.OnClickListener primaryClick,
            String secondaryLabel,
            View.OnClickListener secondaryClick,
            final EditText focusInput
    ) {
        showModernModalSheet(title, subtitle, bodyView, primaryLabel, primaryDanger, primaryClick,
                secondaryLabel, secondaryClick, focusInput, true);
    }

    private void showModernModalSheet(
            String title,
            String subtitle,
            View bodyView,
            String primaryLabel,
            boolean primaryDanger,
            View.OnClickListener primaryClick,
            String secondaryLabel,
            View.OnClickListener secondaryClick,
            final EditText focusInput,
            boolean cancelable
    ) {
        if (rootContainer == null) return;
        if (spotlightOpen) {
            dismissShelfSpotlightImmediate();
        }
        if (modalScrim != null) {
            rootContainer.removeView(modalScrim);
            modalScrim = null;
        }
        if (modalOverlay != null) {
            rootContainer.removeView(modalOverlay);
            modalOverlay = null;
            modalSheet = null;
            modalOpen = false;
        }
        modalCancelable = cancelable;

        final boolean dark = activeBarDark;
        final int scrimColor = dark ? 0x9E000000 : 0x5C0F172A;
        final int sheetBgColor = dark ? Color.parseColor("#16181D") : Color.parseColor("#FFFFFF");
        final int sheetStroke = dark ? 0x22FFFFFF : 0x120F172A;
        final int inkColor = dark ? Color.parseColor("#F3F4F6") : Color.parseColor("#111827");
        final int mutedColor = dark ? Color.parseColor("#9CA3AF") : Color.parseColor("#6B7280");
        final int softBgColor = dark ? Color.parseColor("#22262E") : Color.parseColor("#F1F3F5");
        final int softBorderColor = dark ? 0x1FFFFFFF : 0x140F172A;
        final int primaryBgColor = primaryDanger
                ? Color.parseColor("#DC2626")
                : (dark ? Color.parseColor("#F3F4F6") : Color.parseColor("#111827"));
        final int primaryTextColor = primaryDanger
                ? Color.WHITE
                : (dark ? Color.parseColor("#111827") : Color.parseColor("#FFFFFF"));
        final int rippleColor = dark ? 0x26FFFFFF : 0x140F172A;

        modalOverlay = new FrameLayout(this);
        modalOverlay.setPadding(
                dp(24) + insetLeftPx,
                dp(20) + insetTopPx,
                dp(24) + insetRightPx,
                dp(20) + Math.max(insetBottomPx, imeBottomPx)
        );

        modalScrim = new View(this);
        modalScrim.setBackgroundColor(scrimColor);
        modalScrim.setAlpha(0f);
        modalScrim.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                if (modalCancelable) {
                    dismissModernModalSheet(null);
                }
            }
        });
        rootContainer.addView(modalScrim, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));

        modalSheet = new LinearLayout(this);
        modalSheet.setOrientation(LinearLayout.VERTICAL);
        modalSheet.setClickable(true);
        modalSheet.setElevation(dp(20));
        GradientDrawable sheetBg = new GradientDrawable();
        sheetBg.setColor(sheetBgColor);
        sheetBg.setStroke(dp(1), sheetStroke);
        sheetBg.setCornerRadius(dp(20));
        modalSheet.setBackground(sheetBg);
        modalSheet.setPadding(dp(20), dp(20), dp(20), dp(18));

        boolean hasTitle = title != null && !title.isEmpty();
        if (hasTitle) {
            TextView titleTv = new TextView(this);
            titleTv.setText(title);
            titleTv.setTextColor(inkColor);
            titleTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 17);
            titleTv.setTypeface(Typeface.DEFAULT_BOLD);
            modalSheet.addView(titleTv);
        }

        boolean hasSubtitle = subtitle != null && !subtitle.isEmpty();
        if (hasSubtitle) {
            TextView subTv = new TextView(this);
            subTv.setText(subtitle);
            subTv.setTextColor(mutedColor);
            subTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13);
            subTv.setPadding(0, hasTitle ? dp(6) : 0, 0, 0);
            modalSheet.addView(subTv);
        }

        if (bodyView != null) {
            LinearLayout.LayoutParams bLp = new LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
            bLp.topMargin = (hasTitle || hasSubtitle) ? dp(14) : 0;
            modalSheet.addView(bodyView, bLp);
        }

        LinearLayout btnRow = new LinearLayout(this);
        btnRow.setOrientation(LinearLayout.HORIZONTAL);
        btnRow.setGravity(Gravity.CENTER_VERTICAL);
        btnRow.setPadding(0, dp(18), 0, 0);

        boolean hasPrimary = primaryLabel != null && !primaryLabel.isEmpty();
        if (secondaryLabel != null && !secondaryLabel.isEmpty()) {
            TextView secBtn = makeSheetChipButton(secondaryLabel, softBgColor, softBorderColor, inkColor, rippleColor, dp(13));
            secBtn.setGravity(Gravity.CENTER);
            secBtn.setTextSize(TypedValue.COMPLEX_UNIT_SP, 14);
            secBtn.setOnClickListener(secondaryClick);
            LinearLayout.LayoutParams sLp = new LinearLayout.LayoutParams(0, dp(44), 1f);
            if (hasPrimary) sLp.setMarginEnd(dp(10));
            btnRow.addView(secBtn, sLp);
        }

        TextView priBtn = null;
        if (hasPrimary) {
            priBtn = makeSheetChipButton(primaryLabel, primaryBgColor, 0, primaryTextColor,
                    dark ? 0x26111827 : 0x33FFFFFF, dp(13));
            priBtn.setGravity(Gravity.CENTER);
            priBtn.setTextSize(TypedValue.COMPLEX_UNIT_SP, 14);
            priBtn.setOnClickListener(primaryClick);
            btnRow.addView(priBtn, new LinearLayout.LayoutParams(0, dp(44), 1f));
        }

        modalSheet.addView(btnRow);
        if (priBtn != null) modalSheet.setTag(priBtn);

        int maxDialogW = Math.min(getResources().getDisplayMetrics().widthPixels - dp(48), dp(356));
        modalOverlay.addView(modalSheet, new FrameLayout.LayoutParams(
                maxDialogW, ViewGroup.LayoutParams.WRAP_CONTENT, Gravity.CENTER));
        rootContainer.addView(modalOverlay, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));
        if (toastHost != null) {
            toastHost.bringToFront();
        }

        modalOpen = true;
        if (focusInput == null) {
            modalSheet.setFocusable(true);
            modalSheet.setFocusableInTouchMode(true);
            modalSheet.requestFocus();
            InputMethodManager imm = (InputMethodManager) getSystemService(Context.INPUT_METHOD_SERVICE);
            if (imm != null && rootContainer != null) {
                imm.hideSoftInputFromWindow(rootContainer.getWindowToken(), 0);
            }
        } else {
            focusInput.post(new Runnable() {
                @Override
                public void run() {
                    if (modalOpen && focusInput.isAttachedToWindow()) {
                        focusInput.requestFocus();
                    }
                }
            });
        }
        modalSheet.setAlpha(0f);
        modalSheet.setScaleX(0.94f);
        modalSheet.setScaleY(0.94f);
        modalScrim.animate().alpha(1f).setDuration(170L).start();
        modalSheet.animate()
                .alpha(1f)
                .scaleX(1f)
                .scaleY(1f)
                .setDuration(190L)
                .setInterpolator(new DecelerateInterpolator(2.2f))
                .withEndAction(new Runnable() {
                    @Override
                    public void run() {
                        if (focusInput != null && modalOpen) {
                            showKeyboardForInput(focusInput);
                        }
                    }
                })
                .start();
    }

    private void dismissModernModalSheet(final Runnable afterAction) {
        if (!modalOpen || modalOverlay == null || modalSheet == null) {
            if (afterAction != null) afterAction.run();
            return;
        }
        modalOpen = false;
        InputMethodManager imm = (InputMethodManager) getSystemService(Context.INPUT_METHOD_SERVICE);
        if (imm != null && rootContainer != null) {
            imm.hideSoftInputFromWindow(rootContainer.getWindowToken(), 0);
        }
        final FrameLayout overlayRef = modalOverlay;
        final View scrimRef = modalScrim;
        final LinearLayout sheetRef = modalSheet;
        modalOverlay = null;
        modalScrim = null;
        modalSheet = null;

        if (scrimRef != null) {
            scrimRef.animate().cancel();
            scrimRef.animate().alpha(0f).setDuration(130L).start();
        }
        sheetRef.animate().cancel();
        sheetRef.animate()
                .alpha(0f)
                .scaleX(0.95f)
                .scaleY(0.95f)
                .setDuration(135L)
                .setInterpolator(new AccelerateInterpolator(1.6f))
                .withEndAction(new Runnable() {
                    @Override
                    public void run() {
                        if (rootContainer != null) {
                            if (scrimRef != null) rootContainer.removeView(scrimRef);
                            rootContainer.removeView(overlayRef);
                        }
                        if (afterAction != null) afterAction.run();
                    }
                })
                .start();
    }

    private void handleIncomingShareIntent(Intent intent) {
        if (intent == null) return;
        String action = intent.getAction();
        if (!Intent.ACTION_SEND.equals(action) && !Intent.ACTION_SEND_MULTIPLE.equals(action)) return;

        final List<Uri> uris = new ArrayList<>();
        if (Intent.ACTION_SEND.equals(action)) {
            @SuppressWarnings("deprecation")
            Uri u = intent.getParcelableExtra(Intent.EXTRA_STREAM);
            if (u != null) uris.add(u);
        } else {
            @SuppressWarnings("deprecation")
            ArrayList<Uri> list = intent.getParcelableArrayListExtra(Intent.EXTRA_STREAM);
            if (list != null) uris.addAll(list);
        }
        if (uris.isEmpty()) return;

        bgExecutor.submit(new Runnable() {
            @Override
            public void run() {
                final List<SharedFileItem> items = new ArrayList<>();
                for (Uri u : uris) {
                    SharedFileItem item = resolveSharedFile(u, intent.getType());
                    if (item != null) items.add(item);
                }
                if (items.isEmpty()) return;
                synchronized (onlineMap) {
                    if (onlineMap.isEmpty()) {
                        Map<String, DiscoveredDevice> discovered = LanDiscoveryEngine.discoverAll(MainActivity.this, store.list(), null);
                        onlineMap.putAll(discovered);
                    }
                }
                runOnUiThread(new Runnable() {
                    @Override
                    public void run() {
                        showSharePushDialog(items);
                    }
                });
            }
        });
    }

    private void showSharePushDialog(final List<SharedFileItem> items) {
        final List<DiscoveredDevice> onlineList = new ArrayList<>();
        synchronized (onlineMap) {
            onlineList.addAll(onlineMap.values());
        }
        if (onlineList.isEmpty()) {
            new AlertDialog.Builder(this)
                    .setTitle("未发现可用 Kindle")
                    .setMessage("请确认 Kindle 已开启 LegadoBox 且与手机在同一 Wi-Fi 或热点下。")
                    .setPositiveButton("重新扫描", new DialogInterface.OnClickListener() {
                        @Override
                        public void onClick(DialogInterface dialog, int which) {
                            startDiscovery(false);
                        }
                    })
                    .setNegativeButton("取消", null)
                    .show();
            return;
        }

        LinearLayout body = new LinearLayout(this);
        body.setOrientation(LinearLayout.VERTICAL);
        body.setPadding(dp(20), dp(12), dp(20), dp(4));

        TextView fileSummary = new TextView(this);
        String summaryText = items.size() == 1
                ? (items.get(0).fileName + " (" + DeviceModels.formatBytes(items.get(0).sizeBytes) + ")")
                : ("共 " + items.size() + " 个文件（首个：" + items.get(0).fileName + "）");
        fileSummary.setText(summaryText);
        fileSummary.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13);
        body.addView(fileSummary);

        TextView devLabel = new TextView(this);
        devLabel.setText("发送到 Kindle");
        devLabel.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12);
        devLabel.setPadding(0, dp(12), 0, dp(4));
        body.addView(devLabel);

        final Spinner devSpinner = new Spinner(this);
        List<String> devNames = new ArrayList<>();
        int defaultIdx = 0;
        for (int i = 0; i < onlineList.size(); i++) {
            DiscoveredDevice d = onlineList.get(i);
            devNames.add(d.displayName() + " (" + d.ip + ")");
            if (activeDevice != null && activeDevice.deviceId.equals(d.deviceId)) {
                defaultIdx = i;
            }
        }
        devSpinner.setAdapter(new ArrayAdapter<>(this, android.R.layout.simple_spinner_dropdown_item, devNames));
        devSpinner.setSelection(defaultIdx);
        body.addView(devSpinner);

        TextView actLabel = new TextView(this);
        actLabel.setText("处理方式");
        actLabel.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12);
        actLabel.setPadding(0, dp(10), 0, dp(4));
        body.addView(actLabel);

        final ShareAction[] actions = ShareAction.values();
        String[] actNames = new String[actions.length];
        int actIdx = 0;
        ShareAction detected = items.get(0).detectedAction;
        for (int i = 0; i < actions.length; i++) {
            actNames[i] = actions[i].label;
            if (actions[i] == detected) actIdx = i;
        }
        final Spinner actSpinner = new Spinner(this);
        actSpinner.setAdapter(new ArrayAdapter<>(this, android.R.layout.simple_spinner_dropdown_item, actNames));
        actSpinner.setSelection(actIdx);
        body.addView(actSpinner);

        new AlertDialog.Builder(this)
                .setTitle("发送到 LegadoBox")
                .setView(body)
                .setPositiveButton("立即发送", new DialogInterface.OnClickListener() {
                    @Override
                    public void onClick(DialogInterface dialog, int which) {
                        DiscoveredDevice target = onlineList.get(devSpinner.getSelectedItemPosition());
                        ShareAction action = actions[actSpinner.getSelectedItemPosition()];
                        executeShareUpload(target, action, items);
                    }
                })
                .setNegativeButton("取消", null)
                .show();
    }

    private void executeShareUpload(final DiscoveredDevice dev, final ShareAction action, final List<SharedFileItem> items) {
        executeShareUpload(dev, action, items, true);
    }

    private void executeShareUpload(final DiscoveredDevice dev, final ShareAction action, final List<SharedFileItem> items, final boolean openAfter) {
        final BoundDevice bound = store.findById(dev.deviceId);
        final String token = bound != null ? bound.clientToken : "";

        final AlertDialog progDlg = new AlertDialog.Builder(this)
                .setTitle("正在发送到 " + dev.displayName())
                .setMessage("准备上传…")
                .setCancelable(false)
                .create();
        progDlg.show();

        bgExecutor.submit(new Runnable() {
            @Override
            public void run() {
                int okCount = 0;
                UploadResult lastRes = null;
                for (int i = 0; i < items.size(); i++) {
                    final SharedFileItem item = items.get(i);
                    final int idx = i + 1;
                    runOnUiThread(new Runnable() {
                        @Override
                        public void run() {
                            progDlg.setMessage("正在上传 (" + idx + "/" + items.size() + ")：" + item.fileName);
                        }
                    });
                    try (InputStream is = getContentResolver().openInputStream(item.uri)) {
                        if (is == null) {
                            lastRes = new UploadResult(false, "", "无法读取文件：" + item.fileName, false);
                            break;
                        }
                        lastRes = KindleBoxApi.uploadFile(dev.ip, dev.port, token, action, item.fileName, is, item.sizeBytes, null);
                        if (!lastRes.ok) {
                            break;
                        }
                        okCount++;
                    } catch (Exception e) {
                        lastRes = new UploadResult(false, "", e.getMessage(), false);
                        break;
                    }
                    if (action != ShareAction.BOOKS) {
                        break;
                    }
                }

                final int finalOk = okCount;
                final UploadResult finalRes = lastRes;
                runOnUiThread(new Runnable() {
                    @Override
                    public void run() {
                        progDlg.dismiss();
                        if (finalRes != null && finalRes.needsAuth) {
                            toast("需要先绑定此 Kindle");
                            showPinVerifyDialog(dev, new Runnable() {
                                @Override
                                public void run() {
                                    executeShareUpload(dev, action, items, openAfter);
                                }
                            });
                            return;
                        }
                        if (finalRes != null && finalRes.ok) {
                            String msg = items.size() > 1 && action == ShareAction.BOOKS
                                    ? ("已发送 " + finalOk + " 本书到「" + dev.displayName() + "」")
                                    : finalRes.message;
                            toastOk(msg);
                            if (openAfter) {
                                openDeviceInWebView(dev, token);
                            }
                        } else {
                            toastErr(finalRes != null && !finalRes.error.isEmpty() ? finalRes.error : "发送失败");
                        }
                    }
                });
            }
        });
    }

    private SharedFileItem resolveSharedFile(Uri uri, String fallbackMime) {
        String name = "";
        long size = -1L;
        try (Cursor c = getContentResolver().query(uri, new String[]{OpenableColumns.DISPLAY_NAME, OpenableColumns.SIZE}, null, null, null)) {
            if (c != null && c.moveToFirst()) {
                int ni = c.getColumnIndex(OpenableColumns.DISPLAY_NAME);
                int si = c.getColumnIndex(OpenableColumns.SIZE);
                if (ni >= 0) name = c.getString(ni);
                if (si >= 0 && !c.isNull(si)) size = c.getLong(si);
            }
        } catch (Exception ignored) {
        }
        if (name == null || name.trim().isEmpty()) {
            String last = uri.getLastPathSegment();
            if (last != null) {
                int slash = last.lastIndexOf('/');
                name = slash >= 0 ? last.substring(slash + 1) : last;
            }
        }
        if (name == null || name.trim().isEmpty()) name = "file";
        String mime = getContentResolver().getType(uri);
        if (mime == null) mime = fallbackMime;
        return new SharedFileItem(uri, name.trim(), size, DeviceModels.classifyFile(name, mime));
    }

    private Button makePillButton(String text, boolean primary) {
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

    private RippleDrawable makeRippleRoundedBg(int fillColor, int strokeColor, int rippleColor, int radiusPx) {
        GradientDrawable shape = makeRoundedBg(fillColor, strokeColor, radiusPx);
        GradientDrawable mask = new GradientDrawable();
        mask.setColor(Color.WHITE);
        mask.setCornerRadius(radiusPx);
        return new RippleDrawable(ColorStateList.valueOf(rippleColor), shape, mask);
    }

    private GradientDrawable makeRoundedBg(int fillColor, int strokeColor, int radiusPx) {
        GradientDrawable gd = new GradientDrawable();
        gd.setColor(fillColor);
        gd.setStroke(dp(1), strokeColor);
        gd.setCornerRadius(radiusPx);
        return gd;
    }

    private int dp(int v) {
        return (int) TypedValue.applyDimension(TypedValue.COMPLEX_UNIT_DIP, v, getResources().getDisplayMetrics());
    }

    private void copyFirmwareToClipboard(String fwText) {
        if (fwText == null || fwText.trim().isEmpty()) return;
        String pure = fwText.trim();
        ClipboardManager cm = (ClipboardManager) getSystemService(Context.CLIPBOARD_SERVICE);
        if (cm != null) {
            cm.setPrimaryClip(ClipData.newPlainText("firmware", pure));
            toastOk("已复制 " + pure);
        }
    }

    private void toast(String msg) {
        showToast(msg, "", 0L);
    }

    private void toastOk(String msg) {
        showToast(msg, "ok", 0L);
    }

    private void toastWarn(String msg) {
        showToast(msg, "warn", 0L);
    }

    private void toastErr(String msg) {
        showToast(msg, "err", 0L);
    }

    private void showToast(final String msg, final String type, final long durationMs) {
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
                if ("ok".equals(type)) {
                    bgColor = Color.parseColor("#16A34A");
                    fgColor = Color.WHITE;
                } else if ("warn".equals(type)) {
                    bgColor = Color.parseColor("#D97706");
                    fgColor = Color.WHITE;
                } else if ("err".equals(type)) {
                    bgColor = dark ? Color.parseColor("#EF4444") : Color.parseColor("#DC2626");
                    fgColor = Color.WHITE;
                } else {
                    bgColor = dark ? Color.parseColor("#F3F4F6") : Color.parseColor("#111827");
                    fgColor = dark ? Color.parseColor("#0B0C0E") : Color.WHITE;
                }

                GradientDrawable gd = new GradientDrawable();
                gd.setColor(bgColor);
                gd.setCornerRadius(dp(14));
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

    private String resolvePhoneDeviceName() {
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

    private void launchInstallWizard() {
        userInteractedHub = true;
        awaitingInternalActivityResult = true;
        startActivityForResult(new Intent(this, InstallWizardActivity.class), REQ_INSTALL_WIZARD);
    }

    private String tryPendingPreseedAuth(DiscoveredDevice dev) {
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
}
