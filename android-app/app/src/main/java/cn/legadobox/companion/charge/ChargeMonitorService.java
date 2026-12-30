package cn.legadobox.companion.charge;

import android.app.AlarmManager;
import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.app.Service;
import android.content.Context;
import android.content.Intent;
import android.content.pm.ServiceInfo;
import android.os.Build;
import android.os.Handler;
import android.os.IBinder;
import android.os.Looper;
import android.os.PowerManager;
import android.os.SystemClock;
import android.util.Log;
import cn.legadobox.companion.MainActivity;
import cn.legadobox.companion.R;
import cn.legadobox.companion.model.DeviceModels.BoundDevice;
import cn.legadobox.companion.net.KindleBoxApi;
import cn.legadobox.companion.store.DeviceStore;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.atomic.AtomicBoolean;

public class ChargeMonitorService extends Service {
    public static final String ACTION_START = "cn.legadobox.companion.charge.START";
    public static final String ACTION_STOP = "cn.legadobox.companion.charge.STOP";
    public static final String ACTION_POLL = "cn.legadobox.companion.charge.POLL";
    public static final String ACTION_REFRESH = "cn.legadobox.companion.charge.REFRESH";

    private static final String TAG = "LegadoBoxCharge";
    private static final String CHANNEL_PROGRESS = "legadobox_charge_progress_v1";
    private static final String CHANNEL_ALERT = "legadobox_charge_alert_v1";
    public static final int NOTIF_PROGRESS_ID = 9531;
    public static final int NOTIF_ALERT_ID = 9532;

    private static final int REQ_OPEN_APP = 201;
    private static final int REQ_STOP_RECEIVER = 202;
    private static final int REQ_POLL_ALARM = 203;

    private static final long POLL_INTERVAL_MS = 3L * 60_000L;
    private static final long POLL_NEAR_INTERVAL_MS = 90_000L;
    private static final long MAX_DURATION_MS = 5L * 60 * 60 * 1000L;
    private static final int MAX_CONSECUTIVE_FAILURES = 6;

    private static volatile ChargeMonitorService liveInstance;

    private final Handler mainHandler = new Handler(Looper.getMainLooper());
    private final ExecutorService pollExecutor = Executors.newSingleThreadExecutor();
    private final AtomicBoolean polling = new AtomicBoolean(false);
    private final AtomicBoolean stopping = new AtomicBoolean(false);

    private boolean sawChargingInSession = false;
    private int consecutiveFailures = 0;

    private final Runnable pollBackupTask = new Runnable() {
        @Override
        public void run() {
            enqueuePoll();
        }
    };

    public static void startForDevice(
            Context ctx,
            String deviceId,
            String deviceName,
            String host,
            int port,
            String token,
            int initialLevel
    ) {
        if (ctx == null || deviceId == null || deviceId.trim().isEmpty()
                || host == null || host.trim().isEmpty()) {
            return;
        }
        Context appCtx = ctx.getApplicationContext();
        ChargeMonitorPrefs.clearSuppressed(appCtx, deviceId);
        ChargeMonitorPrefs.setActiveTarget(appCtx, deviceId, deviceName, host, port, token, initialLevel);
        Intent it = new Intent(appCtx, ChargeMonitorService.class);
        it.setAction(ACTION_START);
        try {
            appCtx.startForegroundService(it);
        } catch (RuntimeException denied) {
            Log.w(TAG, "Unable to start charge monitor service", denied);
            ChargeMonitorPrefs.clearActive(appCtx);
        }
    }

    public static void stop(Context ctx, boolean suppressCurrentSession) {
        if (ctx == null) return;
        Context appCtx = ctx.getApplicationContext();
        if (suppressCurrentSession) {
            String devId = ChargeMonitorPrefs.getDeviceId(appCtx);
            int lastLvl = ChargeMonitorPrefs.getLastLevel(appCtx);
            if (!devId.isEmpty()) {
                ChargeMonitorPrefs.markSuppressed(appCtx, devId, lastLvl);
            }
        }
        cancelPollAlarm(appCtx);
        ChargeMonitorPrefs.clearActive(appCtx);
        try {
            appCtx.stopService(new Intent(appCtx, ChargeMonitorService.class));
        } catch (Exception ignored) {
        }
        cancelProgressNotification(appCtx);
    }

