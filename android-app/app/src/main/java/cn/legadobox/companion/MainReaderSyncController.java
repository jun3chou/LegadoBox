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

final class MainReaderSyncController {
    final MainActivity host;

    MainReaderSyncController(MainActivity host) {
        this.host = host;
    }

    synchronized LocalLibraryStore getLibraryStore() {
        if (host.libraryStore == null) {
            host.libraryStore = LocalLibraryStore.shared(host.getApplicationContext());
        }
        return host.libraryStore;
    }

    ReaderSyncManager getReaderSyncManager() {
        String key = host.store != null ? host.store.getOrCreateClientKey() : "android-reader";
        return new ReaderSyncManager(getLibraryStore(), key, host.resolvePhoneDeviceName());
    }

    void launchLocalReader(String deviceId, String bookId, DiscoveredDevice onlineDev, String token, int cover) {
        Intent it = new Intent(host, ReaderActivity.class);
        it.putExtra(cn.legadobox.companion.reader.BookCoverTransition.EXTRA, cover);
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
            host.awaitingInternalActivityResult = true;
            host.startActivityForResult(it, host.REQ_LOCAL_READER);
            if (cover != 0) host.overridePendingTransition(0, 0);
            else host.overridePendingTransition(R.anim.remote_enter, R.anim.remote_parent_out);
        } catch (Throwable t) {
            host.awaitingInternalActivityResult = false;
            host.shelfReaderDevice = null;
            host.toastErr("无法打开阅读器：" + t.getClass().getSimpleName());
        }
    }

    void reconnectOfflineDevice(final BoundDevice target) {
        if (target == null || !host.offlineReconnectInFlight.compareAndSet(false, true)) {
            notifyOfflineReconnectFailed();
            return;
        }
        final String targetId = target.deviceId != null ? target.deviceId : "";
        final AtomicBoolean switched = new AtomicBoolean(false);
        host.bgExecutor.submit(() -> {
            try {
                // The manual scan already checks the last IP in parallel with discovery.
                Map<String, DiscoveredDevice> map = LanDiscoveryEngine.discoverAll(
                        host,
                        Collections.singletonList(target),
                        dev -> {
                            if (dev != null && !targetId.isEmpty() && targetId.equals(dev.deviceId)
                                    && switched.compareAndSet(false, true)) {
                                switchOfflineToLive(targetId, dev);
                            }
                        }, ScanMode.RECONNECT);
                if (!switched.get() && !targetId.isEmpty()) {
                    DiscoveredDevice dev = map.get(targetId);
                    if (dev != null && switched.compareAndSet(false, true)) {
                        switchOfflineToLive(targetId, dev);
                    }
                }
            } finally {
                host.offlineReconnectInFlight.set(false);
                if (!switched.get()) {
                    notifyOfflineReconnectFailed();
                }
            }
        });
    }

    void switchOfflineToLive(final String targetId, final DiscoveredDevice found) {
        host.runOnUiThread(() -> {
            if (host.isFinishing() || host.isDestroyed() || host.appWentBackground || host.activeDevice == null
                    || !(host.webView instanceof OfflineBoxView) || !targetId.equals(found.deviceId)
                    || host.offlineBoundDevice == null || !targetId.equals(host.offlineBoundDevice.deviceId)) {
                return;
            }
            host.rememberConnection(found);
            if (host.store != null) {
                host.store.upsertDiscovered(found, true);
            }
            BoundDevice latest = host.store != null ? host.store.findById(found.deviceId) : null;
            String tok = latest != null && latest.clientToken != null ? latest.clientToken : "";
            host.openDeviceInWebView(found, tok);
            host.toastOk("已重新连接 " + found.displayName());
        });
    }

    void notifyOfflineReconnectFailed() {
        host.runOnUiThread(() -> {
            if (!host.isFinishing() && !host.isDestroyed() && host.webView instanceof OfflineBoxView) {
                host.webView.evaluateJavascript("window.__onOfflineReconnectResult && window.__onOfflineReconnectResult(false);", null);
            }
        });
    }

    void refreshDeviceReadingTime(String id, String day, long seconds) {
        if (host.isFinishing() || host.isDestroyed() || host.removedDeviceIds.contains(id)) return;
        long today = host.store.addConfirmedToday(id, day, seconds);
        if (today < 0) return;
        synchronized (host.onlineMap) {
            DiscoveredDevice online = host.onlineMap.get(id);
            if (online != null) online.todaySec = today;
        }
        if (host.activeDevice != null && id.equals(host.activeDevice.deviceId)) host.activeDevice.todaySec = today;
        MainActivity.HubDeviceEntry entry = host.renderedHubEntries.get(id);
        FrameLayout slot = host.hubCardSlots.get(id);
        if (entry == null || slot == null) return;
        if (entry.bound != null) entry.bound.todaySec = today;
        if (entry.onlineDev != null) entry.onlineDev.todaySec = today;
        // Rebind just this card without discovery, battery or wallpaper requests.
        host.populateHubCardSlot(slot, entry, id.equals(host.renderedExpandedDeviceId), MainActivity.WallpaperLoad.NONE);
    }

    void syncReaderBookAfterExit(final String device,final DiscoveredDevice dev, final String token, final String bookId) {
        if (bookId == null || bookId.isEmpty()) return;
        host.bgExecutor.submit(() -> {
            LocalLibraryStore ls = getLibraryStore();
            ReaderModels.CachedBookMeta meta = ls.getBookMeta(device, bookId);
            if (meta == null) return;
            boolean dirtyPos = meta.progressDirty && meta.localProgress != null && !meta.localProgress.samePosition(meta.baseProgress);
            boolean dirtyTime = ls.hasDirtyReadingTime(device, bookId);
            if (dev == null || (!dirtyPos && !meta.annotationsDirty && !dirtyTime)) {
                return;
            }
            ReaderModels.SyncResult res = getReaderSyncManager().syncBookWithKindle(dev, token, bookId, null, true);
            host.runOnUiThread(() -> {
                if (host.isFinishing() || host.isDestroyed()) return;
                if (host.shelfHome != null) host.shelfHome.readerSyncFinished(device, bookId);
                if (res.ok) {
                    if (host.shelfHome != null && host.shelfHome.isReading()) host.shelfHome.discoveryComplete();
                    final String msg;
                    if (res.legadoRunning && (res.message.contains("书架") || res.message.contains("重进"))) {
                        msg = "已同步，Kindle 退回书架重进生效";
                    } else if (!res.message.isEmpty()) {
                        msg = res.message;
                    } else {
                        msg = "已同步最新进度";
                    }
                    host.toastOk(msg);
                } else if (res.conflict != null) {
                    host.toastWarn("两端均有新进度，下次阅读或点同步可选择");
                } else if (res.unreachable) {
                    host.toastWarn(res.message.isEmpty() ? "Kindle 当前离线，进度已暂存本地" : res.message);
                } else if (!res.message.isEmpty()) {
                    host.toastErr(res.message);
                }
            });
        });
    }

    void triggerPendingReaderSync(final DiscoveredDevice dev, final String token, final boolean interactive) {
        if (dev == null) return;
        host.bgExecutor.submit(() -> {
            List<ReaderModels.SyncResult> results = getReaderSyncManager().syncAllPending(dev, token);
            for (final ReaderModels.SyncResult r : results) {
                if (r.conflict != null) {
                    if (interactive) {
                        host.runOnUiThread(() -> showSyncConflictDialog(dev, token, r.conflict));
                        return;
                    }
                    // Defer conflict resolution until the user actually opens the book to read.
                    continue;
                }
                if (!r.ok && r.legadoRunning) {
                    if (interactive) {
                        host.runOnUiThread(() -> host.toastErr("Kindle 正在运行开源阅读，请退出后再同步手机进度"));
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
                host.runOnUiThread(() -> {
                    host.toastOk(msg);
                });
            }
        });
    }

    void showSyncConflictDialog(final DiscoveredDevice dev, final String token, final ReaderModels.SyncConflict c) {
        if (host.isFinishing() || host.isDestroyed()) return;
        final Dialog dlg = new Dialog(host);
        dlg.requestWindowFeature(Window.FEATURE_NO_TITLE);
        dlg.setCancelable(true);
        dlg.setCanceledOnTouchOutside(true);

        LinearLayout card = new LinearLayout(host);
        card.setOrientation(LinearLayout.VERTICAL);
        card.setPadding(host.dp(20), host.dp(20), host.dp(20), host.dp(16));
        GradientDrawable cardBg = new GradientDrawable();
        cardBg.setColor(host.cCard);
        cardBg.setCornerRadius(host.dp(20));
        cardBg.setStroke(host.dp(1), host.cBorder);
        card.setBackground(cardBg);

        TextView title = new TextView(host);
        title.setText("发现双端进度更新");
        title.setTextColor(host.cInk);
        title.setTextSize(TypedValue.COMPLEX_UNIT_SP, 17);
        title.setTypeface(Typeface.DEFAULT_BOLD);
        card.addView(title);

        TextView bookSub = new TextView(host);
        bookSub.setText("《" + c.bookName + "》 · 双端划线与阅读时长都会保留");
        bookSub.setTextColor(host.cMuted);
        bookSub.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
        bookSub.setPadding(0, host.dp(5), 0, host.dp(14));
        bookSub.setLineSpacing(host.dp(2), 1.0f);
        card.addView(bookSub);

        String localText = formatConflictMeta(c.localChapterTitle, "当前章", c.localPct, c.localChapterPct);
        String remoteText = formatConflictMeta(c.remoteChapterTitle, "当前章", c.remotePct, c.remoteChapterPct);
        String localQuote = c.localProgress != null ? c.localProgress.context.trim() : "";
        String remoteQuote = c.remoteProgress != null ? c.remoteProgress.context.trim() : "";

        View localCard = buildConflictOptionCard("保留手机进度", "手机", localText, localQuote, true, () -> {
            dlg.dismiss();
            host.bgExecutor.submit(() -> {
                ReaderModels.SyncResult res = getReaderSyncManager().syncBookWithKindle(dev, token, c.bookId, "local");
                host.runOnUiThread(() -> {
                    if (res.ok) {
                        String msg = res.legadoRunning
                                ? (res.message.isEmpty() ? "已将手机进度同步到 Kindle（若正在正文页请先退回书架再点一次同步）" : res.message)
                                : "已将手机进度同步到 Kindle";
                        host.toastOk(msg);
                    } else {
                        host.toastErr(res.message);
                    }
                });
            });
        });
        LinearLayout.LayoutParams lLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        lLp.bottomMargin = host.dp(10);
        card.addView(localCard, lLp);

        View remoteCard = buildConflictOptionCard("使用 Kindle 进度", "Kindle", remoteText, remoteQuote, false, () -> {
            dlg.dismiss();
            host.bgExecutor.submit(() -> {
                ReaderModels.SyncResult res = getReaderSyncManager().syncBookWithKindle(dev, token, c.bookId, "remote");
                host.runOnUiThread(() -> {
                    if (res.ok) {
                        host.toastOk("已同步 Kindle 最新进度");
                    } else {
                        host.toastErr(res.message);
                    }
                });
            });
        });
        LinearLayout.LayoutParams rLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        rLp.bottomMargin = host.dp(14);
        card.addView(remoteCard, rLp);

        TextView laterBtn = new TextView(host);
        laterBtn.setText("稍后处理");
        laterBtn.setTextColor(host.cMuted);
        laterBtn.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13.5f);
        laterBtn.setGravity(Gravity.CENTER);
        laterBtn.setPadding(0, host.dp(10), 0, host.dp(10));
        GradientDrawable laterBg = new GradientDrawable();
        laterBg.setColor(host.cSurface);
        laterBg.setCornerRadius(host.dp(12));
        laterBtn.setBackground(laterBg);
        laterBtn.setOnClickListener(v -> dlg.dismiss());
        card.addView(laterBtn, new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));

        FrameLayout wrap = new FrameLayout(host);
        wrap.setPadding(host.dp(20), 0, host.dp(20), 0);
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

    static String formatConflictMeta(String title, String fallback, int bookPct, int chapterPct) {
        String base = (title == null || title.isEmpty() ? fallback : title) + " · " + bookPct + "%";
        return chapterPct >= 0 ? base + "（本章 " + chapterPct + "%）" : base;
    }

    View buildConflictOptionCard(String heading, String tag, String detail, String quote, boolean accent, Runnable onClick) {
        LinearLayout row = new LinearLayout(host);
        row.setOrientation(LinearLayout.VERTICAL);
        row.setPadding(host.dp(14), host.dp(12), host.dp(14), host.dp(12));
        GradientDrawable bg = new GradientDrawable();
        bg.setColor(accent ? (host.isDarkTheme ? Color.parseColor("#132A1C") : Color.parseColor("#EEF8F1")) : host.cSurface);
        bg.setCornerRadius(host.dp(14));
        bg.setStroke(host.dp(1), accent ? host.cOk : host.cBorder);
        row.setBackground(new RippleDrawable(
                ColorStateList.valueOf(host.isDarkTheme ? Color.parseColor("#22FFFFFF") : Color.parseColor("#14000000")),
                bg, null));
        row.setClickable(true);
        row.setFocusable(true);
        row.setOnClickListener(v -> onClick.run());

        LinearLayout top = new LinearLayout(host);
        top.setOrientation(LinearLayout.HORIZONTAL);
        top.setGravity(Gravity.CENTER_VERTICAL);

        TextView head = new TextView(host);
        head.setText(heading);
        head.setTextColor(accent ? host.cOk : host.cInk);
        head.setTextSize(TypedValue.COMPLEX_UNIT_SP, 14.5f);
        head.setTypeface(Typeface.DEFAULT_BOLD);
        top.addView(head, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        TextView pill = new TextView(host);
        pill.setText(tag);
        pill.setTextColor(accent ? host.cOk : host.cMuted);
        pill.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11f);
        pill.setPadding(host.dp(8), host.dp(2), host.dp(8), host.dp(2));
        GradientDrawable pillBg = new GradientDrawable();
        pillBg.setColor(accent ? (host.isDarkTheme ? Color.parseColor("#1F3F2B") : Color.parseColor("#DCF2E3")) : host.cCard);
        pillBg.setCornerRadius(host.dp(999));
        pill.setBackground(pillBg);
        top.addView(pill);

        row.addView(top);

        TextView sub = new TextView(host);
        sub.setText(detail);
        sub.setTextColor(host.cMuted);
        sub.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
        sub.setSingleLine(true);
        sub.setEllipsize(android.text.TextUtils.TruncateAt.END);
        sub.setPadding(0, host.dp(4), 0, 0);
        row.addView(sub);

        if (quote != null && !quote.isEmpty()) {
            LinearLayout quoteRow = new LinearLayout(host);
            quoteRow.setOrientation(LinearLayout.HORIZONTAL);
            quoteRow.setGravity(Gravity.CENTER_VERTICAL);
            LinearLayout.LayoutParams qrLp = new LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
            qrLp.topMargin = host.dp(5);

            View bar = new View(host);
            bar.setBackgroundColor(accent ? host.cOk : host.cBorder);
            LinearLayout.LayoutParams barLp = new LinearLayout.LayoutParams(host.dp(2), host.dp(13));
            barLp.rightMargin = host.dp(6);
            quoteRow.addView(bar, barLp);

            TextView qt = new TextView(host);
            qt.setText("“" + quote + "”");
            qt.setTextColor(host.cMuted);
            qt.setAlpha(0.9f);
            qt.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12f);
            qt.setSingleLine(true);
            qt.setEllipsize(TextUtils.TruncateAt.END);
            quoteRow.addView(qt, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

            row.addView(quoteRow, qrLp);
        }
        return row;
    }
}
