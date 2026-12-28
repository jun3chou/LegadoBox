package cn.legadobox.companion.store;

import android.content.Context;
import android.content.SharedPreferences;
import cn.legadobox.companion.model.DeviceModels.BoundDevice;
import cn.legadobox.companion.model.DeviceModels.DiscoveredDevice;
import java.util.ArrayList;
import java.util.Collections;
import java.util.Comparator;
import java.util.List;
import java.util.UUID;
import org.json.JSONArray;
import org.json.JSONObject;

public final class DeviceStore {
    private static final String PREF_NAME = "legadobox_companion";
    private static final String KEY_DEVICES = "bound_devices_v1";
    private static final String KEY_LAST_USED = "last_used_device_id";
    private static final String KEY_DEFAULT_DEVICE = "default_device_id";
    private static final String KEY_HUB_LAYOUT_MODE = "hub_layout_mode";
    private static final String KEY_CLIENT_KEY = "companion_client_key_v1";
    private static final String KEY_PENDING_PRESEED_TOKENS = "pending_preseed_tokens_v1";

    private final SharedPreferences prefs;

    public DeviceStore(Context context) {
        this.prefs = context.getApplicationContext().getSharedPreferences(PREF_NAME, Context.MODE_PRIVATE);
    }

    public synchronized List<BoundDevice> list() {
        String raw = prefs.getString(KEY_DEVICES, "[]");
        List<BoundDevice> out = new ArrayList<>();
        try {
            JSONArray arr = new JSONArray(raw);
            for (int i = 0; i < arr.length(); i++) {
                JSONObject o = arr.optJSONObject(i);
                if (o == null) continue;
                BoundDevice d = fromJson(o);
                if (!d.deviceId.isEmpty()) {
                    out.add(d);
                }
            }
        } catch (Exception ignored) {
        }
        final String defaultId = getDefaultDeviceId();
        Collections.sort(out, new Comparator<BoundDevice>() {
            @Override
            public int compare(BoundDevice a, BoundDevice b) {
                boolean aDef = !defaultId.isEmpty() && defaultId.equals(a.deviceId);
                boolean bDef = !defaultId.isEmpty() && defaultId.equals(b.deviceId);
                if (aDef != bDef) {
                    return aDef ? -1 : 1;
                }
                if (a.lastUsedUnix != b.lastUsedUnix) {
                    return Long.compare(b.lastUsedUnix, a.lastUsedUnix);
                }
                return Long.compare(b.lastSeenUnix, a.lastSeenUnix);
            }
        });
        return out;
    }

    public synchronized BoundDevice findById(String deviceId) {
        if (deviceId == null || deviceId.trim().isEmpty()) return null;
        for (BoundDevice d : list()) {
            if (deviceId.equals(d.deviceId)) {
                return d;
            }
        }
        return null;
    }

    public synchronized String getLastUsedDeviceId() {
        return prefs.getString(KEY_LAST_USED, "");
    }

    public synchronized void setLastUsedDeviceId(String deviceId) {
        prefs.edit().putString(KEY_LAST_USED, deviceId != null ? deviceId : "").apply();
    }

    public synchronized String getDefaultDeviceId() {
        return prefs.getString(KEY_DEFAULT_DEVICE, "");
    }

    public synchronized void setDefaultDeviceId(String deviceId) {
        prefs.edit().putString(KEY_DEFAULT_DEVICE, deviceId != null ? deviceId : "").apply();
    }

    public synchronized boolean isShelfLayoutMode() {
        return "shelf".equals(prefs.getString(KEY_HUB_LAYOUT_MODE, "list"));
    }

    public synchronized void setShelfLayoutMode(boolean shelf) {
        prefs.edit().putString(KEY_HUB_LAYOUT_MODE, shelf ? "shelf" : "list").apply();
    }

