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

final class MainHubListController {
    final MainActivity host;

    MainHubListController(MainActivity host) {
        this.host = host;
    }

    void renderHubList() {
        renderHubList(MainActivity.WallpaperLoad.REFRESH);
    }

    void renderHubList(MainActivity.WallpaperLoad wallpaperLoad) {
        // Discovery and wallpaper callbacks can outlive this Activity.
        if (host.hubDisposed || host.isFinishing()) return;
        host.activeSilhouetteViews.clear();
        host.hubCardSlots.clear();
        host.renderedHubEntries.clear();
        host.hubListContainer.removeAllViews();
        List<BoundDevice> saved = host.store.list();
        Map<String, DiscoveredDevice> snapshot;
        synchronized (host.onlineMap) {
            snapshot = new LinkedHashMap<>(host.onlineMap);
        }

        final int onlineCount = snapshot.size();
        // Unified device list: saved devices first (online or offline), then newly discovered online devices
        List<MainActivity.HubDeviceEntry> orderedEntries = new ArrayList<>();
        List<String> orderedIds = new ArrayList<>();
        for (BoundDevice b : saved) {
            DiscoveredDevice on = snapshot.remove(b.deviceId);
            orderedEntries.add(new MainActivity.HubDeviceEntry(b.deviceId, on, b));
            orderedIds.add(b.deviceId);
        }
        for (DiscoveredDevice on : snapshot.values()) {
            orderedEntries.add(new MainActivity.HubDeviceEntry(on.deviceId, on, null));
            orderedIds.add(on.deviceId);
        }

        host.updateHubHeaderState(onlineCount, orderedEntries.size() - onlineCount);
        final String defaultId = host.store.getDefaultDeviceId();
        final int savedCount = saved.size();
        final String effectiveExpandedId = DeviceModels.resolveExpandedHubDeviceId(
                orderedIds, host.expandedHubDeviceId, defaultId);
        if (!host.expandedHubDeviceId.isEmpty() && !host.expandedHubDeviceId.equals(effectiveExpandedId)) {
            host.expandedHubDeviceId = "";
        }
        host.renderedExpandedDeviceId = effectiveExpandedId;

        host.pairDock.setVisibility(savedCount == 0 ? View.VISIBLE : View.GONE);
        int installLinkVis = orderedEntries.isEmpty() ? View.GONE : View.VISIBLE;
        if (host.hubInstallSep != null) host.hubInstallSep.setVisibility(installLinkVis);
        if (host.hubInstallLink != null) host.hubInstallLink.setVisibility(installLinkVis);

        if (!orderedEntries.isEmpty() && host.shelfLayoutMode) {
            renderBookshelfGrid(orderedEntries, defaultId, savedCount, wallpaperLoad);
            if (savedCount > 0) host.addPairAction();
            return;
        }

        int staggerIdx = 0;
        for (int i = 0; i < orderedEntries.size(); i++) {
            final MainActivity.HubDeviceEntry entry = orderedEntries.get(i);
            final boolean isExpanded = entry.deviceId.equals(effectiveExpandedId);

            FrameLayout slot = new FrameLayout(host);
            slot.setClipChildren(true);
            slot.setClipToPadding(true);
            slot.setClipToOutline(true);
            slot.setLayoutParams(new LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));
            populateHubCardSlot(slot, entry, isExpanded, wallpaperLoad);
            host.hubCardSlots.put(entry.deviceId, slot);
            host.renderedHubEntries.put(entry.deviceId, entry);

            applyHubStaggerIfNew(slot, entry.deviceId, staggerIdx++);
            host.hubListContainer.addView(slot);
        }
        if (savedCount > 0) host.addPairAction();

        // Editorial Empty Showcase Card
        if (orderedEntries.isEmpty()) {
            LinearLayout emptyCard = new LinearLayout(host);
            emptyCard.setOrientation(LinearLayout.VERTICAL);
            emptyCard.setGravity(Gravity.CENTER_HORIZONTAL);
            emptyCard.setPadding(host.dp(24), host.dp(34), host.dp(24), host.dp(30));
            emptyCard.setBackground(host.makeRoundedBg(host.cCard, host.cBorder, host.dp(24)));
            LinearLayout.LayoutParams eLp = new LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
            eLp.topMargin = host.dp(8);
            emptyCard.setLayoutParams(eLp);

            RadarShowcaseView radarView = new RadarShowcaseView(host);
            radarView.configure(host.scanning, host.isDarkTheme);
            LinearLayout.LayoutParams radLp = new LinearLayout.LayoutParams(host.dp(132), host.dp(132));
            radLp.bottomMargin = host.dp(18);
            emptyCard.addView(radarView, radLp);

            TextView emptyTitle = new TextView(host);
            emptyTitle.setText(host.scanning ? "正在寻找附近的 Kindle" : "连接你的第一台 Kindle");
            emptyTitle.setTextColor(host.cInk);
            emptyTitle.setTextSize(TypedValue.COMPLEX_UNIT_SP, 17);
            emptyTitle.setTypeface(Typeface.DEFAULT_BOLD);
            emptyTitle.setGravity(Gravity.CENTER);
            emptyCard.addView(emptyTitle);

            TextView emptySub = new TextView(host);
            emptySub.setText("确保 Kindle 已开启 LegadoBox 且与手机在同一 Wi-Fi 或热点下");
            emptySub.setTextColor(host.cMuted);
            emptySub.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13);
            emptySub.setGravity(Gravity.CENTER);
            emptySub.setPadding(host.dp(8), host.dp(8), host.dp(8), 0);
            emptyCard.addView(emptySub);

            host.hubListContainer.addView(emptyCard);

            LinearLayout installGuideCard = new LinearLayout(host);
            installGuideCard.setOrientation(LinearLayout.HORIZONTAL);
            installGuideCard.setGravity(Gravity.CENTER_VERTICAL);
            installGuideCard.setPadding(host.dp(16), host.dp(14), host.dp(16), host.dp(14));
            int guideBg = host.isDarkTheme ? Color.parseColor("#18211A") : Color.parseColor("#F3F8F1");
            int guideBorder = host.isDarkTheme ? Color.parseColor("#2E4431") : Color.parseColor("#CFE0C9");
            installGuideCard.setBackground(host.makeRippleRoundedBg(
                    guideBg, guideBorder, host.isDarkTheme ? 0x22FFFFFF : 0x100F172A, host.dp(20)));
            installGuideCard.setOnClickListener(new View.OnClickListener() {
                @Override
                public void onClick(View v) {
                    host.launchInstallWizard();
                }
            });

