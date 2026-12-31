package cn.legadobox.companion.net;

import android.content.Context;
import android.net.ConnectivityManager;
import android.net.LinkAddress;
import android.net.LinkProperties;
import android.net.Network;
import android.net.NetworkCapabilities;
import android.net.nsd.NsdManager;
import android.net.nsd.NsdServiceInfo;
import android.net.wifi.WifiManager;
import cn.legadobox.companion.model.DeviceModels.BoundDevice;
import cn.legadobox.companion.model.DeviceModels.DiscoveredDevice;
import java.io.BufferedReader;
import java.io.FileReader;
import java.net.ConnectException;
import java.net.DatagramPacket;
import java.net.DatagramSocket;
import java.net.Inet4Address;
import java.net.InetAddress;
import java.net.InterfaceAddress;
import java.net.NetworkInterface;
import java.net.NoRouteToHostException;
import java.net.Socket;
import java.net.SocketTimeoutException;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.Collections;
import java.util.Enumeration;
import java.util.LinkedHashMap;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.concurrent.atomic.AtomicInteger;
import org.json.JSONObject;

public final class LanDiscoveryEngine {
    public static final int DISCOVER_PORT = 18950;
    public static final int DEFAULT_HTTP_PORT = 9527;
    private static final String MAGIC_REQ = "KINDLE_DROP_DISCOVER";
    private static final String MAGIC_RESP = "KINDLE_DROP_HERE";
    private static final String MDNS_TYPE = "_legadobox._tcp.";

    private LanDiscoveryEngine() {}

    public enum ScanMode { AUTOMATIC, REFRESH, RECONNECT }

    public interface DeviceFoundCallback {
        void onDeviceFound(DiscoveredDevice device);
    }

    public static Map<String, DiscoveredDevice> discoverAll(
            Context context,
            List<BoundDevice> savedDevices,
            DeviceFoundCallback earlyCallback
    ) {
        return discoverAll(context, savedDevices, earlyCallback, ScanMode.AUTOMATIC);
    }

