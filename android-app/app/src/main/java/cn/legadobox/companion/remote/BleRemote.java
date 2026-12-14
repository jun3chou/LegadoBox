package cn.legadobox.companion.remote;

import android.Manifest;
import android.bluetooth.BluetoothAdapter;
import android.bluetooth.BluetoothDevice;
import android.bluetooth.BluetoothManager;
import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.content.IntentFilter;
import android.content.pm.PackageManager;
import android.os.Build;
import android.os.Handler;
import android.os.Looper;
import android.os.PowerManager;
import android.os.SystemClock;

import cn.legadobox.companion.net.KindleBoxApi.TurnPageResult;

/** Main-thread owner. The screen and the explicitly enabled volume service share one server. */
final class BleRemote {
    static final String ID = "bluetooth:click";
    static final BleRemote INSTANCE = new BleRemote();
    private final Handler main = new Handler(Looper.getMainLooper());
    private android.app.Application app;
    private ClickPeripheral link;
    private boolean visible, registered, stopped, retryPending;
    private boolean pairingTimedOut, bondLost;
    private String ignoredPeerToken = "";
    boolean pairingTimedOut() { return pairingTimedOut; }
    boolean bondLost() { return bondLost; }
    long pairingSeconds() { return link == null ? 0 : link.pairingSeconds(); }

    private int attempts;
    private String state = "未连接";
    private boolean ready;
    private String pending;
    private boolean backgroundKey;
    private long sentAt;
    private PowerManager.WakeLock keyLock;

    private BleRemote() {}

    static boolean allowed(Context ctx) {
        return Build.VERSION.SDK_INT < 31 ||
                (ctx.checkSelfPermission(Manifest.permission.BLUETOOTH_ADVERTISE) == PackageManager.PERMISSION_GRANTED
                && ctx.checkSelfPermission(Manifest.permission.BLUETOOTH_CONNECT) == PackageManager.PERMISSION_GRANTED);
    }

    String state() { return state; }
    boolean ready() { return ready; }
    boolean confirmed() { return ready && link != null && link.confirmed(); }
    boolean running() { return link != null || retryPending; }
    String deviceName() {
        if (link != null) return link.deviceName();
        return app != null ? ClickPeripheral.bondedDeviceName(app) : "蓝牙设备";
    }

    boolean isBluetoothOff() {
        if (app == null) return false;
        BluetoothManager manager = app.getSystemService(BluetoothManager.class);
        BluetoothAdapter adapter = manager == null ? null : manager.getAdapter();
        return adapter != null && !adapter.isEnabled();
    }

    void visible(Context context, boolean shown) {
        visible = shown;
        sync(context);
    }

    private boolean wanted() {
        return BlePolicy.keep(RemotePrefs.useBluetooth(app), visible, RemotePrefs.isBgActive(app));
    }

    private final BroadcastReceiver radio = new BroadcastReceiver() {
        @Override public void onReceive(Context context, Intent intent) {
            if (Intent.ACTION_SCREEN_OFF.equals(intent.getAction())) {
                if (!RemotePrefs.useBluetooth(app)) {
                    release();
                    sync(context);
                }
                return;
            }
            if (BluetoothDevice.ACTION_BOND_STATE_CHANGED.equals(intent.getAction())) {
                BluetoothDevice dev = Build.VERSION.SDK_INT >= 33
                        ? intent.getParcelableExtra(BluetoothDevice.EXTRA_DEVICE, BluetoothDevice.class)
                        : intent.getParcelableExtra(BluetoothDevice.EXTRA_DEVICE);
                int bondState = intent.getIntExtra(BluetoothDevice.EXTRA_BOND_STATE, BluetoothDevice.ERROR);
                int prevState = intent.getIntExtra(BluetoothDevice.EXTRA_PREVIOUS_BOND_STATE, BluetoothDevice.ERROR);
                if (dev != null && bondState == BluetoothDevice.BOND_NONE && prevState == BluetoothDevice.BOND_BONDED
                        && ((link != null && link.matchesDevice(dev)) || ClickPeripheral.matchesSavedPeer(app, dev))) {
                    app.getSharedPreferences("ble_peer", Context.MODE_PRIVATE).edit().clear().apply();
                    bondLost = true;
                    pairingTimedOut = false;
                    releaseWithMessage("配对已取消 · 请先在 Kindle 取消配对");
                }
                return;
            }
            int value = intent.getIntExtra(BluetoothAdapter.EXTRA_STATE, -1);
            if (value == BluetoothAdapter.STATE_OFF || value == BluetoothAdapter.STATE_TURNING_OFF) {
                release();
                update("请开启手机蓝牙", false);
            } else if (value == BluetoothAdapter.STATE_ON && !stopped) {
                attempts = 0;
                sync(context);
            }
        }
    };

