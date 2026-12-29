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

    MainUpdateCenterController(MainActivity host) {
        this.host = host;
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

    void showBatchUpdateDialog() {
        final int sessionId = ++host.updateSheetSessionSeq;
        final List<DiscoveredDevice> onlineList = collectOrderedOnlineDevices();
        final String installedAppVer = AppSelfUpdateManager.getInstalledVersionName(host);
        final String appVerTag = DeviceModels.formatVersionTag(installedAppVer);
        final String appVersionLabel = appVerTag.isEmpty() ? "当前版本" : appVerTag;

        final boolean dark = host.activeBarDark;
        final int inkColor = dark ? Color.parseColor("#F3F4F6") : Color.parseColor("#111827");
        final int mutedColor = dark ? Color.parseColor("#9CA3AF") : Color.parseColor("#6B7280");
        final int cardBg = dark ? 0x17FFFFFF : 0x0A0F172A;
        final int rowBg = dark ? Color.parseColor("#1A1E27") : Color.parseColor("#FFFFFF");
        final int borderCol = dark ? 0x1AFFFFFF : 0x0E0F172A;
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
            BoundDevice b = host.store.findById(d.deviceId);
            boolean boundOk = !d.requirePin || (b != null && !b.clientToken.isEmpty());
            boxBound[i] = boundOk;
            boxChecked[i] = boundOk;
            legChecked[i] = boundOk && (!d.legadoRunning || host.autoStopRunningLegado);
            if (boundOk && d.legadoRunning) {
                hasRunningLegado = true;
            }
        }

        final SelfUpdateCheckResult[] latestCheck = new SelfUpdateCheckResult[1];
        final boolean[] boxChecking = new boolean[]{!onlineList.isEmpty()};
        final SelfUpdateCheckResult[] latestLegCheck = new SelfUpdateCheckResult[1];
        final boolean[] legChecking = new boolean[]{!onlineList.isEmpty()};
        final AppUpdateCheckResult[] appCheckHolder = new AppUpdateCheckResult[]{host.cachedAppUpdate};
        final int[] activeTab = new int[]{0}; // 0 = LegadoBox, 1 = 开源阅读
        final boolean[] batchRunning = new boolean[]{false};
        final Map<String, MainActivity.InlineUpdateRowState> inlineBoxStates = new LinkedHashMap<>();
        final List<DiscoveredDevice> lastFailedBoxTargets = new ArrayList<>();
        final Map<String, MainActivity.InlineUpdateRowState> inlineLegStates = new LinkedHashMap<>();
        final List<DiscoveredDevice> lastFailedLegTargets = new ArrayList<>();

        LinearLayout sheetRoot = new LinearLayout(host);
        sheetRoot.setOrientation(LinearLayout.VERTICAL);

        // Keep the check and close controls reachable above a scrolling device list.
        LinearLayout topHeader = new LinearLayout(host);
        topHeader.setGravity(Gravity.CENTER_VERTICAL);
        topHeader.setPadding(0, 0, 0, host.dp(12));
        sheetRoot.addView(topHeader);
        UpdateIconView cloud = new UpdateIconView(host);
        cloud.setIconColor(inkColor);
        topHeader.addView(cloud, host.dp(22), host.dp(22));
        TextView title = updateText("更新中心", 18, inkColor, true);
        title.setPadding(host.dp(7), 0, 0, 0);
        topHeader.addView(title, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
        TextView globalCheckBtn = host.makeSheetChipButton("检查更新", softBg, 0, inkColor, rippleCol, host.dp(99));
        globalCheckBtn.setPadding(host.dp(12), host.dp(8), host.dp(12), host.dp(8));
        topHeader.addView(globalCheckBtn);
        TextView close = updateText("×", 20, inkColor, false);
        close.setContentDescription("关闭更新中心");
        close.setGravity(Gravity.CENTER);
        close.setBackground(host.makeRippleRoundedBg(softBg, Color.TRANSPARENT, rippleCol, host.dp(99)));
        close.setOnClickListener(v -> {
            if (host.modalCancelable) host.dismissModernModalSheet(null);
        });
        LinearLayout.LayoutParams closeLp = new LinearLayout.LayoutParams(host.dp(34), host.dp(34));
        closeLp.setMarginStart(host.dp(8));
        topHeader.addView(close, closeLp);

        final int maxScrollH = Math.min(host.dp(560), Math.round(host.getResources().getDisplayMetrics().heightPixels * 0.72f));
        ScrollView bodyScroll = new ScrollView(host) {
            @Override
            protected void onMeasure(int widthMeasureSpec, int heightMeasureSpec) {
                int available = View.MeasureSpec.getMode(heightMeasureSpec) == View.MeasureSpec.UNSPECIFIED
                        ? maxScrollH : Math.min(maxScrollH, View.MeasureSpec.getSize(heightMeasureSpec));
                int capped = View.MeasureSpec.makeMeasureSpec(available, View.MeasureSpec.AT_MOST);
                super.onMeasure(widthMeasureSpec, capped);
            }
        };
        bodyScroll.setOverScrollMode(View.OVER_SCROLL_IF_CONTENT_SCROLLS);
        bodyScroll.setVerticalScrollBarEnabled(true);
        sheetRoot.addView(bodyScroll, new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));

        LinearLayout body = new LinearLayout(host);
        body.setOrientation(LinearLayout.VERTICAL);
        bodyScroll.addView(body);

        // ===== 1. 本机应用更新卡片 =====
        LinearLayout androidCard = new LinearLayout(host);
        androidCard.setOrientation(LinearLayout.VERTICAL);
        androidCard.setPadding(host.dp(14), host.dp(4), host.dp(14), host.dp(12));
        androidCard.setBackground(host.makeRoundedBg(cardBg, Color.TRANSPARENT, host.dp(16)));
        LinearLayout.LayoutParams acLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        acLp.bottomMargin = host.dp(10);
        body.addView(androidCard, acLp);

        LinearLayout phoneHeader = new LinearLayout(host);
        phoneHeader.setGravity(Gravity.CENTER_VERTICAL);
        phoneHeader.addView(updateText("本机应用", 15, inkColor, true),
                new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
        TextView appLog = updateLogLink(infoColor, rippleCol);
        appLog.setContentDescription("本机应用更新日志");
        appLog.setOnClickListener(v -> {
            AppUpdateCheckResult snapshot = host.cachedAppUpdate;
            showReleaseHistory("本机应用", AppSelfUpdateManager.releaseHistory(host, installedAppVer, snapshot),
                    installedAppVer, snapshot);
        });
        phoneHeader.addView(appLog);
        androidCard.addView(phoneHeader);
        LinearLayout androidTopRow = new LinearLayout(host);
        androidTopRow.setGravity(Gravity.CENTER_VERTICAL);
        androidCard.addView(androidTopRow);
        TextView appHeadline = updateText(appVersionLabel, 13, mutedColor, false);
        appHeadline.setPadding(0, 0, host.dp(6), 0);
        androidTopRow.addView(appHeadline, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        final TextView appStatusPill = new TextView(host);
        appStatusPill.setTextColor(mutedColor);
        appStatusPill.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11f);
        appStatusPill.setTypeface(Typeface.DEFAULT_BOLD);
        appStatusPill.setPadding(host.dp(8), host.dp(3), host.dp(8), host.dp(3));
        final GradientDrawable appPillBg = new GradientDrawable();
        appPillBg.setColor(softBg);
        appPillBg.setCornerRadius(host.dp(99));
        appStatusPill.setBackground(appPillBg);
        androidTopRow.addView(appStatusPill);

        final FrameLayout appActionPill = new FrameLayout(host);
        appActionPill.setBackground(host.makeRippleRoundedBg(priBg, 0, dark ? 0x26111827 : 0x33FFFFFF, host.dp(99)));
        appActionPill.setClipToOutline(true);
        appActionPill.setVisibility(View.GONE);
        LinearLayout.LayoutParams aapLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT, host.dp(30));
        aapLp.setMarginStart(host.dp(8));
        androidTopRow.addView(appActionPill, aapLp);

        final View appProgressFill = new View(host);
        appProgressFill.setBackgroundColor(okColor);
        appProgressFill.setAlpha(0.32f);
        appActionPill.addView(appProgressFill, new FrameLayout.LayoutParams(
                0, ViewGroup.LayoutParams.MATCH_PARENT, Gravity.START));

        final TextView appActionText = new TextView(host);
        appActionText.setText("更新");
        appActionText.setTextColor(priFg);
        appActionText.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12f);
        appActionText.setTypeface(Typeface.DEFAULT_BOLD);
        appActionText.setGravity(Gravity.CENTER);
        appActionText.setMinWidth(host.dp(64));
        appActionText.setPadding(host.dp(12), 0, host.dp(12), 0);
        appActionPill.addView(appActionText, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.MATCH_PARENT));

        final Runnable refreshGlobalCheckBtn = new Runnable() {
            @Override
            public void run() {
                boolean busy = host.appUpdateCheckInFlight || boxChecking[0] || legChecking[0];
                globalCheckBtn.setText(busy ? "检查中…" : "检查更新");
                globalCheckBtn.setEnabled(!busy);
                globalCheckBtn.setAlpha(busy ? 0.55f : 1f);
            }
        };

        final Runnable refreshAppCardState = new Runnable() {
            @Override
            public void run() {
                refreshGlobalCheckBtn.run();
                AppUpdateCheckResult res = appCheckHolder[0];
                if (res == null && host.appUpdateCheckInFlight) {
                    appHeadline.setText(appVersionLabel);
                    appStatusPill.setText("检查中…");
                    appStatusPill.setTextColor(mutedColor);
                    appPillBg.setColor(softBg);
                    appStatusPill.setVisibility(View.VISIBLE);
                    appActionPill.setVisibility(View.GONE);
                    return;
                }
                if (res == null || !res.ok) {
                    appHeadline.setText(appVersionLabel);
                    appStatusPill.setText("检查失败");
                    appStatusPill.setTextColor(warnColor);
                    appPillBg.setColor(warnSoft);
                    appStatusPill.setVisibility(View.VISIBLE);
                    appActionPill.setVisibility(View.GONE);
                    return;
                }
                if (res.hasUpdate) {
                    String latestTag = DeviceModels.formatVersionTag(res.latestVersion);
                    String sizeStr = res.assetSize > 0 ? (" · " + DeviceModels.formatBytes(res.assetSize)) : "";
                    appHeadline.setText(appVersionLabel + " → " + latestTag + sizeStr);
                    appStatusPill.setVisibility(View.GONE);
                    appActionPill.setVisibility(View.VISIBLE);
                    if (!host.appApkDownloadInFlight.get()) {
                        File cachedApk = AppSelfUpdateManager.findVerifiedCachedApk(host, res);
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
                    appStatusPill.setTextColor(okColor);
                    appPillBg.setColor(okSoft);
                    appStatusPill.setVisibility(View.VISIBLE);
                    appActionPill.setVisibility(View.GONE);
                }
            }
        };

        final Runnable triggerAppReleaseCheck = () -> {
            host.pendingAppCheckUi = result -> {
                if (!host.modalOpen || host.updateSheetSessionSeq != sessionId) return;
                appCheckHolder[0] = result;
                refreshAppCardState.run();
            };
            appCheckHolder[0] = null;
            checkAppUpdate(installedAppVer);
            refreshAppCardState.run();
        };

        appActionPill.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                final AppUpdateCheckResult chk = appCheckHolder[0];
                if (chk == null || !chk.ok || !chk.hasUpdate) return;
                if (host.appApkDownloadInFlight.get()) return;
                File cachedApk = AppSelfUpdateManager.findVerifiedCachedApk(host, chk);
                if (cachedApk != null) {
                    launchApkInstaller(cachedApk);
                    return;
                }
                if (chk.downloadUrl.isEmpty()) {
                    host.toastWarn("缺少下载地址，请重新检查更新");
                    return;
                }
                host.appApkDownloadInFlight.set(true);
                appActionPill.setEnabled(false);
                appActionText.setText("连接中");
                host.bgExecutor.submit(new Runnable() {
                    @Override
                    public void run() {
                        try {
                            final File apk = AppSelfUpdateManager.downloadApkWithMirrors(
                                    host,
                                    chk,
                                    new AppSelfUpdateManager.DownloadCallback() {
                                        @Override
                                        public void onProgress(final int percent, final long downloadedBytes, final long totalBytes, final String viaMirror) {
                                            host.runOnUiThread(new Runnable() {
                                                @Override
                                                public void run() {
                                                    if (!host.modalOpen || host.updateSheetSessionSeq != sessionId) return;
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
                            host.runOnUiThread(new Runnable() {
                                @Override
                                public void run() {
                                    host.appApkDownloadInFlight.set(false);
                                    if (host.modalOpen && host.updateSheetSessionSeq == sessionId) {
                                        refreshAppCardState.run();
                                    }
                                    launchApkInstaller(apk, true);
                                }
                            });
                        } catch (final Exception e) {
                            host.runOnUiThread(new Runnable() {
                                @Override
                                public void run() {
                                    host.appApkDownloadInFlight.set(false);
                                    if (host.modalOpen && host.updateSheetSessionSeq == sessionId) {
                                        refreshAppCardState.run();
                                    }
                                    host.toastErr("下载失败：" + e.getMessage());
                                }
                            });
                        }
                    }
                });
            }
        });

        refreshAppCardState.run();

        if (onlineList.isEmpty()) {
            LinearLayout emptyNotice = new LinearLayout(host);
            emptyNotice.setOrientation(LinearLayout.VERTICAL);
            emptyNotice.setGravity(Gravity.CENTER);
            emptyNotice.setPadding(host.dp(14), host.dp(18), host.dp(14), host.dp(18));
            emptyNotice.setBackground(host.makeRoundedBg(cardBg, borderCol, host.dp(14)));
            TextView emptyTitle = new TextView(host);
            emptyTitle.setText("暂无在线 Kindle");
            emptyTitle.setTextColor(inkColor);
            emptyTitle.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13f);
            emptyTitle.setTypeface(Typeface.DEFAULT_BOLD);
            emptyNotice.addView(emptyTitle);

            TextView emptyTv = new TextView(host);
            emptyTv.setText("连接后可更新 LegadoBox Kindle 版和开源阅读");
            emptyTv.setTextColor(mutedColor);
            emptyTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12f);
            emptyTv.setPadding(0, host.dp(4), 0, 0);
            emptyNotice.addView(emptyTv);
            body.addView(emptyNotice);

            globalCheckBtn.setOnClickListener(new View.OnClickListener() {
                @Override
                public void onClick(View v) {
                    if (host.appApkDownloadInFlight.get()) {
                        host.toastWarn("正在下载安装包，请稍候");
                        return;
                    }
                    triggerAppReleaseCheck.run();
                }
            });

            host.showModernModalSheet(null, null, sheetRoot, null, false, null, null, null, null, true);
            triggerAppReleaseCheck.run();
            return;
        }

        LinearLayout kindlePanel = new LinearLayout(host);
        kindlePanel.setOrientation(LinearLayout.VERTICAL);
        kindlePanel.setPadding(host.dp(12), host.dp(12), host.dp(12), host.dp(8));
        kindlePanel.setBackground(host.makeRoundedBg(cardBg, Color.TRANSPARENT, host.dp(16)));
        body.addView(kindlePanel);
        LinearLayout kindleHeader = new LinearLayout(host);
        kindleHeader.setGravity(Gravity.CENTER_VERTICAL);
        kindleHeader.setPadding(host.dp(2), 0, host.dp(2), host.dp(10));
        kindleHeader.addView(updateText("Kindle", 15, inkColor, true),
                new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
        kindleHeader.addView(updateText(n + " 台在线", 12, mutedColor, false));
        kindlePanel.addView(kindleHeader);

        LinearLayout tabBar = new LinearLayout(host);
        tabBar.setPadding(host.dp(2), host.dp(2), host.dp(2), host.dp(2));
        tabBar.setBackground(host.makeRoundedBg(softBg, Color.TRANSPARENT, host.dp(99)));
        kindlePanel.addView(tabBar);

        final TextView tabBoxBtn = new TextView(host);
        tabBoxBtn.setText("LegadoBox");
        tabBoxBtn.setGravity(Gravity.CENTER);
        tabBoxBtn.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
        tabBoxBtn.setTypeface(Typeface.DEFAULT_BOLD);
        tabBoxBtn.setPadding(host.dp(8), host.dp(7), host.dp(8), host.dp(7));
        tabBar.addView(tabBoxBtn, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        final TextView tabLegBtn = new TextView(host);
        tabLegBtn.setText("开源阅读");
        tabLegBtn.setGravity(Gravity.CENTER);
        tabLegBtn.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
        tabLegBtn.setTypeface(Typeface.DEFAULT_BOLD);
        tabLegBtn.setPadding(host.dp(8), host.dp(7), host.dp(8), host.dp(7));
        tabBar.addView(tabLegBtn, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        LinearLayout summary = new LinearLayout(host);
        summary.setGravity(Gravity.CENTER_VERTICAL);
        summary.setPadding(host.dp(2), 0, host.dp(2), 0);
        summary.setMinimumHeight(host.dp(40));
        TextView latestLabel = updateText("", 12.5f, mutedColor, false);
        summary.addView(latestLabel, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
        TextView kindleLog = updateLogLink(infoColor, rippleCol);
        summary.addView(kindleLog);
        kindlePanel.addView(summary);

        // Conditional Auto-stop Switch Row (Tab 1 only, visible ONLY if at least 1 bound device is running Legado)
        final LinearLayout stopRow = new LinearLayout(host);
        stopRow.setOrientation(LinearLayout.HORIZONTAL);
        stopRow.setGravity(Gravity.CENTER_VERTICAL);
        stopRow.setPadding(host.dp(10), host.dp(8), host.dp(10), host.dp(8));
        stopRow.setBackground(host.makeRippleRoundedBg(rowBg, borderCol, rippleCol, host.dp(11)));
        LinearLayout.LayoutParams srLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        srLp.bottomMargin = host.dp(8);
        stopRow.setVisibility(View.GONE);
        kindlePanel.addView(stopRow, srLp);

        LinearLayout stopTextCol = new LinearLayout(host);
        stopTextCol.setOrientation(LinearLayout.VERTICAL);
        TextView stopTitleTv = new TextView(host);
        stopTitleTv.setText("更新前自动停止阅读");
        stopTitleTv.setTextColor(inkColor);
        stopTitleTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
        stopTitleTv.setTypeface(Typeface.DEFAULT_BOLD);
        stopTextCol.addView(stopTitleTv);
        final TextView stopHintTv = new TextView(host);
        stopHintTv.setTextColor(mutedColor);
        stopHintTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11f);
        stopTextCol.addView(stopHintTv);
        stopRow.addView(stopTextCol, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        final FrameLayout switchTrack = new FrameLayout(host);
        final GradientDrawable switchTrackBg = new GradientDrawable();
        switchTrackBg.setCornerRadius(host.dp(99));
        switchTrack.setBackground(switchTrackBg);
        final View switchKnob = new View(host);
        GradientDrawable knobBg = new GradientDrawable();
        knobBg.setShape(GradientDrawable.OVAL);
        knobBg.setColor(Color.WHITE);
        switchKnob.setBackground(knobBg);
        switchKnob.setElevation(host.dp(2));
        FrameLayout.LayoutParams skLp = new FrameLayout.LayoutParams(host.dp(18), host.dp(18), Gravity.CENTER_VERTICAL | Gravity.START);
        skLp.leftMargin = host.dp(2);
        switchTrack.addView(switchKnob, skLp);
        stopRow.addView(switchTrack, new LinearLayout.LayoutParams(host.dp(40), host.dp(22)));

        // Shared Select Toolbar (hidden when only 1 Kindle is online)
        final LinearLayout selectToolbar = new LinearLayout(host);
        selectToolbar.setOrientation(LinearLayout.HORIZONTAL);
        selectToolbar.setGravity(Gravity.CENTER_VERTICAL);
        LinearLayout.LayoutParams stLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        stLp.bottomMargin = host.dp(6);
        selectToolbar.setVisibility(n > 1 ? View.VISIBLE : View.GONE);
        kindlePanel.addView(selectToolbar, stLp);

        final TextView selectCountTv = new TextView(host);
        selectCountTv.setTextColor(mutedColor);
        selectCountTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11.5f);
        selectToolbar.addView(selectCountTv, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        final TextView selectAllBtn = new TextView(host);
        selectAllBtn.setTextColor(infoColor);
        selectAllBtn.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11.5f);
        selectAllBtn.setTypeface(Typeface.DEFAULT_BOLD);
        selectAllBtn.setPadding(host.dp(10), host.dp(6), host.dp(2), host.dp(6));
        selectToolbar.addView(selectAllBtn);

        // Unified Device Rows Container
        final LinearLayout rowsWrap = new LinearLayout(host);
        rowsWrap.setOrientation(LinearLayout.VERTICAL);
        LinearLayout.LayoutParams rwLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);

        kindlePanel.addView(rowsWrap, rwLp);

        // Single Primary Action Button
        final TextView panelPrimaryBtn = host.makeSheetChipButton("一键更新", priBg, 0, priFg,
                dark ? 0x26111827 : 0x33FFFFFF, host.dp(12));
        panelPrimaryBtn.setGravity(Gravity.CENTER);
        panelPrimaryBtn.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13.5f);
        LinearLayout.LayoutParams ppLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, host.dp(42));
        ppLp.topMargin = host.dp(10);
        kindlePanel.addView(panelPrimaryBtn, ppLp);

        // Use the same local ZIP action for either Kindle component.
        final TextView boxLocalLink = new TextView(host);
        boxLocalLink.setText("从本地安装包更新 ›");
        boxLocalLink.setTextColor(mutedColor);
        boxLocalLink.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11.5f);
        boxLocalLink.setGravity(Gravity.CENTER);
        boxLocalLink.setPadding(host.dp(8), host.dp(10), host.dp(8), host.dp(6));
        kindlePanel.addView(boxLocalLink);

        final boolean showCheckboxes = n > 1;
        final boolean showStopRow = hasRunningLegado;

        final Runnable refreshDialogState = new Runnable() {
            @Override
            public void run() {
                refreshGlobalCheckBtn.run();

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
                tabBoxBtn.setText(updatableBoundCount > 0 ? ("LegadoBox · " + updatableBoundCount) : "LegadoBox");
                tabBoxBtn.setTextColor(isBoxTab ? inkColor : mutedColor);
                tabBoxBtn.setBackground(isBoxTab ? host.makeRoundedBg(rowBg, dark ? borderCol : Color.TRANSPARENT, host.dp(99)) : null);
                tabLegBtn.setText(legUpdatableBoundCount > 0 ? ("开源阅读 · " + legUpdatableBoundCount) : "开源阅读");
                tabLegBtn.setTextColor(!isBoxTab ? inkColor : mutedColor);
                tabLegBtn.setBackground(!isBoxTab ? host.makeRoundedBg(rowBg, dark ? borderCol : Color.TRANSPARENT, host.dp(99)) : null);

                SelfUpdateCheckResult activeChk = isBoxTab ? chk : legChk;
                tabBoxBtn.setSelected(isBoxTab);
                tabLegBtn.setSelected(!isBoxTab);
                boolean checking = isBoxTab ? boxChecking[0] : legChecking[0];
                String latest = isBoxTab ? targetVer : legTargetVer;
                latestLabel.setText(checking ? "正在检查版本…" : latest.isEmpty()
                        ? "版本检查失败" : "最新版 " + DeviceModels.formatVersionTag(latest));
                latestLabel.setTextColor(!checking && latest.isEmpty() ? warnColor : mutedColor);
                String product = isBoxTab ? "LegadoBox Kindle 版" : "开源阅读";
                kindleLog.setContentDescription(product + "更新日志");
                kindleLog.setVisibility(activeChk != null && activeChk.ok && !activeChk.releaseNotes.trim().isEmpty()
                        ? View.VISIBLE : View.GONE);

                rowsWrap.removeAllViews();
                int selected;
                int available;
                boolean singleInstall = false;
                if (isBoxTab) {
                    stopRow.setVisibility(View.GONE);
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

                        MainActivity.InlineUpdateRowState inlineSt = inlineBoxStates.get(d.deviceId);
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
                            badgeText = "已是最新";
                            badgeColor = mutedColor;
                            badgeBgCol = softBg;
                        } else {
                            badgeText = boxChecking[0] ? "检查中" : "未知";
                            badgeColor = mutedColor;
                            badgeBgCol = softBg;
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
                                            host.toastWarn("请先点击该设备卡片完成绑定");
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

                    selected = checkedCount;
                    available = updatableCheckedCount;
                    selectAllBtn.setEnabled(boundCount > 0 && !batchRunning[0]);
                    selectAllBtn.setText(boundCount > 0 && checkedCount == boundCount ? "取消全选" : "全选");
                    selectCountTv.setText("已选 " + selected + "/" + boundCount + " 台");
                } else {
                    stopRow.setVisibility(showStopRow ? View.VISIBLE : View.GONE);
                    stopRow.setEnabled(!batchRunning[0]);
                    if (showStopRow) {
                        switchTrackBg.setColor(host.autoStopRunningLegado ? okColor : (dark ? 0x38FFFFFF : 0x336B7280));
                        switchKnob.setTranslationX(host.autoStopRunningLegado ? host.dp(18) : 0f);
                        stopHintTv.setText(host.autoStopRunningLegado ? "推送前将自动退出运行中的开源阅读" : "检测到设备正在阅读，开启后可一并更新");
                    }

                    int legEligibleCount = 0;
                    int legSelectedCount = 0;
                    int legUpdatableCheckedCount = 0;

                    for (int i = 0; i < n; i++) {
                        final int idx = i;
                        final DiscoveredDevice d = onlineList.get(i);
                        final boolean eligible = boxBound[i] && (!d.legadoRunning || host.autoStopRunningLegado);
                        final boolean effectiveChecked = showCheckboxes ? legChecked[i] : eligible;
                        if (eligible) legEligibleCount++;
                        if (eligible && effectiveChecked) legSelectedCount++;

                        String curLeg = d.legadoVersion != null ? d.legadoVersion.trim() : "";
                        boolean isUninstalled = curLeg.isEmpty();
                        boolean needsLegUpdate = !legTargetVer.isEmpty()
                                && (isUninstalled || DeviceModels.compareSemver(curLeg, legTargetVer) < 0);

                        MainActivity.InlineUpdateRowState inlineSt = inlineLegStates.get(d.deviceId);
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
                            badgeText = host.autoStopRunningLegado ? "将先停止" : "阅读中";
                            badgeColor = host.autoStopRunningLegado ? infoColor : warnColor;
                            badgeBgCol = host.autoStopRunningLegado ? infoSoft : warnSoft;
                        } else if (needsLegUpdate) {
                            badgeText = isUninstalled ? "可安装" : "可更新";
                            badgeColor = okColor;
                            badgeBgCol = okSoft;
                        } else if (!legTargetVer.isEmpty()) {
                            badgeText = "已是最新";
                            badgeColor = mutedColor;
                            badgeBgCol = softBg;
                        } else {
                            badgeText = legChecking[0] ? "检查中" : "未知";
                            badgeColor = mutedColor;
                            badgeBgCol = softBg;
                        }

                        if (eligible && effectiveChecked && needsLegUpdate) {
                            legUpdatableCheckedCount++;
                            singleInstall = isUninstalled;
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
                                            host.toastWarn("请先点击该设备卡片完成绑定");
                                            return;
                                        }
                                        if (d.legadoRunning && !host.autoStopRunningLegado) {
                                            host.toastWarn("开源阅读运行中，可开启上方「自动停止」开关");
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

                    selected = legSelectedCount;
                    available = legUpdatableCheckedCount;
                    selectAllBtn.setEnabled(legEligibleCount > 0 && !batchRunning[0]);
                    selectAllBtn.setText(legEligibleCount > 0 && selected == legEligibleCount ? "取消全选" : "全选");
                    selectCountTv.setText("已选 " + selected + "/" + legEligibleCount + " 台");
                }
                selectAllBtn.setAlpha(selectAllBtn.isEnabled() ? 1f : 0.45f);
                boolean downloadable = isBoxTab ? hasDownload : legHasDownload;
                int failures = isBoxTab ? lastFailedBoxTargets.size() : lastFailedLegTargets.size();
                boolean canUpdate = !checking && downloadable && (failures > 0 || available > 0);
                panelPrimaryBtn.setVisibility(batchRunning[0] || canUpdate ? View.VISIBLE : View.GONE);
                panelPrimaryBtn.setEnabled(!batchRunning[0] && canUpdate);
                panelPrimaryBtn.setAlpha(batchRunning[0] ? 0.55f : 1f);
                if (batchRunning[0]) {
                    panelPrimaryBtn.setText("正在更新…");
                } else if (failures > 0) {
                    panelPrimaryBtn.setText("重试失败项（" + failures + " 台）");
                } else {
                    boolean install = !isBoxTab && available == 1 && singleInstall;
                    String action = install ? "安装" : "更新";
                    panelPrimaryBtn.setText(showCheckboxes ? action + "（" + available + " 台）"
                            : action + (install ? " " : "至 ") + DeviceModels.formatVersionTag(latest));
                }
                boxLocalLink.setEnabled(selected > 0 && !batchRunning[0]);
                boxLocalLink.setAlpha(boxLocalLink.isEnabled() ? 1f : 0.45f);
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

        kindleLog.setOnClickListener(v -> {
            boolean box = activeTab[0] == 0;
            SelfUpdateCheckResult result = box ? latestCheck[0] : latestLegCheck[0];
            if (result == null || !result.ok || result.releaseNotes.trim().isEmpty()) return;
            showReleaseHistory(box ? "LegadoBox Kindle 版" : "开源阅读",
                    Collections.singletonList(new AppReleaseHistory.Entry(result.latestVersion, "", result.releaseNotes)),
                    "", null);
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
                        boolean el = boxBound[i] && (!onlineList.get(i).legadoRunning || host.autoStopRunningLegado);
                        if (el) {
                            elTotal++;
                            if (legChecked[i]) curChecked++;
                        }
                    }
                    boolean next = curChecked < elTotal;
                    for (int i = 0; i < n; i++) {
                        boolean el = boxBound[i] && (!onlineList.get(i).legadoRunning || host.autoStopRunningLegado);
                        if (el) legChecked[i] = next;
                    }
                }
                refreshDialogState.run();
            }
        });

        stopRow.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                host.autoStopRunningLegado = !host.autoStopRunningLegado;
                for (int i = 0; i < n; i++) {
                    DiscoveredDevice d = onlineList.get(i);
                    if (boxBound[i] && d.legadoRunning) {
                        legChecked[i] = host.autoStopRunningLegado;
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
                            boolean el = boxBound[i] && (!d.legadoRunning || host.autoStopRunningLegado);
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
                }
            }
        });

        boxLocalLink.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                if (batchRunning[0]) {
                    host.toastWarn("正在在线更新中，请稍候");
                    return;
                }
                final boolean isBoxTab = activeTab[0] == 0;
                final List<DiscoveredDevice> chosen = new ArrayList<>();
                for (int i = 0; i < n; i++) {
                    boolean el = isBoxTab ? boxBound[i] : (boxBound[i] && (!onlineList.get(i).legadoRunning || host.autoStopRunningLegado));
                    boolean isSelected = !showCheckboxes || (isBoxTab ? boxChecked[i] : legChecked[i]);
                    if (el && isSelected) chosen.add(onlineList.get(i));
                }
                if (chosen.isEmpty()) return;
                host.pendingLocalUpdateTargets = chosen;
                host.dismissModernModalSheet(new Runnable() {
                    @Override
                    public void run() {
                        launchBatchZipPicker(
                                isBoxTab ? host.REQ_BATCH_BOX_ZIP : host.REQ_BATCH_LEGADO_ZIP,
                                isBoxTab ? "选择 LegadoBox Kindle 版安装包 (.zip)" : "选择开源阅读安装包 (.zip)"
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
                host.bgExecutor.submit(new Runnable() {
                    @Override
                    public void run() {
                        SelfUpdateCheckResult found = null;
                        for (int i = 0; i < n; i++) {
                            if (!boxBound[i]) continue;
                            DiscoveredDevice d = onlineList.get(i);
                            BoundDevice b = host.store.findById(d.deviceId);
                            String tok = b != null ? b.clientToken : "";
                            SelfUpdateCheckResult res = KindleBoxApi.checkBoxSelfUpdate(d.ip, d.port, tok);
                            if (res.ok) {
                                found = res;
                                break;
                            }
                            if (found == null) found = res;
                        }
                        final SelfUpdateCheckResult finalRes = found;
                        host.runOnUiThread(new Runnable() {
                            @Override
                            public void run() {
                                if (!host.modalOpen || host.updateSheetSessionSeq != sessionId) return;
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
                host.bgExecutor.submit(new Runnable() {
                    @Override
                    public void run() {
                        SelfUpdateCheckResult found = null;
                        for (int i = 0; i < n; i++) {
                            if (!boxBound[i]) continue;
                            DiscoveredDevice d = onlineList.get(i);
                            BoundDevice b = host.store.findById(d.deviceId);
                            String tok = b != null ? b.clientToken : "";
                            SelfUpdateCheckResult res = KindleBoxApi.checkLegadoRemoteUpdate(d.ip, d.port, tok, force);
                            if (res.ok) {
                                found = res;
                                break;
                            }
                            if (found == null) found = res;
                        }
                        final SelfUpdateCheckResult finalRes = found;
                        host.runOnUiThread(new Runnable() {
                            @Override
                            public void run() {
                                if (!host.modalOpen || host.updateSheetSessionSeq != sessionId) return;
                                legChecking[0] = false;
                                latestLegCheck[0] = finalRes;
                                if (finalRes != null && finalRes.ok && !finalRes.latestVersion.isEmpty()) {
                                    boolean anyUp = false;
                                    for (int i = 0; i < n; i++) {
                                        DiscoveredDevice d = onlineList.get(i);
                                        String curLeg = d.legadoVersion != null ? d.legadoVersion.trim() : "";
                                        boolean up = boxBound[i]
                                                && (!d.legadoRunning || host.autoStopRunningLegado)
                                                && (curLeg.isEmpty() || DeviceModels.compareSemver(curLeg, finalRes.latestVersion) < 0);
                                        if (up) anyUp = true;
                                    }
                                    if (anyUp) {
                                        for (int i = 0; i < n; i++) {
                                            DiscoveredDevice d = onlineList.get(i);
                                            String curLeg = d.legadoVersion != null ? d.legadoVersion.trim() : "";
                                            legChecked[i] = boxBound[i]
                                                    && (!d.legadoRunning || host.autoStopRunningLegado)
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
                if (host.appApkDownloadInFlight.get() || batchRunning[0]) {
                    host.toastWarn("更新进行中，请稍候");
                    return;
                }
                triggerAppReleaseCheck.run();
                triggerReleaseCheck.run();
                legForceNext[0] = true;
                triggerLegadoReleaseCheck.run();
            }
        });

        refreshDialogState.run();
        host.showModernModalSheet(null, null, sheetRoot, null, false, null, null, null, null, true);
        triggerAppReleaseCheck.run();
        triggerReleaseCheck.run();
        legForceNext[0] = true;
        triggerLegadoReleaseCheck.run();
    }

    View makeUpdateChecklistRow(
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
        LinearLayout row = new LinearLayout(host);
        row.setOrientation(LinearLayout.HORIZONTAL);
        row.setGravity(Gravity.CENTER_VERTICAL);
        row.setPadding(host.dp(10), host.dp(8), host.dp(10), host.dp(8));
        row.setBackground(host.makeRoundedBg(rowBg, borderCol, host.dp(11)));
        row.setAlpha(enabled ? 1f : 0.62f);
        row.setOnClickListener(onClick);
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        lp.bottomMargin = host.dp(6);
        row.setLayoutParams(lp);

        if (showCheckbox) {
            TextView cb = new TextView(host);
            cb.setGravity(Gravity.CENTER);
            cb.setText(checked ? "✓" : "");
            cb.setTextColor(priFg);
            cb.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11);
            cb.setTypeface(Typeface.DEFAULT_BOLD);
            GradientDrawable cbBg = new GradientDrawable();
            cbBg.setCornerRadius(host.dp(5));
            cbBg.setColor(checked ? priBg : Color.TRANSPARENT);
            cbBg.setStroke(host.dp(1), checked ? priBg : (0x44888888));
            cb.setBackground(cbBg);
            LinearLayout.LayoutParams cbLp = new LinearLayout.LayoutParams(host.dp(18), host.dp(18));
            cbLp.setMarginEnd(host.dp(9));
            row.addView(cb, cbLp);
        }

        LinearLayout infoCol = new LinearLayout(host);
        infoCol.setOrientation(LinearLayout.VERTICAL);

        TextView nameTv = new TextView(host);
        nameTv.setText(name);
        nameTv.setTextColor(inkColor);
        nameTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
        nameTv.setTypeface(Typeface.DEFAULT_BOLD);
        nameTv.setSingleLine(true);
        nameTv.setEllipsize(TextUtils.TruncateAt.END);
        infoCol.addView(nameTv);

        if (verText != null && !verText.isEmpty()) {
            TextView verTv = new TextView(host);
            verTv.setText(verText);
            verTv.setTextColor(mutedColor);
            verTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11.5f);
            verTv.setPadding(0, host.dp(3), host.dp(6), 0);
            infoCol.addView(verTv);
        }

        if (subErrorText != null && !subErrorText.isEmpty()) {
            TextView errTv = new TextView(host);
            errTv.setText(subErrorText);
            errTv.setTextColor(errColor);
            errTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11f);
            errTv.setPadding(0, host.dp(2), host.dp(6), 0);
            infoCol.addView(errTv);
        }

        row.addView(infoCol, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        TextView badge = new TextView(host);
        badge.setText(badgeText);
        badge.setTextColor(badgeColor);
        badge.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11);
        badge.setTypeface(Typeface.DEFAULT_BOLD);
        badge.setPadding(host.dp(8), host.dp(3), host.dp(8), host.dp(3));
        GradientDrawable bBg = new GradientDrawable();
        bBg.setColor(badgeBgColor);
        bBg.setCornerRadius(host.dp(99));
        badge.setBackground(bBg);
        row.addView(badge);
        return row;
    }

    void confirmBatchLocalZip(final Uri fileUri, final boolean isBox) {
        List<DiscoveredDevice> chosen = host.pendingLocalUpdateTargets;
        host.pendingLocalUpdateTargets = null;
        if (chosen == null || chosen.isEmpty()) {
            chosen = new ArrayList<>();
            for (DiscoveredDevice d : collectOrderedOnlineDevices()) {
                BoundDevice b = host.store.findById(d.deviceId);
                boolean boundOk = !d.requirePin || (b != null && !b.clientToken.isEmpty());
                if (!boundOk) continue;
                if (!isBox && d.legadoRunning && !host.autoStopRunningLegado) continue;
                chosen.add(d);
            }
        }
        if (chosen.isEmpty()) {
            host.toastWarn("暂无可执行更新的在线设备");
            return;
        }
        final List<DiscoveredDevice> targets = chosen;
        SharedFileItem meta = host.resolveSharedFile(fileUri, "application/zip");
        final boolean dark = host.activeBarDark;
        int inkCol = dark ? Color.parseColor("#F3F4F6") : Color.parseColor("#111827");
        int mutedCol = dark ? Color.parseColor("#9CA3AF") : Color.parseColor("#6B7280");
        int infoCol = dark ? Color.parseColor("#60A5FA") : Color.parseColor("#2563EB");
        int boxBg = dark ? Color.parseColor("#1F232B") : Color.parseColor("#F5F6F8");

        LinearLayout infoBox = new LinearLayout(host);
        infoBox.setOrientation(LinearLayout.VERTICAL);
        infoBox.setPadding(host.dp(12), host.dp(11), host.dp(12), host.dp(11));
        infoBox.setBackground(host.makeRoundedBg(boxBg, dark ? 0x1EFFFFFF : 0x120F172A, host.dp(12)));

        TextView pkgTv = new TextView(host);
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
        TextView devTv = new TextView(host);
        devTv.setText("目标设备：" + names);
        devTv.setTextColor(mutedCol);
        devTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12);
        devTv.setPadding(0, host.dp(4), 0, 0);
        infoBox.addView(devTv);

        if (!isBox && host.autoStopRunningLegado && hasRunningTarget) {
            TextView noteTv = new TextView(host);
            noteTv.setText("• 推送前将自动停止运行中的开源阅读");
            noteTv.setTextColor(infoCol);
            noteTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11.5f);
            noteTv.setPadding(0, host.dp(5), 0, 0);
            infoBox.addView(noteTv);
        }

        host.showModernModalSheet(
                isBox ? "确认更新 LegadoBox Kindle 版" : "确认更新开源阅读",
                "共选中 " + targets.size() + " 台设备",
                infoBox,
                "立即推送",
                false,
                new View.OnClickListener() {
                    @Override
                    public void onClick(View v) {
                        host.dismissModernModalSheet(new Runnable() {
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
                        host.dismissModernModalSheet(null);
                    }
                },
                null,
                true
        );
    }

    static final class BatchRowUi {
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

    void launchBatchZipPicker(int reqCode, String chooserTitle) {
        Intent intent = new Intent(Intent.ACTION_GET_CONTENT);
        intent.addCategory(Intent.CATEGORY_OPENABLE);
        intent.setType("*/*");
        intent.putExtra(Intent.EXTRA_MIME_TYPES, new String[]{"application/zip", "application/x-zip-compressed", "application/octet-stream"});
        try {
            host.awaitingInternalActivityResult = true;
            host.startActivityForResult(Intent.createChooser(intent, chooserTitle), reqCode);
        } catch (Exception e) {
            host.awaitingInternalActivityResult = false;
            host.toastErr("无法打开文件选择器");
        }
    }

    List<DiscoveredDevice> collectOrderedOnlineDevices() {
        List<BoundDevice> saved = host.store.list();
        Map<String, DiscoveredDevice> snapshot;
        synchronized (host.onlineMap) {
            snapshot = new LinkedHashMap<>(host.onlineMap);
        }
        List<DiscoveredDevice> out = new ArrayList<>();
        for (BoundDevice b : saved) {
            DiscoveredDevice on = snapshot.remove(b.deviceId);
            if (on != null) out.add(on);
        }
        out.addAll(snapshot.values());
        return out;
    }

    void executeInlineOnlineBoxBatch(
            final int sessionId,
            final List<DiscoveredDevice> targets,
            final SelfUpdateCheckResult preChecked,
            final boolean[] batchRunning,
            final Map<String, MainActivity.InlineUpdateRowState> inlineStates,
            final List<DiscoveredDevice> failedTargetsOut,
            final Runnable refreshUi
    ) {
        batchRunning[0] = true;
        host.modalCancelable = false;
        failedTargetsOut.clear();
        for (DiscoveredDevice d : targets) {
            MainActivity.InlineUpdateRowState st = new MainActivity.InlineUpdateRowState();
            st.badgeText = "等待";
            st.inProgress = true;
            inlineStates.put(d.deviceId, st);
        }
        refreshUi.run();

        host.bgExecutor.submit(new Runnable() {
            @Override
            public void run() {
                int updated = 0;
                int latestCnt = 0;
                int skipped = 0;
                final List<DiscoveredDevice> failed = new ArrayList<>();

                SelfUpdateCheckResult check = preChecked;
                if (check == null || check.downloadUrl.isEmpty()) {
                    for (DiscoveredDevice dev : targets) {
                        BoundDevice b = host.store.findById(dev.deviceId);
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
                    host.runOnUiThread(new Runnable() {
                        @Override
                        public void run() {
                            for (DiscoveredDevice d : targets) {
                                MainActivity.InlineUpdateRowState st = new MainActivity.InlineUpdateRowState();
                                st.badgeText = "失败";
                                st.detailText = err;
                                st.failed = true;
                                inlineStates.put(d.deviceId, st);
                                failedTargetsOut.add(d);
                            }
                            batchRunning[0] = false;
                            host.modalCancelable = true;
                            if (host.modalOpen && host.updateSheetSessionSeq == sessionId) {
                                refreshUi.run();
                            }
                            host.toastWarn("检查失败：" + err);
                        }
                    });
                    return;
                }

                final String dlUrl = check.downloadUrl;
                final String sha = check.expectedSha256;
                final String targetVer = check.latestVersion;

                for (int i = 0; i < targets.size(); i++) {
                    final DiscoveredDevice dev = targets.get(i);
                    BoundDevice b = host.store.findById(dev.deviceId);
                    String tok = b != null ? b.clientToken : "";

                    if (dev.requirePin && tok.isEmpty()) {
                        skipped++;
                        host.runOnUiThread(new Runnable() {
                            @Override
                            public void run() {
                                MainActivity.InlineUpdateRowState st = new MainActivity.InlineUpdateRowState();
                                st.badgeText = "未绑定";
                                inlineStates.put(dev.deviceId, st);
                                if (host.modalOpen && host.updateSheetSessionSeq == sessionId) refreshUi.run();
                            }
                        });
                        continue;
                    }
                    if (!targetVer.isEmpty() && DeviceModels.compareSemver(dev.version, targetVer) >= 0) {
                        latestCnt++;
                        host.runOnUiThread(new Runnable() {
                            @Override
                            public void run() {
                                MainActivity.InlineUpdateRowState st = new MainActivity.InlineUpdateRowState();
                                st.badgeText = "已是最新";
                                st.done = true;
                                inlineStates.put(dev.deviceId, st);
                                if (host.modalOpen && host.updateSheetSessionSeq == sessionId) refreshUi.run();
                            }
                        });
                        continue;
                    }

                    host.runOnUiThread(new Runnable() {
                        @Override
                        public void run() {
                            MainActivity.InlineUpdateRowState st = new MainActivity.InlineUpdateRowState();
                            st.badgeText = "下载中…";
                            st.inProgress = true;
                            inlineStates.put(dev.deviceId, st);
                            if (host.modalOpen && host.updateSheetSessionSeq == sessionId) refreshUi.run();
                        }
                    });

                    ActionResult res = KindleBoxApi.triggerBoxRemoteUpdate(dev.ip, dev.port, tok, dlUrl, sha);
                    if (!res.ok) {
                        failed.add(dev);
                        final String err = res.error.isEmpty() ? "更新失败" : res.error;
                        host.runOnUiThread(new Runnable() {
                            @Override
                            public void run() {
                                MainActivity.InlineUpdateRowState st = new MainActivity.InlineUpdateRowState();
                                st.badgeText = "失败";
                                st.detailText = err;
                                st.failed = true;
                                inlineStates.put(dev.deviceId, st);
                                if (host.modalOpen && host.updateSheetSessionSeq == sessionId) refreshUi.run();
                            }
                        });
                        continue;
                    }

                    host.runOnUiThread(new Runnable() {
                        @Override
                        public void run() {
                            MainActivity.InlineUpdateRowState st = new MainActivity.InlineUpdateRowState();
                            st.badgeText = "重启中…";
                            st.inProgress = true;
                            inlineStates.put(dev.deviceId, st);
                            if (host.modalOpen && host.updateSheetSessionSeq == sessionId) refreshUi.run();
                        }
                    });

                    DiscoveredDevice refreshed = waitBoxRestart(dev, targetVer);
                    if (refreshed != null) {
                        synchronized (host.onlineMap) {
                            host.onlineMap.put(refreshed.deviceId, refreshed);
                        }
                        if (host.store.findById(refreshed.deviceId) != null) {
                            host.store.upsertDiscovered(refreshed, false);
                        }
                        dev.version = refreshed.version;
                    } else if (!targetVer.isEmpty()) {
                        dev.version = targetVer;
                        if (host.store.findById(dev.deviceId) != null) {
                            host.store.upsertDiscovered(dev, false);
                        }
                    }
                    updated++;
                    host.runOnUiThread(new Runnable() {
                        @Override
                        public void run() {
                            MainActivity.InlineUpdateRowState st = new MainActivity.InlineUpdateRowState();
                            st.badgeText = "已更新";
                            st.done = true;
                            inlineStates.put(dev.deviceId, st);
                            if (host.modalOpen && host.updateSheetSessionSeq == sessionId) refreshUi.run();
                        }
                    });
                }

                final int fUpdated = updated;
                final int fLatest = latestCnt;
                final int fSkipped = skipped;
                final String summary = buildBatchSummary("Box 更新完成", updated, latestCnt, skipped, failed.size());
                host.runOnUiThread(new Runnable() {
                    @Override
                    public void run() {
                        failedTargetsOut.clear();
                        failedTargetsOut.addAll(failed);
                        batchRunning[0] = false;
                        host.modalCancelable = true;
                        if (host.modalOpen && host.updateSheetSessionSeq == sessionId) {
                            refreshUi.run();
                        }
                        host.renderHubList();
                        if (!failed.isEmpty()) {
                            host.toastWarn(summary);
                        } else if (fUpdated + fLatest > 0) {
                            host.toastOk(summary);
                        } else if (fSkipped > 0) {
                            host.toast(summary);
                        }
                    }
                });
            }
        });
    }

    void executeInlineOnlineLegadoBatch(
            final int sessionId,
            final List<DiscoveredDevice> targets,
            final SelfUpdateCheckResult preChecked,
            final boolean[] batchRunning,
            final Map<String, MainActivity.InlineUpdateRowState> inlineStates,
            final List<DiscoveredDevice> failedTargetsOut,
            final Runnable refreshUi
    ) {
        batchRunning[0] = true;
        host.modalCancelable = false;
        failedTargetsOut.clear();
        for (DiscoveredDevice d : targets) {
            MainActivity.InlineUpdateRowState st = new MainActivity.InlineUpdateRowState();
            st.badgeText = "等待";
            st.inProgress = true;
            inlineStates.put(d.deviceId, st);
        }
        refreshUi.run();

        host.bgExecutor.submit(new Runnable() {
            @Override
            public void run() {
                int updated = 0;
                int latestCnt = 0;
                int skipped = 0;
                final List<DiscoveredDevice> failed = new ArrayList<>();

                SelfUpdateCheckResult check = preChecked;
                if (check == null || check.downloadUrl.isEmpty()) {
                    for (DiscoveredDevice dev : targets) {
                        BoundDevice b = host.store.findById(dev.deviceId);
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
                    host.runOnUiThread(new Runnable() {
                        @Override
                        public void run() {
                            for (DiscoveredDevice d : targets) {
                                MainActivity.InlineUpdateRowState st = new MainActivity.InlineUpdateRowState();
                                st.badgeText = "失败";
                                st.detailText = err;
                                st.failed = true;
                                inlineStates.put(d.deviceId, st);
                                failedTargetsOut.add(d);
                            }
                            batchRunning[0] = false;
                            host.modalCancelable = true;
                            if (host.modalOpen && host.updateSheetSessionSeq == sessionId) {
                                refreshUi.run();
                            }
                            host.toastWarn("检查失败：" + err);
                        }
                    });
                    return;
                }

                final String dlUrl = check.downloadUrl;
                final String sha = check.expectedSha256;
                final String targetVer = check.latestVersion;

                for (int i = 0; i < targets.size(); i++) {
                    final DiscoveredDevice dev = targets.get(i);
                    BoundDevice b = host.store.findById(dev.deviceId);
                    String tok = b != null ? b.clientToken : "";

                    if (dev.requirePin && tok.isEmpty()) {
                        skipped++;
                        host.runOnUiThread(new Runnable() {
                            @Override
                            public void run() {
                                MainActivity.InlineUpdateRowState st = new MainActivity.InlineUpdateRowState();
                                st.badgeText = "未绑定";
                                inlineStates.put(dev.deviceId, st);
                                if (host.modalOpen && host.updateSheetSessionSeq == sessionId) refreshUi.run();
                            }
                        });
                        continue;
                    }
                    final String curLeg = dev.legadoVersion != null ? dev.legadoVersion.trim() : "";
                    final boolean wasUninstalled = curLeg.isEmpty();
                    if (!targetVer.isEmpty() && !wasUninstalled && DeviceModels.compareSemver(curLeg, targetVer) >= 0) {
                        latestCnt++;
                        host.runOnUiThread(new Runnable() {
                            @Override
                            public void run() {
                                MainActivity.InlineUpdateRowState st = new MainActivity.InlineUpdateRowState();
                                st.badgeText = "已是最新";
                                st.done = true;
                                inlineStates.put(dev.deviceId, st);
                                if (host.modalOpen && host.updateSheetSessionSeq == sessionId) refreshUi.run();
                            }
                        });
                        continue;
                    }

                    if (dev.legadoRunning) {
                        if (!host.autoStopRunningLegado) {
                            skipped++;
                            host.runOnUiThread(new Runnable() {
                                @Override
                                public void run() {
                                    MainActivity.InlineUpdateRowState st = new MainActivity.InlineUpdateRowState();
                                    st.badgeText = "阅读中跳过";
                                    inlineStates.put(dev.deviceId, st);
                                    if (host.modalOpen && host.updateSheetSessionSeq == sessionId) refreshUi.run();
                                }
                            });
                            continue;
                        }
                        host.runOnUiThread(new Runnable() {
                            @Override
                            public void run() {
                                MainActivity.InlineUpdateRowState st = new MainActivity.InlineUpdateRowState();
                                st.badgeText = "停止阅读…";
                                st.inProgress = true;
                                inlineStates.put(dev.deviceId, st);
                                if (host.modalOpen && host.updateSheetSessionSeq == sessionId) refreshUi.run();
                            }
                        });
                        ActionResult stopRes = KindleBoxApi.stopLegado(dev.ip, dev.port, tok);
                        if (!stopRes.ok) {
                            failed.add(dev);
                            final String stopErr = stopRes.error.isEmpty() ? "退出开源阅读失败" : stopRes.error;
                            host.runOnUiThread(new Runnable() {
                                @Override
                                public void run() {
                                    MainActivity.InlineUpdateRowState st = new MainActivity.InlineUpdateRowState();
                                    st.badgeText = "失败";
                                    st.detailText = stopErr;
                                    st.failed = true;
                                    inlineStates.put(dev.deviceId, st);
                                    if (host.modalOpen && host.updateSheetSessionSeq == sessionId) refreshUi.run();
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

                    host.runOnUiThread(new Runnable() {
                        @Override
                        public void run() {
                            MainActivity.InlineUpdateRowState st = new MainActivity.InlineUpdateRowState();
                            st.badgeText = wasUninstalled ? "下载安装中…" : "下载更新中…";
                            st.inProgress = true;
                            inlineStates.put(dev.deviceId, st);
                            if (host.modalOpen && host.updateSheetSessionSeq == sessionId) refreshUi.run();
                        }
                    });

                    ActionResult res = KindleBoxApi.triggerLegadoRemoteUpdate(dev.ip, dev.port, tok, dlUrl, sha);
                    if (!res.ok) {
                        failed.add(dev);
                        final String err = res.error.isEmpty() ? (wasUninstalled ? "在线安装失败" : "在线更新失败") : res.error;
                        host.runOnUiThread(new Runnable() {
                            @Override
                            public void run() {
                                MainActivity.InlineUpdateRowState st = new MainActivity.InlineUpdateRowState();
                                st.badgeText = "失败";
                                st.detailText = err;
                                st.failed = true;
                                inlineStates.put(dev.deviceId, st);
                                if (host.modalOpen && host.updateSheetSessionSeq == sessionId) refreshUi.run();
                            }
                        });
                        continue;
                    }

                    if (!targetVer.isEmpty()) {
                        dev.legadoVersion = targetVer;
                        synchronized (host.onlineMap) {
                            DiscoveredDevice cachedDev = host.onlineMap.get(dev.deviceId);
                            if (cachedDev != null) cachedDev.legadoVersion = targetVer;
                        }
                        if (host.store.findById(dev.deviceId) != null) {
                            host.store.upsertDiscovered(dev, false);
                        }
                    }
                    updated++;
                    host.runOnUiThread(new Runnable() {
                        @Override
                        public void run() {
                            MainActivity.InlineUpdateRowState st = new MainActivity.InlineUpdateRowState();
                            st.badgeText = wasUninstalled ? "已安装" : "已更新";
                            st.done = true;
                            inlineStates.put(dev.deviceId, st);
                            if (host.modalOpen && host.updateSheetSessionSeq == sessionId) refreshUi.run();
                        }
                    });
                }

                final int fUpdated = updated;
                final int fLatest = latestCnt;
                final int fSkipped = skipped;
                final String summary = buildBatchSummary("开源阅读更新完成", updated, latestCnt, skipped, failed.size());
                host.runOnUiThread(new Runnable() {
                    @Override
                    public void run() {
                        failedTargetsOut.clear();
                        failedTargetsOut.addAll(failed);
                        batchRunning[0] = false;
                        host.modalCancelable = true;
                        if (host.modalOpen && host.updateSheetSessionSeq == sessionId) {
                            refreshUi.run();
                        }
                        host.renderHubList();
                        if (!failed.isEmpty()) {
                            host.toastWarn(summary);
                        } else if (fUpdated + fLatest > 0) {
                            host.toastOk(summary);
                        } else if (fSkipped > 0) {
                            host.toast(summary);
                        }
                    }
                });
            }
        });
    }

    void runBatchLocalUpdate(final Uri fileUri, final boolean isBox, final List<DiscoveredDevice> targets) {
        if (targets == null || targets.isEmpty()) {
            host.toastWarn("暂无可执行更新的在线 Kindle");
            return;
        }
        SharedFileItem meta = host.resolveSharedFile(fileUri, "application/zip");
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

        host.bgExecutor.submit(new Runnable() {
            @Override
            public void run() {
                try {
                    cleanupBatchTempZip();
                    File tmpZip = new File(host.getCacheDir(), "batch_update_" + System.currentTimeMillis() + ".zip");
                    try (InputStream in = host.getContentResolver().openInputStream(fileUri);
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
                    host.activeBatchTempZip = tmpZip;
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

    void executeLocalZipBatch(
            final File tmpZip,
            final String fileName,
            final boolean isBox,
            final List<DiscoveredDevice> targets,
            final List<BatchRowUi> rowUis,
            final TextView doneBtn,
            final TextView retryBtn
    ) {
        host.bgExecutor.submit(new Runnable() {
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
                    BoundDevice b = host.store.findById(dev.deviceId);
                    String tok = b != null ? b.clientToken : "";

                    if (dev.requirePin && tok.isEmpty()) {
                        setBatchRowProgress(rowUi, 100, "跳过", "已跳过（未绑定）", false, false);
                        skipped++;
                        continue;
                    }
                    if (!isBox && dev.legadoRunning) {
                        if (host.autoStopRunningLegado) {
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
                            synchronized (host.onlineMap) {
                                host.onlineMap.put(refreshed.deviceId, refreshed);
                            }
                            if (host.store.findById(refreshed.deviceId) != null) {
                                host.store.upsertDiscovered(refreshed, false);
                            }
                            String verTag = DeviceModels.formatVersionTag(refreshed.version);
                            setBatchRowProgress(rowUi, 100, "完成", "✓ 已更新" + (verTag.isEmpty() ? "" : ("至 " + verTag)), false, true);
                        } else {
                            setBatchRowProgress(rowUi, 100, "完成", "✓ 已上传并重启", false, true);
                        }
                    } else {
                        if (!res.newVersion.isEmpty()) {
                            dev.legadoVersion = res.newVersion;
                            if (host.store.findById(dev.deviceId) != null) host.store.upsertDiscovered(dev, false);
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

    DiscoveredDevice waitBoxRestart(DiscoveredDevice dev, String expectedVersion) {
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

    View[] openBatchProgressDialog(
            String title,
            String subtitle,
            List<DiscoveredDevice> targets,
            List<BatchRowUi> outRowUis
    ) {
        final boolean dark = host.activeBarDark;
        final int inkColor = dark ? Color.parseColor("#F3F4F6") : Color.parseColor("#111827");
        final int mutedColor = dark ? Color.parseColor("#9CA3AF") : Color.parseColor("#6B7280");
        final int rowBg = dark ? Color.parseColor("#1F232B") : Color.parseColor("#F5F6F8");
        final int trackCol = dark ? 0x22FFFFFF : 0x160F172A;
        final int fillCol = dark ? Color.parseColor("#60A5FA") : Color.parseColor("#2563EB");

        ScrollView sc = new ScrollView(host);
        sc.setOverScrollMode(View.OVER_SCROLL_IF_CONTENT_SCROLLS);
        LinearLayout list = new LinearLayout(host);
        list.setOrientation(LinearLayout.VERTICAL);

        for (int i = 0; i < targets.size(); i++) {
            DiscoveredDevice dev = targets.get(i);
            LinearLayout row = new LinearLayout(host);
            row.setOrientation(LinearLayout.VERTICAL);
            row.setPadding(host.dp(12), host.dp(10), host.dp(12), host.dp(10));
            GradientDrawable bg = new GradientDrawable();
            bg.setColor(rowBg);
            bg.setCornerRadius(host.dp(12));
            row.setBackground(bg);
            LinearLayout.LayoutParams rLp = new LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
            if (i < targets.size() - 1) rLp.bottomMargin = host.dp(8);
            row.setLayoutParams(rLp);

            LinearLayout top = new LinearLayout(host);
            top.setOrientation(LinearLayout.HORIZONTAL);
            top.setGravity(Gravity.CENTER_VERTICAL);

            TextView nameTv = new TextView(host);
            nameTv.setText(dev.displayName());
            nameTv.setTextColor(inkColor);
            nameTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13);
            nameTv.setTypeface(Typeface.DEFAULT_BOLD);
            nameTv.setSingleLine(true);
            nameTv.setEllipsize(TextUtils.TruncateAt.END);
            top.addView(nameTv, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

            TextView pctTv = new TextView(host);
            pctTv.setText("等待");
            pctTv.setTextColor(mutedColor);
            pctTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11.5f);
            pctTv.setTypeface(Typeface.MONOSPACE);
            top.addView(pctTv);
            row.addView(top);

            FrameLayout track = new FrameLayout(host);
            GradientDrawable trBg = new GradientDrawable();
            trBg.setColor(trackCol);
            trBg.setCornerRadius(host.dp(99));
            track.setBackground(trBg);
            LinearLayout.LayoutParams trLp = new LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT, host.dp(4));
            trLp.topMargin = host.dp(7);
            trLp.bottomMargin = host.dp(6);
            row.addView(track, trLp);

            View fill = new View(host);
            GradientDrawable flBg = new GradientDrawable();
            flBg.setColor(fillCol);
            flBg.setCornerRadius(host.dp(99));
            fill.setBackground(flBg);
            track.addView(fill, new FrameLayout.LayoutParams(0, ViewGroup.LayoutParams.MATCH_PARENT));

            TextView stTv = new TextView(host);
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
            scLp.height = host.dp(260);
        }
        sc.setLayoutParams(scLp);

        host.showModernModalSheet(
                title,
                subtitle,
                sc,
                "更新中…",
                false,
                new View.OnClickListener() {
                    @Override
                    public void onClick(View v) {
                        if (host.modalCancelable) {
                            cleanupBatchTempZip();
                            host.dismissModernModalSheet(null);
                        }
                    }
                },
                "重试失败项",
                null,
                null,
                false
        );

        TextView priBtn = host.modalSheet != null && host.modalSheet.getTag() instanceof TextView
                ? (TextView) host.modalSheet.getTag()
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

    TextView findSecondaryDialogButton() {
        if (host.modalSheet == null || host.modalSheet.getChildCount() == 0) return null;
        View last = host.modalSheet.getChildAt(host.modalSheet.getChildCount() - 1);
        if (last instanceof LinearLayout) {
            LinearLayout row = (LinearLayout) last;
            if (row.getChildCount() >= 2 && row.getChildAt(0) instanceof TextView) {
                return (TextView) row.getChildAt(0);
            }
        }
        return null;
    }

    void setBatchRowProgress(
            final BatchRowUi ui,
            final int pct,
            final String pctText,
            final String stageText,
            final boolean isError,
            final boolean isOk
    ) {
        if (ui == null) return;
        host.runOnUiThread(new Runnable() {
            @Override
            public void run() {
                ui.pctTv.setText(pctText);
                ui.stageTv.setText(stageText);
                int statusCol;
                int barCol;
                if (isError) {
                    statusCol = host.activeBarDark ? Color.parseColor("#F87171") : Color.parseColor("#DC2626");
                    barCol = statusCol;
                } else if (isOk) {
                    statusCol = host.activeBarDark ? Color.parseColor("#22C55E") : Color.parseColor("#16A34A");
                    barCol = statusCol;
                } else {
                    statusCol = host.activeBarDark ? Color.parseColor("#9CA3AF") : Color.parseColor("#6B7280");
                    barCol = host.activeBarDark ? Color.parseColor("#60A5FA") : Color.parseColor("#2563EB");
                }
                ui.stageTv.setTextColor(statusCol);
                ui.pctTv.setTextColor(isError || isOk ? statusCol : (host.activeBarDark ? Color.parseColor("#9CA3AF") : Color.parseColor("#6B7280")));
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

    void finishBatchProgressDialog(
            final TextView doneBtn,
            final TextView retryBtn,
            final int okCount,
            final int skippedCount,
            final int failedCount,
            final String summaryMsg,
            final Runnable retryAction
    ) {
        host.runOnUiThread(new Runnable() {
            @Override
            public void run() {
                host.modalCancelable = true;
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
                                host.modalCancelable = false;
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
                host.renderHubList();
                if (failedCount > 0) {
                    host.toastWarn(summaryMsg);
                } else if (okCount > 0) {
                    host.toastOk(summaryMsg);
                } else {
                    host.toast(summaryMsg);
                }
            }
        });
    }

    static String buildBatchSummary(String prefix, int updated, int latest, int skipped, int failed) {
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
}