    public static Map<String, DiscoveredDevice> discoverAll(
            Context context, List<BoundDevice> savedDevices, DeviceFoundCallback earlyCallback, ScanMode mode
    ) {
        final boolean manual = mode != ScanMode.AUTOMATIC;
        final Set<String> expectedSavedIds = new LinkedHashSet<>();
        if (savedDevices != null) {
            for (BoundDevice b : savedDevices) {
                if (b != null && b.deviceId != null && !b.deviceId.trim().isEmpty()) {
                    expectedSavedIds.add(b.deviceId.trim());
                }
            }
        }
        final boolean hasSaved = !expectedSavedIds.isEmpty();

        // mDNS callbacks can overlap direct requests and TCP discovery. Claim each endpoint once.
        final Set<String> queried = ConcurrentHashMap.newKeySet();
        final Map<String, DiscoveredDevice> found = new ConcurrentHashMap<>();
        final AtomicBoolean closed = new AtomicBoolean();
        final AtomicBoolean stopFast = new AtomicBoolean();
        final AtomicBoolean stopSubnet = new AtomicBoolean();
        final CountDownLatch nsdStop = new CountDownLatch(1);
        final CountDownLatch fastAllDone = new CountDownLatch(3);
        final AtomicInteger remainingFast = new AtomicInteger(3);
        final CountDownLatch fastWake = new CountDownLatch(1);
        final AtomicBoolean allSavedSignaled = new AtomicBoolean();
        final CountDownLatch subnetStop = new CountDownLatch(1);

        final DeviceFoundCallback publish = device -> {
            if (device == null || device.deviceId == null || device.deviceId.isEmpty()) return;
            // NSD resolution and blocked sockets can finish after the scan has returned.
            synchronized (found) {
                if (closed.get()) return;
                DiscoveredDevice prev = found.get(device.deviceId);
                if (prev != null && (!prev.healthFallback || device.healthFallback)) return;
                found.put(device.deviceId, device);
                if (hasSaved && !allSavedSignaled.get() && allSavedPresent(found, expectedSavedIds, true)
                        && allSavedSignaled.compareAndSet(false, true)) {
                    fastWake.countDown();
                }
                if (hasSaved && !stopSubnet.get() && allSavedPresent(found, expectedSavedIds, false)
                        && stopSubnet.compareAndSet(false, true)) {
                    subnetStop.countDown();
                }
            }
            if (earlyCallback != null) earlyCallback.onDeviceFound(device);
        };

        // Tier 1: Probe previously known IPs directly (sub-100ms when IP hasn't changed).
        Thread t1 = new Thread(new Runnable() {
            @Override
            public void run() {
                try {
                    probeSavedIps(savedDevices, publish, manual);
                } finally {
                    fastAllDone.countDown();
                    if (remainingFast.decrementAndGet() == 0) fastWake.countDown();
                }
            }
        }, "lb-disc-saved");

        // Tier 2: UDP broadcast across Wi-Fi & hotspot AP interfaces.
        Thread t2 = new Thread(new Runnable() {
            @Override
            public void run() {
                try {
                    discoverUdp(context, 1000, publish, stopFast);
                } finally {
                    fastAllDone.countDown();
                    if (remainingFast.decrementAndGet() == 0) fastWake.countDown();
                }
            }
        }, "lb-disc-udp");

        // Tier 3: Android NSD mDNS browse (_legadobox._tcp.).
        Thread t3 = new Thread(new Runnable() {
            @Override
            public void run() {
                try {
                    discoverNsd(context, 1000, publish, manual, queried, closed, nsdStop);
                } finally {
                    fastAllDone.countDown();
                    if (remainingFast.decrementAndGet() == 0) fastWake.countDown();
                }
            }
        }, "lb-disc-nsd");

        t1.start();
        t2.start();
        t3.start();

        try {
            fastWake.await(manual ? 1200 : 1100, TimeUnit.MILLISECONDS);
            if (allSavedSignaled.get()) {
                fastAllDone.await(220, TimeUnit.MILLISECONDS);
                stopFast.set(true);
                nsdStop.countDown();
            }
        } catch (InterruptedException ignored) {
        }

        // Tier 4: Unicast TCP /24 subnet scan (crucial on phone hotspots & routers dropping UDP broadcast).
        boolean missingSaved = hasSaved && !allSavedPresent(found, expectedSavedIds, false);
        if (found.isEmpty() || missingSaved) {
            if (manual) {
                for (DiscoveredDevice d : found.values()) queried.add(d.baseUrl());
            }
            discoverSubnetTcp(context, DEFAULT_HTTP_PORT, publish, manual, queried, stopSubnet, subnetStop);
        }

        stopFast.set(true);
        nsdStop.countDown();

        synchronized (found) {
            closed.set(true);
            return new LinkedHashMap<>(found);
        }
    }

    private static boolean allSavedPresent(
            Map<String, DiscoveredDevice> found, Set<String> expected, boolean requireFull) {
        if (expected.isEmpty()) return false;
        for (String id : expected) {
            DiscoveredDevice d = found.get(id);
            if (d == null || (requireFull && d.healthFallback)) return false;
        }
        return true;
    }

    public static boolean canProbeSavedAddress(BoundDevice saved) {
        if (saved == null || saved.deviceId == null || saved.deviceId.trim().isEmpty()
                || saved.port > 65535 || saved.lastIp == null) return false;
        String[] parts = saved.lastIp.split("\\.", -1);
        if (parts.length != 4) return false;
        byte[] ip = new byte[4];
        for (int i = 0; i < ip.length; i++) {
            if (!parts[i].matches("0|[1-9][0-9]{0,2}")) return false;
            int n = Integer.parseInt(parts[i]);
            if (n > 255) return false;
            ip[i] = (byte) n;
        }
        return isPrivateIPv4Bytes(ip);
    }

    public static DiscoveredDevice confirmSavedAddress(BoundDevice saved) {
        if (!canProbeSavedAddress(saved)) return null;
        KindleBoxApi.HealthInfo health = KindleBoxApi.probeHealth(saved.lastIp, saved.port, 900);
        return KindleBoxApi.buildFallbackDiscoveredFromBound(saved, saved.lastIp, saved.port, health);
    }

