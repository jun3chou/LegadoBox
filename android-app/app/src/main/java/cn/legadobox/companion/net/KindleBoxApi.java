package cn.legadobox.companion.net;

import android.content.Context;
import android.net.ConnectivityManager;
import android.net.LinkAddress;
import android.net.LinkProperties;
import android.net.Network;
import android.net.NetworkCapabilities;
import cn.legadobox.companion.model.DeviceModels.DiscoveredDevice;
import cn.legadobox.companion.model.DeviceModels.ShareAction;
import java.io.BufferedOutputStream;
import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.HttpURLConnection;
import java.net.Inet4Address;
import java.net.InetSocketAddress;
import java.net.Proxy;
import java.net.Socket;
import java.net.SocketTimeoutException;
import java.net.UnknownHostException;
import java.net.URL;
import java.net.URLEncoder;
import java.nio.charset.StandardCharsets;
import java.util.Locale;
import org.json.JSONObject;

public final class KindleBoxApi {
    private KindleBoxApi() {}

    public static final String USER_AGENT_TAG = "LegadoBoxCompanion/1.0";

    private static final int USER_CONNECT_MS = 2500;
    private static final int USER_READ_MS = 6000;
    private static volatile Context appContext;

    public static void initNetworkContext(Context context) {
        appContext = context != null ? context.getApplicationContext() : null;
    }

    static boolean isConnectTimeout(Throwable e) {
        if (!(e instanceof SocketTimeoutException)) return false;
        String msg = e.getMessage();
        if (msg == null) return false;
        String lower = msg.toLowerCase(Locale.ROOT);
        return lower.contains("failed to connect") || lower.contains("connect timed out");
    }

    // Only display fixed diagnostics. Exceptions and response bodies may contain private data.
    private static String networkReason(Exception e) {
        if (e instanceof SocketTimeoutException) {
            return isConnectTimeout(e)
                    ? "连接超时，请检查局域网权限或关闭移动数据重试"
                    : "响应超时，请确认 Kindle 亮屏并重试";
        }
        if (e instanceof SecurityException) return "请检查应用联网权限";
        if (e instanceof UnknownHostException) return "地址无法解析";
        if (e instanceof IOException) return "网络连接失败，请检查地址和联网权限";
        return "响应格式异常";
    }

    private static String httpReason(int status) {
        return status == 404 ? "接口不存在，请检查 Kindle 版是否需要升级" : "服务返回 HTTP " + status;
    }

    private static final class InfoFailure extends IOException {
        InfoFailure(String reason) { super(reason); }
    }

    public static String infoFailureMessage(Exception e) {
        return "获取设备信息失败 · " + (e instanceof InfoFailure ? e.getMessage() : networkReason(e));
    }

    public static final class AuthCheckResult {
        public final boolean reachable;
        public final boolean requirePin;
        public final boolean authenticated;
        public final boolean trusted;
        public final String deviceId;
        public final String deviceName;

        public final String failure;
        public final boolean discardAddress;

        public AuthCheckResult(boolean reachable, boolean requirePin, boolean authenticated, boolean trusted, String deviceId, String deviceName) {
            this(reachable, requirePin, authenticated, trusted, deviceId, deviceName, "", false);
        }

        private AuthCheckResult(boolean reachable, boolean requirePin, boolean authenticated, boolean trusted,
                                String deviceId, String deviceName, String failure, boolean discardAddress) {
            this.failure = failure;
            this.discardAddress = discardAddress;
            this.reachable = reachable;
            this.requirePin = requirePin;
            this.authenticated = authenticated;
            this.trusted = trusted;
            this.deviceId = deviceId;
            this.deviceName = deviceName;
        }
    }

    public static final class BindResult {
        public final boolean ok;
        public final String error;
        public final String clientId;
        public final String clientToken;
        public final String deviceId;
        public final String deviceName;
        public final String mdnsHost;

        public BindResult(boolean ok, String error, String clientId, String clientToken, String deviceId, String deviceName, String mdnsHost) {
            this.ok = ok;
            this.error = error;
            this.clientId = clientId;
            this.clientToken = clientToken;
            this.deviceId = deviceId;
            this.deviceName = deviceName;
            this.mdnsHost = mdnsHost;
        }
    }

    public static final class UploadResult {
        public final boolean ok;
        public final String message;
        public final String error;
        public final boolean needsAuth;
        public final String newVersion;

        public UploadResult(boolean ok, String message, String error, boolean needsAuth) {
            this(ok, message, error, needsAuth, "");
        }

        public UploadResult(boolean ok, String message, String error, boolean needsAuth, String newVersion) {
            this.ok = ok;
            this.message = message;
            this.error = error;
            this.needsAuth = needsAuth;
            this.newVersion = newVersion != null ? newVersion : "";
        }
    }

    public static final class SelfUpdateCheckResult {
        public final boolean ok;
        public final boolean hasUpdate;
        public final boolean needsAuth;
        public final String currentVersion;
        public final String latestVersion;
        public final String releaseNotes;
        public final String downloadUrl;
        public final String expectedSha256;
        public final String message;
        public final String error;

        public SelfUpdateCheckResult(
                boolean ok,
                boolean hasUpdate,
                boolean needsAuth,
                String currentVersion,
                String latestVersion,
                String downloadUrl,
                String expectedSha256,
                String message,
                String error
        ) {
            this(ok, hasUpdate, needsAuth, currentVersion, latestVersion, "", downloadUrl, expectedSha256, message, error);
        }

        public SelfUpdateCheckResult(
                boolean ok,
                boolean hasUpdate,
                boolean needsAuth,
                String currentVersion,
                String latestVersion,
                String releaseNotes,
                String downloadUrl,
                String expectedSha256,
                String message,
                String error
        ) {
            this.ok = ok;
            this.hasUpdate = hasUpdate;
            this.needsAuth = needsAuth;
            this.currentVersion = currentVersion != null ? currentVersion : "";
            this.latestVersion = latestVersion != null ? latestVersion : "";
            this.releaseNotes = releaseNotes != null ? releaseNotes : "";
            this.downloadUrl = downloadUrl != null ? downloadUrl : "";
            this.expectedSha256 = expectedSha256 != null ? expectedSha256 : "";
            this.message = message != null ? message : "";
            this.error = error != null ? error : "";
        }
    }

    public static final class ActionResult {
        public final boolean ok;
        public final String message;
        public final String error;
        public final boolean needsAuth;
        public final String deviceName;

        public ActionResult(boolean ok, String message, String error, boolean needsAuth) {
            this(ok, message, error, needsAuth, "");
        }

        public ActionResult(boolean ok, String message, String error, boolean needsAuth, String deviceName) {
            this.ok = ok;
            this.message = message;
            this.error = error;
            this.needsAuth = needsAuth;
            this.deviceName = deviceName != null ? deviceName : "";
        }
    }

    public static final class TurnPageResult {
        public final boolean ok;
        public final boolean sleeping;
        public final boolean needsAuth;
        public final long latencyMs;
        public final String message;
        public final String error;

