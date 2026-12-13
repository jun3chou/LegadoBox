package cn.legadobox.companion.remote;

import org.json.JSONObject;

public final class RemoteModels {
    private RemoteModels() {}

    public static final class RemoteDeviceTarget {
        public String deviceId = "";
        public String displayName = "";
        public String model = "";
        public String modelCode = "";
        public String modelFamily = "";
        public String shellColorId = "";
        public String ip = "";
        public int port = 9527;
        public String clientToken = "";
        public int batteryLevel = -1;
        public String recentBookName = "";
        public boolean online = false;
        public boolean sleeping = false;

        public JSONObject toJson() {
            JSONObject obj = new JSONObject();
            try {
                obj.put("deviceId", deviceId);
                obj.put("displayName", displayName);
                obj.put("model", model);
                obj.put("modelCode", modelCode);
                obj.put("modelFamily", modelFamily);
                obj.put("shellColorId", shellColorId);
                obj.put("ip", ip);
                obj.put("port", port);
                obj.put("clientToken", clientToken);
                obj.put("batteryLevel", batteryLevel);
                obj.put("recentBookName", recentBookName);
                obj.put("online", online);
                obj.put("sleeping", sleeping);
            } catch (Exception ignored) {
            }
            return obj;
        }

        public static RemoteDeviceTarget fromJson(JSONObject obj) {
            RemoteDeviceTarget d = new RemoteDeviceTarget();
            if (obj == null) return d;
            d.deviceId = obj.optString("deviceId", "");
            d.displayName = obj.optString("displayName", "Kindle");
            d.model = obj.optString("model", "");
            d.modelCode = obj.optString("modelCode", "");
            d.modelFamily = obj.optString("modelFamily", "");
            d.shellColorId = obj.optString("shellColorId", "");
            d.ip = obj.optString("ip", "");
            d.port = obj.optInt("port", 9527);
            if (d.port <= 0) d.port = 9527;
            d.clientToken = obj.optString("clientToken", "");
            d.batteryLevel = obj.optInt("batteryLevel", -1);
            d.recentBookName = obj.optString("recentBookName", "");
            d.online = obj.optBoolean("online", false);
            d.sleeping = obj.optBoolean("sleeping", false);
            return d;
        }
    }

    public static final class DeviceTapConfig {
        public int marginPct = 18; // 10..32 -> prev=marginPct%, next=(100-marginPct)%
        public int yPct = 52;      // 20..80
        public boolean invertX = false;
        public boolean swapXY = false;

        public JSONObject toJson() {
            JSONObject obj = new JSONObject();
            try {
                obj.put("marginPct", marginPct);
                obj.put("yPct", yPct);
                obj.put("invertX", invertX);
                obj.put("swapXY", swapXY);
            } catch (Exception ignored) {
            }
            return obj;
        }

        public static DeviceTapConfig fromJson(JSONObject obj) {
            DeviceTapConfig c = new DeviceTapConfig();
            if (obj == null) return c;
            c.marginPct = clampInt(obj.optInt("marginPct", 18), 10, 32);
            c.yPct = clampInt(obj.optInt("yPct", 52), 20, 80);
            c.invertX = obj.optBoolean("invertX", false);
            c.swapXY = obj.optBoolean("swapXY", false);
            return c;
        }

        private static int clampInt(int v, int min, int max) {
            if (v < min) return min;
            if (v > max) return max;
            return v;
        }
    }
}
