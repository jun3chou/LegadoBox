package cn.legadobox.companion;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertFalse;
import static org.junit.Assert.assertNotNull;
import static org.junit.Assert.assertNull;
import static org.junit.Assert.assertTrue;

import cn.legadobox.companion.install.AppSelfUpdateManager;
import cn.legadobox.companion.install.AppSelfUpdateManager.AppUpdateCheckResult;
import cn.legadobox.companion.install.AppSelfUpdateManager.AtomReleaseCandidate;
import cn.legadobox.companion.install.InstallPackageManager;
import cn.legadobox.companion.install.InstallPackageManager.PackageEntry;
import cn.legadobox.companion.install.InstallPackageManager.PreseedTrust;
import cn.legadobox.companion.install.KindleInstallStageView;
import cn.legadobox.companion.install.LanInstallHttpServer;
import cn.legadobox.companion.install.SafKindleWriter;
import cn.legadobox.companion.install.UsbMtpWriter;
import cn.legadobox.companion.model.DeviceModels;
import cn.legadobox.companion.model.DeviceModels.DiscoveredDevice;
import cn.legadobox.companion.model.DeviceModels.HubLightState;
import cn.legadobox.companion.model.DeviceModels.QrPayload;
import cn.legadobox.companion.model.DeviceModels.ShareAction;
import cn.legadobox.companion.net.KindleBoxApi;
import cn.legadobox.companion.net.KindleBoxApi.SelfUpdateCheckResult;
import cn.legadobox.companion.net.KindleBoxApi.WallpaperDescriptor;
import cn.legadobox.companion.net.LanDiscoveryEngine;
import cn.legadobox.companion.remote.RemoteAccessibilityGuide;
import cn.legadobox.companion.remote.RemoteAccessibilityGuide.BrandGuide;
import cn.legadobox.companion.remote.RemoteVolumeService;
import cn.legadobox.companion.ui.Kindle3DInspectView;
import cn.legadobox.companion.ui.Kindle3DInspectView.HardwareSpec;
import cn.legadobox.companion.ui.Kindle3DInspectView.PortType;
import cn.legadobox.companion.ui.Kindle3DInspectView.PowerLocation;
import cn.legadobox.companion.ui.Kindle3DInspectView.RearArchitecture;
import cn.legadobox.companion.ui.Kindle3DInspectView.RearBranding;
import cn.legadobox.companion.ui.Kindle3DInspectView.RearFinish;
import cn.legadobox.companion.ui.Kindle3DInspectView.RearProfile;
import cn.legadobox.companion.ui.KindlePortalTransition;
import cn.legadobox.companion.ui.KindlePortalTransition.PortalFrame;
import cn.legadobox.companion.ui.KindleShellPalette;
import cn.legadobox.companion.ui.PullToRefreshLayout;
import cn.legadobox.companion.ui.PullToRefreshLayout.PullState;
import cn.legadobox.companion.ui.KindleShellPalette.ShellColor;
import cn.legadobox.companion.util.WebDownloadHelper;
import cn.legadobox.companion.util.WebDownloadHelper.DecodedDataUrl;
import java.nio.charset.StandardCharsets;
import cn.legadobox.companion.ui.MarkdownRenderer;
import cn.legadobox.companion.ui.MarkdownRenderer.BlockType;
import cn.legadobox.companion.ui.MarkdownRenderer.MdBlock;
import cn.legadobox.companion.ui.MarkdownRenderer.RunType;
import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.io.File;
import java.io.FileOutputStream;
import java.io.InputStream;
import java.io.OutputStream;
import android.content.pm.PackageInstaller;
import java.net.HttpURLConnection;
import java.net.URL;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collections;
import java.util.List;
import java.util.zip.ZipEntry;
import java.util.zip.ZipOutputStream;
import org.json.JSONArray;
import org.json.JSONObject;
import org.junit.Test;

public class CompanionLogicTest {
    @Test
    public void testParseQrUrl() {
        QrPayload p1 = QrPayload.parseQrUrl("http://192.168.31.150:9527/?pair=a1b2c3d4e5f6");
        assertNotNull(p1);
        assertEquals("192.168.31.150", p1.host);
        assertEquals(9527, p1.port);
        assertEquals("a1b2c3d4e5f6", p1.pairCode);

        QrPayload p2 = QrPayload.parseQrUrl("http://legado-a1b2.local:8080");
        assertNotNull(p2);
        assertEquals("legado-a1b2.local", p2.host);
        assertEquals(8080, p2.port);
        assertEquals("", p2.pairCode);

        QrPayload p3 = QrPayload.parseQrUrl("192.168.43.88");
        assertNotNull(p3);
        assertEquals("192.168.43.88", p3.host);
        assertEquals(9527, p3.port);

        assertNull(QrPayload.parseQrUrl("not-a-url"));
        assertNull(QrPayload.parseQrUrl(""));
    }

    @Test
    public void testParseUdpDiscoveryReply() {
        String json = "{"
                + "\"magic\":\"KINDLE_DROP_HERE\","
                + "\"nonce\":\"n12345\","
                + "\"deviceId\":\"kl-abc123\","
                + "\"deviceAlias\":\"书房 KT6\","
                + "\"deviceName\":\"Kindle\","
                + "\"modelCode\":\"KT6\","
                + "\"mdnsHost\":\"legado-a1b2.local\","
                + "\"port\":9527,"
                + "\"requirePin\":true,"
                + "\"todaySec\":1800"
                + "}";
        DiscoveredDevice d = LanDiscoveryEngine.parseUdpReply(json, "192.168.43.12", "n12345");
        assertNotNull(d);
        assertEquals("kl-abc123", d.deviceId);
        assertEquals("192.168.43.12", d.ip);
        assertEquals(9527, d.port);
        assertEquals("书房 KT6", d.displayName());
        assertEquals("legado-a1b2.local", d.mdnsHost);
        assertTrue(d.requirePin);
        assertEquals(1800L, d.todaySec);

        // Wrong nonce should be rejected.
        assertNull(LanDiscoveryEngine.parseUdpReply(json, "192.168.43.12", "other"));
        // Wrong magic should be rejected.
        assertNull(LanDiscoveryEngine.parseUdpReply("{\"magic\":\"OTHER\"}", "192.168.43.12", "n12345"));
    }

    @Test
    public void testClassifyFileAndSubnetExpand() {
        assertEquals(ShareAction.BOOKS, DeviceModels.classifyFile("三体.epub", "application/epub+zip"));
        assertEquals(ShareAction.SOURCES, DeviceModels.classifyFile("sources.json", "application/json"));
        assertEquals(ShareAction.UPDATE, DeviceModels.classifyFile("kindle-legado-0.4.4.zip", "application/zip"));

        List<String> hosts = LanDiscoveryEngine.expandSlash24(
                new byte[]{(byte) 192, (byte) 168, 43, 1},
                24,
                Collections.singleton("192.168.43.1")
        );
        assertEquals(253, hosts.size());
        assertFalse(hosts.contains("192.168.43.1"));
        assertTrue(hosts.contains("192.168.43.2"));
        assertTrue(hosts.contains("192.168.43.254"));
    }

    @Test
    public void testParseActiveWallpaperDescriptor() throws Exception {
        // 1. Calendar auto takes priority when enabled + active
        JSONObject calWp = new JSONObject();
        calWp.put("calendarAuto", new JSONObject()
                .put("enabled", true)
                .put("active", true)
                .put("lastRenderedAt", 1700001L)
                .put("lastDate", "2026-12-10")
                .put("lastQuoteHash", "qh1"));
        calWp.put("receiptAuto", new JSONObject().put("enabled", false).put("active", false));
        calWp.put("settings", new JSONObject().put("mode", 2).put("name", "custom.png"));
        WallpaperDescriptor calDesc = KindleBoxApi.parseActiveWallpaperDescriptor(calWp, null);
        assertNotNull(calDesc);
        assertEquals("/api/wallpapers/file?name=daily-calendar.png", calDesc.path);
        assertEquals("cal:1700001:2026-12-10:qh1", calDesc.versionKey);

        // 2. Receipt auto when active
        JSONObject rcpWp = new JSONObject();
        rcpWp.put("receiptAuto", new JSONObject()
                .put("enabled", true)
                .put("active", true)
                .put("lastRenderedAt", 1700002L)
                .put("style", "current_book")
                .put("templateVersion", 3));
        rcpWp.put("settings", new JSONObject().put("mode", 0));
        WallpaperDescriptor rcpDesc = KindleBoxApi.parseActiveWallpaperDescriptor(rcpWp, null);
        assertNotNull(rcpDesc);
        assertEquals("/api/wallpapers/file?name=reading-receipt.png", rcpDesc.path);
        assertEquals("rcp:1700002:current_book:3", rcpDesc.versionKey);

        // 3. Custom wallpaper mode == 2 picks matching item or active item
        JSONObject customWp = new JSONObject();
        customWp.put("activeName", "山川湖海.png");
        customWp.put("settings", new JSONObject().put("mode", 2).put("name", "山川湖海.png"));
        customWp.put("items", new JSONArray()
                .put(new JSONObject().put("name", "a.png").put("modTime", 10L).put("size", 100L))
                .put(new JSONObject().put("name", "山川湖海.png").put("modTime", 25L).put("size", 2048L).put("active", true)));
        WallpaperDescriptor customDesc = KindleBoxApi.parseActiveWallpaperDescriptor(customWp, null);
        assertNotNull(customDesc);
        assertTrue(customDesc.path.startsWith("/api/wallpapers/file?name="));
        assertEquals("cus:山川湖海.png:25:2048", customDesc.versionKey);

        // 4. Recent book cover mode == 1
        JSONObject coverWp = new JSONObject();
        coverWp.put("settings", new JSONObject().put("mode", 1));
        JSONObject statusJson = new JSONObject().put("recentBook",
                new JSONObject().put("hasCover", true).put("coverFile", "book_123.jpg"));
        WallpaperDescriptor coverDesc = KindleBoxApi.parseActiveWallpaperDescriptor(coverWp, statusJson);
        assertNotNull(coverDesc);
        assertEquals("/api/shelf/cover?file=book_123.jpg", coverDesc.path);
        assertEquals("cov:book_123.jpg", coverDesc.versionKey);

        // 5. System screensaver mode == 0 returns null
        JSONObject sysWp = new JSONObject().put("settings", new JSONObject().put("mode", 0));
        assertNull(KindleBoxApi.parseActiveWallpaperDescriptor(sysWp, statusJson));
    }

