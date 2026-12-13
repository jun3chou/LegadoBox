package cn.legadobox.companion.remote;

import android.app.AlarmManager;
import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.app.Service;
import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.content.IntentFilter;
import android.content.pm.ServiceInfo;
import android.media.AudioAttributes;
import android.media.AudioFormat;
import android.media.AudioTrack;
import android.media.MediaMetadata;
import android.media.VolumeProvider;
import android.media.session.MediaSession;
import android.media.session.PlaybackState;
import android.os.Build;
import android.os.Handler;
import android.os.IBinder;
import android.os.Looper;
import android.os.PowerManager;
import android.os.SystemClock;
import android.util.Log;
import cn.legadobox.companion.R;
import cn.legadobox.companion.remote.RemoteModels.RemoteDeviceTarget;

public class RemoteVolumeService extends Service {
    public static final String ACTION_START = "cn.legadobox.companion.remote.START";
    public static final String ACTION_STOP = "cn.legadobox.companion.remote.STOP";
    public static final String ACTION_SYNC = "cn.legadobox.companion.remote.SYNC";
    public static final String ACTION_SWITCH_NEXT = "cn.legadobox.companion.remote.SWITCH_NEXT";
    public static final String ACTION_IDLE_TIMEOUT = "cn.legadobox.companion.remote.IDLE_TIMEOUT";

    private static final String TAG = "LegadoBoxRemote";
    private static final String LEGACY_CHANNEL_ID = "legadobox_remote_turn";
    private static final String CHANNEL_ID = "legadobox_remote_turn_v2";
    public static final int NOTIF_ID = 9528;

    private final Handler idleHandler = new Handler(Looper.getMainLooper());
    private final Runnable idleBackupTask = new Runnable() {
        @Override
        public void run() {
            if (!RemotePrefs.isBgActive(RemoteVolumeService.this)) return;
            int mins = RemotePrefs.getIdleStopMinutes(RemoteVolumeService.this);
            if (mins <= 0) return;
            long lastMs = RemotePrefs.getLastActivityElapsedMs(RemoteVolumeService.this);
            long elapsed = SystemClock.elapsedRealtime() - lastMs;
            if (lastMs <= 0L || elapsed >= (mins * 60_000L - 5_000L)) {
                Log.i(TAG, "Service idleHandler auto-stop after " + mins + "m");
                stopAndCancelSelf();
            } else {
                long rem = Math.max(5_000L, mins * 60_000L - elapsed);
                idleHandler.postDelayed(this, rem);
            }
        }
    };

    private MediaSession mediaSession;
    private VolumeProvider volumeProvider;
    private long lastVolumeAdjustAtMs = 0L;
    private boolean screenReceiverRegistered = false;

    private final BroadcastReceiver screenStateReceiver = new BroadcastReceiver() {
        @Override
        public void onReceive(Context context, Intent intent) {
            if (intent == null) return;
            String act = intent.getAction();
            if (!RemotePrefs.isBgActive(RemoteVolumeService.this)) return;
            String engine = RemotePrefs.getBgEngine(RemoteVolumeService.this);
            if (Intent.ACTION_SCREEN_OFF.equals(act)) {
                // AccessibilityService.onKeyEvent only receives keys while screen is ON;
                // activate MediaSession on screen OFF so hardware volume keys keep working.
                Log.i(TAG, "ACTION_SCREEN_OFF -> ensureMediaSession engine=" + engine);
                ensureMediaSession(true);
            } else if (Intent.ACTION_SCREEN_ON.equals(act)) {
                if (RemotePrefs.ENGINE_ACCESSIBILITY.equals(engine)) {
                    Log.i(TAG, "ACTION_SCREEN_ON -> releaseMediaSession for accessibility");
                    releaseMediaSession();
                }
            }
        }
    };

