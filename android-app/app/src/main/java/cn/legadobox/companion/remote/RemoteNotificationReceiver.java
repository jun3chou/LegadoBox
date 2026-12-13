package cn.legadobox.companion.remote;

import android.app.NotificationManager;
import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.os.SystemClock;
import android.util.Log;
import cn.legadobox.companion.remote.RemoteModels.RemoteDeviceTarget;

public class RemoteNotificationReceiver extends BroadcastReceiver {
    private static final String TAG = "LegadoBoxRemote";

    @Override
    public void onReceive(Context context, Intent intent) {
        if (context == null || intent == null) return;
        Context appCtx = context.getApplicationContext();
        String action = intent.getAction();
        Log.i(TAG, "RemoteNotificationReceiver onReceive action=" + action);

        if (RemoteVolumeService.ACTION_STOP.equals(action)) {
            stopAndClear(appCtx);
            Log.i(TAG, "Broadcast ACTION_STOP handled");
        } else if (RemoteVolumeService.ACTION_IDLE_TIMEOUT.equals(action)) {
            if (!RemotePrefs.isBgActive(appCtx)) {
                RemoteVolumeService.cancelIdleAutoStop(appCtx);
                return;
            }
            int mins = RemotePrefs.getIdleStopMinutes(appCtx);
            if (mins <= 0) {
                RemoteVolumeService.cancelIdleAutoStop(appCtx);
                return;
            }
            long lastMs = RemotePrefs.getLastActivityElapsedMs(appCtx);
            long elapsed = SystemClock.elapsedRealtime() - lastMs;
            long thresholdMs = mins * 60_000L;
            if (lastMs <= 0L || elapsed >= (thresholdMs - 5_000L)) {
                Log.i(TAG, "Idle auto-stop triggered after " + mins + "m");
                stopAndClear(appCtx);
            } else {
                RemoteVolumeService.scheduleIdleAutoStop(appCtx);
            }
        } else if (RemoteVolumeService.ACTION_SWITCH_NEXT.equals(action)) {
            RemoteDeviceTarget next = RemotePrefs.cycleNextOnlineDevice(appCtx);
            if (next != null) {
                RemoteHaptics.vibratePress(appCtx);
                RemoteTurnDispatcher.getInstance().notifyTargetChanged(next);
            }
            if (RemotePrefs.isBgActive(appCtx)) {
                RemoteVolumeService.syncNotification(appCtx);
            }
        }
    }

    private static void stopAndClear(Context appCtx) {
        RemotePrefs.setBgActive(appCtx, false);
        RemoteVolumeService.cancelIdleAutoStop(appCtx);
        try {
            NotificationManager nm = (NotificationManager) appCtx.getSystemService(Context.NOTIFICATION_SERVICE);
            if (nm != null) {
                nm.cancel(RemoteVolumeService.NOTIF_ID);
            }
        } catch (Exception ignored) {
        }
        try {
            appCtx.stopService(new Intent(appCtx, RemoteVolumeService.class));
        } catch (Exception ignored) {
        }
        RemoteTurnDispatcher.getInstance().notifyBgStateChanged(false, RemotePrefs.getBgEngine(appCtx));
    }
}
