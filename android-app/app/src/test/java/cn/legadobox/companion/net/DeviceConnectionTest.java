package cn.legadobox.companion.net;

import static org.junit.Assert.*;

import cn.legadobox.companion.model.DeviceModels.BoundDevice;
import cn.legadobox.companion.model.DeviceModels.DiscoveredDevice;
import cn.legadobox.companion.net.KindleBoxApi.AuthCheckResult;
import cn.legadobox.companion.net.LanDiscoveryEngine.InterfaceNet;
import java.io.BufferedReader;
import java.io.InputStreamReader;
import java.io.IOException;
import java.net.InetAddress;
import java.net.ServerSocket;
import java.net.Socket;
import java.net.SocketTimeoutException;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Set;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.atomic.AtomicInteger;
import org.junit.After;
import org.junit.Before;
import org.junit.Test;

public final class DeviceConnectionTest {
    private ServerSocket server;
    private final ExecutorService workers = Executors.newCachedThreadPool();
    private final DiscoveredDevice device = new DiscoveredDevice();
    private final AtomicInteger authCount = new AtomicInteger(), healthCount = new AtomicInteger();
    private final AtomicInteger infoCount = new AtomicInteger();
    private volatile String auth = "{\"deviceId\":\"one\",\"authenticated\":true}";
    private volatile String info = "{\"deviceId\":\"one\",\"port\":9527}";
    private volatile String health = "{\"ok\":true,\"deviceId\":\"one\"}";
    private volatile int authDelay, infoDelay, authStatus = 200;
    private volatile boolean sentToken;

    @Before public void start() throws IOException {
        server = new ServerSocket(0, 5, InetAddress.getByName("127.0.0.1"));
        workers.execute(() -> {
            while (!server.isClosed()) {
                try {
                    Socket client = server.accept();
                    workers.execute(() -> respond(client));
                } catch (IOException e) {
                    if (!server.isClosed()) throw new AssertionError(e);
                }
            }
        });
        device.ip = "127.0.0.1";
        device.port = server.getLocalPort();
        device.deviceId = "one";
    }

    @After public void stop() throws IOException {
        server.close();
        workers.shutdownNow();
    }

    private void respond(Socket socket) {
        try (Socket client = socket) {
            client.setSoTimeout(3000);
            BufferedReader in = new BufferedReader(new InputStreamReader(client.getInputStream(), StandardCharsets.UTF_8));
            String path = in.readLine().split(" ")[1];
            boolean hasToken = false;
            for (String line; (line = in.readLine()) != null && !line.isEmpty();) {
                if (line.regionMatches(true, 0, "Authorization:", 0, 14)) hasToken = true;
            }
            String json;
            int status = 200;
            if (path.equals("/api/health")) {
                sentToken = hasToken;
                healthCount.incrementAndGet();
                json = health;
            } else if (path.equals("/api/auth/status")) {
                authCount.incrementAndGet();
                Thread.sleep(authDelay);
                json = auth;
                status = authStatus;
            } else if (path.equals("/api/sync/info")) {
                infoCount.incrementAndGet();
                Thread.sleep(infoDelay);
                json = info;
            } else return;
            byte[] body = json.getBytes(StandardCharsets.UTF_8);
            String head = "HTTP/1.1 " + status + " Test\r\nContent-Type: application/json\r\n"
                    + "Content-Length: " + body.length + "\r\nConnection: close\r\n\r\n";
            client.getOutputStream().write(head.getBytes(StandardCharsets.UTF_8));
            client.getOutputStream().write(body);
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
        } catch (IOException ignored) {
            // Intentional client timeouts close the connection before the delayed reply.
        }
    }

    private AuthCheckResult connect() {
        return KindleBoxApi.checkUserConnection(device, "test-only", "", "", true);
    }

    @Test public void manualDiscoveryAndAuthAcceptSlowRepliesOnCustomPort() throws Exception {
        infoDelay = 1100;
        DiscoveredDevice d = LanDiscoveryEngine.probeCandidate(device.ip, device.port, true);
        assertEquals(device.port, d.port);
        assertEquals("one", d.deviceId);
        authDelay = 2300;
        AuthCheckResult result = connect();
        assertTrue(result.reachable && result.authenticated);
        assertEquals(1, authCount.get());
        assertEquals(0, healthCount.get());
    }

    @Test public void timeoutChecksHealthOnceWithoutSendingCredentialsOrGrantingAccess() {
        authDelay = 7500;
        AuthCheckResult result = connect();
        assertFalse(result.reachable);
        assertFalse(result.authenticated);
        assertFalse(result.discardAddress);
        assertTrue(result.failure.contains("设备在线"));
        assertTrue(result.failure.contains("超时"));
        assertEquals(1, authCount.get());
        assertEquals(1, healthCount.get());
        assertFalse(sentToken);
    }

