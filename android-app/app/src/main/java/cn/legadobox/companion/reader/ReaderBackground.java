package cn.legadobox.companion.reader;

import android.content.ContentResolver;
import android.graphics.Bitmap;
import android.graphics.BitmapFactory;
import android.graphics.ImageDecoder;
import android.graphics.Matrix;
import android.media.ExifInterface;
import android.net.Uri;
import android.os.Build;

import java.io.File;
import java.io.FileInputStream;
import java.io.FileOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.nio.file.Files;
import java.nio.file.StandardCopyOption;

/** One local, metadata-free photo. Only a confirmed crop replaces the saved image. */
final class ReaderBackground {
    private static final int MAX_EDGE = 1800;
    private final File saved;
    private final File pending;

    ReaderBackground(File directory) {
        saved = new File(directory, "reader-background.jpg");
        pending = new File(directory, "reader-background.tmp");
    }

    boolean available() {
        return saved.isFile();
    }

    InputStream open(boolean preview) throws IOException {
        return new FileInputStream(preview ? pending : saved);
    }

    boolean commit() {
        try {
            Files.move(pending.toPath(), saved.toPath(), StandardCopyOption.ATOMIC_MOVE,
                    StandardCopyOption.REPLACE_EXISTING);
            return true;
        } catch (IOException e) {
            return false;
        }
    }

    boolean delete(boolean preview) {
        File file = preview ? pending : saved;
        return !file.exists() || file.delete();
    }

    // Keep the full photo out of the WebView, including when the picker returns a panorama.
    static int sampleSize(int width, int height) throws IOException {
        if (width <= 0 || height <= 0) throw new IOException("Invalid image bounds");
        int sample = 1;
        while (Math.max(width, height) / sample > MAX_EDGE) sample *= 2;
        return sample;
    }

    boolean prepare(ContentResolver resolver, Uri uri) {
        Bitmap bitmap = null;
        try {
            if (!ContentResolver.SCHEME_CONTENT.equals(uri.getScheme())) return false;
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
                bitmap = ImageDecoder.decodeBitmap(ImageDecoder.createSource(resolver, uri), (decoder, info, src) -> {
                    int w = info.getSize().getWidth(), h = info.getSize().getHeight();
                    double scale = Math.min(1d, (double) MAX_EDGE / Math.max(w, h));
                    decoder.setTargetSize(Math.max(1, (int) (w * scale)), Math.max(1, (int) (h * scale)));
                    decoder.setAllocator(ImageDecoder.ALLOCATOR_SOFTWARE);
                });
            } else {
                bitmap = decodeLegacy(resolver, uri);
            }
            if (bitmap == null) return false;
            try (FileOutputStream out = new FileOutputStream(pending)) {
                if (bitmap.compress(Bitmap.CompressFormat.JPEG, 90, out)) return true;
            }
        } catch (IOException | RuntimeException | OutOfMemoryError ignored) {
            // Unsupported formats and revoked grants leave the current background untouched.
        } finally {
            if (bitmap != null) bitmap.recycle();
        }
        delete(true);
        return false;
    }

    private static Bitmap decodeLegacy(ContentResolver resolver, Uri uri) throws IOException {
        BitmapFactory.Options opts = new BitmapFactory.Options();
        opts.inJustDecodeBounds = true;
        try (InputStream in = resolver.openInputStream(uri)) {
            BitmapFactory.decodeStream(in, null, opts);
        }
        opts.inJustDecodeBounds = false;
        opts.inSampleSize = sampleSize(opts.outWidth, opts.outHeight);
        Matrix transform = new Matrix();
        try (InputStream in = resolver.openInputStream(uri)) {
            if (in != null) {
                ExifInterface exif = new ExifInterface(in);
                switch (exif.getAttributeInt(ExifInterface.TAG_ORIENTATION, ExifInterface.ORIENTATION_NORMAL)) {
                    case ExifInterface.ORIENTATION_FLIP_HORIZONTAL -> transform.setScale(-1, 1);
                    case ExifInterface.ORIENTATION_FLIP_VERTICAL -> transform.setScale(1, -1);
                    case ExifInterface.ORIENTATION_ROTATE_90 -> transform.setRotate(90);
                    case ExifInterface.ORIENTATION_ROTATE_180 -> transform.setRotate(180);
                    case ExifInterface.ORIENTATION_ROTATE_270 -> transform.setRotate(270);
                    case ExifInterface.ORIENTATION_TRANSPOSE, ExifInterface.ORIENTATION_TRANSVERSE -> {
                        transform.setRotate(exif.getAttributeInt(ExifInterface.TAG_ORIENTATION, 0)
                                == ExifInterface.ORIENTATION_TRANSPOSE ? 90 : -90);
                        transform.postScale(-1, 1);
                    }
                }
            }
        } catch (IOException ignored) {
            // Some providers return a stream without EXIF support.
        }
        try (InputStream in = resolver.openInputStream(uri)) {
            Bitmap src = BitmapFactory.decodeStream(in, null, opts);
            if (src == null || transform.isIdentity()) return src;
            Bitmap rotated = Bitmap.createBitmap(src, 0, 0, src.getWidth(), src.getHeight(), transform, true);
            if (rotated != src) src.recycle();
            return rotated;
        }
    }
}
