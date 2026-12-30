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
import android.widget.Switch;
import android.widget.TextView;
import cn.legadobox.companion.charge.ChargeMonitorPrefs;
import cn.legadobox.companion.charge.ChargeMonitorService;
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

final class MainDeviceActionsController {
    final MainActivity host;

    MainDeviceActionsController(MainActivity host) {
        this.host = host;
    }

    void showHubMenu(View anchor) {
        if (host.rootContainer == null || host.popoverOpen) return;
        beginPopover();
        int ripple = host.isDarkTheme ? 0x22FFFFFF : 0x120F172A;
        LayoutModeIconView layout = new LayoutModeIconView(host);
        layout.setMode(host.shelfLayoutMode, host.cInk);
        host.popoverCard.addView(makePopoverActionRow(layout, host.shelfLayoutMode ? "切换为列表" : "切换为网格",
                host.cInk, ripple, v -> dismissPopoverMenu(host::switchHubLayout)));
        UpdateIconView update = new UpdateIconView(host);
        update.setIconColor(host.cInk);
        LinearLayout row = makePopoverActionRow(update, "更新中心", host.cInk, ripple,
                v -> dismissPopoverMenu(host::showBatchUpdateDialog));
        if (host.hubUpdateDot.getVisibility() == View.VISIBLE) {
            View dot = new View(host);
            dot.setBackground(host.makeRoundedBg(0xFFEF4444, Color.TRANSPARENT, host.dp(4)));
            LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(host.dp(8), host.dp(8));
            lp.setMarginStart(host.dp(8));
            row.addView(dot, lp);
        }
        host.popoverCard.addView(row);

        MenuIconView bell = new MenuIconView(host);
        bell.configure(MenuIconView.Kind.BELL, host.cInk);
        LinearLayout chargeRow = makePopoverActionRow(bell, "充满电提醒", host.cInk, ripple,
                v -> dismissPopoverMenu(this::showChargeMonitorSheet));
        if (ChargeMonitorPrefs.isActive(host)) {
            View dot = new View(host);
            dot.setBackground(host.makeRoundedBg(0xFF10B981, Color.TRANSPARENT, host.dp(4)));
            LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(host.dp(8), host.dp(8));
            lp.setMarginStart(host.dp(8));
            chargeRow.addView(dot, lp);
        } else if (ChargeMonitorPrefs.isEnabled(host)) {
            TextView badge = new TextView(host);
            badge.setText(ChargeMonitorPrefs.getThreshold(host) + "%");
            badge.setTextColor(host.isDarkTheme ? 0xFF9CA3AF : 0xFF6B7280);
            badge.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11.5f);
            LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT);
            lp.setMarginStart(host.dp(8));
            chargeRow.addView(badge, lp);
        }
        host.popoverCard.addView(chargeRow);
        presentPopover(anchor);
    }

    void beginPopover() {
        final boolean dark = host.isDarkTheme;
        final int cardBg = dark ? 0xE0181D26 : 0xEBFFFFFF;
        final int borderCol = dark ? 0x29FFFFFF : 0xD9FFFFFF;

        host.popoverOverlay = new FrameLayout(host);
        View scrim = new View(host);
        scrim.setBackgroundColor(dark ? 0x26000000 : 0x0A0F172A);
        scrim.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                dismissPopoverMenu(null);
            }
        });
        host.popoverOverlay.addView(scrim, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));

        host.popoverCard = new LinearLayout(host);
        host.popoverCard.setOrientation(LinearLayout.VERTICAL);
        host.popoverCard.setPadding(host.dp(6), host.dp(6), host.dp(6), host.dp(6));
        host.popoverCard.setElevation(host.dp(14));
        GradientDrawable cardBgDraw = new GradientDrawable();
        cardBgDraw.setColor(cardBg);
        cardBgDraw.setStroke(host.dp(1), borderCol);
        cardBgDraw.setCornerRadius(host.dp(18));
        host.popoverCard.setBackground(cardBgDraw);
    }

    void showDevicePopoverMenu(final View anchorView, final DiscoveredDevice onlineDev, final BoundDevice bound) {
        if (host.rootContainer == null || anchorView == null) return;
        if (host.popoverOpen && host.popoverOverlay != null) {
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
        beginPopover();
        final int inkCol = host.cInk;
        final int sepCol = host.isDarkTheme ? 0x16FFFFFF : 0x100F172A;
        final int dangerCol = host.isDarkTheme ? 0xFFF87171 : 0xFFDC2626;
        final int rippleCol = host.isDarkTheme ? 0x22FFFFFF : 0x120F172A;
        host.popoverCard.addView(makePopoverActionRow(MenuIconView.Kind.INFO, "设备详情", inkCol, rippleCol,
                v -> dismissPopoverMenu(() -> host.openKindle3DInspect(devId, onlineDev, bound,
                        host.activeSilhouetteViews.get(devId)))));
        if (host.hubCardSlots.containsKey(devId) && !devId.equals(host.renderedExpandedDeviceId)) {
            LayoutModeIconView layout = new LayoutModeIconView(host);
            layout.setMode(true, host.cInk);
            host.popoverCard.addView(makePopoverActionRow(layout, "展开卡片", inkCol, rippleCol,
                    v -> dismissPopoverMenu(() -> host.expandHubDeviceCard(devId))));
        }
        host.popoverCard.addView(makePopoverActionRow(MenuIconView.Kind.RENAME, "修改备注", inkCol, rippleCol, new View.OnClickListener() {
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

        host.popoverCard.addView(makePopoverActionRow(MenuIconView.Kind.PALETTE, "修改配色", inkCol, rippleCol, new View.OnClickListener() {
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

        final List<BoundDevice> allSaved = host.store.list();
        if (bound != null && allSaved.size() >= 2) {
            final boolean isDef = devId.equals(host.store.getDefaultDeviceId());
            host.popoverCard.addView(makePopoverActionRow(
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
                                    host.store.setDefaultDeviceId(isDef ? "" : devId);
                                    host.expandedHubDeviceId = "";
                                    if (host.spotlightOpen) {
                                        host.dismissShelfSpotlightImmediate();
                                    }
                                    host.renderHubList();
                                    host.toast(isDef ? "已取消默认设备" : ("已设「" + dispName + "」为默认设备"));
                                }
                            });
                        }
                    }
            ));
        }

        if (onlineDev != null) {
            host.popoverCard.addView(makePopoverActionRow(MenuIconView.Kind.LOCK, "锁屏休眠", inkCol, rippleCol, new View.OnClickListener() {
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

        final boolean monitoringThis = !devId.isEmpty()
                && ChargeMonitorPrefs.isActive(host)
                && devId.equals(ChargeMonitorPrefs.getDeviceId(host));
        final boolean canQuickStartCharge = !monitoringThis
                && onlineDev != null
                && bound != null
                && onlineDev.batteryCharging
                && ChargeMonitorPrefs.isEnabled(host)
                && (onlineDev.batteryLevel < 0 || onlineDev.batteryLevel < ChargeMonitorPrefs.getThreshold(host));
        if (monitoringThis) {
            host.popoverCard.addView(makePopoverActionRow(MenuIconView.Kind.BELL, "停止充电提醒", inkCol, rippleCol,
                    v -> dismissPopoverMenu(() -> {
                        ChargeMonitorService.stop(host, true);
                        host.toast("已停止充电提醒");
                    })));
        } else if (canQuickStartCharge) {
            host.popoverCard.addView(makePopoverActionRow(MenuIconView.Kind.BELL, "开始充电提醒", inkCol, rippleCol,
                    v -> dismissPopoverMenu(() -> {
                        Runnable startTask = () -> {
                            String token = bound.clientToken != null ? bound.clientToken : "";
                            ChargeMonitorService.startForDevice(
                                    host, onlineDev.deviceId, onlineDev.displayName(),
                                    onlineDev.ip, onlineDev.port, token, onlineDev.batteryLevel);
                            host.toast("已开始监测「" + dispName + "」充电");
                        };
                        if (host.hasNotificationPermission()) {
                            startTask.run();
                        } else {
                            host.requestNotificationPermission(startTask);
                        }
                    })));
        }

        if (onlineDev != null || bound != null) {
            View sep = new View(host);
            sep.setBackgroundColor(sepCol);
            LinearLayout.LayoutParams sLp = new LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT, host.dp(1));
            sLp.setMargins(host.dp(8), host.dp(4), host.dp(8), host.dp(4));
            host.popoverCard.addView(sep, sLp);
        }

        if (onlineDev != null) {
            host.popoverCard.addView(makePopoverActionRow(MenuIconView.Kind.POWER, "关闭服务", dangerCol, rippleCol, new View.OnClickListener() {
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
            host.popoverCard.addView(makePopoverActionRow(MenuIconView.Kind.TRASH, "移除设备", dangerCol, rippleCol, new View.OnClickListener() {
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

        presentPopover(anchorView);
    }

    void presentPopover(View anchorView) {
        int popW = host.dp(192);
        host.popoverCard.measure(
                View.MeasureSpec.makeMeasureSpec(popW, View.MeasureSpec.EXACTLY),
                View.MeasureSpec.makeMeasureSpec(0, View.MeasureSpec.UNSPECIFIED)
        );
        int popH = host.popoverCard.getMeasuredHeight();

        int[] anchorLoc = new int[2];
        int[] rootLoc = new int[2];
        anchorView.getLocationInWindow(anchorLoc);
        host.rootContainer.getLocationInWindow(rootLoc);
        int rootW = host.rootContainer.getWidth();
        int rootH = host.rootContainer.getHeight();

        int anchorLeft = anchorLoc[0] - rootLoc[0];
        int anchorTop = anchorLoc[1] - rootLoc[1];
        int anchorRight = anchorLeft + anchorView.getWidth();
        int anchorBottom = anchorTop + anchorView.getHeight();

        int left = anchorRight - popW;
        int minLeft = host.insetLeftPx + host.dp(12);
        int maxLeft = Math.max(minLeft, rootW - host.insetRightPx - host.dp(12) - popW);
        left = Math.max(minLeft, Math.min(left, maxLeft));

        int minTop = host.insetTopPx + host.dp(8);
        int maxBottom = rootH - Math.max(host.insetBottomPx, host.imeBottomPx) - host.dp(14);
        int spaceBelow = maxBottom - (anchorBottom + host.dp(6));
        int spaceAbove = (anchorTop - host.dp(6)) - minTop;
        boolean showAbove = spaceBelow < popH && spaceAbove > spaceBelow;
        int top = showAbove
                ? Math.max(minTop, anchorTop - host.dp(6) - popH)
                : Math.min(anchorBottom + host.dp(6), Math.max(minTop, maxBottom - popH));

        FrameLayout.LayoutParams pLp = new FrameLayout.LayoutParams(popW, ViewGroup.LayoutParams.WRAP_CONTENT);
        pLp.leftMargin = left;
        pLp.topMargin = top;
        host.popoverOverlay.addView(host.popoverCard, pLp);

        host.rootContainer.addView(host.popoverOverlay, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));
        if (host.toastHost != null) {
            host.toastHost.bringToFront();
        }

        host.popoverOpen = true;
        host.popoverCard.setPivotX(Math.max(0f, Math.min(popW, anchorRight - left)));
        host.popoverCard.setPivotY(showAbove ? popH : 0f);
        host.popoverCard.setAlpha(0f);
        host.popoverCard.setScaleX(0.90f);
        host.popoverCard.setScaleY(0.90f);
        host.popoverCard.animate()
                .alpha(1f)
                .scaleX(1f)
                .scaleY(1f)
                .setDuration(160L)
                .setInterpolator(new DecelerateInterpolator(2.2f))
                .start();
    }

    void dismissPopoverMenu(final Runnable afterAction) {
        if (!host.popoverOpen || host.popoverOverlay == null || host.popoverCard == null) {
            if (afterAction != null) afterAction.run();
            return;
        }
        host.popoverOpen = false;
        final FrameLayout overlayRef = host.popoverOverlay;
        final LinearLayout cardRef = host.popoverCard;
        host.popoverOverlay = null;
        host.popoverCard = null;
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
                        if (host.rootContainer != null) host.rootContainer.removeView(overlayRef);
                        if (afterAction != null) afterAction.run();
                    }
                })
                .start();
    }

    View makePopoverActionRow(
            MenuIconView.Kind iconKind,
            String title,
            int titleColor,
            int rippleColor,
            View.OnClickListener onClick
    ) {
        MenuIconView iv = new MenuIconView(host);
        iv.configure(iconKind, titleColor);
        return makePopoverActionRow(iv, title, titleColor, rippleColor, onClick);
    }

    LinearLayout makePopoverActionRow(View icon, String title, int titleColor, int rippleColor,
                                               View.OnClickListener onClick) {
        LinearLayout row = new LinearLayout(host);
        row.setOrientation(LinearLayout.HORIZONTAL);
        row.setGravity(Gravity.CENTER_VERTICAL);
        row.setPadding(host.dp(12), host.dp(0), host.dp(12), host.dp(0));
        row.setBackground(host.makeRippleRoundedBg(Color.TRANSPARENT, Color.TRANSPARENT, rippleColor, host.dp(10)));
        row.setOnClickListener(onClick);
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, host.dp(42));
        row.setLayoutParams(lp);

        LinearLayout.LayoutParams iLp = new LinearLayout.LayoutParams(host.dp(17), host.dp(17));
        iLp.setMarginEnd(host.dp(10));
        row.addView(icon, iLp);

        TextView tv = new TextView(host);
        tv.setText(title);
        tv.setTextColor(titleColor);
        tv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 14);
        tv.setTypeface(Typeface.DEFAULT_BOLD);
        tv.setSingleLine(true);
        row.addView(tv);
        return row;
    }

    void showShellColorDialog(final DiscoveredDevice onlineDev, final BoundDevice bound) {
        final String devId = onlineDev != null
                ? onlineDev.deviceId
                : (bound != null ? bound.deviceId : "");
        if (devId.isEmpty()) return;
        final String family = onlineDev != null ? onlineDev.modelFamily : (bound != null ? bound.modelFamily : "");
        final String code = onlineDev != null ? onlineDev.modelCode : (bound != null ? bound.modelCode : "");
        final String model = onlineDev != null ? onlineDev.model : (bound != null ? bound.model : "");
        final String profileId = KindleShellPalette.resolveProfileId(family, code, model);
        final List<ShellColor> colors = KindleShellPalette.colorsForProfile(profileId);
        final String currentId = host.resolveDeviceShellColorId(devId);
        final ShellColor resolved = KindleShellPalette.resolveColor(profileId, currentId);

        final boolean dark = host.activeBarDark;
        final int inkCol = dark ? Color.parseColor("#F3F4F6") : Color.parseColor("#111827");
        final int mutedCol = dark ? Color.parseColor("#9CA3AF") : Color.parseColor("#6B7280");
        final int rowBg = dark ? Color.parseColor("#1F232B") : Color.parseColor("#F6F7F9");
        final int borderCol = dark ? 0x1EFFFFFF : 0x120F172A;
        final int rippleCol = dark ? 0x26FFFFFF : 0x140F172A;
        final int okCol = dark ? Color.parseColor("#22C55E") : Color.parseColor("#16A34A");

        LinearLayout list = new LinearLayout(host);
        list.setOrientation(LinearLayout.VERTICAL);

        for (int i = 0; i < colors.size(); i++) {
            final ShellColor c = colors.get(i);
            final boolean isSel = c.id.equalsIgnoreCase(resolved.id);

            LinearLayout row = new LinearLayout(host);
            row.setOrientation(LinearLayout.HORIZONTAL);
            row.setGravity(Gravity.CENTER_VERTICAL);
            row.setPadding(host.dp(12), host.dp(11), host.dp(12), host.dp(11));
            row.setBackground(host.makeRippleRoundedBg(rowBg, isSel ? okCol : borderCol, rippleCol, host.dp(13)));
            LinearLayout.LayoutParams rLp = new LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
            if (i < colors.size() - 1) rLp.bottomMargin = host.dp(8);
            row.setLayoutParams(rLp);

            View swatch = new View(host);
            GradientDrawable swBg = new GradientDrawable(
                    GradientDrawable.Orientation.TL_BR, new int[]{c.hi, c.mid, c.lo});
            swBg.setShape(GradientDrawable.OVAL);
            swBg.setStroke(host.dp(1), dark ? 0x40FFFFFF : 0x260F172A);
            swatch.setBackground(swBg);
            LinearLayout.LayoutParams swLp = new LinearLayout.LayoutParams(host.dp(24), host.dp(24));
            swLp.setMarginEnd(host.dp(12));
            row.addView(swatch, swLp);

            TextView nameTv = new TextView(host);
            nameTv.setText(c.name);
            nameTv.setTextColor(inkCol);
            nameTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 14);
            nameTv.setTypeface(Typeface.DEFAULT_BOLD);
            row.addView(nameTv, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

            if (isSel) {
                TextView curTv = new TextView(host);
                curTv.setText("当前");
                curTv.setTextColor(okCol);
                curTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11.5f);
                curTv.setTypeface(Typeface.DEFAULT_BOLD);
                row.addView(curTv);
            }

            row.setOnClickListener(new View.OnClickListener() {
                @Override
                public void onClick(View v) {
                    host.sessionShellColors.put(devId, c.id);
                    host.pendingWebColorSync.put(devId, c.id);
                    host.store.updateShellColor(devId, c.id);
                    dismissModernModalSheet(new Runnable() {
                        @Override
                        public void run() {
                            host.renderHubList();
                            host.toastOk("已切换配色：" + c.name);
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

    void showChargeMonitorSheet() {
        final boolean dark = host.activeBarDark;
        final int inkCol = dark ? Color.parseColor("#F3F4F6") : Color.parseColor("#111827");
        final int mutedCol = dark ? Color.parseColor("#9CA3AF") : Color.parseColor("#6B7280");
        final int cardBg = dark ? 0x16FFFFFF : 0x0A0F172A;
        final int selBg = dark ? Color.parseColor("#F3F4F6") : Color.parseColor("#111827");
        final int selText = dark ? Color.parseColor("#111827") : Color.WHITE;
        final int ripple = dark ? 0x26FFFFFF : 0x140F172A;

        final Runnable[] refreshHolder = new Runnable[1];
        final ChargeMonitorPrefs.Listener stateListener = new ChargeMonitorPrefs.Listener() {
            @Override
            public void onChargeMonitorStateChanged() {
                if (refreshHolder[0] != null) refreshHolder[0].run();
            }
        };

        LinearLayout body = new LinearLayout(host) {
            @Override
            protected void onDetachedFromWindow() {
                ChargeMonitorPrefs.removeListener(stateListener);
                super.onDetachedFromWindow();
            }
        };
        body.setOrientation(LinearLayout.VERTICAL);

        // 1. Toggle row
        LinearLayout toggleRow = new LinearLayout(host);
        toggleRow.setOrientation(LinearLayout.HORIZONTAL);
        toggleRow.setGravity(Gravity.CENTER_VERTICAL);
        toggleRow.setBackground(host.makeRoundedBg(cardBg, Color.TRANSPARENT, host.dp(16)));
        toggleRow.setPadding(host.dp(14), host.dp(12), host.dp(12), host.dp(12));

        LinearLayout toggleText = new LinearLayout(host);
        toggleText.setOrientation(LinearLayout.VERTICAL);
        TextView toggleTitle = new TextView(host);
        toggleTitle.setText("开启充满电提醒");
        toggleTitle.setTextColor(inkCol);
        toggleTitle.setTextSize(TypedValue.COMPLEX_UNIT_SP, 14.5f);
        toggleTitle.setTypeface(Typeface.DEFAULT_BOLD);
        TextView toggleSub = new TextView(host);
        toggleSub.setText("仅在检测到已绑定 Kindle 充电时启动");
        toggleSub.setTextColor(mutedCol);
        toggleSub.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12);
        toggleSub.setPadding(0, host.dp(2), 0, 0);
        toggleText.addView(toggleTitle);
        toggleText.addView(toggleSub);
        toggleRow.addView(toggleText, new LinearLayout.LayoutParams(
                0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        final Switch enableSwitch = new Switch(host);
        enableSwitch.setChecked(ChargeMonitorPrefs.isEnabled(host));
        final boolean[] suppressSwitchEvent = {false};
        enableSwitch.setOnCheckedChangeListener((buttonView, isChecked) -> {
            if (suppressSwitchEvent[0]) return;
            if (isChecked) {
                if (!host.hasNotificationPermission()) {
                    suppressSwitchEvent[0] = true;
                    enableSwitch.setChecked(false);
                    suppressSwitchEvent[0] = false;
                    host.requestNotificationPermission(() -> {
                        ChargeMonitorPrefs.setEnabled(host, true);
                        host.checkAutoStartChargeMonitorAll();
                        if (refreshHolder[0] != null) refreshHolder[0].run();
                    });
                    return;
                }
                ChargeMonitorPrefs.setEnabled(host, true);
                host.checkAutoStartChargeMonitorAll();
            } else {
                ChargeMonitorPrefs.setEnabled(host, false);
                ChargeMonitorService.stop(host, false);
            }
            if (refreshHolder[0] != null) refreshHolder[0].run();
        });
        toggleRow.setOnClickListener(v -> enableSwitch.toggle());
        toggleRow.addView(enableSwitch, new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT));
        body.addView(toggleRow, new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));

        // 2. Threshold chips
        TextView thrLabel = new TextView(host);
        thrLabel.setText("提醒阈值");
        thrLabel.setTextColor(mutedCol);
        thrLabel.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
        thrLabel.setTypeface(Typeface.DEFAULT_BOLD);
        thrLabel.setPadding(host.dp(4), host.dp(16), host.dp(4), host.dp(8));
        body.addView(thrLabel);

        LinearLayout chipRow = new LinearLayout(host);
        chipRow.setOrientation(LinearLayout.HORIZONTAL);
        chipRow.setGravity(Gravity.CENTER_VERTICAL);
        final int[] options = ChargeMonitorPrefs.THRESHOLD_OPTIONS;
        final TextView[] chipViews = new TextView[options.length];
        for (int i = 0; i < options.length; i++) {
            final int val = options[i];
            TextView chip = makeSheetChipButton(val + "%", cardBg, 0, inkCol, ripple, host.dp(12));
            chip.setGravity(Gravity.CENTER);
            chip.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13);
            chip.setOnClickListener(v -> {
                int prevThr = ChargeMonitorPrefs.getThreshold(host);
                ChargeMonitorPrefs.setThreshold(host, val);
                if (ChargeMonitorPrefs.isActive(host)) {
                    ChargeMonitorService.refreshConfig(host);
                } else if (ChargeMonitorPrefs.isEnabled(host) && val > prevThr) {
                    List<DiscoveredDevice> snapshot;
                    synchronized (host.onlineMap) {
                        snapshot = new ArrayList<>(host.onlineMap.values());
                    }
                    for (DiscoveredDevice d : snapshot) {
                        int supLvl = ChargeMonitorPrefs.getSuppressedLevel(host, d.deviceId);
                        if (supLvl >= 0 && val > supLvl) {
                            ChargeMonitorPrefs.clearSuppressed(host, d.deviceId);
                        }
                    }
                    host.checkAutoStartChargeMonitorAll();
                }
                if (refreshHolder[0] != null) refreshHolder[0].run();
            });
            chipViews[i] = chip;
            LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(0, host.dp(38), 1f);
            if (i < options.length - 1) lp.setMarginEnd(host.dp(6));
            chipRow.addView(chip, lp);
        }
        body.addView(chipRow, new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));

        TextView hintTv = new TextView(host);
        hintTv.setText("系统上报已充满（Full）时也会提前提醒");
        hintTv.setTextColor(mutedCol);
        hintTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11.5f);
        hintTv.setPadding(host.dp(4), host.dp(8), host.dp(4), 0);
        body.addView(hintTv);

        // 3. Dynamic status card (only shown when active or charging candidate exists)
        final LinearLayout statusCard = new LinearLayout(host);
        statusCard.setOrientation(LinearLayout.HORIZONTAL);
        statusCard.setGravity(Gravity.CENTER_VERTICAL);
        statusCard.setBackground(host.makeRoundedBg(cardBg, Color.TRANSPARENT, host.dp(16)));
        statusCard.setPadding(host.dp(14), host.dp(10), host.dp(10), host.dp(10));
        LinearLayout.LayoutParams statusLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        statusLp.topMargin = host.dp(14);

        final View statusDot = new View(host);
        statusDot.setBackground(host.makeRoundedBg(0xFF10B981, Color.TRANSPARENT, host.dp(4)));
        LinearLayout.LayoutParams dotLp = new LinearLayout.LayoutParams(host.dp(8), host.dp(8));
        dotLp.setMarginEnd(host.dp(8));
        statusCard.addView(statusDot, dotLp);

        final TextView statusText = new TextView(host);
        statusText.setTextColor(inkCol);
        statusText.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
        statusText.setMaxLines(2);
        statusText.setEllipsize(TextUtils.TruncateAt.END);
        statusCard.addView(statusText, new LinearLayout.LayoutParams(
                0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        final TextView statusActionBtn = makeSheetChipButton(
                "停止", dark ? 0x26FFFFFF : 0x140F172A, 0, inkCol, ripple, host.dp(10));
        statusActionBtn.setPadding(host.dp(12), host.dp(6), host.dp(12), host.dp(6));
        statusActionBtn.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12);
        LinearLayout.LayoutParams actLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        actLp.setMarginStart(host.dp(8));
        statusCard.addView(statusActionBtn, actLp);
        body.addView(statusCard, statusLp);

        refreshHolder[0] = () -> {
            boolean enabled = ChargeMonitorPrefs.isEnabled(host);
            int curThr = ChargeMonitorPrefs.getThreshold(host);
            if (enableSwitch.isChecked() != enabled) {
                suppressSwitchEvent[0] = true;
                enableSwitch.setChecked(enabled);
                suppressSwitchEvent[0] = false;
            }
            for (int i = 0; i < options.length; i++) {
                boolean selected = options[i] == curThr;
                chipViews[i].setBackground(host.makeRippleRoundedBg(
                        selected ? selBg : cardBg, Color.TRANSPARENT, ripple, host.dp(12)));
                chipViews[i].setTextColor(selected ? selText : inkCol);
            }

            if (ChargeMonitorPrefs.isActive(host)) {
                String name = ChargeMonitorPrefs.getDeviceName(host);
                int lvl = ChargeMonitorPrefs.getLastLevel(host);
                String lvlStr = lvl >= 0 ? (lvl + "% → ") : "";
                statusDot.setVisibility(View.VISIBLE);
                statusText.setText("正在监测 " + name + " · " + lvlStr + curThr + "%");
                statusActionBtn.setText("停止");
                statusActionBtn.setOnClickListener(v -> {
                    ChargeMonitorService.stop(host, true);
                    host.toast("已停止充电提醒");
                });
                statusCard.setVisibility(View.VISIBLE);
            } else if (enabled) {
                DiscoveredDevice cand = null;
                BoundDevice candBound = null;
                List<DiscoveredDevice> snapshot;
                synchronized (host.onlineMap) {
                    snapshot = new ArrayList<>(host.onlineMap.values());
                }
                for (DiscoveredDevice d : snapshot) {
                    if (!d.batteryCharging) continue;
                    if (d.batteryLevel >= 0 && d.batteryLevel >= curThr) continue;
                    BoundDevice b = host.store.findById(d.deviceId);
                    if (b != null) {
                        cand = d;
                        candBound = b;
                        break;
                    }
                }
                if (cand != null) {
                    final DiscoveredDevice targetDev = cand;
                    final BoundDevice targetBound = candBound;
                    String lvlStr = targetDev.batteryLevel >= 0 ? ("（" + targetDev.batteryLevel + "%）") : "";
                    statusDot.setVisibility(View.GONE);
                    statusText.setText(targetDev.displayName() + " 正在充电" + lvlStr);
                    statusActionBtn.setText("开始监测");
                    statusActionBtn.setOnClickListener(v -> {
                        Runnable startTask = () -> {
                            String token = targetBound.clientToken != null ? targetBound.clientToken : "";
                            ChargeMonitorService.startForDevice(
                                    host, targetDev.deviceId, targetDev.displayName(),
                                    targetDev.ip, targetDev.port, token, targetDev.batteryLevel);
                            host.toast("已开始监测「" + targetDev.displayName() + "」充电");
                        };
                        if (host.hasNotificationPermission()) {
                            startTask.run();
                        } else {
                            host.requestNotificationPermission(startTask);
                        }
                    });
                    statusCard.setVisibility(View.VISIBLE);
                } else {
                    statusCard.setVisibility(View.GONE);
                }
            } else {
                statusCard.setVisibility(View.GONE);
            }
        };

        ChargeMonitorPrefs.addListener(stateListener);
        refreshHolder[0].run();

        showModernModalSheet(
                "充满电提醒",
                "插电时自动后台监测，达到设定电量后发通知并停服",
                body,
                null,
                false,
                null,
                "关闭",
                v -> {
                    ChargeMonitorPrefs.removeListener(stateListener);
                    dismissModernModalSheet(null);
                },
                null,
                true
        );
    }

    void showRenameDeviceSheet(final DiscoveredDevice onlineDev, final BoundDevice bound) {
        final boolean dark = host.activeBarDark;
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

    void applyDeviceRename(final DiscoveredDevice onlineDev, final BoundDevice bound, final String nextAlias) {
        if (onlineDev == null) {
            if (bound != null) {
                host.lastRenameAtMs = System.currentTimeMillis();
                host.store.updateAlias(bound.deviceId, nextAlias);
                host.renderHubList();
                host.toast("已更新本地名称");
            }
            return;
        }
        final BoundDevice b = bound != null ? bound : host.store.findById(onlineDev.deviceId);
        final String token = b != null ? b.clientToken : "";
        host.bgExecutor.submit(new Runnable() {
            @Override
            public void run() {
                final ActionResult res = KindleBoxApi.updateDeviceAlias(onlineDev.ip, onlineDev.port, token, nextAlias);
                host.runOnUiThread(new Runnable() {
                    @Override
                    public void run() {
                        if (res.needsAuth) {
                            showPinVerifyDialog(onlineDev, new Runnable() {
                                @Override
                                public void run() {
                                    applyDeviceRename(onlineDev, host.store.findById(onlineDev.deviceId), nextAlias);
                                }
                            });
                            return;
                        }
                        if (!res.ok) {
                            host.toast(res.error);
                            return;
                        }
                        host.lastRenameAtMs = System.currentTimeMillis();
                        onlineDev.deviceAlias = nextAlias;
                        if (nextAlias.isEmpty() && !res.deviceName.isEmpty()) {
                            onlineDev.deviceName = res.deviceName;
                        }
                        synchronized (host.onlineMap) {
                            DiscoveredDevice inMap = host.onlineMap.get(onlineDev.deviceId);
                            if (inMap != null) {
                                inMap.deviceAlias = nextAlias;
                                if (nextAlias.isEmpty() && !res.deviceName.isEmpty()) {
                                    inMap.deviceName = res.deviceName;
                                }
                            }
                        }
                        host.store.updateAlias(onlineDev.deviceId, nextAlias);
                        host.renderHubList();
                        host.toast(nextAlias.isEmpty() ? "已恢复默认设备名" : "设备名称已更新");
                    }
                });
            }
        });
    }

    void triggerRemoteDeviceLock(final DiscoveredDevice dev) {
        final BoundDevice b = host.store.findById(dev.deviceId);
        final String token = b != null ? b.clientToken : "";
        host.bgExecutor.submit(new Runnable() {
            @Override
            public void run() {
                final ActionResult res = KindleBoxApi.lockDevice(dev.ip, dev.port, token);
                host.runOnUiThread(new Runnable() {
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
                        host.toast(res.ok ? "已触发锁屏休眠" : res.error);
                    }
                });
            }
        });
    }

    void confirmShutdownDevice(final DiscoveredDevice dev) {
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

    void executeRemoteShutdown(final DiscoveredDevice dev) {
        final BoundDevice b = host.store.findById(dev.deviceId);
        final String token = b != null ? b.clientToken : "";
        host.bgExecutor.submit(new Runnable() {
            @Override
            public void run() {
                final ActionResult res = KindleBoxApi.shutdownService(dev.ip, dev.port, token);
                host.runOnUiThread(new Runnable() {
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
                            host.toast(res.error);
                            return;
                        }
                        synchronized (host.onlineMap) {
                            host.onlineMap.remove(dev.deviceId);
                        }
                        host.renderHubList();
                        host.toast("已关闭服务");
                    }
                });
            }
        });
    }

    TextView makeSheetChipButton(
            String text,
            int bgColor,
            int borderColor,
            int textColor,
            int rippleColor,
            int radiusPx
    ) {
        TextView tv = new TextView(host);
        tv.setText(text);
        tv.setTextColor(textColor);
        tv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12);
        tv.setTypeface(Typeface.DEFAULT_BOLD);
        GradientDrawable bg = new GradientDrawable();
        bg.setColor(bgColor);
        if (borderColor != 0) bg.setStroke(host.dp(1), borderColor);
        bg.setCornerRadius(radiusPx);
        GradientDrawable mask = new GradientDrawable();
        mask.setColor(Color.WHITE);
        mask.setCornerRadius(radiusPx);
        tv.setBackground(new RippleDrawable(ColorStateList.valueOf(rippleColor), bg, mask));
        return tv;
    }

    void openQrScannerWithPermission() {
        if (host.checkSelfPermission(Manifest.permission.CAMERA) == PackageManager.PERMISSION_GRANTED) {
            launchQrScanner();
        } else {
            host.awaitingInternalActivityResult = true;
            host.requestPermissions(new String[]{Manifest.permission.CAMERA}, host.REQ_CAMERA_PERM);
        }
    }

    void launchQrScanner() {
        try {
            host.awaitingInternalActivityResult = true;
            host.startActivityForResult(new Intent(host, QrScanActivity.class), host.REQ_SCAN_QR);
        } catch (Exception e) {
            host.awaitingInternalActivityResult = false;
            host.toastErr("无法打开扫码界面");
        }
    }

    void handleScannedQr(String rawQr) {
        final QrPayload qr = QrPayload.parseQrUrl(rawQr);
        if (qr == null) {
            host.toast("无法识别的二维码");
            return;
        }
        host.toast("正在连接 " + qr.host + "…");
        host.bgExecutor.submit(new Runnable() {
            @Override
            public void run() {
                DiscoveredDevice probed;
                try {
                    probed = KindleBoxApi.probeUserAddress(qr.host, qr.port);
                } catch (final Exception e) {
                    host.runOnUiThread(new Runnable() {
                        @Override
                        public void run() {
                            host.showToast(KindleBoxApi.infoFailureMessage(e), "warn", 4000L);
                        }
                    });
                    return;
                }
                final DiscoveredDevice dev = probed;
                host.removedDeviceIds.remove(dev.deviceId);
                host.rememberConnection(dev);

                if (!qr.pairCode.isEmpty()) {
                    final BindResult res = KindleBoxApi.pairWithCode(
                            qr.host, qr.port, qr.pairCode, host.resolvePhoneDeviceName(), host.store.getOrCreateClientKey());
                    if (res.ok) {
                        host.store.saveClientToken(dev.deviceId, res.clientToken, dev);
                        host.runOnUiThread(new Runnable() {
                            @Override
                            public void run() {
                                host.toastOk("已绑定「" + dev.displayName() + "」");
                                if (host.webContainer != null && host.webContainer.getVisibility() == View.VISIBLE) {
                                    host.showHubView();
                                } else {
                                    host.renderHubList();
                                }
                            }
                        });
                        return;
                    }
                    host.runOnUiThread(new Runnable() {
                        @Override
                        public void run() {
                            host.toastErr(res.error);
                            showPinVerifyDialog(dev, null);
                        }
                    });
                    return;
                }

                BoundDevice existing = host.store.findById(dev.deviceId);
                final String existingTok = existing != null ? existing.clientToken : "";
                final AuthCheckResult auth = KindleBoxApi.checkUserConnection(
                        dev, existingTok, host.resolvePhoneDeviceName(), host.store.getOrCreateClientKey(), true);
                host.runOnUiThread(new Runnable() {
                    @Override
                    public void run() {
                        if (host.hubDisposed || host.isFinishing()) return;
                        if (!auth.reachable) {
                            host.reportConnectionFailure(dev, auth);
                            return;
                        }
                        if (!auth.requirePin || auth.authenticated) {
                            host.store.upsertDiscovered(dev, true);
                            host.toastOk("已添加设备「" + dev.displayName() + "」");
                            if (host.webContainer != null && host.webContainer.getVisibility() == View.VISIBLE) {
                                host.showHubView();
                            } else {
                                host.renderHubList();
                            }
                        } else {
                            showPinVerifyDialog(dev, null);
                        }
                    }
                });
            }
        });
    }

    void showPinVerifyDialog(final DiscoveredDevice dev, final Runnable onBound) {
        final boolean dark = host.activeBarDark;
        final int errCol = dark ? Color.parseColor("#F87171") : Color.parseColor("#DC2626");
        final int normalFill = dark ? Color.parseColor("#1A1D24") : Color.parseColor("#F7F8FA");
        final int focusFill = dark ? Color.parseColor("#20242D") : Color.WHITE;
        final int normalStroke = dark ? 0x1FFFFFFF : 0x160F172A;
        final int focusStroke = dark ? Color.parseColor("#F3F4F6") : Color.parseColor("#111827");
        final int errFill = dark ? Color.parseColor("#24181A") : Color.parseColor("#FEF2F2");
        final int inkColor = dark ? Color.parseColor("#F3F4F6") : Color.parseColor("#111827");

        LinearLayout wrap = new LinearLayout(host);
        wrap.setOrientation(LinearLayout.VERTICAL);
        wrap.setGravity(Gravity.CENTER_HORIZONTAL);

        final int pinRowW = host.dp(52) * 4 + host.dp(10) * 3;
        final int pinRowH = host.dp(60);

        final FrameLayout pinBoxHost = new FrameLayout(host);
        pinBoxHost.setClickable(true);
        LinearLayout boxesRow = new LinearLayout(host);
        boxesRow.setOrientation(LinearLayout.HORIZONTAL);
        boxesRow.setGravity(Gravity.CENTER);

        final TextView[] pinCells = new TextView[4];
        for (int i = 0; i < 4; i++) {
            TextView cell = new TextView(host);
            cell.setGravity(Gravity.CENTER);
            cell.setTextSize(TypedValue.COMPLEX_UNIT_SP, 24);
            cell.setTypeface(Typeface.MONOSPACE, Typeface.BOLD);
            cell.setTextColor(inkColor);
            pinCells[i] = cell;
            LinearLayout.LayoutParams cellLp = new LinearLayout.LayoutParams(host.dp(52), pinRowH);
            if (i < 3) cellLp.setMarginEnd(host.dp(10));
            boxesRow.addView(cell, cellLp);
        }
        pinBoxHost.addView(boxesRow, new FrameLayout.LayoutParams(
                pinRowW, pinRowH, Gravity.CENTER));

        final EditText input = new EditText(host);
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

        final TextView errorTv = new TextView(host);
        errorTv.setTextColor(errCol);
        errorTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12);
        errorTv.setGravity(Gravity.CENTER);
        errorTv.setVisibility(View.GONE);
        LinearLayout.LayoutParams errLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        errLp.topMargin = host.dp(8);
        wrap.addView(errorTv, errLp);

        final boolean[] inErrorState = {false};
        final int strokeFocusPx = Math.max(2, Math.round(1.5f * host.getResources().getDisplayMetrics().density));
        final int strokeNormalPx = host.dp(1);
        final Runnable renderPinCells = new Runnable() {
            @Override
            public void run() {
                String raw = input.getText() != null ? input.getText().toString() : "";
                int activeIdx = Math.min(raw.length(), 3);
                boolean focused = input.hasFocus();
                for (int i = 0; i < 4; i++) {
                    pinCells[i].setText(i < raw.length() ? String.valueOf(raw.charAt(i)) : "");
                    GradientDrawable bg = new GradientDrawable();
                    bg.setCornerRadius(host.dp(14));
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
                if (host.modalSheet == null) return;
                float d = host.getResources().getDisplayMetrics().density;
                ObjectAnimator shake = ObjectAnimator.ofFloat(
                        host.modalSheet,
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
                final LinearLayout sheetRef = host.modalSheet;
                final TextView priBtn = (sheetRef != null && sheetRef.getTag() instanceof TextView)
                        ? (TextView) sheetRef.getTag()
                        : null;
                verifying[0] = true;
                input.setEnabled(false);
                if (priBtn != null) {
                    priBtn.setText("验证中…");
                    priBtn.setEnabled(false);
                }
                host.bgExecutor.submit(new Runnable() {
                    @Override
                    public void run() {
                        final BindResult res = KindleBoxApi.verifyPin(
                                dev.ip, dev.port, pin, host.resolvePhoneDeviceName(), host.store.getOrCreateClientKey());
                        host.runOnUiThread(new Runnable() {
                            @Override
                            public void run() {
                                verifying[0] = false;
                                if (res.ok) {
                                    host.store.saveClientToken(dev.deviceId, res.clientToken, dev);
                                    if (host.modalOpen && host.modalSheet == sheetRef) {
                                        dismissModernModalSheet(new Runnable() {
                                            @Override
                                            public void run() {
                                                host.toastOk("已绑定「" + dev.displayName() + "」");
                                                if (onBound != null) {
                                                    onBound.run();
                                                } else if (host.webContainer != null && host.webContainer.getVisibility() == View.VISIBLE) {
                                                    host.showHubView();
                                                } else {
                                                    host.renderHubList();
                                                }
                                            }
                                        });
                                    }
                                    return;
                                }
                                if (!host.modalOpen || host.modalSheet != sheetRef) {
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

    void showManualIpDialog() {
        final boolean dark = host.activeBarDark;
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
                            host.toast("请输入有效 IP 或地址");
                            return;
                        }
                        dismissModernModalSheet(new Runnable() {
                            @Override
                            public void run() {
                                if (host.connectingFromHub) return;
                                host.connectingFromHub = true;
                                host.toast("正在获取设备信息…");
                                host.bgExecutor.execute(() -> {
                                    try {
                                        DiscoveredDevice dev = KindleBoxApi.probeUserAddress(parsed.host, parsed.port);
                                        host.runOnUiThread(() -> {
                                            host.connectingFromHub = false;
                                            if (!host.canOpenFromHub()) return;
                                            host.removedDeviceIds.remove(dev.deviceId);
                                            host.rememberConnection(dev);
                                            host.renderHubList(MainActivity.WallpaperLoad.NONE);
                                            host.connectToDiscovered(dev);
                                        });
                                    } catch (Exception e) {
                                        host.runOnUiThread(() -> {
                                            host.connectingFromHub = false;
                                            if (host.canOpenFromHub()) host.showToast(KindleBoxApi.infoFailureMessage(e), "warn", 4000L);
                                        });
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

    void confirmRemoveSavedDevice(final BoundDevice b) {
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
                                host.store.remove(b.deviceId);
                                if (host.shelfHome != null) host.shelfHome.forgetDevice(b.deviceId);
                                if (b.deviceId.equals(host.expandedHubDeviceId)) {
                                    host.expandedHubDeviceId = "";
                                }
                                synchronized (host.onlineMap) {
                                    host.onlineMap.remove(b.deviceId);
                                }
                                host.removedDeviceIds.add(b.deviceId);
                                host.animatedHubIds.remove(b.deviceId);
                                host.animatedHubIds.remove("off:" + b.deviceId);
                                if (host.wallpaperCache != null) {
                                    host.wallpaperCache.clearDevice(b.deviceId);
                                }
                                if (b.lastIp != null && !b.lastIp.isEmpty()) {
                                    CookieManager cm = CookieManager.getInstance();
                                    cm.setCookie(b.baseUrl(), "lb_trust=; Path=/; Max-Age=0");
                                    cm.flush();
                                }
                                host.renderHubList();
                                host.toast("已移除");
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

    void showKeyboardForInput(final EditText target) {
        if (target == null || host.isFinishing() || host.isDestroyed()) {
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
                if (host.isFinishing() || host.isDestroyed() || !target.isAttachedToWindow()) {
                    return;
                }
                if (!target.hasFocus()) {
                    target.requestFocus();
                }
                InputMethodManager imm = (InputMethodManager) host.getSystemService(Context.INPUT_METHOD_SERVICE);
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
                if (host.modalOpen && target.isAttachedToWindow() && target.hasFocus() && host.imeBottomPx <= 0) {
                    showNow.run();
                }
            }
        }, 120L);
    }

    EditText makeModernSheetInput(String hint, int inputType, int maxLen, boolean dark) {
        final EditText et = new EditText(host);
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
        et.setPadding(host.dp(14), host.dp(12), host.dp(14), host.dp(12));
        GradientDrawable bg = new GradientDrawable();
        bg.setColor(dark ? Color.parseColor("#1A1D24") : Color.parseColor("#F7F8FA"));
        bg.setStroke(host.dp(1), dark ? 0x1FFFFFFF : 0x160F172A);
        bg.setCornerRadius(host.dp(14));
        et.setBackground(bg);
        et.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                showKeyboardForInput(et);
            }
        });
        return et;
    }

    void showModernModalSheet(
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

    void showModernModalSheet(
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
        if (host.rootContainer == null) return;
        if (host.spotlightOpen) {
            host.dismissShelfSpotlightImmediate();
        }
        if (host.modalScrim != null) {
            host.rootContainer.removeView(host.modalScrim);
            host.modalScrim = null;
        }
        if (host.modalOverlay != null) {
            host.rootContainer.removeView(host.modalOverlay);
            host.modalOverlay = null;
            host.modalSheet = null;
            host.modalOpen = false;
        }
        host.modalCancelable = cancelable;

        final boolean dark = host.activeBarDark;
        final int scrimColor = dark ? 0x6B000000 : 0x2E0F172A;
        final int sheetBgColor = dark ? 0xE0161A22 : 0xE6FFFFFF;
        final int sheetStroke = dark ? 0x26FFFFFF : 0xDCFFFFFF;
        final int inkColor = dark ? Color.parseColor("#F3F4F6") : Color.parseColor("#111827");
        final int mutedColor = dark ? Color.parseColor("#9CA3AF") : Color.parseColor("#6B7280");
        final int softBgColor = dark ? 0x1CFFFFFF : 0x0E0F172A;
        final int softBorderColor = 0;
        final int primaryBgColor = primaryDanger
                ? Color.parseColor("#DC2626")
                : (dark ? Color.parseColor("#F3F4F6") : Color.parseColor("#111827"));
        final int primaryTextColor = primaryDanger
                ? Color.WHITE
                : (dark ? Color.parseColor("#111827") : Color.parseColor("#FFFFFF"));
        final int rippleColor = dark ? 0x26FFFFFF : 0x140F172A;

        host.modalOverlay = new FrameLayout(host);
        host.modalOverlay.setPadding(
                host.dp(12) + host.insetLeftPx,
                host.dp(20) + host.insetTopPx,
                host.dp(12) + host.insetRightPx,
                Math.max(host.dp(16), Math.max(host.insetBottomPx, host.imeBottomPx) + host.dp(12))
        );

        host.modalScrim = new View(host);
        host.modalScrim.setBackgroundColor(scrimColor);
        host.modalScrim.setAlpha(0f);
        host.modalScrim.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                if (host.modalCancelable) {
                    dismissModernModalSheet(null);
                }
            }
        });
        host.rootContainer.addView(host.modalScrim, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));

        host.modalSheet = new LinearLayout(host);
        host.modalSheet.setOrientation(LinearLayout.VERTICAL);
        host.modalSheet.setClickable(true);
        host.modalSheet.setElevation(host.dp(20));
        GradientDrawable sheetBg = new GradientDrawable();
        sheetBg.setColor(sheetBgColor);
        sheetBg.setStroke(host.dp(1), sheetStroke);
        sheetBg.setCornerRadius(host.dp(26));
        host.modalSheet.setBackground(sheetBg);
        host.modalSheet.setPadding(host.dp(20), host.dp(20), host.dp(20), host.dp(18));

        boolean hasTitle = title != null && !title.isEmpty();
        if (hasTitle) {
            TextView titleTv = new TextView(host);
            titleTv.setText(title);
            titleTv.setTextColor(inkColor);
            titleTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 17);
            titleTv.setTypeface(Typeface.DEFAULT_BOLD);
            host.modalSheet.addView(titleTv);
        }

        boolean hasSubtitle = subtitle != null && !subtitle.isEmpty();
        if (hasSubtitle) {
            TextView subTv = new TextView(host);
            subTv.setText(subtitle);
            subTv.setTextColor(mutedColor);
            subTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13);
            subTv.setPadding(0, hasTitle ? host.dp(6) : 0, 0, 0);
            host.modalSheet.addView(subTv);
        }

        if (bodyView != null) {
            LinearLayout.LayoutParams bLp = new LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
            bLp.topMargin = (hasTitle || hasSubtitle) ? host.dp(14) : 0;
            host.modalSheet.addView(bodyView, bLp);
        }

        LinearLayout btnRow = new LinearLayout(host);
        btnRow.setOrientation(LinearLayout.HORIZONTAL);
        btnRow.setGravity(Gravity.CENTER_VERTICAL);
        btnRow.setPadding(0, host.dp(18), 0, 0);

        boolean hasPrimary = primaryLabel != null && !primaryLabel.isEmpty();
        if (secondaryLabel != null && !secondaryLabel.isEmpty()) {
            TextView secBtn = makeSheetChipButton(secondaryLabel, softBgColor, softBorderColor, inkColor, rippleColor, host.dp(14));
            secBtn.setGravity(Gravity.CENTER);
            secBtn.setTextSize(TypedValue.COMPLEX_UNIT_SP, 14);
            secBtn.setOnClickListener(secondaryClick);
            LinearLayout.LayoutParams sLp = new LinearLayout.LayoutParams(0, host.dp(44), 1f);
            if (hasPrimary) sLp.setMarginEnd(host.dp(10));
            btnRow.addView(secBtn, sLp);
        }

        TextView priBtn = null;
        if (hasPrimary) {
            priBtn = makeSheetChipButton(primaryLabel, primaryBgColor, 0, primaryTextColor,
                    dark ? 0x26111827 : 0x33FFFFFF, host.dp(14));
            priBtn.setGravity(Gravity.CENTER);
            priBtn.setTextSize(TypedValue.COMPLEX_UNIT_SP, 14);
            priBtn.setOnClickListener(primaryClick);
            btnRow.addView(priBtn, new LinearLayout.LayoutParams(0, host.dp(44), 1f));
        }

        if (btnRow.getChildCount() > 0) host.modalSheet.addView(btnRow);
        if (priBtn != null) host.modalSheet.setTag(priBtn);

        int maxDialogW = Math.min(host.getResources().getDisplayMetrics().widthPixels - host.dp(24), host.dp(430));
        host.modalOverlay.addView(host.modalSheet, new FrameLayout.LayoutParams(
                maxDialogW, ViewGroup.LayoutParams.WRAP_CONTENT, Gravity.BOTTOM | Gravity.CENTER_HORIZONTAL));
        host.rootContainer.addView(host.modalOverlay, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));
        if (host.toastHost != null) {
            host.toastHost.bringToFront();
        }

        host.modalOpen = true;
        host.applyModalBackdropBlur(true);
        if (focusInput == null) {
            host.modalSheet.setFocusable(true);
            host.modalSheet.setFocusableInTouchMode(true);
            host.modalSheet.requestFocus();
            InputMethodManager imm = (InputMethodManager) host.getSystemService(Context.INPUT_METHOD_SERVICE);
            if (imm != null && host.rootContainer != null) {
                imm.hideSoftInputFromWindow(host.rootContainer.getWindowToken(), 0);
            }
        } else {
            focusInput.post(new Runnable() {
                @Override
                public void run() {
                    if (host.modalOpen && focusInput.isAttachedToWindow()) {
                        focusInput.requestFocus();
                    }
                }
            });
        }
        host.modalSheet.setAlpha(0f);
        host.modalSheet.setTranslationY(host.dp(26));
        host.modalSheet.setScaleX(0.98f);
        host.modalSheet.setScaleY(0.98f);
        host.modalScrim.animate().alpha(1f).setDuration(190L).start();
        host.modalSheet.animate()
                .alpha(1f)
                .translationY(0f)
                .scaleX(1f)
                .scaleY(1f)
                .setDuration(220L)
                .setInterpolator(new DecelerateInterpolator(2.2f))
                .withEndAction(new Runnable() {
                    @Override
                    public void run() {
                        if (focusInput != null && host.modalOpen) {
                            showKeyboardForInput(focusInput);
                        }
                    }
                })
                .start();
    }

    void dismissModernModalSheet(final Runnable afterAction) {
        if (!host.modalOpen || host.modalOverlay == null || host.modalSheet == null) {
            if (afterAction != null) afterAction.run();
            return;
        }
        host.modalOpen = false;
        host.applyModalBackdropBlur(false);
        InputMethodManager imm = (InputMethodManager) host.getSystemService(Context.INPUT_METHOD_SERVICE);
        if (imm != null && host.rootContainer != null) {
            imm.hideSoftInputFromWindow(host.rootContainer.getWindowToken(), 0);
        }
        final FrameLayout overlayRef = host.modalOverlay;
        final View scrimRef = host.modalScrim;
        final LinearLayout sheetRef = host.modalSheet;
        host.modalOverlay = null;
        host.modalScrim = null;
        host.modalSheet = null;

        if (scrimRef != null) {
            scrimRef.animate().cancel();
            scrimRef.animate().alpha(0f).setDuration(140L).start();
        }
        sheetRef.animate().cancel();
        sheetRef.animate()
                .alpha(0f)
                .translationY(host.dp(22))
                .scaleX(0.98f)
                .scaleY(0.98f)
                .setDuration(150L)
                .setInterpolator(new AccelerateInterpolator(1.6f))
                .withEndAction(new Runnable() {
                    @Override
                    public void run() {
                        if (host.rootContainer != null) {
                            if (scrimRef != null) host.rootContainer.removeView(scrimRef);
                            host.rootContainer.removeView(overlayRef);
                        }
                        if (afterAction != null) afterAction.run();
                    }
                })
                .start();
    }
}
