package cn.legadobox.companion.install;

import android.hardware.usb.UsbConstants;
import android.hardware.usb.UsbDevice;
import android.hardware.usb.UsbDeviceConnection;
import android.hardware.usb.UsbEndpoint;
import android.hardware.usb.UsbInterface;
import android.hardware.usb.UsbManager;
import cn.legadobox.companion.install.InstallPackageManager.PackageEntry;
import cn.legadobox.companion.install.InstallPackageManager.PreseedTrust;
import cn.legadobox.companion.install.InstallPackageManager.ProgressCallback;
import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.nio.charset.StandardCharsets;
import java.util.HashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;

public final class UsbMtpWriter {
    public static final int AMAZON_VENDOR_ID = 0x1949;

    private static final int TYPE_CMD = 1;
    private static final int TYPE_DATA = 2;
    private static final int TYPE_RESP = 3;

    private static final int OP_OPEN_SESSION = 0x1002;
    private static final int OP_CLOSE_SESSION = 0x1003;
    private static final int OP_GET_STORAGE_IDS = 0x1004;
    private static final int OP_GET_OBJECT_HANDLES = 0x1007;
    private static final int OP_GET_OBJECT_INFO = 0x1008;
    private static final int OP_GET_OBJECT = 0x1009;
    private static final int OP_DELETE_OBJECT = 0x100B;
    private static final int OP_SEND_OBJECT_INFO = 0x100C;
    private static final int OP_SEND_OBJECT = 0x100D;

    private static final int RESP_OK = 0x2001;
    private static final int RESP_INVALID_PARENT = 0x201A;
    private static final int RESP_INVALID_PARAMETER = 0x201D;
    private static final int RESP_SESSION_ALREADY_OPEN = 0x201E;

    private static final int FMT_UNDEFINED = 0x3000;
    private static final int FMT_FOLDER = 0x3001;
    private static final int ROOT_PARENT = 0xFFFFFFFF;
    private static final int CHUNK_BYTES = 16384;
    private static final int IO_TIMEOUT_MS = 12000;

    private UsbMtpWriter() {}

    public enum KindleUsbMode {
        NONE,
        MTP,
        MASS_STORAGE
    }

    public static final class DetectedUsbKindle {
        public final UsbDevice device;
        public final KindleUsbMode mode;
        public final UsbInterface usbInterface;
        public final UsbEndpoint epIn;
        public final UsbEndpoint epOut;

        public DetectedUsbKindle(
                UsbDevice device,
                KindleUsbMode mode,
                UsbInterface usbInterface,
                UsbEndpoint epIn,
                UsbEndpoint epOut
        ) {
            this.device = device;
            this.mode = mode;
            this.usbInterface = usbInterface;
            this.epIn = epIn;
            this.epOut = epOut;
        }
    }