        public TurnPageResult(boolean ok, boolean sleeping, boolean needsAuth, long latencyMs, String message, String error) {
            this.ok = ok;
            this.sleeping = sleeping;
            this.needsAuth = needsAuth;
            this.latencyMs = latencyMs;
            this.message = message != null ? message : "";
            this.error = error != null ? error : "";
        }
    }

    public static final class WallpaperDescriptor {
        public final String path;
        public final String versionKey;

        public WallpaperDescriptor(String path, String versionKey) {
            this.path = path;
            this.versionKey = versionKey;
        }
    }

    public static WallpaperDescriptor parseActiveWallpaperDescriptor(JSONObject wpJson, JSONObject statusJson) {
        if (wpJson == null) return null;
        JSONObject cal = wpJson.optJSONObject("calendarAuto");
        if (cal != null && cal.optBoolean("enabled", false) && cal.optBoolean("active", false)) {
            String ver = "cal:" + cal.optLong("lastRenderedAt", 0L)
                    + ":" + cal.optString("lastDate", "")
                    + ":" + cal.optString("lastQuoteHash", "");
            return new WallpaperDescriptor("/api/wallpapers/file?name=daily-calendar.png", ver);
        }

        JSONObject rcp = wpJson.optJSONObject("receiptAuto");
        if (rcp != null && rcp.optBoolean("enabled", false) && rcp.optBoolean("active", false)) {
            String ver = "rcp:" + rcp.optLong("lastRenderedAt", 0L)
                    + ":" + rcp.optString("style", "")
                    + ":" + rcp.optLong("templateVersion", 0L);
            return new WallpaperDescriptor("/api/wallpapers/file?name=reading-receipt.png", ver);
        }

        JSONObject settings = wpJson.optJSONObject("settings");
        int mode = settings != null ? settings.optInt("mode", 0) : 0;

        if (mode == 2) {
            org.json.JSONArray items = wpJson.optJSONArray("items");
            String wantedName = wpJson.optString("activeName", "");
            if (wantedName.isEmpty() && settings != null) {
                wantedName = settings.optString("name", "");
            }
            JSONObject picked = null;
            if (items != null && items.length() > 0) {
                if (!wantedName.isEmpty()) {
                    for (int i = 0; i < items.length(); i++) {
                        JSONObject it = items.optJSONObject(i);
                        if (it != null && wantedName.equalsIgnoreCase(it.optString("name", ""))) {
                            picked = it;
                            break;
                        }
                    }
                }
                if (picked == null) {
                    for (int i = 0; i < items.length(); i++) {
                        JSONObject it = items.optJSONObject(i);
                        if (it != null && it.optBoolean("active", false)) {
                            picked = it;
                            break;
                        }
                    }
                }
                if (picked == null) {
                    picked = items.optJSONObject(0);
                }
            }
            String fileName = picked != null ? picked.optString("name", "").trim() : wantedName.trim();
            if (!fileName.isEmpty()) {
                long modTime = picked != null ? picked.optLong("modTime", 0L) : 0L;
                long size = picked != null ? picked.optLong("size", 0L) : 0L;
                String ver = "cus:" + fileName + ":" + modTime + ":" + size;
                return new WallpaperDescriptor("/api/wallpapers/file?name=" + urlEncode(fileName), ver);
            }
            return null;
        }

        if (mode == 1 && statusJson != null) {
            JSONObject rb = statusJson.optJSONObject("recentBook");
            if (rb != null && rb.optBoolean("hasCover", false)) {
                String coverFile = rb.optString("coverFile", "").trim();
                if (!coverFile.isEmpty()) {
                    return new WallpaperDescriptor(
                            "/api/shelf/cover?file=" + urlEncode(coverFile),
                            "cov:" + coverFile
                    );
                }
            }
        }
        return null;
    }

    public static WallpaperDescriptor fetchActiveWallpaperMeta(String ip, int port, String clientToken) {
        if (ip == null || ip.trim().isEmpty()) return null;
        int p = port > 0 ? port : 9527;
        JSONObject wpObj = getJsonObject(ip.trim(), p, "/api/wallpapers", clientToken, 2000, 2500);
        if (wpObj == null) return null;

        JSONObject cal = wpObj.optJSONObject("calendarAuto");
        JSONObject rcp = wpObj.optJSONObject("receiptAuto");
        JSONObject settings = wpObj.optJSONObject("settings");
        boolean autoActive = (cal != null && cal.optBoolean("enabled", false) && cal.optBoolean("active", false))
                || (rcp != null && rcp.optBoolean("enabled", false) && rcp.optBoolean("active", false));
        int mode = settings != null ? settings.optInt("mode", 0) : 0;

        JSONObject stObj = null;
        if (!autoActive && mode == 1) {
            stObj = getJsonObject(ip.trim(), p, "/api/status?passive=1", clientToken, 2000, 2500);
        }
        return parseActiveWallpaperDescriptor(wpObj, stObj);
    }

    public static final class StatusExtras {
        public final String firmware;
        public final int batteryLevel;
        public final boolean batteryCharging;
        public final boolean batteryFull;
        public final String batteryStatus;

        public StatusExtras(String firmware, int batteryLevel, boolean batteryCharging) {
            this(firmware, batteryLevel, batteryCharging, false, batteryCharging ? "Charging" : "");
        }

        public StatusExtras(String firmware, int batteryLevel, boolean batteryCharging,
                            boolean batteryFull, String batteryStatus) {
            this.firmware = firmware != null ? firmware : "";
            this.batteryLevel = batteryLevel;
            this.batteryCharging = batteryCharging;
            this.batteryFull = batteryFull;
            this.batteryStatus = batteryStatus != null ? batteryStatus : "";
        }
    }

    public static StatusExtras fetchStatusExtras(String ip, int port, String clientToken) {
        return fetchStatusExtrasWithTimeout(ip, port, clientToken, 2000, 2500);
    }

    public static StatusExtras fetchBatteryStatus(String ip, int port, String clientToken) {
        return fetchStatusExtrasWithTimeout(ip, port, clientToken, 3000, 4500);
    }

    private static StatusExtras fetchStatusExtrasWithTimeout(
            String ip, int port, String clientToken, int connectTimeoutMs, int readTimeoutMs) {
        if (ip == null || ip.trim().isEmpty()) return null;
        int p = port > 0 ? port : 9527;
        JSONObject stObj = getJsonObject(ip.trim(), p, "/api/status?passive=1", clientToken,
                connectTimeoutMs, readTimeoutMs);
        if (stObj == null) return null;
        String fw = stObj.optString("firmware", "").trim();
        int lvl = stObj.optInt("batteryLevel", -1);
        if (lvl < 0 || lvl > 100) lvl = -1;
        String statusRaw = stObj.optString("batteryStatus", "").trim();
        boolean charging = "charging".equalsIgnoreCase(statusRaw);
        boolean full = "full".equalsIgnoreCase(statusRaw);
        return new StatusExtras(fw, lvl, charging, full, statusRaw);
    }

    public static String fetchFirmwareFromStatus(String ip, int port, String clientToken) {
        StatusExtras extras = fetchStatusExtras(ip, port, clientToken);
        return extras != null ? extras.firmware : "";
    }

