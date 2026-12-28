package cn.legadobox.companion.ui;

import static android.view.View.GONE;
import static android.view.View.VISIBLE;
import static android.view.ViewGroup.LayoutParams.MATCH_PARENT;
import static android.view.ViewGroup.LayoutParams.WRAP_CONTENT;

import android.app.Dialog;
import android.content.Context;
import android.content.res.ColorStateList;
import android.graphics.Canvas;
import android.graphics.Color;
import android.graphics.ColorFilter;
import android.graphics.Paint;
import android.graphics.Path;
import android.graphics.PixelFormat;
import android.graphics.Typeface;
import android.graphics.drawable.ColorDrawable;
import android.graphics.drawable.Drawable;
import android.graphics.drawable.GradientDrawable;
import android.graphics.drawable.RippleDrawable;
import android.os.Build;
import android.text.method.LinkMovementMethod;
import android.util.DisplayMetrics;
import android.view.Gravity;
import android.view.View;
import android.view.Window;
import android.view.WindowManager;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;
import cn.legadobox.companion.install.AppReleaseHistory.Entry;
import cn.legadobox.companion.model.DeviceModels;
import cn.legadobox.companion.ui.MarkdownRenderer.MdBlock;
import java.util.List;

/** The menu and the changelog share the pane below the fixed version bar. */
public final class ReleaseNotesView extends Dialog {
    private final List<Entry> entries;
    private final String installed, available;
    private final int ink, muted, surface, border, blue, green, violet;
    private final TextView picker, status, date;
    private final ScrollView body, menu;
    private final LinearLayout notes, rows;
    private final int[] positions;
    private int selected = -1;