    public static DetectedUsbKindle detectKindleUsb(UsbManager usbManager) {
        if (usbManager == null) {
            return new DetectedUsbKindle(null, KindleUsbMode.NONE, null, null, null);
        }
        Map<String, UsbDevice> map = usbManager.getDeviceList();
        if (map == null || map.isEmpty()) {
            return new DetectedUsbKindle(null, KindleUsbMode.NONE, null, null, null);
        }

        DetectedUsbKindle massStorageCandidate = null;
        for (UsbDevice dev : map.values()) {
            if (dev == null) continue;
            boolean isAmazon = dev.getVendorId() == AMAZON_VENDOR_ID;
            String mfg = dev.getManufacturerName() != null ? dev.getManufacturerName().toLowerCase(Locale.ROOT) : "";
            String prod = dev.getProductName() != null ? dev.getProductName().toLowerCase(Locale.ROOT) : "";
            boolean looksKindle = isAmazon || mfg.contains("amazon") || prod.contains("kindle");
            if (!looksKindle) continue;

            for (int i = 0; i < dev.getInterfaceCount(); i++) {
                UsbInterface intf = dev.getInterface(i);
                if (intf == null) continue;
                UsbEndpoint bulkIn = null;
                UsbEndpoint bulkOut = null;
                UsbEndpoint intrIn = null;
                for (int e = 0; e < intf.getEndpointCount(); e++) {
                    UsbEndpoint ep = intf.getEndpoint(e);
                    if (ep.getType() == UsbConstants.USB_ENDPOINT_XFER_BULK) {
                        if (ep.getDirection() == UsbConstants.USB_DIR_IN) {
                            bulkIn = ep;
                        } else if (ep.getDirection() == UsbConstants.USB_DIR_OUT) {
                            bulkOut = ep;
                        }
                    } else if (ep.getType() == UsbConstants.USB_ENDPOINT_XFER_INT
                            && ep.getDirection() == UsbConstants.USB_DIR_IN) {
                        intrIn = ep;
                    }
                }
                if (intf.getInterfaceClass() == UsbConstants.USB_CLASS_MASS_STORAGE) {
                    if (massStorageCandidate == null) {
                        massStorageCandidate = new DetectedUsbKindle(dev, KindleUsbMode.MASS_STORAGE, intf, bulkIn, bulkOut);
                    }
                    continue;
                }
                if (bulkIn != null && bulkOut != null) {
                    boolean standardMtp = intf.getInterfaceClass() == UsbConstants.USB_CLASS_STILL_IMAGE
                            && intf.getInterfaceSubclass() == 1
                            && intf.getInterfaceProtocol() == 1;
                    boolean vendorMtp = (intf.getInterfaceClass() == UsbConstants.USB_CLASS_VENDOR_SPEC
                            || intf.getInterfaceClass() == UsbConstants.USB_CLASS_PER_INTERFACE)
                            && intrIn != null;
                    String intfName = intf.getName() != null ? intf.getName().toLowerCase(Locale.ROOT) : "";
                    if (standardMtp || vendorMtp || intfName.contains("mtp")) {
                        return new DetectedUsbKindle(dev, KindleUsbMode.MTP, intf, bulkIn, bulkOut);
                    }
                }
            }
        }
        if (massStorageCandidate != null) {
            return massStorageCandidate;
        }
        return new DetectedUsbKindle(null, KindleUsbMode.NONE, null, null, null);
    }