    public static void start(Context ctx) {
        if (ctx == null) return;
        Context appCtx = ctx.getApplicationContext();
        RemotePrefs.setBgActive(appCtx, true);
        Intent it = new Intent(appCtx, RemoteVolumeService.class);
        it.setAction(ACTION_START);
        if (Build.VERSION.SDK_INT >= 26) {
            appCtx.startForegroundService(it);
        } else {
            appCtx.startService(it);
        }
        RemoteTurnDispatcher.getInstance().notifyBgStateChanged(true, RemotePrefs.getBgEngine(appCtx));
    }

    public static void stop(Context ctx) {
        if (ctx == null) return;
        Context appCtx = ctx.getApplicationContext();
        RemotePrefs.setBgActive(appCtx, false);
        cancelIdleAutoStop(appCtx);
        try {
            NotificationManager nm = (NotificationManager) appCtx.getSystemService(Context.NOTIFICATION_SERVICE);
            if (nm != null) {
                nm.cancel(NOTIF_ID);
            }
        } catch (Exception ignored) {
        }
        Intent svc = new Intent(appCtx, RemoteVolumeService.class);
        svc.setAction(ACTION_STOP);
        try {
            appCtx.stopService(svc);
        } catch (Exception ignored) {
        }
        RemoteTurnDispatcher.getInstance().notifyBgStateChanged(false, RemotePrefs.getBgEngine(appCtx));
    }

    public static void scheduleIdleAutoStop(Context ctx) {
        if (ctx == null) return;
        Context appCtx = ctx.getApplicationContext();
        AlarmManager am = (AlarmManager) appCtx.getSystemService(Context.ALARM_SERVICE);
        if (am == null) return;
        Intent it = new Intent(appCtx, RemoteNotificationReceiver.class);
        it.setAction(ACTION_IDLE_TIMEOUT);
        PendingIntent pi = PendingIntent.getBroadcast(
                appCtx, 104, it,
                PendingIntent.FLAG_UPDATE_CURRENT | PendingIntent.FLAG_IMMUTABLE
        );
        am.cancel(pi);
        if (!RemotePrefs.isBgActive(appCtx)) return;
        int mins = RemotePrefs.getIdleStopMinutes(appCtx);
        if (mins <= 0) return;
        long lastMs = RemotePrefs.getLastActivityElapsedMs(appCtx);
        long baseMs = lastMs > 0L ? lastMs : SystemClock.elapsedRealtime();
        long triggerAt = Math.max(SystemClock.elapsedRealtime() + 5_000L, baseMs + mins * 60_000L);
        am.set(AlarmManager.ELAPSED_REALTIME, triggerAt, pi);
    }

    public static void cancelIdleAutoStop(Context ctx) {
        if (ctx == null) return;
        Context appCtx = ctx.getApplicationContext();
        try {
            AlarmManager am = (AlarmManager) appCtx.getSystemService(Context.ALARM_SERVICE);
            if (am == null) return;
            Intent it = new Intent(appCtx, RemoteNotificationReceiver.class);
            it.setAction(ACTION_IDLE_TIMEOUT);
            PendingIntent pi = PendingIntent.getBroadcast(
                    appCtx, 104, it,
                    PendingIntent.FLAG_UPDATE_CURRENT | PendingIntent.FLAG_IMMUTABLE
            );
            am.cancel(pi);
        } catch (Exception ignored) {
        }
    }

    public static void syncNotification(Context ctx) {
        if (ctx == null) return;
        Context appCtx = ctx.getApplicationContext();
        if (!RemotePrefs.isBgActive(appCtx)) return;
        Intent it = new Intent(appCtx, RemoteVolumeService.class);
        it.setAction(ACTION_SYNC);
        try {
            appCtx.startService(it);
        } catch (Exception ignored) {
        }
    }

    @Override
    public void onCreate() {
        super.onCreate();
        ensureNotificationChannel();
        if (!screenReceiverRegistered) {
            IntentFilter filter = new IntentFilter();
            filter.addAction(Intent.ACTION_SCREEN_OFF);
            filter.addAction(Intent.ACTION_SCREEN_ON);
            if (Build.VERSION.SDK_INT >= 33) {
                registerReceiver(screenStateReceiver, filter, Context.RECEIVER_NOT_EXPORTED);
            } else {
                registerReceiver(screenStateReceiver, filter);
            }
            screenReceiverRegistered = true;
        }
    }

