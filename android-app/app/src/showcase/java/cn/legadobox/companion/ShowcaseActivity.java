package cn.legadobox.companion;

import android.app.Activity;
import android.app.Dialog;
import android.content.SharedPreferences;
import android.content.res.Configuration;
import android.graphics.Color;
import android.graphics.RenderEffect;
import android.graphics.RectF;
import android.graphics.Shader;
import android.graphics.Typeface;
import android.graphics.drawable.ColorDrawable;
import android.graphics.drawable.GradientDrawable;
import android.graphics.drawable.RippleDrawable;
import android.content.res.ColorStateList;
import android.os.Build;
import android.os.Bundle;
import android.text.TextUtils;
import android.util.TypedValue;
import android.view.Gravity;
import android.view.View;
import android.view.ViewGroup;
import android.view.Window;
import android.view.WindowInsets;
import android.widget.FrameLayout;
import android.widget.HorizontalScrollView;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;
import cn.legadobox.companion.ui.Kindle3DInspectView;
import cn.legadobox.companion.ui.KindlePortalTransition;
import cn.legadobox.companion.ui.KindleShellPalette;
import cn.legadobox.companion.ui.KindleShellPalette.ShellColor;
import cn.legadobox.companion.ui.KindleShowcaseViews.KindleSilhouetteView;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.HashMap;
import java.util.List;
import java.util.Map;

public class ShowcaseActivity extends Activity {

    private static final String PREF_NAME = "kindle_showcase_prefs";
    private static final String KEY_DARK_MODE = "showcase_dark_mode";
    private static final String KEY_COLOR_PREFIX = "color_";

    private static final class KindleModelSpec {
        final String id;
        final String series;
        final String shortName;
        final String fullName;
        final String family;
        final String modelCode;
        final String defaultColorId;

        KindleModelSpec(
                String id,
                String series,
                String shortName,
                String fullName,
                String family,
                String modelCode,
                String defaultColorId
        ) {
            this.id = id;
            this.series = series;
            this.shortName = shortName;
            this.fullName = fullName;
            this.family = family;
            this.modelCode = modelCode;
            this.defaultColorId = defaultColorId;
        }
    }

    private static final List<String> SERIES_TABS = Arrays.asList(
            "全部", "青春版", "Paperwhite", "Colorsoft", "Voyage", "Oasis", "Scribe"
    );