    public static void writePackageToMtpKindle(
            UsbManager usbManager,
            DetectedUsbKindle target,
            List<PackageEntry> entries,
            PreseedTrust trust,
            ProgressCallback cb
    ) throws IOException {
        if (usbManager == null || target == null || target.device == null || target.usbInterface == null
                || target.epIn == null || target.epOut == null) {
            throw new IOException("未检测到可用的 Kindle 数据连接");
        }
        UsbDeviceConnection conn = usbManager.openDevice(target.device);
        if (conn == null) {
            throw new IOException("未获得 Kindle 访问权限，请拔插数据线重试");
        }
        if (!conn.claimInterface(target.usbInterface, true)) {
            conn.close();
            throw new IOException("无法占用 Kindle 连接，请关闭其它占用应用后重试");
        }

        MtpSession session = new MtpSession(conn, target.epIn, target.epOut, target.usbInterface.getId());
        try {
            if (cb != null) cb.onProgress(28, "正在连接 Kindle…");
            session.openSession(1);
            int[] storageIds = session.getStorageIds();
            if (storageIds.length == 0) {
                throw new IOException("未找到 Kindle 存储空间，请确认屏幕已解锁");
            }
            int storageId = storageIds[0];

            // Probe root parent ID style (0xFFFFFFFF vs 0x00000000)
            int rootParent = ROOT_PARENT;
            try {
                session.getObjectHandles(storageId, ROOT_PARENT);
            } catch (IOException e) {
                rootParent = 0;
            }

            if (cb != null) cb.onProgress(35, "正在准备目录…");
            Map<String, Integer> dirCache = new HashMap<>();
            Map<String, String> existingConfigHolder = new HashMap<>();
            Map<String, byte[]> writtenHashes = new HashMap<>();

            // Read existing legado-box/config.json if present so user settings stay intact.
            String existingConfigJson = "";
            int legadoBoxHandle = session.findChildByName(storageId, rootParent, "legado-box");
            if (legadoBoxHandle != 0) {
                int cfgHandle = session.findChildByName(storageId, legadoBoxHandle, "config.json");
                if (cfgHandle != 0) {
                    try {
                        byte[] rawCfg = session.getObject(cfgHandle);
                        existingConfigJson = new String(rawCfg, StandardCharsets.UTF_8);
                    } catch (Exception ignored) {
                    }
                }
            }
            String mergedCfg = InstallPackageManager.mergePreseedIntoConfigJson(existingConfigJson, trust);
            byte[] cfgBytes = mergedCfg.getBytes(StandardCharsets.UTF_8);

            int totalFiles = entries.size() + 1;
            int doneFiles = 0;
            for (PackageEntry pe : entries) {
                int parentHandle = ensureDirectoryPath(session, storageId, rootParent, parentDir(pe.relativePath), dirCache);
                String fileName = baseName(pe.relativePath);
                if ("documents/LegadoBox.sh".equals(pe.relativePath)) {
                    int strayTxtHandle = session.findChildByName(storageId, parentHandle, "LegadoBox.sh.txt");
                    if (strayTxtHandle != 0) {
                        try {
                            session.deleteObject(strayTxtHandle);
                        } catch (Exception ignored) {
                        }
                    }
                }
                session.putFile(storageId, parentHandle, fileName, pe.data);
                if ("legado-box/bin/legado-box".equals(pe.relativePath)
                        || "legado-box/start.sh".equals(pe.relativePath)
                        || "documents/LegadoBox.sh".equals(pe.relativePath)
                        || "extensions/legado-box/config.xml".equals(pe.relativePath)
                        || "extensions/legado-box/menu.json".equals(pe.relativePath)) {
                    writtenHashes.put(pe.relativePath, pe.data);
                }
                doneFiles++;
                if (cb != null) {
                    int pct = 38 + Math.min(48, (doneFiles * 48) / Math.max(1, totalFiles));
                    cb.onProgress(pct, "正在写入 Kindle（请勿拔线）…");
                }
            }

            int cfgParent = ensureDirectoryPath(session, storageId, rootParent, "legado-box", dirCache);
            session.putFile(storageId, cfgParent, "config.json", cfgBytes);
            existingConfigHolder.put("legado-box/config.json", InstallPackageManager.sha256Hex(cfgBytes));

            if (cb != null) cb.onProgress(90, "正在核对核心文件…");
            verifyMtpFile(session, storageId, rootParent, "legado-box/bin/legado-box", writtenHashes.get("legado-box/bin/legado-box"));
            verifyMtpFile(session, storageId, rootParent, "legado-box/start.sh", writtenHashes.get("legado-box/start.sh"));
            verifyMtpFile(session, storageId, rootParent, "documents/LegadoBox.sh", writtenHashes.get("documents/LegadoBox.sh"));
            verifyMtpFile(session, storageId, rootParent, "extensions/legado-box/config.xml", writtenHashes.get("extensions/legado-box/config.xml"));
            verifyMtpFile(session, storageId, rootParent, "extensions/legado-box/menu.json", writtenHashes.get("extensions/legado-box/menu.json"));

            session.closeSession();
            if (cb != null) cb.onProgress(100, "写入完成");
        } finally {
            try {
                conn.releaseInterface(target.usbInterface);
            } catch (Exception ignored) {
            }
            conn.close();
        }
    }

