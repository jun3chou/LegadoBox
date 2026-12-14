package cn.legadobox.companion.remote;

import static android.bluetooth.BluetoothGatt.*;
import static android.bluetooth.BluetoothGattCharacteristic.*;
import static android.bluetooth.BluetoothGattService.SERVICE_TYPE_PRIMARY;

import android.annotation.SuppressLint;
import android.bluetooth.*;
import android.bluetooth.le.*;
import android.content.Context;
import android.content.SharedPreferences;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import android.util.Base64;
import android.os.*;
import android.util.Log;

import java.nio.charset.StandardCharsets;
import java.util.ArrayDeque;
import java.util.HashMap;
import java.util.HashSet;
import java.util.Map;
import java.util.Set;
import java.util.UUID;

/** GATT server shared by the remote screen and volume service. All state transitions run on main. */
@SuppressLint("MissingPermission") // Activity requests CONNECT and ADVERTISE before start.
final class ClickPeripheral extends BluetoothGattServerCallback {
    interface Listener {
        void status(String text, boolean ready, boolean ended, boolean retryable);
        void sent(int key);
    }

    private static final String TAG = "BoxBleRemote";
    private static final UUID REPORT = uuid(0x2a4d), LEVEL = uuid(0x2a19), CONTROL = uuid(0x2a4c);
    private static final UUID MODE = uuid(0x2a4e);
    private static final UUID REF = uuid(0x2908), CCC = uuid(0x2902);
    private final Handler main = new Handler(Looper.getMainLooper());
    private final Context context;
    private final Listener listener;
    private final SharedPreferences last;
    private final String ignoredPeerToken;
    private BluetoothDevice reconnecting, unbondedPeer;
    private boolean subscriptionConfirmed, usingSavedSubscription;
    private int protocol = 1;
    private int generation;
    private final ArrayDeque<BluetoothGattService> pending = new ArrayDeque<>();
    private final Map<UUID, byte[]> values = new HashMap<>();
    private final Set<BluetoothDevice> batterySubscribers = new HashSet<>();
    private final PageHid.Sender sender = new PageHid.Sender();
    private BluetoothGattServer server;
    private BluetoothLeAdvertiser advertiser;
    private BluetoothGattCharacteristic input;
    private BluetoothDevice peer;
    private boolean closed, advertising, ready, suspended, bondLost, probing;
    private static final long PAIRING_WINDOW_MS = 120_000L;
    private long pairingDeadline;
    private boolean timedOut;
    private final Runnable pairingTimeout = () -> {
        timedOut = true;
        end("配对超时");
    };
    private final Runnable unbondedTimeout = () -> runSafely(() -> {
        if (closed || peer != null || unbondedPeer == null) return;
        BluetoothDevice stale = unbondedPeer;
        unbondedPeer = null;
        if (stale.getBondState() != BluetoothDevice.BOND_NONE) return;
        if (server != null) {
            try {
                if (server.connect(stale, false)) server.cancelConnection(stale);
            } catch (RuntimeException ignored) { }
        }
        clearSavedPeer();
        bondLost = true;
        end("配对已失效 · 请在 Kindle 取消配对后重配");
    });

    private void clearSavedPeer() {
        last.edit().clear().apply();
    }

    boolean pairingTimedOut() { return timedOut; }
    boolean bondLost() { return bondLost; }

    long pairingSeconds() {
        return Math.max(0L, pairingDeadline - SystemClock.uptimeMillis() + 999L) / 1000L;
    }
    private final Runnable sendTimeout = () -> failed("发送超时，请重新连接");
    private final Runnable startupTimeout = () -> failed("蓝牙初始化超时，请重试");

    ClickPeripheral(Context context, Listener listener) {
        this(context, "", listener);
    }

    ClickPeripheral(Context context, String ignoredPeerToken, Listener listener) {
        this.context = context.getApplicationContext();
        this.ignoredPeerToken = ignoredPeerToken == null ? "" : ignoredPeerToken;
        this.listener = listener;
        last = context.getSharedPreferences("ble_peer", Context.MODE_PRIVATE);
    }