    public static byte[] downloadImageBytes(String ip, int port, String path, String clientToken) {
        if (ip == null || ip.trim().isEmpty() || path == null || path.trim().isEmpty()) return null;
        int p = port > 0 ? port : 9527;
        String normPath = path.startsWith("/") ? path : ("/" + path);
        HttpURLConnection conn = null;
        try {
            conn = openConn("http://" + ip.trim() + ":" + p + normPath, "GET", 2500, 5000, clientToken);
            int code = conn.getResponseCode();
            if (code < 200 || code >= 300) return null;
            return readStreamLimited(conn.getInputStream(), 4 * 1024 * 1024);
        } catch (Exception ignored) {
            return null;
        } finally {
            if (conn != null) conn.disconnect();
        }
    }

    private static JSONObject getJsonObject(
            String ip,
            int port,
            String path,
            String clientToken,
            int connectMs,
            int readMs
    ) {
        HttpURLConnection conn = null;
        try {
            conn = openConn("http://" + ip + ":" + port + path, "GET", connectMs, readMs, clientToken);
            int code = conn.getResponseCode();
            if (code < 200 || code >= 300) return null;
            String body = readStream(conn.getInputStream());
            return new JSONObject(body);
        } catch (Exception ignored) {
            return null;
        } finally {
            if (conn != null) conn.disconnect();
        }
    }

    private static String urlEncode(String s) {
        try {
            return URLEncoder.encode(s, "UTF-8").replace("+", "%20");
        } catch (Exception e) {
            return s;
        }
    }

    private static byte[] readStreamLimited(InputStream in, int maxBytes) throws IOException {
        if (in == null) return null;
        ByteArrayOutputStream bos = new ByteArrayOutputStream();
        byte[] buf = new byte[8192];
        int total = 0;
        int n;
        while ((n = in.read(buf)) != -1) {
            total += n;
            if (total > maxBytes) return null;
            bos.write(buf, 0, n);
        }
        return bos.toByteArray();
    }

    public static ActionResult updateDeviceAlias(String ip, int port, String clientToken, String alias) {
        try {
            JSONObject body = new JSONObject();
            body.put("deviceAlias", alias != null ? alias.trim() : "");
            return postJsonAction(ip, port, "/api/sync/config", clientToken, body, 4000);
        } catch (Exception e) {
            return new ActionResult(false, "", e.getMessage(), false);
        }
    }

    public static ActionResult lockDevice(String ip, int port, String clientToken) {
        return postJsonAction(ip, port, "/api/device/lock", clientToken, new JSONObject(), 4000);
    }

    public static int getFrontlight(String ip, int port, String clientToken) {
        if (ip == null || ip.trim().isEmpty()) {
            return -1;
        }
        HttpURLConnection conn = null;
        try {
            conn = openConn("http://" + ip + ":" + port + "/api/device/light", "GET", 1500, 2500, clientToken);
            if (conn.getResponseCode() == 200) {
                JSONObject obj = new JSONObject(readStream(conn.getInputStream()));
                JSONObject light = obj.optJSONObject("light");
                if (light != null && light.has("frontlight")) {
                    int val = light.optInt("frontlight", -1);
                    if (val >= 0) return Math.max(0, Math.min(24, val));
                }
            }
        } catch (Exception ignored) {
        } finally {
            if (conn != null) conn.disconnect();
        }
        return -1;
    }

    public static ActionResult setFrontlight(String ip, int port, String clientToken, int level) {
        if (ip == null || ip.trim().isEmpty()) {
            return new ActionResult(false, "", "设备地址为空", false);
        }
        int target = Math.max(0, Math.min(24, level));
        try {
            JSONObject body = new JSONObject().put("frontlight", target);
            ActionResult res = postJsonAction(ip, port, "/api/device/light", clientToken, body, 3500);
            if (res.ok) {
                return new ActionResult(true, "亮度 " + target, "", false);
            }
            return res;
        } catch (Exception e) {
            return new ActionResult(false, "", e.getMessage(), false);
        }
    }

    public static ActionResult stepFrontlight(String ip, int port, String clientToken, int delta) {
        if (ip == null || ip.trim().isEmpty()) {
            return new ActionResult(false, "", "设备地址为空", false);
        }
        int current = getFrontlight(ip, port, clientToken);
        return setFrontlight(ip, port, clientToken, (current < 0 ? 0 : current) + delta);
    }

    public static ActionResult refreshDevice(String ip, int port, String clientToken) {
        return postJsonAction(ip, port, "/api/device/refresh", clientToken, new JSONObject(), 4000);
    }

    public static TurnPageResult turnPage(
            String ip,
            int port,
            String clientToken,
            String direction,
            double xRatio,
            double yRatio,
            boolean invertX,
            boolean swapXY
    ) {
        if (ip == null || ip.trim().isEmpty()) {
            return new TurnPageResult(false, false, false, 0L, "", "缺少 Kindle 设备 IP");
        }
        int p = port > 0 ? port : 9527;
        long startedMs = android.os.SystemClock.elapsedRealtime();
        HttpURLConnection conn = null;
        try {
            JSONObject payload = new JSONObject();
            payload.put("direction", direction);
            payload.put("xRatio", xRatio);
            payload.put("yRatio", yRatio);
            if (invertX) payload.put("invertX", true);
            if (swapXY) payload.put("swapXY", true);

            conn = openConn("http://" + ip.trim() + ":" + p + "/api/device/turn-page", "POST", 1500, 2200, clientToken);
            conn.setRequestProperty("Connection", "keep-alive");
            conn.setDoOutput(true);
            conn.setRequestProperty("Content-Type", "application/json; charset=utf-8");
            byte[] data = payload.toString().getBytes(StandardCharsets.UTF_8);
            try (OutputStream os = conn.getOutputStream()) {
                os.write(data);
            }
            int code = conn.getResponseCode();
            long elapsed = Math.max(1L, android.os.SystemClock.elapsedRealtime() - startedMs);
            String body = readStream(code >= 400 ? conn.getErrorStream() : conn.getInputStream());
            JSONObject obj = safeJson(body);
            if (code == 401) {
                return new TurnPageResult(false, false, true, elapsed, "", obj.optString("error", "需要验证 Kindle 验证码"));
            }
            if (code == 404) {
                return new TurnPageResult(false, false, false, elapsed, "", "当前版本暂不支持远程翻页，请更新 LegadoBox Kindle 版");
            }
            if (code == 409 && obj.optBoolean("sleeping", false)) {
                return new TurnPageResult(false, true, false, elapsed, "", obj.optString("error", "Kindle 当前处于休眠状态"));
            }
            if (code >= 200 && code < 300 && obj.optBoolean("ok", true)) {
                return new TurnPageResult(true, false, false, elapsed, obj.optString("message", "已翻页"), "");
            }
            String err = obj.optString("error", "");
            if (err.isEmpty()) err = "翻页失败 (" + code + ")";
            return new TurnPageResult(false, false, false, elapsed, "", err);
        } catch (Exception e) {
            long elapsed = Math.max(1L, android.os.SystemClock.elapsedRealtime() - startedMs);
            return new TurnPageResult(false, false, false, elapsed, "", "无法连接 Kindle：" + e.getMessage());
        } finally {
            if (conn != null) conn.disconnect();
        }
    }