    private static void verifyMtpFile(
            MtpSession session,
            int storageId,
            int rootParent,
            String relativePath,
            byte[] expectedBytes
    ) throws IOException {
        if (expectedBytes == null) return;
        String[] segs = relativePath.split("/");
        int curParent = rootParent;
        for (int i = 0; i < segs.length; i++) {
            int h = session.findChildByName(storageId, curParent, segs[i]);
            if (h == 0) {
                throw new IOException("核对文件失败，未找到: " + relativePath);
            }
            if (i == segs.length - 1) {
                byte[] actual = session.getObject(h);
                String expSha = InstallPackageManager.sha256Hex(expectedBytes);
                String actSha = InstallPackageManager.sha256Hex(actual);
                if (!expSha.equals(actSha)) {
                    throw new IOException("文件校验不一致: " + relativePath);
                }
            } else {
                curParent = h;
            }
        }
    }

    private static int ensureDirectoryPath(
            MtpSession session,
            int storageId,
            int rootParent,
            String dirPath,
            Map<String, Integer> dirCache
    ) throws IOException {
        if (dirPath == null || dirPath.isEmpty()) return rootParent;
        Integer cached = dirCache.get(dirPath);
        if (cached != null) return cached;

        String[] parts = dirPath.split("/");
        int curParent = rootParent;
        StringBuilder acc = new StringBuilder();
        for (String p : parts) {
            if (p.isEmpty()) continue;
            if (acc.length() > 0) acc.append('/');
            acc.append(p);
            String key = acc.toString();
            Integer c = dirCache.get(key);
            if (c != null) {
                curParent = c;
                continue;
            }
            int found = session.findChildByName(storageId, curParent, p);
            if (found == 0) {
                found = session.createFolder(storageId, curParent, p);
            }
            dirCache.put(key, found);
            curParent = found;
        }
        return curParent;
    }

    private static String parentDir(String rel) {
        int idx = rel.lastIndexOf('/');
        return idx > 0 ? rel.substring(0, idx) : "";
    }

    private static String baseName(String rel) {
        int idx = rel.lastIndexOf('/');
        return idx >= 0 ? rel.substring(idx + 1) : rel;
    }

    // Wire encoding helpers (public static for unit tests)
    public static byte[] encodeMtpString(String s) {
        if (s == null || s.isEmpty()) {
            return new byte[]{0};
        }
        int maxChars = Math.min(254, s.length());
        String sub = s.substring(0, maxChars);
        int numChars = sub.length() + 1; // includes trailing NUL
        ByteBuffer bb = ByteBuffer.allocate(1 + numChars * 2).order(ByteOrder.LITTLE_ENDIAN);
        bb.put((byte) (numChars & 0xFF));
        for (int i = 0; i < sub.length(); i++) {
            bb.putShort((short) sub.charAt(i));
        }
        bb.putShort((short) 0);
        return bb.array();
    }

    public static String decodeMtpString(byte[] data, int offset) {
        if (data == null || offset < 0 || offset >= data.length) return "";
        int numChars = data[offset] & 0xFF;
        if (numChars <= 1) return "";
        int availableChars = (data.length - (offset + 1)) / 2;
        int readChars = Math.min(numChars - 1, availableChars);
        StringBuilder sb = new StringBuilder(readChars);
        ByteBuffer bb = ByteBuffer.wrap(data, offset + 1, readChars * 2).order(ByteOrder.LITTLE_ENDIAN);
        for (int i = 0; i < readChars; i++) {
            char ch = (char) (bb.getShort() & 0xFFFF);
            if (ch == 0) break;
            sb.append(ch);
        }
        return sb.toString();
    }

    public static byte[] buildMtpCommand(int opCode, int txId, int... params) {
        int count = params != null ? params.length : 0;
        int len = 12 + count * 4;
        ByteBuffer bb = ByteBuffer.allocate(len).order(ByteOrder.LITTLE_ENDIAN);
        bb.putInt(len);
        bb.putShort((short) TYPE_CMD);
        bb.putShort((short) (opCode & 0xFFFF));
        bb.putInt(txId);
        for (int i = 0; i < count; i++) {
            bb.putInt(params[i]);
        }
        return bb.array();
    }