    private static UUID uuid(int id) {
        return new UUID(((long) id << 32) | 0x1000L, 0x800000805f9b34fbL);
    }

    boolean confirmed() { return subscriptionConfirmed; }

    boolean matchesDevice(BluetoothDevice device) {
        if (device == null) return false;
        if (device.equals(peer) || device.equals(reconnecting) || device.equals(unbondedPeer)) return true;
        String saved = last.getString("subscribedPeer", "");
        return !saved.isEmpty() && saved.equals(token(device));
    }

    static boolean matchesSavedPeer(Context context, BluetoothDevice device) {
        if (context == null || device == null) return false;
        String saved = context.getApplicationContext()
                .getSharedPreferences("ble_peer", Context.MODE_PRIVATE)
                .getString("subscribedPeer", "");
        return !saved.isEmpty() && saved.equals(token(device));
    }

    static BluetoothDevice findBondedPeer(Context context, String savedToken) {
        if (context == null || savedToken == null || savedToken.isEmpty() || !BleRemote.allowed(context)) return null;
        BluetoothManager manager = context.getSystemService(BluetoothManager.class);
        BluetoothAdapter adapter = manager == null ? null : manager.getAdapter();
        if (adapter == null) return null;
        try {
            Set<BluetoothDevice> bonded = adapter.getBondedDevices();
            if (bonded == null) return null;
            for (BluetoothDevice d : bonded) {
                if (d != null && savedToken.equals(token(d))) return d;
            }
        } catch (SecurityException ignored) { }
        return null;
    }