    public static void refreshConfig(Context ctx) {
        if (ctx == null) return;
        Context appCtx = ctx.getApplicationContext();
        ChargeMonitorService inst = liveInstance;
        if (inst != null && ChargeMonitorPrefs.isActive(appCtx)) {
            inst.refreshProgressNotification();
            inst.enqueuePoll();
        } else if (!ChargeMonitorPrefs.isActive(appCtx)) {
            cancelPollAlarm(appCtx);
        }
    }

    public static void triggerPollFromAlarm(Context ctx) {
        if (ctx == null) return;
        Context appCtx = ctx.getApplicationContext();
        ChargeMonitorService inst = liveInstance;
        if (inst != null && ChargeMonitorPrefs.isActive(appCtx)) {
            inst.enqueuePoll();
            return;
        }
        cancelPollAlarm(appCtx);
        if (ChargeMonitorPrefs.isActive(appCtx)) {
            ChargeMonitorPrefs.clearActive(appCtx);
        }
    }

    private static void schedulePollAlarm(Context ctx, long delayMs) {
        try {
            AlarmManager am = (AlarmManager) ctx.getSystemService(Context.ALARM_SERVICE);
            if (am == null) return;
            PendingIntent pi = buildPollPendingIntent(ctx);
            am.cancel(pi);
            long triggerAt = SystemClock.elapsedRealtime() + Math.max(15_000L, delayMs);
            am.setAndAllowWhileIdle(AlarmManager.ELAPSED_REALTIME_WAKEUP, triggerAt, pi);
        } catch (Exception e) {
            Log.w(TAG, "Failed to schedule poll alarm", e);
        }
    }

    private static void cancelPollAlarm(Context ctx) {
        try {
            AlarmManager am = (AlarmManager) ctx.getSystemService(Context.ALARM_SERVICE);
            if (am == null) return;
            am.cancel(buildPollPendingIntent(ctx));
        } catch (Exception ignored) {
        }
    }

    private static PendingIntent buildPollPendingIntent(Context ctx) {
        Intent it = new Intent(ctx, ChargeNotificationReceiver.class);
        it.setAction(ACTION_POLL);
        return PendingIntent.getBroadcast(
                ctx, REQ_POLL_ALARM, it,
                PendingIntent.FLAG_UPDATE_CURRENT | PendingIntent.FLAG_IMMUTABLE
        );
    }

    private static void cancelProgressNotification(Context ctx) {
        try {
            NotificationManager nm = (NotificationManager) ctx.getSystemService(NOTIFICATION_SERVICE);
            if (nm != null) nm.cancel(NOTIF_PROGRESS_ID);
        } catch (Exception ignored) {
        }
    }

    @Override
    public void onCreate() {
        super.onCreate();
        liveInstance = this;
        ensureNotificationChannels();
    }

    @Override
    public int onStartCommand(Intent intent, int flags, int startId) {
        String action = intent != null ? intent.getAction() : ACTION_START;
        if (ACTION_STOP.equals(action)) {
            stopSelfCleanly(false);
            return START_NOT_STICKY;
        }
        if (!ChargeMonitorPrefs.isEnabled(this) || !ChargeMonitorPrefs.isActive(this)) {
            stopSelfCleanly(false);
            return START_NOT_STICKY;
        }
        if (ACTION_START.equals(action)) {
            sawChargingInSession = true;
            consecutiveFailures = 0;
        }
        try {
            Notification notification = buildProgressNotification();
            if (Build.VERSION.SDK_INT >= 29) {
                startForeground(NOTIF_PROGRESS_ID, notification, ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC);
            } else {
                startForeground(NOTIF_PROGRESS_ID, notification);
            }
        } catch (RuntimeException denied) {
            Log.w(TAG, "Unable to enter foreground for charge monitor", denied);
            stopSelfCleanly(false);
            return START_NOT_STICKY;
        }
        if (ACTION_REFRESH.equals(action)) {
            refreshProgressNotification();
        }
        enqueuePoll();
        return START_NOT_STICKY;
    }

