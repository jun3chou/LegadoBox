package cn.legadobox.companion.store;

import android.content.Context;
import android.graphics.Bitmap;
import android.graphics.BitmapFactory;
import java.io.ByteArrayOutputStream;
import java.io.File;
import java.io.FileInputStream;
import java.io.FileOutputStream;
import java.nio.charset.StandardCharsets;
import java.util.HashMap;
import java.util.Map;

public final class WallpaperPreviewCache {
    private static final int MAX_DIM_PX = 1080;
    private static final String CACHE_SCHEMA = "hd2:";
    private static final int MAX_DISK_BYTES = 2 * 1024 * 1024;

    private final File cacheDir;
    private final Map<String, Bitmap> memCache = new HashMap<>();
    private final Map<String, String> memVer = new HashMap<>();

    public WallpaperPreviewCache(Context context) {
        this.cacheDir = new File(context.getApplicationContext().getCacheDir(), "device_wallpapers");
        if (!cacheDir.exists()) {
            //noinspection ResultOfMethodCallIgnored
            cacheDir.mkdirs();
        }
    }

    // Transitions can reuse the card bitmap but must never decode from disk.
    public synchronized Bitmap peek(String deviceId) {
        Bitmap bmp = memCache.get(safeKey(deviceId));
        return bmp != null && !bmp.isRecycled() ? bmp : null;
    }

    public synchronized Bitmap getCachedSync(String deviceId) {
        String key = safeKey(deviceId);
        if (key.isEmpty()) return null;
        Bitmap cached = memCache.get(key);
        if (cached != null && !cached.isRecycled()) {
            return cached;
        }
        File imgFile = new File(cacheDir, key + ".jpg");
        if (!imgFile.isFile() || imgFile.length() <= 0 || imgFile.length() > MAX_DISK_BYTES) {
            return null;
        }
        Bitmap bmp = BitmapFactory.decodeFile(imgFile.getAbsolutePath());
        if (bmp != null) {
            memCache.put(key, bmp);
        }
        return bmp;
    }

    public synchronized String getCachedVersion(String deviceId) {
        String key = safeKey(deviceId);
        if (key.isEmpty()) return "";
        String v = memVer.get(key);
        if (v != null) return v;
        File verFile = new File(cacheDir, key + ".ver");
        if (!verFile.isFile() || verFile.length() <= 0 || verFile.length() > 2048) {
            return "";
        }
        try (FileInputStream fis = new FileInputStream(verFile)) {
            ByteArrayOutputStream bos = new ByteArrayOutputStream();
            byte[] buf = new byte[256];
            int n;
            while ((n = fis.read(buf)) != -1) {
                bos.write(buf, 0, n);
            }
            String raw = new String(bos.toByteArray(), StandardCharsets.UTF_8).trim();
            if (!raw.startsWith(CACHE_SCHEMA)) {
                return "";
            }
            v = raw.substring(CACHE_SCHEMA.length());
            memVer.put(key, v);
            return v;
        } catch (Exception ignored) {
            return "";
        }
    }

    public synchronized Bitmap putFromBytes(String deviceId, String verKey, byte[] rawBytes) {
        String key = safeKey(deviceId);
        if (key.isEmpty() || rawBytes == null || rawBytes.length == 0) return null;

        BitmapFactory.Options bounds = new BitmapFactory.Options();
        bounds.inJustDecodeBounds = true;
        BitmapFactory.decodeByteArray(rawBytes, 0, rawBytes.length, bounds);
        if (bounds.outWidth <= 0 || bounds.outHeight <= 0) {
            return null;
        }

        int sample = 1;
        int w = bounds.outWidth;
        int h = bounds.outHeight;
        while ((w / (sample * 2)) >= MAX_DIM_PX || (h / (sample * 2)) >= MAX_DIM_PX) {
            sample *= 2;
        }

        BitmapFactory.Options opts = new BitmapFactory.Options();
        opts.inSampleSize = sample;
        opts.inPreferredConfig = Bitmap.Config.ARGB_8888;
        Bitmap decoded = BitmapFactory.decodeByteArray(rawBytes, 0, rawBytes.length, opts);
        if (decoded == null) return null;

        Bitmap finalBmp = decoded;
        int dw = decoded.getWidth();
        int dh = decoded.getHeight();
        if (dw > MAX_DIM_PX || dh > MAX_DIM_PX) {
            float scale = Math.min((float) MAX_DIM_PX / dw, (float) MAX_DIM_PX / dh);
            int tw = Math.max(1, Math.round(dw * scale));
            int th = Math.max(1, Math.round(dh * scale));
            Bitmap scaled = Bitmap.createScaledBitmap(decoded, tw, th, true);
            if (scaled != decoded) {
                decoded.recycle();
                finalBmp = scaled;
            }
        }

        if (!cacheDir.exists()) {
            //noinspection ResultOfMethodCallIgnored
            cacheDir.mkdirs();
        }
        File imgTmp = new File(cacheDir, key + ".jpg.tmp");
        File imgDst = new File(cacheDir, key + ".jpg");
        try (FileOutputStream fos = new FileOutputStream(imgTmp)) {
            finalBmp.compress(Bitmap.CompressFormat.JPEG, 93, fos);
            fos.flush();
            if (imgDst.exists()) {
                //noinspection ResultOfMethodCallIgnored
                imgDst.delete();
            }
            //noinspection ResultOfMethodCallIgnored
            imgTmp.renameTo(imgDst);
        } catch (Exception ignored) {
            //noinspection ResultOfMethodCallIgnored
            imgTmp.delete();
        }

        String safeVer = verKey != null ? verKey.trim() : "";
        File verTmp = new File(cacheDir, key + ".ver.tmp");
        File verDst = new File(cacheDir, key + ".ver");
        try (FileOutputStream fos = new FileOutputStream(verTmp)) {
            fos.write((CACHE_SCHEMA + safeVer).getBytes(StandardCharsets.UTF_8));
            fos.flush();
            if (verDst.exists()) {
                //noinspection ResultOfMethodCallIgnored
                verDst.delete();
            }
            //noinspection ResultOfMethodCallIgnored
            verTmp.renameTo(verDst);
        } catch (Exception ignored) {
            //noinspection ResultOfMethodCallIgnored
            verTmp.delete();
        }

        memCache.put(key, finalBmp);
        memVer.put(key, safeVer);
        return finalBmp;
    }

    public synchronized boolean isLowResCached(String deviceId) {
        Bitmap bmp = getCachedSync(deviceId);
        return bmp != null && Math.max(bmp.getWidth(), bmp.getHeight()) < 500;
    }

    public synchronized void clearDevice(String deviceId) {
        String key = safeKey(deviceId);
        if (key.isEmpty()) return;
        memCache.remove(key);
        memVer.remove(key);
        File imgDst = new File(cacheDir, key + ".jpg");
        File verDst = new File(cacheDir, key + ".ver");
        if (imgDst.exists()) {
            //noinspection ResultOfMethodCallIgnored
            imgDst.delete();
        }
        if (verDst.exists()) {
            //noinspection ResultOfMethodCallIgnored
            verDst.delete();
        }
    }

    private static String safeKey(String deviceId) {
        if (deviceId == null) return "";
        return deviceId.trim().replaceAll("[^a-zA-Z0-9._-]", "_");
    }
}
