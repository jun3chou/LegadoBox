package cn.legadobox.companion;

import static org.junit.Assert.*;
import static org.robolectric.util.ReflectionHelpers.getField;

import android.content.Intent;
import android.net.Uri;
import android.webkit.WebResourceRequest;
import android.webkit.WebResourceResponse;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import cn.legadobox.companion.reader.LocalLibraryStore;
import cn.legadobox.companion.reader.ReaderActivity;
import cn.legadobox.companion.reader.ReaderModels.CachedBookMeta;
import cn.legadobox.companion.reader.ReaderModels.ChapterEntry;
import cn.legadobox.companion.reader.ReaderModels.ReadingProgress;
import java.io.ByteArrayOutputStream;
import java.io.File;
import java.io.FileOutputStream;
import java.io.InputStream;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.Collections;
import java.util.Map;
import java.util.zip.ZipEntry;
import java.util.zip.ZipOutputStream;
import org.junit.Test;
import org.junit.runner.RunWith;
import org.robolectric.Robolectric;
import org.robolectric.RobolectricTestRunner;
import org.robolectric.RuntimeEnvironment;
import org.robolectric.Shadows;
import org.robolectric.annotation.Config;

@RunWith(RobolectricTestRunner.class)
@Config(manifest = Config.NONE, sdk = 35, qualifiers = "zh-rCN-w360dp-h780dp-mdpi")
public class ReaderActivityUiTest {

    // Robolectric changes filesDir between cases while the process singleton can outlive it.
    @org.junit.Before
    @org.junit.After
    public void resetReaderStore() {
        org.robolectric.util.ReflectionHelpers.setStaticField(LocalLibraryStore.class, "instance", null);
    }

    private static WebResourceRequest mockGetRequest(final String urlStr) {
        final Uri uri = Uri.parse(urlStr);
        return new WebResourceRequest() {
            @Override public Uri getUrl() { return uri; }
            @Override public boolean isForMainFrame() { return true; }
            @Override public boolean isRedirect() { return false; }
            @Override public boolean hasGesture() { return false; }
            @Override public String getMethod() { return "GET"; }
            @Override public Map<String, String> getRequestHeaders() { return Collections.emptyMap(); }
        };
    }

    private static byte[] readAll(InputStream is) throws Exception {
        assertNotNull(is);
        ByteArrayOutputStream bos = new ByteArrayOutputStream();
        byte[] buf = new byte[4096];
        int n;
        while ((n = is.read(buf)) != -1) bos.write(buf, 0, n);
        return bos.toByteArray();
    }

    @Test
    public void launchTxtBookLifecycleAndIntercept() throws Exception {
        var ctx = RuntimeEnvironment.getApplication();
        LocalLibraryStore store = new LocalLibraryStore(ctx);
        ReadingProgress prog = new ReadingProgress("0", 0, 0, "正文", false, 100);
        CachedBookMeta meta = new CachedBookMeta(
                "txt1", "测试TXT", "作者", "txt", "book.txt", 12, "\"1\"", false,
                Collections.singletonList(new ChapterEntry(0, "第一章", "", 0, 12, 12)),
                prog, prog, prog, false, false, 100, 100
        );
        store.saveBookMeta("dev1", meta);
        File txtFile = store.getBookFile("dev1", "txt1", "txt");
        txtFile.getParentFile().mkdirs();
        Files.write(txtFile.toPath(), "第一章正文内容".getBytes(StandardCharsets.UTF_8));

        Intent intent = new Intent(ctx, ReaderActivity.class);
        intent.putExtra(ReaderActivity.EXTRA_DEVICE_ID, "dev1");
        intent.putExtra(ReaderActivity.EXTRA_BOOK_ID, "txt1");

        try (var controller = Robolectric.buildActivity(ReaderActivity.class, intent)) {
            ReaderActivity activity = controller.create().start().resume().get();
            assertFalse(activity.isFinishing());
            WebView wv = getField(activity, "webView");
            assertNotNull(wv);

            WebViewClient client = Shadows.shadowOf(wv).getWebViewClient();
            assertNotNull(client);

            // External host -> 403 with non-null empty stream
            WebResourceResponse extResp = client.shouldInterceptRequest(wv, mockGetRequest("https://example.com/evil.js"));
            assertEquals(403, extResp.getStatusCode());
            assertNotNull(extResp.getData());

            // Missing asset -> 404 with non-null empty stream
            WebResourceResponse missResp = client.shouldInterceptRequest(wv, mockGetRequest("https://reader.local/favicon.ico"));
            assertEquals(404, missResp.getStatusCode());
            assertNotNull(missResp.getData());

            controller.pause().destroy();
        }
    }

    @Test
    public void launchEpubWithPercentSpaceResourceIntercept() throws Exception {
        var ctx = RuntimeEnvironment.getApplication();
        LocalLibraryStore store = new LocalLibraryStore(ctx);
        byte[] imgBytes = new byte[]{11, 22, 33, 44};
        File epubFile = store.getBookFile("dev2", "epub1", "epub");
        epubFile.getParentFile().mkdirs();
        try (ZipOutputStream zos = new ZipOutputStream(new FileOutputStream(epubFile))) {
            zos.putNextEntry(new ZipEntry("OEBPS/Text/ch1.xhtml"));
            zos.write("<html><body><p>Hello</p></body></html>".getBytes(StandardCharsets.UTF_8));
            zos.closeEntry();
            zos.putNextEntry(new ZipEntry("OEBPS/images/100% cover.png"));
            zos.write(imgBytes);
            zos.closeEntry();
        }
        ReadingProgress prog = new ReadingProgress("0", 0, 0, "Hello", false, 100);
        CachedBookMeta meta = new CachedBookMeta(
                "epub1", "测试EPUB", "作者", "epub", "book.epub", epubFile.length(), "\"2\"", false,
                Collections.singletonList(new ChapterEntry(0, "第一章", "OEBPS/Text/ch1.xhtml", -1, -1, 100)),
                prog, prog, prog, false, false, 100, 100
        );
        store.saveBookMeta("dev2", meta);

        Intent intent = new Intent(ctx, ReaderActivity.class);
        intent.putExtra(ReaderActivity.EXTRA_DEVICE_ID, "dev2");
        intent.putExtra(ReaderActivity.EXTRA_BOOK_ID, "epub1");

        try (var controller = Robolectric.buildActivity(ReaderActivity.class, intent)) {
            ReaderActivity activity = controller.create().start().resume().get();
            assertFalse(activity.isFinishing());
            WebView wv = getField(activity, "webView");
            WebViewClient client = Shadows.shadowOf(wv).getWebViewClient();

            WebResourceResponse res = client.shouldInterceptRequest(
                    wv, mockGetRequest("https://reader.local/book-res/OEBPS/images/100%25%20cover.png"));
            assertEquals("image/png", res.getMimeType());
            assertArrayEquals(imgBytes, readAll(res.getData()));

            controller.pause().destroy();
        }
    }

    @Test
    public void missingBookFinishesSafelyWithoutCrash() {
        var ctx = RuntimeEnvironment.getApplication();
        Intent intent = new Intent(ctx, ReaderActivity.class);
        intent.putExtra(ReaderActivity.EXTRA_DEVICE_ID, "missing-dev");
        intent.putExtra(ReaderActivity.EXTRA_BOOK_ID, "missing-book");

        try (var controller = Robolectric.buildActivity(ReaderActivity.class, intent)) {
            ReaderActivity activity = controller.create().get();
            assertTrue(activity.isFinishing());
            controller.pause().destroy();
        }
    }
}
