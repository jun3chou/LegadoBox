package cn.legadobox.companion.reader;

import static org.junit.Assert.*;

import java.io.File;
import java.io.IOException;
import java.nio.file.Files;

import org.json.JSONObject;
import org.junit.Rule;
import org.junit.Test;
import org.junit.rules.TemporaryFolder;

public class ReaderBackgroundTest {
    @Rule public final TemporaryFolder dir = new TemporaryFolder();

    @Test public void themeAndCropSurviveRestart() throws Exception {
        JSONObject crop = new JSONObject().put("x", .25).put("y", .8).put("zoom", 150);
        JSONObject bg = new JSONObject().put("source", "photo").put("photo", crop).put("alpha", 33).put("blur", 4);
        JSONObject raw = ReaderModels.ReaderSettings.defaults().toJson().put("theme", "dusk").put("background", bg);
        ReaderModels.ReaderSettings result = ReaderModels.ReaderSettings.fromJson(
                ReaderModels.ReaderSettings.fromJson(raw).toJson());
        assertEquals("black", result.theme);
        assertEquals(bg.toString(), result.toJson().getJSONObject("background").toString());
        assertEquals("dark", ReaderModels.ReaderSettings.fromJson(raw.put("theme", "dark")).theme);
        assertFalse(ReaderModels.ReaderSettings.defaults().toJson().has("background"));
        assertEquals(0xff000000, PageCurlOverlayView.pageColor("black"));
        assertEquals(0xff161718, PageCurlOverlayView.pageColor("dark"));
        assertTrue(PageCurlOverlayView.isNight("black"));
    }

    @Test public void cancelAndFailedCommitKeepOriginal() throws IOException {
        File folder = dir.newFolder();
        ReaderBackground bg = new ReaderBackground(folder);
        File tmp = new File(folder, "reader-background.tmp");
        assertFalse(bg.available());
        Files.write(tmp.toPath(), new byte[]{1});
        assertTrue(bg.commit());
        Files.write(tmp.toPath(), new byte[]{2});
        assertTrue(bg.delete(true));
        assertFalse(bg.commit());
        try (var in = bg.open(false)) { assertEquals(1, in.read()); }
        Files.write(tmp.toPath(), new byte[]{3});
        assertTrue(bg.commit());
        try (var in = bg.open(false)) { assertEquals(3, in.read()); }
        assertTrue(bg.delete(false));
        assertFalse(bg.available());
    }

    @Test public void rapidEditsShareOneWriteAndSurviveImmediateReopen() throws Exception {
        File folder = dir.newFolder();
        LocalLibraryStore store = new LocalLibraryStore(folder);
        java.util.List<Runnable> jobs = new java.util.ArrayList<>();
        for (int i = 1; i <= 60; ++i) {
            JSONObject raw = ReaderModels.ReaderSettings.defaults().toJson()
                    .put("background", new JSONObject().put("source", "photo").put("alpha", i));
            store.saveSettings(ReaderModels.ReaderSettings.fromJson(raw), jobs::add);
        }
        assertFalse(new File(folder, "reader_settings.json").exists());
        assertEquals(60, store.getSettings().toJson().getJSONObject("background").getInt("alpha"));
        assertEquals(1, jobs.size());
        jobs.get(0).run();
        assertEquals(60, new LocalLibraryStore(folder).getSettings().toJson()
                .getJSONObject("background").getInt("alpha"));
    }

    @Test public void legacyDecoderBoundsBothOrientations() throws IOException {
        assertEquals(1, ReaderBackground.sampleSize(1800, 1200));
        assertEquals(4, ReaderBackground.sampleSize(3024, 4032));
        assertEquals(8, ReaderBackground.sampleSize(12000, 900));
        assertThrows(IOException.class, () -> ReaderBackground.sampleSize(-1, 500));
    }
}