    static void probeSavedIps(List<BoundDevice> saved, DeviceFoundCallback cb, boolean manual) {
        if (saved == null || saved.isEmpty()) return;
        ExecutorService pool = Executors.newFixedThreadPool(Math.min(6, saved.size()));
        Set<String> addresses = new LinkedHashSet<>();
        for (final BoundDevice b : saved) {
            if (b.lastIp == null || b.lastIp.trim().isEmpty()) continue;
            if (manual && !addresses.add(b.baseUrl())) continue;
            pool.submit(new Runnable() {
                @Override
                public void run() {
                    int port = b.port > 0 ? b.port : DEFAULT_HTTP_PORT;
                    try {
                        DiscoveredDevice d = manual ? KindleBoxApi.probeInfo(b.lastIp, port, 900, 2200)
                                : KindleBoxApi.probeInfo(b.lastIp, port, 900, 1800);
                        cb.onDeviceFound(d);
                    } catch (Exception e) {
                        if (Thread.currentThread().isInterrupted()
                                || e instanceof ConnectException
                                || e instanceof NoRouteToHostException
                                || KindleBoxApi.isConnectTimeout(e)) {
                            return;
                        }
                        KindleBoxApi.HealthInfo h = KindleBoxApi.probeHealth(b.lastIp, port, 1000);
                        if (h != null) {
                            BoundDevice owner = b;
                            if (manual && !h.deviceId.equals(b.deviceId)) {
                                for (BoundDevice other : saved) {
                                    if (h.deviceId.equals(other.deviceId)) { owner = other; break; }
                                }
                            }
                            DiscoveredDevice fb = KindleBoxApi.buildFallbackDiscoveredFromBound(owner, b.lastIp, port, h);
                            if (fb != null) {
                                cb.onDeviceFound(fb);
                            }
                        }
                    }
                }
            });
        }
        pool.shutdown();
        try {
            if (!pool.awaitTermination(manual ? 3600 : 2400, TimeUnit.MILLISECONDS)) pool.shutdownNow();
        } catch (InterruptedException ignored) {
            pool.shutdownNow();
        }
    }

    public static DiscoveredDevice findDeviceByUdp(Context context, String expectedDeviceId, int timeoutMs) {
        String expected = expectedDeviceId == null ? "" : expectedDeviceId.trim();
        if (expected.isEmpty()) return null;
        WifiManager.MulticastLock lock = null;
        try {
            WifiManager wifi = (WifiManager) context.getApplicationContext().getSystemService(Context.WIFI_SERVICE);
            if (wifi != null) {
                lock = wifi.createMulticastLock("legadobox-reader-probe");
                lock.setReferenceCounted(false);
                lock.acquire();
            }
        } catch (Exception ignored) {
        }
        try (DatagramSocket socket = new DatagramSocket()) {
            socket.setBroadcast(true);
            socket.setSoTimeout(250);
            String nonce = UUID.randomUUID().toString().replace("-", "").substring(0, 8);
            byte[] probeBytes = new JSONObject()
                    .put("magic", MAGIC_REQ)
                    .put("nonce", nonce)
                    .toString()
                    .getBytes(StandardCharsets.UTF_8);
            List<InetAddress> targets = collectBroadcastTargets();
            sendUdpRound(socket, probeBytes, targets);
            long deadline = System.currentTimeMillis() + Math.max(250, timeoutMs);
            byte[] buf = new byte[4096];
            while (System.currentTimeMillis() < deadline) {
                DatagramPacket dp = new DatagramPacket(buf, buf.length);
                try {
                    socket.receive(dp);
                    String senderIp = dp.getAddress() != null ? dp.getAddress().getHostAddress() : "";
                    String json = new String(dp.getData(), 0, dp.getLength(), StandardCharsets.UTF_8);
                    DiscoveredDevice d = parseUdpReply(json, senderIp, nonce);
                    if (d != null && expected.equals(d.deviceId)) {
                        return d;
                    }
                } catch (SocketTimeoutException ignored) {
                }
            }
        } catch (Exception ignored) {
        } finally {
            try {
                if (lock != null && lock.isHeld()) lock.release();
            } catch (Exception ignored) {
            }
        }
        return null;
    }

