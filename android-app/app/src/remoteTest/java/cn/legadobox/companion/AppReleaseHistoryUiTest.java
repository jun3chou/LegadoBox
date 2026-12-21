package cn.legadobox.companion;

import static org.junit.Assert.*;
import static org.robolectric.util.ReflectionHelpers.*;

import android.app.Dialog;
import android.content.Context;
import android.os.Looper;
import android.view.View;
import android.view.ViewGroup;
import android.widget.PopupMenu;
import android.widget.ScrollView;
import android.widget.TextView;
import cn.legadobox.companion.install.AppSelfUpdateManager;
import cn.legadobox.companion.install.AppSelfUpdateManager.AppUpdateCheckResult;
import cn.legadobox.companion.model.DeviceModels.DiscoveredDevice;
import cn.legadobox.companion.net.KindleBoxApi;
import cn.legadobox.companion.net.KindleBoxApi.SelfUpdateCheckResult;
import cn.legadobox.companion.store.DeviceStore;
import java.util.Map;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.TimeUnit;
import org.junit.Test;
import org.junit.runner.RunWith;
import org.robolectric.Robolectric;
import org.robolectric.RobolectricTestRunner;
import org.robolectric.Shadows;
import org.robolectric.annotation.Config;
import org.robolectric.annotation.Implementation;
import org.robolectric.annotation.Implements;
import org.robolectric.shadows.ShadowDialog;
import org.robolectric.shadows.ShadowPopupMenu;

@org.robolectric.annotation.GraphicsMode(org.robolectric.annotation.GraphicsMode.Mode.NATIVE)
@RunWith(RobolectricTestRunner.class)
@Config(manifest = Config.NONE, sdk = 35, qualifiers = "zh-rCN-w360dp-h780dp-mdpi",
        shadows = {AppReleaseHistoryUiTest.Updates.class, AppReleaseHistoryUiTest.Phone.class})
public class AppReleaseHistoryUiTest {
    @Implements(value = AppSelfUpdateManager.class, isInAndroidSdk = false)
    public static class Phone {
        @Implementation protected static String getInstalledVersionName(Context ctx) { return "2.0.0"; }
    }

    @Implements(value = KindleBoxApi.class, isInAndroidSdk = false)
    public static class Updates {
        @Implementation protected static SelfUpdateCheckResult checkBoxSelfUpdate(String ip, int port, String token) {
            return new SelfUpdateCheckResult(true, true, false, "5.0.0", "5.1.0",
                    "设备日志", "url", "", "", "");
        }
        @Implementation protected static SelfUpdateCheckResult checkLegadoRemoteUpdate(
                String ip, int port, String token, boolean force) {
            return new SelfUpdateCheckResult(true, true, false, "", "0.7.0",
                    "阅读日志", "url", "", "", "");
        }
    }

    private static TextView find(View view, String label) {
        if (view.getVisibility() != View.VISIBLE) return null;
        if (view instanceof TextView tv && tv.getText().toString().contains(label)) return tv;
        if (view instanceof ViewGroup group) {
            for (int i = 0; i < group.getChildCount(); i++) {
                TextView found = find(group.getChildAt(i), label);
                if (found != null) return found;
            }
        }
        return null;
    }

    private static AppUpdateCheckResult result(boolean ok, boolean update) {
        return new AppUpdateCheckResult(ok, "2.0.0", update ? "2.1.0" : "2.0.0", update,
                update ? "新版说明\n".repeat(100) : "当前版说明", "2026-12-21", "", 0, "", "", "", "");
    }

    private static void setup(MainActivity activity) {
        setField(activity, "store", new DeviceStore(activity));
        callInstanceMethod(activity, "initThemeColors");
        callInstanceMethod(activity, "buildUi");
        setField(activity, "rootContainer", new android.widget.FrameLayout(activity));
        // Simulate a pending startup check. No discovery or real update calls.
        setField(activity, "appUpdateCheckInFlight", true);
        activity.getSharedPreferences("legadobox_companion", 0).edit()
                .putString("app_release_history_v1", "[{\"version\":\"2.0.0\",\"body\":\"当前版说明\"}]").apply();
    }

    private static void finish(MainActivity activity, AppUpdateCheckResult result) {
        callInstanceMethod(activity, "finishAppCheck", ClassParameter.from(AppUpdateCheckResult.class, result));
    }

    @Test public void offlineLogSurvivesFailureAndStartupCheckCompletesOnOpenSheet() {
        try (var controller = Robolectric.buildActivity(MainActivity.class)) {
            MainActivity activity = controller.get();
            setup(activity);
            callInstanceMethod(activity, "showBatchUpdateDialog");
            View sheet = getField(activity, "modalSheet");
            assertNotNull(find(sheet, "暂无在线 Kindle"));
            assertNotNull(find(sheet, "本机应用"));
            assertEquals("本机应用更新日志", find(sheet, "更新日志 ›").getContentDescription());
            finish(activity, result(false, false));
            assertNotNull(find(sheet, "检查失败"));
            assertTrue(find(sheet, "检查更新").isEnabled());
            find(sheet, "更新日志 ›").performClick();
            Dialog dialog = ShadowDialog.getLatestDialog();
            assertNotNull(find(dialog.getWindow().getDecorView(), "当前版说明"));
            dialog.dismiss();
            assertTrue((boolean) getField(activity, "modalOpen"));
        }
    }

