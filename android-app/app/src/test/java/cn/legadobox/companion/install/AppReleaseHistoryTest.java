package cn.legadobox.companion.install;

import static org.junit.Assert.*;

import cn.legadobox.companion.install.AppSelfUpdateManager.AppUpdateCheckResult;
import java.nio.file.Files;
import java.nio.file.Path;
import org.json.JSONArray;
import org.junit.Test;

public class AppReleaseHistoryTest {
    private static AppUpdateCheckResult check(String latest, String body) {
        return new AppUpdateCheckResult(true, "2.0.0", latest, !"2.0.0".equals(latest),
                body, "2026-12-21T09:00:00Z", "update.apk", 123, "", "url", "", "");
    }

    @Test public void freshInstallHasOfflineHistoryEvenWithCorruptCache() throws Exception {
        String bundled = new String(Files.readAllBytes(Path.of("src/main/assets/android-releases.json")), java.nio.charset.StandardCharsets.UTF_8);
        var releases = new JSONArray(bundled);
        String current = releases.getJSONObject(0).getString("version");
        var rows = AppReleaseHistory.merge(bundled, "broken", current, null);
        assertEquals(10, rows.size());
        for (int i = 0; i < rows.size(); i++) {
            assertEquals(releases.getJSONObject(i).getString("version"), rows.get(i).version);
            assertEquals(releases.getJSONObject(i).getString("body"), rows.get(i).body);
        }
        for (var row : rows) {
            assertFalse(row.body.isEmpty());
            assertTrue(row.date.matches("[0-9]{4}-[0-9]{2}-[0-9]{2}"));
        }
    }

    @Test public void installedAndUpcomingArePinnedWithoutLosingHistoryOnEmptyChecks() {
        String saved = AppReleaseHistory.remember("[]", check("2.0.0", "已安装版"));
        saved = AppReleaseHistory.remember(saved, check("2.1.0", "预告"));
        saved = AppReleaseHistory.remember(saved, check("2.1.0", "  "));
        assertFalse(saved.contains("update.apk"));
        var rows = AppReleaseHistory.merge("[]", saved, "2.0.0", check("2.1.0", ""));
        assertEquals(2, rows.size());
        assertEquals("预告", rows.get(0).body);
        assertEquals("已安装版", rows.get(1).body);
        assertEquals("2026-12-21", rows.get(0).date);
        var upgraded = AppReleaseHistory.merge("[]", saved, "2.1.0", null);
        assertEquals("预告", upgraded.get(0).body);
        assertEquals("已安装版", upgraded.get(1).body);
    }

    @Test public void testBuildHasItsOwnEntryAndRemoteCorrectionWins() {
        String saved = AppReleaseHistory.remember("[]", check("2.0.0", "原始日志"));
        var rows = AppReleaseHistory.merge("[]", saved, "2.0.0-test-r11", check("2.0.0", "修订"));
        assertEquals("2.0.0-test-r11", rows.get(0).version);
        assertTrue(rows.get(0).body.isEmpty());
        assertEquals("修订", rows.get(1).body);
    }

    @Test public void numericOrderLimitAndOversizedNotes() throws Exception {
        String saved = "[]";
        for (int i = 0; i <= 11; i++) {
            saved = AppReleaseHistory.remember(saved, check("2." + i + ".0", "日志 " + i));
        }
        saved = AppReleaseHistory.remember(saved, check("2.12.0", "x".repeat(65537)));
        assertEquals(10, new JSONArray(saved).length());
        var rows = AppReleaseHistory.merge("[]", saved, "2.0.0", check("3.0.0", ""));
        assertEquals(10, rows.size());
        assertEquals("3.0.0", rows.get(0).version);
        assertEquals("2.0.0", rows.get(1).version);
        assertEquals("2.11.0", rows.get(2).version);
        assertEquals("2.10.0", rows.get(3).version);
    }
}