    private static void discoverUdp(Context context, int timeoutMs, DeviceFoundCallback cb, AtomicBoolean stopFast) {
        WifiManager.MulticastLock lock = null;
        try {
            WifiManager wifi = (WifiManager) context.getApplicationContext().getSystemService(Context.WIFI_SERVICE);
            if (wifi != null) {
                lock = wifi.createMulticastLock("legadobox-discovery");
                lock.setReferenceCounted(false);
                lock.acquire();
            }
        } catch (Exception ignored) {
        }

        try (DatagramSocket socket = new DatagramSocket()) {
            socket.setBroadcast(true);
            socket.setSoTimeout(150);

            String nonce = UUID.randomUUID().toString().replace("-", "").substring(0, 8);
            byte[] probeBytes = new JSONObject()
                    .put("magic", MAGIC_REQ)
                    .put("nonce", nonce)
                    .toString()
                    .getBytes(StandardCharsets.UTF_8);

            List<InetAddress> targets = collectBroadcastTargets();
            sendUdpRound(socket, probeBytes, targets);

            long secondRoundAt = System.currentTimeMillis() + 300L;
            boolean secondSent = false;
            long deadline = System.currentTimeMillis() + timeoutMs;
            byte[] buf = new byte[8192];

            while (!stopFast.get() && System.currentTimeMillis() < deadline) {
                if (!secondSent && !stopFast.get() && System.currentTimeMillis() >= secondRoundAt) {
                    sendUdpRound(socket, probeBytes, targets);
                    secondSent = true;
                }
                DatagramPacket dp = new DatagramPacket(buf, buf.length);
                try {
                    socket.receive(dp);
                    String senderIp = dp.getAddress() != null ? dp.getAddress().getHostAddress() : "";
                    String json = new String(dp.getData(), 0, dp.getLength(), StandardCharsets.UTF_8);
                    DiscoveredDevice d = parseUdpReply(json, senderIp, nonce);
                    if (d != null) {
                        cb.onDeviceFound(d);
                    }
                } catch (SocketTimeoutException ignored) {
                }
            }
        } catch (Exception ignored) {
        } finally {
            try {
                if (lock != null && lock.isHeld()) lock.release();
            } catch (Exception ignored) {
            }
        }
    }

    private static void sendUdpRound(DatagramSocket socket, byte[] probeBytes, List<InetAddress> targets) {
        for (InetAddress addr : targets) {
            try {
                socket.send(new DatagramPacket(probeBytes, probeBytes.length, addr, DISCOVER_PORT));
            } catch (Exception ignored) {
            }
        }
    }

    private static void discoverNsd(Context context, int timeoutMs, DeviceFoundCallback cb, boolean manual,
                                    Set<String> queried, AtomicBoolean closed, CountDownLatch stopLatch) {
        final NsdManager nsd;
        try {
            nsd = (NsdManager) context.getApplicationContext().getSystemService(Context.NSD_SERVICE);
        } catch (Exception e) {
            return;
        }
        if (nsd == null) return;

        final CountDownLatch done = stopLatch != null ? stopLatch : new CountDownLatch(1);
        NsdManager.DiscoveryListener listener = new NsdManager.DiscoveryListener() {
            @Override
            public void onStartDiscoveryFailed(String serviceType, int errorCode) {
                done.countDown();
            }

            @Override
            public void onStopDiscoveryFailed(String serviceType, int errorCode) {
                done.countDown();
            }

            @Override
            public void onDiscoveryStarted(String serviceType) {}

            @Override
            public void onDiscoveryStopped(String serviceType) {
                done.countDown();
            }

            @Override
            public void onServiceFound(NsdServiceInfo serviceInfo) {
                try {
                    nsd.resolveService(serviceInfo, new NsdManager.ResolveListener() {
                        @Override
                        public void onResolveFailed(NsdServiceInfo si, int errorCode) {}

                        @Override
                        public void onServiceResolved(NsdServiceInfo si) {
                            InetAddress host = si.getHost();
                            int port = si.getPort() > 0 ? si.getPort() : DEFAULT_HTTP_PORT;
                            if (!(host instanceof Inet4Address)) return;
                            final String ip = host.getHostAddress();
                            if (ip == null || ip.isEmpty() || closed.get()) return;
                            if (manual && !queried.add("http://" + ip + ":" + port)) return;
                            new Thread(new Runnable() {
                                @Override
                                public void run() {
                                    try {
                                        DiscoveredDevice d = probeCandidate(ip, port, manual);
                                        cb.onDeviceFound(d);
                                    } catch (Exception ignored) {
                                    }
                                }
                            }).start();
                        }
                    });
                } catch (Exception ignored) {
                }
            }

            @Override
            public void onServiceLost(NsdServiceInfo serviceInfo) {}
        };

        try {
            nsd.discoverServices(MDNS_TYPE, NsdManager.PROTOCOL_DNS_SD, listener);
            done.await(timeoutMs, TimeUnit.MILLISECONDS);
        } catch (Exception ignored) {
        } finally {
            try {
                nsd.stopServiceDiscovery(listener);
            } catch (Exception ignored) {
            }
        }
    }

