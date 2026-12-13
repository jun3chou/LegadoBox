package cn.legadobox.companion.install;

import android.content.ContentResolver;
import android.content.Context;
import android.database.Cursor;
import android.net.Uri;
import android.os.ParcelFileDescriptor;
import android.provider.DocumentsContract;
import cn.legadobox.companion.install.InstallPackageManager.PackageEntry;
import cn.legadobox.companion.install.InstallPackageManager.PreseedTrust;
import cn.legadobox.companion.install.InstallPackageManager.ProgressCallback;
import java.io.FileOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collection;
import java.util.HashMap;
import java.util.HashSet;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;

public final class SafKindleWriter {
    private static final Set<String> KINDLE_ROOT_MARKERS = new HashSet<>(Arrays.asList(
            "documents", "extensions", "system", "legado-box",
            "fonts", "audible", "koreader", "mrpackages", "voice"
    ));

    private SafKindleWriter() {}

    /**
     * Validates that the user selected a Kindle root directory rather than phone internal storage
     * or a Kindle subdirectory. Returns null if valid, or a user-facing error message.
     */
    public static String validateKindleRootSelection(
            String authority,
            String rootDocId,
            Collection<String> topLevelChildNames
    ) {
        if (rootDocId == null || rootDocId.trim().isEmpty()) {
            return "无法访问所选文件夹";
        }
        String docId = rootDocId.trim();
        String lowDocId = docId.toLowerCase(Locale.ROOT);
        String lowAuth = authority != null ? authority.toLowerCase(Locale.ROOT) : "";

        if (lowDocId.equals("primary")
                || lowDocId.startsWith("primary:")
                || lowDocId.equals("home")
                || lowDocId.startsWith("home:")
                || lowAuth.contains("downloads")) {
            return "你选成了手机本地文件夹，请在左上角菜单切换到 Kindle 磁盘根目录后再点「使用此文件夹」";
        }

        int colon = docId.indexOf(':');
        if (colon >= 0) {
            String subPath = docId.substring(colon + 1).trim();
            while (subPath.startsWith("/")) subPath = subPath.substring(1);
            while (subPath.endsWith("/")) subPath = subPath.substring(0, subPath.length() - 1);
            if (!subPath.isEmpty()) {
                int lastSlash = subPath.lastIndexOf('/');
                String lastSeg = lastSlash >= 0 ? subPath.substring(lastSlash + 1) : subPath;
                String lowLast = lastSeg.toLowerCase(Locale.ROOT);
                if (KINDLE_ROOT_MARKERS.contains(lowLast)) {
                    return "你选进了 Kindle 里的「" + lastSeg + "」子文件夹，请退回上一级选择 Kindle 根目录";
                }
                if ("com.android.externalstorage.documents".equals(lowAuth)) {
                    return "请选择 Kindle 磁盘最外层根目录，不要点进子文件夹";
                }
            }
        }

        boolean hasMarker = false;
        if (topLevelChildNames != null) {
            for (String child : topLevelChildNames) {
                if (child != null && KINDLE_ROOT_MARKERS.contains(child.trim().toLowerCase(Locale.ROOT))) {
                    hasMarker = true;
                    break;
                }
            }
        }
        if (!hasMarker) {
            return "所选目录不像 Kindle 根目录（未看到 documents 等目录），请切到 Kindle 磁盘最外层再重试";
        }
        return null;
    }

    private static final class DocEntry {
        final String docId;
        final String name;
        final boolean isDir;

        DocEntry(String docId, String name, boolean isDir) {
            this.docId = docId;
            this.name = name;
            this.isDir = isDir;
        }
    }

