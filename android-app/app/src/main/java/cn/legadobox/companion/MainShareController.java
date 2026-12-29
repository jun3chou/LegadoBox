package cn.legadobox.companion;

import android.Manifest;
import android.animation.Animator;
import android.animation.AnimatorListenerAdapter;
import android.animation.ObjectAnimator;
import android.app.Activity;
import android.app.AlertDialog;
import android.app.Dialog;
import android.app.DownloadManager;
import android.content.ClipData;
import android.content.ClipboardManager;
import android.content.ContentValues;
import android.content.Context;
import android.content.DialogInterface;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.content.res.ColorStateList;
import android.content.res.Configuration;
import android.database.Cursor;
import android.graphics.Bitmap;
import android.graphics.Canvas;
import android.graphics.Color;
import android.graphics.ColorFilter;
import android.graphics.Insets;
import android.graphics.Paint;
import android.graphics.PixelFormat;
import android.graphics.RadialGradient;
import android.graphics.Rect;
import android.graphics.RectF;
import android.graphics.RenderEffect;
import android.graphics.Shader;
import android.graphics.Typeface;
import android.graphics.drawable.ColorDrawable;
import android.graphics.drawable.Drawable;
import android.graphics.drawable.GradientDrawable;
import android.graphics.drawable.RippleDrawable;
import android.media.MediaScannerConnection;
import android.net.ConnectivityManager;
import android.net.Network;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.os.Environment;
import android.os.Handler;
import android.os.Looper;
import android.provider.MediaStore;
import android.provider.OpenableColumns;
import android.provider.Settings;
import android.text.Editable;
import android.text.InputFilter;
import android.text.InputType;
import android.text.TextUtils;
import android.text.TextWatcher;
import android.transition.ChangeBounds;
import android.transition.Fade;
import android.transition.TransitionManager;
import android.transition.TransitionSet;
import android.util.TypedValue;
import android.view.Gravity;
import android.view.KeyEvent;
import android.view.MotionEvent;
import android.view.View;
import android.view.ViewGroup;
import android.view.Window;
import android.view.WindowInsets;
import android.view.WindowInsetsController;
import android.view.animation.AccelerateInterpolator;
import android.view.animation.DecelerateInterpolator;
import android.view.animation.PathInterpolator;
import android.view.inputmethod.EditorInfo;
import android.view.inputmethod.InputMethodManager;
import android.webkit.CookieManager;
import android.webkit.DownloadListener;
import android.webkit.JavascriptInterface;
import android.webkit.URLUtil;
import android.webkit.ValueCallback;
import android.webkit.WebChromeClient;
import android.webkit.WebResourceError;
import android.webkit.WebResourceRequest;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.ArrayAdapter;
import android.widget.Button;
import android.widget.EditText;
import android.widget.FrameLayout;
import android.widget.ImageView;
import android.widget.LinearLayout;
import android.widget.ProgressBar;
import android.widget.ScrollView;
import android.widget.Spinner;
import android.widget.TextView;
import cn.legadobox.companion.model.DeviceModels;
import cn.legadobox.companion.model.DeviceModels.BoundDevice;
import cn.legadobox.companion.model.DeviceModels.DiscoveredDevice;
import cn.legadobox.companion.model.DeviceModels.HubLightState;
import cn.legadobox.companion.model.DeviceModels.QrPayload;
import cn.legadobox.companion.model.DeviceModels.ShareAction;
import cn.legadobox.companion.model.DeviceModels.SharedFileItem;
import cn.legadobox.companion.net.KindleBoxApi;
import cn.legadobox.companion.net.KindleBoxApi.ActionResult;
import cn.legadobox.companion.net.KindleBoxApi.AuthCheckResult;
import cn.legadobox.companion.net.KindleBoxApi.BindResult;
import cn.legadobox.companion.net.KindleBoxApi.SelfUpdateCheckResult;
import cn.legadobox.companion.net.KindleBoxApi.UploadResult;
import cn.legadobox.companion.net.KindleBoxApi.WallpaperDescriptor;
import cn.legadobox.companion.install.ApkInstallResultReceiver;
import cn.legadobox.companion.install.AppReleaseHistory;
import cn.legadobox.companion.install.AppSelfUpdateManager;
import cn.legadobox.companion.install.AppSelfUpdateManager.AppUpdateCheckResult;
import cn.legadobox.companion.install.InstallWizardActivity;
import cn.legadobox.companion.ui.OfflineBoxView;
import cn.legadobox.companion.reader.LocalLibraryStore;
import cn.legadobox.companion.reader.ShelfHomeView;
import cn.legadobox.companion.reader.ReaderActivity;
import cn.legadobox.companion.reader.ReaderModels;
import cn.legadobox.companion.reader.ReaderSyncManager;
import cn.legadobox.companion.net.LanDiscoveryEngine;
import cn.legadobox.companion.net.LanDiscoveryEngine.ScanMode;
import cn.legadobox.companion.remote.RemoteModels.RemoteDeviceTarget;
import cn.legadobox.companion.remote.RemotePrefs;
import cn.legadobox.companion.remote.RemoteTurnActivity;
import cn.legadobox.companion.store.DeviceStore;
import cn.legadobox.companion.store.WallpaperPreviewCache;
import cn.legadobox.companion.ui.Kindle3DInspectView;
import cn.legadobox.companion.ui.KindlePortalTransition;
import cn.legadobox.companion.ui.KindleShellPalette;
import cn.legadobox.companion.ui.KindleShellPalette.ShellColor;
import cn.legadobox.companion.ui.KindleShowcaseViews.KindleSilhouetteView;
import cn.legadobox.companion.ui.KindleShowcaseViews.LayoutModeIconView;
import cn.legadobox.companion.ui.KindleShowcaseViews.MenuIconView;
import cn.legadobox.companion.ui.KindleShowcaseViews.MiniBatteryView;
import cn.legadobox.companion.ui.KindleShowcaseViews.MoreDotsIconView;
import cn.legadobox.companion.ui.KindleShowcaseViews.QrIconView;
import cn.legadobox.companion.ui.KindleShowcaseViews.RadarDotView;
import cn.legadobox.companion.ui.KindleShowcaseViews.RadarShowcaseView;
import cn.legadobox.companion.ui.KindleShowcaseViews.RemoteIconView;
import cn.legadobox.companion.ui.PullToRefreshLayout;
import cn.legadobox.companion.ui.KindleShowcaseViews.UpdateIconView;
import cn.legadobox.companion.ui.ReleaseNotesView;
import cn.legadobox.companion.util.ShareImageProvider;
import cn.legadobox.companion.util.WebDownloadHelper;
import java.io.File;
import java.io.FileInputStream;
import java.io.FileOutputStream;
import java.io.InputStream;
import java.io.OutputStream;
import java.util.ArrayList;
import java.util.Collections;
import java.util.HashMap;
import java.util.HashSet;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.function.Consumer;
import org.json.JSONObject;