    @Test
    public void testVersionFormatCompareAndSelfUpdateCheck() throws Exception {
        assertEquals("v3.0.0-bind7", DeviceModels.formatVersionTag("3.0.0-bind7"));
        assertEquals("v0.4.4", DeviceModels.formatVersionTag("V0.4.4"));
        assertEquals("", DeviceModels.formatVersionTag("none"));
        assertEquals("", DeviceModels.formatVersionTag(""));

        assertTrue(DeviceModels.compareSemver("3.0.0-bind7", "3.0.1") < 0);
        assertTrue(DeviceModels.compareSemver("v3.1.0", "3.0.9") > 0);
        assertEquals(0, DeviceModels.compareSemver("3.0.0", "v3.0.0"));

        JSONObject obj = new JSONObject()
                .put("ok", true)
                .put("currentVersion", "3.0.0")
                .put("latestVersion", "3.0.1")
                .put("hasUpdate", true)
                .put("downloadUrl", "https://example.com/legado-box.zip")
                .put("expectedSha256", "abc123")
                .put("message", "发现新版本");
        SelfUpdateCheckResult res = KindleBoxApi.parseSelfUpdateCheck(obj);
        assertTrue(res.ok);
        assertTrue(res.hasUpdate);
        assertEquals("3.0.0", res.currentVersion);
        assertEquals("3.0.1", res.latestVersion);
        assertEquals("https://example.com/legado-box.zip", res.downloadUrl);
        assertEquals("abc123", res.expectedSha256);
    }

    @Test
    public void testShellPaletteResolveAndWebSync() {
        assertEquals("kt6", KindleShellPalette.resolveProfileId("basic", "KT6", "Kindle 2024"));
        assertEquals("kt7", KindleShellPalette.resolveProfileId("basic2026", "KT7", "Kindle 2026"));
        assertEquals("pw5", KindleShellPalette.resolveProfileId("paperwhite", "PW5", "Paperwhite 5"));
        assertEquals("pw6", KindleShellPalette.resolveProfileId("paperwhite", "PW6", "Paperwhite 6"));
        assertEquals("oasis", KindleShellPalette.resolveProfileId("oasis", "KOA3", "Kindle Oasis"));
        assertEquals("scribe", KindleShellPalette.resolveProfileId("scribe", "KS", "Kindle Scribe"));

        ShellColor kt6Def = KindleShellPalette.resolveColor("kt6", "");
        assertEquals("matcha", kt6Def.id);
        ShellColor kt6Denim = KindleShellPalette.resolveColor("kt6", "denim");
        assertEquals("denim", kt6Denim.id);

        String webJson = "{\"byProfile\":{\"kt6\":{\"colorId\":\"black\",\"sheen\":{\"black\":24}}}}";
        assertEquals("black", KindleShellPalette.extractColorIdFromWebAppearanceJson(webJson, "kt6"));
        assertEquals("", KindleShellPalette.extractColorIdFromWebAppearanceJson(webJson, "pw5"));
        assertEquals("", KindleShellPalette.extractColorIdFromWebAppearanceJson("{\"byProfile\":{\"kt6\":{\"colorId\":\"unknown\"}}}", "kt6"));
    }

    @Test
    public void testResolveExpandedOnlineDeviceId() {
        assertEquals("", DeviceModels.resolveExpandedOnlineDeviceId(Collections.<DiscoveredDevice>emptyList(), "a", "b"));

        DiscoveredDevice d1 = new DiscoveredDevice();
        d1.deviceId = "kt6-01";
        DiscoveredDevice d2 = new DiscoveredDevice();
        d2.deviceId = "pw5-02";
        DiscoveredDevice d3 = new DiscoveredDevice();
        d3.deviceId = "oasis-03";
        List<DiscoveredDevice> list = Arrays.asList(d1, d2, d3);

        // 1. Default prioritized when preferredId is empty
        assertEquals("pw5-02", DeviceModels.resolveExpandedOnlineDeviceId(list, "", "pw5-02"));

        // 2. Explicit preferredId overrides default
        assertEquals("oasis-03", DeviceModels.resolveExpandedOnlineDeviceId(list, "oasis-03", "pw5-02"));

        // 3. Fallback to defaultId when preferredId is offline/absent
        assertEquals("pw5-02", DeviceModels.resolveExpandedOnlineDeviceId(list, "gone-99", "pw5-02"));

        // 4. Fallback to index 0 when neither preferredId nor defaultId is present
        assertEquals("kt6-01", DeviceModels.resolveExpandedOnlineDeviceId(list, "gone-99", "off-88"));
        assertEquals("kt6-01", DeviceModels.resolveExpandedOnlineDeviceId(list, "", ""));
    }

    @Test
    public void testResolveHubLightStateAndExpandedHubId() {
        assertEquals(HubLightState.SCANNING, DeviceModels.resolveHubLightState(true, 0, 0));
        assertEquals(HubLightState.SCANNING, DeviceModels.resolveHubLightState(true, 2, 1));
        assertEquals(HubLightState.ALL_ONLINE, DeviceModels.resolveHubLightState(false, 1, 0));
        assertEquals(HubLightState.ALL_ONLINE, DeviceModels.resolveHubLightState(false, 3, 0));
        assertEquals(HubLightState.PARTIAL_OFFLINE, DeviceModels.resolveHubLightState(false, 1, 1));
        assertEquals(HubLightState.PARTIAL_OFFLINE, DeviceModels.resolveHubLightState(false, 2, 1));
        assertEquals(HubLightState.ALL_OFFLINE, DeviceModels.resolveHubLightState(false, 0, 1));
        assertEquals(HubLightState.ALL_OFFLINE, DeviceModels.resolveHubLightState(false, 0, 3));
        assertEquals(HubLightState.EMPTY, DeviceModels.resolveHubLightState(false, 0, 0));

        List<String> ids = Arrays.asList("dev-a", "dev-b", "dev-c");
        assertEquals("", DeviceModels.resolveExpandedHubDeviceId(Collections.<String>emptyList(), "a", "b"));
        assertEquals("dev-b", DeviceModels.resolveExpandedHubDeviceId(ids, "", "dev-b"));
        assertEquals("dev-c", DeviceModels.resolveExpandedHubDeviceId(ids, "dev-c", "dev-b"));
        assertEquals("dev-b", DeviceModels.resolveExpandedHubDeviceId(ids, "missing", "dev-b"));
        assertEquals("dev-a", DeviceModels.resolveExpandedHubDeviceId(ids, "missing", "gone"));

        assertEquals("5.20.2", DeviceModels.formatFirmwareLabel("5.20.2"));
        assertEquals("5.20.2", DeviceModels.formatFirmwareLabel("Kindle 5.20.2"));
        assertEquals("5.18.2.1.1", DeviceModels.formatFirmwareLabel("Kindle 5.18.2.1.1"));
        assertEquals("", DeviceModels.formatFirmwareLabel("unknown"));
        assertEquals("", DeviceModels.formatFirmwareLabel(""));

        JSONObject peerObj = new JSONObject();
        try {
            peerObj.put("deviceId", "kt6-1");
            peerObj.put("deviceName", "Kindle2024");
            peerObj.put("firmware", "Kindle 5.20.2");
            peerObj.put("ip", "192.168.1.20");
            peerObj.put("port", 9527);
        } catch (Exception ignored) {
        }
        DiscoveredDevice parsedPeer = KindleBoxApi.parsePeerJson(peerObj, "192.168.1.20", 9527);
        assertEquals("Kindle 5.20.2", parsedPeer.firmware);
    }

    @Test
    public void testMarkdownRendererParsing() {
        String md = "# 更新说明\n\n"
                + "- 新增 **离线大卡** 与 `Markdown` 日志\n"
                + "  - 支持 ~~旧样式~~ 替换\n"
                + "1. 打开 [项目主页](https://example.com) 查看\n"
                + "> 注意先 *备份* 设备\n"
                + "---\n"
                + "```\nadb install -r app.apk\n```";

        List<MdBlock> blocks = MarkdownRenderer.parseDocument(md);
        assertEquals(7, blocks.size());
        assertEquals(BlockType.HEADING, blocks.get(0).type);
        assertEquals(1, blocks.get(0).level);
        assertEquals("更新说明", blocks.get(0).rawText);

        assertEquals(BlockType.BULLET, blocks.get(1).type);
        assertEquals(0, blocks.get(1).indentLevel);
        assertEquals(RunType.BOLD, blocks.get(1).runs.get(1).type);
        assertEquals("离线大卡", blocks.get(1).runs.get(1).text);
        assertEquals(RunType.CODE, blocks.get(1).runs.get(3).type);

        assertEquals(BlockType.BULLET, blocks.get(2).type);
        assertEquals(1, blocks.get(2).indentLevel);
        assertEquals(RunType.STRIKE, blocks.get(2).runs.get(1).type);

        assertEquals(BlockType.ORDERED, blocks.get(3).type);
        assertEquals("1. ", blocks.get(3).prefix);
        assertEquals(RunType.LINK, blocks.get(3).runs.get(1).type);
        assertEquals("https://example.com", blocks.get(3).runs.get(1).url);

        assertEquals(BlockType.QUOTE, blocks.get(4).type);
        assertEquals(RunType.ITALIC, blocks.get(4).runs.get(1).type);

        assertEquals(BlockType.RULE, blocks.get(5).type);
        assertEquals(BlockType.CODE_BLOCK, blocks.get(6).type);
        assertEquals("adb install -r app.apk", blocks.get(6).rawText);
    }

    @Test
    public void testFormatPhoneClientName() {
        assertEquals("Xiaomi 14", DeviceModels.formatPhoneClientName("Xiaomi 14", "xiaomi", "23127PN0CC"));
        assertEquals("Xiaomi 23127PN0CC", DeviceModels.formatPhoneClientName("", "xiaomi", "23127PN0CC"));
        assertEquals("Xiaomi 14 Pro", DeviceModels.formatPhoneClientName("unknown", "Xiaomi", "Xiaomi 14 Pro"));
        assertEquals("Pixel 8", DeviceModels.formatPhoneClientName("android", "", "Pixel 8"));
        assertEquals("Samsung", DeviceModels.formatPhoneClientName("", "Samsung", ""));
        assertEquals("Android", DeviceModels.formatPhoneClientName("", "", ""));
    }

