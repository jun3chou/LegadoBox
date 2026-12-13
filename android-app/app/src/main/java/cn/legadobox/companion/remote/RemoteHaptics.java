package cn.legadobox.companion.remote;

import android.content.Context;
import android.os.Build;
import android.os.VibrationEffect;
import android.os.Vibrator;
import android.os.VibratorManager;

public final class RemoteHaptics {
    private RemoteHaptics() {}

    private static Vibrator getVibrator(Context ctx) {
        if (ctx == null) return null;
        try {
            if (Build.VERSION.SDK_INT >= 31) {
                VibratorManager vm = (VibratorManager) ctx.getApplicationContext().getSystemService(Context.VIBRATOR_MANAGER_SERVICE);
                return vm != null ? vm.getDefaultVibrator() : null;
            }
            return (Vibrator) ctx.getApplicationContext().getSystemService(Context.VIBRATOR_SERVICE);
        } catch (Exception ignored) {
            return null;
        }
    }

    public static void vibratePress(Context ctx) {
        if (ctx == null || !RemotePrefs.isHapticEnabled(ctx)) return;
        Vibrator v = getVibrator(ctx);
        if (v == null || !v.hasVibrator()) return;
        try {
            if (Build.VERSION.SDK_INT >= 29) {
                v.vibrate(VibrationEffect.createPredefined(VibrationEffect.EFFECT_CLICK));
            } else {
                v.vibrate(VibrationEffect.createOneShot(18L, 120));
            }
        } catch (Exception ignored) {
        }
    }

    public static void vibrateSuccessTick(Context ctx) {
        if (ctx == null || !RemotePrefs.isHapticEnabled(ctx)) return;
        Vibrator v = getVibrator(ctx);
        if (v == null || !v.hasVibrator()) return;
        try {
            if (Build.VERSION.SDK_INT >= 29) {
                v.vibrate(VibrationEffect.createPredefined(VibrationEffect.EFFECT_TICK));
            } else {
                v.vibrate(VibrationEffect.createOneShot(12L, 85));
            }
        } catch (Exception ignored) {
        }
    }

    public static void vibrateErrorDouble(Context ctx) {
        if (ctx == null || !RemotePrefs.isHapticEnabled(ctx)) return;
        Vibrator v = getVibrator(ctx);
        if (v == null || !v.hasVibrator()) return;
        try {
            long[] timings = new long[]{0L, 36L, 72L, 36L};
            int[] amps = new int[]{0, 185, 0, 185};
            v.vibrate(VibrationEffect.createWaveform(timings, amps, -1));
        } catch (Exception ignored) {
        }
    }
}