    @Test public void authFailuresDoNotRetryOrAcceptWrongIdentity() {
        auth = "{\"deviceId\":\"other\",\"authenticated\":true}";
        AuthCheckResult mismatch = connect();
        assertFalse(mismatch.reachable);
        assertTrue(mismatch.discardAddress);
        assertTrue(mismatch.failure.contains("地址已变更"));
        auth = "{\"ok\":true,\"authenticated\":true}";
        AuthCheckResult old = connect();
        assertFalse(old.reachable);
        assertTrue(old.failure.contains("升级"));
        auth = "not-json-private";
        AuthCheckResult malformed = connect();
        assertTrue(malformed.failure.contains("格式异常"));
        assertFalse(malformed.failure.contains("private"));
        authStatus = 503;
        AuthCheckResult busy = connect();
        assertTrue(busy.failure.contains("503"));
        assertFalse(busy.discardAddress);
        assertEquals(0, healthCount.get());
    }

    @Test public void pinChallengeDoesNotMeanOffline() {
        auth = "{\"deviceId\":\"one\",\"requirePin\":true,\"authenticated\":false}";
        AuthCheckResult challenge = connect();
        assertTrue(challenge.reachable && challenge.requirePin);
        assertFalse(challenge.authenticated);
        assertEquals(0, healthCount.get());
    }

    @Test public void infoErrorsAreSanitized() {
        info = "private response";
        IOException e = assertThrows(IOException.class, () -> KindleBoxApi.probeUserAddress(device.ip, device.port));
        String message = KindleBoxApi.infoFailureMessage(e);
        assertTrue(message.contains("格式异常"));
        assertFalse(message.contains("private"));
        assertTrue(KindleBoxApi.infoFailureMessage(new SocketTimeoutException()).contains("超时"));
        assertTrue(KindleBoxApi.infoFailureMessage(new SecurityException()).contains("权限"));
    }

    @Test public void savedAddressRequiresPrivateIpAndMatchingId() {
        BoundDevice b = new BoundDevice();
        b.lastIp = "192.168.43.7";
        b.deviceId = "one";
        assertTrue(LanDiscoveryEngine.canProbeSavedAddress(b));
        assertNotNull(KindleBoxApi.buildFallbackDiscoveredFromBound(b, b.lastIp, b.port, new KindleBoxApi.HealthInfo("one","","","")));
        for (String id : List.of("", "other")) {
            assertNull(KindleBoxApi.buildFallbackDiscoveredFromBound(b, b.lastIp, b.port, new KindleBoxApi.HealthInfo(id,"","","")));
        }
        for (String ip : List.of("", "192.0.2.7", "192.168.2.333", "host", "127.0.0.1", "10.0.0.1/")) {
            b.lastIp = ip;
            assertFalse(LanDiscoveryEngine.canProbeSavedAddress(b));
        }
    }

    @Test public void reusedSavedAddressProbesOnceAndAssignsHealthOnlyToMatchingDevice() {
        BoundDevice old = new BoundDevice(), current = new BoundDevice();
        old.lastIp = current.lastIp = device.ip;
        old.port = current.port = device.port;
        old.deviceId = "old";
        current.deviceId = "one";
        info = "{}";
        List<DiscoveredDevice> found = new ArrayList<>();
        LanDiscoveryEngine.probeSavedIps(List.of(old, current), found::add, true);
        assertEquals(1, infoCount.get());
        assertEquals(1, healthCount.get());
        assertEquals(1, found.size());
        assertEquals("one", found.get(0).deviceId);
        assertTrue(found.get(0).healthFallback);
    }

    @Test public void automaticAuthNeverAddsHealthRequestsOnTimeout() {
        authDelay = 3000;
        AuthCheckResult result = KindleBoxApi.checkAuth(device, "", "", "");
        assertFalse(result.reachable);
        assertTrue(result.failure.contains("超时"));
        assertEquals(1, authCount.get());
        assertEquals(0, healthCount.get());
    }

    @Test public void manualScanCoversBothHalvesOfSlash23AndExcludesLocalAndBroadcast() {
        Set<String> targets = new LinkedHashSet<>();
        LanDiscoveryEngine.addManualHosts(List.of(new InterfaceNet(new byte[]{10,0,1,7}, 23)),
                Set.of("10.0.1.7"), targets, 512);
        assertEquals(509, targets.size());
        assertTrue(targets.containsAll(List.of("10.0.0.8", "10.0.0.255", "10.0.1.0")));
        assertFalse(targets.contains("10.0.1.7"));
        assertFalse(targets.contains("10.0.0.0"));
        assertFalse(targets.contains("10.0.1.255"));
    }

    @Test public void hotspotWifiAndOtherInterfacesShareOneBoundedScan() {
        Set<String> targets = new LinkedHashSet<>();
        targets.add("10.0.1.99");
        InterfaceNet hotspot = new InterfaceNet(new byte[]{(byte)172,20,10,1}, 28);
        InterfaceNet wifi = new InterfaceNet(new byte[]{10,0,1,7}, 16);
        InterfaceNet third = new InterfaceNet(new byte[]{10,1,1,7}, 24);
        LanDiscoveryEngine.addManualHosts(List.of(hotspot, wifi, third, wifi),
                Set.of("172.20.10.1", "10.0.1.7", "10.1.1.7"), targets, 512);
        assertEquals(512, targets.size());
        assertEquals(List.of("10.0.1.99", "172.20.10.2", "10.0.1.1", "10.1.1.1"),
                new ArrayList<>(targets).subList(0, 4));
        assertFalse(targets.contains("172.20.10.15"));
        assertFalse(targets.contains("172.20.10.16"));
    }
}
