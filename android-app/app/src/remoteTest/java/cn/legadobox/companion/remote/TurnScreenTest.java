package cn.legadobox.companion.remote;

import static org.junit.Assert.*;
import static org.robolectric.Shadows.shadowOf;

import android.Manifest;
import cn.legadobox.companion.net.KindleBoxApi.TurnPageResult;
import android.bluetooth.*;
import android.content.*;
import android.content.pm.PackageManager;
import android.graphics.*;
import android.os.*;
import android.view.*;
import android.widget.*;

import org.junit.Test;
import org.junit.runner.RunWith;
import org.robolectric.Robolectric;
import org.robolectric.RobolectricTestRunner;
import org.robolectric.annotation.*;
import org.robolectric.shadows.ShadowBluetoothGattServer;
import org.robolectric.util.ReflectionHelpers;

import java.io.*;
import java.util.*;
import java.util.concurrent.TimeUnit;

@RunWith(RobolectricTestRunner.class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(
        shadows = {TurnScreenTest.Gatt.class},
        manifest = Config.NONE,
        sdk = 35,
        qualifiers = "zh-rCN-w360dp-h780dp-mdpi")
public class TurnScreenTest {
    private static View find(View root, String text) {
        if (text.contentEquals(
                root.getContentDescription() == null ? "" : root.getContentDescription()))
            return root;
        if (!text.equals("息屏音量键翻页")
                && root instanceof TextView
                && text.contentEquals(((TextView) root).getText())) return root;
        if (root instanceof ViewGroup) {
            ViewGroup g = (ViewGroup) root;
            for (int i = 0; i < g.getChildCount(); i++) {
                View found = find(g.getChildAt(i), text);
                if (found != null) return found;
            }
        }
        return null;
    }

    private void layout(View root, int w, int h) {
        root.measure(
                View.MeasureSpec.makeMeasureSpec(w, View.MeasureSpec.EXACTLY),
                View.MeasureSpec.makeMeasureSpec(h, View.MeasureSpec.EXACTLY));
        root.layout(0, 0, w, h);
        shadowOf(Looper.getMainLooper()).idleFor(850, TimeUnit.MILLISECONDS);
    }

    private void screenshot(View root, String name) throws Exception {
        Bitmap bitmap =
                Bitmap.createBitmap(root.getWidth(), root.getHeight(), Bitmap.Config.ARGB_8888);
        root.draw(new Canvas(bitmap));
        File dir = new File("build/reports/remote-screen");
        if (!dir.isDirectory()) assertTrue(dir.mkdirs());
        try (OutputStream out = new FileOutputStream(new File(dir, name + ".png"))) {
            bitmap.compress(Bitmap.CompressFormat.PNG, 100, out);
        }
    }

    @Test
    public void permissionAndMode() throws Exception {
        try (var c = Robolectric.buildActivity(RemoteTurnActivity.class)) {
            RemoteTurnActivity a = c.get();
            a.setTheme(android.R.style.Theme_Material_Light_NoActionBar);
            c.setup();
            View root = ((ViewGroup) a.findViewById(android.R.id.content)).getChildAt(0);
            layout(root, 360, 780);
            assertFalse(RemotePrefs.useBluetooth(a));
            assertTrue(find(root, "Wi-Fi").isSelected());
            screenshot(root, "wifi");
            Switch toggle = (Switch) find(root, "息屏音量键翻页");
            toggle.performClick();
            a.onRequestPermissionsResult(
                    2001,
                    new String[] {Manifest.permission.POST_NOTIFICATIONS},
                    new int[] {PackageManager.PERMISSION_DENIED});
            assertFalse(toggle.isChecked());
            assertFalse(RemotePrefs.isBgActive(a));
            find(root, "蓝牙").performClick();
            a.onRequestPermissionsResult(
                    2002,
                    new String[] {Manifest.permission.BLUETOOTH_CONNECT},
                    new int[] {PackageManager.PERMISSION_DENIED});
            assertTrue(RemotePrefs.useBluetooth(a));
            assertFalse(find(root, "下一页").isEnabled());
            assertFalse(BleRemote.INSTANCE.ready());
            assertTrue(find(root, "蓝牙").isSelected());
            layout(root, 360, 780);
            screenshot(root, "bluetooth");
            find(root, "Wi-Fi").performClick();
            assertFalse(RemotePrefs.useBluetooth(a));
            assertTrue(find(root, "下一页").isEnabled());
            assertFalse(BleRemote.INSTANCE.running());
        }
    }

    @Test
    @Config(qualifiers = "zh-rCN-w320dp-h568dp-night-mdpi")
    public void compactLayout() throws Exception {
        try (var c = Robolectric.buildActivity(RemoteTurnActivity.class)) {
            RemoteTurnActivity a = c.get();
            a.setTheme(android.R.style.Theme_Material_NoActionBar);
            c.setup();
            View root = ((ViewGroup) a.findViewById(android.R.id.content)).getChildAt(0);
            layout(root, 320, 568);
            assertTrue(find(root, "上一页").getHeight() >= 74);
            assertTrue(find(root, "下一页").getHeight() > find(root, "上一页").getHeight());
            screenshot(root, "compact");
        }
    }

    @Implements(BluetoothGattServer.class)
    public static class Gatt extends ShadowBluetoothGattServer {
        static final List<Integer> sent = new ArrayList<>();

        @Implementation
        public boolean connect(BluetoothDevice device, boolean auto) {
            return true;
        }

        @Implementation
        public boolean addService(BluetoothGattService svc) {
            getGattServerCallback().onServiceAdded(0, svc);
            return true;
        }

        @Implementation
        public boolean sendResponse(BluetoothDevice d, int req, int status, int off, byte[] v) {
            return true;
        }

        @Implementation
        public int notifyCharacteristicChanged(
                BluetoothDevice d, BluetoothGattCharacteristic c, boolean confirm, byte[] value) {
            sent.add((int) value[2]);
            getGattServerCallback().onNotificationSent(d, 0);
            return 0;
        }
    }

    private void waitMs(long ms) {
        shadowOf(Looper.getMainLooper()).idleFor(ms, TimeUnit.MILLISECONDS);
    }

    @Test
    public void notificationStopLeavesForegroundOnly() {
        try (var c = Robolectric.buildActivity(RemoteTurnActivity.class).setup()) {
            RemoteTurnActivity a = c.get();
            RemotePrefs.setBgActive(a, true);
            new RemoteNotificationReceiver()
                    .onReceive(a, new Intent(RemoteVolumeService.ACTION_STOP));
            waitMs(50);
            assertFalse(RemotePrefs.isBgActive(a));
            assertFalse(RemoteTurnDispatcher.getInstance().dispatchVolumeKey(a, true, true));
        }
    }

    @Test public void wifiReleasesOnScreenOff() throws Exception { checkRelease(true); }
    @Test public void wifiDoesNotReconnect() throws Exception { checkRelease(false); }

    private void checkRelease(boolean screenOff) throws Exception {
        try (var c = Robolectric.buildActivity(RemoteTurnActivity.class)) {
            RemoteTurnActivity a = c.get();
            a.setTheme(android.R.style.Theme_Material_Light_NoActionBar);
            shadowOf(a.getApplication())
                    .grantPermissions(
                            Manifest.permission.BLUETOOTH_CONNECT,
                            Manifest.permission.BLUETOOTH_ADVERTISE,
                            Manifest.permission.POST_NOTIFICATIONS);
            Gatt.sent.clear();
            BluetoothAdapter adapter = BluetoothAdapter.getDefaultAdapter();
            shadowOf(adapter).setState(BluetoothAdapter.STATE_ON);
            shadowOf(adapter).setIsMultipleAdvertisementSupported(true);
            RemotePrefs.setBluetooth(a, true);
            c.setup();
            BleRemote ble = BleRemote.INSTANCE;
            waitMs(100);
            assertTrue(ble.state(), ble.running());
            ClickPeripheral link = ReflectionHelpers.getField(ble, "link");
            BluetoothDevice dev = adapter.getRemoteDevice("BB:00:00:00:00:01");
            shadowOf(dev).setBondState(BluetoothDevice.BOND_BONDED);
            BluetoothGattCharacteristic input = ReflectionHelpers.getField(link, "input");
            BluetoothGattDescriptor desc =
                    input.getDescriptor(UUID.fromString("00002902-0000-1000-8000-00805f9b34fb"));
            shadowOf(dev).setName("My KT6");
            link.onConnectionStateChange(dev, 0, 2);
            link.onDescriptorWriteRequest(dev, 1, desc, false, true, 0, new byte[] {1, 0});
            waitMs(1800);
            assertTrue(ble.state(), ble.ready());
            assertEquals(0L, ble.pairingSeconds());
            View root = ((ViewGroup) a.findViewById(android.R.id.content)).getChildAt(0);
            layout(root, 360, 780);
            assertTrue(find(root, "下一页").isEnabled());
            assertNotNull(find(root, "My KT6"));
            find(root, "Wi-Fi").performClick();
            assertTrue(ble.ready());
            if (screenOff) a.sendBroadcast(new Intent(Intent.ACTION_SCREEN_OFF));
            else link.onConnectionStateChange(dev, 0, BluetoothProfile.STATE_DISCONNECTED);
            waitMs(3000);
            assertFalse(ble.running());
            assertFalse(ble.ready());
            assertTrue(Gatt.sent.isEmpty());
        }
    }

    @Test
    public void retryPairingFromOpenSheetAndStatusRow() throws Exception {
        try (var c = Robolectric.buildActivity(RemoteTurnActivity.class)) {
            RemoteTurnActivity a = c.get();
            a.setTheme(android.R.style.Theme_Material_Light_NoActionBar);
            shadowOf(a.getApplication()).grantPermissions(Manifest.permission.BLUETOOTH_CONNECT,
                    Manifest.permission.BLUETOOTH_ADVERTISE);
            BluetoothAdapter adapter = BluetoothAdapter.getDefaultAdapter();
            shadowOf(adapter).setState(BluetoothAdapter.STATE_ON);
            shadowOf(adapter).setIsMultipleAdvertisementSupported(true);
            c.setup();
            View root = ((ViewGroup) a.findViewById(android.R.id.content)).getChildAt(0);
            find(root, "蓝牙").performClick();
            layout(root, 360, 780);
            BleRemote ble = BleRemote.INSTANCE;
            assertTrue(ble.pairingSeconds() > 115);
            assertNotNull(find(root, "设备管理"));
            TextView countdown = ReflectionHelpers.getField(a, "pairingStatus");
            waitMs(1500);
            String initial = countdown.getText().toString();
            assertTrue(initial, initial.endsWith("秒"));
            waitMs(2000);
            assertNotEquals(initial, countdown.getText().toString());
            waitMs(121000);
            assertFalse(ble.running());
            assertTrue(ble.pairingTimedOut());
            ble.sync(a);
            assertFalse(ble.running());
            layout(root, 360, 780);
            screenshot(root, "pair-timeout");
            View retry = find(root, "重新配对");
            assertTrue(retry.isShown());
            retry.performClick();
            waitMs(500);
            assertTrue(ble.running());
            assertFalse(ble.pairingTimedOut());
            assertTrue(ble.pairingSeconds() > 115);
            assertFalse(retry.isShown());
            a.onBackPressed();
            waitMs(121000);
            assertFalse(ble.running());
            find(root, "配对超时 · 点此重新配对").performClick();
            waitMs(500);
            assertTrue(ble.running());
            assertTrue(ble.pairingSeconds() > 115);
        }
    }

    @Test
    public void bluetoothWithoutIP() throws Exception {
        try (var c = Robolectric.buildActivity(RemoteTurnActivity.class)) {
            RemoteTurnActivity a = c.get();
            a.setTheme(android.R.style.Theme_Material_Light_NoActionBar);
            shadowOf(a.getApplication())
                    .grantPermissions(
                            Manifest.permission.BLUETOOTH_CONNECT,
                            Manifest.permission.BLUETOOTH_ADVERTISE,
                            Manifest.permission.POST_NOTIFICATIONS);
            Gatt.sent.clear();
            BluetoothAdapter adapter = BluetoothAdapter.getDefaultAdapter();
            shadowOf(adapter).setState(BluetoothAdapter.STATE_ON);
            shadowOf(adapter).setIsMultipleAdvertisementSupported(true);
            RemotePrefs.setBluetooth(a, true);
            c.setup();
            BleRemote ble = BleRemote.INSTANCE;
            waitMs(100);
            assertTrue(ble.state(), ble.running());
            ClickPeripheral link = ReflectionHelpers.getField(ble, "link");
            BluetoothDevice dev = adapter.getRemoteDevice("BB:00:00:00:00:01");
            shadowOf(dev).setBondState(BluetoothDevice.BOND_BONDED);
            BluetoothGattCharacteristic input = ReflectionHelpers.getField(link, "input");
            BluetoothGattDescriptor desc =
                    input.getDescriptor(UUID.fromString("00002902-0000-1000-8000-00805f9b34fb"));
            link.onConnectionStateChange(dev, 0, 2);
            link.onDescriptorWriteRequest(dev, 1, desc, false, true, 0, new byte[] {1, 0});
            waitMs(1800);
            assertTrue(ble.state(), ble.ready());
            assertEquals(0L, ble.pairingSeconds());
            View root = ((ViewGroup) a.findViewById(android.R.id.content)).getChildAt(0);
            layout(root, 360, 780);
            assertTrue(find(root, "下一页").isEnabled());
            int down = KeyEvent.KEYCODE_VOLUME_DOWN;
            a.dispatchKeyEvent(new KeyEvent(KeyEvent.ACTION_DOWN, down));
            waitMs(300);
            assertEquals(Arrays.asList(78, 0), Gatt.sent);
            link.onConnectionStateChange(dev, 0, 0);
            waitMs(400);
            assertFalse(ble.ready());
            assertFalse(ble.press("next", false));
            assertFalse(find(root, "下一页").isEnabled());
            assertFalse(find(root, "上一页").isEnabled());
            link.onConnectionStateChange(dev, 0, 2);
            link.onDescriptorWriteRequest(dev, 2, desc, false, true, 0, new byte[] {1, 0});
            waitMs(1800);
            assertTrue(ble.state(), ble.ready());
            assertEquals(Arrays.asList(78, 0), Gatt.sent);
            find(root, "上一页").performClick();
            waitMs(300);
            assertEquals(Arrays.asList(78, 0, 75, 0), Gatt.sent);
            Switch toggle = (Switch) find(root, "息屏音量键翻页");
            toggle.performClick();
            waitMs(180);
            assertTrue(toggle.isChecked());
            layout(root, 360, 780);
            screenshot(root, "ready");
            assertNotNull(find(root, "已连接"));
            assertNull(find(root, "Kindle Click"));
            TextView label = ReflectionHelpers.getField(a, "connectionLabel");
            TextView name = ReflectionHelpers.getField(a, "devicePillNameTv");
            Rect bleBounds = new Rect();
            View pill = (View) name.getParent();
            assertTrue(pill.getGlobalVisibleRect(bleBounds));
            assertEquals(ViewGroup.LayoutParams.WRAP_CONTENT, pill.getLayoutParams().width);
            assertEquals(root.getWidth() / 2, bleBounds.centerX(), 1);
            int normalColor = label.getCurrentTextColor();
            var wifiTarget = new RemoteModels.RemoteDeviceTarget();
            wifiTarget.deviceId = "wifi-only";
            wifiTarget.displayName = "Kindle2024 青春版";
            wifiTarget.online = true;
            wifiTarget.batteryLevel = 86;
            RemotePrefs.saveDevices(a, Collections.singletonList(wifiTarget));
            long idleStart = RemotePrefs.getLastActivityElapsedMs(a);
            for (int round = 0; round < 3; round++) {
                find(root, "Wi-Fi").performClick();
                layout(root, 360, 780);
                Rect wifiBounds = new Rect();
                assertTrue(pill.getGlobalVisibleRect(wifiBounds));
                assertTrue(wifiBounds.width() > bleBounds.width());
                assertEquals(bleBounds.centerX(), wifiBounds.centerX(), 1);
                assertEquals(bleBounds.height(), wifiBounds.height());
                assertEquals(normalColor, label.getCurrentTextColor());
                assertEquals(Gravity.CENTER, label.getGravity());
                assertEquals("已连接", label.getText().toString());
                assertTrue(name.getText().toString().contains("86%"));
                assertTrue(toggle.isChecked());
                assertSame(link, ReflectionHelpers.getField(ble, "link"));
                assertFalse(ble.press("next", false));
                find(root, "蓝牙").performClick();
                assertEquals("蓝牙设备", name.getText().toString());
                assertEquals("已连接", label.getText().toString());
                assertSame(link, ReflectionHelpers.getField(ble, "link"));
                assertTrue(ble.ready());
                assertTrue(toggle.isChecked());
                assertEquals(idleStart, RemotePrefs.getLastActivityElapsedMs(a));
            }
            var service = Robolectric.buildService(RemoteVolumeService.class).create();
            try {
                RemoteVolumeService v = service.get();
                v.onStartCommand(new Intent(RemoteVolumeService.ACTION_START), 0, 1);
                c.pause().stop();
                v.sendBroadcast(new Intent(Intent.ACTION_SCREEN_OFF));
                waitMs(400);
                assertTrue(ble.ready());
                assertEquals(0, Gatt.sent.size() % 2);
                android.media.VolumeProvider pv = ReflectionHelpers.getField(v, "volumeProvider");
                assertNotNull(pv);
                pv.onAdjustVolume(-1);
                waitMs(300);
                pv.onAdjustVolume(1);
                waitMs(300);
                assertEquals(Arrays.asList(78, 0, 75, 0, 78, 0, 75, 0), Gatt.sent);
                assertNull(ReflectionHelpers.getField(ble, "keyLock"));
                RemotePrefs.setIdleStopMinutes(a, 15);
                org.robolectric.shadows.ShadowSystemClock.advanceBy(
                        java.time.Duration.ofMinutes(16));
                new RemoteNotificationReceiver()
                        .onReceive(v, new Intent(RemoteVolumeService.ACTION_IDLE_TIMEOUT));
                waitMs(100);
                assertFalse(ble.running());
                assertFalse(RemotePrefs.isBgActive(a));
            } finally {
                service.destroy();
            }
            c.restart().start().resume();
        }
    }

    @Test
    public void wifiShowsOnlyConnectionAndDirectionAfterTurns() {
        try (var c = Robolectric.buildActivity(RemoteTurnActivity.class)) {
            var a = c.get();
            a.setTheme(android.R.style.Theme_Material_Light_NoActionBar);
            var target = new RemoteModels.RemoteDeviceTarget();
            target.deviceId = "wifi";
            target.displayName = "KT6";
            target.online = true;
            RemotePrefs.saveDevices(a, Collections.singletonList(target));
            c.setup();
            TextView label = ReflectionHelpers.getField(a, "connectionLabel");
            var ok = new TurnPageResult(true, false, false, 123L, "", "");
            a.onTurnResult(target.deviceId, "next", ok);
            a.onTurnResult(target.deviceId, "next", ok);
            assertEquals("已连接", label.getText().toString());
            ReflectionHelpers.callInstanceMethod(a, "enterCloakMode");
            TextView pulse = ReflectionHelpers.getField(a, "cloakPulseTv");
            a.onTurnResult(target.deviceId, "prev", ok);
            assertEquals("已发送 · 上一页", pulse.getText().toString());
            a.onTurnResult(target.deviceId, "next", ok);
            assertEquals("已发送 · 下一页", pulse.getText().toString());
            assertEquals("已连接", label.getText().toString());
        }
    }

    @Test
    public void wifiKeepsCalibrationAndDoesNotReceiveBluetoothKeys() throws Exception {
        var requests = new java.util.concurrent.LinkedBlockingQueue<String>();
        var http = new java.net.ServerSocket(0, 2, java.net.InetAddress.getByName("127.0.0.1"));
        var server =
                new Thread(
                        () -> {
                            try {
                                while (!http.isClosed()) {
                                    try (var socket = http.accept()) {
                                        socket.setSoTimeout(2000);
                                        var stream =
                                                new BufferedReader(
                                                        new InputStreamReader(
                                                                socket.getInputStream(), "UTF-8"));
                                        String first = stream.readLine();
                                        int length = 0;
                                        for (String line;
                                                (line = stream.readLine()) != null
                                                        && !line.isEmpty(); ) {
                                            if (line.toLowerCase(Locale.ROOT)
                                                    .startsWith("content-length:"))
                                                length =
                                                        Integer.parseInt(line.split(":")[1].trim());
                                        }
                                        if (first == null
                                                || !first.startsWith("POST /api/device/turn-page ")
                                                || length <= 0
                                                || length > 1024) break;
                                        char[] data = new char[length];
                                        int off = 0;
                                        while (off < length) {
                                            int n = stream.read(data, off, length - off);
                                            if (n < 0) throw new EOFException();
                                            off += n;
                                        }
                                        requests.add(new String(data));
                                        socket.getOutputStream()
                                                .write(
                                                        "HTTP/1.1 200 OK\r\nConnection: close\r\nContent-Length: 2\r\n\r\n{}"
                                                                .getBytes("UTF-8"));
                                    }
                                }
                            } catch (IOException e) {
                                if (!http.isClosed()) throw new AssertionError(e);
                            }
                        });
        server.setDaemon(true);
        server.start();
        try (var c = Robolectric.buildActivity(RemoteTurnActivity.class)) {
            var a = c.get();
            a.setTheme(android.R.style.Theme_Material_Light_NoActionBar);
            var target = new RemoteModels.RemoteDeviceTarget();
            target.deviceId = "local-test";
            target.displayName = "KT6";
            target.ip = "127.0.0.1";
            target.port = http.getLocalPort();
            target.batteryLevel = 86;
            target.online = true;
            RemotePrefs.saveDevices(a, Collections.singletonList(target));
            RemotePrefs.setActiveDeviceId(a, target.deviceId);
            var cfg = new RemoteModels.DeviceTapConfig();
            cfg.marginPct = 12;
            RemotePrefs.saveTapConfig(a, target.deviceId, cfg);
            c.setup();
            View root = ((ViewGroup) a.findViewById(android.R.id.content)).getChildAt(0);
            layout(root, 360, 780);
            screenshot(root, "wifi-online");
            RemotePrefs.setVolDownIsNext(a, false);
            a.dispatchKeyEvent(new KeyEvent(KeyEvent.ACTION_DOWN, KeyEvent.KEYCODE_VOLUME_DOWN));
            String data = requests.poll(3, TimeUnit.SECONDS);
            assertNotNull(data);
            var body = new org.json.JSONObject(data);
            assertEquals("prev", body.getString("direction"));
            assertEquals(0.12, body.getDouble("xRatio"), 0.0001);
            waitMs(300);
            find(root, "蓝牙").performClick();
            assertFalse(RemoteTurnDispatcher.getInstance().dispatchTurn(a, "next", false, true));
            assertNull(requests.poll(250, TimeUnit.MILLISECONDS));
        } finally {
            http.close();
            server.join(1000);
        }
    }
}
