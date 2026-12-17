package cn.legadobox.companion;

import static org.junit.Assert.*;
import static org.robolectric.util.ReflectionHelpers.*;
import android.view.View;
import android.view.ViewGroup;
import android.widget.TextView;
import cn.legadobox.companion.model.DeviceModels.DiscoveredDevice;
import cn.legadobox.companion.store.DeviceStore;
import cn.legadobox.companion.ui.OfflineBoxView;
import org.junit.Test;
import org.junit.runner.RunWith;
import org.robolectric.Robolectric;
import org.robolectric.RobolectricTestRunner;
import org.robolectric.annotation.Config;

@RunWith(RobolectricTestRunner.class)
@Config(manifest = Config.NONE, sdk = 35, qualifiers = "zh-rCN-w360dp-h780dp-mdpi")
public class OfflineEntryUiTest {
    private View find(View view, String label) {
        if (view instanceof TextView t && label.contentEquals(t.getText())) return view;
        if (view instanceof ViewGroup group) {
            for (int i = 0; i < group.getChildCount(); i++) {
                View match = find(group.getChildAt(i), label);
                if (match != null) return match;
            }
        }
        return null;
    }

    @Test public void cardOpensLocalPage() { checkOfflineEntry(false); }
    @Test public void gridOpensLocalPage() { checkOfflineEntry(true); }

    private void checkOfflineEntry(boolean grid) {
        // Build the hub without onCreate's LAN discovery and update checks.
        try (var controller = Robolectric.buildActivity(MainActivity.class)) {
            MainActivity activity = controller.get();
            DeviceStore store = new DeviceStore(activity);
            DiscoveredDevice saved = new DiscoveredDevice();
            saved.deviceId = "offline-test";
            saved.deviceAlias = "我的书房";
            saved.ip = "192.0.2.7";
            saved.requirePin = true;
            store.upsertDiscovered(saved, false);
            long seen = store.findById(saved.deviceId).lastSeenUnix;
            setField(activity, "store", store);
            setField(activity, "shelfLayoutMode", grid);
            callInstanceMethod(activity, "initThemeColors");
            callInstanceMethod(activity, "buildUi");
            View root = getField(activity, "hubListContainer");
            assertNull(find(root, "远程启动"));
            View button = find(root, grid ? saved.deviceAlias : "进入 ›");
            assertNotNull(button);
            while (!button.isClickable()) button = (View) button.getParent();
            assertTrue(button.performClick());
            assertFalse((boolean) getField(activity, "activeDeviceOnline"));
            OfflineBoxView local = getField(activity, "webView");
            assertTrue(local.getSettings().getBlockNetworkLoads());
            assertFalse(local.getSettings().getAllowFileAccess());
            assertEquals(seen, store.findById(saved.deviceId).lastSeenUnix);
            assertTrue(store.getLastUsedDeviceId().isEmpty());
        }
    }
}