    public static byte[] buildOpenSessionCommand(int sessionId) {
        return buildMtpCommand(OP_OPEN_SESSION, 0, sessionId);
    }

    public static byte[] buildObjectInfoPayload(int storageId, int parentHandle, String filename, int sizeBytes, boolean folder) {
        byte[] nameEnc = encodeMtpString(filename);
        ByteArrayOutputStream bos = new ByteArrayOutputStream(64 + nameEnc.length);
        ByteBuffer hdr = ByteBuffer.allocate(52).order(ByteOrder.LITTLE_ENDIAN);
        hdr.putInt(storageId);
        hdr.putShort((short) (folder ? FMT_FOLDER : FMT_UNDEFINED));
        hdr.putShort((short) 0); // protection status
        hdr.putInt(folder ? 0 : sizeBytes);
        hdr.putShort((short) 0); // thumb format
        hdr.putInt(0); // thumb compressed size
        hdr.putInt(0); // thumb width
        hdr.putInt(0); // thumb height
        hdr.putInt(0); // image width
        hdr.putInt(0); // image height
        hdr.putInt(0); // image bit depth
        hdr.putInt(parentHandle);
        hdr.putShort((short) (folder ? 1 : 0)); // association type
        hdr.putInt(0); // association desc
        hdr.putInt(0); // sequence number
        try {
            bos.write(hdr.array());
            bos.write(nameEnc);
            bos.write(0); // CaptureDate empty
            bos.write(0); // ModificationDate empty
            bos.write(0); // Keywords empty
        } catch (IOException ignored) {
        }
        return bos.toByteArray();
    }

    private static final class MtpResponse {
        final int code;
        final int[] params;

        MtpResponse(int code, int[] params) {
            this.code = code;
            this.params = params;
        }
    }

    private static final class MtpSession {
        private final UsbDeviceConnection conn;
        private final UsbEndpoint epIn;
        private final UsbEndpoint epOut;
        private final int interfaceId;
        private final int maxOutPacket;
        private int nextTxId = 1;

        MtpSession(UsbDeviceConnection conn, UsbEndpoint epIn, UsbEndpoint epOut, int interfaceId) {
            this.conn = conn;
            this.epIn = epIn;
            this.epOut = epOut;
            this.interfaceId = interfaceId;
            this.maxOutPacket = Math.max(64, epOut.getMaxPacketSize());
        }

        private int nextTx() {
            int tx = nextTxId++;
            if (nextTxId == 0) nextTxId = 1;
            return tx;
        }

        void openSession(int sessionId) throws IOException {
            sendContainer(buildOpenSessionCommand(sessionId));
            MtpResponse resp = readResponse(0);
            if (resp.code == RESP_SESSION_ALREADY_OPEN || resp.code == RESP_INVALID_PARAMETER) {
                int closeTx = nextTx();
                sendContainer(buildMtpCommand(OP_CLOSE_SESSION, closeTx));
                try {
                    readResponse(closeTx);
                } catch (Exception ignored) {
                }
                sendContainer(buildOpenSessionCommand(sessionId));
                resp = readResponse(0);
            }
            if (resp.code == RESP_SESSION_ALREADY_OPEN || resp.code == RESP_INVALID_PARAMETER) {
                try {
                    conn.controlTransfer(0x21, 0x66, 0, interfaceId, null, 0, 2000);
                    Thread.sleep(150);
                } catch (Exception ignored) {
                }
                sendContainer(buildOpenSessionCommand(sessionId));
                resp = readResponse(0);
            }
            if (resp.code != RESP_OK) {
                throw new IOException(String.format(Locale.ROOT, "打开 Kindle 会话失败 (0x%04X)", resp.code));
            }
            nextTxId = 1;
        }