    @Override
    public void onTimeout(int startId, int fgsType) {
        Log.w(TAG, "ChargeMonitorService timed out by system, stopping cleanly");
        stopSelfCleanly(false);
    }

    @Override
    public void onDestroy() {
        if (liveInstance == this) {
            liveInstance = null;
        }
        mainHandler.removeCallbacksAndMessages(null);
        cancelPollAlarm(this);
        pollExecutor.shutdownNow();
        try {
            stopForeground(STOP_FOREGROUND_REMOVE);
        } catch (Exception ignored) {
        }
        cancelProgressNotification(this);
        super.onDestroy();
    }

    @Override
    public IBinder onBind(Intent intent) {
        return null;
    }

    private void enqueuePoll() {
        if (stopping.get()) return;
        if (!ChargeMonitorPrefs.isEnabled(this) || !ChargeMonitorPrefs.isActive(this)) {
            stopSelfCleanly(false);
            return;
        }
        if (!polling.compareAndSet(false, true)) {
            return;
        }
        try {
            pollExecutor.submit(new Runnable() {
                @Override
                public void run() {
                    PowerManager.WakeLock wl = null;
                    try {
                        PowerManager pm = (PowerManager) getSystemService(POWER_SERVICE);
                        if (pm != null) {
                            wl = pm.newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "LegadoBox:ChargePoll");
                            wl.setReferenceCounted(false);
                            wl.acquire(10_000L);
                        }
                        runSinglePoll();
                    } catch (Throwable t) {
                        Log.w(TAG, "Charge poll error", t);
                    } finally {
                        if (wl != null && wl.isHeld()) {
                            try {
                                wl.release();
                            } catch (Exception ignored) {
                            }
                        }
                        polling.set(false);
                    }
                }
            });
        } catch (RuntimeException rejected) {
            polling.set(false);
        }
    }

    private void runSinglePoll() {
        if (stopping.get()) return;
        if (!ChargeMonitorPrefs.isEnabled(this) || !ChargeMonitorPrefs.isActive(this)) {
            stopSelfCleanly(false);
            return;
        }
        long startedAt = ChargeMonitorPrefs.getStartedElapsedMs(this);
        if (startedAt > 0L && SystemClock.elapsedRealtime() - startedAt > MAX_DURATION_MS) {
            Log.i(TAG, "Charge monitor reached max duration, stopping");
            stopSelfCleanly(false);
            return;
        }

        String deviceId = ChargeMonitorPrefs.getDeviceId(this);
        String deviceName = ChargeMonitorPrefs.getDeviceName(this);
        String host = ChargeMonitorPrefs.getHost(this);
        int port = ChargeMonitorPrefs.getPort(this);
        String token = ChargeMonitorPrefs.getToken(this);
        int threshold = ChargeMonitorPrefs.getThreshold(this);

        DeviceStore store = new DeviceStore(this);
        BoundDevice bound = store.findById(deviceId);
        if (bound != null) {
            if (bound.lastIp != null && !bound.lastIp.trim().isEmpty()) {
                host = bound.lastIp.trim();
            }
            if (bound.port > 0) {
                port = bound.port;
            }
            if (bound.clientToken != null && !bound.clientToken.trim().isEmpty()) {
                token = bound.clientToken.trim();
            }
            ChargeMonitorPrefs.updateTargetEndpoint(this, host, port, token);
        }

        KindleBoxApi.StatusExtras res = KindleBoxApi.fetchBatteryStatus(host, port, token);
        if (stopping.get()) return;
        if (res == null) {
            consecutiveFailures++;
            if (consecutiveFailures >= MAX_CONSECUTIVE_FAILURES) {
                Log.i(TAG, "Charge monitor stopped after " + consecutiveFailures + " consecutive failures");
                stopSelfCleanly(false);
                return;
            }
            String note = "暂时连不上（" + consecutiveFailures + "/" + MAX_CONSECUTIVE_FAILURES + "）";
            ChargeMonitorPrefs.updatePollProgress(this, ChargeMonitorPrefs.getLastLevel(this), note);
            refreshProgressNotification();
            scheduleNextPoll(POLL_INTERVAL_MS);
            return;
        }

        consecutiveFailures = 0;
        int lvl = res.batteryLevel;
        boolean charging = res.batteryCharging;
        boolean full = res.batteryFull;
        boolean reached = full || (lvl >= 0 && lvl >= threshold && (charging || sawChargingInSession));

        if (reached) {
            ChargeMonitorPrefs.markSuppressed(this, deviceId, lvl);
            showFullAlertNotification(deviceName, lvl, threshold, full);
            stopSelfCleanly(false);
            return;
        }
        if (!charging && !full) {
            ChargeMonitorPrefs.clearSuppressed(this, deviceId);
            stopSelfCleanly(false);
            return;
        }

        sawChargingInSession = true;
        ChargeMonitorPrefs.updatePollProgress(this, lvl, "");
        refreshProgressNotification();
        long nextDelay = (lvl >= 0 && threshold - lvl <= 3) ? POLL_NEAR_INTERVAL_MS : POLL_INTERVAL_MS;
        scheduleNextPoll(nextDelay);
    }

    private void scheduleNextPoll(final long delayMs) {
        if (stopping.get()) return;
        schedulePollAlarm(this, delayMs);
        mainHandler.post(new Runnable() {
            @Override
            public void run() {
                if (stopping.get()) return;
                mainHandler.removeCallbacks(pollBackupTask);
                mainHandler.postDelayed(pollBackupTask, delayMs + 5_000L);
            }
        });
    }

    private void stopSelfCleanly(final boolean suppressCurrentSession) {
        if (!stopping.compareAndSet(false, true)) return;
        if (suppressCurrentSession) {
            String devId = ChargeMonitorPrefs.getDeviceId(this);
            int lastLvl = ChargeMonitorPrefs.getLastLevel(this);
            if (!devId.isEmpty()) {
                ChargeMonitorPrefs.markSuppressed(this, devId, lastLvl);
            }
        }
        cancelPollAlarm(this);
        ChargeMonitorPrefs.clearActive(this);
        mainHandler.post(new Runnable() {
            @Override
            public void run() {
                mainHandler.removeCallbacks(pollBackupTask);
                try {
                    stopForeground(STOP_FOREGROUND_REMOVE);
                } catch (Exception ignored) {
                }
                cancelProgressNotification(ChargeMonitorService.this);
                stopSelf();
            }
        });
    }

    private void ensureNotificationChannels() {
        NotificationManager nm = (NotificationManager) getSystemService(NOTIFICATION_SERVICE);
        if (nm == null) return;

        NotificationChannel progress = new NotificationChannel(
                CHANNEL_PROGRESS,
                "Kindle 充电进度",
                NotificationManager.IMPORTANCE_LOW
        );
        progress.setDescription("监测 Kindle 充电电量时显示的静音进度通知");
        progress.setShowBadge(false);
        progress.setSound(null, null);
        progress.enableVibration(false);
        progress.setLockscreenVisibility(Notification.VISIBILITY_PUBLIC);
        nm.createNotificationChannel(progress);

        NotificationChannel alert = new NotificationChannel(
                CHANNEL_ALERT,
                "Kindle 充满电提醒",
                NotificationManager.IMPORTANCE_HIGH
        );
        alert.setDescription("Kindle 达到设定充电阈值或充满时的提醒通知");
        alert.enableVibration(true);
        alert.setLockscreenVisibility(Notification.VISIBILITY_PUBLIC);
        nm.createNotificationChannel(alert);
    }

    private Notification buildProgressNotification() {
        String devName = ChargeMonitorPrefs.getDeviceName(this);
        int lvl = ChargeMonitorPrefs.getLastLevel(this);
        int threshold = ChargeMonitorPrefs.getThreshold(this);
        String note = ChargeMonitorPrefs.getLastStatusNote(this);

        String title = lvl >= 0
                ? (devName + " 充电中 · " + lvl + "%")
                : (devName + " 充电监测中");
        String text;
        if (!note.isEmpty()) {
            text = (lvl >= 0 ? ("上次 " + lvl + "% · ") : "") + note;
        } else {
            text = "达到 " + threshold + "% 将提醒你";
        }

        Intent openIntent = new Intent(this, MainActivity.class);
        openIntent.addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP | Intent.FLAG_ACTIVITY_NEW_TASK);
        PendingIntent contentPi = PendingIntent.getActivity(
                this, REQ_OPEN_APP, openIntent,
                PendingIntent.FLAG_UPDATE_CURRENT | PendingIntent.FLAG_IMMUTABLE
        );

        Intent stopIntent = new Intent(this, ChargeNotificationReceiver.class);
        stopIntent.setAction(ACTION_STOP);
        PendingIntent stopPi = PendingIntent.getBroadcast(
                this, REQ_STOP_RECEIVER, stopIntent,
                PendingIntent.FLAG_UPDATE_CURRENT | PendingIntent.FLAG_IMMUTABLE
        );

        Notification.Builder b = new Notification.Builder(this, CHANNEL_PROGRESS)
                .setSmallIcon(R.mipmap.ic_launcher)
                .setContentTitle(title)
                .setContentText(text)
                .setOngoing(true)
                .setOnlyAlertOnce(true)
                .setVisibility(Notification.VISIBILITY_PUBLIC)
                .setContentIntent(contentPi)
                .setProgress(100, Math.max(0, Math.min(100, lvl)), lvl < 0)
                .addAction(new Notification.Action.Builder(
                        android.R.drawable.ic_menu_close_clear_cancel,
                        "停止监测",
                        stopPi
                ).build());
        return b.build();
    }

    private void refreshProgressNotification() {
        try {
            NotificationManager nm = (NotificationManager) getSystemService(NOTIFICATION_SERVICE);
            if (nm != null && ChargeMonitorPrefs.isActive(this)) {
                nm.notify(NOTIF_PROGRESS_ID, buildProgressNotification());
            }
        } catch (Exception ignored) {
        }
    }

    private void showFullAlertNotification(String devName, int lvl, int threshold, boolean full) {
        try {
            ensureNotificationChannels();
            NotificationManager nm = (NotificationManager) getSystemService(NOTIFICATION_SERVICE);
            if (nm == null) return;

            Intent openIntent = new Intent(this, MainActivity.class);
            openIntent.addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP | Intent.FLAG_ACTIVITY_NEW_TASK);
            PendingIntent contentPi = PendingIntent.getActivity(
                    this, REQ_OPEN_APP, openIntent,
                    PendingIntent.FLAG_UPDATE_CURRENT | PendingIntent.FLAG_IMMUTABLE
            );

            String name = (devName != null && !devName.trim().isEmpty()) ? devName.trim() : "Kindle";
            String title;
            String text;
            if (full || lvl >= 100) {
                title = lvl >= 0 ? (name + " 已充满（" + lvl + "%）") : (name + " 已充满");
                text = "可以拔掉电源线了";
            } else {
                title = name + " 已充至 " + lvl + "%";
                text = "已达到设定的 " + threshold + "% 提醒阈值，可以拔掉电源线了";
            }

            Notification notification = new Notification.Builder(this, CHANNEL_ALERT)
                    .setSmallIcon(R.mipmap.ic_launcher)
                    .setContentTitle(title)
                    .setContentText(text)
                    .setAutoCancel(true)
                    .setCategory(Notification.CATEGORY_REMINDER)
                    .setVisibility(Notification.VISIBILITY_PUBLIC)
                    .setContentIntent(contentPi)
                    .build();
            nm.notify(NOTIF_ALERT_ID, notification);
        } catch (Exception e) {
            Log.w(TAG, "Failed to post full alert notification", e);
        }
    }
}