    private static final List<KindleModelSpec> ALL_MODELS = Arrays.asList(
            // 青春版（Basic）7 款
            new KindleModelSpec("kt7", "青春版", "青春版 2026", "Kindle 青春版 (2026)", "basic2026", "KT7", "alpine_sky"),
            new KindleModelSpec("kt6", "青春版", "青春版 2024", "Kindle 青春版 (2024)", "basic", "KT6", "matcha"),
            new KindleModelSpec("kt5", "青春版", "青春版 11代", "Kindle 青春版 (11代)", "basic", "KT5", "denim"),
            new KindleModelSpec("kt4", "青春版", "青春版 10代", "Kindle 青春版 (10代)", "basic", "KT4", "black"),
            new KindleModelSpec("kt3", "青春版", "青春版 8代", "Kindle 青春版 (8代)", "basic", "KT3", "black"),
            new KindleModelSpec("kt2", "青春版", "青春版 7代", "Kindle 青春版 (7代)", "basic", "KT2", "black"),
            new KindleModelSpec("kt", "青春版", "Kindle Touch", "Kindle Touch", "basic", "KT", "black"),

            // Paperwhite 8 款
            new KindleModelSpec("pw7", "Paperwhite", "Paperwhite 7", "Kindle Paperwhite 7", "paperwhite", "PW7", "pw_seaglass"),
            new KindleModelSpec("pw6", "Paperwhite", "Paperwhite 6", "Kindle Paperwhite 6 (12代)", "paperwhite", "PW6", "m_jade"),
            new KindleModelSpec("pw5se", "Paperwhite", "PW5 签名版", "Kindle Paperwhite 5 签名版", "paperwhite", "PW5SE", "black"),
            new KindleModelSpec("pw5", "Paperwhite", "Paperwhite 5", "Kindle Paperwhite 5 (11代)", "paperwhite", "PW5", "agave"),
            new KindleModelSpec("pw4", "Paperwhite", "Paperwhite 4", "Kindle Paperwhite 4 (10代)", "paperwhite", "PW4", "black"),
            new KindleModelSpec("pw3", "Paperwhite", "Paperwhite 3", "Kindle Paperwhite 3 (7代)", "paperwhite", "PW3", "black"),
            new KindleModelSpec("pw2", "Paperwhite", "Paperwhite 2", "Kindle Paperwhite 2", "paperwhite", "PW2", "black"),
            new KindleModelSpec("pw1", "Paperwhite", "Paperwhite 1", "Kindle Paperwhite 1", "paperwhite", "PW1", "black"),

            // Colorsoft 1 款
            new KindleModelSpec("kcs", "Colorsoft", "Colorsoft", "Kindle Colorsoft", "colorsoft", "KCS", "m_black"),

            // Voyage 1 款
            new KindleModelSpec("kv", "Voyage", "Voyage", "Kindle Voyage", "voyage", "KV", "v_black"),

            // Oasis 3 款
            new KindleModelSpec("koa3", "Oasis", "Oasis 3", "Kindle Oasis 3", "oasis", "KOA3", "o_champagne"),
            new KindleModelSpec("koa2", "Oasis", "Oasis 2", "Kindle Oasis 2", "oasis", "KOA2", "o_graphite"),
            new KindleModelSpec("koa1", "Oasis", "Oasis 1", "Kindle Oasis 1", "oasis", "KOA1", "o_graphite"),

            // Scribe 4 款
            new KindleModelSpec("kscs", "Scribe", "Scribe 彩屏", "Kindle Scribe Colorsoft", "scribe", "KSCS", "s_jade_white"),
            new KindleModelSpec("ks3", "Scribe", "Scribe 2025", "Kindle Scribe (2025)", "scribe", "KS3", "s_tungsten"),
            new KindleModelSpec("ks2", "Scribe", "Scribe 2024", "Kindle Scribe (2024)", "scribe", "KS2", "s_jade_white"),
            new KindleModelSpec("ks", "Scribe", "Scribe", "Kindle Scribe", "scribe", "KS", "s_tungsten")
    );

    private SharedPreferences prefs;
    private boolean isDarkTheme;
    private String activeSeries = "全部";
    private int insetTopPx = 0;
    private int insetBottomPx = 0;

    private FrameLayout rootContainer;
    private LinearLayout contentRoot;
    private LinearLayout filterRow;
    private LinearLayout gridHost;
    private TextView themeToggleBtn;
    private TextView titleTv;
    private TextView subtitleTv;

    private final Map<String, KindleSilhouetteView> activeSilhouettes = new HashMap<>();
    private View spotlightScrim;
    private FrameLayout spotlightOverlay;
    private Kindle3DInspectView spotlight3DView;
    private View spotlightSourceView;
    private String spotlightModelId = "";
    private boolean spotlightOpen = false;

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        prefs = getSharedPreferences(PREF_NAME, MODE_PRIVATE);
        int uiMask = getResources().getConfiguration().uiMode & Configuration.UI_MODE_NIGHT_MASK;
        boolean sysDark = uiMask == Configuration.UI_MODE_NIGHT_YES;
        isDarkTheme = prefs.contains(KEY_DARK_MODE) ? prefs.getBoolean(KEY_DARK_MODE, sysDark) : sysDark;

