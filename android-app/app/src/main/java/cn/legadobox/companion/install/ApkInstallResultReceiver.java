package cn.legadobox.companion.install;

import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.content.pm.PackageInstaller;
import android.os.Build;
import android.os.Handler;
import android.os.Looper;

public class ApkInstallResultReceiver extends BroadcastReceiver {
    public static final String ACTION_INSTALL_RESULT = "cn.legadobox.companion.install.APK_INSTALL_RESULT";

    public interface Listener {
        void onInstallFailure(int status, String message);
        void onInstallSuccess();
    }

    private static final Handler MAIN_HANDLER = new Handler(Looper.getMainLooper());
    private static volatile Listener listener;

    public static void setListener(Listener l) {
        listener = l;
    }

    @Override
    public void onReceive(Context context, Intent intent) {
        if (intent == null || !ACTION_INSTALL_RESULT.equals(intent.getAction())) {
            return;
        }
        int status = intent.getIntExtra(PackageInstaller.EXTRA_STATUS, PackageInstaller.STATUS_FAILURE);
        String rawMsg = intent.getStringExtra(PackageInstaller.EXTRA_STATUS_MESSAGE);

        if (status == PackageInstaller.STATUS_PENDING_USER_ACTION) {
            Intent confirmIntent = Build.VERSION.SDK_INT >= 33
                    ? intent.getParcelableExtra(Intent.EXTRA_INTENT, Intent.class)
                    : (Intent) intent.getParcelableExtra(Intent.EXTRA_INTENT);
            if (confirmIntent != null) {
                confirmIntent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
                try {
                    context.startActivity(confirmIntent);
                } catch (Exception e) {
                    notifyFailure(status, "无法打开系统安装确认页：" + e.getMessage());
                }
            } else {
                notifyFailure(status, "无法打开系统安装确认页");
            }
            return;
        }

        if (status == PackageInstaller.STATUS_SUCCESS) {
            final Listener l = listener;
            if (l != null) {
                MAIN_HANDLER.post(new Runnable() {
                    @Override
                    public void run() {
                        l.onInstallSuccess();
                    }
                });
            }
            return;
        }

        if (status == PackageInstaller.STATUS_FAILURE_ABORTED) {
            return;
        }

        if (status == PackageInstaller.STATUS_FAILURE_INVALID) {
            AppSelfUpdateManager.clearCachedApk(context);
        }
        notifyFailure(status, AppSelfUpdateManager.describeInstallFailureStatus(status, rawMsg));
    }

    private static void notifyFailure(final int status, final String message) {
        final Listener l = listener;
        if (l != null) {
            MAIN_HANDLER.post(new Runnable() {
                @Override
                public void run() {
                    l.onInstallFailure(status, message);
                }
            });
        }
    }
}
