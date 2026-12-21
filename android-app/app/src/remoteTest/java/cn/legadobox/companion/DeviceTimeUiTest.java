package cn.legadobox.companion;

import static org.junit.Assert.*;
import static org.robolectric.util.ReflectionHelpers.*;

import android.os.Looper;
import android.view.View;
import android.view.ViewGroup;
import android.widget.TextView;
import cn.legadobox.companion.model.DeviceModels.DiscoveredDevice;
import cn.legadobox.companion.reader.LocalLibraryStore;
import cn.legadobox.companion.store.DeviceStore;
import java.text.SimpleDateFormat;
import java.util.Date;
import java.util.Locale;
import java.util.Map;
import org.junit.Test;
import org.junit.runner.RunWith;
import org.robolectric.Robolectric;
import org.robolectric.RobolectricTestRunner;
import org.robolectric.Shadows;
import org.robolectric.annotation.Config;

@RunWith(RobolectricTestRunner.class)
@Config(manifest = Config.NONE, sdk = 35, qualifiers = "zh-rCN-w360dp-h780dp-mdpi")
public class DeviceTimeUiTest {
    private static boolean contains(View v, String text) {
        if (v instanceof TextView label && label.getText().toString().contains(text)) return true;
        if (v instanceof ViewGroup group) {
            for (int i = 0; i < group.getChildCount(); i++) {
                if (contains(group.getChildAt(i),text)) return true;
            }
        }
        return false;
    }

    @Test public void rebindsOnlyAffectedCardAndPersistsWithoutDiscovery() {
        try (var controller = Robolectric.buildActivity(MainActivity.class)) {
            MainActivity activity = controller.get();
            DeviceStore store = new DeviceStore(activity);
            DiscoveredDevice first = new DiscoveredDevice(), second = new DiscoveredDevice();
            first.deviceId = "a";
            second.deviceId = "b";
            first.todaySec = 180;
            store.upsertDiscovered(first,false);
            store.upsertDiscovered(second,false);
            store.setDefaultDeviceId(first.deviceId);
            setField(activity,"store",store);
            callInstanceMethod(activity,"initThemeColors");
            callInstanceMethod(activity,"buildUi");
            Map<String,ViewGroup> cards = getField(activity,"hubCardSlots");
            View other = cards.get("b").getChildAt(0);
            Map<String,DiscoveredDevice> online = getField(activity,"onlineMap");
            online.put("a",first);
            String day = new SimpleDateFormat("yyyyMMdd",Locale.US).format(new Date());
            LocalLibraryStore.TimeListener listener = getField(activity,"timeListener");
            listener.onTimeConfirmed("a",day,120);
            Shadows.shadowOf(Looper.getMainLooper()).idle();
            assertTrue(contains(cards.get("a"),"今日 5分"));
            assertSame(other,cards.get("b").getChildAt(0));
            assertEquals(300,first.todaySec);
            assertEquals(300,new DeviceStore(activity).findById("a").todaySec);
            listener.onTimeConfirmed("b",day,60);
            listener.onTimeConfirmed("a","20200101",900);
            listener.onTimeConfirmed("removed",day,900);
            Shadows.shadowOf(Looper.getMainLooper()).idle();
            assertTrue(contains(cards.get("b"),"今日 1分"));
            assertEquals(300,store.findById("a").todaySec);
            assertNull(store.findById("removed"));
            assertTrue(store.getLastUsedDeviceId().isEmpty());
            assertFalse((boolean)getField(activity,"scanning"));
        }
    }
}