final class MainShareController {
    final MainActivity host;

    MainShareController(MainActivity host) {
        this.host = host;
    }

    void saveDataUrlInBackground(final String dataUrl, final String rawFileName, final String rawMimeType) {
        host.bgExecutor.submit(new Runnable() {
            @Override
            public void run() {
                try {
                    WebDownloadHelper.DecodedDataUrl decoded = WebDownloadHelper.decodeDataUrl(dataUrl);
                    String chosenMime = (rawMimeType != null && !rawMimeType.trim().isEmpty())
                            ? rawMimeType
                            : decoded.mimeType;
                    final String finalName = WebDownloadHelper.extractFileName(
                            "", "filename=\"" + rawFileName + "\"", chosenMime);
                    final String finalMime = WebDownloadHelper.normalizeMimeType(finalName, chosenMime);
                    final boolean isImage = saveBytesToDeviceStorage(decoded.bytes, finalName, finalMime);
                    host.runOnUiThread(new Runnable() {
                        @Override
                        public void run() {
                            if (isImage) {
                                host.toastOk("保存成功");
                            } else {
                                host.toastOk("已保存到下载：" + finalName);
                            }
                        }
                    });
                } catch (final Exception e) {
                    host.runOnUiThread(new Runnable() {
                        @Override
                        public void run() {
                            String msg = e.getMessage() != null ? e.getMessage() : "写入失败";
                            host.toastErr("保存失败：" + msg);
                        }
                    });
                }
            }
        });
    }

