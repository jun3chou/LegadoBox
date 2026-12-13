package cn.legadobox.companion.model;

import android.net.Uri;
import java.util.List;
import java.util.Locale;

public final class DeviceModels {
    private DeviceModels() {}

    public enum ShareAction {
        BOOKS("传书到开源阅读"),
        SOURCES("导入书源 (合并)"),
        UPDATE("更新开源阅读");

        public final String label;

        ShareAction(String label) {
            this.label = label;
        }
    }

    public static final class BoundDevice {
        public String deviceId = "";
        public String deviceAlias = "";
        public String deviceName = "";
        public String model = "";
        public String modelCode = "";
        public String modelFamily = "";
        public String firmware = "";
        public String serialTail = "";
        public String mdnsHost = "";
        public String lastIp = "";
        public int port = 9527;
        public String boxVersion = "";
        public String legadoVersion = "";
        public String shellColorId = "";
        public String recentBookName = "";
        public long todaySec = 0L;
        public int shelfCount = 0;
        public String clientToken = "";
        public boolean requirePin = true;
        public long lastUsedUnix = 0L;
        public long lastSeenUnix = 0L;

        public String displayName() {
            return pickDisplayName(deviceAlias, deviceName, modelCode, serialTail, model, lastIp);
        }

        public String baseUrl() {
            return "http://" + lastIp + ":" + (port > 0 ? port : 9527);
        }
    }

    public static final class DiscoveredDevice {
        public String deviceId = "";
        public String deviceAlias = "";
        public String deviceName = "";
        public String model = "";
        public String modelCode = "";
        public String modelFamily = "";
        public String firmware = "";
        public String serialTail = "";
        public String mdnsHost = "";
        public String ip = "";
        public int port = 9527;
        public String version = "";
        public String legadoVersion = "";
        public boolean legadoRunning = false;
        public boolean requirePin = true;
        public int shelfCount = 0;
        public long todaySec = 0L;
        public long totalSec = 0L;
        public String recentBookName = "";
        public int batteryLevel = -1;
        public boolean batteryCharging = false;
        public boolean batteryFromDiscovery = false;
        public boolean healthFallback = false;

        public String displayName() {
            return pickDisplayName(deviceAlias, deviceName, modelCode, serialTail, model, ip);
        }

        public String baseUrl() {
            return "http://" + ip + ":" + (port > 0 ? port : 9527);
        }
    }

    public static final class QrPayload {
        public final String host;
        public final int port;
        public final String pairCode;

        public QrPayload(String host, int port, String pairCode) {
            this.host = host;
            this.port = port;
            this.pairCode = pairCode;
        }

        public static QrPayload parseQrUrl(String raw) {
            if (raw == null) return null;
            String s = raw.trim();
            if (s.isEmpty()) return null;
            if (!s.startsWith("http://") && !s.startsWith("https://")) {
                if (s.matches("^[0-9.]+(:[0-9]+)?(/.*)?$")) {
                    s = "http://" + s;
                } else {
                    return null;
                }
            }
            try {
                java.net.URI uri = new java.net.URI(s);
                String host = uri.getHost();
                if (host == null || host.trim().isEmpty()) {
                    return null;
                }
                int port = uri.getPort();
                if (port <= 0) {
                    port = 9527;
                }
                String pairCode = "";
                String query = uri.getRawQuery();
                if (query != null && !query.isEmpty()) {
                    for (String part : query.split("&")) {
                        int eq = part.indexOf('=');
                        if (eq > 0) {
                            String k = java.net.URLDecoder.decode(part.substring(0, eq), "UTF-8");
                            String v = java.net.URLDecoder.decode(part.substring(eq + 1), "UTF-8");
                            if ("pair".equals(k) && !v.trim().isEmpty()) {
                                pairCode = v.trim();
                                break;
                            }
                        }
                    }
                }
                return new QrPayload(host.trim(), port, pairCode);
            } catch (Exception ignored) {
                return null;
            }
        }
    }

    public static final class SharedFileItem {
        public final Uri uri;
        public final String fileName;
        public final long sizeBytes;
        public final ShareAction detectedAction;