            LinearLayout gCol = new LinearLayout(host);
            gCol.setOrientation(LinearLayout.VERTICAL);
            TextView gTitle = new TextView(host);
            gTitle.setText("第一次用？还没给 Kindle 装工具箱");
            gTitle.setTextColor(host.cInk);
            gTitle.setTextSize(TypedValue.COMPLEX_UNIT_SP, 14.5f);
            gTitle.setTypeface(Typeface.DEFAULT_BOLD);
            gCol.addView(gTitle);

            TextView gSub = new TextView(host);
            gSub.setText("不用开电脑，跟着几步就能装好，装完直接免密连上");
            gSub.setTextColor(host.cMuted);
            gSub.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12f);
            gSub.setPadding(0, host.dp(3), 0, 0);
            gCol.addView(gSub);
            installGuideCard.addView(gCol, new LinearLayout.LayoutParams(
                    0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

            TextView gArrow = new TextView(host);
            gArrow.setText("去安装 ›");
            gArrow.setTextColor(host.cOk);
            gArrow.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
            gArrow.setTypeface(Typeface.DEFAULT_BOLD);
            gArrow.setPadding(host.dp(8), 0, 0, 0);
            installGuideCard.addView(gArrow);

            LinearLayout.LayoutParams gLp = new LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
            gLp.topMargin = host.dp(12);
            host.hubListContainer.addView(installGuideCard, gLp);
        }
    }

    void renderBookshelfGrid(
            final List<MainActivity.HubDeviceEntry> orderedEntries,
            final String defaultId,
            final int savedCount,
            MainActivity.WallpaperLoad wallpaperLoad
    ) {
        final int cols = 3;
        final int rippleColor = host.isDarkTheme ? 0x22FFFFFF : 0x120F172A;
        final int dangerColor = host.isDarkTheme ? Color.parseColor("#F87171") : Color.parseColor("#DC2626");
        final int infoColor = host.isDarkTheme ? Color.parseColor("#60A5FA") : Color.parseColor("#2563EB");

        LinearLayout gridCard = new LinearLayout(host);
        gridCard.setOrientation(LinearLayout.VERTICAL);
        gridCard.setPadding(host.dp(14), host.dp(18), host.dp(14), host.dp(16));
        gridCard.setElevation(host.isDarkTheme ? host.dp(1) : host.dp(2));
        gridCard.setBackground(host.makeRoundedBg(host.cCard, host.isDarkTheme ? host.cBorder : Color.TRANSPARENT, host.dp(20)));
        LinearLayout.LayoutParams gcLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        gcLp.bottomMargin = host.dp(12);
        gridCard.setLayoutParams(gcLp);

        for (int start = 0; start < orderedEntries.size(); start += cols) {
            boolean isLastRow = (start + cols) >= orderedEntries.size();
            LinearLayout row = new LinearLayout(host);
            row.setOrientation(LinearLayout.HORIZONTAL);
            row.setGravity(Gravity.TOP);
            LinearLayout.LayoutParams rowLp = new LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
            if (!isLastRow) {
                rowLp.bottomMargin = host.dp(16);
            }
            row.setLayoutParams(rowLp);

            for (int c = 0; c < cols; c++) {
                int idx = start + c;
                if (idx >= orderedEntries.size()) {
                    row.addView(new View(host), new LinearLayout.LayoutParams(0, host.dp(1), 1f));
                    continue;
                }

                final MainActivity.HubDeviceEntry entry = orderedEntries.get(idx);
                final DiscoveredDevice dev = entry.onlineDev;
                final BoundDevice bound = entry.bound != null ? entry.bound : host.store.findById(entry.deviceId);
                final boolean isOnline = dev != null;
                final boolean isDef = savedCount >= 2 && !defaultId.isEmpty() && defaultId.equals(entry.deviceId);
                final String dispName = isOnline ? dev.displayName() : (bound != null ? bound.displayName() : "Kindle");
                final String family = isOnline ? dev.modelFamily : (bound != null ? bound.modelFamily : "");
                final String code = isOnline ? dev.modelCode : (bound != null ? bound.modelCode : "");
                final String model = isOnline ? dev.model : (bound != null ? bound.model : "");
                final String recentBook = isOnline ? dev.recentBookName : (bound != null ? bound.recentBookName : "");

                LinearLayout cell = new LinearLayout(host);
                cell.setOrientation(LinearLayout.VERTICAL);
                cell.setGravity(Gravity.CENTER_HORIZONTAL);
                cell.setPadding(host.dp(4), host.dp(6), host.dp(4), host.dp(6));
                cell.setBackground(host.makeRippleRoundedBg(Color.TRANSPARENT, Color.TRANSPARENT, rippleColor, host.dp(14)));

                final KindleSilhouetteView sil = new KindleSilhouetteView(host);
                Bitmap cachedWp = host.wallpaperCache != null ? host.wallpaperCache.getCachedSync(entry.deviceId) : null;
                sil.configure(family, code, model, host.resolveDeviceShellColorId(entry.deviceId),
                        host.isDarkTheme, isOnline, !recentBook.isEmpty(), cachedWp);
                registerSilhouetteView(entry.deviceId, sil);
                if (dev != null && wallpaperLoad != MainActivity.WallpaperLoad.NONE) {
                    fetchWallpaperPreviewAsync(dev, bound);
                }
                cell.addView(sil, new LinearLayout.LayoutParams(host.dp(76), host.dp(104)));

                LinearLayout labelBox = new LinearLayout(host);
                labelBox.setOrientation(LinearLayout.VERTICAL);
                labelBox.setGravity(Gravity.CENTER_HORIZONTAL);
                labelBox.setPadding(host.dp(4), host.dp(6), host.dp(4), host.dp(4));
                labelBox.setBackground(host.makeRippleRoundedBg(Color.TRANSPARENT, Color.TRANSPARENT, rippleColor, host.dp(10)));

                TextView nameTv = new TextView(host);
                nameTv.setText(dispName);
                nameTv.setTextColor(host.cInk);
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
                        : (dev.legadoRunning ? host.cWarn : (bound == null ? infoColor : host.cMuted));
                if (isOnline && dev.batteryLevel >= 0) {
                    LinearLayout capRow = new LinearLayout(host);
                    capRow.setOrientation(LinearLayout.HORIZONTAL);
                    capRow.setGravity(Gravity.CENTER);

                    TextView capTv = new TextView(host);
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
                    cLp.topMargin = host.dp(2);
                    labelBox.addView(capRow, cLp);
                } else {
                    String cap = statusStr
                            + (isOnline && bound == null ? " · 新发现" : (isDef ? " · 默认" : ""));
                    TextView capTv = new TextView(host);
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
                    cLp.topMargin = host.dp(2);
                    labelBox.addView(capTv, cLp);
                }

                LinearLayout.LayoutParams lbLp = new LinearLayout.LayoutParams(
                        ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
                lbLp.topMargin = host.dp(2);
                cell.addView(labelBox, lbLp);

                View.OnClickListener openDeviceClick = new View.OnClickListener() {
                    @Override
                    public void onClick(View v) {
                        host.userInteractedHub = true;
                        host.enterHubDevice(dev, bound, null);
                    }
                };
                View.OnClickListener inspect3DClick = new View.OnClickListener() {
                    @Override
                    public void onClick(View v) {
                        host.userInteractedHub = true;
                        openKindle3DInspect(entry.deviceId, dev, bound, sil);
                    }
                };
                View.OnLongClickListener popoverLongClick = new View.OnLongClickListener() {
                    @Override
                    public boolean onLongClick(View v) {
                        host.userInteractedHub = true;
                        host.showDevicePopoverMenu(cell, dev, bound);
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
        host.hubListContainer.addView(gridCard);
    }

    void openKindle3DInspect(
            final String devId,
            final DiscoveredDevice dev,
            final BoundDevice bound,
            final View sourceAnchor
    ) {
        if (host.rootContainer == null || devId == null || devId.isEmpty()) return;
        dismissShelfSpotlightImmediate();

        final boolean isOnline = dev != null;
        final String family = isOnline ? dev.modelFamily : (bound != null ? bound.modelFamily : "");
        final String code = isOnline ? dev.modelCode : (bound != null ? bound.modelCode : "");
        final String model = isOnline ? dev.model : (bound != null ? bound.model : "");
        final String recentBook = isOnline ? dev.recentBookName : (bound != null ? bound.recentBookName : "");

        host.spotlightDeviceId = devId;
        host.spotlightHiddenDeviceId = devId;
        host.spotlightSourceView = sourceAnchor;

        RectF anchorRect = new RectF();
        if (sourceAnchor != null && sourceAnchor.isAttachedToWindow()) {
            KindleSilhouetteView.resolveBodyAnchorInRoot(sourceAnchor, host.rootContainer, anchorRect);
        }

        final int scrimColor = host.isDarkTheme ? 0x7A000000 : 0x460F172A;
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.S) {
            Bitmap blurred = captureBlurredHubFallback();
            if (blurred != null) {
                host.spotlightBlurBmp = blurred;
                host.spotlightBlurView = new ImageView(host);
                host.spotlightBlurView.setScaleType(ImageView.ScaleType.FIT_XY);
                host.spotlightBlurView.setImageBitmap(blurred);
                host.spotlightBlurView.setAlpha(0f);
                host.rootContainer.addView(host.spotlightBlurView, new FrameLayout.LayoutParams(
                        ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));
            }
        }
        host.spotlightScrim = new View(host);
        host.spotlightScrim.setBackgroundColor(scrimColor);
        host.spotlightScrim.setAlpha(0f);
        host.rootContainer.addView(host.spotlightScrim, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));

        host.spotlightOverlay = new FrameLayout(host);
        host.spotlight3DView = new Kindle3DInspectView(host);
        Bitmap cachedWp = host.wallpaperCache != null ? host.wallpaperCache.getCachedSync(devId) : null;
        if (dev != null && (cachedWp == null || (host.wallpaperCache != null && host.wallpaperCache.isLowResCached(devId)))) {
            fetchWallpaperPreviewAsync(dev, bound);
        }
        host.spotlight3DView.configure(
                family,
                code,
                model,
                host.resolveDeviceShellColorId(devId),
                host.isDarkTheme,
                isOnline,
                !recentBook.isEmpty(),
                cachedWp
        );
        String firmware = DeviceModels.formatFirmwareLabel(isOnline && !dev.firmware.isEmpty()
                ? dev.firmware : (bound != null ? bound.firmware : ""));
        TextView details = new TextView(host);
        String name = isOnline ? dev.displayName() : (bound != null ? bound.displayName() : model);
        details.setText(firmware.isEmpty() ? name : name + "  ·  固件 " + firmware);
        details.setTextSize(14);
        details.setTextColor(host.cInk);
        details.setGravity(Gravity.CENTER);
        details.setPadding(host.dp(18), host.dp(12), host.dp(18), host.dp(12));
        details.setBackground(host.makeRippleRoundedBg(host.cCard, host.cBorder, 0x20000000, host.dp(22)));
        if (!firmware.isEmpty()) details.setOnClickListener(v -> host.copyFirmwareToClipboard(firmware));
        details.setAlpha(0);
        host.spotlight3DView.setProgressListener(new Kindle3DInspectView.ProgressListener() {
            @Override
            public void onExpandProgress(float progress) {
                details.setAlpha(progress);
                if (host.spotlightScrim != null) {
                    host.spotlightScrim.setAlpha(progress);
                }
                applySpotlightBackdropBlur(progress);
            }
        });
        host.spotlight3DView.setDismissListener(new Kindle3DInspectView.DismissListener() {
            @Override
            public void onBlankSpaceTap() {
                dismissShelfSpotlight(null);
            }
        });

        host.spotlightOverlay.addView(host.spotlight3DView, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));

        FrameLayout.LayoutParams detailsLp = new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT,
                Gravity.BOTTOM | Gravity.CENTER_HORIZONTAL);
        detailsLp.setMargins(host.dp(16), 0, host.dp(16), host.insetBottomPx + host.dp(28));
        host.spotlightDetails = details;
        host.spotlightOverlay.addView(details, detailsLp);
        host.rootContainer.addView(host.spotlightOverlay, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));
        if (host.toastHost != null) {
            host.toastHost.bringToFront();
        }

        host.spotlightOpen = true;
        host.spotlight3DView.animateEnter(anchorRect, new Runnable() {
            @Override
            public void run() {
                if (host.spotlightOpen && host.spotlightSourceView != null) {
                    host.spotlightSourceView.setVisibility(View.INVISIBLE);
                }
            }
        });
    }

    void registerSilhouetteView(String devId, KindleSilhouetteView sil) {
        host.activeSilhouetteViews.put(devId, sil);
        if (!host.spotlightHiddenDeviceId.isEmpty() && host.spotlightHiddenDeviceId.equals(devId)) {
            sil.setVisibility(View.INVISIBLE);
            host.spotlightSourceView = sil;
        }
    }

    void dismissShelfSpotlightImmediate() {
        host.spotlightOpen = false;
        String prevHiddenId = host.spotlightHiddenDeviceId;
        host.spotlightHiddenDeviceId = "";
        if (host.spotlightSourceView != null) {
            host.spotlightSourceView.setVisibility(View.VISIBLE);
            host.spotlightSourceView = null;
        }
        if (!prevHiddenId.isEmpty()) {
            KindleSilhouetteView liveSil = host.activeSilhouetteViews.get(prevHiddenId);
            if (liveSil != null) {
                liveSil.setVisibility(View.VISIBLE);
            }
        }
        host.spotlightDeviceId = "";
        if (host.spotlight3DView != null) {
            host.spotlight3DView.cancelAllAnimations();
            host.spotlight3DView = null;
        }
        if (host.spotlightScrim != null) {
            host.spotlightScrim.animate().cancel();
            if (host.rootContainer != null) host.rootContainer.removeView(host.spotlightScrim);
            host.spotlightScrim = null;
        }
        if (host.spotlightBlurView != null) {
            if (host.rootContainer != null) host.rootContainer.removeView(host.spotlightBlurView);
            host.spotlightBlurView = null;
        }
        if (host.spotlightBlurBmp != null) {
            if (!host.spotlightBlurBmp.isRecycled()) host.spotlightBlurBmp.recycle();
            host.spotlightBlurBmp = null;
        }
        applySpotlightBackdropBlur(0f);
        if (host.spotlightOverlay != null) {
            if (host.rootContainer != null) host.rootContainer.removeView(host.spotlightOverlay);
            host.spotlightOverlay = null;
            host.spotlightDetails = null;
        }
    }

    void applyModalBackdropBlur(boolean active) {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.S) return;
        RenderEffect fx = active
                ? RenderEffect.createBlurEffect(host.dp(12), host.dp(12), Shader.TileMode.CLAMP)
                : null;
        if (host.homeHost != null) host.homeHost.setRenderEffect(fx);
        if (host.webContainer != null) host.webContainer.setRenderEffect(fx);
        if (!active && !host.spotlightOpen && host.hubView != null) {
            host.hubView.setRenderEffect(null);
        }
    }

    void applySpotlightBackdropBlur(float progress) {
        float p = Math.max(0f, Math.min(1f, progress));
        // The floating dock is drawn by the sibling shelf WebView.
        if (host.shelfHome != null && !host.shelfHome.isReading()) host.shelfHome.setAlpha(1f - p);
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            float radiusPx = p * host.dp(20);
            if (radiusPx < 0.8f) {
                if (host.lastSpotlightBlurPx != 0f) {
                    if (host.hubView != null) host.hubView.setRenderEffect(null);
                    host.lastSpotlightBlurPx = 0f;
                }
            } else {
                float q = Math.round(radiusPx * 2f) * 0.5f;
                if (Math.abs(q - host.lastSpotlightBlurPx) >= 0.49f) {
                    if (host.hubView != null) {
                        host.hubView.setRenderEffect(RenderEffect.createBlurEffect(q, q, Shader.TileMode.CLAMP));
                    }
                    host.lastSpotlightBlurPx = q;
                }
            }
        } else if (host.spotlightBlurView != null) {
            host.spotlightBlurView.setAlpha(p);
        }
    }

    Bitmap captureBlurredHubFallback() {
        if (host.hubView == null || host.hubView.getWidth() <= 8 || host.hubView.getHeight() <= 8) return null;
        int w = Math.max(24, host.hubView.getWidth() / 8);
        int h = Math.max(24, host.hubView.getHeight() / 8);
        try {
            Bitmap bmp = Bitmap.createBitmap(w, h, Bitmap.Config.ARGB_8888);
            Canvas c = new Canvas(bmp);
            c.scale((float) w / host.hubView.getWidth(), (float) h / host.hubView.getHeight());
            host.hubView.draw(c);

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

    void dismissShelfSpotlight(final Runnable afterAction) {
        if (!host.spotlightOpen || host.spotlightOverlay == null || host.spotlight3DView == null) {
            dismissShelfSpotlightImmediate();
            if (afterAction != null) afterAction.run();
            return;
        }
        host.spotlightOpen = false;
        final String closingDevId = !host.spotlightHiddenDeviceId.isEmpty() ? host.spotlightHiddenDeviceId : host.spotlightDeviceId;
        host.spotlightDeviceId = "";

        final View srcRef = host.spotlightSourceView;
        final View scrimRef = host.spotlightScrim;
        final ImageView blurViewRef = host.spotlightBlurView;
        final Bitmap blurBmpRef = host.spotlightBlurBmp;
        final FrameLayout overlayRef = host.spotlightOverlay;
        final Kindle3DInspectView view3dRef = host.spotlight3DView;
        host.spotlightSourceView = null;
        host.spotlightScrim = null;
        host.spotlightBlurView = null;
        host.spotlightBlurBmp = null;
        host.spotlightOverlay = null;
        host.spotlight3DView = null;

        if (srcRef != null && srcRef.isAttachedToWindow() && srcRef.getWidth() > 0 && host.rootContainer != null) {
            RectF freshAnchor = new RectF();
            if (KindleSilhouetteView.resolveBodyAnchorInRoot(srcRef, host.rootContainer, freshAnchor)) {
                view3dRef.updateSourceAnchor(freshAnchor);
            }
        }

        if (host.spotlightDetails != null) {
            host.spotlightDetails.animate().alpha(0f).setDuration(120L).start();
            host.spotlightDetails = null;
        }
        view3dRef.setProgressListener(new Kindle3DInspectView.ProgressListener() {
            @Override
            public void onExpandProgress(float progress) {
                if (scrimRef != null) {
                    scrimRef.setAlpha(progress);
                }
                applySpotlightBackdropBlur(progress);
                if (Build.VERSION.SDK_INT < Build.VERSION_CODES.S && blurViewRef != null) {
                    blurViewRef.setAlpha(Math.max(0f, Math.min(1f, progress)));
                }
            }
        });
        view3dRef.animateExit(new Runnable() {
            @Override
            public void run() {
                if (closingDevId.equals(host.spotlightHiddenDeviceId)) {
                    host.spotlightHiddenDeviceId = "";
                }
                applySpotlightBackdropBlur(0f);
                if (srcRef != null) {
                    srcRef.setVisibility(View.VISIBLE);
                }
                if (!closingDevId.isEmpty()) {
                    KindleSilhouetteView liveSil = host.activeSilhouetteViews.get(closingDevId);
                    if (liveSil != null) {
                        liveSil.setVisibility(View.VISIBLE);
                    }
                }
                if (host.spotlightSourceView != null) {
                    host.spotlightSourceView.setVisibility(View.VISIBLE);
                }
                if (host.rootContainer != null) {
                    if (blurViewRef != null) host.rootContainer.removeView(blurViewRef);
                    if (scrimRef != null) host.rootContainer.removeView(scrimRef);
                    host.rootContainer.removeView(overlayRef);
                }
                if (blurBmpRef != null && !blurBmpRef.isRecycled()) {
                    blurBmpRef.recycle();
                }
                if (afterAction != null) afterAction.run();
            }
        });
    }

    void applyHubStaggerIfNew(View card, String key, int idx) {
        if (key == null || host.animatedHubIds.contains(key)) return;
        host.animatedHubIds.add(key);
        card.setAlpha(0f);
        card.setTranslationY(host.dp(14));
        card.animate()
                .alpha(1f)
                .translationY(0f)
                .setStartDelay(Math.min(idx * 45L, 220L))
                .setDuration(250L)
                .setInterpolator(new DecelerateInterpolator(2.0f))
                .start();
    }

    FrameLayout makeBorderlessMoreButton(
            int iconSizeDp,
            int iconColor,
            int rippleColor,
            View.OnClickListener onClick
    ) {
        FrameLayout btn = new FrameLayout(host);
        btn.setContentDescription("设备操作");
        MoreDotsIconView dots = new MoreDotsIconView(host);
        dots.setIconColor(iconColor);
        btn.addView(dots, new FrameLayout.LayoutParams(host.dp(iconSizeDp), host.dp(iconSizeDp), Gravity.CENTER));
        btn.setBackground(host.makeRippleRoundedBg(Color.TRANSPARENT, Color.TRANSPARENT, rippleColor, host.dp(99)));
        btn.setOnClickListener(onClick);
        return btn;
    }

    void populateHubCardSlot(
            final FrameLayout slot,
            final MainActivity.HubDeviceEntry entry,
            final boolean expanded,
            final MainActivity.WallpaperLoad load
    ) {
        final DiscoveredDevice dev = entry.onlineDev;
        final BoundDevice bound = entry.bound != null ? entry.bound : host.store.findById(entry.deviceId);
        final int savedCount = host.store.list().size();
        final String defaultId = host.store.getDefaultDeviceId();
        final boolean hasToken = bound != null && !bound.clientToken.isEmpty();
        final boolean isOnline = dev != null;
        final boolean needPair = isOnline && dev.requirePin && !hasToken;
        final boolean isDef = savedCount >= 2 && !defaultId.isEmpty() && defaultId.equals(entry.deviceId);
        final TextView status = new TextView(host);
        status.setText(!isOnline ? "离线" : needPair ? "待绑定" : dev.legadoRunning ? "阅读中" : "在线");
        status.setSingleLine(true);
        status.setEllipsize(TextUtils.TruncateAt.END);
        status.setIncludeFontPadding(false);
        final int rippleColor = host.isDarkTheme ? 0x26FFFFFF : 0x140F172A;

        slot.setElevation(host.isDarkTheme ? host.dp(1) : host.dp(2));
        LinearLayout.LayoutParams lp = slot.getLayoutParams() instanceof LinearLayout.LayoutParams
                ? (LinearLayout.LayoutParams) slot.getLayoutParams()
                : new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        lp.bottomMargin = expanded ? host.dp(12) : host.dp(10);
        slot.setLayoutParams(lp);
        slot.removeAllViews();

        slot.setBackground(host.makeRippleRoundedBg(host.cCard, host.isDarkTheme ? host.cBorder : Color.TRANSPARENT, rippleColor, host.dp(expanded ? 20 : 18)));
        slot.setOnClickListener(v -> {
            host.userInteractedHub = true;
            host.enterHubDevice(dev, bound, status);
        });

        View content = expanded
                ? makeHeroDeviceCardContent(slot, entry.deviceId, dev, bound, isDef, status, load)
                : makeSecondaryDeviceCardContent(slot, entry.deviceId, dev, bound, isDef, status, load);
        slot.addView(content, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));
    }

    void expandHubDeviceCard(String targetDeviceId) {
        if (targetDeviceId == null || targetDeviceId.isEmpty() || targetDeviceId.equals(host.renderedExpandedDeviceId)) {
            return;
        }
        final String oldId = host.renderedExpandedDeviceId;
        final FrameLayout oldSlot = host.hubCardSlots.get(oldId);
        final MainActivity.HubDeviceEntry oldEntry = host.renderedHubEntries.get(oldId);
        final FrameLayout newSlot = host.hubCardSlots.get(targetDeviceId);
        final MainActivity.HubDeviceEntry newEntry = host.renderedHubEntries.get(targetDeviceId);

        host.expandedHubDeviceId = targetDeviceId;
        host.renderedExpandedDeviceId = targetDeviceId;

        if (newSlot == null || newEntry == null || host.hubListContainer == null) {
            renderHubList();
            return;
        }

        TransitionManager.endTransitions(host.hubListContainer);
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

        TransitionManager.beginDelayedTransition(host.hubListContainer, ts);
        if (oldSlot != null && oldEntry != null) {
            populateHubCardSlot(oldSlot, oldEntry, false, MainActivity.WallpaperLoad.IF_MISSING);
        }
        populateHubCardSlot(newSlot, newEntry, true, MainActivity.WallpaperLoad.IF_MISSING);
    }

    View makeHeroDeviceCardContent(
            final FrameLayout slot,
            final String devId,
            final DiscoveredDevice dev,
            final BoundDevice bound,
            boolean isDefault,
            TextView status,
            MainActivity.WallpaperLoad load
    ) {
        final boolean isOnline = dev != null;
        final String dispName = isOnline ? dev.displayName() : (bound != null ? bound.displayName() : "Kindle");
        final String family = isOnline ? dev.modelFamily : (bound != null ? bound.modelFamily : "");
        final String code = isOnline ? dev.modelCode : (bound != null ? bound.modelCode : "");
        final String model = isOnline ? dev.model : (bound != null ? bound.model : "");
        final String recentBook = isOnline ? dev.recentBookName : (bound != null ? bound.recentBookName : "");
        final long todaySec = isOnline
                ? dev.todaySec
                : (bound != null ? DeviceStore.effectiveTodaySec(bound.todaySec, bound.lastSeenUnix, System.currentTimeMillis()) : 0L);
        final int shelfCount = isOnline ? dev.shelfCount : (bound != null ? bound.shelfCount : 0);

        final int rippleColor = host.isDarkTheme ? 0x26FFFFFF : 0x140F172A;
        final int okSoft = host.isDarkTheme ? 0x2922C55E : 0x1C16A34A;
        final int warnSoft = host.isDarkTheme ? 0x29F59E0B : 0x1CD97706;
        final int dangerSoft = host.isDarkTheme ? 0x29EF4444 : 0x18DC2626;
        final int dangerColor = host.isDarkTheme ? Color.parseColor("#F87171") : Color.parseColor("#DC2626");
        final int softFill = host.isDarkTheme ? Color.parseColor("#22262E") : Color.parseColor("#F1F3F5");
        final int infoSoft = host.isDarkTheme ? 0x2960A5FA : 0x1A2563EB;
        final int infoColor = host.isDarkTheme ? Color.parseColor("#60A5FA") : Color.parseColor("#2563EB");

        LinearLayout card = new LinearLayout(host);
        card.setOrientation(LinearLayout.HORIZONTAL);
        card.setGravity(Gravity.CENTER_VERTICAL);
        card.setPadding(host.dp(18), host.dp(16), host.dp(16), host.dp(16));

        LinearLayout badgeRow = new LinearLayout(host);
        badgeRow.setOrientation(LinearLayout.HORIZONTAL);
        badgeRow.setGravity(Gravity.CENTER_VERTICAL);

        LinearLayout statusChip = new LinearLayout(host);
        statusChip.setOrientation(LinearLayout.HORIZONTAL);
        statusChip.setGravity(Gravity.CENTER_VERTICAL);
        statusChip.setPadding(host.dp(8), host.dp(3), host.dp(9), host.dp(3));
        GradientDrawable stBg = new GradientDrawable();
        final int stColor = !isOnline ? dangerColor : (dev.legadoRunning ? host.cWarn : host.cOk);
        final int stFill = !isOnline ? dangerSoft : (dev.legadoRunning ? warnSoft : okSoft);
        stBg.setColor(stFill);
        stBg.setCornerRadius(host.dp(99));
        statusChip.setBackground(stBg);

        View stDot = new View(host);
        GradientDrawable stDotBg = new GradientDrawable();
        stDotBg.setShape(GradientDrawable.OVAL);
        stDotBg.setColor(stColor);
        stDot.setBackground(stDotBg);
        LinearLayout.LayoutParams stDotLp = new LinearLayout.LayoutParams(host.dp(6), host.dp(6));
        stDotLp.setMarginEnd(host.dp(5));
        statusChip.addView(stDot, stDotLp);

        status.setTextColor(stColor);
        status.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11);
        status.setTypeface(Typeface.DEFAULT_BOLD);
        statusChip.addView(status);
        badgeRow.addView(statusChip);

        if (isOnline && bound == null) {
            TextView newChip = new TextView(host);
            newChip.setText("新发现");
            newChip.setTextColor(infoColor);
            newChip.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11);
            newChip.setTypeface(Typeface.DEFAULT_BOLD);
            newChip.setPadding(host.dp(8), host.dp(2), host.dp(8), host.dp(2));
            GradientDrawable nBgShape = new GradientDrawable();
            nBgShape.setColor(infoSoft);
            nBgShape.setCornerRadius(host.dp(99));
            newChip.setBackground(nBgShape);
            LinearLayout.LayoutParams nLp = new LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT);
            nLp.setMarginStart(host.dp(6));
            badgeRow.addView(newChip, nLp);
        }

        if (isDefault) {
            TextView defChip = new TextView(host);
            defChip.setText("默认");
            defChip.setTextColor(host.cInk);
            defChip.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11);
            defChip.setTypeface(Typeface.DEFAULT_BOLD);
            defChip.setPadding(host.dp(8), host.dp(2), host.dp(8), host.dp(2));
            GradientDrawable dBgShape = new GradientDrawable();
            dBgShape.setColor(softFill);
            dBgShape.setCornerRadius(host.dp(99));
            defChip.setBackground(dBgShape);
            LinearLayout.LayoutParams dLp = new LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT);
            dLp.setMarginStart(host.dp(6));
            badgeRow.addView(defChip, dLp);
        }

        if (isOnline && dev.batteryLevel >= 0) {
            LinearLayout batView = makeBatteryIndicator(dev.batteryLevel, dev.batteryCharging, 18f, 10f, 11.5f, true);
            LinearLayout.LayoutParams bLp = new LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT);
            bLp.setMarginStart(host.dp(10));
            badgeRow.addView(batView, bLp);
        }

        final FrameLayout[] moreBtnRef = new FrameLayout[1];
        moreBtnRef[0] = makeBorderlessMoreButton(22, host.cMuted, rippleColor, new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                host.userInteractedHub = true;
                host.showDevicePopoverMenu(moreBtnRef[0], dev, bound);
            }
        });
        slot.setOnLongClickListener(new View.OnLongClickListener() {
            @Override
            public boolean onLongClick(View v) {
                host.userInteractedHub = true;
                host.showDevicePopoverMenu(moreBtnRef[0], dev, bound);
                return true;
            }
        });
        final KindleSilhouetteView sil = new KindleSilhouetteView(host);
        Bitmap cachedWp = host.wallpaperCache != null ? host.wallpaperCache.getCachedSync(devId) : null;
        sil.configure(family, code, model, host.resolveDeviceShellColorId(devId),
                host.isDarkTheme, isOnline, !recentBook.isEmpty(), cachedWp);
        registerSilhouetteView(devId, sil);
        if (dev != null && (load == MainActivity.WallpaperLoad.REFRESH || (load == MainActivity.WallpaperLoad.IF_MISSING && cachedWp == null))) {
            fetchWallpaperPreviewAsync(dev, bound);
        }
        LinearLayout.LayoutParams silLp = new LinearLayout.LayoutParams(host.dp(76), host.dp(104));
        silLp.setMarginStart(-host.dp(2));
        silLp.setMarginEnd(host.dp(14));
        card.addView(sil, silLp);

        LinearLayout info = new LinearLayout(host);
        info.setOrientation(LinearLayout.VERTICAL);
        TextView nameTv = new TextView(host);
        nameTv.setText(dispName);
        nameTv.setTextColor(host.cInk);
        nameTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 19);
        nameTv.setTypeface(Typeface.DEFAULT_BOLD);
        nameTv.setIncludeFontPadding(false);
        nameTv.setLetterSpacing(-0.02f);
        nameTv.setSingleLine(true);
        nameTv.setEllipsize(TextUtils.TruncateAt.END);
        info.addView(nameTv);
        LinearLayout.LayoutParams badges = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        badges.topMargin = host.dp(6);
        info.addView(badgeRow, badges);

        LinearLayout statsCol = new LinearLayout(host);
        statsCol.setOrientation(LinearLayout.VERTICAL);

        if (!recentBook.isEmpty()) {
            TextView bookTv = new TextView(host);
            bookTv.setText("在读《" + recentBook + "》");
            bookTv.setTextColor(host.cInk);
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
            TextView metaTv = new TextView(host);
            metaTv.setText(meta.toString());
            metaTv.setTextColor(host.cMuted);
            metaTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11.5f);
            metaTv.setIncludeFontPadding(false);
            metaTv.setSingleLine(true);
            metaTv.setEllipsize(TextUtils.TruncateAt.END);
            metaTv.setPadding(0, recentBook.isEmpty() ? 0 : host.dp(3), 0, 0);
            statsCol.addView(metaTv);
        }

        if (statsCol.getChildCount() > 0) {
            statsCol.setPadding(0, host.dp(10), 0, 0);
            info.addView(statsCol);
        }
        card.addView(info, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
        LinearLayout.LayoutParams moreLp = new LinearLayout.LayoutParams(host.dp(44), host.dp(44));
        moreLp.gravity = Gravity.TOP;
        moreLp.topMargin = -host.dp(10);
        moreLp.setMarginEnd(-host.dp(9));
        card.addView(moreBtnRef[0], moreLp);
        return card;
    }

    LinearLayout makeBatteryIndicator(
            int level,
            boolean charging,
            float iconWdp,
            float iconHdp,
            float textSp,
            boolean boldText
    ) {
        int clamped = Math.max(0, Math.min(100, level));
        int dangerColor = host.isDarkTheme ? Color.parseColor("#F87171") : Color.parseColor("#DC2626");
        int fgColor;
        int strokeColor;
        int fillColor;
        int boltColor = host.isDarkTheme ? Color.parseColor("#0B0F17") : Color.WHITE;
        if (charging) {
            fgColor = host.cOk;
            strokeColor = host.cOk;
            fillColor = host.cOk;
        } else if (clamped <= 20) {
            fgColor = dangerColor;
            strokeColor = dangerColor;
            fillColor = dangerColor;
        } else {
            fgColor = host.cMuted;
            strokeColor = host.cMuted;
            fillColor = host.isDarkTheme ? Color.parseColor("#CBD5E1") : Color.parseColor("#475569");
        }

        LinearLayout row = new LinearLayout(host);
        row.setOrientation(LinearLayout.HORIZONTAL);
        row.setGravity(Gravity.CENTER_VERTICAL);

        MiniBatteryView icon = new MiniBatteryView(host);
        icon.configure(clamped, charging, strokeColor, fillColor, boltColor);
        float density = host.getResources().getDisplayMetrics().density;
        LinearLayout.LayoutParams iconLp = new LinearLayout.LayoutParams(
                Math.round(iconWdp * density), Math.round(iconHdp * density));
        iconLp.setMarginEnd(host.dp(4));
        row.addView(icon, iconLp);

        TextView pct = new TextView(host);
        pct.setText(clamped + "%");
        pct.setTextColor(fgColor);
        pct.setTextSize(TypedValue.COMPLEX_UNIT_SP, textSp);
        pct.setTypeface(boldText ? Typeface.DEFAULT_BOLD : Typeface.DEFAULT);
        pct.setIncludeFontPadding(false);
        pct.setSingleLine(true);
        row.addView(pct);
        return row;
    }

    View makeSecondaryDeviceCardContent(
            final FrameLayout slot,
            final String devId,
            final DiscoveredDevice dev,
            final BoundDevice bound,
            boolean isDefault,
            TextView status,
            MainActivity.WallpaperLoad load
    ) {
        final boolean isOnline = dev != null;
        final String dispName = isOnline ? dev.displayName() : (bound != null ? bound.displayName() : "Kindle");
        final String family = isOnline ? dev.modelFamily : (bound != null ? bound.modelFamily : "");
        final String code = isOnline ? dev.modelCode : (bound != null ? bound.modelCode : "");
        final String model = isOnline ? dev.model : (bound != null ? bound.model : "");
        final String recentBook = isOnline ? dev.recentBookName : (bound != null ? bound.recentBookName : "");
        final long todaySec = isOnline
                ? dev.todaySec
                : (bound != null ? DeviceStore.effectiveTodaySec(bound.todaySec, bound.lastSeenUnix, System.currentTimeMillis()) : 0L);

        final int rippleColor = host.isDarkTheme ? 0x26FFFFFF : 0x140F172A;

        LinearLayout card = new LinearLayout(host);
        card.setOrientation(LinearLayout.HORIZONTAL);
        card.setGravity(Gravity.CENTER_VERTICAL);
        card.setPadding(host.dp(14), host.dp(12), host.dp(14), host.dp(12));

        final KindleSilhouetteView sil = new KindleSilhouetteView(host);
        Bitmap cachedWp = host.wallpaperCache != null ? host.wallpaperCache.getCachedSync(devId) : null;
        sil.configure(family, code, model, host.resolveDeviceShellColorId(devId),
                host.isDarkTheme, isOnline, !recentBook.isEmpty(), cachedWp);
        registerSilhouetteView(devId, sil);
        if (dev != null && (load == MainActivity.WallpaperLoad.REFRESH || (load == MainActivity.WallpaperLoad.IF_MISSING && cachedWp == null))) {
            fetchWallpaperPreviewAsync(dev, bound);
        }
        LinearLayout.LayoutParams silLp = new LinearLayout.LayoutParams(host.dp(48), host.dp(66));
        silLp.setMarginEnd(host.dp(12));
        card.addView(sil, silLp);

        LinearLayout info = new LinearLayout(host);
        info.setOrientation(LinearLayout.VERTICAL);

        TextView nameTv = new TextView(host);
        String displayNameLine = dispName + (isOnline && bound == null ? " · 新发现" : (isDefault ? " · 默认" : ""));
        nameTv.setText(displayNameLine);
        nameTv.setTextColor(host.cInk);
        nameTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 15.5f);
        nameTv.setTypeface(Typeface.DEFAULT_BOLD);
        nameTv.setSingleLine(true);
        nameTv.setEllipsize(TextUtils.TruncateAt.END);
        info.addView(nameTv);


        LinearLayout subRow = new LinearLayout(host);
        subRow.setGravity(Gravity.CENTER_VERTICAL);
        subRow.setPadding(0, host.dp(3), 0, 0);
        String summary = status.getText().toString();
        if (todaySec > 0) summary += " · 今日 " + DeviceModels.formatReadingSeconds(todaySec);
        if (isOnline && dev.batteryLevel >= 0) {
            subRow.addView(makeBatteryIndicator(dev.batteryLevel, dev.batteryCharging, 15f, 8.5f, 11.5f, false));
            status.setPadding(host.dp(6), 0, 0, 0);
        }
        status.setText(summary);
        status.setTextColor(host.cMuted);
        status.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12);
        subRow.addView(status, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
        info.addView(subRow);
        if (!recentBook.isEmpty()) {
            TextView book = new TextView(host);
            book.setText("在读《" + recentBook + "》");
            book.setTextColor(host.cMuted);
            book.setTextSize(12);
            book.setEllipsize(TextUtils.TruncateAt.END);
            book.setSingleLine(true);
            info.addView(book);
        }
        card.addView(info, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        final FrameLayout[] moreBtnRef = new FrameLayout[1];
        moreBtnRef[0] = makeBorderlessMoreButton(20, host.cMuted, rippleColor, new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                host.userInteractedHub = true;
                host.showDevicePopoverMenu(moreBtnRef[0], dev, bound);
            }
        });
        slot.setOnLongClickListener(new View.OnLongClickListener() {
            @Override
            public boolean onLongClick(View v) {
                host.userInteractedHub = true;
                host.showDevicePopoverMenu(moreBtnRef[0], dev, bound);
                return true;
            }
        });
        LinearLayout.LayoutParams mLp = new LinearLayout.LayoutParams(host.dp(30), host.dp(30));
        mLp.setMarginStart(host.dp(8));
        card.addView(moreBtnRef[0], mLp);

        return card;
    }

    void fetchWallpaperPreviewAsync(final DiscoveredDevice dev, final BoundDevice bound) {
        if (host.wallpaperCache == null || dev == null || dev.deviceId.isEmpty()) return;
        final String token = bound != null ? bound.clientToken : "";
        if (dev.requirePin && token.isEmpty()) return;

        synchronized (host.wallpaperFetching) {
            if (host.wallpaperFetching.contains(dev.deviceId)) return;
            host.wallpaperFetching.add(dev.deviceId);
        }

        host.bgExecutor.submit(new Runnable() {
            @Override
            public void run() {
                try {
                    boolean needFw = dev.firmware.isEmpty() && !host.firmwareFallbackTried.contains(dev.deviceId);
                    boolean needBat = !dev.batteryFromDiscovery && !host.batteryFallbackTried.contains(dev.deviceId);
                    if (needFw || needBat) {
                        if (needFw) host.firmwareFallbackTried.add(dev.deviceId);
                        if (needBat) host.batteryFallbackTried.add(dev.deviceId);
                        KindleBoxApi.StatusExtras extras = KindleBoxApi.fetchStatusExtras(dev.ip, dev.port, token);
                        if (extras != null) {
                            boolean changed = false;
                            if (!extras.firmware.isEmpty() && !extras.firmware.equals(dev.firmware)) {
                                dev.firmware = extras.firmware;
                                host.store.updateFirmware(dev.deviceId, extras.firmware);
                                changed = true;
                            }
                            if (extras.batteryLevel >= 0) {
                                if (dev.batteryLevel != extras.batteryLevel || dev.batteryCharging != extras.batteryCharging) {
                                    changed = true;
                                }
                                dev.batteryLevel = extras.batteryLevel;
                                dev.batteryCharging = extras.batteryCharging;
                                synchronized (host.liveBatteryCache) {
                                    host.liveBatteryCache.put(dev.deviceId, new int[]{extras.batteryLevel, extras.batteryCharging ? 1 : 0});
                                }
                                synchronized (host.onlineMap) {
                                    DiscoveredDevice live = host.onlineMap.get(dev.deviceId);
                                    if (live != null && live != dev) {
                                        live.batteryLevel = extras.batteryLevel;
                                        live.batteryCharging = extras.batteryCharging;
                                    }
                                }
                                if (!extras.batteryFull) {
                                    host.maybeAutoStartChargeMonitor(dev);
                                }
                            }
                            if (changed) {
                                host.runOnUiThread(new Runnable() {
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
                        if (!host.wallpaperCache.getCachedVersion(dev.deviceId).isEmpty()
                                || host.wallpaperCache.getCachedSync(dev.deviceId) != null) {
                            host.wallpaperCache.clearDevice(dev.deviceId);
                            host.runOnUiThread(new Runnable() {
                                @Override
                                public void run() {
                                    KindleSilhouetteView v = host.activeSilhouetteViews.get(dev.deviceId);
                                    if (v != null) {
                                        v.setWallpaperBitmap(null, false);
                                    }
                                }
                            });
                        }
                        return;
                    }

                    String curVer = host.wallpaperCache.getCachedVersion(dev.deviceId);
                    Bitmap existingBmp = host.wallpaperCache.getCachedSync(dev.deviceId);
                    if (meta.versionKey.equals(curVer) && existingBmp != null) {
                        return;
                    }

                    byte[] bytes = KindleBoxApi.downloadImageBytes(dev.ip, dev.port, meta.path, token);
                    if (bytes == null || bytes.length == 0) return;
                    final Bitmap bmp = host.wallpaperCache.putFromBytes(dev.deviceId, meta.versionKey, bytes);
                    if (bmp == null) return;

                    host.runOnUiThread(new Runnable() {
                        @Override
                        public void run() {
                            KindleSilhouetteView v = host.activeSilhouetteViews.get(dev.deviceId);
                            if (v != null) {
                                v.setWallpaperBitmap(bmp, true);
                            }
                            if (host.spotlightOpen && host.spotlight3DView != null && dev.deviceId.equals(host.spotlightDeviceId)) {
                                host.spotlight3DView.setWallpaperBitmap(bmp);
                            }
                        }
                    });
                } finally {
                    synchronized (host.wallpaperFetching) {
                        host.wallpaperFetching.remove(dev.deviceId);
                    }
                }
            }
        });
    }
}
