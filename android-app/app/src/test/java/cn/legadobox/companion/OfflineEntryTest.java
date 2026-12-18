package cn.legadobox.companion.ui;

import static org.junit.Assert.*;
import cn.legadobox.companion.model.DeviceModels.BoundDevice;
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
}