    public static void writePackageToSafTree(
            Context ctx,
            Uri treeUri,
            List<PackageEntry> entries,
            PreseedTrust trust,
            ProgressCallback cb
    ) throws IOException {
        if (ctx == null || treeUri == null) {
            throw new IOException("未选择 Kindle 根目录");
        }
        ContentResolver cr = ctx.getContentResolver();
        String rootDocId = DocumentsContract.getTreeDocumentId(treeUri);
        if (rootDocId == null || rootDocId.trim().isEmpty()) {
            throw new IOException("无法访问所选文件夹");
        }

        if (cb != null) cb.onProgress(32, "正在检查 Kindle 目录…");
        List<String> topNames = listChildNames(cr, treeUri, rootDocId);
        String rootErr = validateKindleRootSelection(treeUri.getAuthority(), rootDocId, topNames);
        if (rootErr != null) {
            throw new IOException(rootErr);
        }

        Map<String, String> dirCache = new HashMap<>();
        dirCache.put("", rootDocId);

        String existingConfigJson = "";
        String legadoBoxDir = findChildDocId(cr, treeUri, rootDocId, "legado-box");
        if (legadoBoxDir != null) {
            String cfgDocId = findChildDocId(cr, treeUri, legadoBoxDir, "config.json");
            if (cfgDocId != null) {
                try {
                    byte[] raw = readDocBytes(cr, DocumentsContract.buildDocumentUriUsingTree(treeUri, cfgDocId));
                    existingConfigJson = new String(raw, StandardCharsets.UTF_8);
                } catch (Exception ignored) {
                }
            }
        }

        String mergedConfig = InstallPackageManager.mergePreseedIntoConfigJson(existingConfigJson, trust);
        byte[] cfgBytes = mergedConfig.getBytes(StandardCharsets.UTF_8);

        int totalFiles = entries.size() + 1;
        int doneFiles = 0;
        Map<String, byte[]> criticalVerify = new HashMap<>();

        for (PackageEntry pe : entries) {
            String parentDocId = ensureDirectoryPath(cr, treeUri, rootDocId, parentDir(pe.relativePath), dirCache);
            String fileName = baseName(pe.relativePath);
            if ("documents/LegadoBox.sh".equals(pe.relativePath)) {
                String strayTxt = findChildDocId(cr, treeUri, parentDocId, "LegadoBox.sh.txt");
                if (strayTxt != null) {
                    try {
                        DocumentsContract.deleteDocument(cr, DocumentsContract.buildDocumentUriUsingTree(treeUri, strayTxt));
                    } catch (Exception ignored) {
                    }
                }
            }
            writeOrReplaceFile(cr, treeUri, parentDocId, fileName, guessMimeType(fileName), pe.data);
            if ("legado-box/bin/legado-box".equals(pe.relativePath)
                    || "legado-box/start.sh".equals(pe.relativePath)
                    || "documents/LegadoBox.sh".equals(pe.relativePath)
                    || "extensions/legado-box/config.xml".equals(pe.relativePath)
                    || "extensions/legado-box/menu.json".equals(pe.relativePath)) {
                criticalVerify.put(pe.relativePath, pe.data);
            }
            doneFiles++;
            if (cb != null) {
                int pct = 36 + Math.min(50, (doneFiles * 50) / Math.max(1, totalFiles));
                cb.onProgress(pct, "正在写入 Kindle（请勿拔线）…");
            }
        }

        String cfgDirId = ensureDirectoryPath(cr, treeUri, rootDocId, "legado-box", dirCache);
        writeOrReplaceFile(cr, treeUri, cfgDirId, "config.json", "application/json", cfgBytes);

        if (cb != null) cb.onProgress(90, "正在核对核心文件…");
        for (Map.Entry<String, byte[]> item : criticalVerify.entrySet()) {
            String parentId = ensureDirectoryPath(cr, treeUri, rootDocId, parentDir(item.getKey()), dirCache);
            String targetId = findChildDocId(cr, treeUri, parentId, baseName(item.getKey()));
            if (targetId == null) {
                throw new IOException("核对失败，缺少文件: " + item.getKey());
            }
            byte[] readBack = readDocBytes(cr, DocumentsContract.buildDocumentUriUsingTree(treeUri, targetId));
            if (!InstallPackageManager.sha256Hex(item.getValue()).equals(InstallPackageManager.sha256Hex(readBack))) {
                throw new IOException("文件核对不一致: " + item.getKey());
            }
        }
        if (cb != null) cb.onProgress(100, "写入完成");
    }

    private static String ensureDirectoryPath(
            ContentResolver cr,
            Uri treeUri,
            String rootDocId,
            String dirPath,
            Map<String, String> dirCache
    ) throws IOException {
        if (dirPath == null || dirPath.isEmpty()) return rootDocId;
        String cached = dirCache.get(dirPath);
        if (cached != null) return cached;

        String[] parts = dirPath.split("/");
        String curDocId = rootDocId;
        StringBuilder acc = new StringBuilder();
        for (String p : parts) {
            if (p.isEmpty()) continue;
            if (acc.length() > 0) acc.append('/');
            acc.append(p);
            String key = acc.toString();
            String hit = dirCache.get(key);
            if (hit != null) {
                curDocId = hit;
                continue;
            }
            String found = findChildDocId(cr, treeUri, curDocId, p);
            if (found == null) {
                Uri parentUri = DocumentsContract.buildDocumentUriUsingTree(treeUri, curDocId);
                Uri createdUri = DocumentsContract.createDocument(cr, parentUri, DocumentsContract.Document.MIME_TYPE_DIR, p);
                if (createdUri == null) {
                    throw new IOException("无法创建目录: " + key);
                }
                found = DocumentsContract.getDocumentId(createdUri);
            }
            dirCache.put(key, found);
            curDocId = found;
        }
        return curDocId;
    }

