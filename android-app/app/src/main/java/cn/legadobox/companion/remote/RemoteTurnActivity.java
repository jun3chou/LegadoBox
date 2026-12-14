package cn.legadobox.companion.remote;

import android.Manifest;
import android.animation.ObjectAnimator;
import android.animation.ValueAnimator;
import android.app.Activity;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.content.res.ColorStateList;
import android.content.res.Configuration;
import android.graphics.Color;
import android.graphics.Insets;
import android.graphics.Typeface;
import android.graphics.drawable.GradientDrawable;
import android.graphics.drawable.RippleDrawable;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.provider.Settings;
import android.text.TextUtils;
import android.util.TypedValue;
import android.view.Gravity;
import android.view.KeyEvent;
import android.view.MotionEvent;
import android.view.View;
import android.view.ViewGroup;
import android.view.ViewTreeObserver;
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
    private static volatile String pendingExitToast = "";

    public static boolean isForeground() {
        return foreground;
    }

    public static String consumePendingExitToast() {
        String msg = pendingExitToast;
        pendingExitToast = "";
        return msg == null ? "" : msg;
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
    private int cDanger;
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

    private View deviceDotView;
    private TextView devicePillNameTv;
    private TextView connectionLabel;

    private TextView prevKeyBadge;
    private TextView nextKeyBadge;
    private LinearLayout bgStatusBar;
    private LinearLayout lightBar;
    private LinearLayout cloakQuickCard;
    private FrameLayout radioTabTrack;
    private View radioTabIndicator;
    private boolean radioIndicatorInitialized;
    private static final int REQ_BLE = 2002;
    private final BleRemote ble = BleRemote.INSTANCE;
    private TextView wifiTab, bluetoothTab;
    private ToggleSwitchView screenSwitch;
    private TextView bgStatusSubTv;

    private FrameLayout cloakOverlay;
    private LinearLayout cloakDriftBox;
    private View cloakDotView;
    private TextView cloakDeviceTv;
    private TextView cloakPulseTv;
    private TextView cloakHintTv;
    private boolean cloakActive = false;
    private float savedBrightness = WindowManager.LayoutParams.BRIGHTNESS_OVERRIDE_NONE;
    private ObjectAnimator cloakDriftAnim;
    private Runnable cloakLongPressTask;
    private int wifiCachedLight = -1;
    private int wifiPendingLight = -1;
    private boolean wifiLightFlushScheduled = false;
    private final Runnable wifiLightFlushTask = this::flushWifiPendingLight;

    private FrameLayout sheetOverlay;
    private View sheetScrim;
    private FrameLayout sheetHolder;
    private boolean sheetClosing = false;
    private boolean pendingEnableBgAfterAccessibility = false;
    private boolean pendingReturnFromAppInfo = false;
    private String lastErrorMsg = "";

    private final Runnable clearCloakPulseTask = new Runnable() {
        @Override
        public void run() {
            if (cloakPulseTv != null && cloakActive) {
                cloakPulseTv.setText("轻点下一页 · 上滑上一页 · 双指调亮度");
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
        ble.visible(this, true);
        if (RemotePrefs.useBluetooth(this)) RemoteVolumeService.syncNotification(this);
        RemoteTurnDispatcher.getInstance().addListener(this);
        if (pendingEnableBgAfterAccessibility) {
            pendingEnableBgAfterAccessibility = false;
            if (RemoteVolumeAccessibilityService.isServiceEnabled(this)) {
                if (!RemotePrefs.isBgActive(this)) {
                    startLockscreenModeInternal();
                    return;
                }
                bindAllState();
                return;
            }
            bindAllState();
            if (Build.VERSION.SDK_INT >= 33) {
                showAccessibilityGuideSheet(RemoteAccessibilityGuide.GuideMode.RETURNED_BLOCKED);
            }
            return;
        }
        if (pendingReturnFromAppInfo) {
            pendingReturnFromAppInfo = false;
            if (RemoteVolumeAccessibilityService.isServiceEnabled(this)) {
                if (!RemotePrefs.isBgActive(this)) {
                    startLockscreenModeInternal();
                    return;
                }
                bindAllState();
                return;
            }
            bindAllState();
            showAccessibilityGuideSheet(RemoteAccessibilityGuide.GuideMode.RETURNED_FROM_APP_INFO);
            return;
        }
        bindAllState();
    }

    @Override
    protected void onPause() {
        foreground = false;
        uiHandler.removeCallbacks(pairingTick);
        RemoteTurnDispatcher.getInstance().removeListener(this);
        if (cloakActive) {
            exitCloakMode(false);
        }
        super.onPause();
    }

    @Override
    protected void onStop() {
        ble.visible(this, false);
        if (RemotePrefs.useBluetooth(this)) RemoteVolumeService.syncNotification(this);
        super.onStop();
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
        handleAttemptClose();
    }

    @Override
    public boolean dispatchKeyEvent(KeyEvent event) {
        if (event != null) {
            int code = event.getKeyCode();
            if (code == KeyEvent.KEYCODE_VOLUME_UP || code == KeyEvent.KEYCODE_VOLUME_DOWN) {
                if (RemotePrefs.useBluetooth(this) && !ble.ready()) return super.dispatchKeyEvent(event);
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
            if (grantResults.length > 0 && grantResults[0] == PackageManager.PERMISSION_GRANTED) {
                startLockscreenModeInternal();
            } else {
                android.widget.Toast.makeText(this, "未启用息屏翻页，可继续前台使用", android.widget.Toast.LENGTH_LONG).show();
            }
        } else if (requestCode == REQ_BLE && RemotePrefs.useBluetooth(this)) {
            if (BleRemote.allowed(this)) {
                ble.sync(this);
                RemoteVolumeService.syncNotification(this);
                showBleOptions();
            }
            else android.widget.Toast.makeText(this, "未允许附近设备权限，可切回 Wi-Fi", android.widget.Toast.LENGTH_LONG).show();
        }
        bindAllState();
    }

    private void initRadioTabs() {
        radioTabTrack = new FrameLayout(this);
        radioTabTrack.setPadding(dp(4), dp(4), dp(4), dp(4));
        radioTabTrack.setBackground(makeRoundedCardBg(cSurface, cBorder, dp(16)));

        radioTabIndicator = new View(this);
        radioTabIndicator.setBackground(makeRoundedCardBg(cCard, cBorder, dp(12)));
        radioTabIndicator.setElevation(dp(1));
        radioTabTrack.addView(radioTabIndicator, new FrameLayout.LayoutParams(
                0, ViewGroup.LayoutParams.MATCH_PARENT, Gravity.START | Gravity.CENTER_VERTICAL));

        LinearLayout tabsRow = new LinearLayout(this);
        tabsRow.setOrientation(LinearLayout.HORIZONTAL);
        tabsRow.setElevation(dp(2));
        wifiTab = radioTab(tabsRow, false);
        bluetoothTab = radioTab(tabsRow, true);
        radioTabTrack.addView(tabsRow, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));

        radioTabTrack.addOnLayoutChangeListener((v, l, t, r, b, ol, ot, or, ob) -> {
            int innerW = (r - l) - v.getPaddingLeft() - v.getPaddingRight();
            if (innerW <= 0) return;
            int tabW = innerW / 2;
            ViewGroup.LayoutParams lp = radioTabIndicator.getLayoutParams();
            if (lp.width != tabW) {
                lp.width = tabW;
                radioTabIndicator.setLayoutParams(lp);
            }
            if (!radioIndicatorInitialized) {
                radioTabIndicator.setTranslationX(RemotePrefs.useBluetooth(this) ? tabW : 0f);
                radioIndicatorInitialized = true;
            }
        });
        mainColumn.addView(radioTabTrack, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, dp(52)));
    }

    private void updateRadioIndicator(boolean bluetooth, boolean animate) {
        if (radioTabIndicator == null || radioTabTrack == null) return;
        int innerW = radioTabTrack.getWidth() - radioTabTrack.getPaddingLeft() - radioTabTrack.getPaddingRight();
        if (innerW <= 0) return;
        int tabW = innerW / 2;
        float targetX = bluetooth ? tabW : 0f;
        if (animate && radioIndicatorInitialized && tabW > 0) {
            radioTabIndicator.animate().cancel();
            radioTabIndicator.animate()
                    .translationX(targetX)
                    .setDuration(220L)
                    .setInterpolator(new PathInterpolator(0.2f, 0.9f, 0.2f, 1f))
                    .start();
        } else {
            radioTabIndicator.setTranslationX(targetX);
        }
    }

    private TextView radioTab(LinearLayout track, boolean bluetooth) {
        TextView tab = new TextView(this);
        tab.setText(bluetooth ? "蓝牙" : "Wi-Fi");
        tab.setTextSize(15f);
        tab.setGravity(Gravity.CENTER);
        tab.setTypeface(Typeface.DEFAULT_BOLD);
        tab.setOnClickListener(v -> {
            if (bluetooth == RemotePrefs.useBluetooth(this)) {
                return;
            }
            RemoteHaptics.vibratePress(this);
            RemotePrefs.setBluetooth(this, bluetooth);
            lastErrorMsg = "";
            ble.sync(this);
            RemoteVolumeService.syncNotification(this);
            bindAllState();
            updateRadioIndicator(bluetooth, true);
            for (View target : new View[]{devicePillNameTv, statusRow}) {
                if (target == null) continue;
                target.animate().cancel();
                target.setAlpha(0.35f);
                target.animate().alpha(1f).setDuration(180L)
                        .setInterpolator(new DecelerateInterpolator()).start();
            }
            if (bluetooth && !BleRemote.allowed(this)) requestBle();
        });
        track.addView(tab, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.MATCH_PARENT, 1f));
        return tab;
    }

    private void styleRadioTab(TextView tab, boolean selected) {
        tab.setSelected(selected);
        tab.setTextColor(selected ? cInk : cMuted);
    }

    private void requestBle() {
        if (Build.VERSION.SDK_INT >= 31 && !BleRemote.allowed(this)) {
            requestPermissions(new String[]{Manifest.permission.BLUETOOTH_CONNECT,
                    Manifest.permission.BLUETOOTH_ADVERTISE}, REQ_BLE);
        } else {
            ble.restart(this, false);
        }
    }

    private boolean hasPeer() {
        return getSharedPreferences("ble_peer", MODE_PRIVATE).contains("subscribedPeer");
    }

    private String bleHeaderName() {
        if (!hasPeer() && !ble.ready()) return "未配对";
        String devName = ble.deviceName();
        if (ble.confirmed()) return devName + " · 已连接";
        if (ble.ready() || ble.running()) return devName + " · 连接中";
        return devName + " · 离线";
    }

    private TextView pairingStatus, pairingAction, bleSheetDeviceTv, bleSheetGuideTv, bleSheetSwitchBtn;
    private View bleSheetDot;
    private boolean bleSheetOpenedUnpaired;
    private final Runnable pairingTick = this::refreshPairing;

    private int bleStatusDotColor() {
        if (ble.confirmed()) return cOk;
        if (ble.ready() || ble.running()) return cWarn;
        return cDanger;
    }

    private void openBluetoothSettings() {
        try {
            startActivity(new Intent(Settings.ACTION_BLUETOOTH_SETTINGS));
        } catch (Exception ignored) {
            android.widget.Toast.makeText(this, "请前往系统设置开启蓝牙", android.widget.Toast.LENGTH_SHORT).show();
        }
    }

    private void styleConnectionAction(boolean actionable) {
        if (actionable) {
            connectionLabel.setBackground(makeRippleRoundedBg(cSurface, cBorder, cRipple, dp(99)));
            connectionLabel.setPadding(dp(12), dp(5), dp(12), dp(5));
        } else {
            connectionLabel.setBackground(null);
            connectionLabel.setPadding(0, 0, 0, 0);
        }
    }

    private void refreshPairing() {
        uiHandler.removeCallbacks(pairingTick);
        if (!RemotePrefs.useBluetooth(this)) return;
        boolean permitted = BleRemote.allowed(this);
        boolean btOff = ble.isBluetoothOff();
        boolean expired = ble.pairingTimedOut();
        boolean bondLost = ble.bondLost();
        long seconds = ble.pairingSeconds();
        String baseState = ble.state();
        String statusText = seconds > 0 ? baseState + " · " + seconds + " 秒" : baseState;
        String labelText;
        boolean actionable = true;
        if (!permitted) {
            labelText = "需要附近设备权限 · 点此授权 ›";
        } else if (btOff) {
            labelText = "手机蓝牙未开启 · 点此去开启 ›";
        } else if (expired) {
            labelText = "配对超时 · 点此重新配对";
        } else if (bondLost) {
            labelText = baseState + " · 点此重配 ›";
        } else if (seconds > 0) {
            labelText = statusText + " · 查看指引 ›";
        } else {
            labelText = baseState;
            actionable = false;
        }
        connectionLabel.setText(labelText);
        styleConnectionAction(actionable);
        connectionLabel.setClickable(!ble.confirmed());
        boolean connectedClean = permitted && !btOff && !expired && !bondLost && seconds == 0 && ble.confirmed();
        statusRow.setVisibility(connectedClean ? View.GONE : View.VISIBLE);
        if (bleSheetOpenedUnpaired && ble.confirmed() && sheetOverlay != null && sheetOverlay.getVisibility() == View.VISIBLE) {
            dismissSheet();
            return;
        }
        if (pairingStatus != null && pairingStatus.isAttachedToWindow()) {
            boolean paired = hasPeer();
            pairingStatus.setText(statusText);
            if (bleSheetDeviceTv != null) bleSheetDeviceTv.setText(paired || ble.ready() ? ble.deviceName() : "未配对");
            if (bleSheetDot != null) {
                GradientDrawable dot = new GradientDrawable();
                dot.setShape(GradientDrawable.OVAL);
                dot.setColor(bleStatusDotColor());
                bleSheetDot.setBackground(dot);
            }
            if (bleSheetGuideTv != null) {
                if (!paired || bondLost) {
                    bleSheetGuideTv.setVisibility(View.VISIBLE);
                    bleSheetGuideTv.setText(bondLost
                            ? "手机已取消配对，请先在 Kindle 蓝牙设置里忽略或取消「Kindle Click」，再点下方重新配对。"
                            : "请先打开 Kindle 蓝牙，在蓝牙列表中选择「Kindle Click」并核对配对码；纯蓝牙翻页无需保持 Wi-Fi。");
                } else {
                    bleSheetGuideTv.setVisibility(View.GONE);
                }
            }
            if (pairingAction != null) {
                if (!permitted) {
                    styleMiniPill(pairingAction, "允许附近设备", true);
                    pairingAction.setVisibility(View.VISIBLE);
                } else if (btOff) {
                    styleMiniPill(pairingAction, "去开启蓝牙", true);
                    pairingAction.setVisibility(View.VISIBLE);
                } else if (expired || bondLost) {
                    styleMiniPill(pairingAction, "重新配对", true);
                    pairingAction.setVisibility(View.VISIBLE);
                } else if (!ble.running() || paired) {
                    styleMiniPill(pairingAction, "重新连接", !ble.confirmed());
                    pairingAction.setVisibility(View.VISIBLE);
                } else {
                    pairingAction.setVisibility(View.GONE);
                }
            }
            if (bleSheetSwitchBtn != null) {
                bleSheetSwitchBtn.setVisibility(paired ? View.VISIBLE : View.GONE);
            }
        }
        if (foreground && seconds > 0) uiHandler.postDelayed(pairingTick, 1000L);
    }

    private void retryPairing() {
        if (!RemotePrefs.useBluetooth(this) || !ble.pairingTimedOut()) return;
        requestBle();
        bindAllState();
    }

    private void showBleOptions() {
        LinearLayout sheet = buildBottomSheetContainer();
        ScrollView scroll = new ScrollView(this);
        scroll.setOverScrollMode(View.OVER_SCROLL_NEVER);
        LinearLayout content = new LinearLayout(this);
        content.setOrientation(LinearLayout.VERTICAL);
        scroll.addView(content);
        sheet.addView(scroll);

        TextView title = new TextView(this);
        title.setText("设备管理");
        title.setTextColor(cInk);
        title.setTextSize(TypedValue.COMPLEX_UNIT_SP, 16f);
        title.setTypeface(Typeface.DEFAULT_BOLD);
        title.setPadding(dp(4), dp(2), dp(4), dp(12));
        content.addView(title);

        boolean paired = hasPeer();
        bleSheetOpenedUnpaired = !paired;

        LinearLayout statusCard = makeSheetSectionCard();
        LinearLayout devRow = new LinearLayout(this);
        devRow.setOrientation(LinearLayout.HORIZONTAL);
        devRow.setGravity(Gravity.CENTER_VERTICAL);

        bleSheetDot = new View(this);
        LinearLayout.LayoutParams dotLp = new LinearLayout.LayoutParams(dp(9), dp(9));
        dotLp.setMarginEnd(dp(8));
        devRow.addView(bleSheetDot, dotLp);

        bleSheetDeviceTv = new TextView(this);
        bleSheetDeviceTv.setTextColor(cInk);
        bleSheetDeviceTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 14.5f);
        bleSheetDeviceTv.setTypeface(Typeface.DEFAULT_BOLD);
        bleSheetDeviceTv.setSingleLine(true);
        bleSheetDeviceTv.setEllipsize(TextUtils.TruncateAt.END);
        devRow.addView(bleSheetDeviceTv, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
        statusCard.addView(devRow);

        pairingStatus = new TextView(this);
        pairingStatus.setTextColor(cMuted);
        pairingStatus.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
        pairingStatus.setPadding(0, dp(6), 0, 0);
        statusCard.addView(pairingStatus);

        bleSheetGuideTv = new TextView(this);
        bleSheetGuideTv.setTextColor(cMuted);
        bleSheetGuideTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
        bleSheetGuideTv.setLineSpacing(dp(3), 1f);
        bleSheetGuideTv.setPadding(0, dp(8), 0, 0);
        statusCard.addView(bleSheetGuideTv);
        content.addView(statusCard);

        pairingAction = makeMiniPill("重新连接", true);
        pairingAction.setGravity(Gravity.CENTER);
        pairingAction.setMinimumHeight(dp(46));
        LinearLayout.LayoutParams paLp = new LinearLayout.LayoutParams(-1, -2);
        paLp.topMargin = dp(2);
        paLp.bottomMargin = dp(8);
        content.addView(pairingAction, paLp);
        pairingAction.setOnClickListener(v -> {
            RemoteHaptics.vibratePress(this);
            if (!BleRemote.allowed(this)) {
                dismissSheet();
                requestBle();
            } else if (ble.isBluetoothOff()) {
                openBluetoothSettings();
            } else if (ble.pairingTimedOut() || ble.bondLost()) {
                ble.restart(this, ble.bondLost());
                bindAllState();
            } else {
                dismissSheet();
                ble.restart(this, false);
                bindAllState();
            }
        });

        bleSheetSwitchBtn = makeMiniPill("更换设备并重新配对", false);
        bleSheetSwitchBtn.setGravity(Gravity.CENTER);
        bleSheetSwitchBtn.setMinimumHeight(dp(46));
        LinearLayout.LayoutParams swLp = new LinearLayout.LayoutParams(-1, -2);
        swLp.bottomMargin = dp(4);
        content.addView(bleSheetSwitchBtn, swLp);
        bleSheetSwitchBtn.setOnClickListener(v -> {
            RemoteHaptics.vibratePress(this);
            showSwitchDeviceConfirmSheet();
        });

        presentBottomSheet(sheet);
        refreshPairing();
    }

    private void showSwitchDeviceConfirmSheet() {
        pairingStatus = pairingAction = bleSheetDeviceTv = bleSheetGuideTv = bleSheetSwitchBtn = null;
        bleSheetDot = null;
        bleSheetOpenedUnpaired = false;

        LinearLayout sheet = buildBottomSheetContainer();

        TextView titleTv = new TextView(this);
        titleTv.setText("更换配对设备");
        titleTv.setTextColor(cInk);
        titleTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 17f);
        titleTv.setTypeface(Typeface.DEFAULT_BOLD);
        titleTv.setPadding(dp(4), dp(4), dp(4), dp(10));
        sheet.addView(titleTv);

        LinearLayout infoCard = makeSheetSectionCard();
        TextView msgTv = new TextView(this);
        msgTv.setText("为避免旧 Kindle 自动抢连导致配对失败，请先在旧 Kindle 上关闭蓝牙，或在旧 Kindle 的蓝牙设置中取消/忽略「Kindle Click」配对记录。");
        msgTv.setTextColor(cMuted);
        msgTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13f);
        msgTv.setLineSpacing(dp(3), 1f);
        infoCard.addView(msgTv);
        sheet.addView(infoCard);

        TextView confirmBtn = new TextView(this);
        confirmBtn.setText("已处理，开始重新配对");
        confirmBtn.setTextColor(cPrimaryText);
        confirmBtn.setTextSize(TypedValue.COMPLEX_UNIT_SP, 14.5f);
        confirmBtn.setTypeface(Typeface.DEFAULT_BOLD);
        confirmBtn.setGravity(Gravity.CENTER);
        confirmBtn.setPadding(dp(16), dp(13), dp(16), dp(13));
        confirmBtn.setBackground(makeRippleRoundedBg(cPrimary, Color.TRANSPARENT, cRipple, dp(16)));
        confirmBtn.setOnClickListener(v -> {
            RemoteHaptics.vibratePress(this);
            ble.restart(this, true);
            bindAllState();
            showBleOptions();
        });
        LinearLayout.LayoutParams cLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        cLp.topMargin = dp(4);
        cLp.bottomMargin = dp(6);
        sheet.addView(confirmBtn, cLp);

        TextView cancelBtn = new TextView(this);
        cancelBtn.setText("取消");
        cancelBtn.setTextColor(cMuted);
        cancelBtn.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13.5f);
        cancelBtn.setGravity(Gravity.CENTER);
        cancelBtn.setPadding(dp(16), dp(10), dp(16), dp(6));
        cancelBtn.setOnClickListener(v -> {
            RemoteHaptics.vibratePress(this);
            showBleOptions();
        });
        sheet.addView(cancelBtn, new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));

        presentBottomSheet(sheet);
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
            cDanger = Color.parseColor("#EF4444");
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
            cDanger = Color.parseColor("#DC2626");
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
                handleAttemptClose();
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
        devicePillNameTv.setMaxWidth(dp(215));
        devicePill.addView(devicePillNameTv);

        TextView devicePillChevronTv = new TextView(this);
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

        closeBtn.setContentDescription("退出翻页遥控");
        settingsBtn.setContentDescription("翻页设置");
        initRadioTabs();
        // 2. Subtle Status Row
        statusRow = new LinearLayout(this);
        statusRow.setOrientation(LinearLayout.HORIZONTAL);
        statusRow.setGravity(Gravity.CENTER_VERTICAL);
        statusRow.setPadding(dp(4), dp(8), dp(4), 0);

        connectionLabel = new TextView(this);
        connectionLabel.setTextColor(cMuted);
        connectionLabel.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
        connectionLabel.setSingleLine(false);
        connectionLabel.setMaxLines(2);
        connectionLabel.setLineSpacing(dp(2), 1f);
        connectionLabel.setMinHeight(dp(34));
        connectionLabel.setGravity(Gravity.CENTER);
        connectionLabel.setEllipsize(TextUtils.TruncateAt.END);
        connectionLabel.setOnClickListener(v -> {
            if (!v.isClickable()) return;
            if (RemotePrefs.useBluetooth(this)) {
                if (!BleRemote.allowed(this)) requestBle();
                else if (ble.isBluetoothOff()) openBluetoothSettings();
                else if (ble.pairingTimedOut()) retryPairing();
                else showDeviceSwitcherSheet();
            } else {
                showDeviceSwitcherSheet();
            }
        });
        LinearLayout.LayoutParams connLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        statusRow.setGravity(Gravity.CENTER);
        statusRow.addView(connectionLabel, connLp);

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
        cardsLp.topMargin = dp(12);
        mainColumn.addView(cardsCol, cardsLp);

        // 4. Compact brightness control + bottom running bar
        lightBar = buildBrightnessBar();
        LinearLayout.LayoutParams lightLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, dp(40));
        lightLp.topMargin = dp(10);
        mainColumn.addView(lightBar, lightLp);

        bgStatusBar = buildBottomRunningBar();
        LinearLayout.LayoutParams bgBarLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        bgBarLp.topMargin = dp(10);
        mainColumn.addView(bgStatusBar, bgBarLp);

        rootLayout.addView(mainColumn, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));

        // 5. OLED Pure-Black Cloak Overlay
        buildCloakOverlay();
        rootLayout.addView(cloakOverlay, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));

        // 6. Bottom Sheet Overlay (separate scrim fade + full-height sheet slide)
        sheetOverlay = new FrameLayout(this);
        sheetOverlay.setVisibility(View.GONE);

        sheetScrim = new View(this);
        sheetScrim.setBackgroundColor(Color.parseColor("#73000000"));
        sheetScrim.setClickable(true);
        sheetScrim.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                dismissSheet();
            }
        });
        sheetOverlay.addView(sheetScrim, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));

        sheetHolder = new FrameLayout(this);
        sheetOverlay.addView(sheetHolder, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));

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
        final LinearLayout card = new LinearLayout(this) {
            @Override
            public boolean dispatchTouchEvent(MotionEvent ev) {
                if (!isEnabled()) {
                    if (ev.getActionMasked() == MotionEvent.ACTION_UP
                            && ev.getX() >= 0 && ev.getX() <= getWidth()
                            && ev.getY() >= 0 && ev.getY() <= getHeight()
                            && RemotePrefs.useBluetooth(RemoteTurnActivity.this)) {
                        showBleOptions();
                    }
                    return true;
                }
                return super.dispatchTouchEvent(ev);
            }
        };
        card.setOrientation(LinearLayout.VERTICAL);
        card.setGravity(Gravity.CENTER);
        boolean compact = getResources().getConfiguration().screenHeightDp < 680;
        int vertical = dp(compact ? 4 : 12);
        card.setPadding(dp(16), vertical, dp(16), vertical);
        card.setClickable(true);
        card.setFocusable(true);
        card.setContentDescription(isNext ? "下一页" : "上一页");
        card.setOnClickListener(v -> RemoteTurnDispatcher.getInstance().dispatchTurn(
                this, isNext ? "next" : "prev", false, true));
        final GradientDrawable cardBg = makeRoundedCardBg(cCard, cBorder, dp(28));
        card.setTag(cardBg);
        card.setBackground(cardBg);
        card.setElevation(dp(isNext ? 3f : 2f));

        TextView badge = new TextView(this);
        badge.setGravity(Gravity.CENTER);
        badge.setIncludeFontPadding(false);
        badge.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12f);
        badge.setTypeface(Typeface.DEFAULT_BOLD);
        badge.setPadding(dp(12), dp(6), dp(12), dp(6));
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
        bLp.gravity = Gravity.CENTER_HORIZONTAL;
        bLp.bottomMargin = dp(compact ? 4 : 10);
        card.addView(badge, bLp);

        TextView title = new TextView(this);
        title.setText(isNext ? "下一页" : "上一页");
        title.setTextColor(cInk);
        title.setGravity(Gravity.CENTER);
        title.setIncludeFontPadding(false);
        title.setTextSize(TypedValue.COMPLEX_UNIT_SP, isNext ? 26f : 19f);
        title.setTypeface(Typeface.DEFAULT_BOLD);
        LinearLayout.LayoutParams tLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        tLp.gravity = Gravity.CENTER_HORIZONTAL;
        card.addView(title, tLp);

        if (isNext) {
            TextView sleepHint = new TextView(this);
            sleepHint.setText("长按休眠");
            sleepHint.setTextColor(cMuted);
            sleepHint.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11.5f);
            sleepHint.setIncludeFontPadding(false);
            LinearLayout.LayoutParams hLp = new LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT);
            hLp.gravity = Gravity.CENTER_HORIZONTAL;
            hLp.topMargin = dp(compact ? 3 : 6);
            card.addView(sleepHint, hLp);
        }

        final float baseElev = dp(isNext ? 3f : 2f);
        final float pressedElev = dp(0.5f);
        card.setOnTouchListener(new View.OnTouchListener() {
            private boolean pointerInside = false;
            private boolean longPressTriggered = false;
            private final Runnable longPressTask = new Runnable() {
                @Override
                public void run() {
                    if (isNext && pointerInside && card.isEnabled()) {
                        longPressTriggered = true;
                        pointerInside = false;
                        restoreCardVisual(card, baseElev);
                        RemoteHaptics.vibrateSuccessTick(RemoteTurnActivity.this);
                        triggerRemoteSleep();
                    }
                }
            };

            @Override
            public boolean onTouch(View v, MotionEvent event) {
                if (!v.isEnabled()) {
                    switch (event.getActionMasked()) {
                        case MotionEvent.ACTION_DOWN:
                            pointerInside = true;
                            return true;
                        case MotionEvent.ACTION_MOVE:
                            pointerInside = event.getX() >= 0 && event.getX() <= v.getWidth()
                                    && event.getY() >= 0 && event.getY() <= v.getHeight();
                            return true;
                        case MotionEvent.ACTION_UP:
                            if (pointerInside) {
                                pointerInside = false;
                                if (RemotePrefs.useBluetooth(RemoteTurnActivity.this)) {
                                    showBleOptions();
                                }
                            }
                            return true;
                        case MotionEvent.ACTION_CANCEL:
                            pointerInside = false;
                            return true;
                        default:
                            return false;
                    }
                }
                switch (event.getActionMasked()) {
                    case MotionEvent.ACTION_DOWN:
                        pointerInside = true;
                        longPressTriggered = false;
                        if (isNext) {
                            uiHandler.removeCallbacks(longPressTask);
                            uiHandler.postDelayed(longPressTask, 650L);
                        }
                        RemoteHaptics.vibratePress(RemoteTurnActivity.this);
                        v.animate().cancel();
                        v.animate()
                                .scaleX(0.955f)
                                .scaleY(0.955f)
                                .setDuration(85L)
                                .setInterpolator(new DecelerateInterpolator(2f))
                                .start();
                        v.setElevation(pressedElev);
                        cardBg.setColor(cSurface);
                        return true;
                    case MotionEvent.ACTION_MOVE:
                        boolean nowInside = event.getX() >= 0 && event.getX() <= v.getWidth()
                                && event.getY() >= 0 && event.getY() <= v.getHeight();
                        if (pointerInside && !nowInside) {
                            pointerInside = false;
                            if (isNext) uiHandler.removeCallbacks(longPressTask);
                            restoreCardVisual(v, baseElev);
                        }
                        return true;
                    case MotionEvent.ACTION_UP:
                        if (isNext) uiHandler.removeCallbacks(longPressTask);
                        if (longPressTriggered) {
                            longPressTriggered = false;
                            return true;
                        }
                        if (pointerInside) {
                            pointerInside = false;
                            restoreCardVisual(v, baseElev);
                            v.performClick();
                        }
                        return true;
                    case MotionEvent.ACTION_CANCEL:
                        if (isNext) uiHandler.removeCallbacks(longPressTask);
                        pointerInside = false;
                        longPressTriggered = false;
                        restoreCardVisual(v, baseElev);
                        return true;
                    default:
                        return false;
                }
            }
        });

        return card;
    }

    private LinearLayout buildBrightnessBar() {
        LinearLayout bar = new LinearLayout(this);
        bar.setOrientation(LinearLayout.HORIZONTAL);
        bar.setGravity(Gravity.CENTER_VERTICAL);
        bar.setPadding(dp(4), dp(4), dp(4), dp(4));
        bar.setBackground(makeRoundedCardBg(cCard, cBorder, dp(16)));
        bar.setElevation(dp(1));

        TextView downBtn = new TextView(this);
        downBtn.setText("☀ −");
        downBtn.setContentDescription("降低亮度");
        downBtn.setTextColor(cInk);
        downBtn.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13.5f);
        downBtn.setTypeface(Typeface.DEFAULT_BOLD);
        downBtn.setGravity(Gravity.CENTER);
        downBtn.setBackground(makeRippleRoundedBg(cSurface, Color.TRANSPARENT, cRipple, dp(12)));
        downBtn.setOnClickListener(v -> {
            RemoteHaptics.vibratePress(this);
            triggerRemoteLight(false);
        });
        bar.addView(downBtn, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.MATCH_PARENT, 1f));

        TextView label = new TextView(this);
        label.setText("亮度");
        label.setTextColor(cMuted);
        label.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11.5f);
        label.setGravity(Gravity.CENTER);
        label.setPadding(dp(10), 0, dp(10), 0);
        bar.addView(label, new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT));

        TextView upBtn = new TextView(this);
        upBtn.setText("☀ +");
        upBtn.setContentDescription("提高亮度");
        upBtn.setTextColor(cInk);
        upBtn.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13.5f);
        upBtn.setTypeface(Typeface.DEFAULT_BOLD);
        upBtn.setGravity(Gravity.CENTER);
        upBtn.setBackground(makeRippleRoundedBg(cSurface, Color.TRANSPARENT, cRipple, dp(12)));
        upBtn.setOnClickListener(v -> {
            RemoteHaptics.vibratePress(this);
            triggerRemoteLight(true);
        });
        bar.addView(upBtn, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.MATCH_PARENT, 1f));
        return bar;
    }

    private void triggerRemoteLight(boolean up) {
        if (RemotePrefs.useBluetooth(this)) {
            if (!ble.ready()) {
                android.widget.Toast.makeText(this, "请先连接蓝牙设备", android.widget.Toast.LENGTH_SHORT).show();
                return;
            }
            if (ble.press(up ? "light_up" : "light_down", false)) {
                RemotePrefs.recordActivityNow(this);
            }
            return;
        }
        RemoteDeviceTarget target = RemotePrefs.resolveActiveDevice(this);
        if (target == null || target.ip == null || target.ip.trim().isEmpty()) {
            android.widget.Toast.makeText(this, "请先连接 Kindle", android.widget.Toast.LENGTH_SHORT).show();
            return;
        }
        bgExecutor.execute(() -> {
            KindleBoxApi.ActionResult res = KindleBoxApi.stepFrontlight(
                    target.ip, target.port, target.clientToken, up ? 2 : -2);
            uiHandler.post(() -> {
                if (isDestroyed()) return;
                if (!res.ok) {
                    RemoteHaptics.vibrateErrorDouble(this);
                    String msg = (res.message != null && !res.message.isEmpty()) ? res.message : "调节亮度失败";
                    android.widget.Toast.makeText(this, msg, android.widget.Toast.LENGTH_SHORT).show();
                }
            });
        });
    }

    private void triggerRemoteSleep() {
        if (RemotePrefs.useBluetooth(this)) {
            if (!ble.ready()) {
                android.widget.Toast.makeText(this, "请先连接蓝牙设备", android.widget.Toast.LENGTH_SHORT).show();
                return;
            }
            if (ble.press("sleep", false)) {
                RemotePrefs.recordActivityNow(this);
                android.widget.Toast.makeText(this, "已发送休眠指令", android.widget.Toast.LENGTH_SHORT).show();
            }
            return;
        }
        RemoteDeviceTarget target = RemotePrefs.resolveActiveDevice(this);
        if (target == null || target.ip == null || target.ip.trim().isEmpty()) {
            android.widget.Toast.makeText(this, "请先连接 Kindle", android.widget.Toast.LENGTH_SHORT).show();
            return;
        }
        bgExecutor.execute(() -> {
            KindleBoxApi.ActionResult res = KindleBoxApi.lockDevice(target.ip, target.port, target.clientToken);
            if (res.ok) {
                RemotePrefs.updateDeviceRuntimeStatus(this, target.deviceId, true, true);
            }
            uiHandler.post(() -> {
                if (isDestroyed()) return;
                if (res.ok) {
                    bindAllState();
                    android.widget.Toast.makeText(this, "已发送休眠指令", android.widget.Toast.LENGTH_SHORT).show();
                } else {
                    RemoteHaptics.vibrateErrorDouble(this);
                    String msg = (res.message != null && !res.message.isEmpty()) ? res.message : "休眠失败";
                    android.widget.Toast.makeText(this, msg, android.widget.Toast.LENGTH_SHORT).show();
                }
            });
        });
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
        if (v.getTag() instanceof GradientDrawable) {
            ((GradientDrawable) v.getTag()).setColor(cCard);
        }
    }

    private void playCardKeyPulse(final View card) {
        if (card == null) return;
        final float baseElev = dp(card == nextCard ? 3f : 2f);
        card.animate().cancel();
        card.setElevation(dp(0.5f));
        if (card.getTag() instanceof GradientDrawable) {
            ((GradientDrawable) card.getTag()).setColor(cSurface);
        }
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

    private void buildCloakOverlay() {
        cloakOverlay = new FrameLayout(this);
        cloakOverlay.setBackgroundColor(Color.BLACK);
        cloakOverlay.setVisibility(View.GONE);
        cloakOverlay.setAlpha(0f);
        cloakOverlay.setClickable(true);
        cloakOverlay.setKeepScreenOn(true);

        TextView topTag = new TextView(this);
        topTag.setText("黑屏触控板 · OLED 省电中");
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
        cloakPulseTv.setText("轻点下一页 · 上滑上一页 · 双指调亮度");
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
        bottomWake.setText("长按屏幕或侧滑返回退出");
        bottomWake.setTextColor(Color.parseColor("#374151"));
        bottomWake.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
        FrameLayout.LayoutParams botLp = new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT,
                Gravity.BOTTOM | Gravity.CENTER_HORIZONTAL);
        botLp.bottomMargin = dp(40);
        cloakOverlay.addView(bottomWake, botLp);

        final int tapSlopPx = dp(22);
        final int swipeThresholdPx = dp(44);
        final long longPressMs = 520L;
        cloakOverlay.setOnTouchListener(new View.OnTouchListener() {
            private float downX = 0f;
            private float downY = 0f;
            private boolean movedBeyondSlop = false;
            private boolean longPressTriggered = false;
            private boolean twoFingerMode = false;
            private float twoFingerStartY = 0f;
            private int twoFingerStartLight = 12;
            private int twoFingerLastLight = -1;

            private float avgY(MotionEvent e) {
                return (e.getY(0) + e.getY(1)) * 0.5f;
            }

            @Override
            public boolean onTouch(View v, MotionEvent event) {
                switch (event.getActionMasked()) {
                    case MotionEvent.ACTION_DOWN:
                        downX = event.getX();
                        downY = event.getY();
                        movedBeyondSlop = false;
                        longPressTriggered = false;
                        twoFingerMode = false;
                        if (cloakLongPressTask != null) {
                            uiHandler.removeCallbacks(cloakLongPressTask);
                        }
                        cloakLongPressTask = new Runnable() {
                            @Override
                            public void run() {
                                if (cloakActive && !movedBeyondSlop && !twoFingerMode) {
                                    longPressTriggered = true;
                                    RemoteHaptics.vibratePress(RemoteTurnActivity.this);
                                    exitCloakMode(true);
                                }
                            }
                        };
                        uiHandler.postDelayed(cloakLongPressTask, longPressMs);
                        return true;
                    case MotionEvent.ACTION_POINTER_DOWN:
                        if (event.getPointerCount() >= 2) {
                            if (cloakLongPressTask != null) {
                                uiHandler.removeCallbacks(cloakLongPressTask);
                                cloakLongPressTask = null;
                            }
                            twoFingerMode = true;
                            movedBeyondSlop = true;
                            twoFingerStartY = avgY(event);
                            twoFingerStartLight = wifiCachedLight >= 0 ? wifiCachedLight : 12;
                            twoFingerLastLight = twoFingerStartLight;
                        }
                        return true;
                    case MotionEvent.ACTION_MOVE:
                        if (twoFingerMode) {
                            if (event.getPointerCount() >= 2) {
                                float curY = avgY(event);
                                if (RemotePrefs.useBluetooth(RemoteTurnActivity.this)) {
                                    float stepPx = dp(28);
                                    float delta = twoFingerStartY - curY;
                                    while (Math.abs(delta) >= stepPx) {
                                        boolean up = delta > 0;
                                        twoFingerStartY += up ? -stepPx : stepPx;
                                        delta = twoFingerStartY - curY;
                                        if (ble.ready()) {
                                            RemoteHaptics.vibratePress(RemoteTurnActivity.this);
                                            ble.press(up ? "light_up" : "light_down", false);
                                            RemotePrefs.recordActivityNow(RemoteTurnActivity.this);
                                            showCloakLightFeedback(up ? "亮度 +" : "亮度 −", false);
                                        } else {
                                            showCloakLightFeedback("蓝牙未连接", true);
                                            break;
                                        }
                                    }
                                } else {
                                    int stepPx = Math.max(1, dp(10));
                                    int deltaLevels = Math.round((twoFingerStartY - curY) / (float) stepPx);
                                    int target = Math.max(0, Math.min(24, twoFingerStartLight + deltaLevels));
                                    if (target != twoFingerLastLight) {
                                        twoFingerLastLight = target;
                                        RemoteHaptics.vibratePress(RemoteTurnActivity.this);
                                        showCloakLightFeedback("亮度 " + target + " / 24", false);
                                        scheduleWifiLightSet(target, false);
                                    }
                                }
                            }
                            return true;
                        }
                        float dxMove = event.getX() - downX;
                        float dyMove = event.getY() - downY;
                        if (!movedBeyondSlop && Math.hypot(dxMove, dyMove) > tapSlopPx) {
                            movedBeyondSlop = true;
                            if (cloakLongPressTask != null) {
                                uiHandler.removeCallbacks(cloakLongPressTask);
                            }
                        }
                        return true;
                    case MotionEvent.ACTION_POINTER_UP:
                        if (twoFingerMode && event.getPointerCount() <= 2
                                && !RemotePrefs.useBluetooth(RemoteTurnActivity.this)
                                && twoFingerLastLight >= 0 && twoFingerLastLight != twoFingerStartLight) {
                            scheduleWifiLightSet(twoFingerLastLight, true);
                        }
                        return true;
                    case MotionEvent.ACTION_UP:
                        if (cloakLongPressTask != null) {
                            uiHandler.removeCallbacks(cloakLongPressTask);
                            cloakLongPressTask = null;
                        }
                        if (twoFingerMode) {
                            if (!RemotePrefs.useBluetooth(RemoteTurnActivity.this)
                                    && twoFingerLastLight >= 0 && twoFingerLastLight != twoFingerStartLight) {
                                scheduleWifiLightSet(twoFingerLastLight, true);
                            }
                            twoFingerMode = false;
                            return true;
                        }
                        if (longPressTriggered) {
                            return true;
                        }
                        float dx = event.getX() - downX;
                        float dy = event.getY() - downY;
                        boolean swipeUp = dy < -swipeThresholdPx && Math.abs(dy) > Math.abs(dx);
                        boolean swipeLeft = dx < -swipeThresholdPx && Math.abs(dx) > Math.abs(dy);
                        if (swipeUp || swipeLeft) {
                            RemoteHaptics.vibratePress(RemoteTurnActivity.this);
                            if (!RemoteTurnDispatcher.getInstance().dispatchTurn(RemoteTurnActivity.this, "prev", false, true)
                                    && RemotePrefs.useBluetooth(RemoteTurnActivity.this) && cloakPulseTv != null) {
                                uiHandler.removeCallbacks(clearCloakPulseTask);
                                cloakPulseTv.setText("蓝牙未连接，未翻页");
                                cloakPulseTv.setTextColor(Color.parseColor("#F59E0B"));
                                uiHandler.postDelayed(clearCloakPulseTask, 1200L);
                            }
                        } else if (!movedBeyondSlop) {
                            RemoteHaptics.vibratePress(RemoteTurnActivity.this);
                            if (!RemoteTurnDispatcher.getInstance().dispatchTurn(RemoteTurnActivity.this, "next", false, true)
                                    && RemotePrefs.useBluetooth(RemoteTurnActivity.this) && cloakPulseTv != null) {
                                uiHandler.removeCallbacks(clearCloakPulseTask);
                                cloakPulseTv.setText("蓝牙未连接，未翻页");
                                cloakPulseTv.setTextColor(Color.parseColor("#F59E0B"));
                                uiHandler.postDelayed(clearCloakPulseTask, 1200L);
                            }
                        }
                        return true;
                    case MotionEvent.ACTION_CANCEL:
                        if (cloakLongPressTask != null) {
                            uiHandler.removeCallbacks(cloakLongPressTask);
                            cloakLongPressTask = null;
                        }
                        if (twoFingerMode) {
                            if (!RemotePrefs.useBluetooth(RemoteTurnActivity.this)
                                    && twoFingerLastLight >= 0 && twoFingerLastLight != twoFingerStartLight) {
                                scheduleWifiLightSet(twoFingerLastLight, true);
                            }
                            twoFingerMode = false;
                        }
                        return true;
                    default:
                        return true;
                }
            }
        });
    }

    private void showCloakLightFeedback(String text, boolean warn) {
        if (cloakPulseTv == null || !cloakActive) return;
        uiHandler.removeCallbacks(clearCloakPulseTask);
        cloakPulseTv.setText(text);
        cloakPulseTv.setTextColor(Color.parseColor(warn ? "#F59E0B" : "#D1D5DB"));
        uiHandler.postDelayed(clearCloakPulseTask, 1200L);
    }

    private void scheduleWifiLightSet(int level, boolean immediate) {
        int clamped = Math.max(0, Math.min(24, level));
        wifiCachedLight = clamped;
        wifiPendingLight = clamped;
        if (immediate) {
            uiHandler.removeCallbacks(wifiLightFlushTask);
            wifiLightFlushScheduled = false;
            flushWifiPendingLight();
        } else if (!wifiLightFlushScheduled) {
            wifiLightFlushScheduled = true;
            uiHandler.postDelayed(wifiLightFlushTask, 90L);
        }
    }

    private void flushWifiPendingLight() {
        wifiLightFlushScheduled = false;
        final int targetLevel = wifiPendingLight;
        if (targetLevel < 0) return;
        wifiPendingLight = -1;
        final RemoteDeviceTarget target = RemotePrefs.resolveActiveDevice(this);
        if (target == null || target.ip == null || target.ip.trim().isEmpty()) return;
        bgExecutor.execute(() -> KindleBoxApi.setFrontlight(target.ip, target.port, target.clientToken, targetLevel));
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

        if (!RemotePrefs.useBluetooth(this)) {
            final RemoteDeviceTarget target = RemotePrefs.resolveActiveDevice(this);
            if (target != null && target.ip != null && !target.ip.trim().isEmpty()) {
                bgExecutor.execute(() -> {
                    int lvl = KindleBoxApi.getFrontlight(target.ip, target.port, target.clientToken);
                    if (lvl >= 0) {
                        uiHandler.post(() -> {
                            if (!isDestroyed()) wifiCachedLight = lvl;
                        });
                    }
                });
            }
        }
    }

    private void exitCloakMode(boolean animate) {
        if (!cloakActive) return;
        cloakActive = false;
        if (cloakLongPressTask != null) {
            uiHandler.removeCallbacks(cloakLongPressTask);
            cloakLongPressTask = null;
        }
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
        boolean bluetooth = RemotePrefs.useBluetooth(this);
        RemoteDeviceTarget target = bluetooth ? null : RemotePrefs.resolveActiveDevice(this);
        GradientDrawable dot = new GradientDrawable();
        dot.setShape(GradientDrawable.OVAL);
        if (bluetooth) {
            int c = ble.confirmed() ? Color.parseColor("#15803D")
                    : (ble.ready() || ble.running()) ? Color.parseColor("#B45309")
                    : Color.parseColor("#B91C1C");
            dot.setColor(c);
        } else {
            int c = (target != null && target.online && !target.sleeping) ? Color.parseColor("#15803D")
                    : (target != null && target.online) ? Color.parseColor("#B45309")
                    : Color.parseColor("#B91C1C");
            dot.setColor(c);
        }
        cloakDotView.setBackground(dot);

        if (target != null) {
            String bat = target.batteryLevel >= 0 ? (" · " + target.batteryLevel + "%") : "";
            cloakDeviceTv.setText(target.displayName + bat);
        } else if (bluetooth) {
            String name = bleHeaderName();
            cloakDeviceTv.setText(ble.confirmed() ? name : (name + " · " + ble.state()));
        } else {
            cloakDeviceTv.setText("未选择 Kindle");
        }
        boolean volDownNext = RemotePrefs.isVolDownIsNext(this);
        cloakHintTv.setText(volDownNext ? "音量- 下一页 · 音量+ 上一页" : "音量+ 下一页 · 音量- 上一页");
    }

    private void runEntranceAnimation() {
        View[] sequence = new View[]{topBar, radioTabTrack, statusRow, prevCard, nextCard, lightBar, bgStatusBar};
        PathInterpolator interp = new PathInterpolator(0.2f, 0.9f, 0.2f, 1f);
        for (int i = 0; i < sequence.length; i++) {
            View v = sequence[i];
            if (v == null || v.getVisibility() != View.VISIBLE) continue;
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
        boolean bluetooth = RemotePrefs.useBluetooth(this);
        styleRadioTab(wifiTab, !bluetooth);
        styleRadioTab(bluetoothTab, bluetooth);
        if (!radioIndicatorInitialized) {
            updateRadioIndicator(bluetooth, false);
        }
        if (bluetooth) {
            bindDeviceHeader(bleHeaderName(), bleStatusDotColor());
            refreshPairing();
        } else {
            uiHandler.removeCallbacks(pairingTick);
            bindWifiState();
        }
        boolean enabled = !bluetooth || ble.ready();
        for (View card : new View[]{prevCard, nextCard}) {
            card.setEnabled(enabled);
            card.setAlpha(enabled ? 1f : .5f);
        }
        nextKeyBadge.setTextColor(enabled ? cPrimaryText : cMuted);
        nextKeyBadge.setBackground(makeRoundedCardBg(enabled ? cPrimary : cSurface, Color.TRANSPARENT, dp(99)));
        if (lightBar != null) lightBar.setAlpha(enabled ? 1f : 0.5f);
        if (cloakQuickCard != null) cloakQuickCard.setAlpha(enabled ? 1f : 0.5f);
        boolean bgOn = RemotePrefs.isBgActive(this);
        screenSwitch.setChecked(bgOn, false);
        int idle = RemotePrefs.getIdleStopMinutes(this);
        String stop = idle > 0 ? (idle + "分") : "手动";
        String channel = RemotePrefs.ENGINE_ACCESSIBILITY.equals(RemotePrefs.getBgEngine(this)) ? "无障碍" : "媒体";
        bgStatusSubTv.setText(bgOn ? channel + " · " + stop : "锁屏音量键");
        boolean volDownIsNext = RemotePrefs.isVolDownIsNext(this);
        prevKeyBadge.setText(volDownIsNext ? "音量 +" : "音量 -");
        nextKeyBadge.setText(volDownIsNext ? "音量 -" : "音量 +");
        if (cloakActive) bindCloakInfo();
    }

    private void bindDeviceHeader(String name, int color) {
        GradientDrawable dot = new GradientDrawable();
        dot.setShape(GradientDrawable.OVAL);
        dot.setColor(color);
        deviceDotView.setBackground(dot);
        devicePillNameTv.setText(name);
        connectionLabel.setTextColor(color == cWarn ? (isDarkTheme ? cWarn : 0xff92400e)
                : (color == cDanger ? cDanger : cMuted));
    }

    private void bindWifiState() {
        RemoteDeviceTarget active = RemotePrefs.resolveActiveDevice(this);
        String name;
        int color = cDanger;
        String label;
        if (active == null) {
            name = "未连接 Kindle";
            label = "请先在主页连接 Kindle";
        } else if (!active.online) {
            name = active.displayName + " · 离线";
            label = "设备离线 · 点按切换";
        } else if (active.sleeping || !lastErrorMsg.isEmpty()) {
            color = cWarn;
            name = active.displayName + (active.sleeping ? " · 已休眠" : " · 异常");
            label = active.sleeping ? "Kindle 已休眠" : lastErrorMsg;
        } else {
            color = cOk;
            String bat = active.batteryLevel >= 0 ? (" · " + active.batteryLevel + "%") : "";
            name = active.displayName + " · 已连接" + bat;
            label = "已连接";
        }
        bindDeviceHeader(name, color);
        boolean connectedClean = color == cOk && "已连接".equals(label);
        statusRow.setVisibility(connectedClean ? View.GONE : View.VISIBLE);
        styleConnectionAction(active == null || !active.online);
        connectionLabel.setText(label);
        connectionLabel.setClickable(!connectedClean);
    }

    private LinearLayout buildBottomRunningBar() {
        LinearLayout bar = new LinearLayout(this);
        bar.setOrientation(LinearLayout.HORIZONTAL);
        bar.setClipChildren(false);
        bar.setClipToPadding(false);

        LinearLayout bgCard = new LinearLayout(this);
        bgCard.setOrientation(LinearLayout.HORIZONTAL);
        bgCard.setGravity(Gravity.CENTER_VERTICAL);
        bgCard.setPadding(dp(12), dp(11), dp(10), dp(11));
        bgCard.setBackground(makeRoundedCardBg(cCard, cBorder, dp(18)));
        bgCard.setElevation(dp(1));

        LinearLayout textCol = new LinearLayout(this);
        textCol.setOrientation(LinearLayout.VERTICAL);
        TextView titleTv = new TextView(this);
        titleTv.setText("息屏翻页");
        titleTv.setTextColor(cInk);
        titleTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13.5f);
        titleTv.setTypeface(Typeface.DEFAULT_BOLD);
        titleTv.setSingleLine(true);
        textCol.addView(titleTv);

        bgStatusSubTv = new TextView(this);
        bgStatusSubTv.setTextColor(cMuted);
        bgStatusSubTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11f);
        bgStatusSubTv.setSingleLine(true);
        bgStatusSubTv.setEllipsize(TextUtils.TruncateAt.END);
        textCol.addView(bgStatusSubTv);

        bgCard.addView(textCol, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        screenSwitch = new ToggleSwitchView(false);
        screenSwitch.setContentDescription("息屏音量键翻页");
        screenSwitch.setOnClickListener(v -> {
            RemoteHaptics.vibratePress(this);
            toggleLockscreenMode();
            bindAllState();
        });
        bgCard.addView(screenSwitch);
        bgCard.setOnClickListener(v -> {
            RemoteHaptics.vibratePress(this);
            toggleLockscreenMode();
            bindAllState();
        });
        LinearLayout.LayoutParams bgLp = new LinearLayout.LayoutParams(
                0, ViewGroup.LayoutParams.MATCH_PARENT, 1.45f);
        bgLp.setMarginEnd(dp(10));
        bar.addView(bgCard, bgLp);

        cloakQuickCard = new LinearLayout(this);
        cloakQuickCard.setOrientation(LinearLayout.VERTICAL);
        cloakQuickCard.setGravity(Gravity.CENTER_VERTICAL);
        cloakQuickCard.setPadding(dp(12), dp(11), dp(12), dp(11));
        cloakQuickCard.setBackground(makeRippleRoundedBg(cCard, cBorder, cRipple, dp(18)));
        cloakQuickCard.setElevation(dp(1));
        cloakQuickCard.setContentDescription("黑屏触控");

        LinearLayout cloakHead = new LinearLayout(this);
        cloakHead.setOrientation(LinearLayout.HORIZONTAL);
        cloakHead.setGravity(Gravity.CENTER_VERTICAL);
        TextView cloakTitleTv = new TextView(this);
        cloakTitleTv.setText("黑屏触控");
        cloakTitleTv.setTextColor(cInk);
        cloakTitleTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13.5f);
        cloakTitleTv.setTypeface(Typeface.DEFAULT_BOLD);
        cloakTitleTv.setSingleLine(true);
        cloakHead.addView(cloakTitleTv, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        TextView cloakChevronTv = new TextView(this);
        cloakChevronTv.setText("›");
        cloakChevronTv.setTextColor(cMuted);
        cloakChevronTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 14f);
        cloakHead.addView(cloakChevronTv);
        cloakQuickCard.addView(cloakHead);

        TextView cloakSubTv = new TextView(this);
        cloakSubTv.setText("纯黑省电");
        cloakSubTv.setTextColor(cMuted);
        cloakSubTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11f);
        cloakSubTv.setSingleLine(true);
        cloakQuickCard.addView(cloakSubTv);

        cloakQuickCard.setOnClickListener(v -> {
            RemoteHaptics.vibratePress(this);
            if (RemotePrefs.useBluetooth(this) && !ble.ready()) {
                android.widget.Toast.makeText(this, "请先连接蓝牙设备", android.widget.Toast.LENGTH_SHORT).show();
                return;
            }
            enterCloakMode();
        });
        bar.addView(cloakQuickCard, new LinearLayout.LayoutParams(
                0, ViewGroup.LayoutParams.MATCH_PARENT, 1f));
        return bar;
    }

    private void handleAttemptClose() {
        if (!RemotePrefs.isBgActive(this)) {
            if (RemotePrefs.useBluetooth(this) && (ble.ready() || ble.confirmed())) {
                pendingExitToast = "已退出蓝牙翻页，重新进入即可继续使用";
            }
            finish();
            return;
        }
        showExitConfirmSheet();
    }

    private void showExitConfirmSheet() {
        LinearLayout sheet = buildBottomSheetContainer();

        TextView titleTv = new TextView(this);
        titleTv.setText("息屏音量键翻页正在运行");
        titleTv.setTextColor(cInk);
        titleTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 17f);
        titleTv.setTypeface(Typeface.DEFAULT_BOLD);
        titleTv.setPadding(dp(4), dp(4), dp(4), dp(10));
        sheet.addView(titleTv);

        LinearLayout infoCard = makeSheetSectionCard();
        TextView msgTv = new TextView(this);
        msgTv.setText("直接返回后，手机锁屏时仍可继续用音量键控制 Kindle 翻页；如需彻底关闭并清除通知栏，请选择停止并退出。");
        msgTv.setTextColor(cMuted);
        msgTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13f);
        msgTv.setLineSpacing(dp(3), 1f);
        infoCard.addView(msgTv);
        sheet.addView(infoCard);

        TextView keepBtn = new TextView(this);
        keepBtn.setText("保持后台运行并返回");
        keepBtn.setTextColor(cPrimaryText);
        keepBtn.setTextSize(TypedValue.COMPLEX_UNIT_SP, 14.5f);
        keepBtn.setTypeface(Typeface.DEFAULT_BOLD);
        keepBtn.setGravity(Gravity.CENTER);
        keepBtn.setPadding(dp(16), dp(13), dp(16), dp(13));
        keepBtn.setBackground(makeRippleRoundedBg(cPrimary, Color.TRANSPARENT, cRipple, dp(16)));
        keepBtn.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                RemoteHaptics.vibratePress(RemoteTurnActivity.this);
                dismissSheet();
                finish();
            }
        });
        LinearLayout.LayoutParams kLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        kLp.topMargin = dp(4);
        kLp.bottomMargin = dp(8);
        sheet.addView(keepBtn, kLp);

        int dangerInk = isDarkTheme ? Color.parseColor("#F87171") : Color.parseColor("#DC2626");
        int dangerBg = isDarkTheme ? 0x22EF4444 : 0x12DC2626;
        int dangerStroke = isDarkTheme ? 0x4DF87171 : 0x33DC2626;
        TextView stopExitBtn = new TextView(this);
        stopExitBtn.setText("停止后台服务并退出");
        stopExitBtn.setTextColor(dangerInk);
        stopExitBtn.setTextSize(TypedValue.COMPLEX_UNIT_SP, 14f);
        stopExitBtn.setTypeface(Typeface.DEFAULT_BOLD);
        stopExitBtn.setGravity(Gravity.CENTER);
        stopExitBtn.setPadding(dp(16), dp(12.5f), dp(16), dp(12.5f));
        stopExitBtn.setBackground(makeRippleRoundedBg(dangerBg, dangerStroke, cRipple, dp(16)));
        stopExitBtn.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                RemoteHaptics.vibratePress(RemoteTurnActivity.this);
                RemoteVolumeService.stop(RemoteTurnActivity.this);
                dismissSheet();
                finish();
            }
        });
        LinearLayout.LayoutParams sLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        sLp.bottomMargin = dp(6);
        sheet.addView(stopExitBtn, sLp);

        TextView stayBtn = new TextView(this);
        stayBtn.setText("留在此页");
        stayBtn.setTextColor(cMuted);
        stayBtn.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13.5f);
        stayBtn.setGravity(Gravity.CENTER);
        stayBtn.setPadding(dp(16), dp(10), dp(16), dp(6));
        stayBtn.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                dismissSheet();
            }
        });
        sheet.addView(stayBtn, new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));

        presentBottomSheet(sheet);
    }

    private void toggleLockscreenMode() {
        if (RemotePrefs.isBgActive(this)) {
            RemoteVolumeService.stop(this);
            bindAllState();
            return;
        }
        startLockscreenModeInternal();
    }

    private void startLockscreenModeInternal() {
        if (RemotePrefs.useBluetooth(this) && (!BleRemote.allowed(this) || !ble.running())) {
            android.widget.Toast.makeText(this, "请先连接蓝牙设备", android.widget.Toast.LENGTH_SHORT).show();
            showBleOptions();
            return;
        }
        String engine = RemotePrefs.getBgEngine(this);
        if (RemotePrefs.ENGINE_ACCESSIBILITY.equals(engine)
                && !RemoteVolumeAccessibilityService.isServiceEnabled(this)) {
            showAccessibilityGuideSheet();
            return;
        }
        if (Build.VERSION.SDK_INT >= 33 && checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS)
                != PackageManager.PERMISSION_GRANTED) {
            requestPermissions(new String[]{Manifest.permission.POST_NOTIFICATIONS}, REQ_NOTIF_PERM);
            return;
        }
        RemoteVolumeService.start(this);
        bindAllState();
    }

    private void showAccessibilityGuideSheet() {
        showAccessibilityGuideSheet(RemoteAccessibilityGuide.GuideMode.INITIAL);
    }

    private void showAccessibilityGuideSheet(RemoteAccessibilityGuide.GuideMode mode) {
        final RemoteAccessibilityGuide.BrandGuide brand = RemoteAccessibilityGuide.resolveBrandGuide(
                Build.MANUFACTURER, Build.BRAND);
        final RemoteAccessibilityGuide.RestrictedState restrictedState = RemoteAccessibilityGuide.probeRestrictedState(this);
        final boolean api33Plus = Build.VERSION.SDK_INT >= 33;

        final Runnable openAppInfoAction = new Runnable() {
            @Override
            public void run() {
                RemoteHaptics.vibratePress(RemoteTurnActivity.this);
                pendingReturnFromAppInfo = true;
                pendingEnableBgAfterAccessibility = false;
                dismissSheet();
                try {
                    Intent it = new Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS);
                    it.setData(Uri.fromParts("package", getPackageName(), null));
                    startActivity(it);
                } catch (Exception ignored) {
                    pendingReturnFromAppInfo = false;
                    lastErrorMsg = "无法打开应用信息页，请手动前往设置-应用管理";
                    bindAllState();
                }
            }
        };
        final Runnable openAccessibilityAction = new Runnable() {
            @Override
            public void run() {
                RemoteHaptics.vibratePress(RemoteTurnActivity.this);
                pendingEnableBgAfterAccessibility = true;
                pendingReturnFromAppInfo = false;
                dismissSheet();
                try {
                    startActivity(new Intent(Settings.ACTION_ACCESSIBILITY_SETTINGS));
                } catch (Exception ignored) {
                    pendingEnableBgAfterAccessibility = false;
                    lastErrorMsg = "无法打开无障碍设置，请手动前往系统设置";
                    bindAllState();
                }
            }
        };

        LinearLayout sheet = buildBottomSheetContainer();

        final String titleText;
        final String bodyText;
        final String primaryText;
        final Runnable primaryAction;
        final String secondaryText;
        final Runnable secondaryAction;

        if (!api33Plus || (mode == RemoteAccessibilityGuide.GuideMode.INITIAL
                && restrictedState == RemoteAccessibilityGuide.RestrictedState.ALLOWED)) {
            titleText = "开启无障碍翻页服务";
            bodyText = brand.accessibilityEntryHint + "\n\n如不想开无障碍，也可直接改用免权限的「媒体通道」。";
            primaryText = "前往无障碍设置开启";
            primaryAction = openAccessibilityAction;
            secondaryText = null;
            secondaryAction = null;
        } else if (mode == RemoteAccessibilityGuide.GuideMode.RETURNED_BLOCKED) {
            titleText = "刚才在无障碍里打不开？";
            bodyText = "非应用商店安装会被系统默认灰显拦截（刚才点过一次后，解除入口通常已出现）：\n"
                    + "1. 点下方进入应用信息，" + brand.appInfoPathHint + "\n"
                    + "2. 验证锁屏密码后返回本页，即可开启无障碍";
            primaryText = "1. 打开应用信息（允许受限设置）";
            primaryAction = openAppInfoAction;
            secondaryText = "再去无障碍设置试试";
            secondaryAction = openAccessibilityAction;
        } else if (mode == RemoteAccessibilityGuide.GuideMode.RETURNED_FROM_APP_INFO) {
            titleText = "已返回，现在开启无障碍";
            bodyText = brand.accessibilityEntryHint + "\n开启后返回本页会自动激活锁屏翻页。";
            primaryText = "前往无障碍设置开启";
            primaryAction = openAccessibilityAction;
            secondaryText = "再检查「允许受限设置」";
            secondaryAction = openAppInfoAction;
        } else if (brand.appInfoFirst) {
            titleText = "开启无障碍翻页服务";
            bodyText = "非商店安装首次开启需两步：\n"
                    + "1. " + brand.appInfoPathHint + "\n"
                    + "2. 返回后进入无障碍，" + brand.accessibilityEntryHint;
            primaryText = "1. 打开应用信息（允许受限设置）";
            primaryAction = openAppInfoAction;
            secondaryText = "2. 前往无障碍设置开启";
            secondaryAction = openAccessibilityAction;
        } else {
            titleText = "开启无障碍翻页服务";
            bodyText = "1. 点下方进入无障碍，" + brand.accessibilityEntryHint + "\n"
                    + "2. 若开关灰显提示「受限设置」，直接返回本页即可一键解除受限";
            primaryText = "1. 前往无障碍设置开启";
            primaryAction = openAccessibilityAction;
            secondaryText = "直接去应用信息解除受限";
            secondaryAction = openAppInfoAction;
        }

        TextView titleTv = new TextView(this);
        titleTv.setText(titleText);
        titleTv.setTextColor(cInk);
        titleTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 17f);
        titleTv.setTypeface(Typeface.DEFAULT_BOLD);
        titleTv.setPadding(dp(4), dp(4), dp(4), dp(10));
        sheet.addView(titleTv);

        LinearLayout infoCard = makeSheetSectionCard();
        TextView msgTv = new TextView(this);
        msgTv.setText(bodyText);
        msgTv.setTextColor(cMuted);
        msgTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13f);
        msgTv.setLineSpacing(dp(3), 1f);
        infoCard.addView(msgTv);
        sheet.addView(infoCard);

        TextView primaryBtn = new TextView(this);
        primaryBtn.setText(primaryText);
        primaryBtn.setTextColor(cPrimaryText);
        primaryBtn.setTextSize(TypedValue.COMPLEX_UNIT_SP, 14f);
        primaryBtn.setTypeface(Typeface.DEFAULT_BOLD);
        primaryBtn.setGravity(Gravity.CENTER);
        primaryBtn.setPadding(dp(16), dp(12.5f), dp(16), dp(12.5f));
        primaryBtn.setBackground(makeRippleRoundedBg(cPrimary, Color.TRANSPARENT, cRipple, dp(16)));
        primaryBtn.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                primaryAction.run();
            }
        });
        LinearLayout.LayoutParams pLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        pLp.topMargin = dp(4);
        pLp.bottomMargin = dp(8);
        sheet.addView(primaryBtn, pLp);

        if (secondaryText != null && secondaryAction != null) {
            TextView secondaryBtn = new TextView(this);
            secondaryBtn.setText(secondaryText);
            secondaryBtn.setTextColor(cInk);
            secondaryBtn.setTextSize(TypedValue.COMPLEX_UNIT_SP, 14f);
            secondaryBtn.setTypeface(Typeface.DEFAULT_BOLD);
            secondaryBtn.setGravity(Gravity.CENTER);
            secondaryBtn.setPadding(dp(16), dp(12.5f), dp(16), dp(12.5f));
            secondaryBtn.setBackground(makeRippleRoundedBg(cSurface, cBorder, cRipple, dp(16)));
            secondaryBtn.setOnClickListener(new View.OnClickListener() {
                @Override
                public void onClick(View v) {
                    secondaryAction.run();
                }
            });
            LinearLayout.LayoutParams sLp = new LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
            sLp.bottomMargin = dp(8);
            sheet.addView(secondaryBtn, sLp);
        }

        TextView mediaBtn = new TextView(this);
        mediaBtn.setText("改用媒体通道（免无障碍）");
        mediaBtn.setTextColor(cInk);
        mediaBtn.setTextSize(TypedValue.COMPLEX_UNIT_SP, 14f);
        mediaBtn.setTypeface(Typeface.DEFAULT_BOLD);
        mediaBtn.setGravity(Gravity.CENTER);
        mediaBtn.setPadding(dp(16), dp(12), dp(16), dp(12));
        mediaBtn.setBackground(makeRippleRoundedBg(cSurface, cBorder, cRipple, dp(16)));
        mediaBtn.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                RemoteHaptics.vibratePress(RemoteTurnActivity.this);
                pendingEnableBgAfterAccessibility = false;
                pendingReturnFromAppInfo = false;
                RemotePrefs.setBgEngine(RemoteTurnActivity.this, RemotePrefs.ENGINE_MEDIA);
                startLockscreenModeInternal();
                dismissSheet();
                bindAllState();
            }
        });
        LinearLayout.LayoutParams mLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        mLp.bottomMargin = dp(6);
        sheet.addView(mediaBtn, mLp);

        TextView cancelBtn = new TextView(this);
        cancelBtn.setText("暂不开启");
        cancelBtn.setTextColor(cMuted);
        cancelBtn.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13.5f);
        cancelBtn.setGravity(Gravity.CENTER);
        cancelBtn.setPadding(dp(16), dp(10), dp(16), dp(6));
        cancelBtn.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                pendingEnableBgAfterAccessibility = false;
                pendingReturnFromAppInfo = false;
                dismissSheet();
            }
        });
        sheet.addView(cancelBtn, new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));

        presentBottomSheet(sheet);
    }

    @Override
    public void onBleChanged() {
        if (RemotePrefs.useBluetooth(this)) bindAllState();
    }

    @Override
    public void onTurnResult(String deviceId, String direction, TurnPageResult result) {
        if (result == null || BleRemote.ID.equals(deviceId) != RemotePrefs.useBluetooth(this)) return;
        if (result.ok) {
            lastErrorMsg = "";
            if (cloakActive && cloakPulseTv != null) {
                String dirLabel = "prev".equals(direction) ? "上一页" : "下一页";
                uiHandler.removeCallbacks(clearCloakPulseTask);
                cloakPulseTv.setText("已发送 · " + dirLabel);
                cloakPulseTv.setTextColor(Color.parseColor("#E5E7EB"));
                uiHandler.postDelayed(clearCloakPulseTask, 900L);
            }
        } else {
            String err = !result.error.isEmpty() ? result.error : "翻页失败";
            lastErrorMsg = err;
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
        lastErrorMsg = "";
        bindAllState();
    }

    @Override
    public void onBgStateChanged(boolean active, String engine) {
        bindAllState();
    }

    private void showDeviceSwitcherSheet() {
        if (RemotePrefs.useBluetooth(this)) {
            showBleOptions();
            return;
        }
        List<RemoteDeviceTarget> list = RemotePrefs.loadDevices(this);
        String activeId = RemotePrefs.getActiveDeviceId(this);

        LinearLayout sheet = buildBottomSheetContainer();
        LinearLayout header = new LinearLayout(this);
        header.setOrientation(LinearLayout.HORIZONTAL);
        header.setGravity(Gravity.CENTER_VERTICAL);
        header.setPadding(dp(4), dp(4), dp(4), dp(12));

        TextView title = new TextView(this);
        title.setText("设备管理");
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
                        RemoteTurnDispatcher.getInstance().notifyTargetChanged(d);
                        if (RemotePrefs.isBgActive(RemoteTurnActivity.this)) {
                            RemoteVolumeService.syncNotification(RemoteTurnActivity.this);
                        }
                        dismissSheet();
                        bindAllState();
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
        final RemoteDeviceTarget active = RemotePrefs.useBluetooth(this) ? null : RemotePrefs.resolveActiveDevice(this);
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

        // Card 1: 锁屏与黑屏
        LinearLayout lockCard = makeSheetSectionCard();
        TextView engineTitle = new TextView(this);
        engineTitle.setText("息屏音量键通道");
        engineTitle.setTextSize(14f);
        engineTitle.setTextColor(cInk);
        engineTitle.setTypeface(Typeface.DEFAULT_BOLD);
        lockCard.addView(engineTitle);

        // Compact 2-segment lockscreen engine selector
        final boolean accEnabled = RemoteVolumeAccessibilityService.isServiceEnabled(this);

        LinearLayout segTrack = new LinearLayout(this);
        segTrack.setOrientation(LinearLayout.HORIZONTAL);
        segTrack.setPadding(dp(3), dp(3), dp(3), dp(3));
        segTrack.setBackground(makeRoundedCardBg(cSurface, cBorder, dp(13)));
        LinearLayout.LayoutParams segLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        segLp.topMargin = dp(10);
        segTrack.setLayoutParams(segLp);

        final TextView segMedia = new TextView(this);
        final TextView segAcc = new TextView(this);
        final TextView engineHintTv = new TextView(this);

        segMedia.setText("媒体通道");
        segMedia.setGravity(Gravity.CENTER);
        segMedia.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
        segMedia.setTypeface(Typeface.DEFAULT_BOLD);
        segMedia.setPadding(dp(8), dp(7), dp(8), dp(7));

        segAcc.setText(accEnabled ? "无障碍" : "无障碍 · 去开启");
        segAcc.setGravity(Gravity.CENTER);
        segAcc.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
        segAcc.setTypeface(Typeface.DEFAULT_BOLD);
        segAcc.setPadding(dp(8), dp(7), dp(8), dp(7));

        final Runnable refreshSegStyle = new Runnable() {
            @Override
            public void run() {
                boolean isAcc = RemotePrefs.ENGINE_ACCESSIBILITY.equals(RemotePrefs.getBgEngine(RemoteTurnActivity.this));
                segMedia.setTextColor(!isAcc ? cInk : cMuted);
                segMedia.setBackground(!isAcc ? makeRoundedCardBg(cCard, cBorder, dp(10)) : null);
                segAcc.setTextColor(isAcc ? cInk : cMuted);
                segAcc.setBackground(isAcc ? makeRoundedCardBg(cCard, cBorder, dp(10)) : null);
                engineHintTv.setText(isAcc
                        ? "亮屏使用无障碍，息屏切到媒体通道，可能影响音乐"
                        : "无需无障碍权限，可能中断音乐播放");
            }
        };

        segMedia.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                RemoteHaptics.vibratePress(RemoteTurnActivity.this);
                RemotePrefs.setBgEngine(RemoteTurnActivity.this, RemotePrefs.ENGINE_MEDIA);
                if (RemotePrefs.isBgActive(RemoteTurnActivity.this)
                        && (!RemotePrefs.useBluetooth(RemoteTurnActivity.this)
                        || (BleRemote.allowed(RemoteTurnActivity.this) && ble.running()))) {
                    startLockscreenModeInternal();
                }
                refreshSegStyle.run();
                bindAllState();
            }
        });
        segAcc.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                RemoteHaptics.vibratePress(RemoteTurnActivity.this);
                RemotePrefs.setBgEngine(RemoteTurnActivity.this, RemotePrefs.ENGINE_ACCESSIBILITY);
                refreshSegStyle.run();
                if (!RemoteVolumeAccessibilityService.isServiceEnabled(RemoteTurnActivity.this)) {
                    if (RemotePrefs.isBgActive(RemoteTurnActivity.this)) {
                        RemoteVolumeService.stop(RemoteTurnActivity.this);
                    }
                    showAccessibilityGuideSheet();
                } else {
                    if (RemotePrefs.isBgActive(RemoteTurnActivity.this)
                            && (!RemotePrefs.useBluetooth(RemoteTurnActivity.this)
                            || (BleRemote.allowed(RemoteTurnActivity.this) && ble.running()))) {
                        startLockscreenModeInternal();
                    }
                }
                bindAllState();
            }
        });

        segTrack.addView(segMedia, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
        segTrack.addView(segAcc, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
        lockCard.addView(segTrack);

        engineHintTv.setTextColor(cMuted);
        engineHintTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11.5f);
        engineHintTv.setPadding(dp(2), dp(6), dp(2), 0);
        lockCard.addView(engineHintTv);
        refreshSegStyle.run();

        // Idle Auto-Stop 4-segment selector
        TextView idleTitleTv = new TextView(this);
        idleTitleTv.setText("空闲自动停止");
        idleTitleTv.setTextColor(cInk);
        idleTitleTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
        idleTitleTv.setTypeface(Typeface.DEFAULT_BOLD);
        idleTitleTv.setPadding(dp(2), dp(12), dp(2), dp(6));
        lockCard.addView(idleTitleTv);

        LinearLayout idleTrack = new LinearLayout(this);
        idleTrack.setOrientation(LinearLayout.HORIZONTAL);
        idleTrack.setPadding(dp(3), dp(3), dp(3), dp(3));
        idleTrack.setBackground(makeRoundedCardBg(cSurface, cBorder, dp(13)));

        final int[] idleVals = new int[]{0, 15, 30, 60};
        final String[] idleLabels = new String[]{"关闭", "15分", "30分", "60分"};
        final TextView[] idleBtns = new TextView[idleVals.length];

        final Runnable refreshIdleStyle = new Runnable() {
            @Override
            public void run() {
                int curMin = RemotePrefs.getIdleStopMinutes(RemoteTurnActivity.this);
                for (int i = 0; i < idleVals.length; i++) {
                    boolean sel = idleVals[i] == curMin;
                    idleBtns[i].setTextColor(sel ? cInk : cMuted);
                    idleBtns[i].setBackground(sel ? makeRoundedCardBg(cCard, cBorder, dp(10)) : null);
                }
            }
        };

        for (int i = 0; i < idleVals.length; i++) {
            final int val = idleVals[i];
            TextView btn = new TextView(this);
            btn.setText(idleLabels[i]);
            btn.setGravity(Gravity.CENTER);
            btn.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12f);
            btn.setTypeface(Typeface.DEFAULT_BOLD);
            btn.setPadding(dp(4), dp(6), dp(4), dp(6));
            btn.setOnClickListener(new View.OnClickListener() {
                @Override
                public void onClick(View v) {
                    RemoteHaptics.vibratePress(RemoteTurnActivity.this);
                    RemotePrefs.setIdleStopMinutes(RemoteTurnActivity.this, val);
                    if (RemotePrefs.isBgActive(RemoteTurnActivity.this)) {
                        RemoteVolumeService.syncNotification(RemoteTurnActivity.this);
                    }
                    refreshIdleStyle.run();
                    bindAllState();
                }
            });
            idleBtns[i] = btn;
            idleTrack.addView(btn, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
        }
        lockCard.addView(idleTrack);
        refreshIdleStyle.run();
        content.addView(lockCard);

        // Card 2: 按键与校准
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

        keyCard.addView(makeHairlineSep());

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
        hapSub.setText(RemotePrefs.useBluetooth(this) ? "按压轻震 · 发送失败双短震" : "按压轻震 · 休眠或失败双短震");
        hapSub.setTextColor(cMuted);
        hapSub.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12f);
        hapCol.addView(hapSub);
        hapRow.addView(hapCol, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        final ToggleSwitchView hapticSwitch = new ToggleSwitchView(RemotePrefs.isHapticEnabled(this));
        hapticSwitch.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                boolean next = !RemotePrefs.isHapticEnabled(RemoteTurnActivity.this);
                RemotePrefs.setHapticEnabled(RemoteTurnActivity.this, next);
                hapticSwitch.setChecked(next, true);
                if (next) RemoteHaptics.vibratePress(RemoteTurnActivity.this);
            }
        });
        hapRow.addView(hapticSwitch);
        keyCard.addView(hapRow);

        if (!RemotePrefs.useBluetooth(this)) addWifiCalibration(keyCard, tapCfg, devId);
        content.addView(keyCard);
        scroll.addView(content);
        sheet.addView(scroll);
        presentBottomSheet(sheet);
    }

    private void addWifiCalibration(LinearLayout keyCard, DeviceTapConfig tapCfg, String devId) {
        keyCard.addView(makeHairlineSep());
        LinearLayout calHeaderRow = new LinearLayout(this);
        calHeaderRow.setOrientation(LinearLayout.HORIZONTAL);
        calHeaderRow.setGravity(Gravity.CENTER_VERTICAL);
        calHeaderRow.setPadding(0, dp(2), 0, dp(2));

        final TextView calTitle = new TextView(this);
        calTitle.setText("▸ 触控点位校准");
        calTitle.setTextColor(cInk);
        calTitle.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13.5f);
        calTitle.setTypeface(Typeface.DEFAULT_BOLD);
        calHeaderRow.addView(calTitle, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        final TextView calValTv = new TextView(this);
        calValTv.setText(tapCfg.marginPct + "% / " + (100 - tapCfg.marginPct) + "%");
        calValTv.setTextColor(cMuted);
        calValTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
        calValTv.setTypeface(Typeface.MONOSPACE);
        calHeaderRow.addView(calValTv);
        keyCard.addView(calHeaderRow);

        final LinearLayout calBody = new LinearLayout(this);
        calBody.setOrientation(LinearLayout.VERTICAL);
        calBody.setVisibility(View.GONE);
        calBody.setPadding(0, dp(8), 0, 0);

        SeekBar marginSeek = new SeekBar(this);
        marginSeek.setMax(22); // 10..32
        marginSeek.setProgress(Math.max(0, Math.min(22, tapCfg.marginPct - 10)));
        marginSeek.setPadding(dp(4), dp(4), dp(4), dp(8));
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
        calBody.addView(marginSeek);

        LinearLayout invRow = new LinearLayout(this);
        invRow.setOrientation(LinearLayout.HORIZONTAL);
        invRow.setGravity(Gravity.CENTER_VERTICAL);
        invRow.setPadding(0, dp(2), 0, dp(10));
        TextView invLabel = new TextView(this);
        invLabel.setText("左右方向反转");
        invLabel.setTextColor(cMuted);
        invLabel.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
        invRow.addView(invLabel, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        final ToggleSwitchView invSwitch = new ToggleSwitchView(tapCfg.invertX);
        invSwitch.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                RemoteHaptics.vibratePress(RemoteTurnActivity.this);
                tapCfg.invertX = !tapCfg.invertX;
                RemotePrefs.saveTapConfig(RemoteTurnActivity.this, devId, tapCfg);
                invSwitch.setChecked(tapCfg.invertX, true);
            }
        });
        invRow.addView(invSwitch);
        calBody.addView(invRow);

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
        calBody.addView(testRow);

        calHeaderRow.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                RemoteHaptics.vibratePress(RemoteTurnActivity.this);
                boolean open = calBody.getVisibility() != View.VISIBLE;
                calBody.setVisibility(open ? View.VISIBLE : View.GONE);
                calTitle.setText(open ? "▾ 触控点位校准" : "▸ 触控点位校准");
            }
        });
        keyCard.addView(calBody);
    }

    private final class ToggleSwitchView extends FrameLayout implements android.widget.Checkable {
        private final GradientDrawable trackBg;
        private final View thumb;
        private boolean checked;

        ToggleSwitchView(boolean initialChecked) {
            super(RemoteTurnActivity.this);
            this.checked = initialChecked;
            int trackW = dp(46);
            int trackH = dp(26);
            int thumbSize = dp(20);
            setLayoutParams(new LinearLayout.LayoutParams(trackW, trackH));
            trackBg = new GradientDrawable();
            trackBg.setCornerRadius(trackH / 2f);
            setBackground(trackBg);

            thumb = new View(RemoteTurnActivity.this);
            GradientDrawable thumbBg = new GradientDrawable();
            thumbBg.setShape(GradientDrawable.OVAL);
            thumbBg.setColor(Color.WHITE);
            thumb.setBackground(thumbBg);
            thumb.setElevation(dp(2));
            FrameLayout.LayoutParams tLp = new FrameLayout.LayoutParams(thumbSize, thumbSize, Gravity.CENTER_VERTICAL);
            addView(thumb, tLp);

            setChecked(initialChecked, false);
        }

        @Override public boolean isChecked() { return checked; }

        @Override public void setChecked(boolean checked) { setChecked(checked, false); }

        @Override public void toggle() { setChecked(!checked, true); }

        void setChecked(boolean val, boolean animate) {
            this.checked = val;
            float targetX = val ? dp(23) : dp(3);
            trackBg.setColor(val ? cPrimary : cBorder);
            if (thumb.getBackground() instanceof GradientDrawable) {
                ((GradientDrawable) thumb.getBackground()).setColor(val ? cPrimaryText : cCard);
            }
            if (animate) {
                thumb.animate().cancel();
                thumb.animate()
                        .translationX(targetX)
                        .setDuration(160L)
                        .setInterpolator(new PathInterpolator(0.2f, 0.9f, 0.2f, 1f))
                        .start();
            } else {
                thumb.setTranslationX(targetX);
            }
        }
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
        final boolean alreadyVisible = sheetOverlay.getVisibility() == View.VISIBLE && !sheetClosing;
        sheetClosing = false;
        sheetScrim.animate().cancel();
        sheetHolder.removeAllViews();

        FrameLayout.LayoutParams lp = new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT, Gravity.BOTTOM);
        sheetHolder.addView(sheet, lp);
        sheetOverlay.setVisibility(View.VISIBLE);

        if (!alreadyVisible) {
            sheetScrim.setAlpha(0f);
            sheetScrim.animate().alpha(1f).setDuration(200L).start();
        } else {
            sheetScrim.setAlpha(1f);
        }

        sheet.getViewTreeObserver().addOnPreDrawListener(new ViewTreeObserver.OnPreDrawListener() {
            @Override
            public boolean onPreDraw() {
                if (sheet.getViewTreeObserver().isAlive()) {
                    sheet.getViewTreeObserver().removeOnPreDrawListener(this);
                }
                int h = sheet.getHeight() > 0 ? sheet.getHeight() : dp(420);
                sheet.setTranslationY(h);
                sheet.animate()
                        .translationY(0f)
                        .setDuration(260L)
                        .setInterpolator(new PathInterpolator(0.18f, 0.92f, 0.22f, 1f))
                        .start();
                return false;
            }
        });
    }

    private void dismissSheet() {
        pairingStatus = pairingAction = bleSheetDeviceTv = bleSheetGuideTv = bleSheetSwitchBtn = null;
        bleSheetDot = null;
        bleSheetOpenedUnpaired = false;
        if (sheetClosing || sheetOverlay.getVisibility() != View.VISIBLE) return;
        sheetClosing = true;
        final View child = sheetHolder.getChildCount() > 0 ? sheetHolder.getChildAt(0) : null;
        sheetScrim.animate().cancel();
        sheetScrim.animate().alpha(0f).setDuration(210L).start();

        if (child != null) {
            int dropDist = Math.max(child.getHeight(), dp(320)) + dp(24);
            child.animate().cancel();
            child.animate()
                    .translationY(dropDist)
                    .setDuration(220L)
                    .setInterpolator(new PathInterpolator(0.4f, 0f, 1f, 1f))
                    .withEndAction(new Runnable() {
                        @Override
                        public void run() {
                            sheetOverlay.setVisibility(View.GONE);
                            sheetHolder.removeAllViews();
                            sheetClosing = false;
                        }
                    })
                    .start();
        } else {
            sheetOverlay.setVisibility(View.GONE);
            sheetHolder.removeAllViews();
            sheetClosing = false;
        }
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