    public ReleaseNotesView(Context context, String product, List<Entry> entries,
                            String installed, String available, boolean dark,
                            int card, int surface, int border, int ink, int muted) {
        super(context);
        this.entries = entries;
        this.installed = installed;
        this.available = available;
        this.ink = ink;
        this.muted = muted;
        this.surface = surface;
        this.border = border;
        blue = dark ? 0xFF83B8FF : 0xFF245ECC;
        green = dark ? 0xFF63D4AB : 0xFF087657;
        violet = dark ? 0xFFC0A7FF : 0xFF7353C6;
        positions = new int[entries.size()];

        requestWindowFeature(Window.FEATURE_NO_TITLE);
        setCanceledOnTouchOutside(true);
        LinearLayout root = column();
        GradientDrawable sheetBg = new GradientDrawable();
        sheetBg.setColor(dark ? 0xE2161A22 : 0xE8FFFFFF);
        sheetBg.setStroke(dp(1), dark ? 0x26FFFFFF : 0xDCFFFFFF);
        sheetBg.setCornerRadius(dp(26));
        root.setBackground(sheetBg);
        root.setClipToOutline(true);

        LinearLayout header = row();
        header.setPadding(dp(18), dp(14), dp(14), dp(4));
        TextView title = text(product + "更新日志", 16, ink, true);
        title.setCompoundDrawablesRelative(icon("日志", blue, 22), null, null, null);
        title.setCompoundDrawablePadding(dp(7));
        header.addView(title, new LinearLayout.LayoutParams(0, WRAP_CONTENT, 1));
        TextView close = text("×", 20, ink, false);
        close.setContentDescription("关闭");
        close.setGravity(Gravity.CENTER);
        close.setBackground(new RippleDrawable(
                ColorStateList.valueOf(dark ? 0x26FFFFFF : 0x140F172A),
                round(dark ? 0x1CFFFFFF : 0x0E0F172A, 99), null));
        close.setOnClickListener(v -> dismiss());
        header.addView(close, new LinearLayout.LayoutParams(dp(34), dp(34)));
        root.addView(header);

        LinearLayout bar = row();
        bar.setPadding(dp(16), dp(4), dp(16), dp(12));
        picker = text("", 14, ink, true);
        picker.setGravity(Gravity.CENTER_VERTICAL);
        picker.setCompoundDrawablePadding(dp(8));
        picker.setMinHeight(dp(38));
        picker.setPadding(dp(10), dp(6), dp(10), dp(6));
        bar.addView(picker, WRAP_CONTENT, WRAP_CONTENT);
        status = text("", 11, green, true);
        LinearLayout.LayoutParams badge = new LinearLayout.LayoutParams(WRAP_CONTENT, WRAP_CONTENT);
        badge.setMarginStart(dp(7));
        bar.addView(status, badge);
        date = text("", 12, muted, false);
        date.setGravity(Gravity.END);
        bar.addView(date, new LinearLayout.LayoutParams(0, WRAP_CONTENT, 1));
        root.addView(bar);
        divider(root);

        body = new ScrollView(context);
        notes = column();
        notes.setPadding(dp(16), dp(16), dp(16), dp(22));
        body.addView(notes);
        root.addView(body, new LinearLayout.LayoutParams(MATCH_PARENT, 0, 1));
        menu = new ScrollView(context);
        rows = column();
        menu.addView(rows);
        menu.setVisibility(GONE);
        root.addView(menu, new LinearLayout.LayoutParams(MATCH_PARENT, 0, 1));
        if (entries.size() > 1) {
            picker.setOnClickListener(v -> showMenu(menu.getVisibility() != VISIBLE));
        }

        int initial = 0;
        while (initial + 1 < entries.size() && entries.get(initial).body.isEmpty()) initial++;
        select(initial);
        setContentView(root);
        Window window = getWindow();
        if (window != null) {
            window.setBackgroundDrawable(new ColorDrawable(Color.TRANSPARENT));
            window.setGravity(Gravity.BOTTOM | Gravity.CENTER_HORIZONTAL);
            WindowManager.LayoutParams lp = window.getAttributes();
            lp.y = dp(16);
            lp.dimAmount = dark ? 0.42f : 0.18f;
            window.addFlags(WindowManager.LayoutParams.FLAG_DIM_BEHIND);
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
                window.addFlags(WindowManager.LayoutParams.FLAG_BLUR_BEHIND);
                lp.setBlurBehindRadius(dp(20));
            }
            window.setAttributes(lp);
            DisplayMetrics metrics = context.getResources().getDisplayMetrics();
            window.setLayout(Math.min(metrics.widthPixels - dp(24), dp(430)),
                    Math.min(Math.round(metrics.heightPixels * .72f), dp(560)));
        }
    }

    private void setBadge(TextView badge, Entry entry) {
        boolean current = entry.version.equals(installed);
        boolean update = entry.version.equals(available) && !available.isEmpty();
        badge.setVisibility(current || update ? VISIBLE : GONE);
        badge.setText(current ? "当前版本" : "可更新");
        int color = current ? green : blue;
        badge.setTextColor(color);
        badge.setPadding(dp(6), dp(3), dp(6), dp(3));
        badge.setBackground(round(soft(color), 7));
    }

    private void stylePicker(boolean expanded) {
        if (entries.size() == 1) return;
        picker.setBackground(new RippleDrawable(ColorStateList.valueOf(soft(blue)),
                round(expanded ? soft(blue) : surface, 10), null));
        picker.setTextColor(expanded ? blue : ink);
        picker.setCompoundDrawablesRelative(null, null, icon(expanded ? "上" : "下",
                expanded ? blue : muted, 16), null);
        picker.setContentDescription((expanded ? "收起版本列表，" : "切换版本，")
                + DeviceModels.formatVersionTag(entries.get(selected).version));
    }

    private void select(int index) {
        if (index == selected) return;
        selected = index;
        Entry entry = entries.get(index);
        String full = DeviceModels.formatVersionTag(entry.version);
        String shortName = full.replaceFirst("^(v[0-9.]+)-.*?\\b(r\\d+)\\b.*$", "$1 · $2");
        picker.setText(shortName);
        stylePicker(false);
        setBadge(status, entry);
        date.setText(entry.date);
        render(entry.body, full.equals(shortName) ? "" : full);
        // Restore only after measuring the new content, including short-to-long switches.
        notes.addOnLayoutChangeListener(new View.OnLayoutChangeListener() {
            @Override public void onLayoutChange(View view, int l, int t, int r, int b,
                                                int oldL, int oldT, int oldR, int oldB) {
                view.removeOnLayoutChangeListener(this);
                if (selected == index) body.scrollTo(0, positions[index]);
            }
        });
    }

    private void showMenu(boolean open) {
        if (open) {
            positions[selected] = body.getScrollY();
            buildRows();
        }
        stylePicker(open);
        body.setVisibility(open ? GONE : VISIBLE);
        menu.setVisibility(open ? VISIBLE : GONE);
        if (open) {
            menu.post(() -> {
                View active = rows.findViewWithTag(selected);
                if (active.getTop() < menu.getScrollY() || active.getBottom() > menu.getScrollY() + menu.getHeight())
                    menu.scrollTo(0, active.getTop() - (menu.getHeight() - active.getHeight()) / 2);
            });
        }
    }

    @Override public void onBackPressed() {
        if (menu.getVisibility() == VISIBLE) showMenu(false);
        else super.onBackPressed();
    }

    private void buildRows() {
        rows.removeAllViews();
        for (int i = 0; i < entries.size(); i++) {
            final int index = i;
            Entry entry = entries.get(i);
            boolean active = i == selected;
            LinearLayout option = row();
            option.setMinimumHeight(dp(50));
            option.setPadding(dp(16), dp(7), dp(16), dp(7));
            option.setTag(index);
            option.setSelected(active);
            option.setBackground(new RippleDrawable(ColorStateList.valueOf(soft(blue)),
                    new ColorDrawable(active ? soft(blue) : Color.TRANSPARENT), null));
            TextView version = text(DeviceModels.formatVersionTag(entry.version), 14, active ? blue : ink, true);
            option.addView(version, new LinearLayout.LayoutParams(0, WRAP_CONTENT, 1));
            TextView badge = text("", 11, green, true);
            setBadge(badge, entry);
            option.addView(badge);
            TextView time = text(entry.date, 12, muted, false);
            time.setPadding(dp(8), 0, 0, 0);
            time.setCompoundDrawablePadding(dp(6));
            time.setCompoundDrawablesRelative(null, null, icon("选中", active ? blue : Color.TRANSPARENT, 17), null);
            option.addView(time);
            option.setOnClickListener(v -> {
                showMenu(false);
                select(index);
            });
            rows.addView(option);
            if (i + 1 < entries.size()) divider(rows);
        }
    }

    private void render(String raw, String fullVersion) {
        notes.removeAllViews();
        if (!fullVersion.isEmpty()) {
            TextView build = text(fullVersion, 12, muted, false);
            build.setPadding(0, 0, 0, dp(10));
            notes.addView(build);
        }
        String markdown = raw.replaceFirst("^#\\s+[^\\r\\n]*更新(?:说明|日志|内容)[ \\t]*(?:\\r?\\n|$)", "");
        markdown = markdown.replaceAll("(?m)^[-*+] +\\*\\*([^*\\n]{2,26})\\*\\*[。:：] *(?=\\S)", "### $1\n");
        List<MdBlock> blocks = MarkdownRenderer.parseDocument(markdown);
        if (blocks.isEmpty()) notes.addView(text("暂无此版本的更新日志", 14, muted, false));
        int section = 0;
        for (int i = 0; i < blocks.size();) {
            MdBlock block = blocks.get(i);
            boolean heading = block.type == MarkdownRenderer.BlockType.HEADING;
            int end = i + 1;
            // Bound the number of views even for unusually fragmented publisher text.
            if (section >= 40) {
                heading = false;
                end = blocks.size();
            } else if (!heading) {
                while (end < blocks.size() && blocks.get(end).type != MarkdownRenderer.BlockType.HEADING) end++;
            }
            TextView part = text("", 14, muted, false);
            part.setMovementMethod(LinkMovementMethod.getInstance());
            part.setText(MarkdownRenderer.renderBlocks(getContext(), blocks.subList(i, end), ink, muted, blue, surface));
            if (heading) {
                if (i > 0) divider(notes);
                int tone = switch (section++ % 3) { case 0 -> blue; case 1 -> green; default -> violet; };
                part.setCompoundDrawablesRelative(icon(block.rawText, tone, 27), null, null, null);
                part.setCompoundDrawablePadding(dp(8));
                part.setGravity(Gravity.CENTER_VERTICAL);
                part.setPadding(0, i > 0 ? dp(14) : 0, 0, dp(8));
                if (Build.VERSION.SDK_INT >= 28) part.setAccessibilityHeading(true);
            } else {
                part.setLineSpacing(dp(4), 1);
                if (end < blocks.size()) part.setPadding(0, 0, 0, dp(14));
            }
            notes.addView(part);
            i = end;
        }
    }

    private int dp(int value) {
        return Math.round(value * getContext().getResources().getDisplayMetrics().density);
    }

    private LinearLayout column() {
        LinearLayout layout = new LinearLayout(getContext());
        layout.setOrientation(LinearLayout.VERTICAL);
        return layout;
    }

    private LinearLayout row() {
        LinearLayout layout = new LinearLayout(getContext());
        layout.setGravity(Gravity.CENTER_VERTICAL);
        return layout;
    }

    private void divider(LinearLayout parent) {
        View line = new View(getContext());
        line.setBackgroundColor(border);
        parent.addView(line, MATCH_PARENT, dp(1));
    }

    private TextView text(String label, int size, int color, boolean bold) {
        TextView view = new TextView(getContext());
        view.setText(label);
        view.setTextSize(size);
        view.setTextColor(color);
        if (bold) view.setTypeface(Typeface.DEFAULT_BOLD);
        return view;
    }

    private GradientDrawable round(int color, int radius) {
        GradientDrawable bg = new GradientDrawable();
        bg.setColor(color);
        bg.setCornerRadius(dp(radius));
        return bg;
    }

    private static int soft(int color) {
        return (color & 0xFFFFFF) | 0x1C000000;
    }

    // Draw in a 24-unit grid so the line icons stay sharp at every screen density.
    private Drawable icon(String title, int color, int size) {
        Path path = new Path();
        boolean tile = size == 27;
        if (title.equals("下") || title.equals("上")) {
            int y = title.equals("下") ? 9 : 15;
            path.moveTo(5, y); path.lineTo(12, 24 - y); path.lineTo(19, y);
        } else if (title.equals("选中")) {
            path.moveTo(4, 12); path.lineTo(9, 17); path.lineTo(20, 6);
        } else if (title.matches(".*(书架|书柜|分组|书库).*")) {
            for (int x : new int[]{4, 9, 14, 18}) {
                path.moveTo(x, 4); path.lineTo(x >= 14 ? x + 3 : x, 20);
            }
        } else if (title.matches(".*(云端|WebDAV|同步).*")) {
            path.moveTo(7, 19);
            path.cubicTo(0, 19, 0, 10, 5, 10);
            path.cubicTo(6, 2, 17, 2, 18, 10);
            path.cubicTo(24, 10, 24, 19, 17, 19);
            path.close();
        } else if (title.matches(".*(休眠|唤醒|息屏).*")) {
            path.moveTo(21, 15);
            path.cubicTo(13, 18, 6, 11, 9, 3);
            path.cubicTo(-4, 8, 8, 29, 21, 15);
        } else if (title.matches(".*(搜书|搜索|发现).*")) {
            path.addCircle(10, 10, 7, Path.Direction.CW);
            path.moveTo(15, 15); path.lineTo(21, 21);
        } else if (title.matches(".*(评论|笔记|划线|问答).*")) {
            path.moveTo(3, 4); path.lineTo(21, 4); path.lineTo(21, 17);
            path.lineTo(9, 17); path.lineTo(3, 21); path.close();
            path.moveTo(7, 9); path.lineTo(17, 9);
            path.moveTo(7, 13); path.lineTo(13, 13);
        } else if (title.matches(".*(原书|离线|下载|安装).*")) {
            path.moveTo(12, 3); path.lineTo(12, 15);
            path.moveTo(7, 10); path.lineTo(12, 15); path.lineTo(17, 10);
            path.moveTo(3, 15); path.lineTo(3, 20); path.lineTo(21, 20); path.lineTo(21, 15);
        } else if (title.matches(".*(自定义|设置|调节|配置).*")) {
            for (int y : new int[]{5, 12, 19}) {
                int x = y == 12 ? 15 : 9;
                path.moveTo(3, y); path.lineTo(x - 2, y);
                path.addCircle(x, y, 2, Path.Direction.CW);
                path.moveTo(x + 2, y); path.lineTo(21, y);
            }
        } else if (title.matches(".*(阅读|词典|书籍|翻页).*")) {
            path.moveTo(12, 6); path.quadTo(7, 3, 2, 5);
            path.lineTo(2, 19); path.quadTo(7, 17, 12, 20);
            path.quadTo(17, 17, 22, 19); path.lineTo(22, 5);
            path.quadTo(17, 3, 12, 6); path.lineTo(12, 20);
        } else {
            path.addRoundRect(5, 3, 19, 21, 2, 2, Path.Direction.CW);
            for (int y : new int[]{8, 12, 16}) {
                path.moveTo(9, y); path.lineTo(y == 16 ? 12 : 15, y);
            }
        }
        Drawable icon = new Drawable() {
            private final Paint paint = new Paint(Paint.ANTI_ALIAS_FLAG);
            private int alpha = 255;
            @Override public void draw(Canvas canvas) {
                canvas.save();
                canvas.translate(getBounds().left, getBounds().top);
                float scale = getBounds().width() / 24f;
                canvas.scale(scale, scale);
                if (tile) {
                    paint.setStyle(Paint.Style.FILL);
                    paint.setColor(soft(color));
                    paint.setAlpha(28 * alpha / 255);
                    canvas.drawRoundRect(0, 0, 24, 24, 7, 7, paint);
                    canvas.scale(.68f, .68f, 12, 12);
                }
                paint.setStyle(Paint.Style.STROKE);
                paint.setStrokeWidth(tile ? 1.9f : 2.2f);
                paint.setStrokeCap(Paint.Cap.ROUND);
                paint.setStrokeJoin(Paint.Join.ROUND);
                paint.setColor(color);
                paint.setAlpha(Color.alpha(color) * alpha / 255);
                canvas.drawPath(path, paint);
                canvas.restore();
            }
            @Override public void setAlpha(int alpha) { this.alpha = alpha; invalidateSelf(); }
            @Override public void setColorFilter(ColorFilter filter) { paint.setColorFilter(filter); }
            @Override public int getOpacity() { return PixelFormat.TRANSLUCENT; }
        };
        icon.setBounds(0, 0, dp(size), dp(size));
        return icon;
    }
}
