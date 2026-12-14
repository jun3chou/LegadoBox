package cn.legadobox.companion.remote;

import android.content.Context;
import android.content.SharedPreferences;
import android.os.SystemClock;
import cn.legadobox.companion.remote.RemoteModels.DeviceTapConfig;
import cn.legadobox.companion.remote.RemoteModels.RemoteDeviceTarget;
import java.util.ArrayList;
import java.util.List;
import org.json.JSONArray;
import org.json.JSONObject;

public final class RemotePrefs {
    private static final String PREF_NAME = "legadobox_remote_prefs";
    private static final String KEY_VOL_DOWN_NEXT = "vol_down_is_next";
    private static final String KEY_HAPTIC_ENABLED = "haptic_enabled";
    private static final String KEY_BG_ENGINE = "bg_engine";
    private static final String KEY_BG_ACTIVE = "bg_active";
    private static final String KEY_IDLE_STOP_MIN = "idle_stop_min";
    private static final String KEY_LAST_ACTIVITY_ELAPSED = "last_activity_elapsed_ms";
    private static final String KEY_ACTIVE_DEVICE_ID = "active_device_id";
    private static final String KEY_DEVICE_SNAPSHOT = "device_snapshot_v1";
    private static final String PREFIX_TAP_CFG = "tap_cfg_";

    public static final String ENGINE_MEDIA = "media";
    public static final String ENGINE_ACCESSIBILITY = "accessibility";

    private RemotePrefs() {}

    private static SharedPreferences prefs(Context ctx) {
        return ctx.getApplicationContext().getSharedPreferences(PREF_NAME, Context.MODE_PRIVATE);
    }

    public static boolean useBluetooth(Context ctx) {
        return prefs(ctx).getBoolean("bluetooth_transport", false);
    }

    private static volatile long transportGeneration;
    static long transportGeneration() { return transportGeneration; }

    public static void setBluetooth(Context ctx, boolean enabled) {
        if (useBluetooth(ctx) != enabled) transportGeneration++;
        prefs(ctx).edit().putBoolean("bluetooth_transport", enabled).apply();
    }

    public static synchronized boolean isVolDownIsNext(Context ctx) {
        return prefs(ctx).getBoolean(KEY_VOL_DOWN_NEXT, true);
    }

    public static synchronized void setVolDownIsNext(Context ctx, boolean val) {
        prefs(ctx).edit().putBoolean(KEY_VOL_DOWN_NEXT, val).apply();
    }

    public static synchronized boolean isHapticEnabled(Context ctx) {
        return prefs(ctx).getBoolean(KEY_HAPTIC_ENABLED, true);
    }

    public static synchronized void setHapticEnabled(Context ctx, boolean val) {
        prefs(ctx).edit().putBoolean(KEY_HAPTIC_ENABLED, val).apply();
    }

    public static synchronized String getBgEngine(Context ctx) {
        String v = prefs(ctx).getString(KEY_BG_ENGINE, ENGINE_MEDIA);
        return ENGINE_ACCESSIBILITY.equals(v) ? ENGINE_ACCESSIBILITY : ENGINE_MEDIA;
    }

    public static synchronized void setBgEngine(Context ctx, String engine) {
        String norm = ENGINE_ACCESSIBILITY.equals(engine) ? ENGINE_ACCESSIBILITY : ENGINE_MEDIA;
        prefs(ctx).edit().putString(KEY_BG_ENGINE, norm).apply();
    }

    public static synchronized boolean isBgActive(Context ctx) {
        return prefs(ctx).getBoolean(KEY_BG_ACTIVE, false);
    }

    public static synchronized void setBgActive(Context ctx, boolean active) {
        prefs(ctx).edit().putBoolean(KEY_BG_ACTIVE, active).apply();
    }

    public static synchronized int getIdleStopMinutes(Context ctx) {
        int v = prefs(ctx).getInt(KEY_IDLE_STOP_MIN, 30);
        if (v == 0 || v == 15 || v == 30 || v == 60) {
            return v;
        }
        return 30;
    }

    public static synchronized void setIdleStopMinutes(Context ctx, int minutes) {
        int norm = (minutes == 0 || minutes == 15 || minutes == 30 || minutes == 60) ? minutes : 30;
        prefs(ctx).edit().putInt(KEY_IDLE_STOP_MIN, norm).apply();
    }

    public static synchronized void recordActivityNow(Context ctx) {
        prefs(ctx).edit().putLong(KEY_LAST_ACTIVITY_ELAPSED, SystemClock.elapsedRealtime()).apply();
    }

    public static synchronized long getLastActivityElapsedMs(Context ctx) {
        return prefs(ctx).getLong(KEY_LAST_ACTIVITY_ELAPSED, 0L);
    }