    public synchronized String getOrCreateClientKey() {
        String existing = prefs.getString(KEY_CLIENT_KEY, "");
        if (existing != null && !existing.trim().isEmpty()) {
            return existing.trim();
        }
        String created = "and-" + UUID.randomUUID().toString().replace("-", "");
        prefs.edit().putString(KEY_CLIENT_KEY, created).apply();
        return created;
    }

    public synchronized void addPendingPreseedToken(String rawToken) {
        String clean = rawToken != null ? rawToken.trim() : "";
        if (clean.isEmpty()) return;
        List<String> list = new ArrayList<>();
        list.add(clean);
        for (String cur : getPendingPreseedTokens()) {
            if (!clean.equals(cur) && list.size() < 5) {
                list.add(cur);
            }
        }
        JSONArray arr = new JSONArray();
        for (String item : list) arr.put(item);
        prefs.edit().putString(KEY_PENDING_PRESEED_TOKENS, arr.toString()).apply();
    }

    public synchronized List<String> getPendingPreseedTokens() {
        List<String> out = new ArrayList<>();
        String raw = prefs.getString(KEY_PENDING_PRESEED_TOKENS, "[]");
        try {
            JSONArray arr = new JSONArray(raw);
            for (int i = 0; i < arr.length(); i++) {
                String tok = arr.optString(i, "").trim();
                if (!tok.isEmpty()) {
                    out.add(tok);
                }
            }
        } catch (Exception ignored) {
        }
        return out;
    }

    public synchronized void removePendingPreseedToken(String rawToken) {
        String clean = rawToken != null ? rawToken.trim() : "";
        if (clean.isEmpty()) return;
        List<String> existing = getPendingPreseedTokens();
        if (existing.isEmpty()) return;
        JSONArray arr = new JSONArray();
        boolean changed = false;
        for (String cur : existing) {
            if (clean.equals(cur)) {
                changed = true;
            } else {
                arr.put(cur);
            }
        }
        if (changed) {
            prefs.edit().putString(KEY_PENDING_PRESEED_TOKENS, arr.toString()).apply();
        }
    }

    public synchronized void updateAlias(String deviceId, String alias) {
        if (deviceId == null || deviceId.trim().isEmpty()) return;
        List<BoundDevice> all = list();
        boolean changed = false;
        for (BoundDevice item : all) {
            if (deviceId.equals(item.deviceId)) {
                item.deviceAlias = alias != null ? alias.trim() : "";
                changed = true;
                break;
            }
        }
        if (changed) {
            saveList(all);
        }
    }

    public synchronized void updateShellColor(String deviceId, String colorId) {
        if (deviceId == null || deviceId.trim().isEmpty()) return;
        List<BoundDevice> all = list();
        boolean changed = false;
        for (BoundDevice item : all) {
            if (deviceId.equals(item.deviceId)) {
                item.shellColorId = colorId != null ? colorId.trim() : "";
                changed = true;
                break;
            }
        }
        if (changed) {
            saveList(all);
        }
    }

    public synchronized void updateFirmware(String deviceId, String firmware) {
        if (deviceId == null || deviceId.trim().isEmpty() || firmware == null || firmware.trim().isEmpty()) return;
        String fw = firmware.trim();
        List<BoundDevice> all = list();
        boolean changed = false;
        for (BoundDevice item : all) {
            if (deviceId.equals(item.deviceId)) {
                if (!fw.equals(item.firmware)) {
                    item.firmware = fw;
                    changed = true;
                }
                break;
            }
        }
        if (changed) {
            saveList(all);
        }
    }

    /** Update only the bound device's reading time. A sync is not a new pairing or a user visit. */
    public synchronized long addConfirmedToday(String deviceId, String day, long seconds) {
        java.text.SimpleDateFormat date = new java.text.SimpleDateFormat("yyyyMMdd", java.util.Locale.US);
        long now = System.currentTimeMillis();
        if (seconds <= 0 || !date.format(new java.util.Date(now)).equals(day)) return -1;
        List<BoundDevice> all = list();
        for (BoundDevice item : all) {
            if (!item.deviceId.equals(deviceId)) continue;
            boolean sameDay = date.format(new java.util.Date(item.lastSeenUnix * 1000L)).equals(day);
            item.todaySec = (sameDay ? item.todaySec : 0) + seconds;
            item.lastSeenUnix = now / 1000L;
            saveList(all);
            return item.todaySec;
        }
        return -1;
    }

