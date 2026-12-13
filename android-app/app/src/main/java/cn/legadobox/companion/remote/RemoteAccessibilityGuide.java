package cn.legadobox.companion.remote;

import android.app.AppOpsManager;
import android.content.Context;
import android.os.Build;
import android.os.Process;
import java.util.Locale;

public final class RemoteAccessibilityGuide {
    public enum GuideMode {
        INITIAL,
        RETURNED_BLOCKED,
        RETURNED_FROM_APP_INFO
    }

    public enum RestrictedState {
        ALLOWED,
        RESTRICTED,
        UNKNOWN
    }

    public static final class BrandGuide {
        public final String brandKey;
        public final boolean appInfoFirst;
        public final String appInfoPathHint;
        public final String accessibilityEntryHint;

        public BrandGuide(String brandKey, boolean appInfoFirst, String appInfoPathHint, String accessibilityEntryHint) {
            this.brandKey = brandKey;
            this.appInfoFirst = appInfoFirst;
            this.appInfoPathHint = appInfoPathHint;
            this.accessibilityEntryHint = accessibilityEntryHint;
        }
    }

    private static final String OP_ACCESS_RESTRICTED_SETTINGS = "android:access_restricted_settings";

    private RemoteAccessibilityGuide() {}

    public static BrandGuide resolveBrandGuide(String manufacturer, String brand) {
        String raw = ((manufacturer != null ? manufacturer : "") + " " + (brand != null ? brand : ""))
                .toLowerCase(Locale.ROOT)
                .trim();
        if (containsAny(raw, "xiaomi", "redmi", "poco")) {
            return new BrandGuide(
                    "xiaomi",
                    true,
                    "在应用信息页滑到最底部（或点右上角 ⋮），开启「允许受限设置」",
                    "在「已下载的应用」中找到「LegadoBox 音量键翻页」并开启"
            );
        }
        if (containsAny(raw, "oppo", "oneplus", "realme")) {
            return new BrandGuide(
                    "oppo",
                    false,
                    "在应用信息页点右上角 ⋮，选择「允许受限设置」",
                    "在「已下载的应用」中找到「LegadoBox 音量键翻页」并开启"
            );
        }
        if (containsAny(raw, "vivo", "iqoo")) {
            return new BrandGuide(
                    "vivo",
                    false,
                    "在应用信息页底部或右上角 ⋮，开启「允许受限设置」",
                    "在「已下载的应用」中找到「LegadoBox 音量键翻页」并开启"
            );
        }
        if (containsAny(raw, "samsung")) {
            return new BrandGuide(
                    "samsung",
                    false,
                    "在应用信息页点右上角 ⋮，选择「允许受限设置」",
                    "在「已安装的应用程序」中找到「LegadoBox 音量键翻页」并开启"
            );
        }
        if (containsAny(raw, "huawei", "honor")) {
            return new BrandGuide(
                    "huawei",
                    false,
                    "在应用信息页点右上角 ⋮（如有）开启「允许受限设置」",
                    "在「已安装的服务」中找到「LegadoBox 音量键翻页」并开启"
            );
        }
        return new BrandGuide(
                "generic",
                false,
                "在应用信息页右上角 ⋮ 或页面最底部，开启「允许受限设置」",
                "找到「LegadoBox 音量键翻页」（通常在「已下载的应用」内）并开启"
        );
    }

    public static RestrictedState probeRestrictedState(Context ctx) {
        if (ctx == null) {
            return RestrictedState.UNKNOWN;
        }
        if (Build.VERSION.SDK_INT < 33) {
            return RestrictedState.ALLOWED;
        }
        try {
            AppOpsManager aom = (AppOpsManager) ctx.getSystemService(Context.APP_OPS_SERVICE);
            if (aom == null) {
                return RestrictedState.UNKNOWN;
            }
            int mode = aom.unsafeCheckOpNoThrow(
                    OP_ACCESS_RESTRICTED_SETTINGS,
                    Process.myUid(),
                    ctx.getPackageName()
            );
            if (mode == AppOpsManager.MODE_ALLOWED) {
                return RestrictedState.ALLOWED;
            }
            if (mode == AppOpsManager.MODE_ERRORED || mode == AppOpsManager.MODE_IGNORED) {
                return RestrictedState.RESTRICTED;
            }
            return RestrictedState.UNKNOWN;
        } catch (Throwable ignored) {
            return RestrictedState.UNKNOWN;
        }
    }

    private static boolean containsAny(String haystack, String... tokens) {
        for (String token : tokens) {
            if (haystack.contains(token)) {
                return true;
            }
        }
        return false;
    }
}
