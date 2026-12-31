package cn.legadobox.companion.charge;

import android.content.Context;
import android.content.SharedPreferences;
import android.os.Handler;
import android.os.Looper;
import android.os.SystemClock;
import java.util.concurrent.CopyOnWriteArraySet;

public final class ChargeMonitorPrefs {
    public static final int[] THRESHOLD_OPTIONS = {80, 90, 100};
    public static final int DEFAULT_THRESHOLD = 100;

    private static final String PREF_NAME = "legadobox_charge_monitor";
    private static final String KEY_ENABLED = "enabled";
    private static final String KEY_THRESHOLD = "threshold";
    private static final String KEY_ACTIVE = "active";
    private static final String KEY_DEVICE_ID = "device_id";
    private static final String KEY_DEVICE_NAME = "device_name";
    private static final String KEY_HOST = "host";
    private static final String KEY_PORT = "port";
    private static final String KEY_TOKEN = "token";
    private static final String KEY_LAST_LEVEL = "last_level";
    private static final String KEY_STARTED_ELAPSED_MS = "started_elapsed_ms";
    private static final String KEY_LAST_STATUS_NOTE = "last_status_note";
    private static final String PREFIX_SUPPRESSED = "suppressed_dev_";
    private static final String PREFIX_SUPPRESSED_LVL = "suppressed_lvl_";
    private static final String PREFIX_SUPPRESSED_AT = "suppressed_at_";
    private static final long SUPPRESS_TTL_MS = 6L * 60 * 60 * 1000L;

    public interface Listener {
        void onChargeMonitorStateChanged();
    }

    private static final CopyOnWriteArraySet<Listener> LISTENERS = new CopyOnWriteArraySet<>();
    private static final Handler MAIN_HANDLER = new Handler(Looper.getMainLooper());

    private ChargeMonitorPrefs() {}

    private static SharedPreferences prefs(Context ctx) {
        return ctx.getApplicationContext().getSharedPreferences(PREF_NAME, Context.MODE_PRIVATE);
    }

    public static void addListener(Listener listener) {
        if (listener != null) LISTENERS.add(listener);
    }

    public static void removeListener(Listener listener) {
        if (listener != null) LISTENERS.remove(listener);
    }

    public static void notifyChanged() {
        if (LISTENERS.isEmpty()) return;
        Runnable task = new Runnable() {
            @Override
            public void run() {
                for (Listener l : LISTENERS) {
                    l.onChargeMonitorStateChanged();
                }
            }
        };
        if (Looper.myLooper() == Looper.getMainLooper()) {
            task.run();
        } else {
            MAIN_HANDLER.post(task);
        }
    }

    public static boolean isEnabled(Context ctx) {
        return prefs(ctx).getBoolean(KEY_ENABLED, false);
    }

    public static void setEnabled(Context ctx, boolean enabled) {
        prefs(ctx).edit().putBoolean(KEY_ENABLED, enabled).apply();
        notifyChanged();
    }

    public static int normalizeThreshold(int val) {
        if (val <= 85) return 80;
        if (val < 95) return 90;
        return 100;
    }

    public static int getThreshold(Context ctx) {
        int val = prefs(ctx).getInt(KEY_THRESHOLD, DEFAULT_THRESHOLD);
        return normalizeThreshold(val);
    }

    public static void setThreshold(Context ctx, int threshold) {
        prefs(ctx).edit().putInt(KEY_THRESHOLD, normalizeThreshold(threshold)).apply();
        notifyChanged();
    }

    public static boolean isActive(Context ctx) {
        return prefs(ctx).getBoolean(KEY_ACTIVE, false);
    }

    public static String getDeviceId(Context ctx) {
        return prefs(ctx).getString(KEY_DEVICE_ID, "");
    }

    public static String getDeviceName(Context ctx) {
        return prefs(ctx).getString(KEY_DEVICE_NAME, "Kindle");
    }

    public static String getHost(Context ctx) {
        return prefs(ctx).getString(KEY_HOST, "");
    }

    public static int getPort(Context ctx) {
        return prefs(ctx).getInt(KEY_PORT, 9527);
    }

    public static String getToken(Context ctx) {
        return prefs(ctx).getString(KEY_TOKEN, "");
    }

    public static int getLastLevel(Context ctx) {
        return prefs(ctx).getInt(KEY_LAST_LEVEL, -1);
    }