    @Test
    public void testPreseedTrustGenerationAndConfigMerge() throws Exception {
        PreseedTrust trust = InstallPackageManager.generatePreseedTrust("Xiaomi 14", "and-key-1");
        assertTrue(trust.id.startsWith("cl-"));
        assertEquals(64, trust.rawToken.length());
        assertEquals(64, trust.tokenHash.length());
        assertEquals(trust.tokenHash, InstallPackageManager.sha256Hex(trust.rawToken.getBytes(StandardCharsets.UTF_8)));

        // Merge into empty config
        String cfg1 = InstallPackageManager.mergePreseedIntoConfigJson("", trust);
        JSONObject j1 = new JSONObject(cfg1);
        assertEquals(1, j1.getJSONArray("trustedClients").length());
        assertEquals("Xiaomi 14", j1.getJSONArray("trustedClients").getJSONObject(0).getString("name"));
        assertEquals(trust.tokenHash, j1.getJSONArray("trustedClients").getJSONObject(0).getString("tokenHash"));

        // Merge again with same clientKey -> preserves other fields and deduplicates
        String existing = "{\"deviceAlias\":\"书房 KT6\",\"requirePin\":true,\"trustedClients\":["
                + "{\"id\":\"cl-old\",\"name\":\"Old Name\",\"clientKey\":\"and-key-1\",\"tokenHash\":\"oldhash\",\"createdUnix\":100}"
                + ",{\"id\":\"cl-other\",\"name\":\"iPhone Safari\",\"clientKey\":\"\",\"tokenHash\":\"h2\",\"createdUnix\":200}"
                + "]}";
        PreseedTrust trust2 = InstallPackageManager.generatePreseedTrust("Xiaomi 14 Ultra", "and-key-1");
        String cfg2 = InstallPackageManager.mergePreseedIntoConfigJson(existing, trust2);
        JSONObject j2 = new JSONObject(cfg2);
        assertEquals("书房 KT6", j2.getString("deviceAlias"));
        assertTrue(j2.getBoolean("requirePin"));
        JSONArray clients = j2.getJSONArray("trustedClients");
        assertEquals(2, clients.length());
        assertEquals("cl-old", clients.getJSONObject(0).getString("id"));
        assertEquals("Xiaomi 14 Ultra", clients.getJSONObject(0).getString("name"));
        assertEquals(trust2.tokenHash, clients.getJSONObject(0).getString("tokenHash"));
    }

    @Test
    public void testZipValidationAndPosixTarBuild() throws Exception {
        ByteArrayOutputStream zipBos = new ByteArrayOutputStream();
        try (ZipOutputStream zos = new ZipOutputStream(zipBos)) {
            zos.putNextEntry(new ZipEntry("wrapper/legado-box/bin/legado-box"));
            zos.write(new byte[]{1, 2, 3, 4});
            zos.closeEntry();
            zos.putNextEntry(new ZipEntry("wrapper/legado-box/start.sh"));
            zos.write("#!/bin/sh\necho ok\n".getBytes(StandardCharsets.UTF_8));
            zos.closeEntry();
        }
        List<PackageEntry> entries = InstallPackageManager.extractValidatedEntries(
                new ByteArrayInputStream(zipBos.toByteArray()));
        assertEquals(2, entries.size());
        assertEquals("legado-box/bin/legado-box", entries.get(0).relativePath);
        assertEquals("legado-box/start.sh", entries.get(1).relativePath);
        assertTrue(entries.get(0).isExecutable());
        assertTrue(entries.get(1).isExecutable());

        // Tar ustar header validation
        byte[] tar = InstallPackageManager.buildPosixTar(entries);
        assertTrue(tar.length >= 2048);
        assertEquals(0, tar.length % 512);
        String nameInTar = new String(tar, 0, "legado-box/bin/legado-box".length(), StandardCharsets.US_ASCII);
        assertEquals("legado-box/bin/legado-box", nameInTar);
        String magic = new String(tar, 257, 5, StandardCharsets.US_ASCII);
        assertEquals("ustar", magic);

        // Bundled version JSON helper
        assertEquals("3.0.0-bind11", InstallPackageManager.parseBundledVersionJson("{\"version\":\"3.0.0-bind11\"}"));
        assertEquals("", InstallPackageManager.parseBundledVersionJson(""));
        assertEquals("", InstallPackageManager.parseBundledVersionJson("not-json"));

        // Unsafe traversal must fail
        ByteArrayOutputStream badBos = new ByteArrayOutputStream();
        try (ZipOutputStream zos = new ZipOutputStream(badBos)) {
            zos.putNextEntry(new ZipEntry("../evil.sh"));
            zos.write("x".getBytes(StandardCharsets.UTF_8));
            zos.closeEntry();
        }
        boolean threw = false;
        try {
            InstallPackageManager.extractValidatedEntries(new ByteArrayInputStream(badBos.toByteArray()));
        } catch (Exception expected) {
            threw = true;
        }
        assertTrue(threw);
    }

    @Test
    public void testMtpWireEncodingAndLanInstallerServer() throws Exception {
        byte[] enc = UsbMtpWriter.encodeMtpString("legado-box");
        assertEquals(1 + ("legado-box".length() + 1) * 2, enc.length);
        assertEquals("legado-box", UsbMtpWriter.decodeMtpString(enc, 0));
        assertEquals("", UsbMtpWriter.decodeMtpString(UsbMtpWriter.encodeMtpString(""), 0));

        byte[] info = UsbMtpWriter.buildObjectInfoPayload(0x10001, 0xFFFFFFFF, "config.json", 42, false);
        assertTrue(info.length > 55);
        assertEquals(0x3000, ByteBuffer.wrap(info, 4, 2).order(ByteOrder.LITTLE_ENDIAN).getShort() & 0xFFFF);
        assertEquals("config.json", UsbMtpWriter.decodeMtpString(info, 52));

        byte[] openCmd = UsbMtpWriter.buildOpenSessionCommand(1);
        assertEquals(16, openCmd.length);
        ByteBuffer openBb = ByteBuffer.wrap(openCmd).order(ByteOrder.LITTLE_ENDIAN);
        assertEquals(16, openBb.getInt());
        assertEquals(1, openBb.getShort() & 0xFFFF);
        assertEquals(0x1002, openBb.getShort() & 0xFFFF);
        assertEquals(0, openBb.getInt());
        assertEquals(1, openBb.getInt());

        List<PackageEntry> dummy = new ArrayList<>();
        dummy.add(new PackageEntry("legado-box/bin/legado-box", new byte[]{9, 8, 7}));
        dummy.add(new PackageEntry("legado-box/start.sh", "#!/bin/sh\n".getBytes(StandardCharsets.UTF_8)));
        byte[] tarBytes = InstallPackageManager.buildPosixTar(dummy);
        PreseedTrust trust = InstallPackageManager.generatePreseedTrust("Xiaomi 14", "and-k9");
        final List<String> stages = Collections.synchronizedList(new ArrayList<String>());

        LanInstallHttpServer srv = new LanInstallHttpServer(tarBytes, trust, "127.0.0.1", new LanInstallHttpServer.StageListener() {
            @Override
            public void onStageChanged(String stage) {
                stages.add(stage);
            }
        });
        int port = srv.start();
        try {
            String cmd = srv.buildShellCommand("127.0.0.1");
            assertEquals("curl -sL 127.0.0.1:" + port + "/i | sh", cmd);

            HttpURLConnection c1 = (HttpURLConnection) new URL("http://127.0.0.1:" + port + "/i").openConnection();
            assertEquals(200, c1.getResponseCode());
            String script = new String(InstallPackageManager.readAllLimited(c1.getInputStream(), 65536), StandardCharsets.UTF_8);
            assertTrue(script.contains("/pkg.tar"));
            assertTrue(script.contains("start.sh"));

            HttpURLConnection c2 = (HttpURLConnection) new URL("http://127.0.0.1:" + port + "/merge-cfg").openConnection();
            c2.setRequestMethod("POST");
            c2.setDoOutput(true);
            try (OutputStream os = c2.getOutputStream()) {
                os.write("{\"deviceAlias\":\"MyKT6\"}".getBytes(StandardCharsets.UTF_8));
            }
            assertEquals(200, c2.getResponseCode());
            String merged = new String(InstallPackageManager.readAllLimited(c2.getInputStream(), 65536), StandardCharsets.UTF_8);
            JSONObject mj = new JSONObject(merged);
            assertEquals("MyKT6", mj.getString("deviceAlias"));
            assertEquals(trust.tokenHash, mj.getJSONArray("trustedClients").getJSONObject(0).getString("tokenHash"));

            HttpURLConnection c3 = (HttpURLConnection) new URL("http://127.0.0.1:" + port + "/p?s=done").openConnection();
            assertEquals(200, c3.getResponseCode());
            try (InputStream is = c3.getInputStream()) {
                InstallPackageManager.readAllLimited(is, 1024);
            }
            assertTrue(stages.contains("script"));
            assertTrue(stages.contains("done"));
        } finally {
            srv.stop();
        }
    }

    @Test
    public void testKindleInstallStagePresets() {
        List<KindleInstallStageView.KindlePreset> presets = KindleInstallStageView.PRESETS;
        assertTrue(presets.size() >= 10);
        for (KindleInstallStageView.KindlePreset p : presets) {
            assertFalse(p.label.trim().isEmpty());
            String prof = KindleShellPalette.resolveProfileId(p.family, p.modelCode, "");
            ShellColor sc = KindleShellPalette.resolveColor(prof, p.colorId);
            assertEquals(p.colorId, sc.id);
        }
        java.util.Random rng = new java.util.Random(42L);
        int cur = 0;
        for (int i = 0; i < 50; i++) {
            int nxt = KindleInstallStageView.pickNextPresetIndex(cur, presets.size(), rng);
            assertTrue(nxt >= 0 && nxt < presets.size());
            assertTrue(nxt != cur);
            cur = nxt;
        }
        int exA = 0;
        int exB = 1;
        for (int i = 0; i < 60; i++) {
            int distinct = KindleInstallStageView.pickDistinctPresetIndex(exA, exB, presets.size(), rng);
            assertTrue(distinct >= 0 && distinct < presets.size());
            assertTrue(distinct != exA && distinct != exB);
            exA = exB;
            exB = distinct;
        }
        assertEquals(0, KindleInstallStageView.pickDistinctPresetIndex(0, 1, 1, rng));
        assertEquals(1, KindleInstallStageView.pickDistinctPresetIndex(1, 0, 2, rng));
        assertEquals(0, KindleInstallStageView.pickDistinctPresetIndex(0, 1, 2, rng));
    }

