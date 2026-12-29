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

final class MainUpdateCenterController {
    final MainActivity host;

    final MainBatchUpdateController batchController;

    MainUpdateCenterController(MainActivity host) {
        this.host = host;
        this.batchController = new MainBatchUpdateController(host);
    }

    void cleanupBatchTempZip() {
        if (host.activeBatchTempZip != null) {
            if (host.activeBatchTempZip.exists()) {
                //noinspection ResultOfMethodCallIgnored
                host.activeBatchTempZip.delete();
            }
            host.activeBatchTempZip = null;
        }
    }

    void initAppSelfUpdateAutoCheck() {
        final AppUpdateCheckResult cached = AppSelfUpdateManager.loadCachedResult(host);
        if (cached != null) {
            host.cachedAppUpdate = cached;
            updateHubUpdateDotVisibility();
        }
        if (AppSelfUpdateManager.shouldAutoCheckNow(host)) {
            checkAppUpdate(AppSelfUpdateManager.getInstalledVersionName(host));
        }
    }

    // The sheet can open (or reopen) while the startup check is still running.
    // Only the newest sheet should receive the result. All state here belongs to the UI thread.
    void checkAppUpdate(String installed) {
        if (host.appUpdateCheckInFlight) return;
        host.appUpdateCheckInFlight = true;
        host.bgExecutor.submit(() -> {
            try {
                AppUpdateCheckResult result = AppSelfUpdateManager.checkForUpdate(host, installed, true);
                host.runOnUiThread(() -> finishAppCheck(result));
            } catch (RuntimeException failure) {
                host.runOnUiThread(() -> finishAppCheck(null));
            }
        });
    }

    void finishAppCheck(AppUpdateCheckResult result) {
        host.appUpdateCheckInFlight = false;
        if (result != null && result.ok) host.cachedAppUpdate = result;
        updateHubUpdateDotVisibility();
        Consumer<AppUpdateCheckResult> callback = host.pendingAppCheckUi;
        host.pendingAppCheckUi = null;
        if (callback != null) callback.accept(result);
    }

    void updateHubUpdateDotVisibility() {
        if (host.hubUpdateDot == null) return;
        AppUpdateCheckResult res = host.cachedAppUpdate;
        boolean show = res != null && res.ok && res.hasUpdate;
        host.hubUpdateDot.setVisibility(show ? View.VISIBLE : View.GONE);
        host.hubOptions.setContentDescription(show ? "布局与更新，有可用更新" : "布局与更新");
    }

    void launchApkInstaller(File apkFile) {
        launchApkInstaller(apkFile, false);
    }

    void launchApkInstaller(File apkFile, boolean justDownloaded) {
        if (apkFile == null || !apkFile.exists()) {
            host.toastErr("安装包文件不存在");
            return;
        }
        if (!AppSelfUpdateManager.isValidApkArchive(apkFile)) {
            AppSelfUpdateManager.clearCachedApk(host);
            host.toastErr("安装包缓存损坏，请重新点击更新");
            return;
        }
        if (!AppSelfUpdateManager.canRequestPackageInstalls(host)) {
            host.pendingApkInstallFile = apkFile;
            AppSelfUpdateManager.savePendingInstallPath(host, apkFile.getAbsolutePath());
            host.awaitingInternalActivityResult = true;
            try {
                host.startActivityForResult(AppSelfUpdateManager.buildUnknownSourcesIntent(host), host.REQ_UNKNOWN_APP_SOURCES);
                host.toastWarn("请允许「安装未知应用」权限以完成更新");
            } catch (Exception e) {
                host.awaitingInternalActivityResult = false;
                host.pendingApkInstallFile = null;
                AppSelfUpdateManager.clearPendingInstallPath(host);
                host.toastErr("无法打开安装授权页面：" + e.getMessage());
            }
            return;
        }
        AppSelfUpdateManager.clearPendingInstallPath(host);
        // A committed session may never display confirmation. Manual retries and
        // returns from Settings should open the verified file from this Activity.
        if (!justDownloaded) {
            host.toast("正在打开系统安装程序");
            try {
                host.startActivity(AppSelfUpdateManager.buildInstallIntent(host, apkFile));
                return;
            } catch (Exception unavailable) {
                host.toastWarn("无法直接打开安装包，正在尝试其他安装方式");
            }
        }
        host.bgExecutor.submit(() -> {
            try {
                AppSelfUpdateManager.installApkViaSession(host, apkFile);
            } catch (Exception failure) {
                host.runOnUiThread(() -> {
                    if (!justDownloaded) {
                        host.toastErr("无法启动系统安装程序：" + failure.getMessage());
                        return;
                    }
                    try {
                        host.startActivity(AppSelfUpdateManager.buildInstallIntent(host, apkFile));
                    } catch (Exception unavailable) {
                        host.toastErr("无法启动系统安装程序：" + unavailable.getMessage());
                    }
                });
            }
        });
    }