    public synchronized void upsertDiscovered(DiscoveredDevice d, boolean markUsed) {
        if (d == null || d.deviceId == null || d.deviceId.trim().isEmpty()) return;
        List<BoundDevice> all = list();
        long now = System.currentTimeMillis() / 1000L;
        BoundDevice target = null;
        for (BoundDevice item : all) {
            if (d.deviceId.equals(item.deviceId)) {
                target = item;
                break;
            }
        }
        if (target == null) {
            target = new BoundDevice();
            target.deviceId = d.deviceId;
            all.add(target);
        }
        if (d.deviceAlias != null) target.deviceAlias = d.deviceAlias;
        if (d.deviceName != null && !d.deviceName.isEmpty()) target.deviceName = d.deviceName;
        if (d.model != null && !d.model.isEmpty()) target.model = d.model;
        if (d.modelCode != null && !d.modelCode.isEmpty()) target.modelCode = d.modelCode;
        if (d.modelFamily != null && !d.modelFamily.isEmpty()) target.modelFamily = d.modelFamily;
        if (d.firmware != null && !d.firmware.isEmpty()) target.firmware = d.firmware;
        if (d.serialTail != null && !d.serialTail.isEmpty()) target.serialTail = d.serialTail;
        if (d.mdnsHost != null && !d.mdnsHost.isEmpty()) target.mdnsHost = d.mdnsHost;
        if (d.ip != null && !d.ip.isEmpty()) target.lastIp = d.ip;
        if (d.port > 0) target.port = d.port;
        if (d.version != null && !d.version.isEmpty()) target.boxVersion = d.version;
        if (d.legadoVersion != null && !d.legadoVersion.isEmpty()) target.legadoVersion = d.legadoVersion;
        if (d.recentBookName != null && !d.recentBookName.isEmpty()) target.recentBookName = d.recentBookName;
        if (d.todaySec >= 0) target.todaySec = d.todaySec;
        if (d.shelfCount >= 0) target.shelfCount = d.shelfCount;
        target.requirePin = d.requirePin;
        target.lastSeenUnix = now;
        if (markUsed) {
            target.lastUsedUnix = now;
        }
        saveList(all);
        if (markUsed) {
            setLastUsedDeviceId(target.deviceId);
        }
    }

    public synchronized void saveClientToken(String deviceId, String token, DiscoveredDevice meta) {
        if (deviceId == null || deviceId.trim().isEmpty()) return;
        if (meta != null) {
            upsertDiscovered(meta, true);
        }
        List<BoundDevice> all = list();
        long now = System.currentTimeMillis() / 1000L;
        for (BoundDevice item : all) {
            if (deviceId.equals(item.deviceId)) {
                item.clientToken = token != null ? token.trim() : "";
                item.lastUsedUnix = now;
                item.lastSeenUnix = now;
                break;
            }
        }
        saveList(all);
        setLastUsedDeviceId(deviceId);
    }

    public synchronized void clearClientToken(String deviceId) {
        if (deviceId == null || deviceId.trim().isEmpty()) return;
        List<BoundDevice> all = list();
        boolean changed = false;
        for (BoundDevice item : all) {
            if (deviceId.equals(item.deviceId) && !item.clientToken.isEmpty()) {
                item.clientToken = "";
                changed = true;
            }
        }
        if (changed) {
            saveList(all);
        }
    }

