package cn.legadobox.companion.remote;

import android.accessibilityservice.AccessibilityService;
import android.content.ComponentName;
import android.content.Context;
import android.provider.Settings;
import android.text.TextUtils;
import android.util.Log;
import android.view.KeyEvent;
import android.view.accessibility.AccessibilityEvent;

public class RemoteVolumeAccessibilityService extends AccessibilityService {
    private static final String TAG = "LegadoBoxRemote";

    @Override
    protected void onServiceConnected() {
        super.onServiceConnected();
        Log.i(TAG, "Accessibility connected; engine=" + RemotePrefs.getBgEngine(this) + " bgActive=" + RemotePrefs.isBgActive(this));
        if (RemotePrefs.ENGINE_ACCESSIBILITY.equals(RemotePrefs.getBgEngine(this))
                && !RemotePrefs.isBgActive(this)) {
            RemoteVolumeService.start(this);
        }
    }

    @Override
    public void onAccessibilityEvent(AccessibilityEvent event) {
        // Only used for hardware volume key filtering when lockscreen accessibility mode is active.
    }

    @Override
    public void onInterrupt() {}

    @Override
    protected boolean onKeyEvent(KeyEvent event) {
        if (event == null) return false;
        int code = event.getKeyCode();
        if (code != KeyEvent.KEYCODE_VOLUME_UP && code != KeyEvent.KEYCODE_VOLUME_DOWN) {
            return false;
        }
        if (RemoteTurnActivity.isForeground()) {
            return false;
        }
        if (!RemotePrefs.isBgActive(this) || !RemotePrefs.ENGINE_ACCESSIBILITY.equals(RemotePrefs.getBgEngine(this))) {
            return false;
        }
        if (RemotePrefs.useBluetooth(this) && !BleRemote.INSTANCE.ready()) return false;
        if (event.getAction() == KeyEvent.ACTION_DOWN && event.getRepeatCount() == 0) {
            boolean isVolumeDown = code == KeyEvent.KEYCODE_VOLUME_DOWN;
            Log.i(TAG, "Accessibility onKeyEvent volDown=" + isVolumeDown);
            RemoteTurnDispatcher.getInstance().dispatchVolumeKey(this, isVolumeDown, true);
        }
        return true;
    }

    public static boolean isServiceEnabled(Context ctx) {
        if (ctx == null) return false;
        try {
            int enabled = Settings.Secure.getInt(ctx.getContentResolver(), Settings.Secure.ACCESSIBILITY_ENABLED, 0);
            if (enabled != 1) return false;
            String settingValue = Settings.Secure.getString(
                    ctx.getContentResolver(),
                    Settings.Secure.ENABLED_ACCESSIBILITY_SERVICES
            );
            if (TextUtils.isEmpty(settingValue)) return false;
            String expected = new ComponentName(ctx, RemoteVolumeAccessibilityService.class).flattenToString();
            TextUtils.SimpleStringSplitter splitter = new TextUtils.SimpleStringSplitter(':');
            splitter.setString(settingValue);
            while (splitter.hasNext()) {
                if (expected.equalsIgnoreCase(splitter.next())) {
                    return true;
                }
            }
        } catch (Exception ignored) {
        }
        return false;
    }
}