    @Test
    public void testKindlePortalTransitionGeometry() {
        float rw = 1080f;
        float rh = 2400f;
        float al = 200f;
        float at = 600f;
        float ar = 400f;
        float ab = 880f;
        float rad = 18f;

        PortalFrame f0 = KindlePortalTransition.computePortalFrame(rw, rh, al, at, ar, ab, rad, 0f);
        assertEquals(al, f0.rectLeft, 0.01f);
        assertEquals(at, f0.rectTop, 0.01f);
        assertEquals(ar, f0.rectRight, 0.01f);
        assertEquals(ab, f0.rectBottom, 0.01f);
        assertEquals(rad, f0.visualCornerRadius, 0.01f);
        assertEquals((ar - al) / rw, f0.scale, 0.0001f);
        assertEquals(rad, f0.outlineRadius * f0.scale, 0.05f);

        PortalFrame fMid = KindlePortalTransition.computePortalFrame(rw, rh, al, at, ar, ab, rad, 0.5f);
        assertTrue(fMid.rectLeft < al && fMid.rectLeft > 0f);
        assertTrue(fMid.rectRight > ar && fMid.rectRight < rw);
        assertTrue(fMid.scale > f0.scale && fMid.scale < 1f);
        assertTrue(fMid.outlineLeft >= 0f && fMid.outlineRight <= rw);
        assertTrue(fMid.outlineTop >= 0f && fMid.outlineBottom <= rh);

        PortalFrame f1 = KindlePortalTransition.computePortalFrame(rw, rh, al, at, ar, ab, rad, 1f);
        assertEquals(0f, f1.rectLeft, 0.01f);
        assertEquals(0f, f1.rectTop, 0.01f);
        assertEquals(rw, f1.rectRight, 0.01f);
        assertEquals(rh, f1.rectBottom, 0.01f);
        assertEquals(0f, f1.visualCornerRadius, 0.01f);
        assertEquals(1f, f1.scale, 0.0001f);
        assertEquals(0f, f1.translationX, 0.01f);
        assertEquals(0f, f1.translationY, 0.01f);
        assertEquals(0f, f1.outlineLeft, 0.01f);
        assertEquals(0f, f1.outlineTop, 0.01f);
        assertEquals(rw, f1.outlineRight, 0.01f);
        assertEquals(rh, f1.outlineBottom, 0.01f);

        assertEquals(1.0f, KindlePortalTransition.computeHubScale(0f), 0.0001f);
        assertEquals(1.16f, KindlePortalTransition.computeHubScale(1f), 0.0001f);
        assertEquals(1.0f, KindlePortalTransition.computeHubAlpha(0f), 0.0001f);
        assertEquals(0.0f, KindlePortalTransition.computeHubAlpha(1f), 0.0001f);
    }

    @Test
    public void testPullToRefreshLogic() {
        assertEquals(0f, PullToRefreshLayout.computeDampedPull(0f, 112f), 0.01f);
        assertEquals(0f, PullToRefreshLayout.computeDampedPull(-20f, 112f), 0.01f);
        assertEquals(48f, PullToRefreshLayout.computeDampedPull(100f, 112f), 0.01f);
        assertEquals(112f, PullToRefreshLayout.computeDampedPull(500f, 112f), 0.01f);

        assertEquals(PullState.IDLE, PullToRefreshLayout.resolvePullState(0f, 62f, false));
        assertEquals(PullState.PULLING, PullToRefreshLayout.resolvePullState(30f, 62f, false));
        assertEquals(PullState.READY, PullToRefreshLayout.resolvePullState(62f, 62f, false));
        assertEquals(PullState.REFRESHING, PullToRefreshLayout.resolvePullState(0f, 62f, true));

        assertEquals(6, PullToRefreshLayout.KINDLE_VARIANT_COUNT);
        assertEquals(1, PullToRefreshLayout.nextVariantIndex(0));
        assertEquals(5, PullToRefreshLayout.nextVariantIndex(4));
        assertEquals(0, PullToRefreshLayout.nextVariantIndex(5));
        assertEquals(0, PullToRefreshLayout.nextVariantIndex(-1));
    }

    @Test
    public void testIsDeviceReachable() throws Exception {
        final java.net.ServerSocket server = new java.net.ServerSocket(0, 5, java.net.InetAddress.getByName("127.0.0.1"));
        final int port = server.getLocalPort();
        final java.util.concurrent.atomic.AtomicReference<String> health = new java.util.concurrent.atomic.AtomicReference<>(
                "{\"ok\":true,\"deviceId\":\"kl-probe-1\"}");
        final java.util.concurrent.atomic.AtomicInteger infoCalls = new java.util.concurrent.atomic.AtomicInteger();
        Thread t = new Thread(new Runnable() {
            @Override
            public void run() {
                while (!server.isClosed()) {
                    try (java.net.Socket c = server.accept()) {
                        java.io.BufferedReader br = new java.io.BufferedReader(
                                new java.io.InputStreamReader(c.getInputStream(), StandardCharsets.UTF_8));
                        String request = br.readLine();
                        String line;
                        while ((line = br.readLine()) != null && !line.isEmpty()) { }
                        String json;
                        if (request.startsWith("GET /api/health ")) {
                            json = health.get();
                        } else {
                            if (request.startsWith("GET /api/sync/info ")) infoCalls.incrementAndGet();
                            json = "{\"deviceId\":\"kl-probe-1\",\"requirePin\":false,\"port\":" + port + "}";
                        }
                        byte[] body = json.getBytes(StandardCharsets.UTF_8);
                        String head = "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: "
                                + body.length + "\r\nConnection: close\r\n\r\n";
                        OutputStream os = c.getOutputStream();
                        os.write(head.getBytes(StandardCharsets.UTF_8));
                        os.write(body);
                        os.flush();
                    } catch (Exception ignored) {
                    }
                }
            }
        });
        t.setDaemon(true);
        t.start();
        try {
            assertTrue(KindleBoxApi.isDeviceReachable("127.0.0.1", port, "kl-probe-1", 1500));
            assertFalse(KindleBoxApi.isDeviceReachable("127.0.0.1", port, "kl-other-2", 1500));
            assertEquals(0, infoCalls.get());
            // A mismatch is final, even when a subsequent info response would match.
            health.set("{\"ok\":true,\"deviceId\":\"kl-other-2\"}");
            assertFalse(KindleBoxApi.isDeviceReachable("127.0.0.1", port, "kl-probe-1", 1500));
            assertEquals(0, infoCalls.get());
            health.set("{\"ok\":true}");
            assertTrue(KindleBoxApi.isDeviceReachable("127.0.0.1", port, "", 1500));
            assertEquals(0, infoCalls.get());
            assertTrue(KindleBoxApi.isDeviceReachable("127.0.0.1", port, "kl-probe-1", 1500));
            assertFalse(KindleBoxApi.isDeviceReachable("127.0.0.1", port, "kl-other-2", 1500));
            assertEquals(2, infoCalls.get());
            health.set("{\"ok\":false}");
            assertTrue(KindleBoxApi.isDeviceReachable("127.0.0.1", port, "kl-probe-1", 1500));
            assertEquals(3, infoCalls.get());
            DiscoveredDevice target = new DiscoveredDevice();
            target.ip = "127.0.0.1";
            target.port = port;
            target.deviceId = "kl-other-2";
            assertFalse(KindleBoxApi.checkAuth(target, "", "", "").reachable);
            target.deviceId = "kl-probe-1";
            assertTrue(KindleBoxApi.checkAuth(target, "", "", "").reachable);
        } finally {
            server.close();
            t.join(2000L);
        }
        assertFalse(KindleBoxApi.isDeviceReachable("127.0.0.1", port, "kl-probe-1", 500));
    }

    @Test
    public void testKindle3DTurntableOrbitAndClosedLoop() {
        float[] m = new float[9];

        // 1. Front drag right (yaw = +15, pitch = 0): front center (0, 0, -1) moves toward +X (-r02 > 0)
        Kindle3DInspectView.turntableToMatrix3(15f, 0f, m);
        assertTrue(-m[2] > 0.2f);
        assertTrue(m[8] > 0.9f); // front visible

        // 2. Front drag down (yaw = 0, pitch = +15): front center (0, 0, -1) moves toward +Y (-r12 > 0)
        Kindle3DInspectView.turntableToMatrix3(0f, 15f, m);
        assertTrue(-m[5] > 0.2f);

        // 3. Back (180 deg horizontal flip): back visible (r22 == -1), upright (r11 == 1), zero Z-roll (r01 == 0)
        Kindle3DInspectView.turntableToMatrix3(180f, 0f, m);
        assertEquals(-1f, m[8], 1e-4f);
        assertEquals(1f, m[4], 1e-4f);
        assertEquals(0f, m[1], 1e-4f);

        // 4. Drag right on back (yaw = 195, pitch = 0): visible back center (0, 0, +1) moves toward +X (r02 > 0)
        Kindle3DInspectView.turntableToMatrix3(195f, 0f, m);
        assertTrue(m[2] > 0.2f);

        // 5. Drag down on back (yaw = 180, pitch = +15): visible back center (0, 0, +1) moves toward +Y (r12 > 0)
        Kindle3DInspectView.turntableToMatrix3(180f, 15f, m);
        assertTrue(m[5] > 0.2f);

        // 6. Drag up on back (yaw = 180, pitch = -30): bottom USB-C edge visible (r21 < -0.4)
        Kindle3DInspectView.turntableToMatrix3(180f, -30f, m);
        assertTrue(m[7] < -0.4f);

        // 7. Closed loop (+60 yaw, -45 pitch, -60 yaw, +45 pitch) returns to exact identity
        float yaw = 0f;
        float pitch = 0f;
        yaw += 60f;
        pitch = Kindle3DInspectView.clampPitch(pitch - 45f);
        yaw -= 60f;
        pitch = Kindle3DInspectView.clampPitch(pitch + 45f);
        Kindle3DInspectView.turntableToMatrix3(yaw, pitch, m);
        assertEquals(1f, m[0], 1e-4f);
        assertEquals(1f, m[4], 1e-4f);
        assertEquals(1f, m[8], 1e-4f);
        assertEquals(0f, m[1], 1e-4f);

        // 8. Pitch clamping and angle normalization
        assertEquals(75f, Kindle3DInspectView.clampPitch(120f), 1e-4f);
        assertEquals(-75f, Kindle3DInspectView.clampPitch(-120f), 1e-4f);
        assertEquals(-10f, Kindle3DInspectView.normalizeAngleDeg(350f), 1e-4f);
    }

    @Test
    public void testParseBatteryFieldsInDiscovery() {
        String withBattery = "{"
                + "\"magic\":\"KINDLE_DROP_HERE\","
                + "\"nonce\":\"n1\","
                + "\"deviceId\":\"kl-bat-1\","
                + "\"port\":9527,"
                + "\"batteryLevel\":86,"
                + "\"batteryCharging\":true"
                + "}";
        DiscoveredDevice d1 = LanDiscoveryEngine.parseUdpReply(withBattery, "192.168.1.20", "n1");
        assertNotNull(d1);
        assertEquals(86, d1.batteryLevel);
        assertTrue(d1.batteryCharging);
        assertTrue(d1.batteryFromDiscovery);

        String zeroBattery = "{"
                + "\"magic\":\"KINDLE_DROP_HERE\","
                + "\"nonce\":\"n2\","
                + "\"deviceId\":\"kl-bat-2\","
                + "\"port\":9527,"
                + "\"batteryLevel\":0,"
                + "\"batteryCharging\":false"
                + "}";
        DiscoveredDevice d2 = LanDiscoveryEngine.parseUdpReply(zeroBattery, "192.168.1.21", "n2");
        assertNotNull(d2);
        assertEquals(0, d2.batteryLevel);
        assertFalse(d2.batteryCharging);
        assertTrue(d2.batteryFromDiscovery);

        String legacy = "{"
                + "\"magic\":\"KINDLE_DROP_HERE\","
                + "\"nonce\":\"n3\","
                + "\"deviceId\":\"kl-bat-3\","
                + "\"port\":9527"
                + "}";
        DiscoveredDevice d3 = LanDiscoveryEngine.parseUdpReply(legacy, "192.168.1.22", "n3");
        assertNotNull(d3);
        assertEquals(-1, d3.batteryLevel);
        assertFalse(d3.batteryCharging);
        assertFalse(d3.batteryFromDiscovery);
    }

