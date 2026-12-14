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
import android.media.AudioFocusRequest;
import android.media.AudioFormat;
import android.media.AudioManager;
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
            if (BlePolicy.expired(lastMs, SystemClock.elapsedRealtime(), mins)) {
                Log.i(TAG, "Service idleHandler auto-stop after " + mins + "m");
                stopAndCancelSelf();
            } else {
                long rem = Math.max(5_000L, mins * 60_000L - elapsed);
                idleHandler.postDelayed(this, rem);
            }
        }
    };

    private static final int VOLUME_BASELINE = 50;

    private final Object audioLock = new Object();
    private AudioTrack silentLoopTrack;
    private AudioFocusRequest audioFocusRequest;
    private boolean hasAudioFocus = false;
    private final AudioManager.OnAudioFocusChangeListener audioFocusListener =
            new AudioManager.OnAudioFocusChangeListener() {
                @Override
                public void onAudioFocusChange(int focusChange) {
                    Log.i(TAG, "AudioFocus change=" + focusChange);
                }
            };

    private MediaSession mediaSession;
    private VolumeProvider volumeProvider;
    private long lastVolumeAdjustAtMs = 0L;
    private boolean screenReceiverRegistered = false;

    public static int computeVolumeDelta(int targetVolume, int baseline) {
        return Integer.compare(targetVolume, baseline);
    }

    private final BroadcastReceiver screenStateReceiver = new BroadcastReceiver() {
        @Override
        public void onReceive(Context context, Intent intent) {
            if (intent == null) return;
            String act = intent.getAction();
            if (!RemotePrefs.isBgActive(RemoteVolumeService.this)) return;
            String engine = RemotePrefs.getBgEngine(RemoteVolumeService.this);
            updateMedia(engine, !Intent.ACTION_SCREEN_OFF.equals(act));
            refreshForegroundNotification(engine);
        }
    };

    public static void start(Context ctx) {
        if (ctx == null) return;
        Context appCtx = ctx.getApplicationContext();
        RemotePrefs.setBgActive(appCtx, true);
        Intent it = new Intent(appCtx, RemoteVolumeService.class);
        it.setAction(ACTION_START);
        try {
            appCtx.startForegroundService(it);
        } catch (RuntimeException denied) {
            RemotePrefs.setBgActive(appCtx, false);
            android.widget.Toast.makeText(ctx, "后台服务启动失败，请检查系统限制", android.widget.Toast.LENGTH_LONG).show();
            return;
        }
        RemoteTurnDispatcher.getInstance().notifyBgStateChanged(true, RemotePrefs.getBgEngine(appCtx));
    }

    public static void stop(Context ctx) {
        if (ctx == null) return;
        Context appCtx = ctx.getApplicationContext();
        RemotePrefs.setBgActive(appCtx, false);
        BleRemote.INSTANCE.sync(appCtx);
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
        String action = intent != null ? intent.getAction() : ACTION_SYNC;
        Log.i(TAG, "RemoteVolumeService onStartCommand action=" + action);
        if (ACTION_STOP.equals(action)) {
            stopAndCancelSelf();
            return START_NOT_STICKY;
        }

        if (ACTION_SWITCH_NEXT.equals(action) && !RemotePrefs.useBluetooth(this)) {
            RemoteDeviceTarget next = RemotePrefs.cycleNextOnlineDevice(this);
            if (next != null) {
                RemoteHaptics.vibratePress(this);
                RemoteTurnDispatcher.getInstance().notifyTargetChanged(next);
            }
        }

        boolean bluetooth = RemotePrefs.useBluetooth(this);
        if (!RemotePrefs.isBgActive(this)
                || (!ACTION_START.equals(action) && BlePolicy.expired(RemotePrefs.getLastActivityElapsedMs(this),
                        SystemClock.elapsedRealtime(), RemotePrefs.getIdleStopMinutes(this)))) {
            stopAndCancelSelf();
            return START_NOT_STICKY;
        }
        if (ACTION_START.equals(action)) RemotePrefs.recordActivityNow(this);
        scheduleIdleAutoStop(this);
        rescheduleIdleHandlerBackup();
        String engine = RemotePrefs.getBgEngine(this);
        try {
            Notification notification = buildNotification(engine);
            if (Build.VERSION.SDK_INT >= 29) {
                int types = ServiceInfo.FOREGROUND_SERVICE_TYPE_MEDIA_PLAYBACK;
                if (bluetooth && BleRemote.allowed(this)) types |= ServiceInfo.FOREGROUND_SERVICE_TYPE_CONNECTED_DEVICE;
                startForeground(NOTIF_ID, notification, types);
            } else {
                startForeground(NOTIF_ID, notification);
            }
        } catch (RuntimeException denied) {
            Log.w(TAG, "Unable to start volume service", denied);
            stopAndCancelSelf();
            return START_NOT_STICKY;
        }
        if (intent == null || ACTION_START.equals(action)) BleRemote.INSTANCE.sync(this);
        updateMedia(engine, isScreenInteractive());
        refreshForegroundNotification(engine);
        return START_STICKY;
    }

    private void updateMedia(String engine, boolean interactive) {
        boolean ble = RemotePrefs.useBluetooth(this);
        boolean use = BlePolicy.useMedia(ble, BleRemote.INSTANCE.ready(), interactive,
                RemoteTurnActivity.isForeground(), RemotePrefs.ENGINE_MEDIA.equals(engine));
        if (use) ensureMediaSession(true);
        else releaseMediaSession();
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
        BleRemote.INSTANCE.sync(this);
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
        boolean bluetooth = RemotePrefs.useBluetooth(this);
        RemoteDeviceTarget target = bluetooth ? null : RemotePrefs.resolveActiveDevice(this);
        String devName = target != null && !target.displayName.isEmpty() ? target.displayName : "未选择 Kindle";
        String batText = (target != null && target.batteryLevel >= 0) ? (target.batteryLevel + "% · ") : "";
        String engineLabel = RemotePrefs.ENGINE_ACCESSIBILITY.equals(engine) ? "无障碍模式" : "媒体通道";
        String contentText;
        if (bluetooth) {
            devName = BleRemote.INSTANCE.deviceName();
            contentText = BleRemote.INSTANCE.state() + (BleRemote.INSTANCE.ready()
                    ? (RemotePrefs.isVolDownIsNext(this) ? " · 音量− 下一页" : " · 音量＋ 下一页") : "");
        } else if (target == null) {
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

        Notification.Builder b = new Notification.Builder(this, CHANNEL_ID);
        b.setSmallIcon(R.mipmap.ic_launcher)
                .setContentTitle("翻页遥控中 · " + devName)
                .setContentText(contentText)
                .setOngoing(true)
                .setOnlyAlertOnce(true)
                .setVisibility(Notification.VISIBILITY_PUBLIC)
                .setContentIntent(contentPi)
                .setDeleteIntent(stopPi);
        if (!bluetooth) b.addAction(new Notification.Action.Builder(
                android.R.drawable.ic_menu_rotate, "切换设备", switchPi).build());
        b.addAction(new Notification.Action.Builder(android.R.drawable.ic_menu_close_clear_cancel,
                "停止息屏翻页", stopPi).build());
        if (mediaSession != null) {
            b.setStyle(new Notification.MediaStyle()
                    .setMediaSession(mediaSession.getSessionToken())
                    .setShowActionsInCompactView(bluetooth ? new int[]{0} : new int[]{0, 1}));
        }
        return b.build();
    }

    private void refreshForegroundNotification(String engine) {
        try {
            NotificationManager nm = (NotificationManager) getSystemService(NOTIFICATION_SERVICE);
            if (nm != null) {
                nm.notify(NOTIF_ID, buildNotification(engine));
            }
        } catch (Exception ignored) {
        }
    }

    private void handleVolumeDelta(int direction) {
        if (direction == 0 || !RemotePrefs.isBgActive(this)) return;
        if (Looper.myLooper() != Looper.getMainLooper()) {
            idleHandler.post(() -> handleVolumeDelta(direction));
            return;
        }
        if (mediaSession == null) return;
        long now = SystemClock.elapsedRealtime();
        if (now - lastVolumeAdjustAtMs < 110L) {
            return;
        }
        lastVolumeAdjustAtMs = now;
        if (volumeProvider != null) {
            volumeProvider.setCurrentVolume(VOLUME_BASELINE);
        }
        Log.i(TAG, "MediaSession volume delta=" + direction + " fg=" + RemoteTurnActivity.isForeground());
        if (!RemoteTurnActivity.isForeground() || !isScreenInteractive()) {
            boolean isVolumeDown = direction < 0;
            RemoteTurnDispatcher.getInstance().dispatchVolumeKey(RemoteVolumeService.this, isVolumeDown, true);
        }
    }

    private void ensureMediaSession(boolean keepSilentLoop) {
        boolean bluetooth = RemotePrefs.useBluetooth(this);
        RemoteDeviceTarget target = bluetooth ? null : RemotePrefs.resolveActiveDevice(this);
        String devName = target != null && !target.displayName.isEmpty() ? target.displayName : (bluetooth ? "蓝牙翻页" : "Kindle");

        if (mediaSession == null) {
            mediaSession = new MediaSession(this, "LegadoBoxRemoteTurn");
            volumeProvider = new VolumeProvider(VolumeProvider.VOLUME_CONTROL_ABSOLUTE, 100, VOLUME_BASELINE) {
                @Override
                public void onAdjustVolume(int direction) {
                    handleVolumeDelta(direction);
                }

                @Override
                public void onSetVolumeTo(int volume) {
                    int delta = computeVolumeDelta(volume, VOLUME_BASELINE);
                    if (delta != 0) {
                        handleVolumeDelta(delta);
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
                .setActions(PlaybackState.ACTION_PLAY
                        | PlaybackState.ACTION_PAUSE
                        | PlaybackState.ACTION_PLAY_PAUSE
                        | PlaybackState.ACTION_STOP)
                .setState(PlaybackState.STATE_PLAYING, 0L, 1.0f)
                .build();
        mediaSession.setPlaybackState(state);
        mediaSession.setActive(true);

        if (keepSilentLoop) {
            startSilentAudioLoop();
        }
    }

    private void requestAudioFocusLocked() {
        if (hasAudioFocus) return;
        try {
            AudioManager am = (AudioManager) getSystemService(AUDIO_SERVICE);
            if (am == null) return;
            AudioAttributes attrs = new AudioAttributes.Builder()
                    .setUsage(AudioAttributes.USAGE_MEDIA)
                    .setContentType(AudioAttributes.CONTENT_TYPE_MUSIC)
                    .build();
            AudioFocusRequest req = new AudioFocusRequest.Builder(AudioManager.AUDIOFOCUS_GAIN)
                    .setAudioAttributes(attrs)
                    .setWillPauseWhenDucked(false)
                    .setAcceptsDelayedFocusGain(true)
                    .setOnAudioFocusChangeListener(audioFocusListener)
                    .build();
            int res = am.requestAudioFocus(req);
            audioFocusRequest = req;
            hasAudioFocus = (res == AudioManager.AUDIOFOCUS_REQUEST_GRANTED
                    || res == AudioManager.AUDIOFOCUS_REQUEST_DELAYED);
            Log.i(TAG, "requestAudioFocus res=" + res);
        } catch (Exception e) {
            Log.w(TAG, "requestAudioFocus failed", e);
        }
    }

    private void startSilentAudioLoop() {
        synchronized (audioLock) {
            requestAudioFocusLocked();
            if (silentLoopTrack != null && silentLoopTrack.getPlayState() == AudioTrack.PLAYSTATE_PLAYING) {
                return;
            }
            if (silentLoopTrack != null) {
                try {
                    silentLoopTrack.release();
                } catch (Exception ignored) {
                }
                silentLoopTrack = null;
            }
            AudioTrack track = null;
            try {
                int sampleRate = 8000;
                int frames = 8000; // 1.0s silent PCM buffer looped in AudioFlinger with zero polling thread
                byte[] silence = new byte[frames * 2];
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
                track.setLoopPoints(0, frames, -1);
                track.setVolume(0f);
                track.play();
                silentLoopTrack = track;
                Log.i(TAG, "startSilentAudioLoop active");
            } catch (Exception e) {
                Log.w(TAG, "startSilentAudioLoop failed", e);
                if (track != null) {
                    try {
                        track.release();
                    } catch (Exception ignored) {
                    }
                }
            }
        }
    }

    private void stopSilentAudioLoop() {
        synchronized (audioLock) {
            if (silentLoopTrack != null) {
                try {
                    silentLoopTrack.pause();
                } catch (Exception ignored) {
                }
                try {
                    silentLoopTrack.stop();
                } catch (Exception ignored) {
                }
                try {
                    silentLoopTrack.flush();
                } catch (Exception ignored) {
                }
                try {
                    silentLoopTrack.release();
                } catch (Exception ignored) {
                }
                silentLoopTrack = null;
                Log.i(TAG, "stopSilentAudioLoop released");
            }
            if (hasAudioFocus && audioFocusRequest != null) {
                try {
                    AudioManager am = (AudioManager) getSystemService(AUDIO_SERVICE);
                    if (am != null) {
                        am.abandonAudioFocusRequest(audioFocusRequest);
                    }
                } catch (Exception ignored) {
                }
                hasAudioFocus = false;
                audioFocusRequest = null;
            }
        }
    }

    private void releaseMediaSession() {
        stopSilentAudioLoop();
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