        buildLayout();
        setContentView(rootContainer);
        applySystemBars();
        renderAll();
    }

    @Override
    public void onBackPressed() {
        if (spotlightOpen) {
            dismissSpotlight();
            return;
        }
        super.onBackPressed();
    }

    @Override
    protected void onDestroy() {
        dismissSpotlightImmediate();
        super.onDestroy();
    }

    private void buildLayout() {
        rootContainer = new FrameLayout(this);

        contentRoot = new LinearLayout(this);
        contentRoot.setOrientation(LinearLayout.VERTICAL);

        // Header
        LinearLayout header = new LinearLayout(this);
        header.setOrientation(LinearLayout.HORIZONTAL);
        header.setGravity(Gravity.CENTER_VERTICAL);
        header.setPadding(dp(18), dp(14), dp(18), dp(10));

        LinearLayout titleBox = new LinearLayout(this);
        titleBox.setOrientation(LinearLayout.VERTICAL);
        titleTv = new TextView(this);
        titleTv.setText("Kindle 3D 展馆");
        titleTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 22);
        titleTv.setTypeface(Typeface.DEFAULT_BOLD);
        titleTv.setIncludeFontPadding(false);
        titleBox.addView(titleTv);

        subtitleTv = new TextView(this);
        subtitleTv.setText("全系 " + ALL_MODELS.size() + " 款机型 · 点机身看 3D，点文字换配色");
        subtitleTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12);
        subtitleTv.setIncludeFontPadding(false);
        LinearLayout.LayoutParams subLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        subLp.topMargin = dp(4);
        titleBox.addView(subtitleTv, subLp);

        header.addView(titleBox, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        themeToggleBtn = new TextView(this);
        themeToggleBtn.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12);
        themeToggleBtn.setTypeface(Typeface.DEFAULT_BOLD);
        themeToggleBtn.setIncludeFontPadding(false);
        themeToggleBtn.setPadding(dp(12), dp(7), dp(12), dp(7));
        themeToggleBtn.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                isDarkTheme = !isDarkTheme;
                prefs.edit().putBoolean(KEY_DARK_MODE, isDarkTheme).apply();
                applySystemBars();
                renderAll();
            }
        });
        header.addView(themeToggleBtn, new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT));

        contentRoot.addView(header, new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));

        // Series tabs
        HorizontalScrollView tabScroll = new HorizontalScrollView(this);
        tabScroll.setHorizontalScrollBarEnabled(false);
        tabScroll.setClipToPadding(false);
        tabScroll.setPadding(dp(16), dp(2), dp(16), dp(10));

        filterRow = new LinearLayout(this);
        filterRow.setOrientation(LinearLayout.HORIZONTAL);
        filterRow.setGravity(Gravity.CENTER_VERTICAL);
        tabScroll.addView(filterRow, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT));
        contentRoot.addView(tabScroll, new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));

        // Grid ScrollView
        ScrollView scroll = new ScrollView(this);
        scroll.setVerticalScrollBarEnabled(false);
        scroll.setClipToPadding(false);
        gridHost = new LinearLayout(this);
        gridHost.setOrientation(LinearLayout.VERTICAL);
        gridHost.setPadding(dp(12), dp(4), dp(12), dp(24));
        scroll.addView(gridHost, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));

        contentRoot.addView(scroll, new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f));

        rootContainer.addView(contentRoot, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));

        rootContainer.setOnApplyWindowInsetsListener(new View.OnApplyWindowInsetsListener() {
            @Override
            public WindowInsets onApplyWindowInsets(View v, WindowInsets insets) {
                insetTopPx = insets.getSystemWindowInsetTop();
                insetBottomPx = insets.getSystemWindowInsetBottom();
                contentRoot.setPadding(0, insetTopPx, 0, insetBottomPx);
                return insets;
            }
        });
    }

    private void applySystemBars() {
        Window w = getWindow();
        if (w == null) return;
        w.setStatusBarColor(Color.TRANSPARENT);
        w.setNavigationBarColor(Color.TRANSPARENT);
        View decor = w.getDecorView();
        if (decor != null) {
            int flags = View.SYSTEM_UI_FLAG_LAYOUT_STABLE | View.SYSTEM_UI_FLAG_LAYOUT_FULLSCREEN;
            if (!isDarkTheme && Build.VERSION.SDK_INT >= Build.VERSION_CODES.M) {
                flags |= View.SYSTEM_UI_FLAG_LIGHT_STATUS_BAR;
            }
            if (!isDarkTheme && Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                flags |= View.SYSTEM_UI_FLAG_LIGHT_NAVIGATION_BAR;
            }
            decor.setSystemUiVisibility(flags);
        }
    }

    private void renderAll() {
        int cBg = isDarkTheme ? 0xFF0B0F17 : 0xFFF5F6F8;
        int cSurface = isDarkTheme ? 0xFF141B27 : 0xFFFFFFFF;
        int cInk = isDarkTheme ? 0xFFF1F5F9 : 0xFF0F172A;
        int cMuted = isDarkTheme ? 0xFF94A3B8 : 0xFF64748B;
        int cStroke = isDarkTheme ? 0x22FFFFFF : 0x140F172A;
        int rippleColor = isDarkTheme ? 0x28FFFFFF : 0x160F172A;

        rootContainer.setBackgroundColor(cBg);
        titleTv.setTextColor(cInk);
        subtitleTv.setTextColor(cMuted);
        themeToggleBtn.setText(isDarkTheme ? "浅色" : "深色");
        themeToggleBtn.setTextColor(cInk);
        themeToggleBtn.setBackground(makeRippleRoundedBg(cSurface, cStroke, rippleColor, dp(999)));

        renderSeriesTabs(cSurface, cInk, cMuted, cStroke, rippleColor);
        renderBookshelfGrid(cSurface, cInk, cMuted, cStroke, rippleColor);
    }

    private void renderSeriesTabs(int cSurface, int cInk, int cMuted, int cStroke, int rippleColor) {
        filterRow.removeAllViews();
        for (int i = 0; i < SERIES_TABS.size(); i++) {
            final String series = SERIES_TABS.get(i);
            boolean selected = series.equals(activeSeries);
            int count = countForSeries(series);

            TextView chip = new TextView(this);
            chip.setText("全部".equals(series) ? ("全部 " + count) : (series + " " + count));
            chip.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12);
            chip.setTypeface(selected ? Typeface.DEFAULT_BOLD : Typeface.DEFAULT);
            chip.setIncludeFontPadding(false);
            chip.setPadding(dp(13), dp(7), dp(13), dp(7));
            int fill = selected ? (isDarkTheme ? 0xFF2563EB : 0xFF0F172A) : cSurface;
            int stroke = selected ? Color.TRANSPARENT : cStroke;
            chip.setTextColor(selected ? 0xFFFFFFFF : cMuted);
            chip.setBackground(makeRippleRoundedBg(fill, stroke, rippleColor, dp(999)));
            chip.setOnClickListener(new View.OnClickListener() {
                @Override
                public void onClick(View v) {
                    if (!series.equals(activeSeries)) {
                        activeSeries = series;
                        renderAll();
                    }
                }
            });

            LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT);
            if (i > 0) lp.leftMargin = dp(8);
            filterRow.addView(chip, lp);
        }
    }

    private void renderBookshelfGrid(int cSurface, int cInk, int cMuted, int cStroke, int rippleColor) {
        gridHost.removeAllViews();
        activeSilhouettes.clear();

        List<KindleModelSpec> list = filteredModels();
        LinearLayout gridCard = new LinearLayout(this);
        gridCard.setOrientation(LinearLayout.VERTICAL);
        gridCard.setPadding(dp(8), dp(14), dp(8), dp(14));
        gridCard.setBackground(makeRoundedBg(cSurface, cStroke, dp(22)));

        int cols = 3;
        for (int start = 0; start < list.size(); start += cols) {
            boolean isLastRow = (start + cols) >= list.size();
            LinearLayout row = new LinearLayout(this);
            row.setOrientation(LinearLayout.HORIZONTAL);
            row.setGravity(Gravity.TOP);
            LinearLayout.LayoutParams rowLp = new LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
            if (!isLastRow) {
                rowLp.bottomMargin = dp(16);
            }
            row.setLayoutParams(rowLp);

            for (int c = 0; c < cols; c++) {
                int idx = start + c;
                if (idx >= list.size()) {
                    row.addView(new View(this), new LinearLayout.LayoutParams(0, dp(1), 1f));
                    continue;
                }

                final KindleModelSpec spec = list.get(idx);
                final String profileId = KindleShellPalette.resolveProfileId(spec.family, spec.modelCode, spec.fullName);
                final List<ShellColor> palette = KindleShellPalette.colorsForProfile(profileId);
                final String colorId = getSelectedColorId(spec);
                final ShellColor shellColor = KindleShellPalette.resolveColor(profileId, colorId);

                LinearLayout cell = new LinearLayout(this);
                cell.setOrientation(LinearLayout.VERTICAL);
                cell.setGravity(Gravity.CENTER_HORIZONTAL);
                cell.setPadding(dp(4), dp(6), dp(4), dp(6));

                final KindleSilhouetteView sil = new KindleSilhouetteView(this);
                sil.configure(spec.family, spec.modelCode, spec.fullName, colorId,
                        isDarkTheme, true, false, null);
                activeSilhouettes.put(spec.id, sil);
                if (spotlightOpen && spec.id.equals(spotlightModelId)) {
                    sil.setVisibility(View.INVISIBLE);
                }
                cell.addView(sil, new LinearLayout.LayoutParams(dp(76), dp(104)));

                LinearLayout labelBox = new LinearLayout(this);
                labelBox.setOrientation(LinearLayout.VERTICAL);
                labelBox.setGravity(Gravity.CENTER_HORIZONTAL);
                labelBox.setPadding(dp(4), dp(6), dp(4), dp(4));
                labelBox.setBackground(makeRippleRoundedBg(Color.TRANSPARENT, Color.TRANSPARENT, rippleColor, dp(10)));

                TextView nameTv = new TextView(this);
                nameTv.setText(spec.shortName);
                nameTv.setTextColor(cInk);
                nameTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
                nameTv.setTypeface(Typeface.DEFAULT_BOLD);
                nameTv.setIncludeFontPadding(false);
                nameTv.setGravity(Gravity.CENTER);
                nameTv.setSingleLine(true);
                nameTv.setEllipsize(TextUtils.TruncateAt.END);
                labelBox.addView(nameTv, new LinearLayout.LayoutParams(
                        ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));

                LinearLayout capRow = new LinearLayout(this);
                capRow.setOrientation(LinearLayout.HORIZONTAL);
                capRow.setGravity(Gravity.CENTER);
                LinearLayout.LayoutParams crLp = new LinearLayout.LayoutParams(
                        ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
                crLp.topMargin = dp(3);

                View swatchDot = new View(this);
                GradientDrawable dotGd = new GradientDrawable();
                dotGd.setShape(GradientDrawable.OVAL);
                dotGd.setColor(shellColor.mid);
                dotGd.setStroke(dp(1), isDarkTheme ? 0x55FFFFFF : 0x330F172A);
                swatchDot.setBackground(dotGd);
                LinearLayout.LayoutParams dotLp = new LinearLayout.LayoutParams(dp(8), dp(8));
                dotLp.rightMargin = dp(4);
                capRow.addView(swatchDot, dotLp);

                TextView capTv = new TextView(this);
                capTv.setText(spec.modelCode + " · " + shellColor.name);
                capTv.setTextColor(cMuted);
                capTv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 10.5f);
                capTv.setIncludeFontPadding(false);
                capTv.setSingleLine(true);
                capTv.setEllipsize(TextUtils.TruncateAt.END);
                capRow.addView(capTv);

                labelBox.addView(capRow, crLp);

                LinearLayout.LayoutParams lbLp = new LinearLayout.LayoutParams(
                        ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
                lbLp.topMargin = dp(2);
                cell.addView(labelBox, lbLp);

                View.OnClickListener open3D = new View.OnClickListener() {
                    @Override
                    public void onClick(View v) {
                        open3DInspect(spec, sil);
                    }
                };
                View.OnClickListener pickColorOr3D = new View.OnClickListener() {
                    @Override
                    public void onClick(View v) {
                        if (palette.size() > 1) {
                            showColorPickerDialog(spec, profileId, palette);
                        } else {
                            open3DInspect(spec, sil);
                        }
                    }
                };
                sil.setOnClickListener(open3D);
                labelBox.setOnClickListener(pickColorOr3D);
                row.addView(cell, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
            }
            gridCard.addView(row);
        }

        gridHost.addView(gridCard, new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));
    }

    private void open3DInspect(final KindleModelSpec spec, final View sourceAnchor) {
        if (rootContainer == null) return;
        dismissSpotlightImmediate();

        spotlightModelId = spec.id;
        spotlightSourceView = sourceAnchor;

        RectF anchorRect = new RectF();
        if (sourceAnchor != null && sourceAnchor.isAttachedToWindow()) {
            KindleSilhouetteView.resolveBodyAnchorInRoot(sourceAnchor, rootContainer, anchorRect);
        }

        int scrimColor = isDarkTheme ? 0x7A000000 : 0x460F172A;
        spotlightScrim = new View(this);
        spotlightScrim.setBackgroundColor(scrimColor);
        spotlightScrim.setAlpha(0f);
        rootContainer.addView(spotlightScrim, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));

        spotlightOverlay = new FrameLayout(this);
        spotlight3DView = new Kindle3DInspectView(this);
        spotlight3DView.configure(
                spec.family,
                spec.modelCode,
                spec.fullName,
                getSelectedColorId(spec),
                isDarkTheme,
                true,
                false,
                null
        );
        spotlight3DView.setProgressListener(new Kindle3DInspectView.ProgressListener() {
            @Override
            public void onExpandProgress(float progress) {
                if (spotlightScrim != null) {
                    spotlightScrim.setAlpha(progress);
                }
                applyBackdropBlur(progress);
            }
        });
        spotlight3DView.setDismissListener(new Kindle3DInspectView.DismissListener() {
            @Override
            public void onBlankSpaceTap() {
                dismissSpotlight();
            }
        });

        spotlightOverlay.addView(spotlight3DView, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));
        rootContainer.addView(spotlightOverlay, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));

        spotlightOpen = true;
        spotlight3DView.animateEnter(anchorRect, new Runnable() {
            @Override
            public void run() {
                if (spotlightOpen && spotlightSourceView != null) {
                    spotlightSourceView.setVisibility(View.INVISIBLE);
                }
            }
        });
    }

    private void dismissSpotlight() {
        if (!spotlightOpen || spotlight3DView == null) {
            dismissSpotlightImmediate();
            return;
        }
        spotlightOpen = false;
        final View srcRef = spotlightSourceView;
        final View scrimRef = spotlightScrim;
        final FrameLayout overlayRef = spotlightOverlay;
        final Kindle3DInspectView view3dRef = spotlight3DView;
        final String closingId = spotlightModelId;
        spotlightSourceView = null;
        spotlightScrim = null;
        spotlightOverlay = null;
        spotlight3DView = null;
        spotlightModelId = "";

        if (srcRef != null && srcRef.isAttachedToWindow() && srcRef.getWidth() > 0 && rootContainer != null) {
            RectF freshAnchor = new RectF();
            if (KindleSilhouetteView.resolveBodyAnchorInRoot(srcRef, rootContainer, freshAnchor)) {
                view3dRef.updateSourceAnchor(freshAnchor);
            }
        }

        view3dRef.setProgressListener(new Kindle3DInspectView.ProgressListener() {
            @Override
            public void onExpandProgress(float progress) {
                if (scrimRef != null) {
                    scrimRef.setAlpha(progress);
                }
                applyBackdropBlur(progress);
            }
        });
        view3dRef.animateExit(new Runnable() {
            @Override
            public void run() {
                if (srcRef != null) srcRef.setVisibility(View.VISIBLE);
                KindleSilhouetteView live = activeSilhouettes.get(closingId);
                if (live != null) live.setVisibility(View.VISIBLE);
                applyBackdropBlur(0f);
                if (rootContainer != null) {
                    if (overlayRef != null) rootContainer.removeView(overlayRef);
                    if (scrimRef != null) rootContainer.removeView(scrimRef);
                }
            }
        });
    }

    private void dismissSpotlightImmediate() {
        spotlightOpen = false;
        if (spotlightSourceView != null) {
            spotlightSourceView.setVisibility(View.VISIBLE);
            spotlightSourceView = null;
        }
        KindleSilhouetteView live = activeSilhouettes.get(spotlightModelId);
        if (live != null) live.setVisibility(View.VISIBLE);
        spotlightModelId = "";
        if (spotlight3DView != null) {
            spotlight3DView.cancelAllAnimations();
            spotlight3DView = null;
        }
        if (spotlightScrim != null) {
            if (rootContainer != null) rootContainer.removeView(spotlightScrim);
            spotlightScrim = null;
        }
        if (spotlightOverlay != null) {
            if (rootContainer != null) rootContainer.removeView(spotlightOverlay);
            spotlightOverlay = null;
        }
        applyBackdropBlur(0f);
    }

    private void applyBackdropBlur(float progress) {
        if (contentRoot == null) return;
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            float blurPx = Math.max(0f, Math.min(1f, progress)) * dpF(22f);
            contentRoot.setRenderEffect(blurPx > 0.35f
                    ? RenderEffect.createBlurEffect(blurPx, blurPx, Shader.TileMode.CLAMP)
                    : null);
        }
    }

    private void showColorPickerDialog(
            final KindleModelSpec spec,
            final String profileId,
            final List<ShellColor> palette
    ) {
        final Dialog dialog = new Dialog(this);
        dialog.requestWindowFeature(Window.FEATURE_NO_TITLE);
        if (dialog.getWindow() != null) {
            dialog.getWindow().setBackgroundDrawable(new ColorDrawable(Color.TRANSPARENT));
        }

        int cSurface = isDarkTheme ? 0xFF182232 : 0xFFFFFFFF;
        int cInk = isDarkTheme ? 0xFFF1F5F9 : 0xFF0F172A;
        int cMuted = isDarkTheme ? 0xFF94A3B8 : 0xFF64748B;
        int cStroke = isDarkTheme ? 0x26FFFFFF : 0x140F172A;
        int rippleColor = isDarkTheme ? 0x28FFFFFF : 0x160F172A;

        LinearLayout card = new LinearLayout(this);
        card.setOrientation(LinearLayout.VERTICAL);
        card.setPadding(dp(18), dp(18), dp(18), dp(14));
        card.setBackground(makeRoundedBg(cSurface, cStroke, dp(22)));

        TextView title = new TextView(this);
        title.setText(spec.fullName);
        title.setTextColor(cInk);
        title.setTextSize(TypedValue.COMPLEX_UNIT_SP, 16);
        title.setTypeface(Typeface.DEFAULT_BOLD);
        card.addView(title);

        TextView sub = new TextView(this);
        sub.setText("选择外观配色");
        sub.setTextColor(cMuted);
        sub.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12);
        LinearLayout.LayoutParams subLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        subLp.topMargin = dp(2);
        subLp.bottomMargin = dp(12);
        card.addView(sub, subLp);

        String currentId = getSelectedColorId(spec);
        for (final ShellColor sc : palette) {
            boolean active = sc.id.equalsIgnoreCase(currentId);
            LinearLayout row = new LinearLayout(this);
            row.setOrientation(LinearLayout.HORIZONTAL);
            row.setGravity(Gravity.CENTER_VERTICAL);
            row.setPadding(dp(12), dp(11), dp(12), dp(11));
            row.setBackground(makeRippleRoundedBg(
                    active ? (isDarkTheme ? 0x243B82F6 : 0x120F172A) : Color.TRANSPARENT,
                    active ? (isDarkTheme ? 0x663B82F6 : 0x2A0F172A) : cStroke,
                    rippleColor,
                    dp(14)));

            View dot = new View(this);
            GradientDrawable gd = new GradientDrawable();
            gd.setShape(GradientDrawable.OVAL);
            gd.setColor(sc.mid);
            gd.setStroke(dp(1), isDarkTheme ? 0x66FFFFFF : 0x330F172A);
            dot.setBackground(gd);
            LinearLayout.LayoutParams dotLp = new LinearLayout.LayoutParams(dp(20), dp(20));
            dotLp.rightMargin = dp(12);
            row.addView(dot, dotLp);

            TextView name = new TextView(this);
            name.setText(sc.name);
            name.setTextColor(cInk);
            name.setTextSize(TypedValue.COMPLEX_UNIT_SP, 14);
            name.setTypeface(active ? Typeface.DEFAULT_BOLD : Typeface.DEFAULT);
            row.addView(name, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

            if (active) {
                TextView check = new TextView(this);
                check.setText("当前");
                check.setTextColor(isDarkTheme ? 0xFF60A5FA : 0xFF2563EB);
                check.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12);
                check.setTypeface(Typeface.DEFAULT_BOLD);
                row.addView(check);
            }

            row.setOnClickListener(new View.OnClickListener() {
                @Override
                public void onClick(View v) {
                    prefs.edit().putString(KEY_COLOR_PREFIX + spec.id, sc.id).apply();
                    dialog.dismiss();
                    renderAll();
                }
            });

            LinearLayout.LayoutParams rLp = new LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
            rLp.bottomMargin = dp(8);
            card.addView(row, rLp);
        }

        dialog.setContentView(card);
        if (dialog.getWindow() != null) {
            dialog.getWindow().setLayout(dp(300), ViewGroup.LayoutParams.WRAP_CONTENT);
        }
        dialog.show();
    }

    private String getSelectedColorId(KindleModelSpec spec) {
        String saved = prefs.getString(KEY_COLOR_PREFIX + spec.id, "");
        return saved != null && !saved.trim().isEmpty() ? saved.trim() : spec.defaultColorId;
    }

    private List<KindleModelSpec> filteredModels() {
        if ("全部".equals(activeSeries)) {
            return ALL_MODELS;
        }
        List<KindleModelSpec> out = new ArrayList<>();
        for (KindleModelSpec m : ALL_MODELS) {
            if (activeSeries.equals(m.series)) {
                out.add(m);
            }
        }
        return out;
    }

    private int countForSeries(String series) {
        if ("全部".equals(series)) return ALL_MODELS.size();
        int n = 0;
        for (KindleModelSpec m : ALL_MODELS) {
            if (series.equals(m.series)) n++;
        }
        return n;
    }

    private GradientDrawable makeRoundedBg(int fillColor, int strokeColor, int radiusPx) {
        GradientDrawable gd = new GradientDrawable();
        gd.setShape(GradientDrawable.RECTANGLE);
        gd.setCornerRadius(radiusPx);
        gd.setColor(fillColor);
        if (strokeColor != Color.TRANSPARENT) {
            gd.setStroke(dp(1), strokeColor);
        }
        return gd;
    }

    private RippleDrawable makeRippleRoundedBg(int fillColor, int strokeColor, int rippleColor, int radiusPx) {
        GradientDrawable content = makeRoundedBg(fillColor, strokeColor, radiusPx);
        GradientDrawable mask = new GradientDrawable();
        mask.setShape(GradientDrawable.RECTANGLE);
        mask.setCornerRadius(radiusPx);
        mask.setColor(0xFFFFFFFF);
        return new RippleDrawable(ColorStateList.valueOf(rippleColor), content, mask);
    }

    private int dp(float v) {
        return Math.round(dpF(v));
    }

    private float dpF(float v) {
        return v * getResources().getDisplayMetrics().density;
    }
}