    public static ActionResult stopLegado(String ip, int port, String clientToken) {
        return postJsonAction(ip, port, "/api/legado/stop", clientToken, new JSONObject(), 8000);
    }

    public static ActionResult shutdownService(String ip, int port, String clientToken) {
        try {
            JSONObject body = new JSONObject();
            body.put("airplaneMode", false);
            return postJsonAction(ip, port, "/api/shutdown", clientToken, body, 4000);
        } catch (Exception e) {
            return new ActionResult(false, "", e.getMessage(), false);
        }
    }

    private static ActionResult postJsonAction(
            String ip,
            int port,
            String path,
            String clientToken,
            JSONObject payload,
            int readTimeoutMs
    ) {
        int p = port > 0 ? port : 9527;
        HttpURLConnection conn = null;
        try {
            conn = openConn("http://" + ip + ":" + p + path, "POST", 2500, readTimeoutMs, clientToken);
            conn.setDoOutput(true);
            conn.setRequestProperty("Content-Type", "application/json; charset=utf-8");
            byte[] data = (payload != null ? payload.toString() : "{}").getBytes(StandardCharsets.UTF_8);
            try (OutputStream os = conn.getOutputStream()) {
                os.write(data);
            }
            int code = conn.getResponseCode();
            String body = readStream(code >= 400 ? conn.getErrorStream() : conn.getInputStream());
            JSONObject obj = safeJson(body);
            if (code == 401) {
                return new ActionResult(false, "", obj.optString("error", "需要验证 Kindle 验证码"), true);
            }
            if (code >= 200 && code < 300 && obj.optBoolean("ok", true)) {
                return new ActionResult(true, obj.optString("message", ""), "", false, obj.optString("deviceName", ""));
            }
            if (code == 404 && "/api/legado/remote-update".equals(path)) {
                return new ActionResult(false, "", "当前 Kindle 的 LegadoBox 版本暂不支持在线更新开源阅读，请先升级 Box", false);
            }
            String err = obj.optString("error", "");
            if (err.isEmpty()) err = "操作失败 (" + code + ")";
            return new ActionResult(false, "", err, false);
        } catch (Exception e) {
            return new ActionResult(false, "", "无法连接：" + e.getMessage(), false);
        } finally {
            if (conn != null) conn.disconnect();
        }
    }

    public interface ProgressListener {
        void onProgress(long sentBytes, long totalBytes);
    }

    public static DiscoveredDevice probeUserAddress(String ip, int port) throws IOException {
        try {
            return probeInfo(ip, port, USER_CONNECT_MS, USER_READ_MS);
        } catch (SocketTimeoutException e) {
            if (!isConnectTimeout(e)) {
                DiscoveredDevice lite = probeLiteInfo(ip, port, USER_CONNECT_MS, 3000);
                if (lite != null) return lite;
            }
            throw e;
        }
    }

    public static DiscoveredDevice probeLiteInfo(String ip, int port, int connectMs, int readMs) {
        if (ip == null || ip.trim().isEmpty()) return null;
        int p = port > 0 ? port : 9527;
        HttpURLConnection conn = null;
        try {
            conn = openConn("http://" + ip.trim() + ":" + p + "/api/auth/status", "GET", connectMs, readMs, null);
            conn.setInstanceFollowRedirects(false);
            if (conn.getResponseCode() != 200) return null;
            JSONObject obj = new JSONObject(readStream(conn.getInputStream()));
            if (!obj.optBoolean("ok", true)) return null;
            String devId = obj.isNull("deviceId") ? "" : obj.optString("deviceId", "").trim();
            if (devId.isEmpty()) return null;
            DiscoveredDevice d = new DiscoveredDevice();
            d.deviceId = devId;
            d.deviceAlias = obj.optString("deviceAlias", "");
            d.deviceName = obj.optString("deviceName", "Kindle");
            d.model = obj.optString("model", "");
            d.modelCode = obj.optString("modelCode", "");
            d.mdnsHost = obj.optString("mdnsHost", "");
            d.ip = ip.trim();
            d.port = p;
            d.requirePin = obj.optBoolean("requirePin", true);
            d.batteryLevel = -1;
            d.healthFallback = true;
            return d;
        } catch (Exception ignored) {
            return null;
        } finally {
            if (conn != null) conn.disconnect();
        }
    }

    public static DiscoveredDevice probeInfo(String ip, int port, int timeoutMs) throws IOException {
        return probeInfo(ip, port, timeoutMs, timeoutMs);
    }

    static DiscoveredDevice probeInfo(String ip, int port, int connectMs, int readMs) throws IOException {
        if (ip == null || ip.trim().isEmpty()) {
            throw new IOException("缺少 IP");
        }
        int p = port > 0 ? port : 9527;
        HttpURLConnection conn = openConn("http://" + ip.trim() + ":" + p + "/api/sync/info", "GET", connectMs, readMs, null);
        try {
            conn.setInstanceFollowRedirects(false);
            int code = conn.getResponseCode();
            if (code != 200) throw new InfoFailure(httpReason(code));
            JSONObject obj = new JSONObject(readStream(conn.getInputStream()));
            String devId = obj.isNull("deviceId") ? "" : obj.optString("deviceId", "").trim();
            if (devId.isEmpty()) {
                throw new InfoFailure("缺少设备标识，请核对地址或升级 Kindle 版");
            }
            DiscoveredDevice dev = parsePeerJson(obj, ip.trim(), p);
            dev.deviceId = devId;
            dev.port = p; // Keep the endpoint that actually answered, including custom ports.
            return dev;
        } catch (IOException e) {
            throw e;
        } catch (Exception e) {
            throw new InfoFailure("响应格式异常，请检查设备地址");
        } finally {
            conn.disconnect();
        }
    }

    public static boolean isDeviceReachable(String ip, int port, String expectedDeviceId, int timeoutMs) {
        String expected = expectedDeviceId == null ? "" : expectedDeviceId.trim();
        HealthInfo health = probeHealth(ip, port, timeoutMs);
        if (health != null) {
            if (expected.isEmpty()) return true;
            // A different device may now hold the old IP. Never override a known mismatch.
            if (!health.deviceId.isEmpty()) return expected.equals(health.deviceId);
        }
        // Older servers have no ID on /health. Use the existing discovery fallback.
        try {
            DiscoveredDevice dev = probeInfo(ip, port, timeoutMs);
            return dev != null && (expected.isEmpty() || expected.equals(dev.deviceId));
        } catch (IOException e) {
            return false;
        }
    }

    public static final class HealthInfo {
        public final String deviceId;
        public final String bootId;
        public final String version;
        public final String mode;

        public HealthInfo(String deviceId, String bootId, String version, String mode) {
            this.deviceId = deviceId != null ? deviceId.trim() : "";
            this.bootId = bootId != null ? bootId : "";
            this.version = version != null ? version : "";
            this.mode = mode != null ? mode : "";
        }
    }