    private static void discoverSubnetTcp(Context context, int port, DeviceFoundCallback cb, boolean manual,
                                          Set<String> queried, AtomicBoolean stopSubnet, CountDownLatch subnetStop) {
        List<String> targets = collectLocalSubnetTargets(context, 512, manual);
        if (targets.isEmpty()) return;

        int workers = Math.min(96, targets.size());
        ExecutorService pool = Executors.newFixedThreadPool(workers);
        final AtomicInteger remaining = new AtomicInteger(targets.size());
        for (final String ip : targets) {
            pool.submit(new Runnable() {
                @Override
                public void run() {
                    try {
                        if (stopSubnet.get() || Thread.currentThread().isInterrupted()) return;
                        String endpoint = "http://" + ip + ":" + port;
                        if (manual && queried.contains(endpoint)) return;
                        try (Socket s = KindleBoxApi.connectLanSocket(ip, port, manual ? 320 : 260)) {
                            // Port accepted TCP connection.
                        } catch (Exception e) {
                            return;
                        }
                        if (stopSubnet.get() || Thread.currentThread().isInterrupted() || (manual && !queried.add(endpoint))) return;
                        try {
                            DiscoveredDevice d = probeCandidate(ip, port, manual);
                            cb.onDeviceFound(d);
                        } catch (SocketTimeoutException e) {
                            DiscoveredDevice lite = KindleBoxApi.probeLiteInfo(ip, port, 1000, 2000);
                            if (lite != null) {
                                cb.onDeviceFound(lite);
                            }
                        } catch (Exception ignored) {
                        }
                    } finally {
                        if (remaining.decrementAndGet() == 0) subnetStop.countDown();
                    }
                }
            });
        }
        pool.shutdown();
        try {
            subnetStop.await(manual ? 3200 : 2200, TimeUnit.MILLISECONDS);
        } catch (InterruptedException ignored) {
        } finally {
            stopSubnet.set(true);
            pool.shutdownNow();
        }
    }

    static DiscoveredDevice probeCandidate(String ip, int port, boolean manual) throws java.io.IOException {
        return manual ? KindleBoxApi.probeInfo(ip, port, 1200, 2500) : KindleBoxApi.probeInfo(ip, port, 900, 1800);
    }

    public static DiscoveredDevice parseUdpReply(String rawJson, String senderIp, String expectedNonce) {
        if (rawJson == null || rawJson.trim().isEmpty()) return null;
        try {
            JSONObject obj = new JSONObject(rawJson);
            if (!MAGIC_RESP.equals(obj.optString("magic"))) return null;
            String nonce = obj.optString("nonce", "");
            if (expectedNonce != null && !expectedNonce.isEmpty() && !nonce.isEmpty() && !expectedNonce.equals(nonce)) {
                return null;
            }
            DiscoveredDevice d = KindleBoxApi.parsePeerJson(obj, senderIp, DEFAULT_HTTP_PORT);
            if (d.deviceId.isEmpty()) {
                d.deviceId = d.ip + ":" + d.port;
            }
            return d;
        } catch (Exception ignored) {
            return null;
        }
    }

