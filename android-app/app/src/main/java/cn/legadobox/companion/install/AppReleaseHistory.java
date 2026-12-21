package cn.legadobox.companion.install;

import android.content.Context;
import cn.legadobox.companion.install.AppSelfUpdateManager.AppUpdateCheckResult;
import cn.legadobox.companion.model.DeviceModels;
import java.io.BufferedReader;
import java.io.IOException;
import java.io.InputStreamReader;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import org.json.JSONArray;
import org.json.JSONException;
import org.json.JSONObject;

/** Read-only release text, kept separately from version-specific APK metadata. */
public final class AppReleaseHistory {
    private static final int LIMIT = 10;
    private static final int MAX_BODY = 64 * 1024;

    public static final class Entry {
        public final String version;
        public final String date;
        public final String body;

        public Entry(String version, String date, String body) {
            this.version = version;
            this.date = date.length() >= 10 ? date.substring(0, 10) : "";
            this.body = body;
        }
    }

    private final Map<String, Entry> entries = new LinkedHashMap<>();

    private void add(String version, String date, String body) {
        String key = AppSelfUpdateManager.extractAndroidVersionFromTag("android-v" + version);
        if (key.isEmpty() || body.length() > MAX_BODY || body.trim().isEmpty()) return;
        Entry existing = entries.get(key);
        if (date.isEmpty() && existing != null) date = existing.date;
        entries.put(key, new Entry(key, date, body.trim()));
    }

    private void read(String json) {
        try {
            JSONArray rows = new JSONArray(json);
            for (int i = 0; i < rows.length(); i++) {
                JSONObject row = rows.optJSONObject(i);
                if (row != null && row.opt("body") instanceof String) {
                    add(row.optString("version"), row.optString("date"), row.optString("body"));
                }
            }
        } catch (JSONException ignored) {
            // A corrupt cache must not hide bundled releases, or vice versa.
        }
    }

    private void addCheck(AppUpdateCheckResult check) {
        if (check != null && check.ok) add(check.latestVersion, check.publishedAt, check.releaseNotes);
    }

    private List<Entry> recent() {
        List<Entry> list = new ArrayList<>(entries.values());
        list.sort((a, b) -> DeviceModels.compareSemver(b.version, a.version));
        return list.subList(0, Math.min(LIMIT, list.size()));
    }

    static String remember(String saved, AppUpdateCheckResult check) {
        AppReleaseHistory history = new AppReleaseHistory();
        history.read(saved);
        history.addCheck(check);
        JSONArray rows = new JSONArray();
        for (Entry entry : history.recent()) {
            try {
                rows.put(new JSONObject().put("version", entry.version)
                        .put("date", entry.date).put("body", entry.body));
            } catch (JSONException ignored) {
                return saved;
            }
        }
        return rows.toString();
    }

    static List<Entry> merge(String bundled, String saved, String installed, AppUpdateCheckResult check) {
        AppReleaseHistory history = new AppReleaseHistory();
        history.read(bundled);
        history.read(saved);
        history.addCheck(check);
        // Keep the installed build distinct from its stable release, even without notes.
        List<Entry> result = new ArrayList<>();
        if (check != null && check.ok && check.hasUpdate) history.pin(result, check.latestVersion);
        history.pin(result, installed);
        result.addAll(history.recent());
        return result.subList(0, Math.min(LIMIT, result.size()));
    }

    private void pin(List<Entry> result, String version) {
        if (version.isEmpty() || (!result.isEmpty() && result.get(0).version.equals(version))) return;
        Entry entry = entries.remove(version);
        result.add(entry != null ? entry : new Entry(version, "", ""));
    }

    static List<Entry> load(Context context, String saved, String installed, AppUpdateCheckResult check) {
        // Snapshot of the annotated android-v* tags, also available before the first successful check.
        StringBuilder bundled = new StringBuilder();
        try (BufferedReader reader = new BufferedReader(new InputStreamReader(
                context.getAssets().open("android-releases.json"), StandardCharsets.UTF_8))) {
            String line;
            while ((line = reader.readLine()) != null) bundled.append(line);
        } catch (IOException ignored) {
            // Still show any locally saved notes.
        }
        return merge(bundled.toString(), saved, installed, check);
    }
}