    private static void writeOrReplaceFile(
            ContentResolver cr,
            Uri treeUri,
            String parentDocId,
            String fileName,
            String mimeType,
            byte[] data
    ) throws IOException {
        String existing = findChildDocId(cr, treeUri, parentDocId, fileName);
        if (existing != null) {
            try {
                DocumentsContract.deleteDocument(cr, DocumentsContract.buildDocumentUriUsingTree(treeUri, existing));
            } catch (Exception ignored) {
            }
        }
        Uri parentUri = DocumentsContract.buildDocumentUriUsingTree(treeUri, parentDocId);
        Uri fileUri = DocumentsContract.createDocument(cr, parentUri, mimeType, fileName);
        if (fileUri == null) {
            throw new IOException("无法写入文件: " + fileName);
        }
        boolean syncedViaPfd = false;
        try (ParcelFileDescriptor pfd = cr.openFileDescriptor(fileUri, "wt")) {
            if (pfd != null) {
                try (FileOutputStream fos = new FileOutputStream(pfd.getFileDescriptor())) {
                    fos.write(data);
                    fos.flush();
                    try {
                        pfd.getFileDescriptor().sync();
                    } catch (Throwable ignored) {
                    }
                }
                syncedViaPfd = true;
            }
        } catch (UnsupportedOperationException | SecurityException ignored) {
        }
        if (!syncedViaPfd) {
            try (OutputStream os = cr.openOutputStream(fileUri, "wt")) {
                if (os == null) {
                    throw new IOException("无法打开写入流: " + fileName);
                }
                os.write(data);
                os.flush();
            }
        }
    }

    private static List<String> listChildNames(ContentResolver cr, Uri treeUri, String parentDocId) {
        List<String> names = new ArrayList<>();
        Uri childrenUri = DocumentsContract.buildChildDocumentsUriUsingTree(treeUri, parentDocId);
        String[] proj = new String[]{DocumentsContract.Document.COLUMN_DISPLAY_NAME};
        try (Cursor cursor = cr.query(childrenUri, proj, null, null, null)) {
            if (cursor == null) return names;
            while (cursor.moveToNext()) {
                String name = cursor.getString(0);
                if (name != null) {
                    names.add(name);
                }
            }
        } catch (Exception ignored) {
        }
        return names;
    }

    private static String findChildDocId(ContentResolver cr, Uri treeUri, String parentDocId, String targetName) {
        Uri childrenUri = DocumentsContract.buildChildDocumentsUriUsingTree(treeUri, parentDocId);
        String[] proj = new String[]{
                DocumentsContract.Document.COLUMN_DOCUMENT_ID,
                DocumentsContract.Document.COLUMN_DISPLAY_NAME,
                DocumentsContract.Document.COLUMN_MIME_TYPE
        };
        try (Cursor cursor = cr.query(childrenUri, proj, null, null, null)) {
            if (cursor == null) return null;
            while (cursor.moveToNext()) {
                String docId = cursor.getString(0);
                String name = cursor.getString(1);
                if (targetName.equalsIgnoreCase(name)) {
                    return docId;
                }
            }
        } catch (Exception ignored) {
        }
        return null;
    }

    private static byte[] readDocBytes(ContentResolver cr, Uri docUri) throws IOException {
        try (InputStream is = cr.openInputStream(docUri)) {
            if (is == null) throw new IOException("无法读取文件");
            return InstallPackageManager.readAllLimited(is, 32 * 1024 * 1024);
        }
    }

    private static String guessMimeType(String name) {
        String low = name.toLowerCase();
        if (low.endsWith(".png")) return "image/png";
        if (low.endsWith(".json")) return "application/json";
        if (low.endsWith(".xml")) return "application/xml";
        if (low.endsWith(".md") || low.endsWith(".txt")) return "text/plain";
        return "application/octet-stream";
    }

    private static String parentDir(String rel) {
        int idx = rel.lastIndexOf('/');
        return idx > 0 ? rel.substring(0, idx) : "";
    }

    private static String baseName(String rel) {
        int idx = rel.lastIndexOf('/');
        return idx >= 0 ? rel.substring(idx + 1) : rel;
    }
}