    @Test
    public void testPercentEncodedDownloadOnOlderAndroid() {
        DecodedDataUrl text = WebDownloadHelper.decodeDataUrl("data:text/plain,%E4%B8%AD%E6%96%87%20%2B%0A");
        assertEquals("中文 +\n", new String(text.bytes, StandardCharsets.UTF_8));
        assertEquals("中文.txt", WebDownloadHelper.extractFileName(
                "https://example.test/%E4%B8%AD%E6%96%87.txt", "", "text/plain"));
        assertEquals("bad%ZZ.txt", WebDownloadHelper.extractFileName(
                "https://example.test/bad%ZZ.txt", "", "text/plain"));
    }

    @Test
    public void testWebDownloadHelperExtractsNamesAndDecodesDataUrls() {
        assertEquals(
                "kindle-screenshot-20261211.png",
                WebDownloadHelper.extractFileName(
                        "blob:http://192.168.1.50:9527/1234-5678",
                        "attachment; filename=\"kindle-screenshot-20261211.png\"",
                        "image/png"));
        assertEquals(
                "中文截图.png",
                WebDownloadHelper.extractFileName(
                        "blob:http://192.168.1.50:9527/abcd",
                        "attachment; filename*=UTF-8''%E4%B8%AD%E6%96%87%E6%88%AA%E5%9B%BE.png",
                        "image/png"));
        String blobFallback = WebDownloadHelper.extractFileName(
                "blob:http://192.168.1.50:9527/1234-5678", "", "image/png");
        assertTrue(blobFallback.startsWith("kindle-screenshot-") && blobFallback.endsWith(".png"));

        assertTrue(WebDownloadHelper.isImageDownload("shot.png", "application/octet-stream"));
        assertFalse(WebDownloadHelper.isImageDownload("reading.json", "application/json"));
        assertEquals("image/png", WebDownloadHelper.normalizeMimeType("shot.png", "application/octet-stream"));

        DecodedDataUrl png = WebDownloadHelper.decodeDataUrl("data:image/png;base64,iVBORw0KGgo=");
        assertEquals("image/png", png.mimeType);
        assertEquals(8, png.bytes.length);

        DecodedDataUrl json = WebDownloadHelper.decodeDataUrl("data:application/json;base64,eyJvayI6dHJ1ZX0=");
        assertEquals("application/json", json.mimeType);
        assertEquals("{\"ok\":true}", new String(json.bytes, StandardCharsets.UTF_8));

        boolean threw = false;
        try {
            WebDownloadHelper.decodeDataUrl("blob:http://192.168.1.50:9527/bad");
        } catch (IllegalArgumentException expected) {
            threw = true;
        }
        assertTrue(threw);
    }

    @Test
    public void testAppSelfUpdateParsingAndCacheWindow() {
        assertEquals("1.0.2", AppSelfUpdateManager.extractAndroidVersionFromAssetName("legado-box-android-v1.0.2.apk"));
        assertEquals("1.0.2-r1", AppSelfUpdateManager.extractAndroidVersionFromAssetName("legado-box-android-v1.0.2-r1.apk"));
        assertEquals("", AppSelfUpdateManager.extractAndroidVersionFromAssetName("legado-box-kindle-v4.0.1.zip"));
        assertEquals("1.0.2", AppSelfUpdateManager.extractAndroidVersionFromTag("android-v1.0.2"));
        assertEquals("", AppSelfUpdateManager.extractAndroidVersionFromTag("v4.0.1"));

        assertTrue(AppSelfUpdateManager.isAllowedUpdateUrl("https://github.com/legadobox/releases/releases.atom"));
        assertTrue(AppSelfUpdateManager.isAllowedUpdateUrl("https://raw.githubusercontent.com/legadobox/releases/main/android-latest.json"));
        assertTrue(AppSelfUpdateManager.isAllowedUpdateUrl("https://edgeone.gh-proxy.org/https://raw.githubusercontent.com/legadobox/releases/main/android-latest.json"));
        assertTrue(AppSelfUpdateManager.isAllowedUpdateUrl("https://edgeone.gh-proxy.org/https://github.com/a/b.apk"));
        assertTrue(AppSelfUpdateManager.isAllowedUpdateUrl("https://objects.githubusercontent.com/pkg.apk"));
        assertTrue(AppSelfUpdateManager.isAllowedUpdateUrl("https://cnb.cool/legadobox-jun3chou/legadobox-releases/-/releases/download/android-v1.0.4/legado-box-android-v1.0.4.apk"));
        assertTrue(AppSelfUpdateManager.isAllowedUpdateUrl("https://asset.cnb.cool/assets/t/abc"));
        assertFalse(AppSelfUpdateManager.isAllowedUpdateUrl("http://cnb.cool/legadobox-jun3chou/legadobox-releases/-/releases"));
        assertFalse(AppSelfUpdateManager.isAllowedUpdateUrl("http://evil.example.com/a.apk"));
        assertFalse(AppSelfUpdateManager.isAllowedUpdateUrl("https://evil.example.com/a.apk"));

        // Version comparison ignores test suffixes (-r1 / -main-r11) to match Kindle-side behavior.
        assertFalse(AppSelfUpdateManager.isNewerVersion("1.0.2-r1", "1.0.2"));
        assertFalse(AppSelfUpdateManager.isNewerVersion("2.2.0-main-r11", "2.2.0"));
        assertTrue(AppSelfUpdateManager.isNewerVersion("2.2.0-main-r11", "2.2.1"));
        assertFalse(AppSelfUpdateManager.isNewerVersion("1.0.2", "1.0.2"));
        assertFalse(AppSelfUpdateManager.isNewerVersion("1.0.2", "1.0.2-r1"));
        assertTrue(AppSelfUpdateManager.isNewerVersion("1.0.1", "1.0.2"));
        assertTrue(AppSelfUpdateManager.isNewerVersion("1.0.2", "1.0.3"));

        // Manifest JSON parsing
        String manifestJson = "{"
                + "\"version\":\"1.0.2\","
                + "\"assetName\":\"legado-box-android-v1.0.2.apk\","
                + "\"assetSize\":5298815,"
                + "\"sha256\":\"CE793FB5040E15529EDC655257AE9187DA14E8CDEFA39F5AAE1A7FDB664B3470\","
                + "\"downloadUrl\":\"https://github.com/legadobox/releases/releases/download/android-v1.0.2/legado-box-android-v1.0.2.apk\","
                + "\"releasePageUrl\":\"https://github.com/legadobox/releases/releases/tag/android-v1.0.2\","
                + "\"publishedAt\":\"2026-12-11T13:12:51Z\","
                + "\"releaseNotes\":\"- 新增自更新\""
                + "}";
        AppUpdateCheckResult mTest = AppSelfUpdateManager.parseManifestJson(manifestJson, "1.0.2-r1");
        assertTrue(mTest.ok);
        assertFalse(mTest.hasUpdate);
        assertEquals("1.0.2", mTest.latestVersion);
        assertEquals("ce793fb5040e15529edc655257ae9187da14e8cdefa39f5aae1a7fdb664b3470", mTest.expectedSha256);
        assertEquals(5298815L, mTest.assetSize);

        AppUpdateCheckResult mPrevTest = AppSelfUpdateManager.parseManifestJson(manifestJson, "1.0.1-r1");
        assertTrue(mPrevTest.ok);
        assertTrue(mPrevTest.hasUpdate);

        AppUpdateCheckResult mSame = AppSelfUpdateManager.parseManifestJson(manifestJson, "1.0.2");
        assertTrue(mSame.ok);
        assertFalse(mSame.hasUpdate);

        AppUpdateCheckResult mBadUrl = AppSelfUpdateManager.parseManifestJson(
                "{\"version\":\"1.0.3\",\"downloadUrl\":\"https://evil.example.com/a.apk\"}", "1.0.2");
        assertFalse(mBadUrl.ok);

        // 24h cache and 1h cooldown checks
        long now = 1_700_000_000_000L;
        assertFalse(AppSelfUpdateManager.shouldAutoCheck(now, now - 60_000L, now - 60_000L, "1.0.1", "1.0.1"));
        assertTrue(AppSelfUpdateManager.shouldAutoCheck(now, now - AppSelfUpdateManager.AUTO_CHECK_INTERVAL_MS - 1L, now - AppSelfUpdateManager.AUTO_RETRY_COOLDOWN_MS - 1L, "1.0.1", "1.0.1"));
        assertFalse(AppSelfUpdateManager.shouldAutoCheck(now, 0L, now - 60_000L, "1.0.1", "1.0.1"));
        assertTrue(AppSelfUpdateManager.shouldAutoCheck(now, 0L, now - AppSelfUpdateManager.AUTO_RETRY_COOLDOWN_MS - 1L, "1.0.1", "1.0.1"));
        // Version upgrade invalidates cache immediately
        assertTrue(AppSelfUpdateManager.shouldAutoCheck(now, now - 10_000L, now - 10_000L, "1.0.1", "1.0.2"));

        // Releases API JSON: ignores draft, ignores Box zip, extracts Android APK version without using Box tag v4.0.1
        String apiJson = "["
                + "{\"tag_name\":\"v4.0.1\",\"draft\":false,\"body\":\"Box update\",\"assets\":["
                + "  {\"name\":\"legado-box-kindle-v4.0.1.zip\",\"size\":4600000,\"browser_download_url\":\"https://github.com/legadobox/releases/releases/download/v4.0.1/legado-box-kindle-v4.0.1.zip\"}"
                + "]},"
                + "{\"tag_name\":\"android-v1.0.3\",\"draft\":true,\"body\":\"Draft\",\"assets\":["
                + "  {\"name\":\"legado-box-android-v1.0.3.apk\",\"size\":5200000,\"browser_download_url\":\"https://github.com/legadobox/releases/releases/download/android-v1.0.3/legado-box-android-v1.0.3.apk\"}"
                + "]},"
                + "{\"tag_name\":\"android-v1.0.2\",\"draft\":false,\"body\":\"- 新增自更新\",\"published_at\":\"2026-12-11T12:00:00Z\",\"html_url\":\"https://github.com/legadobox/releases/releases/tag/android-v1.0.2\",\"assets\":["
                + "  {\"name\":\"legado-box-android-v1.0.2.apk\",\"size\":5284743,\"digest\":\"sha256:AABBCC\",\"browser_download_url\":\"https://github.com/legadobox/releases/releases/download/android-v1.0.2/legado-box-android-v1.0.2.apk\"}"
                + "]}"
                + "]";
        AppUpdateCheckResult up = AppSelfUpdateManager.parseReleasesApiJson(apiJson, "1.0.1");
        assertTrue(up.ok);
        assertTrue(up.hasUpdate);
        assertEquals("1.0.2", up.latestVersion);
        assertEquals("aabbcc", up.expectedSha256);
        assertEquals("legado-box-android-v1.0.2.apk", up.assetName);

        AppUpdateCheckResult same = AppSelfUpdateManager.parseReleasesApiJson(apiJson, "1.0.2");
        assertTrue(same.ok);
        assertFalse(same.hasUpdate);

        // CNB releases JSON: hash_algo/hash_value sha256 extraction & CNB releasePageUrl fallback
        String cnbSha = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef";
        String cnbJson = "[{\"tag_name\":\"android-v1.0.5\",\"draft\":false,\"body\":\"CNB\",\"published_at\":\"2026-12-13T03:00:00Z\",\"assets\":["
                + "  {\"name\":\"legado-box-android-v1.0.5.apk\",\"size\":5300000,\"hash_algo\":\"sha256\",\"hash_value\":\"" + cnbSha + "\",\"browser_download_url\":\"https://cnb.cool/legadobox-jun3chou/legadobox-releases/-/releases/download/android-v1.0.5/legado-box-android-v1.0.5.apk\"}"
                + "]}]";
        AppUpdateCheckResult cnbUp = AppSelfUpdateManager.parseReleasesApiJson(cnbJson, "1.0.4");
        assertTrue(cnbUp.ok);
        assertTrue(cnbUp.hasUpdate);
        assertEquals("1.0.5", cnbUp.latestVersion);
        assertEquals(cnbSha, cnbUp.expectedSha256);
        assertEquals("https://cnb.cool/legadobox-jun3chou/legadobox-releases/-/releases/tag/android-v1.0.5", cnbUp.releasePageUrl);

        // No Android release yet -> ok=true, hasUpdate=false
        String boxOnlyJson = "[{\"tag_name\":\"v4.0.1\",\"draft\":false,\"assets\":[{\"name\":\"legado-box-kindle-v4.0.1.zip\",\"browser_download_url\":\"https://github.com/a/b.zip\"}]}]";
        AppUpdateCheckResult none = AppSelfUpdateManager.parseReleasesApiJson(boxOnlyJson, "1.0.1");
        assertTrue(none.ok);
        assertFalse(none.hasUpdate);

        // Atom parsing & HTML cleanup
        String atom = "<feed>"
                + "<entry><updated>2026-12-11T10:00:00Z</updated><link rel=\"alternate\" href=\"https://github.com/legadobox/releases/releases/tag/v4.0.1\"/><content>Box</content></entry>"
                + "<entry><updated>2026-12-11T12:00:00Z</updated><link rel=\"alternate\" href=\"https://github.com/legadobox/releases/releases/tag/android-v1.0.2\"/><content>&lt;ul&gt;&lt;li&gt;新增 &lt;strong&gt;自更新&lt;/strong&gt;&lt;/li&gt;&lt;/ul&gt;</content></entry>"
                + "</feed>";
        List<AtomReleaseCandidate> cands = AppSelfUpdateManager.parseAtomCandidates(atom);
        assertEquals(1, cands.size());
        assertEquals("1.0.2", cands.get(0).version);
        assertEquals("- 新增 **自更新**", cands.get(0).releaseNotes);
    }