    public static HealthInfo probeHealth(String ip, int port, int timeoutMs) {
        if (ip == null || ip.trim().isEmpty()) return null;
        int p = port > 0 ? port : 9527;
        HttpURLConnection conn = null;
        try {
            conn = openConn("http://" + ip.trim() + ":" + p + "/api/health", "GET", timeoutMs, timeoutMs, null);
            conn.setInstanceFollowRedirects(false);
            int code = conn.getResponseCode();
            if (code != 200) return null;
            String body = readStream(conn.getInputStream());
            JSONObject obj = new JSONObject(body);
            if (!obj.optBoolean("ok", false)) return null;
            return new HealthInfo(
                    obj.optString("deviceId", ""),
                    obj.optString("bootId", ""),
                    obj.optString("version", ""),
                    obj.optString("mode", "")
            );
        } catch (Exception e) {
            return null;
        } finally {
            if (conn != null) conn.disconnect();
        }
    }

    public static DiscoveredDevice buildFallbackDiscoveredFromBound(
            cn.legadobox.companion.model.DeviceModels.BoundDevice b,
            String ip,
            int port,
            HealthInfo health
    ) {
        if (health == null || health.deviceId.isEmpty() || b == null || b.deviceId == null
                || !health.deviceId.equals(b.deviceId.trim())) {
            return null;
        }
        DiscoveredDevice d = new DiscoveredDevice();
        d.deviceId = b.deviceId;
        d.deviceAlias = b.deviceAlias;
        d.deviceName = b.deviceName;
        d.model = b.model;
        d.modelCode = b.modelCode;
        d.modelFamily = b.modelFamily;
        d.firmware = b.firmware;
        d.serialTail = b.serialTail;
        d.mdnsHost = b.mdnsHost;
        d.ip = (ip != null && !ip.trim().isEmpty()) ? ip.trim() : b.lastIp;
        d.port = port > 0 ? port : (b.port > 0 ? b.port : 9527);
        d.version = !health.version.trim().isEmpty() ? health.version.trim() : b.boxVersion;
        d.legadoVersion = b.legadoVersion;
        d.requirePin = b.requirePin;
        d.shelfCount = b.shelfCount;
        d.todaySec = b.todaySec;
        d.recentBookName = b.recentBookName;
        d.batteryLevel = -1;
        d.healthFallback = true;
        return d;
    }

    public static DiscoveredDevice parsePeerJson(JSONObject obj, String fallbackIp, int fallbackPort) {
        DiscoveredDevice d = new DiscoveredDevice();
        d.deviceId = obj.optString("deviceId", "");
        d.deviceAlias = obj.optString("deviceAlias", "");
        d.deviceName = obj.optString("deviceName", "Kindle");
        d.model = obj.optString("model", "");
        d.modelCode = obj.optString("modelCode", "");
        d.modelFamily = obj.optString("modelFamily", "");
        d.firmware = obj.optString("firmware", "");
        d.serialTail = obj.optString("serialTail", "");
        d.mdnsHost = obj.optString("mdnsHost", "");
        String ip = fallbackIp != null && !fallbackIp.isEmpty() ? fallbackIp : obj.optString("ip", "");
        d.ip = ip;
        int port = obj.optInt("port", fallbackPort > 0 ? fallbackPort : 9527);
        d.port = port > 0 ? port : 9527;
        d.version = obj.optString("version", "");
        d.legadoVersion = obj.optString("legadoVersion", "");
        d.legadoRunning = obj.optBoolean("legadoRunning", false);
        d.requirePin = obj.optBoolean("requirePin", false);
        d.shelfCount = obj.optInt("shelfCount", 0);
        d.todaySec = obj.optLong("todaySec", 0L);
        d.totalSec = obj.optLong("totalSec", 0L);
        d.recentBookName = obj.optString("recentBookName", "");
        if (obj.has("batteryLevel") && !obj.isNull("batteryLevel")) {
            int lvl = obj.optInt("batteryLevel", -1);
            if (lvl >= 0 && lvl <= 100) {
                d.batteryLevel = lvl;
                d.batteryFromDiscovery = true;
            }
        }
        d.batteryCharging = obj.optBoolean("batteryCharging", false);
        return d;
    }

    public enum TurnSetting { READ, ENABLE, DISABLE, TAP, KEY }

    public static JSONObject turnSettings(String ip, int port, String token, String id, TurnSetting action)
            throws IOException {
        AuthCheckResult auth = checkAuth(ip, port, token);
        if (!auth.reachable) throw new IOException("请连接 Kindle 所在 Wi-Fi");
        if (id == null || id.isEmpty() || !id.equals(auth.deviceId))
            throw new IOException("设备已变化，请重新选择 Kindle");
        if (auth.requirePin && !auth.authenticated) throw new IOException("请先在主页验证设备");
        boolean read = action == TurnSetting.READ;
        HttpURLConnection conn = openConn("http://" + ip + ":" + port + "/api/device/ble-turn",
                read ? "GET" : "POST", 1500, 2200, token);
        try {
            conn.setInstanceFollowRedirects(false);
            boolean mode = action == TurnSetting.TAP || action == TurnSetting.KEY;
            String field = mode ? "tapOnly" : "enabled";
            boolean value = action == TurnSetting.ENABLE || action == TurnSetting.TAP;
            if (!read) {
                conn.setDoOutput(true);
                conn.setRequestProperty("Content-Type", "application/json");
                try (OutputStream out = conn.getOutputStream()) {
                    out.write(new JSONObject().put(field, value).toString().getBytes(StandardCharsets.UTF_8));
                }
            }
            int code = conn.getResponseCode();
            if (code == 404) throw new IOException("请升级 LegadoBox Kindle 版");
            if (code != 200) throw new IOException("设置失败 (" + code + ")");
            JSONObject state = new JSONObject(readStream(conn.getInputStream()));
            if (!state.getBoolean("supported")) throw new IOException("此功能仅支持 KT6");
            state.getBoolean("enabled");
            state.getBoolean("tapOnly");
            if (!read && state.getBoolean(field) != value) throw new IOException("设置未生效");
            return state;
        } catch (org.json.JSONException e) {
            throw new IOException("请升级 LegadoBox Kindle 版", e);
        } finally {
            conn.disconnect();
        }
    }

    public static AuthCheckResult checkAuth(String ip, int port, String clientToken) {
        return checkAuth(ip, port, clientToken, "", "");
    }

    public static AuthCheckResult checkAuth(DiscoveredDevice target, String token, String clientName, String clientKey) {
        if (target.deviceId == null || target.deviceId.isEmpty()) return authFailure("缺少设备标识，请重新搜索", true);
        return requestAuth(target.ip, target.port, token, clientName, clientKey, target.deviceId, false, false);
    }

    public static AuthCheckResult checkUserConnection(DiscoveredDevice target, String token, String clientName, String clientKey, boolean allowHealthCheck) {
        if (target.deviceId == null || target.deviceId.isEmpty()) return authFailure("缺少设备标识，请重新搜索", true);
        return requestAuth(target.ip, target.port, token, clientName, clientKey, target.deviceId, true, allowHealthCheck);
    }