    private static List<InetAddress> collectBroadcastTargets() {
        Set<InetAddress> addrs = new LinkedHashSet<>();
        try {
            Enumeration<NetworkInterface> ifaces = NetworkInterface.getNetworkInterfaces();
            while (ifaces != null && ifaces.hasMoreElements()) {
                NetworkInterface nif = ifaces.nextElement();
                if (!nif.isUp() || nif.isLoopback() || nif.isPointToPoint()) continue;
                for (InterfaceAddress ia : nif.getInterfaceAddresses()) {
                    if (!(ia.getAddress() instanceof Inet4Address)) continue;
                    InetAddress bcast = ia.getBroadcast();
                    if (bcast != null) {
                        addrs.add(bcast);
                    }
                    // On some Android hotspot AP interfaces getBroadcast() returns null; compute /24 directed broadcast.
                    byte[] raw = ia.getAddress().getAddress();
                    if (isPrivateIPv4Bytes(raw)) {
                        try {
                            byte[] b = new byte[]{raw[0], raw[1], raw[2], (byte) 255};
                            addrs.add(InetAddress.getByAddress(b));
                        } catch (Exception ignored) {
                        }
                    }
                }
            }
        } catch (Exception ignored) {
        }
        try {
            addrs.add(InetAddress.getByName("255.255.255.255"));
        } catch (Exception ignored) {
        }
        return new ArrayList<>(addrs);
    }