    @Test
    public void testKindle3DRearProfileResolution() {
        RearProfile pw1 = Kindle3DInspectView.resolveRearProfile("paperwhite", "PW1", "Kindle Paperwhite 1", "");
        assertEquals(RearBranding.KINDLE_LEGACY, pw1.branding);
        assertEquals(PortType.MICRO_USB, pw1.portType);
        assertTrue(pw1.hasClassicRegulatoryEtch);

        RearProfile kt = Kindle3DInspectView.resolveRearProfile("basic", "KT", "Kindle Touch", "");
        assertEquals(RearBranding.KINDLE_LEGACY, kt.branding);
        assertEquals(PortType.MICRO_USB, kt.portType);

        for (String code : Arrays.asList("PW2", "PW3", "PW4", "KT2", "KT3")) {
            RearProfile p = Kindle3DInspectView.resolveRearProfile("", code, "", "");
            assertEquals(code, RearBranding.AMAZON_SMILE, p.branding);
            assertEquals(code, PortType.MICRO_USB, p.portType);
            assertTrue(code, p.hasClassicRegulatoryEtch);
        }

        RearProfile kv = Kindle3DInspectView.resolveRearProfile("voyage", "KV", "Kindle Voyage", "v_black");
        assertEquals(RearBranding.AMAZON_SMILE, kv.branding);
        assertEquals(RearArchitecture.VOYAGE_FACETED, kv.architecture);
        assertEquals(RearFinish.MAGNESIUM_FACETED, kv.finish);
        assertEquals(PortType.MICRO_USB, kv.portType);
        assertEquals(PowerLocation.REAR_UPPER_LEFT, kv.powerLocation);
        assertTrue(kv.hasClassicRegulatoryEtch);

        RearProfile koa1 = Kindle3DInspectView.resolveRearProfile("oasis", "KOA1", "Kindle Oasis 1", "o_graphite");
        assertEquals(RearBranding.AMAZON_SMILE, koa1.branding);
        assertEquals(RearArchitecture.OASIS_WEDGE, koa1.architecture);
        assertTrue(koa1.hasOasisPogoPins);
        assertEquals(PowerLocation.TOP_GRIP, koa1.powerLocation);
        assertEquals(PortType.MICRO_USB, koa1.portType);

        RearProfile koa3 = Kindle3DInspectView.resolveRearProfile("oasis", "KOA3", "Kindle Oasis 3", "o_champagne");
        assertEquals(RearBranding.AMAZON_SMILE, koa3.branding);
        assertEquals(RearArchitecture.OASIS_WEDGE, koa3.architecture);
        assertEquals(RearFinish.METALLIC_ANODIZED, koa3.finish);
        assertFalse(koa3.hasOasisPogoPins);
        assertEquals(PowerLocation.TOP_GRIP, koa3.powerLocation);
        assertEquals(PortType.MICRO_USB, koa3.portType);

        RearProfile kt4 = Kindle3DInspectView.resolveRearProfile("basic", "KT4", "Kindle 青春版 (10代)", "");
        assertEquals(RearBranding.SMILE_ONLY, kt4.branding);
        assertEquals(PortType.MICRO_USB, kt4.portType);
        assertTrue(kt4.hasClassicRegulatoryEtch);

        RearProfile kt6 = Kindle3DInspectView.resolveRearProfile("basic", "KT6", "Kindle 青春版 (2024)", "matcha");
        assertEquals(RearBranding.SMILE_ONLY, kt6.branding);
        assertEquals(RearFinish.MATTE_SOFT_TOUCH, kt6.finish);
        assertEquals(PortType.USB_C, kt6.portType);
        assertFalse(kt6.hasClassicRegulatoryEtch);

        RearProfile pw5 = Kindle3DInspectView.resolveRearProfile("paperwhite", "PW5", "Kindle Paperwhite 5", "agave");
        assertEquals(RearBranding.SMILE_ONLY, pw5.branding);
        assertEquals(RearFinish.MATTE_SOFT_TOUCH, pw5.finish);
        assertEquals(PortType.USB_C, pw5.portType);

        RearProfile pw6 = Kindle3DInspectView.resolveRearProfile("paperwhite", "PW6", "Kindle Paperwhite 6", "m_jade");
        assertEquals(RearBranding.SMILE_ONLY, pw6.branding);
        assertEquals(RearFinish.METALLIC_ANODIZED, pw6.finish);
        assertEquals(PortType.USB_C, pw6.portType);

        RearProfile kcs = Kindle3DInspectView.resolveRearProfile("colorsoft", "KCS", "Kindle Colorsoft", "m_black");
        assertEquals(RearBranding.SMILE_IRIDESCENT, kcs.branding);
        assertEquals(PortType.USB_C, kcs.portType);

        RearProfile ks1 = Kindle3DInspectView.resolveRearProfile("scribe", "KS", "Kindle Scribe", "s_tungsten");
        assertEquals(RearBranding.SMILE_ONLY, ks1.branding);
        assertEquals(RearArchitecture.SCRIBE_FLAT_FEET, ks1.architecture);
        assertTrue(ks1.hasCornerFeet);
        assertEquals(PowerLocation.LEFT_SPINE, ks1.powerLocation);
        assertEquals(PortType.USB_C, ks1.portType);

        RearProfile kscs = Kindle3DInspectView.resolveRearProfile("scribe", "KSCS", "Kindle Scribe Colorsoft", "s_jade_white");
        assertEquals(RearBranding.SMILE_IRIDESCENT, kscs.branding);
        assertEquals(RearArchitecture.SCRIBE_FLAT_FEET, kscs.architecture);
        assertFalse(kscs.hasCornerFeet);
        assertEquals(PowerLocation.LEFT_SPINE, kscs.powerLocation);
        assertEquals(PortType.USB_C, kscs.portType);

        RearProfile kt7Metal = Kindle3DInspectView.resolveRearProfile("basic", "KT7", "Kindle 青春版 (2026)", "alpine_sky");
        assertEquals(RearBranding.KINDLE_MODERN, kt7Metal.branding);
        assertEquals(RearArchitecture.REPAIRABLE_SEAM, kt7Metal.architecture);
        assertEquals(RearFinish.METALLIC_ANODIZED, kt7Metal.finish);
        assertEquals(PowerLocation.RIGHT_UPPER_SIDE, kt7Metal.powerLocation);
        assertEquals(PortType.USB_C, kt7Metal.portType);

        RearProfile kt7Matte = Kindle3DInspectView.resolveRearProfile("basic2026", "KT7", "Kindle 青春版 (2026)", "ube");
        assertEquals(RearBranding.KINDLE_MODERN, kt7Matte.branding);
        assertEquals(RearFinish.MATTE_SOFT_TOUCH, kt7Matte.finish);

        RearProfile pw7 = Kindle3DInspectView.resolveRearProfile("paperwhite", "PW7", "Kindle Paperwhite 7", "");
        assertEquals(RearBranding.KINDLE_MODERN, pw7.branding);
        assertEquals(PowerLocation.RIGHT_UPPER_SIDE, pw7.powerLocation);
        assertEquals(PortType.USB_C, pw7.portType);
    }