    private static AuthCheckResult authFailure(String reason, boolean discardAddress) {
        return new AuthCheckResult(false, true, false, false, "", "", "设备验证失败 · " + reason, discardAddress);
    }

    public static AuthCheckResult checkAuth(String ip, int port, String clientToken, String clientName, String clientKey) {
        return requestAuth(ip, port, clientToken, clientName, clientKey, null, false, false);
    }

    private static AuthCheckResult requestAuth(String ip, int port, String clientToken, String clientName,
                                               String clientKey, String expected, boolean interactive, boolean allowHealthCheck) {
        int p = port > 0 ? port : 9527;
        HttpURLConnection conn = null;
        try {
            conn = openConn("http://" + ip + ":" + p + "/api/auth/status", "GET",
                    interactive ? USER_CONNECT_MS : 1500, interactive ? USER_READ_MS : 2000, clientToken);
            conn.setInstanceFollowRedirects(false);
            if (clientName != null && !clientName.trim().isEmpty()) {
                String encoded = URLEncoder.encode(clientName.trim(), "UTF-8").replace("+", "%20");
                conn.setRequestProperty("X-LegadoBox-Client-Name", encoded);
            }
            if (clientKey != null && !clientKey.trim().isEmpty()) {
                conn.setRequestProperty("X-LegadoBox-Client-Key", clientKey.trim());
            }
            int code = conn.getResponseCode();
            if (code != 200) return authFailure(httpReason(code), false);
            JSONObject obj = new JSONObject(readStream(conn.getInputStream()));
            if (!obj.optBoolean("ok", true)) return authFailure("服务拒绝验证", false);
            String id = obj.isNull("deviceId") ? "" : obj.optString("deviceId", "").trim();
            if (expected != null) {
                if (id.isEmpty()) return authFailure("缺少设备标识，请升级 Kindle 版", false);
                if (!id.equals(expected)) return authFailure("地址已变更，请下拉刷新", true);
            }
            return new AuthCheckResult(
                    true,
                    obj.optBoolean("requirePin", true),
                    obj.optBoolean("authenticated", false),
                    obj.optBoolean("trusted", false),
                    id,
                    obj.optString("deviceName", "")
            );
        } catch (Exception e) {
            // A health reply can confirm presence, never authentication. No fallback for
            // a different ID, a PIN challenge, an HTTP error or a malformed response.
            if (allowHealthCheck && e instanceof IOException && !Thread.currentThread().isInterrupted()) {
                HealthInfo h = probeHealth(ip, p, 1000);
                if (h == null) return authFailure(networkReason(e), true);
                if (h.deviceId.isEmpty()) return authFailure("无法核对设备，请检查 Kindle 版是否需要升级", false);
                if (!h.deviceId.equals(expected)) return authFailure("地址已变更，请下拉刷新", true);
                return authFailure("设备在线，" + networkReason(e) + "，请重试", false);
            }
            return authFailure(networkReason(e), false);
        } finally {
            if (conn != null) conn.disconnect();
        }
    }

    public static BindResult pairWithCode(String ip, int port, String pairCode, String clientName) {
        return pairWithCode(ip, port, pairCode, clientName, "");
    }

    public static BindResult pairWithCode(String ip, int port, String pairCode, String clientName, String clientKey) {
        try {
            JSONObject req = new JSONObject();
            req.put("code", pairCode != null ? pairCode.trim() : "");
            req.put("clientName", clientName != null && !clientName.isEmpty() ? clientName : "Android");
            if (clientKey != null && !clientKey.trim().isEmpty()) {
                req.put("clientKey", clientKey.trim());
            }
            return postBind("http://" + ip + ":" + (port > 0 ? port : 9527) + "/api/auth/pair", req);
        } catch (Exception e) {
            return new BindResult(false, e.getMessage(), "", "", "", "", "");
        }
    }

    public static BindResult verifyPin(String ip, int port, String pin, String clientName) {
        return verifyPin(ip, port, pin, clientName, "");
    }

    public static BindResult verifyPin(String ip, int port, String pin, String clientName, String clientKey) {
        try {
            JSONObject req = new JSONObject();
            req.put("pin", pin != null ? pin.trim() : "");
            req.put("trustDevice", true);
            req.put("clientName", clientName != null && !clientName.isEmpty() ? clientName : "Android");
            if (clientKey != null && !clientKey.trim().isEmpty()) {
                req.put("clientKey", clientKey.trim());
            }
            return postBind("http://" + ip + ":" + (port > 0 ? port : 9527) + "/api/auth/verify", req);
        } catch (Exception e) {
            return new BindResult(false, e.getMessage(), "", "", "", "", "");
        }
    }

    private static BindResult postBind(String urlStr, JSONObject payload) throws IOException {
        HttpURLConnection conn = openConn(urlStr, "POST", 2500, 5000, null);
        try {
            conn.setDoOutput(true);
            conn.setRequestProperty("Content-Type", "application/json; charset=utf-8");
            byte[] data = payload.toString().getBytes(StandardCharsets.UTF_8);
            try (OutputStream os = conn.getOutputStream()) {
                os.write(data);
            }
            int code = conn.getResponseCode();
            String body = readStream(code >= 400 ? conn.getErrorStream() : conn.getInputStream());
            JSONObject obj = safeJson(body);
            if (code >= 200 && code < 300 && obj.optBoolean("ok", false)) {
                return new BindResult(
                        true,
                        "",
                        obj.optString("clientId", ""),
                        obj.optString("clientToken", ""),
                        obj.optString("deviceId", ""),
                        obj.optString("deviceName", ""),
                        obj.optString("mdnsHost", "")
                );
            }
            String err = obj.optString("error", "");
            if (err.isEmpty()) err = "验证失败 (" + code + ")";
            return new BindResult(false, err, "", "", "", "", "");
        } finally {
            conn.disconnect();
        }
    }

    public static SelfUpdateCheckResult parseSelfUpdateCheck(JSONObject obj) {
        if (obj == null) {
            return new SelfUpdateCheckResult(false, false, false, "", "", "", "", "", "无效响应");
        }
        boolean ok = obj.optBoolean("ok", false);
        if (!ok) {
            return new SelfUpdateCheckResult(
                    false,
                    false,
                    obj.optBoolean("authRequired", false),
                    obj.optString("currentVersion", ""),
                    obj.optString("latestVersion", ""),
                    "",
                    "",
                    "",
                    obj.optString("error", "检查更新失败")
            );
        }
        return new SelfUpdateCheckResult(
                true,
                obj.optBoolean("hasUpdate", false),
                false,
                obj.optString("currentVersion", ""),
                obj.optString("latestVersion", ""),
                obj.optString("releaseNotes", ""),
                obj.optString("downloadUrl", ""),
                obj.optString("expectedSha256", ""),
                obj.optString("message", ""),
                ""
        );
    }

