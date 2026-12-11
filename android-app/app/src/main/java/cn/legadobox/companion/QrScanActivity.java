package cn.legadobox.companion;

import android.app.Activity;
import android.content.Context;
import android.content.Intent;
import android.graphics.Canvas;
import android.graphics.Color;
import android.graphics.Insets;
import android.graphics.Paint;
import android.graphics.PorterDuff;
import android.graphics.PorterDuffXfermode;
import android.graphics.RectF;
import android.graphics.drawable.GradientDrawable;
import android.hardware.Camera;
import android.os.Build;
import android.os.Bundle;
import android.util.TypedValue;
import android.view.Gravity;
import android.view.HapticFeedbackConstants;
import android.view.SurfaceHolder;
import android.view.SurfaceView;
import android.view.View;
import android.view.ViewGroup;
import android.view.WindowInsets;
import android.view.WindowInsetsController;
import android.widget.FrameLayout;
import android.widget.TextView;
import cn.legadobox.companion.model.DeviceModels.QrPayload;
import com.google.zxing.BarcodeFormat;
import com.google.zxing.BinaryBitmap;
import com.google.zxing.DecodeHintType;
import com.google.zxing.MultiFormatReader;
import com.google.zxing.PlanarYUVLuminanceSource;
import com.google.zxing.Result;
import com.google.zxing.common.GlobalHistogramBinarizer;
import com.google.zxing.common.HybridBinarizer;
import java.util.Collections;
import java.util.EnumMap;
import java.util.List;
import java.util.Map;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.atomic.AtomicBoolean;

@SuppressWarnings("deprecation")
public class QrScanActivity extends Activity implements SurfaceHolder.Callback, Camera.PreviewCallback {
    public static final String EXTRA_QR_TEXT = "qr_text";

