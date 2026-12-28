package cn.legadobox.companion.util;

import android.content.ContentProvider;
import android.content.ContentValues;
import android.content.Context;
import android.content.res.AssetFileDescriptor;
import android.database.Cursor;
import android.database.MatrixCursor;
import android.net.Uri;
import android.os.ParcelFileDescriptor;
import android.provider.OpenableColumns;
import java.io.File;
import java.io.FileNotFoundException;
import java.util.Arrays;
import java.util.Comparator;
import java.util.Locale;

public final class ShareImageProvider extends ContentProvider {
    public static File getShareDir(Context ctx) {
        File dir = new File(ctx.getCacheDir(), "shared-images");
        if (!dir.exists()) {
            dir.mkdirs();
        }
        return dir;
    }

    public static Uri buildUri(Context ctx, File cacheFile) {
        return new Uri.Builder()
                .scheme("content")
                .authority(ctx.getPackageName() + ".shareimageprovider")
                .appendPath(cacheFile.getName())
                .build();
    }

    public static void pruneOldFiles(File dir, int keepMax) {
        if (dir == null || !dir.isDirectory() || keepMax < 0) return;
        File[] files = dir.listFiles();
        if (files == null || files.length <= keepMax) return;
        Arrays.sort(files, new Comparator<File>() {
            @Override
            public int compare(File a, File b) {
                return Long.compare(a.lastModified(), b.lastModified());
            }
        });
        int removeCount = files.length - keepMax;
        for (int i = 0; i < removeCount; i++) {
            if (files[i] != null && files[i].isFile()) {
                files[i].delete();
            }
        }
    }

    private static boolean isAllowedImageName(String name) {
        String lower = name.toLowerCase(Locale.ROOT);
        return lower.endsWith(".png")
                || lower.endsWith(".jpg")
                || lower.endsWith(".jpeg")
                || lower.endsWith(".webp");
    }

    @Override
    public boolean onCreate() {
        return true;
    }

    private File resolveSafeFile(Uri uri) throws FileNotFoundException {
        Context ctx = getContext();
        if (ctx == null || uri == null) {
            throw new FileNotFoundException("无效图片请求");
        }
        String name = uri.getLastPathSegment();
        if (name == null || name.isEmpty() || name.contains("/") || name.contains("\\") || "..".equals(name)) {
            throw new FileNotFoundException("非法文件名");
        }
        if (!isAllowedImageName(name)) {
            throw new FileNotFoundException("不支持的图片格式");
        }
        File dir = getShareDir(ctx);
        File target = new File(dir, name);
        if (!target.exists() || !target.isFile()) {
            throw new FileNotFoundException("图片不存在: " + name);
        }
        return target;
    }

    @Override
    public ParcelFileDescriptor openFile(Uri uri, String mode) throws FileNotFoundException {
        File file = resolveSafeFile(uri);
        return ParcelFileDescriptor.open(file, ParcelFileDescriptor.MODE_READ_ONLY);
    }

    @Override
    public AssetFileDescriptor openAssetFile(Uri uri, String mode) throws FileNotFoundException {
        File file = resolveSafeFile(uri);
        ParcelFileDescriptor pfd = ParcelFileDescriptor.open(file, ParcelFileDescriptor.MODE_READ_ONLY);
        return new AssetFileDescriptor(pfd, 0L, file.length());
    }

    @Override
    public Cursor query(Uri uri, String[] projection, String selection, String[] selectionArgs, String sortOrder) {
        try {
            File file = resolveSafeFile(uri);
            String[] cols = projection != null ? projection : new String[]{OpenableColumns.DISPLAY_NAME, OpenableColumns.SIZE};
            MatrixCursor cursor = new MatrixCursor(cols, 1);
            Object[] row = new Object[cols.length];
            for (int i = 0; i < cols.length; i++) {
                if (OpenableColumns.DISPLAY_NAME.equals(cols[i])) {
                    row[i] = file.getName();
                } else if (OpenableColumns.SIZE.equals(cols[i])) {
                    row[i] = file.length();
                }
            }
            cursor.addRow(row);
            return cursor;
        } catch (FileNotFoundException e) {
            return null;
        }
    }

    @Override
    public String getType(Uri uri) {
        String name = uri != null ? uri.getLastPathSegment() : null;
        return WebDownloadHelper.normalizeMimeType(name, null);
    }

    @Override
    public Uri insert(Uri uri, ContentValues values) {
        return null;
    }

    @Override
    public int delete(Uri uri, String selection, String[] selectionArgs) {
        return 0;
    }

    @Override
    public int update(Uri uri, ContentValues values, String selection, String[] selectionArgs) {
        return 0;
    }
}