    public static SelfUpdateCheckResult checkBoxSelfUpdate(String ip, int port, String clientToken) {
        if (ip == null || ip.trim().isEmpty()) {
            return new SelfUpdateCheckResult(false, false, false, "", "", "", "", "", "缺少设备 IP");
        }
        int p = port > 0 ? port : 9527;
        HttpURLConnection conn = null;
        try {
            conn = openConn("http://" + ip.trim() + ":" + p + "/api/self-update/check", "GET", 3000, 15000, clientToken);
            int code = conn.getResponseCode();
            String body = readStream(code >= 400 ? conn.getErrorStream() : conn.getInputStream());
            JSONObject obj = safeJson(body);
            if (code == 401) {
                return new SelfUpdateCheckResult(false, false, true, "", "", "", "", "", obj.optString("error", "需要验证 Kindle 验证码"));
            }
            if (code >= 200 && code < 300) {
                return parseSelfUpdateCheck(obj);
            }
            String err = obj.optString("error", "");
            if (err.isEmpty()) err = "检查失败 (" + code + ")";
            return new SelfUpdateCheckResult(false, false, false, "", "", "", "", "", err);
        } catch (Exception e) {
            return new SelfUpdateCheckResult(false, false, false, "", "", "", "", "", "无法连接：" + e.getMessage());
        } finally {
            if (conn != null) conn.disconnect();
        }
    }

    public static ActionResult triggerBoxRemoteUpdate(
            String ip,
            int port,
            String clientToken,
            String url,
            String sha256
    ) {
        try {
            JSONObject body = new JSONObject();
            if (url != null && !url.trim().isEmpty()) body.put("url", url.trim());
            if (sha256 != null && !sha256.trim().isEmpty()) body.put("sha256", sha256.trim());
            return postJsonAction(ip, port, "/api/self-update/remote", clientToken, body, 120000);
        } catch (Exception e) {
            return new ActionResult(false, "", e.getMessage(), false);
        }
    }

    public static SelfUpdateCheckResult checkLegadoRemoteUpdate(
            String ip,
            int port,
            String clientToken,
            boolean force
    ) {
        if (ip == null || ip.trim().isEmpty()) {
            return new SelfUpdateCheckResult(false, false, false, "", "", "", "", "", "缺少设备 IP");
        }
        int p = port > 0 ? port : 9527;
        HttpURLConnection conn = null;
        try {
            String path = force ? "/api/legado/remote-check?force=1" : "/api/legado/remote-check";
            conn = openConn("http://" + ip.trim() + ":" + p + path, "GET", 3000, 15000, clientToken);
            int code = conn.getResponseCode();
            String body = readStream(code >= 400 ? conn.getErrorStream() : conn.getInputStream());
            JSONObject obj = safeJson(body);
            if (code == 401) {
                return new SelfUpdateCheckResult(false, false, true, "", "", "", "", "", obj.optString("error", "需要验证 Kindle 验证码"));
            }
            if (code == 404) {
                return new SelfUpdateCheckResult(false, false, false, "", "", "", "", "", "当前 Kindle 的 LegadoBox 版本暂不支持在线更新开源阅读，请先升级 Box 或使用本地包");
            }
            if (code >= 200 && code < 300) {
                return parseSelfUpdateCheck(obj);
            }
            String err = obj.optString("error", "");
            if (err.isEmpty()) err = "检查失败 (" + code + ")";
            return new SelfUpdateCheckResult(false, false, false, "", "", "", "", "", err);
        } catch (Exception e) {
            return new SelfUpdateCheckResult(false, false, false, "", "", "", "", "", "无法连接：" + e.getMessage());
        } finally {
            if (conn != null) conn.disconnect();
        }
    }

    public static ActionResult triggerLegadoRemoteUpdate(
            String ip,
            int port,
            String clientToken,
            String url,
            String sha256
    ) {
        try {
            JSONObject body = new JSONObject();
            if (url != null && !url.trim().isEmpty()) body.put("url", url.trim());
            if (sha256 != null && !sha256.trim().isEmpty()) body.put("sha256", sha256.trim());
            return postJsonAction(ip, port, "/api/legado/remote-update", clientToken, body, 300000);
        } catch (Exception e) {
            return new ActionResult(false, "", e.getMessage(), false);
        }
    }

    public static UploadResult uploadBoxSelfUpdate(
            String ip,
            int port,
            String clientToken,
            String fileName,
            InputStream inputStream,
            long totalBytes,
            ProgressListener progressListener
    ) {
        return uploadMultipartFile(
                ip,
                port,
                clientToken,
                "/api/self-update",
                "LegadoBox 更新成功，正在重启…",
                fileName,
                inputStream,
                totalBytes,
                progressListener
        );
    }

    public static UploadResult uploadFile(
            String ip,
            int port,
            String clientToken,
            ShareAction action,
            String fileName,
            InputStream inputStream,
            long totalBytes,
            ProgressListener progressListener
    ) {
        String endpoint;
        switch (action) {
            case SOURCES:
                endpoint = "/api/sources?mode=merge";
                break;
            case UPDATE:
                endpoint = "/api/update";
                break;
            case BOOKS:
            default:
                endpoint = "/api/books?target=legado";
                break;
        }
        String safeName = (fileName != null && !fileName.trim().isEmpty()) ? fileName.trim() : "upload.bin";
        String defaultMsg = action == ShareAction.UPDATE
                ? "开源阅读更新完成"
                : ("已传至开源阅读书箱：" + safeName);
        return uploadMultipartFile(ip, port, clientToken, endpoint, defaultMsg, safeName, inputStream, totalBytes, progressListener);
    }

    private static UploadResult uploadMultipartFile(
            String ip,
            int port,
            String clientToken,
            String endpoint,
            String defaultOkMsg,
            String fileName,
            InputStream inputStream,
            long totalBytes,
            ProgressListener progressListener
    ) {
        int p = port > 0 ? port : 9527;
        String safeName = (fileName != null && !fileName.trim().isEmpty()) ? fileName.trim() : "upload.bin";
        String boundary = "----LegadoBoxBoundary" + System.currentTimeMillis();
        HttpURLConnection conn = null;
        try {
            String sep = endpoint.contains("?") ? "&" : "?";
            String urlStr = "http://" + ip + ":" + p + endpoint + sep + "filename=" + URLEncoder.encode(safeName, "UTF-8");
            conn = openConn(urlStr, "POST", 4000, 180000, clientToken);
            conn.setDoOutput(true);
            conn.setRequestProperty("Content-Type", "multipart/form-data; boundary=" + boundary);
            conn.setRequestProperty("X-Filename", URLEncoder.encode(safeName, "UTF-8"));
            if (totalBytes > 0) {
                conn.setRequestProperty("X-File-Size", String.valueOf(totalBytes));
            }
            conn.setChunkedStreamingMode(64 * 1024);

            String header = "--" + boundary + "\r\n"
                    + "Content-Disposition: form-data; name=\"file\"; filename=\"" + safeName.replace("\"", "_") + "\"\r\n"
                    + "Content-Type: application/octet-stream\r\n\r\n";
            String footer = "\r\n--" + boundary + "--\r\n";

            try (BufferedOutputStream out = new BufferedOutputStream(conn.getOutputStream(), 64 * 1024)) {
                out.write(header.getBytes(StandardCharsets.UTF_8));
                byte[] buf = new byte[32 * 1024];
                long sent = 0L;
                int n;
                while ((n = inputStream.read(buf)) != -1) {
                    out.write(buf, 0, n);
                    sent += n;
                    if (progressListener != null) {
                        progressListener.onProgress(sent, totalBytes);
                    }
                }
                out.write(footer.getBytes(StandardCharsets.UTF_8));
                out.flush();
            }

            int code = conn.getResponseCode();
            String body = readStream(code >= 400 ? conn.getErrorStream() : conn.getInputStream());
            JSONObject obj = safeJson(body);
            if (code == 401) {
                return new UploadResult(false, "", obj.optString("error", "需要验证 Kindle 验证码"), true);
            }
            if (code >= 200 && code < 300 && obj.optBoolean("ok", true)) {
                String newVer = obj.optString("newVersion", "");
                String msg = obj.optString("message", "");
                if (msg.isEmpty()) {
                    if (endpoint.contains("/api/sources")) {
                        msg = "已导入书源（共 " + obj.optInt("total", 0) + " 条）";
                    } else if (endpoint.contains("/api/update") && !newVer.isEmpty()) {
                        msg = "开源阅读已更新至 " + newVer;
                    } else {
                        msg = defaultOkMsg;
                    }
                }
                return new UploadResult(true, msg, "", false, newVer);
            }
            String err = obj.optString("error", "");
            if (err.isEmpty()) err = "上传失败 (HTTP " + code + ")";
            return new UploadResult(false, "", err, false);
        } catch (Exception e) {
            return new UploadResult(false, "", "网络错误：" + e.getMessage(), false);
        } finally {
            if (conn != null) conn.disconnect();
        }
    }