    public synchronized void remove(String deviceId) {
        if (deviceId == null || deviceId.trim().isEmpty()) return;
        List<BoundDevice> all = list();
        List<BoundDevice> kept = new ArrayList<>();
        for (BoundDevice item : all) {
            if (!deviceId.equals(item.deviceId)) {
                kept.add(item);
            }
        }
        saveList(kept);
        if (deviceId.equals(getDefaultDeviceId())) {
            setDefaultDeviceId("");
        }
        if (deviceId.equals(getLastUsedDeviceId())) {
            setLastUsedDeviceId(kept.isEmpty() ? "" : kept.get(0).deviceId);
        }
    }

    private void saveList(List<BoundDevice> list) {
        JSONArray arr = new JSONArray();
        for (BoundDevice d : list) {
            arr.put(toJson(d));
        }
        prefs.edit().putString(KEY_DEVICES, arr.toString()).apply();
    }

    private static JSONObject toJson(BoundDevice d) {
        JSONObject o = new JSONObject();
        try {
            o.put("deviceId", d.deviceId);
            o.put("deviceAlias", d.deviceAlias);
            o.put("deviceName", d.deviceName);
            o.put("model", d.model);
            o.put("modelCode", d.modelCode);
            o.put("modelFamily", d.modelFamily);
            o.put("firmware", d.firmware);
            o.put("serialTail", d.serialTail);
            o.put("mdnsHost", d.mdnsHost);
            o.put("lastIp", d.lastIp);
            o.put("port", d.port);
            o.put("boxVersion", d.boxVersion);
            o.put("legadoVersion", d.legadoVersion);
            o.put("shellColorId", d.shellColorId);
            o.put("recentBookName", d.recentBookName);
            o.put("todaySec", d.todaySec);
            o.put("shelfCount", d.shelfCount);
            o.put("clientToken", d.clientToken);
            o.put("requirePin", d.requirePin);
            o.put("lastUsedUnix", d.lastUsedUnix);
            o.put("lastSeenUnix", d.lastSeenUnix);
        } catch (Exception ignored) {
        }
        return o;
    }

    public static long effectiveTodaySec(long todaySec, long lastSeenUnix, long nowMs) {
        if (todaySec <= 0L) return 0L;
        if (lastSeenUnix <= 0L) return todaySec;
        java.text.SimpleDateFormat fmt = new java.text.SimpleDateFormat("yyyyMMdd", java.util.Locale.US);
        String seenDay = fmt.format(new java.util.Date(lastSeenUnix * 1000L));
        String today = fmt.format(new java.util.Date(nowMs));
        return seenDay.equals(today) ? todaySec : 0L;
    }

    private static BoundDevice fromJson(JSONObject o) {
        BoundDevice d = new BoundDevice();
        d.deviceId = o.optString("deviceId", "");
        d.deviceAlias = o.optString("deviceAlias", "");
        d.deviceName = o.optString("deviceName", "");
        d.model = o.optString("model", "");
        d.modelCode = o.optString("modelCode", "");
        d.modelFamily = o.optString("modelFamily", "");
        d.firmware = o.optString("firmware", "");
        d.serialTail = o.optString("serialTail", "");
        d.mdnsHost = o.optString("mdnsHost", "");
        d.lastIp = o.optString("lastIp", "");
        d.port = o.optInt("port", 9527);
        d.boxVersion = o.optString("boxVersion", "");
        d.legadoVersion = o.optString("legadoVersion", "");
        d.shellColorId = o.optString("shellColorId", "");
        d.recentBookName = o.optString("recentBookName", "");
        d.todaySec = o.optLong("todaySec", 0L);
        d.shelfCount = o.optInt("shelfCount", 0);
        d.clientToken = o.optString("clientToken", "");
        d.requirePin = o.optBoolean("requirePin", true);
        d.lastUsedUnix = o.optLong("lastUsedUnix", 0L);
        d.lastSeenUnix = o.optLong("lastSeenUnix", 0L);
        d.todaySec = effectiveTodaySec(d.todaySec, d.lastSeenUnix, System.currentTimeMillis());
        return d;
    }
}