        void closeSession() {
            try {
                int tx = nextTx();
                sendContainer(buildMtpCommand(OP_CLOSE_SESSION, tx));
                readResponse(tx);
            } catch (Exception ignored) {
            }
        }

        int[] getStorageIds() throws IOException {
            int tx = nextTx();
            sendContainer(buildMtpCommand(OP_GET_STORAGE_IDS, tx));
            byte[] data = readDataContainer();
            MtpResponse resp = readResponse(tx);
            if (resp.code != RESP_OK) {
                throw new IOException(String.format(Locale.ROOT, "读取 Kindle 存储失败 (0x%04X)", resp.code));
            }
            if (data.length < 4) return new int[0];
            ByteBuffer bb = ByteBuffer.wrap(data).order(ByteOrder.LITTLE_ENDIAN);
            int count = bb.getInt();
            int avail = Math.min(Math.max(0, count), (data.length - 4) / 4);
            int[] out = new int[avail];
            for (int i = 0; i < avail; i++) {
                out[i] = bb.getInt();
            }
            return out;
        }

        int[] getObjectHandles(int storageId, int parentHandle) throws IOException {
            int tx = nextTx();
            sendContainer(buildMtpCommand(OP_GET_OBJECT_HANDLES, tx, storageId, 0, parentHandle));
            byte[] first = readRawContainer();
            int firstType = containerType(first);
            byte[] data = new byte[0];
            MtpResponse resp;
            if (firstType == TYPE_DATA) {
                data = extractPayload(first);
                resp = readResponse(tx);
            } else if (firstType == TYPE_RESP) {
                resp = parseResponse(first);
            } else {
                throw new IOException("Kindle 返回了意外的包类型: " + firstType);
            }
            if (resp.code != RESP_OK) {
                if (resp.code == RESP_INVALID_PARENT) {
                    throw new IOException("INVALID_PARENT");
                }
                throw new IOException(String.format(Locale.ROOT, "浏览目录失败 (0x%04X)", resp.code));
            }
            if (data.length < 4) return new int[0];
            ByteBuffer bb = ByteBuffer.wrap(data).order(ByteOrder.LITTLE_ENDIAN);
            int count = bb.getInt();
            int avail = Math.min(Math.max(0, count), (data.length - 4) / 4);
            int[] out = new int[avail];
            for (int i = 0; i < avail; i++) {
                out[i] = bb.getInt();
            }
            return out;
        }

        String getObjectFilename(int handle) throws IOException {
            int tx = nextTx();
            sendContainer(buildMtpCommand(OP_GET_OBJECT_INFO, tx, handle));
            byte[] data = readDataContainer();
            MtpResponse resp = readResponse(tx);
            if (resp.code != RESP_OK) {
                return "";
            }
            return decodeMtpString(data, 52);
        }

        int findChildByName(int storageId, int parentHandle, String name) throws IOException {
            int[] handles = getObjectHandles(storageId, parentHandle);
            for (int h : handles) {
                String fn = getObjectFilename(h);
                if (name.equalsIgnoreCase(fn)) {
                    return h;
                }
            }
            return 0;
        }

        byte[] getObject(int handle) throws IOException {
            int tx = nextTx();
            sendContainer(buildMtpCommand(OP_GET_OBJECT, tx, handle));
            byte[] data = readDataContainer();
            MtpResponse resp = readResponse(tx);
            if (resp.code != RESP_OK) {
                throw new IOException(String.format(Locale.ROOT, "读取文件失败 (0x%04X)", resp.code));
            }
            return data;
        }

        void deleteObject(int handle) throws IOException {
            int tx = nextTx();
            sendContainer(buildMtpCommand(OP_DELETE_OBJECT, tx, handle, 0));
            MtpResponse resp = readResponse(tx);
            if (resp.code != RESP_OK) {
                throw new IOException(String.format(Locale.ROOT, "替换旧文件失败 (0x%04X)", resp.code));
            }
        }

