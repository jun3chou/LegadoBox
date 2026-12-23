package cn.legadobox.companion;

import static org.junit.Assert.*;
import static org.robolectric.Shadows.shadowOf;
import static org.robolectric.util.ReflectionHelpers.*;

import android.content.Context;
import android.content.Intent;
import android.os.Looper;
import android.provider.Settings;
import android.view.View;
import android.view.ViewGroup;
import android.widget.FrameLayout;
import android.widget.TextView;
import cn.legadobox.companion.install.AppSelfUpdateManager;
import cn.legadobox.companion.install.AppSelfUpdateManager.AppUpdateCheckResult;
import cn.legadobox.companion.install.InstallPackageManager;
import cn.legadobox.companion.store.DeviceStore;
import java.io.File;
import java.nio.file.Files;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.TimeUnit;
import java.util.zip.ZipEntry;
import java.util.zip.ZipOutputStream;
import org.junit.Before;
import org.junit.Test;
import org.junit.runner.RunWith;
import org.robolectric.Robolectric;
import org.robolectric.RobolectricTestRunner;
import org.robolectric.annotation.Config;
import org.robolectric.annotation.Implementation;
import org.robolectric.annotation.Implements;

@RunWith(RobolectricTestRunner.class)
@Config(manifest = Config.NONE, sdk = 35, packageName = "cn.legadobox.companion",
        shadows = AppUpdateInstallUiTest.InstallSession.class)
public class AppUpdateInstallUiTest {
    @Implements(value = AppSelfUpdateManager.class, isInAndroidSdk = false)
    public static class InstallSession {
        static int calls;
        static boolean fail;

        @Implementation protected static void installApkViaSession(Context context, File file) {
            calls++;
            if (fail) throw new IllegalStateException("Session unavailable");
            // Otherwise simulate a committed session with no confirmation or error callback.
        }
    }

    @Before public void resetSession() {
        InstallSession.calls = 0;
        InstallSession.fail = false;
    }

    private static View findInstall(View view) {
        if (view.getVisibility() != View.VISIBLE) return null;
        if (view instanceof TextView text && "安装".contentEquals(text.getText())) {
            return (View) text.getParent();
        }
        if (view instanceof ViewGroup group) {
            for (int i = 0; i < group.getChildCount(); i++) {
                View found = findInstall(group.getChildAt(i));
                if (found != null) return found;
            }
        }
        return null;
    }

    private static File cacheUpdate(MainActivity activity) throws Exception {
        File dir = InstallPackageManager.getCacheDir(activity);
        File file = new File(dir, "legado-box-android-update.apk");
        try (var zip = new ZipOutputStream(Files.newOutputStream(file.toPath()))) {
            zip.setLevel(0);
            zip.putNextEntry(new ZipEntry("AndroidManifest.xml"));
            zip.write(new byte[1024]);
            zip.putNextEntry(new ZipEntry("classes.dex"));
            zip.write(0);
        }
        Files.write(new File(dir, "android-update-meta.json").toPath(),
                "{\"version\":\"2.1.1\"}".getBytes(java.nio.charset.StandardCharsets.UTF_8));
        return file;
    }

    private static void tapInstall(MainActivity activity, boolean allowed, String url) throws Exception {
        shadowOf(activity.getPackageManager()).setCanRequestPackageInstalls(allowed);
        File file = cacheUpdate(activity);
        setField(activity, "store", new DeviceStore(activity));
        callInstanceMethod(activity, "initThemeColors");
        callInstanceMethod(activity, "buildUi");
        setField(activity, "rootContainer", new FrameLayout(activity));
        setField(activity, "appUpdateCheckInFlight", true);
        callInstanceMethod(activity, "showBatchUpdateDialog");
        var update = new AppUpdateCheckResult(true, "2.1.0", "2.1.1", true, "", "",
                file.getName(), file.length(), "", url, "", "");
        callInstanceMethod(activity, "finishAppCheck", ClassParameter.from(AppUpdateCheckResult.class, update));
        View install = findInstall(getField(activity, "modalSheet"));
        assertNotNull(install);
        assertTrue(install.performClick());
    }