        public SharedFileItem(Uri uri, String fileName, long sizeBytes, ShareAction detectedAction) {
            this.uri = uri;
            this.fileName = fileName;
            this.sizeBytes = sizeBytes;
            this.detectedAction = detectedAction;
        }
    }

    public static String pickDisplayName(
            String alias,
            String deviceName,
            String modelCode,
            String serialTail,
            String model,
            String ip
    ) {
        if (alias != null && !alias.trim().isEmpty()) {
            return alias.trim();
        }
        if (deviceName != null) {
            String dn = deviceName.trim();
            if (!dn.isEmpty() && !"kindle".equalsIgnoreCase(dn)) {
                return dn;
            }
        }
        String mc = modelCode != null ? modelCode.trim() : "";
        String st = serialTail != null ? serialTail.trim() : "";
        if (!mc.isEmpty() && !st.isEmpty()) {
            return mc + " · " + st;
        }
        if (!mc.isEmpty()) {
            return mc;
        }
        if (model != null && !model.trim().isEmpty()) {
            return model.trim();
        }
        return ip != null && !ip.trim().isEmpty() ? ip.trim() : "Kindle";
    }

    public static String formatPhoneClientName(String globalDeviceName, String brand, String model) {
        String g = globalDeviceName != null ? globalDeviceName.trim() : "";
        if (!g.isEmpty() && !"android".equalsIgnoreCase(g) && !"unknown".equalsIgnoreCase(g)) {
            return g.length() > 36 ? g.substring(0, 36).trim() : g;
        }
        String b = brand != null ? brand.trim() : "";
        String m = model != null ? model.trim() : "";
        String out;
        if (!m.isEmpty() && !b.isEmpty()) {
            if (m.toLowerCase(Locale.ROOT).startsWith(b.toLowerCase(Locale.ROOT))) {
                out = m;
            } else {
                String normalizedBrand = b;
                if (b.equals(b.toLowerCase(Locale.ROOT)) && b.length() > 1) {
                    normalizedBrand = Character.toUpperCase(b.charAt(0)) + b.substring(1);
                }
                out = normalizedBrand + " " + m;
            }
        } else if (!m.isEmpty()) {
            out = m;
        } else if (!b.isEmpty()) {
            out = b;
        } else {
            out = "Android";
        }
        return out.length() > 36 ? out.substring(0, 36).trim() : out;
    }

    public static ShareAction classifyFile(String fileName, String mimeType) {
        String lower = fileName != null ? fileName.toLowerCase(Locale.ROOT).trim() : "";
        if (lower.endsWith(".json")) {
            return ShareAction.SOURCES;
        }
        if (lower.endsWith(".zip") && (lower.contains("legado") || lower.contains("kindle-legado") || lower.contains("update"))) {
            return ShareAction.UPDATE;
        }
        if (mimeType != null && mimeType.toLowerCase(Locale.ROOT).contains("json")) {
            return ShareAction.SOURCES;
        }
        return ShareAction.BOOKS;
    }

    public static String formatReadingSeconds(long sec) {
        if (sec <= 0) return "0分";
        long mins = Math.max(1L, sec / 60L);
        if (mins < 60L) return mins + "分";
        long h = mins / 60L;
        long m = mins % 60L;
        return m > 0 ? (h + "小时" + m + "分") : (h + "小时");
    }

    public static String formatBytes(long bytes) {
        if (bytes < 0) return "-";
        if (bytes < 1024) return bytes + " B";
        if (bytes < 1024 * 1024) return String.format(Locale.ROOT, "%.1f KB", bytes / 1024.0);
        return String.format(Locale.ROOT, "%.1f MB", bytes / (1024.0 * 1024.0));
    }

    public static String formatVersionTag(String raw) {
        if (raw == null) return "";
        String s = raw.trim();
        if (s.startsWith("v") || s.startsWith("V")) {
            s = s.substring(1).trim();
        }
        if (s.isEmpty() || "none".equalsIgnoreCase(s) || "unknown".equalsIgnoreCase(s)) {
            return "";
        }
        return "v" + s;
    }