    @Override
    public int onStartCommand(Intent intent, int flags, int startId) {
        String action = intent != null ? intent.getAction() : ACTION_START;
        Log.i(TAG, "RemoteVolumeService onStartCommand action=" + action);
        if (ACTION_STOP.equals(action)) {
            stopAndCancelSelf();
            return START_NOT_STICKY;
        }

        if (ACTION_SWITCH_NEXT.equals(action)) {
            RemoteDeviceTarget next = RemotePrefs.cycleNextOnlineDevice(this);
            if (next != null) {
                RemoteHaptics.vibratePress(this);
                RemoteTurnDispatcher.getInstance().notifyTargetChanged(next);
            }
        }

        boolean active = RemotePrefs.isBgActive(this);
        if (!active && !ACTION_START.equals(action)) {
            releaseMediaSession();
            stopForeground(STOP_FOREGROUND_REMOVE);
            stopSelf();
            return START_NOT_STICKY;
        }

        RemotePrefs.setBgActive(this, true);
        if (ACTION_START.equals(action)) {
            RemotePrefs.recordActivityNow(this);
        }
        scheduleIdleAutoStop(this);
        rescheduleIdleHandlerBackup();

        String engine = RemotePrefs.getBgEngine(this);
        boolean interactive = isScreenInteractive();
        if (RemotePrefs.ENGINE_MEDIA.equals(engine)) {
            ensureMediaSession(ACTION_START.equals(action) || !interactive);
        } else if (!interactive) {
            ensureMediaSession(true);
        } else {
            releaseMediaSession();
        }

        Notification notif = buildNotification(engine);
        if (Build.VERSION.SDK_INT >= 29) {
            startForeground(NOTIF_ID, notif, ServiceInfo.FOREGROUND_SERVICE_TYPE_MEDIA_PLAYBACK);
        } else {
            startForeground(NOTIF_ID, notif);
        }
        return START_STICKY;
    }

    @Override
    public void onDestroy() {
        idleHandler.removeCallbacksAndMessages(null);
        cancelIdleAutoStop(this);
        if (screenReceiverRegistered) {
            try {
                unregisterReceiver(screenStateReceiver);
            } catch (Exception ignored) {
            }
            screenReceiverRegistered = false;
        }
        releaseMediaSession();
        cancelNotification();
        super.onDestroy();
    }

    private void rescheduleIdleHandlerBackup() {
        idleHandler.removeCallbacks(idleBackupTask);
        if (!RemotePrefs.isBgActive(this)) return;
        int mins = RemotePrefs.getIdleStopMinutes(this);
        if (mins <= 0) return;
        long lastMs = RemotePrefs.getLastActivityElapsedMs(this);
        long elapsed = lastMs > 0L ? Math.max(0L, SystemClock.elapsedRealtime() - lastMs) : 0L;
        long rem = Math.max(5_000L, mins * 60_000L - elapsed);
        idleHandler.postDelayed(idleBackupTask, rem);
    }

    private void stopAndCancelSelf() {
        idleHandler.removeCallbacksAndMessages(null);
        cancelIdleAutoStop(this);
        RemotePrefs.setBgActive(this, false);
        releaseMediaSession();
        stopForeground(STOP_FOREGROUND_REMOVE);
        cancelNotification();
        stopSelf();
        RemoteTurnDispatcher.getInstance().notifyBgStateChanged(false, RemotePrefs.getBgEngine(this));
    }

    private void cancelNotification() {
        try {
            NotificationManager nm = (NotificationManager) getSystemService(NOTIFICATION_SERVICE);
            if (nm != null) {
                nm.cancel(NOTIF_ID);
            }
        } catch (Exception ignored) {
        }
    }