    private static void finishBackgroundWork(MainActivity activity) throws Exception {
        ExecutorService executor = getField(activity, "bgExecutor");
        executor.shutdown();
        assertTrue(executor.awaitTermination(5, TimeUnit.SECONDS));
        shadowOf(Looper.getMainLooper()).idle();
    }

    private static void assertInstaller(MainActivity activity) {
        Intent intent = shadowOf(activity).getNextStartedActivity();
        assertNotNull("Expected a foreground installer launch", intent);
        assertEquals(Intent.ACTION_VIEW, intent.getAction());
        assertEquals("application/vnd.android.package-archive", intent.getType());
        assertEquals("content://" + activity.getPackageName() +
                ".installfileprovider/legado-box-android-update.apk", intent.getDataString());
        assertEquals(intent.getData(), intent.getClipData().getItemAt(0).getUri());
        assertTrue((intent.getFlags() & Intent.FLAG_GRANT_READ_URI_PERMISSION) != 0);
        assertNull(shadowOf(activity).getNextStartedActivity());
    }

    @Test public void manualInstallOpensVerifiedCacheWithoutWaitingForSession() throws Exception {
        try (var controller = Robolectric.buildActivity(MainActivity.class)) {
            MainActivity activity = controller.get();
            tapInstall(activity, true, "https://example.invalid/update.apk");
            finishBackgroundWork(activity);
            assertEquals(0, InstallSession.calls);
            assertInstaller(activity);
        }
    }

    @Test public void verifiedCacheNeedsNoNewDownloadUrl() throws Exception {
        try (var controller = Robolectric.buildActivity(MainActivity.class)) {
            MainActivity activity = controller.get();
            tapInstall(activity, true, "");
            assertInstaller(activity);
        }
    }

    @Test public void permissionReturnContinuesManualInstallOnlyWhenGranted() throws Exception {
        for (boolean granted : new boolean[]{false, true}) {
            try (var controller = Robolectric.buildActivity(MainActivity.class)) {
                MainActivity activity = controller.get();
                tapInstall(activity, false, "https://example.invalid/update.apk");
                var settings = shadowOf(activity).getNextStartedActivityForResult();
                assertEquals(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES,
                        shadowOf(activity).getNextStartedActivity().getAction());
                assertNull(shadowOf(activity).getNextStartedActivity());
                shadowOf(activity.getPackageManager()).setCanRequestPackageInstalls(granted);
                activity.onActivityResult(settings.requestCode, MainActivity.RESULT_CANCELED, null);
                if (granted) assertInstaller(activity);
                else assertNull(shadowOf(activity).getNextStartedActivity());
                assertNull(AppSelfUpdateManager.consumeRecentPendingInstallFile(activity, 300_000));
            }
        }
    }

    @Test public void missingFileHandlerFallsBackToOneSession() throws Exception {
        try (var controller = Robolectric.buildActivity(MainActivity.class)) {
            MainActivity activity = controller.get();
            shadowOf(activity.getApplication()).checkActivities(true);
            try {
                tapInstall(activity, true, "https://example.invalid/update.apk");
                finishBackgroundWork(activity);
                assertEquals(1, InstallSession.calls);
            } finally {
                shadowOf(activity.getApplication()).checkActivities(false);
            }
        }
    }

    @Test public void newDownloadStillTriesSessionBeforeOpeningFileOnFailure() throws Exception {
        try (var controller = Robolectric.buildActivity(MainActivity.class)) {
            MainActivity activity = controller.get();
            shadowOf(activity.getPackageManager()).setCanRequestPackageInstalls(true);
            InstallSession.fail = true;
            callInstanceMethod(activity, "launchApkInstaller",
                    ClassParameter.from(File.class, cacheUpdate(activity)), ClassParameter.from(boolean.class, true));
            finishBackgroundWork(activity);
            assertEquals(1, InstallSession.calls);
            assertInstaller(activity);
        }
    }
}