    @Test
    public void testKindle3DBackFacetLighting() {
        float[] m = new float[9];
        Kindle3DInspectView.turntableToMatrix3(180f, 0f, m);
        float left180 = Kindle3DInspectView.computeBackFacetShade(m, -0.68f, 0.05f, 0.73f);
        float right180 = Kindle3DInspectView.computeBackFacetShade(m, 0.68f, 0.05f, 0.73f);
        assertTrue(left180 >= 0f && left180 <= 1f);
        assertTrue(right180 >= 0f && right180 <= 1f);
        assertTrue(Math.abs(left180 - right180) > 0.1f);

        Kindle3DInspectView.turntableToMatrix3(205f, 0f, m);
        float left205 = Kindle3DInspectView.computeBackFacetShade(m, -0.68f, 0.05f, 0.73f);
        float right205 = Kindle3DInspectView.computeBackFacetShade(m, 0.68f, 0.05f, 0.73f);
        assertTrue(left205 > right205);

        Kindle3DInspectView.turntableToMatrix3(155f, 0f, m);
        float left155 = Kindle3DInspectView.computeBackFacetShade(m, -0.68f, 0.05f, 0.73f);
        float right155 = Kindle3DInspectView.computeBackFacetShade(m, 0.68f, 0.05f, 0.73f);
        assertTrue(right155 > left155);
    }

    @Test
    public void testKindle3DHardwareSpecs() {
        HardwareSpec kt6 = Kindle3DInspectView.resolveHardwareSpec("basic", "KT6", "Kindle 青春版 (2024)", "matcha");
        HardwareSpec kt7 = Kindle3DInspectView.resolveHardwareSpec("basic2026", "KT7", "Kindle 青春版 (2026)", "alpine_sky");
        HardwareSpec pw3 = Kindle3DInspectView.resolveHardwareSpec("paperwhite", "PW3", "Kindle Paperwhite 3 (7代)", "black");
        HardwareSpec pw5 = Kindle3DInspectView.resolveHardwareSpec("paperwhite", "PW5", "Kindle Paperwhite 5", "agave");
        HardwareSpec pw6 = Kindle3DInspectView.resolveHardwareSpec("paperwhite", "PW6", "Kindle Paperwhite 6 (12代)", "m_jade");
        HardwareSpec kcs = Kindle3DInspectView.resolveHardwareSpec("colorsoft", "KCS", "Kindle Colorsoft", "m_black");
        HardwareSpec kv = Kindle3DInspectView.resolveHardwareSpec("voyage", "KV", "Kindle Voyage", "v_black");
        HardwareSpec koa1 = Kindle3DInspectView.resolveHardwareSpec("oasis", "KOA1", "Kindle Oasis 1", "o_graphite");
        HardwareSpec koa3 = Kindle3DInspectView.resolveHardwareSpec("oasis", "KOA3", "Kindle Oasis 3", "o_champagne");
        HardwareSpec ks = Kindle3DInspectView.resolveHardwareSpec("scribe", "KS", "Kindle Scribe", "s_tungsten");
        HardwareSpec kscs = Kindle3DInspectView.resolveHardwareSpec("scribe", "KSCS", "Kindle Scribe Colorsoft", "s_jade_white");

        // Relative size scaling
        assertTrue(kt6.relativeScale < pw6.relativeScale);
        assertTrue(pw6.relativeScale < ks.relativeScale);
        assertTrue(ks.relativeScale < kscs.relativeScale);
        assertTrue(koa1.relativeScale < koa3.relativeScale);

        // Bezel widths & symmetry
        assertTrue(pw6.bezelLeft < pw3.bezelLeft);
        assertTrue(pw6.bezelBottom < pw3.bezelBottom);
        assertEquals(koa3.bezelTop, koa3.bezelBottom, 1e-4f);
        assertTrue(ks.bezelLeft > ks.bezelRight);
        assertEquals(kscs.bezelLeft, kscs.bezelRight, 1e-4f);
        assertTrue(ks.hasScribeSpineLine);
        assertFalse(kscs.hasScribeSpineLine);

        // Front glass vs color-wrap & front logo
        assertFalse(kt6.blackFrontGlass);
        assertFalse(kt7.blackFrontGlass);
        assertTrue(pw5.blackFrontGlass);
        assertTrue(pw6.blackFrontGlass);
        assertTrue(kcs.blackFrontGlass);
        assertTrue(koa3.blackFrontGlass);
        assertFalse(kscs.blackFrontGlass); // white border s_jade_white
        assertTrue(kt6.hasFrontKindleLogo);
        assertTrue(pw6.hasFrontKindleLogo);
        assertFalse(koa3.hasFrontKindleLogo);
        assertFalse(ks.hasFrontKindleLogo);

        // Real FCC regulatory model numbers only where hardware has them
        assertEquals("", kt6.realRegulatoryModelNo);
        assertEquals("RS23CV", kt7.realRegulatoryModelNo);
        assertEquals("", pw5.realRegulatoryModelNo);
        assertEquals("", pw6.realRegulatoryModelNo);
        assertEquals("", kcs.realRegulatoryModelNo);
        assertEquals("", kv.realRegulatoryModelNo);
        assertEquals("", ks.realRegulatoryModelNo);
        assertEquals("", kscs.realRegulatoryModelNo);
        assertEquals("DP75SDI", pw3.realRegulatoryModelNo);
        assertEquals("S8IN4O", koa3.realRegulatoryModelNo);

        // Thickness, flat back & raised front surround lip
        assertTrue(kt7.halfDepthDp < kt6.halfDepthDp);
        assertTrue(kt7.halfDepthDp < pw6.halfDepthDp);
        assertTrue(kscs.halfDepthDp < kt7.halfDepthDp);
        assertTrue(kt7.flatBack);
        assertFalse(kt6.flatBack);
        assertTrue(kt7.raisedFrontSurround);
        assertFalse(kt6.raisedFrontSurround);

        // KT6 (2024) slim top bezel & softer corner radius + contoured back inset & depth fade
        assertTrue(kt6.bezelTop <= 0.065f);
        assertTrue(kt6.bezelTop < kt6.bezelBottom * 0.5f);
        assertTrue(kt6.cornerRadiusRatio >= 0.075f && kt6.cornerRadiusRatio <= 0.095f);

        assertEquals(0f, Kindle3DInspectView.computeContouredSliceInsetDp(0f, true), 1e-4f);
        assertEquals(0f, Kindle3DInspectView.computeContouredSliceInsetDp(1f, true), 1e-4f);
        float insetMid = Kindle3DInspectView.computeContouredSliceInsetDp(0.22f, false);
        float insetHalf = Kindle3DInspectView.computeContouredSliceInsetDp(0.65f, false);
        float insetBack = Kindle3DInspectView.computeContouredSliceInsetDp(1.0f, false);
        assertEquals(0f, insetMid, 0.01f);
        assertTrue(insetHalf > insetMid);
        assertTrue(insetBack > insetHalf && insetBack >= 3.8f);

        assertEquals(0f, Kindle3DInspectView.computeDepthFade(0f), 1e-4f);
        assertEquals(1f, Kindle3DInspectView.computeDepthFade(1f), 1e-4f);
        assertTrue(Kindle3DInspectView.computeDepthFade(0.14f) > 0f && Kindle3DInspectView.computeDepthFade(0.14f) < 1f);
    }

    @Test
    public void testSafKindleRootValidation() {
        List<String> kindleRootChildren = Arrays.asList("documents", "system", "extensions");

        // 1. Phone internal storage / Downloads must be rejected
        String errPrimaryRoot = SafKindleWriter.validateKindleRootSelection(
                "com.android.externalstorage.documents", "primary:", kindleRootChildren);
        assertNotNull(errPrimaryRoot);
        assertTrue(errPrimaryRoot.contains("手机本地"));

        String errPrimaryDownload = SafKindleWriter.validateKindleRootSelection(
                "com.android.externalstorage.documents", "primary:Download", Arrays.asList("a.epub"));
        assertNotNull(errPrimaryDownload);
        assertTrue(errPrimaryDownload.contains("手机本地"));

        String errHome = SafKindleWriter.validateKindleRootSelection(
                "com.android.externalstorage.documents", "home:", Collections.<String>emptyList());
        assertNotNull(errHome);
        assertTrue(errHome.contains("手机本地"));

        String errDownloadsAuth = SafKindleWriter.validateKindleRootSelection(
                "com.android.providers.downloads.documents", "downloads", kindleRootChildren);
        assertNotNull(errDownloadsAuth);
        assertTrue(errDownloadsAuth.contains("手机本地"));

        // 2. Kindle subdirectories must be rejected
        String errDocumentsSub = SafKindleWriter.validateKindleRootSelection(
                "com.android.externalstorage.documents", "1234-5678:documents", Arrays.asList("Book.azw3"));
        assertNotNull(errDocumentsSub);
        assertTrue(errDocumentsSub.contains("documents"));

        String errExtensionsSub = SafKindleWriter.validateKindleRootSelection(
                "com.android.externalstorage.documents", "1234-5678:extensions", Arrays.asList("KUAL"));
        assertNotNull(errExtensionsSub);
        assertTrue(errExtensionsSub.contains("extensions"));

        String errOtherSub = SafKindleWriter.validateKindleRootSelection(
                "com.android.externalstorage.documents", "1234-5678:SomeFolder", kindleRootChildren);
        assertNotNull(errOtherSub);

        // 3. Non-Kindle external drive without Kindle markers must be rejected
        String errNonKindle = SafKindleWriter.validateKindleRootSelection(
                "com.android.externalstorage.documents", "1234-5678:", Arrays.asList("DCIM", "Music"));
        assertNotNull(errNonKindle);
        assertTrue(errNonKindle.contains("Kindle 根目录"));

        // 4. Valid Kindle Mass Storage root must be accepted
        assertNull(SafKindleWriter.validateKindleRootSelection(
                "com.android.externalstorage.documents", "1234-5678:", kindleRootChildren));

        // 5. Valid MTP DocumentsProvider root must be accepted
        assertNull(SafKindleWriter.validateKindleRootSelection(
                "com.android.mtp.documents", "1_2", Arrays.asList("documents", "audible")));
    }