    private SurfaceView surfaceView;
    private Camera camera;
    private ExecutorService decodeExecutor;
    private MultiFormatReader reader;
    private final AtomicBoolean decoding = new AtomicBoolean(false);
    private final AtomicBoolean found = new AtomicBoolean(false);
    private long lastDecodeAt = 0L;

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);

        decodeExecutor = Executors.newSingleThreadExecutor();
        reader = new MultiFormatReader();
        Map<DecodeHintType, Object> hints = new EnumMap<>(DecodeHintType.class);
        hints.put(DecodeHintType.POSSIBLE_FORMATS, Collections.singletonList(BarcodeFormat.QR_CODE));
        hints.put(DecodeHintType.TRY_HARDER, Boolean.TRUE);
        reader.setHints(hints);

        FrameLayout root = new FrameLayout(this);
        root.setBackgroundColor(Color.BLACK);

        surfaceView = new SurfaceView(this);
        surfaceView.getHolder().addCallback(this);
        root.addView(surfaceView, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.MATCH_PARENT
        ));

        ViewfinderOverlay overlay = new ViewfinderOverlay(this);
        root.addView(overlay, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.MATCH_PARENT
        ));

        TextView backBtn = new TextView(this);
        backBtn.setText("返回");
        backBtn.setTextColor(Color.WHITE);
        backBtn.setTextSize(TypedValue.COMPLEX_UNIT_SP, 14);
        int padH = dp(16);
        int padV = dp(8);
        backBtn.setPadding(padH, padV, padH, padV);
        GradientDrawable pillBg = new GradientDrawable();
        pillBg.setColor(Color.argb(140, 20, 20, 20));
        pillBg.setCornerRadius(dp(18));
        backBtn.setBackground(pillBg);
        backBtn.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                setResult(RESULT_CANCELED);
                finish();
            }
        });
        final FrameLayout.LayoutParams backLp = new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
                Gravity.TOP | Gravity.START
        );
        backLp.setMargins(dp(16), dp(16), 0, 0);
        root.addView(backBtn, backLp);

        TextView hintView = new TextView(this);
        hintView.setText("对准 Kindle 屏幕二维码，扫一次自动绑定");
        hintView.setTextColor(Color.WHITE);
        hintView.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13);
        hintView.setGravity(Gravity.CENTER);
        hintView.setPadding(dp(16), dp(10), dp(16), dp(10));
        GradientDrawable hintBg = new GradientDrawable();
        hintBg.setColor(Color.argb(150, 15, 15, 15));
        hintBg.setCornerRadius(dp(18));
        hintView.setBackground(hintBg);
        final FrameLayout.LayoutParams hintLp = new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
                Gravity.BOTTOM | Gravity.CENTER_HORIZONTAL
        );
        hintLp.setMargins(dp(24), 0, dp(24), dp(52));
        root.addView(hintView, hintLp);

        root.setOnApplyWindowInsetsListener(new View.OnApplyWindowInsetsListener() {
            @Override
            @SuppressWarnings("deprecation")
            public WindowInsets onApplyWindowInsets(View v, WindowInsets insets) {
                int left = 0;
                int top = 0;
                int right = 0;
                int bottom = 0;
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
                    Insets bars = insets.getInsets(
                            WindowInsets.Type.systemBars() | WindowInsets.Type.displayCutout());
                    left = bars.left;
                    top = bars.top;
                    right = bars.right;
                    bottom = bars.bottom;
                } else {
                    left = insets.getSystemWindowInsetLeft();
                    top = insets.getSystemWindowInsetTop();
                    right = insets.getSystemWindowInsetRight();
                    bottom = insets.getSystemWindowInsetBottom();
                }
                backLp.setMargins(dp(16) + left, dp(16) + top, 0, 0);
                backBtn.setLayoutParams(backLp);
                hintLp.setMargins(dp(24) + left, 0, dp(24) + right, dp(52) + bottom);
                hintView.setLayoutParams(hintLp);
                return insets;
            }
        });

        setContentView(root);
        applyEdgeToEdge();
    }

    @SuppressWarnings("deprecation")
    private void applyEdgeToEdge() {
        getWindow().setStatusBarColor(Color.TRANSPARENT);
        getWindow().setNavigationBarColor(Color.TRANSPARENT);
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            getWindow().setNavigationBarContrastEnforced(false);
            getWindow().setStatusBarContrastEnforced(false);
        }
        View decor = getWindow().getDecorView();
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            getWindow().setDecorFitsSystemWindows(false);
            WindowInsetsController wic = decor != null ? decor.getWindowInsetsController() : null;
            if (wic != null) {
                int mask = WindowInsetsController.APPEARANCE_LIGHT_STATUS_BARS
                        | WindowInsetsController.APPEARANCE_LIGHT_NAVIGATION_BARS;
                wic.setSystemBarsAppearance(0, mask);
            }
        } else if (decor != null) {
            decor.setSystemUiVisibility(
                    View.SYSTEM_UI_FLAG_LAYOUT_STABLE
                            | View.SYSTEM_UI_FLAG_LAYOUT_FULLSCREEN
                            | View.SYSTEM_UI_FLAG_LAYOUT_HIDE_NAVIGATION
            );
        }
    }

    @Override
    protected void onPause() {
        super.onPause();
        releaseCamera();
    }

    @Override
    protected void onDestroy() {
        super.onDestroy();
        releaseCamera();
        if (decodeExecutor != null) {
            decodeExecutor.shutdownNow();
        }
    }

    @Override
    public void surfaceCreated(SurfaceHolder holder) {
        openCamera(holder);
    }

    @Override
    public void surfaceChanged(SurfaceHolder holder, int format, int width, int height) {
        if (camera == null) {
            openCamera(holder);
        }
    }

    @Override
    public void surfaceDestroyed(SurfaceHolder holder) {
        releaseCamera();
    }

    private void openCamera(SurfaceHolder holder) {
        if (camera != null || found.get()) return;
        try {
            camera = Camera.open();
            if (camera == null) {
                setResult(RESULT_CANCELED);
                finish();
                return;
            }
            Camera.Parameters params = camera.getParameters();
            Camera.Size bestSize = pickBestPreviewSize(params.getSupportedPreviewSizes());
            if (bestSize != null) {
                params.setPreviewSize(bestSize.width, bestSize.height);
            }
            List<String> focusModes = params.getSupportedFocusModes();
            if (focusModes != null) {
                if (focusModes.contains(Camera.Parameters.FOCUS_MODE_CONTINUOUS_PICTURE)) {
                    params.setFocusMode(Camera.Parameters.FOCUS_MODE_CONTINUOUS_PICTURE);
                } else if (focusModes.contains(Camera.Parameters.FOCUS_MODE_AUTO)) {
                    params.setFocusMode(Camera.Parameters.FOCUS_MODE_AUTO);
                }
            }
            camera.setParameters(params);
            camera.setDisplayOrientation(90);
            camera.setPreviewDisplay(holder);
            camera.setPreviewCallback(this);
            camera.startPreview();
        } catch (Exception e) {
            releaseCamera();
            setResult(RESULT_CANCELED);
            finish();
        }
    }

    private void releaseCamera() {
        if (camera != null) {
            try {
                camera.setPreviewCallback(null);
            } catch (Exception ignored) {
            }
            try {
                camera.stopPreview();
            } catch (Exception ignored) {
            }
            try {
                camera.release();
            } catch (Exception ignored) {
            }
            camera = null;
        }
    }

    @Override
    public void onPreviewFrame(byte[] data, Camera cam) {
        if (data == null || found.get() || decoding.get()) return;
        long now = System.currentTimeMillis();
        if (now - lastDecodeAt < 140L) return;
        lastDecodeAt = now;

        final int width;
        final int height;
        try {
            Camera.Size sz = cam.getParameters().getPreviewSize();
            width = sz.width;
            height = sz.height;
        } catch (Exception e) {
            return;
        }
        if (width <= 0 || height <= 0) return;

        final byte[] copy = data.clone();
        if (!decoding.compareAndSet(false, true)) return;
        decodeExecutor.submit(new Runnable() {
            @Override
            public void run() {
                try {
                    String text = decodeQrFromYuv(copy, width, height);
                    if (text != null && QrPayload.parseQrUrl(text) != null && found.compareAndSet(false, true)) {
                        final String matched = text.trim();
                        runOnUiThread(new Runnable() {
                            @Override
                            public void run() {
                                surfaceView.performHapticFeedback(HapticFeedbackConstants.VIRTUAL_KEY);
                                releaseCamera();
                                Intent res = new Intent();
                                res.putExtra(EXTRA_QR_TEXT, matched);
                                setResult(RESULT_OK, res);
                                finish();
                            }
                        });
                    }
                } finally {
                    decoding.set(false);
                }
            }
        });
    }

    private String decodeQrFromYuv(byte[] yuv, int width, int height) {
        // Focus on center square region first for faster, cleaner e-ink QR decoding.
        int box = (int) (Math.min(width, height) * 0.72f);
        int left = Math.max(0, (width - box) / 2);
        int top = Math.max(0, (height - box) / 2);

        String hit = tryDecode(yuv, width, height, left, top, box, box);
        if (hit != null) return hit;

        return tryDecode(yuv, width, height, 0, 0, width, height);
    }

    private String tryDecode(byte[] yuv, int dataW, int dataH, int left, int top, int width, int height) {
        try {
            PlanarYUVLuminanceSource source = new PlanarYUVLuminanceSource(
                    yuv, dataW, dataH, left, top, width, height, false
            );
            try {
                Result r = reader.decodeWithState(new BinaryBitmap(new HybridBinarizer(source)));
                if (r != null && r.getText() != null) return r.getText();
            } catch (Exception ignored) {
            } finally {
                reader.reset();
            }
            try {
                Result r = reader.decodeWithState(new BinaryBitmap(new GlobalHistogramBinarizer(source)));
                if (r != null && r.getText() != null) return r.getText();
            } catch (Exception ignored) {
            } finally {
                reader.reset();
            }
        } catch (Exception ignored) {
        }
        return null;
    }

    private static Camera.Size pickBestPreviewSize(List<Camera.Size> sizes) {
        if (sizes == null || sizes.isEmpty()) return null;
        Camera.Size best = sizes.get(0);
        int bestScore = Integer.MAX_VALUE;
        for (Camera.Size s : sizes) {
            int areaDiff = Math.abs((s.width * s.height) - (1280 * 720));
            if (s.width >= 640 && s.height >= 480 && areaDiff < bestScore) {
                bestScore = areaDiff;
                best = s;
            }
        }
        return best;
    }

    private int dp(int v) {
        return (int) TypedValue.applyDimension(TypedValue.COMPLEX_UNIT_DIP, v, getResources().getDisplayMetrics());
    }

    private static final class ViewfinderOverlay extends View {
        private final Paint dimPaint = new Paint();
        private final Paint clearPaint = new Paint();
        private final Paint borderPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
        private final RectF boxRect = new RectF();

        ViewfinderOverlay(Context ctx) {
            super(ctx);
            setLayerType(LAYER_TYPE_SOFTWARE, null);
            dimPaint.setColor(Color.argb(140, 0, 0, 0));
            clearPaint.setXfermode(new PorterDuffXfermode(PorterDuff.Mode.CLEAR));
            borderPaint.setColor(Color.WHITE);
            borderPaint.setStyle(Paint.Style.STROKE);
            borderPaint.setStrokeWidth(ctx.getResources().getDisplayMetrics().density * 3f);
            borderPaint.setStrokeCap(Paint.Cap.ROUND);
        }

        @Override
        protected void onDraw(Canvas canvas) {
            super.onDraw(canvas);
            int w = getWidth();
            int h = getHeight();
            float side = Math.min(w, h) * 0.64f;
            float left = (w - side) / 2f;
            float top = (h - side) / 2f - h * 0.04f;
            boxRect.set(left, top, left + side, top + side);

            canvas.drawRect(0, 0, w, h, dimPaint);
            float r = getResources().getDisplayMetrics().density * 16f;
            canvas.drawRoundRect(boxRect, r, r, clearPaint);

            float arm = getResources().getDisplayMetrics().density * 24f;
            // Top-left
            canvas.drawLine(boxRect.left, boxRect.top + arm, boxRect.left, boxRect.top, borderPaint);
            canvas.drawLine(boxRect.left, boxRect.top, boxRect.left + arm, boxRect.top, borderPaint);
            // Top-right
            canvas.drawLine(boxRect.right - arm, boxRect.top, boxRect.right, boxRect.top, borderPaint);
            canvas.drawLine(boxRect.right, boxRect.top, boxRect.right, boxRect.top + arm, borderPaint);
            // Bottom-left
            canvas.drawLine(boxRect.left, boxRect.bottom - arm, boxRect.left, boxRect.bottom, borderPaint);
            canvas.drawLine(boxRect.left, boxRect.bottom, boxRect.left + arm, boxRect.bottom, borderPaint);
            // Bottom-right
            canvas.drawLine(boxRect.right - arm, boxRect.bottom, boxRect.right, boxRect.bottom, borderPaint);
            canvas.drawLine(boxRect.right, boxRect.bottom - arm, boxRect.right, boxRect.bottom, borderPaint);
        }
    }
}