    void showReleaseHistory(String product, List<AppReleaseHistory.Entry> entries,
                                    String installed, AppUpdateCheckResult check) {
        if (entries.isEmpty()) {
            host.toast("暂无更新日志");
            return;
        }
        String available = check != null && check.ok && check.hasUpdate ? check.latestVersion : "";
        new ReleaseNotesView(host, product, entries, installed, available, host.isDarkTheme,
                host.cCard, host.cSurface, host.cBorder, host.cInk, host.cMuted).show();
    }

    TextView updateText(String text, float size, int color, boolean bold) {
        TextView view = new TextView(host);
        view.setText(text);
        view.setTextColor(color);
        view.setTextSize(size);
        if (bold) view.setTypeface(Typeface.DEFAULT_BOLD);
        return view;
    }

    TextView updateLogLink(int color, int ripple) {
        TextView link = updateText("更新日志 ›", 12, color, false);
        link.setPadding(host.dp(8), host.dp(9), 0, host.dp(9));
        link.setBackground(host.makeRippleRoundedBg(Color.TRANSPARENT, 0, ripple, host.dp(8)));
        return link;
    }

    void showBatchUpdateDialog() { batchController.showBatchUpdateDialog(); }
    View makeUpdateChecklistRow(String name, String verText, boolean showCheckbox, boolean checked, boolean enabled, String badgeText, int badgeColor, int badgeBgColor, String subErrorText, int errColor, int rowBg, int borderCol, int inkColor, int mutedColor, int priBg, int priFg, View.OnClickListener onClick) { return batchController.makeUpdateChecklistRow(name, verText, showCheckbox, checked, enabled, badgeText, badgeColor, badgeBgColor, subErrorText, errColor, rowBg, borderCol, inkColor, mutedColor, priBg, priFg, onClick); }
    void confirmBatchLocalZip(final Uri fileUri, final boolean isBox) { batchController.confirmBatchLocalZip(fileUri, isBox); }
    void launchBatchZipPicker(int reqCode, String chooserTitle) { batchController.launchBatchZipPicker(reqCode, chooserTitle); }
    List<DiscoveredDevice> collectOrderedOnlineDevices() { return batchController.collectOrderedOnlineDevices(); }
    void executeInlineOnlineBoxBatch(final int sessionId, final List<DiscoveredDevice> targets, final SelfUpdateCheckResult preChecked, final boolean[] batchRunning, final Map<String, MainActivity.InlineUpdateRowState> inlineStates, final List<DiscoveredDevice> failedTargetsOut, final Runnable refreshUi) { batchController.executeInlineOnlineBoxBatch(sessionId, targets, preChecked, batchRunning, inlineStates, failedTargetsOut, refreshUi); }
    void executeInlineOnlineLegadoBatch(final int sessionId, final List<DiscoveredDevice> targets, final SelfUpdateCheckResult preChecked, final boolean[] batchRunning, final Map<String, MainActivity.InlineUpdateRowState> inlineStates, final List<DiscoveredDevice> failedTargetsOut, final Runnable refreshUi) { batchController.executeInlineOnlineLegadoBatch(sessionId, targets, preChecked, batchRunning, inlineStates, failedTargetsOut, refreshUi); }
    void runBatchLocalUpdate(final Uri fileUri, final boolean isBox, final List<DiscoveredDevice> targets) { batchController.runBatchLocalUpdate(fileUri, isBox, targets); }
    void executeLocalZipBatch(final File tmpZip, final String fileName, final boolean isBox, final List<DiscoveredDevice> targets, final List<MainBatchUpdateController.BatchRowUi> rowUis, final TextView doneBtn, final TextView retryBtn) { batchController.executeLocalZipBatch(tmpZip, fileName, isBox, targets, rowUis, doneBtn, retryBtn); }
    DiscoveredDevice waitBoxRestart(DiscoveredDevice dev, String expectedVersion) { return batchController.waitBoxRestart(dev, expectedVersion); }
    View[] openBatchProgressDialog(String title, String subtitle, List<DiscoveredDevice> targets, List<MainBatchUpdateController.BatchRowUi> outRowUis) { return batchController.openBatchProgressDialog(title, subtitle, targets, outRowUis); }
    TextView findSecondaryDialogButton() { return batchController.findSecondaryDialogButton(); }
    void setBatchRowProgress(final MainBatchUpdateController.BatchRowUi ui, final int pct, final String pctText, final String stageText, final boolean isError, final boolean isOk) { batchController.setBatchRowProgress(ui, pct, pctText, stageText, isError, isOk); }
    void finishBatchProgressDialog(final TextView doneBtn, final TextView retryBtn, final int okCount, final int skippedCount, final int failedCount, final String summaryMsg, final Runnable retryAction) { batchController.finishBatchProgressDialog(doneBtn, retryBtn, okCount, skippedCount, failedCount, summaryMsg, retryAction); }
    static String buildBatchSummary(String prefix, int updated, int latest, int skipped, int failed) { return MainBatchUpdateController.buildBatchSummary(prefix, updated, latest, skipped, failed); }
}