    void shareImageDataUrlInBackground(final String dataUrl, final String rawFileName, final String rawMimeType) {
        host.bgExecutor.submit(new Runnable() {
            @Override
            public void run() {
                try {
                    WebDownloadHelper.DecodedDataUrl decoded = WebDownloadHelper.decodeDataUrl(dataUrl);
                    String chosenMime = (rawMimeType != null && !rawMimeType.trim().isEmpty())
                            ? rawMimeType
                            : decoded.mimeType;
                    final String finalName = WebDownloadHelper.extractFileName(
                            "", "filename=\"" + rawFileName + "\"", chosenMime);
                    final String finalMime = WebDownloadHelper.normalizeMimeType(finalName, chosenMime);
                    if (!WebDownloadHelper.isImageDownload(finalName, finalMime)) {
                        throw new IllegalArgumentException("仅支持分享图片文件");
                    }
                    File dir = ShareImageProvider.getShareDir(host.getApplicationContext());
                    String uniqueName = System.currentTimeMillis() + "-" + finalName;
                    File outFile = new File(dir, uniqueName);
                    int seq = 1;
                    while (outFile.exists()) {
                        outFile = new File(dir, System.currentTimeMillis() + "-" + seq + "-" + finalName);
                        seq++;
                    }
                    try (FileOutputStream fos = new FileOutputStream(outFile)) {
                        fos.write(decoded.bytes);
                        fos.flush();
                    }
                    ShareImageProvider.pruneOldFiles(dir, 6);
                    final Uri uri = ShareImageProvider.buildUri(host.getApplicationContext(), outFile);
                    host.runOnUiThread(new Runnable() {
                        @Override
                        public void run() {
                            if (host.isFinishing() || host.isDestroyed()) return;
                            try {
                                Intent share = new Intent(Intent.ACTION_SEND);
                                share.setType(finalMime);
                                share.putExtra(Intent.EXTRA_STREAM, uri);
                                share.setClipData(ClipData.newRawUri(finalName, uri));
                                share.addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION);
                                Intent chooser = Intent.createChooser(share, "分享书摘卡片");
                                chooser.addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION);
                                host.startActivity(chooser);
                            } catch (Exception e) {
                                String msg = e.getMessage() != null ? e.getMessage() : "无法打开分享面板";
                                host.toastErr("分享失败：" + msg);
                            }
                        }
                    });
                } catch (final Exception e) {
                    host.runOnUiThread(new Runnable() {
                        @Override
                        public void run() {
                            String msg = e.getMessage() != null ? e.getMessage() : "生成图片失败";
                            host.toastErr("分享失败：" + msg);
                        }
                    });
                }
            }
        });
    }

    boolean saveBytesToDeviceStorage(byte[] bytes, String fileName, String mimeType) throws Exception {
        boolean isImage = WebDownloadHelper.isImageDownload(fileName, mimeType);
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            ContentValues values = new ContentValues();
            values.put(MediaStore.MediaColumns.DISPLAY_NAME, fileName);
            values.put(MediaStore.MediaColumns.MIME_TYPE, mimeType);
            values.put(MediaStore.MediaColumns.RELATIVE_PATH,
                    (isImage ? Environment.DIRECTORY_PICTURES : Environment.DIRECTORY_DOWNLOADS) + "/LegadoBox");
            values.put(MediaStore.MediaColumns.IS_PENDING, 1);
            Uri collection = isImage
                    ? MediaStore.Images.Media.EXTERNAL_CONTENT_URI
                    : MediaStore.Downloads.EXTERNAL_CONTENT_URI;
            Uri itemUri = host.getContentResolver().insert(collection, values);
            if (itemUri == null) {
                throw new IllegalStateException("无法创建系统媒体文件");
            }
            try {
                try (OutputStream out = host.getContentResolver().openOutputStream(itemUri)) {
                    if (out == null) {
                        throw new IllegalStateException("无法打开输出流");
                    }
                    out.write(bytes);
                    out.flush();
                }
                ContentValues done = new ContentValues();
                done.put(MediaStore.MediaColumns.IS_PENDING, 0);
                host.getContentResolver().update(itemUri, done, null, null);
            } catch (Exception e) {
                host.getContentResolver().delete(itemUri, null, null);
                throw e;
            }
            return isImage;
        }

        String dirType = isImage ? Environment.DIRECTORY_PICTURES : Environment.DIRECTORY_DOWNLOADS;
        File baseDir = Environment.getExternalStoragePublicDirectory(dirType);
        File targetDir = new File(baseDir, "LegadoBox");
        if (!targetDir.exists() && !targetDir.mkdirs()) {
            File appDir = host.getExternalFilesDir(dirType);
            if (appDir == null) {
                throw new IllegalStateException("存储目录不可用");
            }
            targetDir = new File(appDir, "LegadoBox");
            if (!targetDir.exists() && !targetDir.mkdirs()) {
                throw new IllegalStateException("无法创建保存目录");
            }
        }
        File outFile = new File(targetDir, fileName);
        if (outFile.exists()) {
            int dot = fileName.lastIndexOf('.');
            String stem = dot > 0 ? fileName.substring(0, dot) : fileName;
            String ext = dot > 0 ? fileName.substring(dot) : "";
            outFile = new File(targetDir, stem + "-" + System.currentTimeMillis() + ext);
        }
        try (FileOutputStream fos = new FileOutputStream(outFile)) {
            fos.write(bytes);
            fos.flush();
        }
        if (isImage) {
            MediaScannerConnection.scanFile(
                    host.getApplicationContext(),
                    new String[]{outFile.getAbsolutePath()},
                    new String[]{mimeType},
                    null
            );
        }
        return isImage;
    }

    void handleIncomingShareIntent(Intent intent) {
        if (intent == null) return;
        String action = intent.getAction();
        if (!Intent.ACTION_SEND.equals(action) && !Intent.ACTION_SEND_MULTIPLE.equals(action)) return;

        final List<Uri> uris = new ArrayList<>();
        if (Intent.ACTION_SEND.equals(action)) {
            @SuppressWarnings("deprecation")
            Uri u = intent.getParcelableExtra(Intent.EXTRA_STREAM);
            if (u != null) uris.add(u);
        } else {
            @SuppressWarnings("deprecation")
            ArrayList<Uri> list = intent.getParcelableArrayListExtra(Intent.EXTRA_STREAM);
            if (list != null) uris.addAll(list);
        }
        if (uris.isEmpty()) return;

        host.bgExecutor.submit(new Runnable() {
            @Override
            public void run() {
                final List<SharedFileItem> items = new ArrayList<>();
                for (Uri u : uris) {
                    SharedFileItem item = resolveSharedFile(u, intent.getType());
                    if (item != null) items.add(item);
                }
                if (items.isEmpty()) return;
                synchronized (host.onlineMap) {
                    if (host.onlineMap.isEmpty()) {
                        Map<String, DiscoveredDevice> discovered = LanDiscoveryEngine.discoverAll(host, host.store.list(), null);
                        host.onlineMap.putAll(discovered);
                    }
                }
                host.runOnUiThread(new Runnable() {
                    @Override
                    public void run() {
                        showSharePushDialog(items);
                    }
                });
            }
        });
    }

    void showSharePushDialog(final List<SharedFileItem> items) {
        final List<DiscoveredDevice> onlineList = new ArrayList<>();
        synchronized (host.onlineMap) {
            onlineList.addAll(host.onlineMap.values());
        }
        if (onlineList.isEmpty()) {
            new AlertDialog.Builder(host)
                    .setTitle("未发现可用 Kindle")
                    .setMessage("请确认 Kindle 已开启 LegadoBox 且与手机在同一 Wi-Fi 或热点下。")
                    .setPositiveButton("重新扫描", new DialogInterface.OnClickListener() {
                        @Override
                        public void onClick(DialogInterface dialog, int which) {
                            host.startDiscovery(false);
                        }
                    })
                    .setNegativeButton("取消", null)
                    .show();
            return;
        }

        LinearLayout body = new LinearLayout(host);
        body.setOrientation(LinearLayout.VERTICAL);
        body.setPadding(host.dp(20), host.dp(12), host.dp(20), host.dp(4));

        TextView fileSummary = new TextView(host);
        String summaryText = items.size() == 1
                ? (items.get(0).fileName + " (" + DeviceModels.formatBytes(items.get(0).sizeBytes) + ")")
                : ("共 " + items.size() + " 个文件（首个：" + items.get(0).fileName + "）");
        fileSummary.setText(summaryText);
        fileSummary.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13);
        body.addView(fileSummary);

        TextView devLabel = new TextView(host);
        devLabel.setText("发送到 Kindle");
        devLabel.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12);
        devLabel.setPadding(0, host.dp(12), 0, host.dp(4));
        body.addView(devLabel);

        final Spinner devSpinner = new Spinner(host);
        List<String> devNames = new ArrayList<>();
        int defaultIdx = 0;
        for (int i = 0; i < onlineList.size(); i++) {
            DiscoveredDevice d = onlineList.get(i);
            devNames.add(d.displayName() + " (" + d.ip + ")");
            if (host.activeDevice != null && host.activeDevice.deviceId.equals(d.deviceId)) {
                defaultIdx = i;
            }
        }
        devSpinner.setAdapter(new ArrayAdapter<>(host, android.R.layout.simple_spinner_dropdown_item, devNames));
        devSpinner.setSelection(defaultIdx);
        body.addView(devSpinner);

        TextView actLabel = new TextView(host);
        actLabel.setText("处理方式");
        actLabel.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12);
        actLabel.setPadding(0, host.dp(10), 0, host.dp(4));
        body.addView(actLabel);

        final ShareAction[] actions = ShareAction.values();
        String[] actNames = new String[actions.length];
        int actIdx = 0;
        ShareAction detected = items.get(0).detectedAction;
        for (int i = 0; i < actions.length; i++) {
            actNames[i] = actions[i].label;
            if (actions[i] == detected) actIdx = i;
        }
        final Spinner actSpinner = new Spinner(host);
        actSpinner.setAdapter(new ArrayAdapter<>(host, android.R.layout.simple_spinner_dropdown_item, actNames));
        actSpinner.setSelection(actIdx);
        body.addView(actSpinner);

        new AlertDialog.Builder(host)
                .setTitle("发送到 LegadoBox 手机版")
                .setView(body)
                .setPositiveButton("立即发送", new DialogInterface.OnClickListener() {
                    @Override
                    public void onClick(DialogInterface dialog, int which) {
                        DiscoveredDevice target = onlineList.get(devSpinner.getSelectedItemPosition());
                        ShareAction action = actions[actSpinner.getSelectedItemPosition()];
                        executeShareUpload(target, action, items);
                    }
                })
                .setNegativeButton("取消", null)
                .show();
    }

    void executeShareUpload(final DiscoveredDevice dev, final ShareAction action, final List<SharedFileItem> items) {
        executeShareUpload(dev, action, items, true);
    }

    void executeShareUpload(final DiscoveredDevice dev, final ShareAction action, final List<SharedFileItem> items, final boolean openAfter) {
        final BoundDevice bound = host.store.findById(dev.deviceId);
        final String token = bound != null ? bound.clientToken : "";

        final AlertDialog progDlg = new AlertDialog.Builder(host)
                .setTitle("正在发送到 " + dev.displayName())
                .setMessage("准备上传…")
                .setCancelable(false)
                .create();
        progDlg.show();

        host.bgExecutor.submit(new Runnable() {
            @Override
            public void run() {
                int okCount = 0;
                UploadResult lastRes = null;
                for (int i = 0; i < items.size(); i++) {
                    final SharedFileItem item = items.get(i);
                    final int idx = i + 1;
                    host.runOnUiThread(new Runnable() {
                        @Override
                        public void run() {
                            progDlg.setMessage("正在上传 (" + idx + "/" + items.size() + ")：" + item.fileName);
                        }
                    });
                    try (InputStream is = host.getContentResolver().openInputStream(item.uri)) {
                        if (is == null) {
                            lastRes = new UploadResult(false, "", "无法读取文件：" + item.fileName, false);
                            break;
                        }
                        lastRes = KindleBoxApi.uploadFile(dev.ip, dev.port, token, action, item.fileName, is, item.sizeBytes, null);
                        if (!lastRes.ok) {
                            break;
                        }
                        okCount++;
                    } catch (Exception e) {
                        lastRes = new UploadResult(false, "", e.getMessage(), false);
                        break;
                    }
                    if (action != ShareAction.BOOKS) {
                        break;
                    }
                }

                final int finalOk = okCount;
                final UploadResult finalRes = lastRes;
                host.runOnUiThread(new Runnable() {
                    @Override
                    public void run() {
                        progDlg.dismiss();
                        if (finalRes != null && finalRes.needsAuth) {
                            host.toast("需要先绑定此 Kindle");
                            host.showPinVerifyDialog(dev, new Runnable() {
                                @Override
                                public void run() {
                                    executeShareUpload(dev, action, items, openAfter);
                                }
                            });
                            return;
                        }
                        if (finalRes != null && finalRes.ok) {
                            String msg = items.size() > 1 && action == ShareAction.BOOKS
                                    ? ("已发送 " + finalOk + " 本书到「" + dev.displayName() + "」")
                                    : finalRes.message;
                            host.toastOk(msg);
                            if (openAfter) {
                                host.openDeviceInWebView(dev, token);
                            }
                        } else {
                            host.toastErr(finalRes != null && !finalRes.error.isEmpty() ? finalRes.error : "发送失败");
                        }
                    }
                });
            }
        });
    }

    SharedFileItem resolveSharedFile(Uri uri, String fallbackMime) {
        String name = "";
        long size = -1L;
        try (Cursor c = host.getContentResolver().query(uri, new String[]{OpenableColumns.DISPLAY_NAME, OpenableColumns.SIZE}, null, null, null)) {
            if (c != null && c.moveToFirst()) {
                int ni = c.getColumnIndex(OpenableColumns.DISPLAY_NAME);
                int si = c.getColumnIndex(OpenableColumns.SIZE);
                if (ni >= 0) name = c.getString(ni);
                if (si >= 0 && !c.isNull(si)) size = c.getLong(si);
            }
        } catch (Exception ignored) {
        }
        if (name == null || name.trim().isEmpty()) {
            String last = uri.getLastPathSegment();
            if (last != null) {
                int slash = last.lastIndexOf('/');
                name = slash >= 0 ? last.substring(slash + 1) : last;
            }
        }
        if (name == null || name.trim().isEmpty()) name = "file";
        String mime = host.getContentResolver().getType(uri);
        if (mime == null) mime = fallbackMime;
        return new SharedFileItem(uri, name.trim(), size, DeviceModels.classifyFile(name, mime));
    }
}