    public static long getStartedElapsedMs(Context ctx) {
        return prefs(ctx).getLong(KEY_STARTED_ELAPSED_MS, 0L);
    }

    public static String getLastStatusNote(Context ctx) {
        return prefs(ctx).getString(KEY_LAST_STATUS_NOTE, "");
    }

    public static void setActiveTarget(
            Context ctx,
            String deviceId,
            String deviceName,
            String host,
            int port,
            String token,
            int initialLevel
    ) {
        prefs(ctx).edit()
                .putBoolean(KEY_ACTIVE, true)
                .putString(KEY_DEVICE_ID, safe(deviceId))
                .putString(KEY_DEVICE_NAME, safe(deviceName).isEmpty() ? "Kindle" : deviceName.trim())
                .putString(KEY_HOST, safe(host))
                .putInt(KEY_PORT, port > 0 ? port : 9527)
                .putString(KEY_TOKEN, safe(token))
                .putInt(KEY_LAST_LEVEL, initialLevel)
                .putLong(KEY_STARTED_ELAPSED_MS, SystemClock.elapsedRealtime())
                .putString(KEY_LAST_STATUS_NOTE, "")
                .apply();
        notifyChanged();
    }

    public static void updatePollProgress(Context ctx, int level, String statusNote) {
        SharedPreferences.Editor ed = prefs(ctx).edit();
        if (level >= 0 && level <= 100) {
            ed.putInt(KEY_LAST_LEVEL, level);
        }
        ed.putString(KEY_LAST_STATUS_NOTE, safe(statusNote));
        ed.apply();
        notifyChanged();
    }

    public static void updateTargetEndpoint(Context ctx, String host, int port, String token) {
        if (safe(host).isEmpty()) return;
        prefs(ctx).edit()
                .putString(KEY_HOST, host.trim())
                .putInt(KEY_PORT, port > 0 ? port : 9527)
                .putString(KEY_TOKEN, safe(token))
                .apply();
    }

    public static void clearActive(Context ctx) {
        prefs(ctx).edit()
                .putBoolean(KEY_ACTIVE, false)
                .putString(KEY_DEVICE_ID, "")
                .putString(KEY_DEVICE_NAME, "")
                .putString(KEY_HOST, "")
                .putInt(KEY_PORT, 9527)
                .putString(KEY_TOKEN, "")
                .putInt(KEY_LAST_LEVEL, -1)
                .putLong(KEY_STARTED_ELAPSED_MS, 0L)
                .putString(KEY_LAST_STATUS_NOTE, "")
                .apply();
        notifyChanged();
    }

    public static void markSuppressed(Context ctx, String deviceId, int levelAtSuppress) {
        String id = safe(deviceId);
        if (id.isEmpty()) return;
        prefs(ctx).edit()
                .putBoolean(PREFIX_SUPPRESSED + id, true)
                .putInt(PREFIX_SUPPRESSED_LVL + id, levelAtSuppress)
                .putLong(PREFIX_SUPPRESSED_AT + id, System.currentTimeMillis())
                .apply();
    }

    public static boolean isSuppressed(Context ctx, String deviceId) {
        String id = safe(deviceId);
        if (id.isEmpty()) return false;
        SharedPreferences p = prefs(ctx);
        if (!p.getBoolean(PREFIX_SUPPRESSED + id, false)) return false;
        long at = p.getLong(PREFIX_SUPPRESSED_AT + id, 0L);
        if (at <= 0L || System.currentTimeMillis() - at > SUPPRESS_TTL_MS) {
            clearSuppressed(ctx, id);
            return false;
        }
        return true;
    }

    public static int getSuppressedLevel(Context ctx, String deviceId) {
        String id = safe(deviceId);
        if (id.isEmpty()) return -1;
        if (!isSuppressed(ctx, id)) return -1;
        return prefs(ctx).getInt(PREFIX_SUPPRESSED_LVL + id, -1);
    }

    public static void clearSuppressed(Context ctx, String deviceId) {
        String id = safe(deviceId);
        if (id.isEmpty()) return;
        SharedPreferences p = prefs(ctx);
        if (!p.contains(PREFIX_SUPPRESSED + id)) return;
        p.edit()
                .remove(PREFIX_SUPPRESSED + id)
                .remove(PREFIX_SUPPRESSED_LVL + id)
                .remove(PREFIX_SUPPRESSED_AT + id)
                .apply();
    }

    private static String safe(String s) {
        return s != null ? s.trim() : "";
    }
}