    public static synchronized String getActiveDeviceId(Context ctx) {
        return prefs(ctx).getString(KEY_ACTIVE_DEVICE_ID, "");
    }

    public static synchronized void setActiveDeviceId(Context ctx, String deviceId) {
        prefs(ctx).edit().putString(KEY_ACTIVE_DEVICE_ID, deviceId != null ? deviceId.trim() : "").apply();
    }

    public static synchronized void saveDevices(Context ctx, List<RemoteDeviceTarget> list) {
        JSONArray arr = new JSONArray();
        if (list != null) {
            for (RemoteDeviceTarget d : list) {
                if (d != null && d.deviceId != null && !d.deviceId.trim().isEmpty()) {
                    arr.put(d.toJson());
                }
            }
        }
        prefs(ctx).edit().putString(KEY_DEVICE_SNAPSHOT, arr.toString()).apply();
    }

    public static synchronized List<RemoteDeviceTarget> loadDevices(Context ctx) {
        List<RemoteDeviceTarget> out = new ArrayList<>();
        String raw = prefs(ctx).getString(KEY_DEVICE_SNAPSHOT, "[]");
        try {
            JSONArray arr = new JSONArray(raw);
            for (int i = 0; i < arr.length(); i++) {
                JSONObject obj = arr.optJSONObject(i);
                if (obj == null) continue;
                RemoteDeviceTarget d = RemoteDeviceTarget.fromJson(obj);
                if (!d.deviceId.isEmpty()) {
                    out.add(d);
                }
            }
        } catch (Exception ignored) {
        }
        return out;
    }

    public static synchronized RemoteDeviceTarget resolveActiveDevice(Context ctx) {
        List<RemoteDeviceTarget> list = loadDevices(ctx);
        if (list.isEmpty()) return null;
        String activeId = getActiveDeviceId(ctx);
        if (!activeId.isEmpty()) {
            for (RemoteDeviceTarget d : list) {
                if (activeId.equals(d.deviceId)) {
                    return d;
                }
            }
        }
        for (RemoteDeviceTarget d : list) {
            if (d.online) {
                setActiveDeviceId(ctx, d.deviceId);
                return d;
            }
        }
        RemoteDeviceTarget first = list.get(0);
        setActiveDeviceId(ctx, first.deviceId);
        return first;
    }

    public static synchronized RemoteDeviceTarget cycleNextOnlineDevice(Context ctx) {
        List<RemoteDeviceTarget> list = loadDevices(ctx);
        if (list.isEmpty()) return null;
        List<RemoteDeviceTarget> pool = new ArrayList<>();
        for (RemoteDeviceTarget d : list) {
            if (d.online) pool.add(d);
        }
        if (pool.isEmpty()) {
            pool.addAll(list);
        }
        String curId = getActiveDeviceId(ctx);
        int curIdx = -1;
        for (int i = 0; i < pool.size(); i++) {
            if (pool.get(i).deviceId.equals(curId)) {
                curIdx = i;
                break;
            }
        }
        RemoteDeviceTarget next = pool.get((curIdx + 1) % pool.size());
        setActiveDeviceId(ctx, next.deviceId);
        return next;
    }

    public static synchronized void updateDeviceRuntimeStatus(Context ctx, String deviceId, boolean online, boolean sleeping) {
        if (deviceId == null || deviceId.trim().isEmpty()) return;
        List<RemoteDeviceTarget> list = loadDevices(ctx);
        boolean changed = false;
        for (RemoteDeviceTarget d : list) {
            if (deviceId.equals(d.deviceId)) {
                if (d.online != online || d.sleeping != sleeping) {
                    d.online = online;
                    d.sleeping = sleeping;
                    changed = true;
                }
                break;
            }
        }
        if (changed) {
            saveDevices(ctx, list);
        }
    }

    public static synchronized DeviceTapConfig getTapConfig(Context ctx, String deviceId) {
        if (deviceId == null || deviceId.trim().isEmpty()) {
            return new DeviceTapConfig();
        }
        String raw = prefs(ctx).getString(PREFIX_TAP_CFG + deviceId.trim(), "");
        if (raw == null || raw.trim().isEmpty()) {
            return new DeviceTapConfig();
        }
        try {
            return DeviceTapConfig.fromJson(new JSONObject(raw));
        } catch (Exception ignored) {
            return new DeviceTapConfig();
        }
    }

    public static synchronized void saveTapConfig(Context ctx, String deviceId, DeviceTapConfig cfg) {
        if (deviceId == null || deviceId.trim().isEmpty() || cfg == null) return;
        prefs(ctx).edit().putString(PREFIX_TAP_CFG + deviceId.trim(), cfg.toJson().toString()).apply();
    }
}