    public static String formatFirmwareLabel(String raw) {
        if (raw == null) return "";
        String s = raw.trim();
        if (s.toLowerCase(Locale.ROOT).startsWith("kindle")) {
            s = s.substring(6).trim();
            if (s.startsWith(":") || s.startsWith("-") || s.startsWith("·")) {
                s = s.substring(1).trim();
            }
        }
        if (s.isEmpty() || "none".equalsIgnoreCase(s) || "unknown".equalsIgnoreCase(s)) {
            return "";
        }
        return s;
    }

    public static int compareSemver(String a, String b) {
        String[] pa = normalizeSemverCore(a).split("\\.");
        String[] pb = normalizeSemverCore(b).split("\\.");
        int n = Math.max(pa.length, pb.length);
        for (int i = 0; i < n; i++) {
            int va = i < pa.length ? parseIntSafe(pa[i]) : 0;
            int vb = i < pb.length ? parseIntSafe(pb[i]) : 0;
            if (va < vb) return -1;
            if (va > vb) return 1;
        }
        return 0;
    }

    private static String normalizeSemverCore(String raw) {
        if (raw == null) return "";
        String s = raw.trim();
        if (s.startsWith("v") || s.startsWith("V")) {
            s = s.substring(1).trim();
        }
        int dash = s.indexOf('-');
        if (dash >= 0) s = s.substring(0, dash);
        int plus = s.indexOf('+');
        if (plus >= 0) s = s.substring(0, plus);
        return s.trim();
    }

    private static int parseIntSafe(String s) {
        if (s == null || s.trim().isEmpty()) return 0;
        try {
            return Integer.parseInt(s.trim());
        } catch (Exception ignored) {
            return 0;
        }
    }

    public enum HubLightState {
        SCANNING,
        ALL_ONLINE,
        PARTIAL_OFFLINE,
        ALL_OFFLINE,
        EMPTY
    }

    public static HubLightState resolveHubLightState(boolean scanning, int onlineCount, int offlineSavedCount) {
        if (scanning) {
            return HubLightState.SCANNING;
        }
        if (onlineCount > 0 && offlineSavedCount > 0) {
            return HubLightState.PARTIAL_OFFLINE;
        }
        if (onlineCount > 0) {
            return HubLightState.ALL_ONLINE;
        }
        if (offlineSavedCount > 0) {
            return HubLightState.ALL_OFFLINE;
        }
        return HubLightState.EMPTY;
    }

    public static String resolveExpandedHubDeviceId(
            List<String> orderedIds,
            String preferredId,
            String defaultId
    ) {
        if (orderedIds == null || orderedIds.isEmpty()) {
            return "";
        }
        String pref = preferredId != null ? preferredId.trim() : "";
        if (!pref.isEmpty()) {
            for (String id : orderedIds) {
                if (pref.equals(id)) {
                    return pref;
                }
            }
        }
        String def = defaultId != null ? defaultId.trim() : "";
        if (!def.isEmpty()) {
            for (String id : orderedIds) {
                if (def.equals(id)) {
                    return def;
                }
            }
        }
        for (String id : orderedIds) {
            if (id != null && !id.trim().isEmpty()) {
                return id;
            }
        }
        return "";
    }

    public static String resolveExpandedOnlineDeviceId(
            List<DiscoveredDevice> orderedOnline,
            String preferredId,
            String defaultId
    ) {
        if (orderedOnline == null || orderedOnline.isEmpty()) {
            return "";
        }
        String pref = preferredId != null ? preferredId.trim() : "";
        if (!pref.isEmpty()) {
            for (DiscoveredDevice d : orderedOnline) {
                if (d != null && pref.equals(d.deviceId)) {
                    return pref;
                }
            }
        }
        String def = defaultId != null ? defaultId.trim() : "";
        if (!def.isEmpty()) {
            for (DiscoveredDevice d : orderedOnline) {
                if (d != null && def.equals(d.deviceId)) {
                    return def;
                }
            }
        }
        for (DiscoveredDevice d : orderedOnline) {
            if (d != null && d.deviceId != null && !d.deviceId.isEmpty()) {
                return d.deviceId;
            }
        }
        return "";
    }
}
