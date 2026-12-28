package cn.legadobox.companion.ui;

import static org.junit.Assert.*;
import cn.legadobox.companion.model.DeviceModels.BoundDevice;
import cn.legadobox.companion.store.DeviceStore;
import java.text.SimpleDateFormat;
import java.util.Locale;
import org.json.JSONObject;
import org.junit.Test;

public class OfflineEntryTest {
    @Test public void originOnlyUsesSavedNumericAddress() {
        BoundDevice device = new BoundDevice();
        device.lastIp = "192.168.1.8";
        device.port = 0;
        assertEquals("http://192.168.1.8:9527", OfflineBoxView.originFor(device));
        device.port = 8350;
        assertEquals("http://192.168.1.8:8350", OfflineBoxView.originFor(device));
        for (String invalid : new String[] {"", null, "192.168.1.300", "127.0.0.1@other", "1.2.3.4/path"}) {
            device.lastIp = invalid;
            assertEquals("https://offline.invalid", OfflineBoxView.originFor(device));
        }
    }

    @Test public void summaryExcludesCredentialsAndHandlesQuotedNames() throws Exception {
        BoundDevice device = new BoundDevice();
        device.deviceAlias = "我的 \"Kindle\"";
        device.clientToken = "never-export-this-token";
        String text = OfflineBoxView.summary(device);
        assertFalse(text.contains(device.clientToken));
        JSONObject summary = new JSONObject(text);
        assertEquals(device.deviceAlias, summary.getString("name"));
        assertTrue(summary.getBoolean("trusted"));
        device.clientToken = "";
        assertFalse(new JSONObject(OfflineBoxView.summary(device)).getBoolean("trusted"));
    }

    @Test public void effectiveTodaySecClearsStaleCrossDayAndCrossYearValues() throws Exception {
        SimpleDateFormat fmt = new SimpleDateFormat("yyyy-MM-dd HH:mm:ss", Locale.US);
        long dec31Late = fmt.parse("2026-12-31 23:59:00").getTime();
        long jan01Early = fmt.parse("2027-01-01 00:01:00").getTime();
        long jan01Late = fmt.parse("2027-01-01 23:00:00").getTime();

        assertEquals(1800L, DeviceStore.effectiveTodaySec(1800L, dec31Late / 1000L, dec31Late));
        assertEquals(1800L, DeviceStore.effectiveTodaySec(1800L, jan01Early / 1000L, jan01Late));
        assertEquals(0L, DeviceStore.effectiveTodaySec(1800L, dec31Late / 1000L, jan01Early));
        assertEquals(600L, DeviceStore.effectiveTodaySec(600L, 0L, jan01Early));
        assertEquals(0L, DeviceStore.effectiveTodaySec(0L, jan01Early / 1000L, jan01Early));
    }
}