    @Override
    public IBinder onBind(Intent intent) {
        return null;
    }

    private boolean isScreenInteractive() {
        try {
            PowerManager pm = (PowerManager) getSystemService(POWER_SERVICE);
            return pm == null || pm.isInteractive();
        } catch (Exception ignored) {
            return true;
        }
    }

    private void ensureNotificationChannel() {
        if (Build.VERSION.SDK_INT < 26) return;
        NotificationManager nm = (NotificationManager) getSystemService(NOTIFICATION_SERVICE);
        if (nm == null) return;
        try {
            nm.deleteNotificationChannel(LEGACY_CHANNEL_ID);
        } catch (Exception ignored) {
        }
        NotificationChannel ch = new NotificationChannel(
                CHANNEL_ID,
                "音量键翻页遥控",
                NotificationManager.IMPORTANCE_DEFAULT
        );
        ch.setDescription("在锁屏或后台保持音量键控制 Kindle 翻页");
        ch.setShowBadge(false);
        ch.setSound(null, null);
        ch.enableVibration(false);
        ch.setLockscreenVisibility(Notification.VISIBILITY_PUBLIC);
        nm.createNotificationChannel(ch);
    }

    private Notification buildNotification(String engine) {
        RemoteDeviceTarget target = RemotePrefs.resolveActiveDevice(this);
        String devName = target != null && !target.displayName.isEmpty() ? target.displayName : "未选择 Kindle";
        String batText = (target != null && target.batteryLevel >= 0) ? (target.batteryLevel + "% · ") : "";
        String engineLabel = RemotePrefs.ENGINE_ACCESSIBILITY.equals(engine) ? "无障碍模式" : "媒体通道";
        String contentText;
        if (target == null) {
            contentText = engineLabel + " · 未发现在线 Kindle";
        } else if (target.sleeping) {
            contentText = batText + engineLabel + " · 设备休眠中";
        } else {
            contentText = batText + engineLabel + " · 锁屏按音量键翻页";
        }

        Intent openIntent = new Intent(this, RemoteTurnActivity.class);
        openIntent.addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP | Intent.FLAG_ACTIVITY_NEW_TASK);
        PendingIntent contentPi = PendingIntent.getActivity(
                this, 101, openIntent,
                PendingIntent.FLAG_UPDATE_CURRENT | PendingIntent.FLAG_IMMUTABLE
        );

        Intent switchIntent = new Intent(this, RemoteNotificationReceiver.class);
        switchIntent.setAction(ACTION_SWITCH_NEXT);
        PendingIntent switchPi = PendingIntent.getBroadcast(
                this, 102, switchIntent,
                PendingIntent.FLAG_UPDATE_CURRENT | PendingIntent.FLAG_IMMUTABLE
        );

        Intent stopIntent = new Intent(this, RemoteNotificationReceiver.class);
        stopIntent.setAction(ACTION_STOP);
        PendingIntent stopPi = PendingIntent.getBroadcast(
                this, 103, stopIntent,
                PendingIntent.FLAG_UPDATE_CURRENT | PendingIntent.FLAG_IMMUTABLE
        );