        int createFolder(int storageId, int parentHandle, String name) throws IOException {
            byte[] info = buildObjectInfoPayload(storageId, parentHandle, name, 0, true);
            int tx = nextTx();
            sendContainer(buildMtpCommand(OP_SEND_OBJECT_INFO, tx, storageId, parentHandle));
            sendDataContainer(OP_SEND_OBJECT_INFO, tx, info);
            MtpResponse resp = readResponse(tx);
            if (resp.code != RESP_OK || resp.params.length < 3) {
                throw new IOException(String.format(Locale.ROOT, "创建目录 %s 失败 (0x%04X)", name, resp.code));
            }
            return resp.params[2];
        }

        void putFile(int storageId, int parentHandle, String name, byte[] payload) throws IOException {
            int existing = findChildByName(storageId, parentHandle, name);
            if (existing != 0) {
                deleteObject(existing);
            }
            byte[] info = buildObjectInfoPayload(storageId, parentHandle, name, payload.length, false);
            int txInfo = nextTx();
            sendContainer(buildMtpCommand(OP_SEND_OBJECT_INFO, txInfo, storageId, parentHandle));
            sendDataContainer(OP_SEND_OBJECT_INFO, txInfo, info);
            MtpResponse infoResp = readResponse(txInfo);
            if (infoResp.code != RESP_OK) {
                throw new IOException(String.format(Locale.ROOT, "准备写入 %s 失败 (0x%04X)", name, infoResp.code));
            }

            int txSend = nextTx();
            sendContainer(buildMtpCommand(OP_SEND_OBJECT, txSend));
            sendDataContainer(OP_SEND_OBJECT, txSend, payload);
            MtpResponse sendResp = readResponse(txSend);
            if (sendResp.code != RESP_OK) {
                throw new IOException(String.format(Locale.ROOT, "写入 %s 失败 (0x%04X)", name, sendResp.code));
            }
        }

        private void sendDataContainer(int opCode, int txId, byte[] payload) throws IOException {
            int total = 12 + payload.length;
            byte[] header = new byte[12];
            ByteBuffer bb = ByteBuffer.wrap(header).order(ByteOrder.LITTLE_ENDIAN);
            bb.putInt(total);
            bb.putShort((short) TYPE_DATA);
            bb.putShort((short) (opCode & 0xFFFF));
            bb.putInt(txId);

            if (total <= CHUNK_BYTES) {
                byte[] combined = new byte[total];
                System.arraycopy(header, 0, combined, 0, 12);
                System.arraycopy(payload, 0, combined, 12, payload.length);
                sendContainer(combined);
                return;
            }
            // Send header + first chunk combined so endpoint sees a clean header start.
            int firstPayload = CHUNK_BYTES - 12;
            byte[] firstChunk = new byte[CHUNK_BYTES];
            System.arraycopy(header, 0, firstChunk, 0, 12);
            System.arraycopy(payload, 0, firstChunk, 12, firstPayload);
            writeBulkAll(firstChunk, firstChunk.length);

            int offset = firstPayload;
            byte[] chunkBuf = new byte[CHUNK_BYTES];
            while (offset < payload.length) {
                int len = Math.min(CHUNK_BYTES, payload.length - offset);
                System.arraycopy(payload, offset, chunkBuf, 0, len);
                writeBulkAll(chunkBuf, len);
                offset += len;
            }
            if (total % maxOutPacket == 0) {
                conn.bulkTransfer(epOut, new byte[0], 0, IO_TIMEOUT_MS);
            }
        }

        private void sendContainer(byte[] fullBytes) throws IOException {
            writeBulkAll(fullBytes, fullBytes.length);
            if (fullBytes.length > 0 && fullBytes.length % maxOutPacket == 0) {
                conn.bulkTransfer(epOut, new byte[0], 0, IO_TIMEOUT_MS);
            }
        }

