package cn.legadobox.companion.remote;

import android.content.Context;
import android.os.Handler;
import android.os.Looper;
import android.os.PowerManager;
import android.os.SystemClock;
import android.util.Log;
import cn.legadobox.companion.net.KindleBoxApi;
import cn.legadobox.companion.net.KindleBoxApi.TurnPageResult;
import cn.legadobox.companion.remote.RemoteModels.DeviceTapConfig;
import cn.legadobox.companion.remote.RemoteModels.RemoteDeviceTarget;
import java.util.concurrent.CopyOnWriteArraySet;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

public final class RemoteTurnDispatcher {
    public interface Listener {
        void onTurnResult(String deviceId, String direction, TurnPageResult result);
        void onBleChanged();
        void onTargetChanged(RemoteDeviceTarget target);
        void onBgStateChanged(boolean active, String engine);
    }

    private static final String TAG = "LegadoBoxRemote";
    private static final long DEBOUNCE_MS = 120L;
    private static final RemoteTurnDispatcher INSTANCE = new RemoteTurnDispatcher();

    private final ExecutorService executor = Executors.newSingleThreadExecutor();
    private final Handler mainHandler = new Handler(Looper.getMainLooper());
    private final CopyOnWriteArraySet<Listener> listeners = new CopyOnWriteArraySet<>();
    private volatile long lastDispatchAtMs = 0L;

    private RemoteTurnDispatcher() {}

    public static RemoteTurnDispatcher getInstance() {
        return INSTANCE;
    }

    public void addListener(Listener l) {
        if (l != null) listeners.add(l);
    }

    public void removeListener(Listener l) {
        if (l != null) listeners.remove(l);
    }

    public void notifyTargetChanged(final RemoteDeviceTarget target) {
        mainHandler.post(new Runnable() {
            @Override
            public void run() {
                for (Listener l : listeners) {
                    l.onTargetChanged(target);
                }
            }
        });
    }

    public void notifyBgStateChanged(final boolean active, final String engine) {
        mainHandler.post(new Runnable() {
            @Override
            public void run() {
                for (Listener l : listeners) {
                    l.onBgStateChanged(active, engine);
                }
            }
        });
    }

    void notifyBleChanged() {
        mainHandler.post(() -> {
            for (Listener l : listeners) l.onBleChanged();
        });
    }

    void bleResult(String direction, TurnPageResult result) {
        for (Listener l : listeners) l.onTurnResult(BleRemote.ID, direction, result);
    }

    public boolean dispatchVolumeKey(Context ctx, boolean isVolumeDown, boolean fromBackground) {
        if (ctx == null) return false;
        boolean volDownIsNext = RemotePrefs.isVolDownIsNext(ctx);
        String direction = (isVolumeDown == volDownIsNext) ? "next" : "prev";
        return dispatchTurn(ctx, direction, fromBackground, false);
    }

    public boolean dispatchTurn(Context ctx, final String direction, final boolean fromBackground, boolean bypassDebounce) {
        if (ctx == null) return false;
        final Context appCtx = ctx.getApplicationContext();
        long now = SystemClock.elapsedRealtime();
        if (fromBackground && !RemotePrefs.isBgActive(appCtx)) return false;
        if (fromBackground && BlePolicy.expired(RemotePrefs.getLastActivityElapsedMs(appCtx),
                now, RemotePrefs.getIdleStopMinutes(appCtx))) {
            RemoteVolumeService.stop(appCtx);
            return false;
        }
        if (!bypassDebounce && (now - lastDispatchAtMs) < DEBOUNCE_MS) {
            return false;
        }
        lastDispatchAtMs = now;
        if (RemotePrefs.useBluetooth(appCtx)) {
            boolean accepted = BleRemote.INSTANCE.press(direction, fromBackground);
            if (accepted) RemotePrefs.recordActivityNow(appCtx);
            else if (!BleRemote.INSTANCE.ready()) RemoteHaptics.vibrateErrorDouble(appCtx);
            return accepted;
        }
        RemotePrefs.recordActivityNow(appCtx);

        final RemoteDeviceTarget target = RemotePrefs.resolveActiveDevice(appCtx);
        if (target == null || target.ip == null || target.ip.trim().isEmpty()) {
            final TurnPageResult err = new TurnPageResult(false, false, false, 0L, "", "未选择可用的在线 Kindle");
            mainHandler.post(new Runnable() {
                @Override
                public void run() {
                    RemoteHaptics.vibrateErrorDouble(appCtx);
                    for (Listener l : listeners) {
                        l.onTurnResult("", direction, err);
                    }
                }
            });
            return true;
        }

        final long generation = RemotePrefs.transportGeneration();
        final DeviceTapConfig cfg = RemotePrefs.getTapConfig(appCtx, target.deviceId);
        final double xRatio = "prev".equals(direction)
                ? (cfg.marginPct / 100.0)
                : ((100 - cfg.marginPct) / 100.0);
        final double yRatio = cfg.yPct / 100.0;

        executor.execute(new Runnable() {
            @Override
            public void run() {
                if (RemotePrefs.useBluetooth(appCtx) || generation != RemotePrefs.transportGeneration()) return;
                PowerManager.WakeLock wl = null;
                if (fromBackground) {
                    try {
                        PowerManager pm = (PowerManager) appCtx.getSystemService(Context.POWER_SERVICE);
                        if (pm != null) {
                            wl = pm.newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "LegadoBox:RemoteTurn");
                            wl.setReferenceCounted(false);
                            wl.acquire(2800L);
                        }
                    } catch (Exception ignored) {
                    }
                }
                final TurnPageResult res;
                try {
                    Log.i(TAG, "dispatchTurn dir=" + direction + " bg=" + fromBackground + " host=" + target.ip);
                    res = KindleBoxApi.turnPage(
                            target.ip,
                            target.port,
                            target.clientToken,
                            direction,
                            xRatio,
                            yRatio,
                            cfg.invertX,
                            cfg.swapXY
                    );
                    Log.i(TAG, "turnPage ok=" + res.ok + " sleep=" + res.sleeping + " ms=" + res.latencyMs + " err=" + res.error);
                } finally {
                    if (wl != null) {
                        try {
                            if (wl.isHeld()) wl.release();
                        } catch (Exception ignored) {
                        }
                    }
                }
                if (res.ok) {
                    RemotePrefs.updateDeviceRuntimeStatus(appCtx, target.deviceId, true, false);
                } else if (res.sleeping) {
                    RemotePrefs.updateDeviceRuntimeStatus(appCtx, target.deviceId, true, true);
                }

                mainHandler.post(new Runnable() {
                    @Override
                    public void run() {
                        if (res.ok) {
                            if (fromBackground) {
                                RemoteHaptics.vibrateSuccessTick(appCtx);
                            }
                        } else {
                            RemoteHaptics.vibrateErrorDouble(appCtx);
                        }
                        for (Listener l : listeners) {
                            l.onTurnResult(target.deviceId, direction, res);
                        }
                        if (RemotePrefs.isBgActive(appCtx)) {
                            RemoteVolumeService.syncNotification(appCtx);
                        }
                    }
                });
            }
        });
        return true;
    }
}