        Notification.Builder b = Build.VERSION.SDK_INT >= 26
                ? new Notification.Builder(this, CHANNEL_ID)
                : new Notification.Builder(this);
        b.setSmallIcon(R.mipmap.ic_launcher)
                .setContentTitle("翻页遥控中 · " + devName)
                .setContentText(contentText)
                .setOngoing(true)
                .setOnlyAlertOnce(true)
                .setVisibility(Notification.VISIBILITY_PUBLIC)
                .setContentIntent(contentPi)
                .setDeleteIntent(stopPi)
                .addAction(new Notification.Action.Builder(android.R.drawable.ic_menu_rotate, "切换设备", switchPi).build())
                .addAction(new Notification.Action.Builder(android.R.drawable.ic_menu_close_clear_cancel, "退出", stopPi).build());
        return b.build();
    }

    private void ensureMediaSession(boolean primeSilentAudio) {
        RemoteDeviceTarget target = RemotePrefs.resolveActiveDevice(this);
        String devName = target != null && !target.displayName.isEmpty() ? target.displayName : "Kindle";

        if (mediaSession == null) {
            mediaSession = new MediaSession(this, "LegadoBoxRemoteTurn");
            volumeProvider = new VolumeProvider(VolumeProvider.VOLUME_CONTROL_RELATIVE, 100, 50) {
                @Override
                public void onAdjustVolume(int direction) {
                    if (direction == 0) return;
                    long now = SystemClock.elapsedRealtime();
                    if (now - lastVolumeAdjustAtMs < 110L) {
                        return;
                    }
                    lastVolumeAdjustAtMs = now;
                    setCurrentVolume(50);
                    Log.i(TAG, "MediaSession onAdjustVolume dir=" + direction + " fg=" + RemoteTurnActivity.isForeground());
                    if (!RemoteTurnActivity.isForeground()) {
                        boolean isVolumeDown = direction < 0;
                        RemoteTurnDispatcher.getInstance().dispatchVolumeKey(RemoteVolumeService.this, isVolumeDown, true);
                    }
                }
            };
            mediaSession.setPlaybackToRemote(volumeProvider);
            mediaSession.setCallback(new MediaSession.Callback() {
                @Override
                public void onStop() {
                    stop(RemoteVolumeService.this);
                }
            });
        }

        MediaMetadata meta = new MediaMetadata.Builder()
                .putString(MediaMetadata.METADATA_KEY_TITLE, "LegadoBox 翻页遥控")
                .putString(MediaMetadata.METADATA_KEY_ARTIST, devName)
                .build();
        mediaSession.setMetadata(meta);

        PlaybackState state = new PlaybackState.Builder()
                .setActions(PlaybackState.ACTION_PLAY | PlaybackState.ACTION_PAUSE | PlaybackState.ACTION_STOP)
                .setState(PlaybackState.STATE_PLAYING, 0L, 1.0f)
                .build();
        mediaSession.setPlaybackState(state);
        mediaSession.setActive(true);

        if (primeSilentAudio) {
            primeSilentAudioSession();
        }
    }

    private void primeSilentAudioSession() {
        new Thread(new Runnable() {
            @Override
            public void run() {
                AudioTrack track = null;
                try {
                    int sampleRate = 8000;
                    int samples = 1280; // ~160ms silence without grabbing audio focus
                    byte[] silence = new byte[samples * 2];
                    track = new AudioTrack.Builder()
                            .setAudioAttributes(new AudioAttributes.Builder()
                                    .setUsage(AudioAttributes.USAGE_MEDIA)
                                    .setContentType(AudioAttributes.CONTENT_TYPE_MUSIC)
                                    .build())
                            .setAudioFormat(new AudioFormat.Builder()
                                    .setEncoding(AudioFormat.ENCODING_PCM_16BIT)
                                    .setSampleRate(sampleRate)
                                    .setChannelMask(AudioFormat.CHANNEL_OUT_MONO)
                                    .build())
                            .setBufferSizeInBytes(silence.length)
                            .setTransferMode(AudioTrack.MODE_STATIC)
                            .build();
                    track.write(silence, 0, silence.length);
                    track.play();
                    Thread.sleep(180L);
                } catch (Exception ignored) {
                } finally {
                    if (track != null) {
                        try {
                            track.stop();
                        } catch (Exception ignored) {
                        }
                        try {
                            track.release();
                        } catch (Exception ignored) {
                        }
                    }
                }
            }
        }, "lb-silent-prime").start();
    }

    private void releaseMediaSession() {
        if (mediaSession != null) {
            try {
                mediaSession.setActive(false);
                mediaSession.release();
            } catch (Exception ignored) {
            }
            mediaSession = null;
            volumeProvider = null;
        }
    }
}
