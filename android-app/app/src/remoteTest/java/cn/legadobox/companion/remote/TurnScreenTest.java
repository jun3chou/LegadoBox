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
            Checkable toggle = (Checkable) find(root, "息屏音量键翻页");
            ((View) toggle).performClick();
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
        static final List<Integer> sentConsumer = new ArrayList<>();
        static int lastResponseOffset = -1;
        static byte[] lastResponseValue;

        @Implementation
        public boolean connect(BluetoothDevice device, boolean auto) {
            return true;
        }

        @Implementation
        public boolean addService(BluetoothGattService svc) {
            int nextId = 1;
            for (BluetoothGattCharacteristic ch : svc.getCharacteristics()) {
                if (ch.getInstanceId() == 0) {
                    ReflectionHelpers.setField(ch, "mInstance", nextId++);
                }
            }
            getGattServerCallback().onServiceAdded(0, svc);
            return true;
        }

        @Implementation
        public boolean sendResponse(BluetoothDevice d, int req, int status, int off, byte[] v) {
            lastResponseOffset = off;
            lastResponseValue = v;
            return true;
        }

        @Implementation
        public int notifyCharacteristicChanged(
                BluetoothDevice d, BluetoothGattCharacteristic c, boolean confirm, byte[] value) {
            sent.add((int) value[2]);
            sentConsumer.add((int) value[8]);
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
            assertNotNull(find(root, "My KT6 · 已连接"));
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
            assertNull(find(root, "设备管理"));
            TextView pillName = ReflectionHelpers.getField(a, "devicePillNameTv");
            View dotView = ReflectionHelpers.getField(a, "deviceDotView");
            int cWarn = ReflectionHelpers.getField(a, "cWarn");
            int cDanger = ReflectionHelpers.getField(a, "cDanger");
            assertEquals("未配对", pillName.getText().toString());
            assertEquals(cWarn, ((android.graphics.drawable.GradientDrawable) dotView.getBackground()).getColor().getDefaultColor());
            ReflectionHelpers.<View>getField(a, "connectionLabel").performClick();
            layout(root, 360, 780);
            assertNotNull(find(root, "设备管理"));
            assertNull(find(root, "首次配置请先在 Wi-Fi 中选择 Kindle"));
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
            assertEquals(cDanger, ((android.graphics.drawable.GradientDrawable) dotView.getBackground()).getColor().getDefaultColor());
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
            Checkable toggle = (Checkable) find(root, "息屏音量键翻页");
            ((View) toggle).performClick();
            waitMs(180);
            assertTrue(toggle.isChecked());
            layout(root, 360, 780);
            screenshot(root, "ready");
            View statusRow = ReflectionHelpers.getField(a, "statusRow");
            assertEquals(View.GONE, statusRow.getVisibility());
            assertNull(find(root, "Kindle Click"));
            TextView label = ReflectionHelpers.getField(a, "connectionLabel");
            assertFalse(label.isClickable());
            TextView name = ReflectionHelpers.getField(a, "devicePillNameTv");
            assertEquals("蓝牙设备 · 已连接", name.getText().toString());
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
                assertEquals(View.GONE, statusRow.getVisibility());
                assertFalse(label.isClickable());
                assertEquals("Kindle2024 青春版 · 已连接 · 86%", name.getText().toString());
                assertTrue(toggle.isChecked());
                assertSame(link, ReflectionHelpers.getField(ble, "link"));
                assertFalse(ble.press("next", false));
                find(root, "蓝牙").performClick();
                assertEquals("蓝牙设备 · 已连接", name.getText().toString());
                assertEquals("已连接", label.getText().toString());
                assertEquals(View.GONE, statusRow.getVisibility());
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

    @Test
    public void systemUnpairStopsBroadcastAndClearsPeer() {
        try (var c = Robolectric.buildActivity(RemoteTurnActivity.class)) {
            var a = c.get();
            a.setTheme(android.R.style.Theme_Material_Light_NoActionBar);
            shadowOf(a.getApplication()).grantPermissions(
                    Manifest.permission.BLUETOOTH_CONNECT,
                    Manifest.permission.BLUETOOTH_ADVERTISE);
            BluetoothAdapter adapter = BluetoothAdapter.getDefaultAdapter();
            shadowOf(adapter).setState(BluetoothAdapter.STATE_ON);
            shadowOf(adapter).setIsMultipleAdvertisementSupported(true);
            RemotePrefs.setBluetooth(a, true);
            c.setup();
            BleRemote ble = BleRemote.INSTANCE;
            waitMs(100);
            ClickPeripheral link = ReflectionHelpers.getField(ble, "link");
            BluetoothDevice dev = adapter.getRemoteDevice("BB:00:00:00:00:02");
            shadowOf(dev).setBondState(BluetoothDevice.BOND_BONDED);
            BluetoothGattCharacteristic input = ReflectionHelpers.getField(link, "input");
            BluetoothGattDescriptor desc =
                    input.getDescriptor(UUID.fromString("00002902-0000-1000-8000-00805f9b34fb"));
            link.onConnectionStateChange(dev, 0, 2);
            link.onDescriptorWriteRequest(dev, 1, desc, false, true, 0, new byte[] {1, 0});
            waitMs(1300);
            assertTrue(ble.confirmed());
            assertTrue(a.getSharedPreferences("ble_peer", Context.MODE_PRIVATE).contains("subscribedPeer"));

            shadowOf(dev).setBondState(BluetoothDevice.BOND_NONE);
            Intent unpair = new Intent(BluetoothDevice.ACTION_BOND_STATE_CHANGED);
            unpair.putExtra(BluetoothDevice.EXTRA_DEVICE, dev);
            unpair.putExtra(BluetoothDevice.EXTRA_BOND_STATE, BluetoothDevice.BOND_NONE);
            unpair.putExtra(BluetoothDevice.EXTRA_PREVIOUS_BOND_STATE, BluetoothDevice.BOND_BONDED);
            a.sendBroadcast(unpair);
            waitMs(200);

            assertFalse(ble.running());
            assertFalse(ble.ready());
            assertTrue(ble.bondLost());
            assertFalse(a.getSharedPreferences("ble_peer", Context.MODE_PRIVATE).contains("subscribedPeer"));
            assertTrue(ble.state(), ble.state().contains("配对已取消"));
            ble.sync(a);
            assertFalse(ble.running());
        }
    }

    @Test
    public void unbondedReconnectDropsAfterTimeout() {
        try (var c = Robolectric.buildActivity(RemoteTurnActivity.class)) {
            var a = c.get();
            a.setTheme(android.R.style.Theme_Material_Light_NoActionBar);
            shadowOf(a.getApplication()).grantPermissions(
                    Manifest.permission.BLUETOOTH_CONNECT,
                    Manifest.permission.BLUETOOTH_ADVERTISE);
            BluetoothAdapter adapter = BluetoothAdapter.getDefaultAdapter();
            shadowOf(adapter).setState(BluetoothAdapter.STATE_ON);
            shadowOf(adapter).setIsMultipleAdvertisementSupported(true);
            RemotePrefs.setBluetooth(a, true);
            c.setup();
            BleRemote ble = BleRemote.INSTANCE;
            waitMs(100);
            ClickPeripheral link = ReflectionHelpers.getField(ble, "link");
            BluetoothDevice dev = adapter.getRemoteDevice("BB:00:00:00:00:03");
            shadowOf(dev).setBondState(BluetoothDevice.BOND_NONE);
            link.onConnectionStateChange(dev, 0, 2);
            waitMs(6200);
            assertFalse(ble.running());
            assertTrue(ble.bondLost());
            assertTrue(ble.state(), ble.state().contains("配对已失效"));
        }
    }

    @Test
    public void savedSubscriptionPromotesToConfirmedOnSend() {
        try (var c = Robolectric.buildActivity(RemoteTurnActivity.class)) {
            var a = c.get();
            a.setTheme(android.R.style.Theme_Material_Light_NoActionBar);
            shadowOf(a.getApplication()).grantPermissions(
                    Manifest.permission.BLUETOOTH_CONNECT,
                    Manifest.permission.BLUETOOTH_ADVERTISE);
            Gatt.sent.clear();
            BluetoothAdapter adapter = BluetoothAdapter.getDefaultAdapter();
            shadowOf(adapter).setState(BluetoothAdapter.STATE_ON);
            shadowOf(adapter).setIsMultipleAdvertisementSupported(true);
            RemotePrefs.setBluetooth(a, true);
            c.setup();
            BleRemote ble = BleRemote.INSTANCE;
            waitMs(100);
            ClickPeripheral link = ReflectionHelpers.getField(ble, "link");
            BluetoothDevice dev = adapter.getRemoteDevice("BB:00:00:00:00:04");
            shadowOf(dev).setBondState(BluetoothDevice.BOND_BONDED);
            shadowOf(adapter).setBondedDevices(Collections.singleton(dev));
            BluetoothGattCharacteristic input = ReflectionHelpers.getField(link, "input");
            BluetoothGattDescriptor desc =
                    input.getDescriptor(UUID.fromString("00002902-0000-1000-8000-00805f9b34fb"));
            link.onConnectionStateChange(dev, 0, 2);
            link.onDescriptorWriteRequest(dev, 1, desc, false, true, 0, new byte[] {1, 0});
            waitMs(1300);
            assertTrue(ble.confirmed());

            // Simulate disconnect & reconnect without re-writing CCC.
            link.onConnectionStateChange(dev, 0, BluetoothProfile.STATE_DISCONNECTED);
            waitMs(100);
            link.onConnectionStateChange(dev, 0, BluetoothProfile.STATE_CONNECTED);
            waitMs(3500);
            assertTrue(ble.ready());
            assertTrue(ble.confirmed());
            assertEquals("已连接", ble.state());
            assertEquals(Collections.singletonList(0), Gatt.sent);

            assertTrue(ble.press("next", false));
            waitMs(200);
            assertEquals(Arrays.asList(0, 78, 0), Gatt.sent);
        }
    }

    @Test
    public void disabledCardIgnoresTouchAnimationAndOpensSheet() {
        try (var c = Robolectric.buildActivity(RemoteTurnActivity.class)) {
            var a = c.get();
            a.setTheme(android.R.style.Theme_Material_Light_NoActionBar);
            shadowOf(a.getApplication()).grantPermissions(
                    Manifest.permission.BLUETOOTH_CONNECT,
                    Manifest.permission.BLUETOOTH_ADVERTISE);
            BluetoothAdapter adapter = BluetoothAdapter.getDefaultAdapter();
            shadowOf(adapter).setState(BluetoothAdapter.STATE_ON);
            shadowOf(adapter).setIsMultipleAdvertisementSupported(true);
            RemotePrefs.setBluetooth(a, true);
            c.setup();
            View root = ((ViewGroup) a.findViewById(android.R.id.content)).getChildAt(0);
            layout(root, 360, 780);
            View next = find(root, "下一页");
            assertFalse(next.isEnabled());
            long t = SystemClock.uptimeMillis();
            next.dispatchTouchEvent(MotionEvent.obtain(t, t, MotionEvent.ACTION_DOWN, 20f, 20f, 0));
            assertEquals(1f, next.getScaleX(), 0.001f);
            next.dispatchTouchEvent(MotionEvent.obtain(t, t + 20, MotionEvent.ACTION_UP, 20f, 20f, 0));
            layout(root, 360, 780);
            assertNotNull(find(root, "设备管理"));
        }
    }

    @Test
    public void switchDeviceRefreshesSheetInPlace() {
        try (var c = Robolectric.buildActivity(RemoteTurnActivity.class)) {
            var a = c.get();
            a.setTheme(android.R.style.Theme_Material_Light_NoActionBar);
            shadowOf(a.getApplication()).grantPermissions(
                    Manifest.permission.BLUETOOTH_CONNECT,
                    Manifest.permission.BLUETOOTH_ADVERTISE);
            BluetoothAdapter adapter = BluetoothAdapter.getDefaultAdapter();
            shadowOf(adapter).setState(BluetoothAdapter.STATE_ON);
            shadowOf(adapter).setIsMultipleAdvertisementSupported(true);
            RemotePrefs.setBluetooth(a, true);
            c.setup();
            BleRemote ble = BleRemote.INSTANCE;
            waitMs(100);
            ClickPeripheral link = ReflectionHelpers.getField(ble, "link");
            BluetoothDevice dev = adapter.getRemoteDevice("BB:00:00:00:00:05");
            shadowOf(dev).setBondState(BluetoothDevice.BOND_BONDED);
            BluetoothGattCharacteristic input = ReflectionHelpers.getField(link, "input");
            BluetoothGattDescriptor desc =
                    input.getDescriptor(UUID.fromString("00002902-0000-1000-8000-00805f9b34fb"));
            link.onConnectionStateChange(dev, 0, 2);
            link.onDescriptorWriteRequest(dev, 1, desc, false, true, 0, new byte[] {1, 0});
            waitMs(1300);
            assertTrue(ble.confirmed());

            View root = ((ViewGroup) a.findViewById(android.R.id.content)).getChildAt(0);
            TextView label = ReflectionHelpers.getField(a, "connectionLabel");
            assertFalse(label.isClickable());
            TextView pillName = ReflectionHelpers.getField(a, "devicePillNameTv");
            ((View) pillName.getParent()).performClick();
            layout(root, 360, 780);
            TextView reconnectBtn = ReflectionHelpers.getField(a, "pairingAction");
            assertNotNull(reconnectBtn);
            assertTrue(reconnectBtn.isShown());
            assertEquals("重新连接", reconnectBtn.getText().toString());
            int cInk = ReflectionHelpers.getField(a, "cInk");
            assertEquals(cInk, reconnectBtn.getCurrentTextColor());
            View switchBtn = find(root, "更换设备并重新配对");
            assertNotNull(switchBtn);
            assertTrue(switchBtn.isShown());
            switchBtn.performClick();
            layout(root, 360, 780);
            assertNotNull(find(root, "更换配对设备"));
            assertNotNull(find(root, "已处理，开始重新配对"));
            assertTrue(a.getSharedPreferences("ble_peer", Context.MODE_PRIVATE).contains("subscribedPeer"));

            find(root, "取消").performClick();
            layout(root, 360, 780);
            assertNotNull(find(root, "设备管理"));
            assertTrue(a.getSharedPreferences("ble_peer", Context.MODE_PRIVATE).contains("subscribedPeer"));

            find(root, "更换设备并重新配对").performClick();
            layout(root, 360, 780);
            find(root, "已处理，开始重新配对").performClick();
            waitMs(100);
            layout(root, 360, 780);
            assertNotNull(find(root, "设备管理"));
            assertTrue(ble.pairingSeconds() > 115);
            assertFalse(a.getSharedPreferences("ble_peer", Context.MODE_PRIVATE).contains("subscribedPeer"));
        }
    }

    @Test
    public void primaryScreenHasCloakCardAndSettingsDoesNot() {
        try (var c = Robolectric.buildActivity(RemoteTurnActivity.class)) {
            var a = c.get();
            a.setTheme(android.R.style.Theme_Material_Light_NoActionBar);
            shadowOf(a.getApplication()).grantPermissions(
                    Manifest.permission.BLUETOOTH_CONNECT,
                    Manifest.permission.BLUETOOTH_ADVERTISE);
            BluetoothAdapter adapter = BluetoothAdapter.getDefaultAdapter();
            shadowOf(adapter).setState(BluetoothAdapter.STATE_ON);
            shadowOf(adapter).setIsMultipleAdvertisementSupported(true);
            RemotePrefs.setBluetooth(a, true);
            c.setup();
            View root = ((ViewGroup) a.findViewById(android.R.id.content)).getChildAt(0);
            layout(root, 360, 780);

            View cloakCard = find(root, "黑屏触控");
            assertNotNull(cloakCard);
            assertTrue(cloakCard.getAlpha() < 1f);
            cloakCard.performClick();
            assertFalse((boolean) ReflectionHelpers.getField(a, "cloakActive"));

            find(root, "Wi-Fi").performClick();
            layout(root, 360, 780);
            assertEquals(1f, cloakCard.getAlpha(), 0.001f);
            find(root, "翻页设置").performClick();
            layout(root, 360, 780);
            assertNull(find(root, "黑屏触控板"));
            a.onBackPressed();
            layout(root, 360, 780);

            cloakCard.performClick();
            assertTrue((boolean) ReflectionHelpers.getField(a, "cloakActive"));
        }
    }

    @Test
    public void readReportMapBlobUsesZeroResponseOffset() {
        try (var c = Robolectric.buildActivity(RemoteTurnActivity.class)) {
            var a = c.get();
            a.setTheme(android.R.style.Theme_Material_Light_NoActionBar);
            shadowOf(a.getApplication()).grantPermissions(
                    Manifest.permission.BLUETOOTH_CONNECT,
                    Manifest.permission.BLUETOOTH_ADVERTISE);
            BluetoothAdapter adapter = BluetoothAdapter.getDefaultAdapter();
            shadowOf(adapter).setState(BluetoothAdapter.STATE_ON);
            shadowOf(adapter).setIsMultipleAdvertisementSupported(true);
            RemotePrefs.setBluetooth(a, true);
            c.setup();
            BleRemote ble = BleRemote.INSTANCE;
            waitMs(100);
            ClickPeripheral link = ReflectionHelpers.getField(ble, "link");
            BluetoothDevice dev = adapter.getRemoteDevice("BB:00:00:00:00:06");
            BluetoothGattCharacteristic mapChar = new BluetoothGattCharacteristic(
                    UUID.fromString("00002a4b-0000-1000-8000-00805f9b34fb"),
                    BluetoothGattCharacteristic.PROPERTY_READ,
                    BluetoothGattCharacteristic.PERMISSION_READ_ENCRYPTED);
            Gatt.lastResponseOffset = -1;
            Gatt.lastResponseValue = null;
            link.onCharacteristicReadRequest(dev, 1, 22, mapChar);
            waitMs(50);
            byte[] full = PageHid.map();
            assertEquals(0, Gatt.lastResponseOffset);
            assertNotNull(Gatt.lastResponseValue);
            assertEquals(full.length - 22, Gatt.lastResponseValue.length);
            assertEquals(full[22], Gatt.lastResponseValue[0]);
        }
    }

    @Test
    public void longPressNextCardSendsPowerWithoutTurningPage() {
        try (var c = Robolectric.buildActivity(RemoteTurnActivity.class)) {
            var a = c.get();
            a.setTheme(android.R.style.Theme_Material_Light_NoActionBar);
            shadowOf(a.getApplication()).grantPermissions(
                    Manifest.permission.BLUETOOTH_CONNECT,
                    Manifest.permission.BLUETOOTH_ADVERTISE);
            Gatt.sent.clear();
            Gatt.sentConsumer.clear();
            BluetoothAdapter adapter = BluetoothAdapter.getDefaultAdapter();
            shadowOf(adapter).setState(BluetoothAdapter.STATE_ON);
            shadowOf(adapter).setIsMultipleAdvertisementSupported(true);
            RemotePrefs.setBluetooth(a, true);
            c.setup();
            BleRemote ble = BleRemote.INSTANCE;
            waitMs(100);
            ClickPeripheral link = ReflectionHelpers.getField(ble, "link");
            BluetoothDevice dev = adapter.getRemoteDevice("BB:00:00:00:00:07");
            shadowOf(dev).setBondState(BluetoothDevice.BOND_BONDED);
            BluetoothGattCharacteristic input = ReflectionHelpers.getField(link, "input");
            BluetoothGattDescriptor desc =
                    input.getDescriptor(UUID.fromString("00002902-0000-1000-8000-00805f9b34fb"));
            link.onConnectionStateChange(dev, 0, 2);
            link.onDescriptorWriteRequest(dev, 1, desc, false, true, 0, new byte[] {1, 0});
            waitMs(1300);
            assertTrue(ble.confirmed());

            View root = ((ViewGroup) a.findViewById(android.R.id.content)).getChildAt(0);
            layout(root, 360, 780);
            View next = find(root, "下一页");
            long t = SystemClock.uptimeMillis();
            next.dispatchTouchEvent(MotionEvent.obtain(t, t, MotionEvent.ACTION_DOWN, 20f, 20f, 0));
            waitMs(700);
            next.dispatchTouchEvent(MotionEvent.obtain(t, t + 700, MotionEvent.ACTION_UP, 20f, 20f, 0));
            waitMs(200);

            assertFalse(Gatt.sent.contains(PageHid.NEXT));
            assertTrue(Gatt.sentConsumer.contains(PageHid.POWER));

            find(root, "提高亮度").performClick();
            waitMs(150);
            find(root, "降低亮度").performClick();
            waitMs(150);
            assertTrue(Gatt.sentConsumer.contains(PageHid.LIGHT_UP));
            assertTrue(Gatt.sentConsumer.contains(PageHid.LIGHT_DOWN));
        }
    }

    @Test
    public void aliasAndThreeColorIndicatorWorkAcrossWifiAndBluetooth() {
        try (var c = Robolectric.buildActivity(RemoteTurnActivity.class)) {
            var a = c.get();
            a.setTheme(android.R.style.Theme_Material_Light_NoActionBar);
            shadowOf(a.getApplication()).grantPermissions(
                    Manifest.permission.BLUETOOTH_CONNECT,
                    Manifest.permission.BLUETOOTH_ADVERTISE);
            BluetoothAdapter adapter = BluetoothAdapter.getDefaultAdapter();
            shadowOf(adapter).setState(BluetoothAdapter.STATE_ON);
            shadowOf(adapter).setIsMultipleAdvertisementSupported(true);

            var offline = new RemoteModels.RemoteDeviceTarget();
            offline.deviceId = "d1";
            offline.displayName = "KT6";
            offline.online = false;
            RemotePrefs.saveDevices(a, Collections.singletonList(offline));
            c.setup();

            int cOk = ReflectionHelpers.getField(a, "cOk");
            int cWarn = ReflectionHelpers.getField(a, "cWarn");
            int cDanger = ReflectionHelpers.getField(a, "cDanger");
            View dot = ReflectionHelpers.getField(a, "deviceDotView");
            TextView pillName = ReflectionHelpers.getField(a, "devicePillNameTv");
            View statusRow = ReflectionHelpers.getField(a, "statusRow");

            assertEquals(cDanger, ((android.graphics.drawable.GradientDrawable) dot.getBackground()).getColor().getDefaultColor());
            assertEquals("KT6 · 离线", pillName.getText().toString());
            assertEquals(View.VISIBLE, statusRow.getVisibility());

            offline.online = true;
            offline.sleeping = true;
            RemotePrefs.saveDevices(a, Collections.singletonList(offline));
            ReflectionHelpers.callInstanceMethod(a, "bindAllState");
            assertEquals(cWarn, ((android.graphics.drawable.GradientDrawable) dot.getBackground()).getColor().getDefaultColor());
            assertEquals("KT6 · 已休眠", pillName.getText().toString());
            assertEquals(View.VISIBLE, statusRow.getVisibility());

            offline.sleeping = false;
            offline.batteryLevel = 86;
            RemotePrefs.saveDevices(a, Collections.singletonList(offline));
            ReflectionHelpers.callInstanceMethod(a, "bindAllState");
            assertEquals(cOk, ((android.graphics.drawable.GradientDrawable) dot.getBackground()).getColor().getDefaultColor());
            assertEquals("KT6 · 已连接 · 86%", pillName.getText().toString());
            assertEquals(View.GONE, statusRow.getVisibility());

            View root = ((ViewGroup) a.findViewById(android.R.id.content)).getChildAt(0);
            find(root, "蓝牙").performClick();
            waitMs(100);
            assertEquals(cWarn, ((android.graphics.drawable.GradientDrawable) dot.getBackground()).getColor().getDefaultColor());
            assertEquals("未配对", pillName.getText().toString());
            assertEquals(View.VISIBLE, statusRow.getVisibility());

            BleRemote ble = BleRemote.INSTANCE;
            ClickPeripheral link = ReflectionHelpers.getField(ble, "link");
            BluetoothDevice dev = adapter.getRemoteDevice("BB:00:00:00:00:08");
            shadowOf(dev).setBondState(BluetoothDevice.BOND_BONDED);
            shadowOf(dev).setName("Kindle");
            shadowOf(dev).setAlias("我的KT6");
            BluetoothGattCharacteristic input = ReflectionHelpers.getField(link, "input");
            BluetoothGattDescriptor desc =
                    input.getDescriptor(UUID.fromString("00002902-0000-1000-8000-00805f9b34fb"));
            link.onConnectionStateChange(dev, 0, 2);
            link.onDescriptorWriteRequest(dev, 1, desc, false, true, 0, new byte[] {1, 0});
            waitMs(1300);

            assertEquals(cOk, ((android.graphics.drawable.GradientDrawable) dot.getBackground()).getColor().getDefaultColor());
            assertEquals("我的KT6 · 已连接", pillName.getText().toString());
            assertEquals(View.GONE, statusRow.getVisibility());

            find(root, "退出翻页遥控").performClick();
            assertTrue(a.isFinishing());
            assertNull(org.robolectric.shadows.ShadowToast.getTextOfLatestToast());
            assertEquals("已退出蓝牙翻页，重新进入即可继续使用",
                    RemoteTurnActivity.consumePendingExitToast());
            assertEquals("", RemoteTurnActivity.consumePendingExitToast());
        }
    }

    private static MotionEvent twoFingerEvent(long downTime, int action, float y0, float y1) {
        MotionEvent.PointerProperties[] props = new MotionEvent.PointerProperties[2];
        MotionEvent.PointerCoords[] coords = new MotionEvent.PointerCoords[2];
        for (int i = 0; i < 2; i++) {
            props[i] = new MotionEvent.PointerProperties();
            props[i].id = i;
            props[i].toolType = MotionEvent.TOOL_TYPE_FINGER;
            coords[i] = new MotionEvent.PointerCoords();
            coords[i].x = 120f + i * 60f;
            coords[i].y = i == 0 ? y0 : y1;
            coords[i].pressure = 1f;
            coords[i].size = 1f;
        }
        return MotionEvent.obtain(downTime, downTime + 20L, action, 2, props, coords,
                0, 0, 1f, 1f, 0, 0, InputDevice.SOURCE_TOUCHSCREEN, 0);
    }

    @Test
    public void cloakTwoFingerVerticalSlideAdjustsBrightnessInBleAndWifi() {
        try (var c = Robolectric.buildActivity(RemoteTurnActivity.class)) {
            var a = c.get();
            a.setTheme(android.R.style.Theme_Material_Light_NoActionBar);
            shadowOf(a.getApplication()).grantPermissions(
                    Manifest.permission.BLUETOOTH_CONNECT,
                    Manifest.permission.BLUETOOTH_ADVERTISE);
            Gatt.sent.clear();
            Gatt.sentConsumer.clear();
            BluetoothAdapter adapter = BluetoothAdapter.getDefaultAdapter();
            shadowOf(adapter).setState(BluetoothAdapter.STATE_ON);
            shadowOf(adapter).setIsMultipleAdvertisementSupported(true);
            RemotePrefs.setBluetooth(a, true);
            c.setup();
            BleRemote ble = BleRemote.INSTANCE;
            waitMs(100);
            ClickPeripheral link = ReflectionHelpers.getField(ble, "link");
            BluetoothDevice dev = adapter.getRemoteDevice("BB:00:00:00:00:09");
            shadowOf(dev).setBondState(BluetoothDevice.BOND_BONDED);
            BluetoothGattCharacteristic input = ReflectionHelpers.getField(link, "input");
            BluetoothGattDescriptor desc =
                    input.getDescriptor(UUID.fromString("00002902-0000-1000-8000-00805f9b34fb"));
            link.onConnectionStateChange(dev, 0, 2);
            link.onDescriptorWriteRequest(dev, 1, desc, false, true, 0, new byte[] {1, 0});
            waitMs(1300);
            assertTrue(ble.confirmed());

            ReflectionHelpers.callInstanceMethod(a, "enterCloakMode");
            View cloak = ReflectionHelpers.getField(a, "cloakOverlay");
            TextView pulse = ReflectionHelpers.getField(a, "cloakPulseTv");

            long t = SystemClock.uptimeMillis();
            cloak.dispatchTouchEvent(MotionEvent.obtain(t, t, MotionEvent.ACTION_DOWN, 120f, 300f, 0));
            cloak.dispatchTouchEvent(twoFingerEvent(t,
                    MotionEvent.ACTION_POINTER_DOWN | (1 << MotionEvent.ACTION_POINTER_INDEX_SHIFT),
                    300f, 300f));
            cloak.dispatchTouchEvent(twoFingerEvent(t + 10L, MotionEvent.ACTION_MOVE, 260f, 260f));
            assertEquals("亮度 +", pulse.getText().toString());
            waitMs(150);
            cloak.dispatchTouchEvent(twoFingerEvent(t + 20L, MotionEvent.ACTION_MOVE, 300f, 300f));
            assertEquals("亮度 −", pulse.getText().toString());
            cloak.dispatchTouchEvent(twoFingerEvent(t + 30L,
                    MotionEvent.ACTION_POINTER_UP | (1 << MotionEvent.ACTION_POINTER_INDEX_SHIFT),
                    300f, 300f));
            cloak.dispatchTouchEvent(MotionEvent.obtain(t, t + 40L, MotionEvent.ACTION_UP, 120f, 300f, 0));
            waitMs(250);

            assertTrue(Gatt.sentConsumer.contains(PageHid.LIGHT_UP));
            assertTrue(Gatt.sentConsumer.contains(PageHid.LIGHT_DOWN));
            assertFalse(Gatt.sent.contains(PageHid.NEXT));
            assertFalse(Gatt.sent.contains(PageHid.PREVIOUS));

            // Switch to Wi-Fi and verify continuous absolute brightness feedback without turning pages
            ReflectionHelpers.callInstanceMethod(a, "exitCloakMode",
                    org.robolectric.util.ReflectionHelpers.ClassParameter.from(boolean.class, false));
            var wifiTarget = new RemoteModels.RemoteDeviceTarget();
            wifiTarget.deviceId = "wifi-cloak";
            wifiTarget.displayName = "KT6";
            wifiTarget.online = true;
            RemotePrefs.saveDevices(a, Collections.singletonList(wifiTarget));
            View root = ((ViewGroup) a.findViewById(android.R.id.content)).getChildAt(0);
            find(root, "Wi-Fi").performClick();
            ReflectionHelpers.setField(a, "wifiCachedLight", 10);
            ReflectionHelpers.callInstanceMethod(a, "enterCloakMode");

            long t2 = SystemClock.uptimeMillis();
            cloak.dispatchTouchEvent(MotionEvent.obtain(t2, t2, MotionEvent.ACTION_DOWN, 120f, 300f, 0));
            cloak.dispatchTouchEvent(twoFingerEvent(t2,
                    MotionEvent.ACTION_POINTER_DOWN | (1 << MotionEvent.ACTION_POINTER_INDEX_SHIFT),
                    300f, 300f));
            cloak.dispatchTouchEvent(twoFingerEvent(t2 + 10L, MotionEvent.ACTION_MOVE, 270f, 270f));
            assertEquals("亮度 13 / 24", pulse.getText().toString());
            assertEquals(Integer.valueOf(13), ReflectionHelpers.getField(a, "wifiCachedLight"));
            cloak.dispatchTouchEvent(twoFingerEvent(t2 + 20L,
                    MotionEvent.ACTION_POINTER_UP | (1 << MotionEvent.ACTION_POINTER_INDEX_SHIFT),
                    270f, 270f));
            cloak.dispatchTouchEvent(MotionEvent.obtain(t2, t2 + 30L, MotionEvent.ACTION_UP, 120f, 270f, 0));
        }
    }
}