    private static List<String> collectLocalSubnetTargets(Context context, int maxTargets, boolean manual) {
        Set<String> localIps = new LinkedHashSet<>();
        Set<String> seenIfAddr = new LinkedHashSet<>();
        List<InterfaceNet> hotspotNets = new ArrayList<>();
        List<InterfaceNet> wifiNets = new ArrayList<>();
        List<InterfaceNet> otherNets = new ArrayList<>();

        try {
            Enumeration<NetworkInterface> ifaces = NetworkInterface.getNetworkInterfaces();
            while (ifaces != null && ifaces.hasMoreElements()) {
                NetworkInterface nif = ifaces.nextElement();
                if (!nif.isUp() || nif.isLoopback() || nif.isPointToPoint()) continue;
                String name = nif.getName() != null ? nif.getName().toLowerCase(Locale.ROOT) : "";
                // Skip cellular rmnet interfaces; focus on Wi-Fi / hotspot / Ethernet LANs.
                if (name.startsWith("rmnet") || name.startsWith("ccmni") || name.startsWith("pdp")) continue;

                for (InterfaceAddress ia : nif.getInterfaceAddresses()) {
                    if (!(ia.getAddress() instanceof Inet4Address)) continue;
                    byte[] raw = ia.getAddress().getAddress();
                    String ipStr = ia.getAddress().getHostAddress();
                    if (ipStr != null) localIps.add(ipStr);
                    if (!isPrivateIPv4Bytes(raw)) continue;

                    int prefixLen = ia.getNetworkPrefixLength();
                    if (ipStr != null) seenIfAddr.add(ipStr + "/" + prefixLen);
                    InterfaceNet net = new InterfaceNet(raw, prefixLen);
                    if (name.contains("ap") || name.contains("swlan") || name.contains("softap")
                            || name.equals("wlan1") || name.equals("wlan2")
                            || name.startsWith("tether") || name.startsWith("rndis")) {
                        hotspotNets.add(net);
                    } else if (name.startsWith("wlan") || name.startsWith("eth")) {
                        wifiNets.add(net);
                    } else {
                        otherNets.add(net);
                    }
                }
            }
        } catch (Exception ignored) {
        }

        if (context != null) {
            try {
                ConnectivityManager cm = (ConnectivityManager) context.getApplicationContext()
                        .getSystemService(Context.CONNECTIVITY_SERVICE);
                if (cm != null) {
                    Network[] networks = cm.getAllNetworks();
                    if (networks != null) {
                        for (Network net : networks) {
                            NetworkCapabilities caps = cm.getNetworkCapabilities(net);
                            if (caps == null || caps.hasTransport(NetworkCapabilities.TRANSPORT_VPN)) continue;
                            if (!caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)
                                    && !caps.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET)) {
                                continue;
                            }
                            LinkProperties lp = cm.getLinkProperties(net);
                            if (lp == null) continue;
                            for (LinkAddress la : lp.getLinkAddresses()) {
                                if (!(la.getAddress() instanceof Inet4Address)) continue;
                                byte[] raw = la.getAddress().getAddress();
                                String ipStr = la.getAddress().getHostAddress();
                                if (ipStr != null) localIps.add(ipStr);
                                if (!isPrivateIPv4Bytes(raw)) continue;
                                int prefixLen = la.getPrefixLength();
                                String key = ipStr + "/" + prefixLen;
                                if (ipStr != null && !seenIfAddr.add(key)) continue;
                                wifiNets.add(new InterfaceNet(raw, prefixLen));
                            }
                        }
                    }
                }
            } catch (Throwable ignored) {
            }
        }

        Set<String> targets = new LinkedHashSet<>();
        // Best-effort ARP neighbor table (may be restricted on newer Android SELinux).
        for (String arpIp : readArpNeighborsBestEffort(localIps)) {
            targets.add(arpIp);
            if (targets.size() >= maxTargets) return new ArrayList<>(targets);
        }

        List<InterfaceNet> ordered = new ArrayList<>();
        ordered.addAll(hotspotNets);
        ordered.addAll(wifiNets);
        ordered.addAll(otherNets);

        if (manual) {
            addManualHosts(ordered, localIps, targets, maxTargets);
            return new ArrayList<>(targets);
        }

        List<List<String>> primary = new ArrayList<>();
        Set<String> seenFirstHost = new LinkedHashSet<>();
        for (InterfaceNet net : ordered) {
            if (primary.size() >= 2) break;
            List<String> hosts = expandSlash24(net.ipv4, net.prefixLen, localIps);
            if (!hosts.isEmpty() && seenFirstHost.add(hosts.get(0))) {
                primary.add(hosts);
            }
        }
        for (int i = 0; targets.size() < maxTargets; i++) {
            boolean any = false;
            for (List<String> hosts : primary) {
                if (i >= hosts.size()) continue;
                any = true;
                targets.add(hosts.get(i));
                if (targets.size() >= maxTargets) {
                    return new ArrayList<>(targets);
                }
            }
            if (!any) break;
        }
        return new ArrayList<>(targets);
    }

    // Give hotspot and Wi-Fi interfaces a turn before extending into adjacent addresses.
    // Never expand an entire /16 or /8. Keep the same global cap as ordinary discovery.
    static void addManualHosts(List<InterfaceNet> nets, Set<String> local, Set<String> targets, int limit) {
        List<List<String>> primary = new ArrayList<>(), adjacent = new ArrayList<>();
        Set<String> seen = new LinkedHashSet<>();
        for (InterfaceNet net : nets) {
            byte[] raw = net.ipv4;
            if (!isPrivateIPv4Bytes(raw) || net.prefixLen > 30) continue;
            String base = (raw[0] & 255) + "." + (raw[1] & 255) + ".";
            int third = raw[2] & 255;
            List<String> hosts = expandSlash24(raw, net.prefixLen, local);
            if (hosts.isEmpty() || !seen.add(hosts.get(0))) continue;
            primary.add(hosts);
            if (net.prefixLen > 0 && net.prefixLen < 24) {
                List<String> extra = new ArrayList<>();
                // .0 and .255 can be hosts inside a larger network.
                int mask = (1 << Math.min(8, 24 - net.prefixLen)) - 1;
                for (int c : new int[]{third, third ^ 1}) {
                    int start = (c & mask) == 0 ? 1 : 0;
                    int end = (c & mask) == mask ? 254 : 255;
                    for (int i = start; i <= end; i++) {
                        if (c == third && i > 0 && i < 255) continue;
                        String ip = base + c + "." + i;
                        if (!local.contains(ip)) extra.add(ip);
                    }
                }
                adjacent.add(extra);
            }
        }
        for (List<List<String>> group : java.util.Arrays.asList(primary, adjacent)) {
            for (int i = 0; targets.size() < limit; i++) {
                boolean any = false;
                for (List<String> hosts : group) {
                    if (i >= hosts.size()) continue;
                    any = true;
                    targets.add(hosts.get(i));
                    if (targets.size() >= limit) return;
                }
                if (!any) break;
            }
        }
    }

    public static List<String> collectLanHosts(int maxTargets) {
        return collectLocalSubnetTargets(null, maxTargets > 0 ? maxTargets : 254, false);
    }

    public static String pickLocalLanIp() {
        String hotspotIp = "";
        String wifiIp = "";
        String otherIp = "";
        try {
            Enumeration<NetworkInterface> ifaces = NetworkInterface.getNetworkInterfaces();
            while (ifaces != null && ifaces.hasMoreElements()) {
                NetworkInterface nif = ifaces.nextElement();
                if (!nif.isUp() || nif.isLoopback() || nif.isPointToPoint()) continue;
                String name = nif.getName() != null ? nif.getName().toLowerCase(Locale.ROOT) : "";
                if (name.startsWith("rmnet") || name.startsWith("ccmni") || name.startsWith("pdp")) continue;
                for (InterfaceAddress ia : nif.getInterfaceAddresses()) {
                    if (!(ia.getAddress() instanceof Inet4Address)) continue;
                    byte[] raw = ia.getAddress().getAddress();
                    if (!isPrivateIPv4Bytes(raw)) continue;
                    String ip = ia.getAddress().getHostAddress();
                    if (ip == null || ip.trim().isEmpty()) continue;
                    if (name.contains("ap") || name.contains("swlan") || name.contains("softap")) {
                        if (hotspotIp.isEmpty()) hotspotIp = ip;
                    } else if (name.startsWith("wlan") || name.startsWith("eth")) {
                        if (wifiIp.isEmpty()) wifiIp = ip;
                    } else if (otherIp.isEmpty()) {
                        otherIp = ip;
                    }
                }
            }
        } catch (Exception ignored) {
        }
        if (!hotspotIp.isEmpty()) return hotspotIp;
        if (!wifiIp.isEmpty()) return wifiIp;
        return otherIp;
    }

    public static List<String> expandSlash24(byte[] ip, int prefixLen, Set<String> excludeIps) {
        if (ip == null || ip.length != 4 || !isPrivateIPv4Bytes(ip)) {
            return Collections.emptyList();
        }
        int a = ip[0] & 0xFF;
        int b = ip[1] & 0xFF;
        int c = ip[2] & 0xFF;
        int d = ip[3] & 0xFF;

        int start = 1;
        int end = 254;
        if (prefixLen > 24 && prefixLen <= 30) {
            int hostBits = 32 - prefixLen;
            int blockSize = 1 << hostBits;
            int netStart = d & ~(blockSize - 1);
            start = netStart + 1;
            end = netStart + blockSize - 2;
        }

        List<String> out = new ArrayList<>(Math.max(0, end - start + 1));
        for (int host = start; host <= end; host++) {
            String candidate = a + "." + b + "." + c + "." + host;
            if (excludeIps != null && excludeIps.contains(candidate)) continue;
            out.add(candidate);
        }
        return out;
    }

    private static List<String> readArpNeighborsBestEffort(Set<String> localIps) {
        List<String> out = new ArrayList<>();
        try (BufferedReader br = new BufferedReader(new FileReader("/proc/net/arp"))) {
            String line;
            while ((line = br.readLine()) != null) {
                String[] fields = line.trim().split("\\s+");
                if (fields.length < 4) continue;
                String ip = fields[0];
                if ("IP".equalsIgnoreCase(ip)) continue;
                String flags = fields[2].toLowerCase(Locale.ROOT);
                String mac = fields[3].toLowerCase(Locale.ROOT);
                if ("0x0".equals(flags) || "0".equals(flags) || "00:00:00:00:00:00".equals(mac)) continue;
                if (localIps.contains(ip)) continue;
                try {
                    InetAddress addr = InetAddress.getByName(ip);
                    if (addr instanceof Inet4Address && isPrivateIPv4Bytes(addr.getAddress())) {
                        out.add(ip);
                    }
                } catch (Exception ignored) {
                }
            }
        } catch (Exception ignored) {
        }
        return out;
    }

    private static boolean isPrivateIPv4Bytes(byte[] raw) {
        if (raw == null || raw.length != 4) return false;
        int b0 = raw[0] & 0xFF;
        int b1 = raw[1] & 0xFF;
        return b0 == 10 || (b0 == 172 && b1 >= 16 && b1 <= 31) || (b0 == 192 && b1 == 168);
    }

    static final class InterfaceNet {
        final byte[] ipv4;
        final int prefixLen;

        InterfaceNet(byte[] ipv4, int prefixLen) {
            this.ipv4 = ipv4;
            this.prefixLen = prefixLen;
        }
    }
}