    @Test public void latestStillHasLogAndUpgradePreservesLegacyNotes() {
        try (var controller = Robolectric.buildActivity(MainActivity.class)) {
            MainActivity activity = controller.get();
            setup(activity);
            var prefs = activity.getSharedPreferences("legadobox_companion", 0);
            prefs.edit().clear().putString("app_self_update_cache_v1",
                    "{\"ok\":true,\"currentVersion\":\"1.3.0\",\"latestVersion\":\"2.0.0\",\"releaseNotes\":\"旧缓存\"}").apply();
            assertNull(AppSelfUpdateManager.loadCachedResult(activity));
            assertFalse(prefs.contains("app_self_update_cache_v1"));
            assertEquals("旧缓存", AppSelfUpdateManager.releaseHistory(activity, "2.0.0", null).get(0).body);
            callInstanceMethod(activity, "showBatchUpdateDialog");
            finish(activity, result(true, false));
            View sheet = getField(activity, "modalSheet");
            assertNotNull(find(sheet, "已是最新"));
            find(sheet, "更新日志 ›").performClick();
            Dialog dialog = ShadowDialog.getLatestDialog();
            assertNotNull(find(dialog.getWindow().getDecorView(), "当前版说明"));
            dialog.dismiss();
        }
    }

    @Test public void versionPickerStaysOutsideScrollableNotes() {
        try (var controller = Robolectric.buildActivity(MainActivity.class)) {
            MainActivity activity = controller.get();
            setup(activity);
            callInstanceMethod(activity, "showBatchUpdateDialog");
            finish(activity, result(true, true));
            View sheet = getField(activity, "modalSheet");
            find(sheet, "更新日志 ›").performClick();
            Dialog dialog = ShadowDialog.getLatestDialog();
            View root = dialog.getWindow().getDecorView();
            assertNotNull(find(root, "本机应用更新日志"));
            TextView picker = find(root, "v2.1.0 · 可更新");
            assertNotNull(picker);
            ScrollView body = (ScrollView) find(root, "新版说明").getParent();
            Shadows.shadowOf(Looper.getMainLooper()).idle();
            body.scrollTo(0, 48);
            assertEquals(48, body.getScrollY());
            for (View v = picker; v.getParent() instanceof View; v = (View) v.getParent())
                assertFalse(v instanceof ScrollView);
            picker.performClick();
            PopupMenu menu = ShadowPopupMenu.getLatestPopupMenu();
            assertTrue(menu.getMenu().performIdentifierAction(1, 0));
            assertNotNull(find(root, "v2.0.0 · 当前"));
            assertNotNull(find(root, "当前版说明"));
            Shadows.shadowOf(Looper.getMainLooper()).idle();
            assertEquals(0, body.getScrollY());
            picker.performClick();
            assertTrue(ShadowPopupMenu.getLatestPopupMenu().getMenu().performIdentifierAction(0, 0));
            Shadows.shadowOf(Looper.getMainLooper()).idle();
            assertEquals(48, body.getScrollY());
            dialog.dismiss();
        }
    }

    @Test @Config(qualifiers = "zh-rCN-w320dp-h640dp-night-mdpi")
    public void multipleDevicesKeepIndependentSelectionsAndLogs() throws Exception {
        try (var controller = Robolectric.buildActivity(MainActivity.class)) {
            MainActivity activity = controller.get();
            setup(activity);
            ExecutorService executor = Executors.newSingleThreadExecutor();
            setField(activity, "bgExecutor", executor);
            Map<String, DiscoveredDevice> devices = getField(activity, "onlineMap");
            for (int i = 0; i < 2; i++) {
                DiscoveredDevice device = new DiscoveredDevice();
                device.deviceId = "test" + i;
                device.deviceAlias = "Kindle " + i;
                device.requirePin = false;
                device.version = i == 0 ? "5.0.0" : "5.1.0";
                device.legadoVersion = i == 0 ? "" : "0.7.0";
                devices.put(device.deviceId, device);
            }
            callInstanceMethod(activity, "showBatchUpdateDialog");
            executor.shutdown();
            assertTrue(executor.awaitTermination(5, TimeUnit.SECONDS));
            Shadows.shadowOf(Looper.getMainLooper()).idle();
            finish(activity, result(true, false));
            View sheet = getField(activity, "modalSheet");
            sheet.measure(View.MeasureSpec.makeMeasureSpec(272, View.MeasureSpec.EXACTLY),
                    View.MeasureSpec.makeMeasureSpec(590, View.MeasureSpec.AT_MOST));
            sheet.layout(0, 0, 272, sheet.getMeasuredHeight());
            assertEquals(1, find(sheet, "更新中心").getLineCount());
            assertEquals(1, find(sheet, "LegadoBox").getLineCount());
            assertEquals("LegadoBox Kindle 版更新日志",
                    find((View) find(sheet, "最新版").getParent(), "更新日志").getContentDescription());
            assertNotNull(find(sheet, "更新（1 台）"));
            find(sheet, "全选").performClick();
            find(sheet, "取消全选").performClick();
            assertFalse(find(sheet, "从本地安装包更新").isEnabled());
            find(sheet, "开源阅读").performClick();
            assertNotNull(find(sheet, "安装（1 台）"));
            TextView log = find((View) find(sheet, "最新版").getParent(), "更新日志");
            log.performClick();
            Dialog dialog = ShadowDialog.getLatestDialog();
            assertNotNull(find(dialog.getWindow().getDecorView(), "阅读日志"));
            dialog.dismiss();
            assertTrue(find(sheet, "从本地安装包更新").isEnabled());
            find(sheet, "LegadoBox").performClick();
            assertNotNull(find(sheet, "已选 0/2 台"));
        }
    }
}