    static String displayName(BluetoothDevice dev) {
        if (dev == null) return null;
        try {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
                String alias = dev.getAlias();
                if (alias != null && !alias.trim().isEmpty() && !"Kindle Click".equalsIgnoreCase(alias.trim())) {
                    return alias.trim();
                }
            }
            String name = dev.getName();
            if (name != null && !name.trim().isEmpty() && !"Kindle Click".equalsIgnoreCase(name.trim())) {
                return name.trim();
            }
        } catch (SecurityException ignored) { }
        return null;
    }

    static String bondedDeviceName(Context context) {
        if (context == null) return "蓝牙设备";
        String saved = context.getApplicationContext()
                .getSharedPreferences("ble_peer", Context.MODE_PRIVATE)
                .getString("subscribedPeer", "");
        String name = displayName(findBondedPeer(context, saved));
        return name != null ? name : "蓝牙设备";
    }

    String deviceName() {
        String name = displayName(peer);
        return name != null ? name : bondedDeviceName(context);
    }

    private void status(String message) {
        Log.i(TAG, message);
        listener.status(message, ready, closed, false);
    }

    private void runSafely(Runnable command) {
        if (closed) return;
        try {
            command.run();
        } catch (RuntimeException failure) {
            Log.w(TAG, "Bluetooth operation failed: " + failure.getClass().getSimpleName());
            end("蓝牙操作失败，请检查附近设备权限和蓝牙开关");
        }
    }

    private void post(Runnable command) {
        main.post(() -> runSafely(command));
    }

    void start() {
        runSafely(() -> {
            BluetoothManager manager = context.getSystemService(BluetoothManager.class);
            BluetoothAdapter adapter = manager == null ? null : manager.getAdapter();
            if (adapter == null || !adapter.isEnabled()) {
                end("请先开启手机蓝牙");
                return;
            }
            String savedPeer = last.getString("subscribedPeer", "");
            if (!savedPeer.isEmpty()) {
                Set<BluetoothDevice> bonded = null;
                try {
                    bonded = adapter.getBondedDevices();
                } catch (SecurityException ignored) { }
                if (bonded != null) {
                    boolean found = false;
                    for (BluetoothDevice d : bonded) {
                        if (d != null && savedPeer.equals(token(d))) {
                            found = true;
                            break;
                        }
                    }
                    if (!found) {
                        last.edit().clear().apply();
                        bondLost = true;
                        end("配对已取消 · 请先在 Kindle 取消配对");
                        return;
                    }
                }
            }
            advertiser = adapter.getBluetoothLeAdvertiser();
            if (advertiser == null) {
                end("本机蓝牙广播不可用");
                return;
            }
            status("正在连接…");
            server = manager.openGattServer(context, this);
            if (server == null) {
                failed("无法启动 GATT 服务");
                return;
            }
            main.postDelayed(startupTimeout, 15000);
            buildServices();
            registerNext();
        });
    }

    private void readable(BluetoothGattService service, int id, byte[] value, int permission) {
        UUID key = uuid(id);
        values.put(key, value);
        service.addCharacteristic(new BluetoothGattCharacteristic(key, PROPERTY_READ, permission));
    }

    private BluetoothGattCharacteristic notifiable(UUID id) {
        boolean report = REPORT.equals(id);
        BluetoothGattCharacteristic c = new BluetoothGattCharacteristic(id,
                PROPERTY_READ | PROPERTY_NOTIFY | (report ? PROPERTY_WRITE : 0),
                PERMISSION_READ_ENCRYPTED | (report ? PERMISSION_WRITE_ENCRYPTED : 0));
        c.addDescriptor(new BluetoothGattDescriptor(CCC,
                BluetoothGattDescriptor.PERMISSION_READ_ENCRYPTED |
                BluetoothGattDescriptor.PERMISSION_WRITE_ENCRYPTED));
        return c;
    }

    private void buildServices() {
        BluetoothGattService info = new BluetoothGattService(uuid(0x180a), SERVICE_TYPE_PRIMARY);
        readable(info, 0x2a50, PageHid.pnp(), PERMISSION_READ);
        readable(info, 0x2a29, "LegadoBox".getBytes(StandardCharsets.US_ASCII), PERMISSION_READ_ENCRYPTED);
        readable(info, 0x2a24, "Page Remote".getBytes(StandardCharsets.US_ASCII), PERMISSION_READ_ENCRYPTED);
        readable(info, 0x2a26, "LegadoBox".getBytes(StandardCharsets.US_ASCII), PERMISSION_READ);
        pending.add(info);

        BluetoothGattService battery = new BluetoothGattService(uuid(0x180f), SERVICE_TYPE_PRIMARY);
        battery.addCharacteristic(notifiable(LEVEL));
        pending.add(battery);

        BluetoothGattService hid = new BluetoothGattService(uuid(0x1812), SERVICE_TYPE_PRIMARY);
        readable(hid, 0x2a4a, new byte[]{0x11, 1, 0, 3}, PERMISSION_READ_ENCRYPTED);
        readable(hid, 0x2a4b, PageHid.map(), PERMISSION_READ_ENCRYPTED);
        hid.addCharacteristic(new BluetoothGattCharacteristic(MODE,
                PROPERTY_READ | PROPERTY_WRITE_NO_RESPONSE,
                PERMISSION_READ_ENCRYPTED | PERMISSION_WRITE_ENCRYPTED));
        hid.addCharacteristic(new BluetoothGattCharacteristic(CONTROL,
                PROPERTY_WRITE_NO_RESPONSE, PERMISSION_WRITE_ENCRYPTED));
        input = notifiable(REPORT);
        input.addDescriptor(new BluetoothGattDescriptor(REF, BluetoothGattDescriptor.PERMISSION_READ_ENCRYPTED));
        hid.addCharacteristic(input);
        // Some Kindle Bluetooth stacks store the input handle in one byte.
        pending.addFirst(hid);
    }

    private void registerNext() {
        if (!pending.isEmpty()) {
            if (!server.addService(pending.element())) failed("注册蓝牙服务失败");
            return;
        }
        Log.i(TAG, "HID input handle=" + input.getInstanceId());
        if (input.getInstanceId() > 255) {
            end("按键编号过大，请重启手机蓝牙后再试");
            return;
        }
        advertise();
    }

    private void advertise() {
        boolean known = last.contains("subscribedPeer");
        AdvertiseSettings.Builder settings = new AdvertiseSettings.Builder()
                .setAdvertiseMode(known ? AdvertiseSettings.ADVERTISE_MODE_LOW_POWER
                        : AdvertiseSettings.ADVERTISE_MODE_BALANCED)
                .setConnectable(true);
        if (Build.VERSION.SDK_INT >= 34) settings.setDiscoverable(true);
        AdvertiseData adv = new AdvertiseData.Builder()
                .addManufacturerData(PageHid.COMPANY, PageHid.product())
                .addServiceUuid(new ParcelUuid(uuid(0x1812))).build();
        AdvertiseData scan = new AdvertiseData.Builder()
                .addServiceUuid(new ParcelUuid(uuid(0x180f))).build();
        if (!known && pairingDeadline == 0L) {
            pairingDeadline = SystemClock.uptimeMillis() + PAIRING_WINDOW_MS;
            main.postAtTime(pairingTimeout, pairingDeadline);
        }
        advertising = true;
        advertiser.startAdvertising(settings.build(), adv, scan, broadcast);
    }

    @Override public void onServiceAdded(int result, BluetoothGattService service) {
        post(() -> {
            if (result != GATT_SUCCESS || pending.isEmpty()
                    || !pending.element().getUuid().equals(service.getUuid())) {
                failed("蓝牙服务注册异常 · " + result);
                return;
            }
            Log.i(TAG, "service ready " + service.getUuid());
            pending.remove();
            registerNext();
        });
    }

    private final AdvertiseCallback broadcast = new AdvertiseCallback() {
        @Override public void onStartSuccess(AdvertiseSettings settings) {
            post(() -> {
                main.removeCallbacks(startupTimeout);
                if (advertising && peer == null && reconnecting == null) {
                    status(last.contains("subscribedPeer") ? "正在连接…" : "等待配对");
                }
            });
        }
        @Override public void onStartFailure(int error) {
            post(() -> failed("蓝牙广播启动失败 · " + error));
        }
    };

    // Never persist an address, name, pairing code or other devices' bond information.
    private static String token(BluetoothDevice device) {
        try {
            byte[] address = device.getAddress().getBytes(StandardCharsets.US_ASCII);
            return Base64.encodeToString(MessageDigest.getInstance("SHA-256").digest(address), Base64.NO_WRAP);
        } catch (NoSuchAlgorithmException impossible) {
            throw new AssertionError(impossible);
        }
    }

    @Override public void onConnectionStateChange(BluetoothDevice device, int result, int state) {
        post(() -> {
            if (state == BluetoothProfile.STATE_DISCONNECTED) {
                batterySubscribers.remove(device);
                if (device.equals(unbondedPeer)) {
                    main.removeCallbacks(unbondedTimeout);
                    unbondedPeer = null;
                }
                if (device.equals(reconnecting)) {
                    reconnecting = null;
                    generation++;
                    if (peer == null) status("正在连接…");
                }
                if (device.equals(peer)) {
                    // Keep the GATT database (and report handle) stable while the Kindle sleeps.
                    generation++;
                    main.removeCallbacks(sendTimeout);
                    peer = null;
                    sender.reset();
                    ready = suspended = subscriptionConfirmed = usingSavedSubscription = probing = false;
                    protocol = 1;
                    if (device.getBondState() == BluetoothDevice.BOND_NONE) {
                        last.edit().clear().apply();
                        bondLost = true;
                        end("配对已取消 · 请先在 Kindle 取消配对");
                        return;
                    }
                    status("正在连接…");
                    if (RemotePrefs.useBluetooth(context)) advertise();
                    else end("未连接");
                }
                return;
            }
            if (state != BluetoothProfile.STATE_CONNECTED || result != GATT_SUCCESS || peer != null) return;

            // Android also reports links owned by other apps. Never acquire those.
            String saved = last.getString("subscribedPeer", "");
            String current = token(device);
            boolean bonded = device.getBondState() == BluetoothDevice.BOND_BONDED;
            if (!bonded) {
                unbondedPeer = device;
                main.removeCallbacks(unbondedTimeout);
                main.postDelayed(unbondedTimeout, 6000L);
                return;
            }
            if (BlePolicy.isIgnoredPeer(ignoredPeerToken, current)) {
                reconnecting = device;
                status("正在连接…");
                int expected = ++generation;
                main.postDelayed(() -> runSafely(() -> {
                    if (expected == generation && peer == null && device.equals(reconnecting)) {
                        reconnecting = null;
                        if (server != null && server.connect(device, false)) {
                            server.cancelConnection(device);
                        }
                        status("旧设备仍在回连，请先关闭旧 Kindle 蓝牙");
                    }
                }), 3200);
                return;
            }
            if (!saved.equals(current)) {
                String name = null;
                try {
                    name = device.getName();
                } catch (SecurityException ignored) { }
                if (name != null && name.toLowerCase(java.util.Locale.ROOT).contains("kindle")) {
                    status("正在连接…");
                }
                return;
            }
            reconnecting = device;
            if (!advertising) {
                // Link predates this GATT database. A host may still be using obsolete handles.
                status("正在重新连接…");
                if (server.connect(device, false)) server.cancelConnection(device);
                return;
            }
            if (!PageHid.canResume(bonded, true, saved, current,
                    last.getInt("inputHandle", 0), input.getInstanceId())) {
                status("正在重新连接…");
                if (server.connect(device, false)) server.cancelConnection(device);
                return;
            }
            status("正在连接…");
            int expected = ++generation;
            // A bonded host may retain its CCC setting instead of writing it a second time.
            main.postDelayed(() -> runSafely(() -> {
                if (expected == generation && peer == null && device.equals(reconnecting)
                        && device.getBondState() == BluetoothDevice.BOND_BONDED) {
                    selectPeer(device, false);
                }
            }), 3200);
        });
    }

    private void selectPeer(BluetoothDevice device, boolean subscribed) {
        pairingDeadline = 0L;
        main.removeCallbacks(pairingTimeout);
        main.removeCallbacks(startupTimeout);
        main.removeCallbacks(unbondedTimeout);
        unbondedPeer = null;
        if (subscribed) {
            bondLost = false;
            probing = false;
        }
        boolean fresh = peer == null;
        peer = device;
        reconnecting = null;
        subscriptionConfirmed |= subscribed;
        usingSavedSubscription = !subscribed && !subscriptionConfirmed;
        if (subscribed) {
            last.edit().putString("subscribedPeer", token(device))
                    .putInt("inputHandle", input.getInstanceId()).apply();
        }
        if (!fresh) {
            if (subscribed && !suspended) ready = true;
            if (ready) status("已连接");
            return;
        }
        // Claim the live central-initiated connection so cancelConnection can release it on stop.
        Log.i(TAG, "retain active link=" + server.connect(device, false));
        stopBroadcast();
        int expected = ++generation;
        status("正在连接…");
        main.postDelayed(() -> runSafely(() -> {
            if (expected == generation && !suspended && (subscriptionConfirmed || !subscribed)) {
                ready = true;
                if (subscriptionConfirmed) {
                    status("已连接");
                } else {
                    status("正在确认连接…");
                    probeSubscription();
                }
            }
        }), subscribed ? 1100 : 0);
    }

    private void probeSubscription() {
        if (closed || peer == null || subscriptionConfirmed || sender.busy() || probing) return;
        probing = true;
        main.postDelayed(sendTimeout, 1500);
        notifyInput(PageHid.report(0));
    }

    private void reply(BluetoothDevice device, int request, int offset, byte[] value) {
        byte[] slice = value == null ? null : PageHid.read(value, offset);
        int result = value == null ? GATT_REQUEST_NOT_SUPPORTED :
                slice == null ? GATT_INVALID_OFFSET : GATT_SUCCESS;
        // slice is already offset-trimmed by PageHid.read; passing non-zero offset causes double-slicing on some Android stacks.
        server.sendResponse(device, request, result, 0, slice);
    }

    @Override public void onCharacteristicReadRequest(BluetoothDevice device, int request, int offset,
                                                       BluetoothGattCharacteristic c) {
        post(() -> {
            UUID id = c.getUuid();
            Log.i(TAG, "read " + id.toString().substring(4, 8) + " offset=" + offset);
            byte[] data = values.get(id);
            if (MODE.equals(id)) data = new byte[]{(byte) protocol};
            if (LEVEL.equals(id)) {
                BatteryManager battery = context.getSystemService(BatteryManager.class);
                int level = battery.getIntProperty(BatteryManager.BATTERY_PROPERTY_CAPACITY);
                data = new byte[]{(byte) Math.max(0, Math.min(level, 100))};
            } else if (REPORT.equals(id)) {
                data = device.equals(peer) ? sender.current() : PageHid.report(0);
            } else if (uuid(0x2a4b).equals(id) && offset == 0 && peer == null) {
                status("正在连接…");
            }
            reply(device, request, offset, data);
        });
    }

    @Override public void onDescriptorReadRequest(BluetoothDevice device, int request, int offset,
                                                 BluetoothGattDescriptor desc) {
        post(() -> {
            byte[] data = null;
            Log.i(TAG, "descriptor " + desc.getUuid().toString().substring(4, 8)
                    + " on " + desc.getCharacteristic().getUuid().toString().substring(4, 8));
            if (REF.equals(desc.getUuid())) data = new byte[]{PageHid.REPORT_ID, 1};
            if (CCC.equals(desc.getUuid())) {
                boolean subscribed = REPORT.equals(desc.getCharacteristic().getUuid())
                        ? device.equals(peer) : batterySubscribers.contains(device);
                data = subscribed ? BluetoothGattDescriptor.ENABLE_NOTIFICATION_VALUE
                        : BluetoothGattDescriptor.DISABLE_NOTIFICATION_VALUE;
            }
            reply(device, request, offset, data);
        });
    }

    @Override public void onDescriptorWriteRequest(BluetoothDevice device, int request,
            BluetoothGattDescriptor desc, boolean prepared, boolean respond, int offset, byte[] value) {
        post(() -> {
            boolean report = REPORT.equals(desc.getCharacteristic().getUuid());
            int result = GATT_SUCCESS;
            if (prepared || !CCC.equals(desc.getUuid())) result = GATT_REQUEST_NOT_SUPPORTED;
            else if (offset != 0) result = GATT_INVALID_OFFSET;
            else if (!PageHid.validSubscription(value)) result = GATT_REQUEST_NOT_SUPPORTED;
            else if (peer != null && !device.equals(peer)) result = GATT_WRITE_NOT_PERMITTED;
            else if (report && !BlePolicy.allowedPeer(last.getString("subscribedPeer", ""), token(device)))
                result = GATT_WRITE_NOT_PERMITTED;
            if (respond && !server.sendResponse(device, request, result, offset, null)) return;
            if (result != GATT_SUCCESS) return;
            boolean enable = value[0] == 1;
            Log.i(TAG, (report ? "HID" : "battery") + " subscribe=" + enable);
            if (!report) {
                if (enable) batterySubscribers.add(device);
                else batterySubscribers.remove(device);
            } else if (enable) {
                selectPeer(device, true);
            } else if (!enable && device.equals(peer)) {
                generation++;
                ready = false;
                subscriptionConfirmed = usingSavedSubscription = probing = false;
                sender.reset();
                main.removeCallbacks(sendTimeout);
                status("正在连接…");
            }
        });
    }

    @Override public void onCharacteristicWriteRequest(BluetoothDevice device, int request,
            BluetoothGattCharacteristic c, boolean prepared, boolean respond, int offset, byte[] value) {
        post(() -> {
            boolean single = value != null && value.length == 1 && (value[0] == 0 || value[0] == 1);
            boolean valid = !prepared && offset == 0 && (peer == null || device.equals(peer))
                    && ((single && (CONTROL.equals(c.getUuid()) || MODE.equals(c.getUuid())))
                    || (REPORT.equals(c.getUuid()) && value != null && value.length == 10));
            if (respond) server.sendResponse(device, request,
                    valid ? GATT_SUCCESS : GATT_REQUEST_NOT_SUPPORTED, offset, null);
            if (valid && MODE.equals(c.getUuid())) {
                protocol = value[0];
                Log.i(TAG, "protocol mode=" + protocol);
            }
            if (valid && CONTROL.equals(c.getUuid()) && device.equals(peer)) {
                suspended = value[0] == 0;
                ready = !suspended && (subscriptionConfirmed || usingSavedSubscription);
                status(ready ? (subscriptionConfirmed ? "已连接" : "正在确认连接…")
                        : "Kindle 已暂停接收");
            }
        });
    }

    @Override public void onExecuteWrite(BluetoothDevice device, int request, boolean execute) {
        post(() -> server.sendResponse(device, request, GATT_REQUEST_NOT_SUPPORTED, 0, null));
    }

    void press(int key) {
        runSafely(() -> {
            if (!ready || sender.busy() || probing) return;
            byte[] down = sender.press(key);
            main.postDelayed(sendTimeout, 1500);
            notifyInput(down);
        });
    }

    @SuppressWarnings("deprecation")
    private void notifyInput(byte[] frame) {
        // Keep the value visible to stacks that read it back after a notification.
        input.setValue(frame);
        boolean accepted;
        if (Build.VERSION.SDK_INT >= 33) {
            accepted = server.notifyCharacteristicChanged(peer, input, false, frame)
                    == BluetoothStatusCodes.SUCCESS;
        } else {
            accepted = server.notifyCharacteristicChanged(peer, input, false);
        }
        if (!accepted) failed("手机未能发送按键，请重新连接");
    }

    @Override public void onNotificationSent(BluetoothDevice device, int result) {
        post(() -> {
            if (!device.equals(peer)) return;
            if (probing) {
                probing = false;
                main.removeCallbacks(sendTimeout);
                if (result != GATT_SUCCESS) {
                    failed("蓝牙发送失败 · " + result);
                    return;
                }
                subscriptionConfirmed = true;
                usingSavedSubscription = false;
                last.edit().putString("subscribedPeer", token(device))
                        .putInt("inputHandle", input.getInstanceId()).apply();
                status("已连接");
                return;
            }
            if (!sender.busy()) return;
            if (result != GATT_SUCCESS) {
                failed("蓝牙发送失败 · " + result);
                return;
            }
            int key = sender.acknowledged();
            if (key == 0) {
                int expected = generation;
                main.postDelayed(() -> runSafely(() -> {
                    if (expected == generation && sender.busy()) notifyInput(sender.current());
                }), 40);
            } else {
                main.removeCallbacks(sendTimeout);
                if (!subscriptionConfirmed) {
                    subscriptionConfirmed = true;
                    usingSavedSubscription = false;
                    last.edit().putString("subscribedPeer", token(device))
                            .putInt("inputHandle", input.getInstanceId()).apply();
                    status("已连接");
                }
                Log.i(TAG, "key down/up sent usage=" + key);
                listener.sent(key);
            }
        });
    }

    private void stopBroadcast() {
        if (advertising) {
            advertiser.stopAdvertising(broadcast);
            advertising = false;
        }
    }

    void end(String reason) {
        close(reason, false);
    }

    private void failed(String reason) {
        close(reason, true);
    }

    private void close(String reason, boolean retryable) {
        if (closed) return;
        closed = true;
        ready = probing = false;
        main.removeCallbacksAndMessages(null);
        sender.reset();
        try { stopBroadcast(); } catch (RuntimeException ignored) { }
        if (server != null) {
            try { if (peer != null) server.cancelConnection(peer); } catch (RuntimeException ignored) { }
            try {
                if (reconnecting != null && !reconnecting.equals(peer)) server.cancelConnection(reconnecting);
            } catch (RuntimeException ignored) { }
            try {
                if (unbondedPeer != null && !unbondedPeer.equals(peer) && !unbondedPeer.equals(reconnecting)) {
                    server.cancelConnection(unbondedPeer);
                }
            } catch (RuntimeException ignored) { }
            try { server.close(); } catch (RuntimeException ignored) { }
        }
        listener.status(reason, false, true, retryable);
    }
}