        private void writeBulkAll(byte[] buf, int len) throws IOException {
            int off = 0;
            while (off < len) {
                int step = Math.min(CHUNK_BYTES, len - off);
                byte[] slice;
                if (off == 0 && step == buf.length) {
                    slice = buf;
                } else {
                    slice = new byte[step];
                    System.arraycopy(buf, off, slice, 0, step);
                }
                int sent = conn.bulkTransfer(epOut, slice, step, IO_TIMEOUT_MS);
                if (sent <= 0) {
                    throw new IOException("发送数据到 Kindle 超时，请检查数据线连接");
                }
                off += sent;
            }
        }

        private byte[] readDataContainer() throws IOException {
            byte[] raw = readRawContainer();
            int type = containerType(raw);
            if (type != TYPE_DATA) {
                if (type == TYPE_RESP) {
                    MtpResponse r = parseResponse(raw);
                    throw new IOException(String.format(Locale.ROOT, "Kindle 拒绝操作 (0x%04X)", r.code));
                }
                throw new IOException("意外的数据包类型: " + type);
            }
            return extractPayload(raw);
        }

        private MtpResponse readResponse(int expectedTx) throws IOException {
            byte[] raw = readRawContainer();
            int type = containerType(raw);
            if (type != TYPE_RESP) {
                throw new IOException("期待响应包但收到类型 " + type);
            }
            return parseResponse(raw);
        }

        private MtpResponse parseResponse(byte[] raw) throws IOException {
            if (raw.length < 12) {
                throw new IOException("Kindle 响应长度异常");
            }
            ByteBuffer bb = ByteBuffer.wrap(raw).order(ByteOrder.LITTLE_ENDIAN);
            int total = bb.getInt();
            bb.getShort(); // type
            int code = bb.getShort() & 0xFFFF;
            bb.getInt(); // txId
            int pCount = Math.max(0, (Math.min(total, raw.length) - 12) / 4);
            int[] params = new int[pCount];
            for (int i = 0; i < pCount; i++) {
                params[i] = bb.getInt();
            }
            return new MtpResponse(code, params);
        }

        private int containerType(byte[] raw) {
            if (raw == null || raw.length < 12) return 0;
            return ByteBuffer.wrap(raw, 4, 2).order(ByteOrder.LITTLE_ENDIAN).getShort() & 0xFFFF;
        }

        private byte[] extractPayload(byte[] raw) {
            if (raw.length <= 12) return new byte[0];
            byte[] out = new byte[raw.length - 12];
            System.arraycopy(raw, 12, out, 0, out.length);
            return out;
        }

        private byte[] readRawContainer() throws IOException {
            byte[] buf = new byte[CHUNK_BYTES];
            int first = conn.bulkTransfer(epIn, buf, buf.length, IO_TIMEOUT_MS);
            if (first < 12) {
                throw new IOException("读取 Kindle 响应超时，请确认屏幕未休眠锁定");
            }
            int totalLen = ByteBuffer.wrap(buf, 0, 4).order(ByteOrder.LITTLE_ENDIAN).getInt();
            if (totalLen < 12 || totalLen > 32 * 1024 * 1024) {
                throw new IOException("Kindle 返回了异常长度: " + totalLen);
            }
            ByteArrayOutputStream bos = new ByteArrayOutputStream(totalLen);
            bos.write(buf, 0, Math.min(first, totalLen));
            int got = first;
            while (got < totalLen) {
                int r = conn.bulkTransfer(epIn, buf, buf.length, IO_TIMEOUT_MS);
                if (r <= 0) {
                    throw new IOException("读取 Kindle 数据中断");
                }
                int take = Math.min(r, totalLen - got);
                bos.write(buf, 0, take);
                got += r;
            }
            return bos.toByteArray();
        }
    }
}