    void sync(Context context) {
        app = (android.app.Application) context.getApplicationContext();
        // Wi-Fi can retain a live link on screen, but never starts or retries one.
        if (!RemotePrefs.useBluetooth(app) && visible && ready && link != null
                && !stopped && allowed(app) && app.getSystemService(PowerManager.class).isInteractive()) {
            clearKey();
            return;
        }
        boolean needed = wanted();
        if (!needed || !allowed(app) || stopped) {
            release();
            if (registered) {
                app.unregisterReceiver(radio);
                registered = false;
            }
            if (!needed) {
                pairingTimedOut = false;
                bondLost = false;
                ignoredPeerToken = "";
                stopped = false;
                attempts = 0;
            }
            update(needed && !allowed(app) ? "需要附近设备权限" : "未连接", false);
            return;
        }
        if (!registered) {
            IntentFilter filter = new IntentFilter(BluetoothAdapter.ACTION_STATE_CHANGED);
            filter.addAction(Intent.ACTION_SCREEN_OFF);
            filter.addAction(BluetoothDevice.ACTION_BOND_STATE_CHANGED);
            // Bluetooth events can originate in the privileged Bluetooth process.
            if (Build.VERSION.SDK_INT >= 33) app.registerReceiver(radio, filter, Context.RECEIVER_EXPORTED);
            else app.registerReceiver(radio, filter);
            registered = true;
        }
        if (!running() && !pairingTimedOut && !bondLost) connect();
    }

    void restart(Context context, boolean forget) {
        release();
        if (forget) {
            var prefs = context.getApplicationContext().getSharedPreferences("ble_peer", Context.MODE_PRIVATE);
            ignoredPeerToken = prefs.getString("subscribedPeer", "");
            prefs.edit().clear().apply();
        } else {
            ignoredPeerToken = "";
        }
        pairingTimedOut = false;
        bondLost = false;
        stopped = false;
        attempts = 0;
        sync(context);
    }

    void stop(Context context) {
        stopped = true;
        sync(context);
    }

    private void update(String text, boolean connected) {
        boolean changed = !state.equals(text) || ready != connected;
        state = text;
        ready = connected;
        if (!changed) return;
        RemoteTurnDispatcher.getInstance().notifyBleChanged();
        if (RemotePrefs.useBluetooth(app) && RemotePrefs.isBgActive(app)) {
            RemoteVolumeService.syncNotification(app);
        }
    }

    private final Runnable retry = () -> {
        retryPending = false;
        sync(app);
    };

    private void connect() {
        link = new ClickPeripheral(app, ignoredPeerToken, new ClickPeripheral.Listener() {
            @Override public void status(String text, boolean usable, boolean ended, boolean retryable) {
                if (!usable) clearKey();
                if (ended) {
                    pairingTimedOut |= link != null && link.pairingTimedOut();
                    bondLost |= link != null && link.bondLost();
                    link = null;
                    int delay = retryable && wanted() ? BlePolicy.delay(attempts++) : -1;
                    if (delay >= 0) {
                        retryPending = true;
                        main.postDelayed(retry, delay);
                        text = "连接异常 · " + delay / 1000 + " 秒后重试";
                    }
                }
                if (usable) {
                    attempts = 0;
                    ignoredPeerToken = "";
                    bondLost = false;
                    pairingTimedOut = false;
                }
                update(text, usable);
            }

            @Override public void sent(int key) {
                if (pending == null || key != BlePolicy.usage(pending)) return;
                String direction = pending;
                long elapsed = SystemClock.elapsedRealtime() - sentAt;
                boolean vibrate = backgroundKey;
                clearKey();
                if (vibrate) RemoteHaptics.vibrateSuccessTick(app);
                RemoteTurnDispatcher.getInstance().bleResult(direction,
                        new TurnPageResult(true, false, false, elapsed, "已发送", ""));
            }
        });
        link.start();
    }

    // Never retain a key for a later connection. The wake lock covers only the press/release pair.
    boolean press(String direction, boolean fromBackground) {
        int key = BlePolicy.usage(direction);
        if (!ready || link == null || pending != null || key == 0 || !wanted()) return false;
        sentAt = SystemClock.elapsedRealtime();
        pending = direction;
        backgroundKey = fromBackground;
        if (fromBackground) {
            PowerManager pm = app.getSystemService(PowerManager.class);
            if (pm != null) {
                keyLock = pm.newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "LegadoBox:BleKey");
                keyLock.acquire(2000L);
            }
        }
        link.press(key);
        return true;
    }

    private void clearKey() {
        pending = null;
        if (keyLock != null) {
            if (keyLock.isHeld()) keyLock.release();
            keyLock = null;
        }
    }

    private void releaseWithMessage(String message) {
        main.removeCallbacks(retry);
        retryPending = false;
        clearKey();
        if (link != null) link.end(message);
        link = null;
        update(message, false);
    }

    private void release() {
        main.removeCallbacks(retry);
        retryPending = false;
        clearKey();
        if (link != null) link.end("未连接");
        link = null;
    }
}