    static byte[] parseIPv4Bytes(String host) {
        if (host == null) return null;
        String[] parts = host.trim().split("\\.", -1);
        if (parts.length != 4) return null;
        byte[] ip = new byte[4];
        for (int i = 0; i < 4; i++) {
            if (!parts[i].matches("0|[1-9][0-9]{0,2}")) return null;
            int n = Integer.parseInt(parts[i]);
            if (n > 255) return null;
            ip[i] = (byte) n;
        }
        return ip;
    }

    private static boolean isPrivateIPv4Bytes(byte[] raw) {
        if (raw == null || raw.length != 4) return false;
        int b0 = raw[0] & 0xFF;
        int b1 = raw[1] & 0xFF;
        return b0 == 10 || (b0 == 172 && b1 >= 16 && b1 <= 31) || (b0 == 192 && b1 == 168);
    }

    static boolean isPrivateOrLoopbackIPv4(String host) {
        byte[] raw = parseIPv4Bytes(host);
        if (raw == null) return false;
        return (raw[0] & 0xFF) == 127 || isPrivateIPv4Bytes(raw);
    }

    private static boolean matchesIPv4Prefix(byte[] target, byte[] netAddr, int prefixLen) {
        if (target == null || netAddr == null || target.length != 4 || netAddr.length != 4) return false;
        if (prefixLen <= 0 || prefixLen > 32) return false;
        int fullBytes = prefixLen / 8;
        for (int i = 0; i < fullBytes; i++) {
            if (target[i] != netAddr[i]) return false;
        }
        int remBits = prefixLen % 8;
        if (remBits > 0) {
            int mask = (0xFF << (8 - remBits)) & 0xFF;
            return (target[fullBytes] & mask) == (netAddr[fullBytes] & mask);
        }
        return true;
    }

    static Network findMatchingWifiNetwork(String host) {
        byte[] target = parseIPv4Bytes(host);
        if (target == null || !isPrivateIPv4Bytes(target)) return null;
        Context ctx = appContext;
        if (ctx == null) return null;
        try {
            ConnectivityManager cm = (ConnectivityManager) ctx.getSystemService(Context.CONNECTIVITY_SERVICE);
            if (cm == null) return null;
            Network[] networks = cm.getAllNetworks();
            if (networks == null) return null;
            for (Network net : networks) {
                NetworkCapabilities caps = cm.getNetworkCapabilities(net);
                if (caps == null || !caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)
                        || caps.hasTransport(NetworkCapabilities.TRANSPORT_VPN)) {
                    continue;
                }
                LinkProperties lp = cm.getLinkProperties(net);
                if (lp == null) continue;
                for (LinkAddress la : lp.getLinkAddresses()) {
                    if (!(la.getAddress() instanceof Inet4Address)) continue;
                    if (matchesIPv4Prefix(target, la.getAddress().getAddress(), la.getPrefixLength())) {
                        return net;
                    }
                }
            }
        } catch (Throwable ignored) {
        }
        return null;
    }

    public static HttpURLConnection openDirectUrlConnection(String urlStr) throws IOException {
        URL url = new URL(urlStr);
        String host = url.getHost();
        if (isPrivateOrLoopbackIPv4(host)) {
            Network wifiNet = findMatchingWifiNetwork(host);
            if (wifiNet != null) {
                try {
                    return (HttpURLConnection) wifiNet.openConnection(url, Proxy.NO_PROXY);
                } catch (Throwable ignored) {
                }
            }
            return (HttpURLConnection) url.openConnection(Proxy.NO_PROXY);
        }
        return (HttpURLConnection) url.openConnection();
    }

    public static Socket connectLanSocket(String ip, int port, int timeoutMs) throws IOException {
        Network wifiNet = findMatchingWifiNetwork(ip);
        if (wifiNet != null) {
            Socket bound = null;
            try {
                bound = wifiNet.getSocketFactory().createSocket();
                bound.connect(new InetSocketAddress(ip, port), timeoutMs);
                return bound;
            } catch (Throwable ignored) {
                if (bound != null) {
                    try {
                        bound.close();
                    } catch (IOException closeIgnored) {
                    }
                }
            }
        }
        Socket s = new Socket();
        s.connect(new InetSocketAddress(ip, port), timeoutMs);
        return s;
    }

    private static HttpURLConnection openConn(String urlStr, String method, int connectMs, int readMs, String clientToken) throws IOException {
        HttpURLConnection conn = openDirectUrlConnection(urlStr);
        conn.setRequestMethod(method);
        conn.setConnectTimeout(connectMs);
        conn.setReadTimeout(readMs);
        conn.setUseCaches(false);
        conn.setRequestProperty("User-Agent", USER_AGENT_TAG);
        if (clientToken != null && !clientToken.trim().isEmpty()) {
            conn.setRequestProperty("Authorization", "Bearer " + clientToken.trim());
        }
        return conn;
    }

    private static String readStream(InputStream in) throws IOException {
        if (in == null) return "";
        ByteArrayOutputStream bos = new ByteArrayOutputStream();
        byte[] buf = new byte[4096];
        int n;
        while ((n = in.read(buf)) != -1) {
            bos.write(buf, 0, n);
        }
        return new String(bos.toByteArray(), StandardCharsets.UTF_8);
    }

    private static JSONObject safeJson(String body) {
        try {
            if (body != null && !body.trim().isEmpty()) {
                return new JSONObject(body);
            }
        } catch (Exception ignored) {
        }
        return new JSONObject();
    }
}