    @Test
    public void testRemoteAccessibilityBrandGuide() {
        BrandGuide xm = RemoteAccessibilityGuide.resolveBrandGuide("Xiaomi", "Redmi");
        assertEquals("xiaomi", xm.brandKey);
        assertTrue(xm.appInfoFirst);
        assertTrue(xm.appInfoPathHint.contains("最底部"));

        BrandGuide oppo = RemoteAccessibilityGuide.resolveBrandGuide("OPPO", "OnePlus");
        assertEquals("oppo", oppo.brandKey);
        assertFalse(oppo.appInfoFirst);
        assertTrue(oppo.appInfoPathHint.contains("右上角"));

        BrandGuide vivo = RemoteAccessibilityGuide.resolveBrandGuide("vivo", "iQOO");
        assertEquals("vivo", vivo.brandKey);
        assertFalse(vivo.appInfoFirst);

        BrandGuide samsung = RemoteAccessibilityGuide.resolveBrandGuide("samsung", "samsung");
        assertEquals("samsung", samsung.brandKey);
        assertFalse(samsung.appInfoFirst);
        assertTrue(samsung.accessibilityEntryHint.contains("已安装的应用程序"));

        BrandGuide hw = RemoteAccessibilityGuide.resolveBrandGuide("HUAWEI", "HONOR");
        assertEquals("huawei", hw.brandKey);
        assertFalse(hw.appInfoFirst);
        assertTrue(hw.accessibilityEntryHint.contains("已安装的服务"));

        BrandGuide generic = RemoteAccessibilityGuide.resolveBrandGuide("Google", "Pixel");
        assertEquals("generic", generic.brandKey);
        assertFalse(generic.appInfoFirst);
    }

    @Test
    public void testRemoteVolumeDelta() {
        assertTrue(RemoteVolumeService.computeVolumeDelta(51, 50) > 0);
        assertTrue(RemoteVolumeService.computeVolumeDelta(49, 50) < 0);
        assertEquals(0, RemoteVolumeService.computeVolumeDelta(50, 50));
    }

    @Test
    public void testApkArchiveIntegrityAndInstallFailureMessages() throws Exception {
        byte[] payload = new byte[4096];
        new java.util.Random(42L).nextBytes(payload);

        // Valid APK-shaped ZIP
        ByteArrayOutputStream validBos = new ByteArrayOutputStream();
        try (ZipOutputStream zos = new ZipOutputStream(validBos)) {
            zos.putNextEntry(new ZipEntry("AndroidManifest.xml"));
            zos.write(payload);
            zos.closeEntry();
            zos.putNextEntry(new ZipEntry("classes.dex"));
            zos.write(payload);
            zos.closeEntry();
        }
        byte[] validBytes = validBos.toByteArray();

        File validApk = File.createTempFile("lb-valid-", ".apk");
        File truncatedApk = File.createTempFile("lb-trunc-", ".apk");
        File nonApkZip = File.createTempFile("lb-nonapk-", ".zip");
        try {
            try (FileOutputStream fos = new FileOutputStream(validApk)) {
                fos.write(validBytes);
            }
            assertTrue(AppSelfUpdateManager.isValidApkArchive(validApk));

            // Truncated ZIP preserving PK\x03\x04 header must be rejected
            try (FileOutputStream fos = new FileOutputStream(truncatedApk)) {
                fos.write(validBytes, 0, (int) (validBytes.length * 0.6));
            }
            assertFalse(AppSelfUpdateManager.isValidApkArchive(truncatedApk));

            // Valid ZIP missing AndroidManifest.xml / classes.dex must be rejected
            try (ZipOutputStream zos = new ZipOutputStream(new FileOutputStream(nonApkZip))) {
                zos.putNextEntry(new ZipEntry("hello.txt"));
                zos.write(payload);
                zos.closeEntry();
            }
            assertFalse(AppSelfUpdateManager.isValidApkArchive(nonApkZip));
        } finally {
            //noinspection ResultOfMethodCallIgnored
            validApk.delete();
            //noinspection ResultOfMethodCallIgnored
            truncatedApk.delete();
            //noinspection ResultOfMethodCallIgnored
            nonApkZip.delete();
        }

        assertTrue(AppSelfUpdateManager.describeInstallFailureStatus(
                PackageInstaller.STATUS_FAILURE_CONFLICT, "").contains("签名"));
        assertTrue(AppSelfUpdateManager.describeInstallFailureStatus(
                PackageInstaller.STATUS_FAILURE_STORAGE, "").contains("空间"));
        assertTrue(AppSelfUpdateManager.describeInstallFailureStatus(
                PackageInstaller.STATUS_FAILURE_INVALID, "").contains("校验"));
        assertTrue(AppSelfUpdateManager.describeInstallFailureStatus(
                PackageInstaller.STATUS_FAILURE_BLOCKED, "").contains("拦截"));
        assertEquals("安装失败：boom",
                AppSelfUpdateManager.describeInstallFailureStatus(
                        PackageInstaller.STATUS_FAILURE, "boom"));
    }

    @Test
    public void testDiscoveryHealthFallbackFromBound() throws Exception {
        DeviceModels.BoundDevice bound = new DeviceModels.BoundDevice();
        bound.deviceId = "kl-kt6-01";
        bound.deviceAlias = "书房 KT6";
        bound.modelCode = "KT6";
        bound.lastIp = "192.168.31.88";
        bound.port = 9527;
        bound.boxVersion = "4.2.0";
        bound.legadoVersion = "0.6.1";
        bound.shelfCount = 12;
        bound.todaySec = 600L;
        bound.recentBookName = "三体";

        assertNull(KindleBoxApi.buildFallbackDiscoveredFromBound(bound, bound.lastIp, 9527,
                new KindleBoxApi.HealthInfo("kl-other", "b1", "4.2.1", "manual")));
        assertNull(KindleBoxApi.buildFallbackDiscoveredFromBound(bound, bound.lastIp, 9527,
                new KindleBoxApi.HealthInfo("", "b1", "4.2.1", "manual")));
        DiscoveredDevice fb = KindleBoxApi.buildFallbackDiscoveredFromBound(bound, "192.168.31.88", 9527,
                new KindleBoxApi.HealthInfo(bound.deviceId, "b1", "4.2.1", "manual"));
        assertNotNull(fb);
        assertEquals("kl-kt6-01", fb.deviceId);
        assertEquals("书房 KT6", fb.deviceAlias);
        assertEquals("KT6", fb.modelCode);
        assertEquals("4.2.1", fb.version);
        assertEquals("0.6.1", fb.legadoVersion);
        assertEquals(12, fb.shelfCount);
        assertEquals(600L, fb.todaySec);
        assertEquals("三体", fb.recentBookName);
        assertEquals(-1, fb.batteryLevel);
        assertTrue(fb.healthFallback);

        DiscoveredDevice fbKeepBoxVer = KindleBoxApi.buildFallbackDiscoveredFromBound(bound, "", 0,
                new KindleBoxApi.HealthInfo(bound.deviceId, "b1", "", "manual"));
        assertNotNull(fbKeepBoxVer);
        assertEquals("192.168.31.88", fbKeepBoxVer.ip);
        assertEquals(9527, fbKeepBoxVer.port);
        assertEquals("4.2.0", fbKeepBoxVer.version);

        try (java.net.ServerSocket ss = new java.net.ServerSocket(0, 1, java.net.InetAddress.getByName("127.0.0.1"))) {
            final int port = ss.getLocalPort();
            Thread server = new Thread(new Runnable() {
                @Override
                public void run() {
                    try (java.net.Socket s = ss.accept()) {
                        InputStream is = s.getInputStream();
                        byte[] buf = new byte[1024];
                        //noinspection ResultOfMethodCallIgnored
                        is.read(buf);
                        String body = "{\"ok\":true,\"bootId\":\"b1\",\"version\":\"4.2.1\",\"mode\":\"manual\"}";
                        byte[] bodyBytes = body.getBytes(StandardCharsets.UTF_8);
                        String resp = "HTTP/1.1 200 OK\r\n"
                                + "Content-Type: application/json\r\n"
                                + "Content-Length: " + bodyBytes.length + "\r\n"
                                + "Connection: close\r\n\r\n";
                        OutputStream os = s.getOutputStream();
                        os.write(resp.getBytes(StandardCharsets.UTF_8));
                        os.write(bodyBytes);
                        os.flush();
                    } catch (Exception ignored) {
                    }
                }
            });
            server.start();
            KindleBoxApi.HealthInfo info = KindleBoxApi.probeHealth("127.0.0.1", port, 1500);
            server.join(2000L);
            assertNotNull(info);
            assertEquals("b1", info.bootId);
            assertEquals("", info.deviceId);
            assertEquals("4.2.1", info.version);
            assertEquals("manual", info.mode);
        }
    }

    @Test
    public void testLauncherLabelSeparatedFromAppName() throws Exception {
        String androidNs = "http://schemas.android.com/apk/res/android";
        javax.xml.parsers.DocumentBuilderFactory dbf = javax.xml.parsers.DocumentBuilderFactory.newInstance();
        dbf.setNamespaceAware(true);
        javax.xml.parsers.DocumentBuilder db = dbf.newDocumentBuilder();

        File stringsFile = new File("src/main/res/values/strings.xml");
        assertTrue("strings.xml should exist at " + stringsFile.getAbsolutePath(), stringsFile.isFile());
        org.w3c.dom.Document stringsDoc = db.parse(stringsFile);
        org.w3c.dom.NodeList strings = stringsDoc.getElementsByTagName("string");
        String appName = null;
        String launcherName = null;
        for (int i = 0; i < strings.getLength(); i++) {
            org.w3c.dom.Element el = (org.w3c.dom.Element) strings.item(i);
            String name = el.getAttribute("name");
            if ("app_name".equals(name)) {
                appName = el.getTextContent();
            } else if ("launcher_name".equals(name)) {
                launcherName = el.getTextContent();
            }
        }
        assertEquals("LegadoBox 手机版", appName);
        assertEquals("LegadoBox", launcherName);

        File manifestFile = new File("src/main/AndroidManifest.xml");
        assertTrue("AndroidManifest.xml should exist at " + manifestFile.getAbsolutePath(), manifestFile.isFile());
        org.w3c.dom.Document manifestDoc = db.parse(manifestFile);
        org.w3c.dom.NodeList apps = manifestDoc.getElementsByTagName("application");
        assertEquals(1, apps.getLength());
        org.w3c.dom.Element appEl = (org.w3c.dom.Element) apps.item(0);
        assertEquals("@string/app_name", appEl.getAttributeNS(androidNs, "label"));

        org.w3c.dom.NodeList activities = manifestDoc.getElementsByTagName("activity");
        String mainActivityLabel = null;
        for (int i = 0; i < activities.getLength(); i++) {
            org.w3c.dom.Element el = (org.w3c.dom.Element) activities.item(i);
            if (".MainActivity".equals(el.getAttributeNS(androidNs, "name"))) {
                mainActivityLabel = el.getAttributeNS(androidNs, "label");
                break;
            }
        }
        assertEquals("@string/launcher_name", mainActivityLabel);
    }
}
