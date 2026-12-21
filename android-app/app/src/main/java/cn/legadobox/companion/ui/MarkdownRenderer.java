package cn.legadobox.companion.ui;

import android.content.Context;
import android.graphics.Typeface;
import android.text.SpannableStringBuilder;
import android.text.Spanned;
import android.text.style.BackgroundColorSpan;
import android.text.style.ForegroundColorSpan;
import android.text.style.LeadingMarginSpan;
import android.text.style.RelativeSizeSpan;
import android.text.style.StrikethroughSpan;
import android.text.style.StyleSpan;
import android.text.style.TypefaceSpan;
import android.text.style.URLSpan;
import java.util.ArrayList;
import java.util.Collections;
import java.util.List;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

public final class MarkdownRenderer {
    private MarkdownRenderer() {}

    public enum BlockType {
        HEADING,
        PARAGRAPH,
        BULLET,
        ORDERED,
        QUOTE,
        CODE_BLOCK,
        RULE
    }

    public enum RunType {
        TEXT,
        BOLD,
        ITALIC,
        CODE,
        STRIKE,
        LINK
    }

    public static final class InlineRun {
        public final RunType type;
        public final String text;
        public final String url;

        public InlineRun(RunType type, String text, String url) {
            this.type = type;
            this.text = text != null ? text : "";
            this.url = url != null ? url : "";
        }
    }

    public static final class MdBlock {
        public final BlockType type;
        public final int level;
        public final int indentLevel;
        public final String prefix;
        public final String rawText;
        public final List<InlineRun> runs;

        public MdBlock(BlockType type, int level, int indentLevel, String prefix, String rawText, List<InlineRun> runs) {
            this.type = type;
            this.level = level;
            this.indentLevel = indentLevel;
            this.prefix = prefix != null ? prefix : "";
            this.rawText = rawText != null ? rawText : "";
            this.runs = runs != null ? runs : Collections.<InlineRun>emptyList();
        }
    }

    private static final Pattern HEADING_PAT = Pattern.compile("^(#{1,4})\\s+(.*)$");
    private static final Pattern BULLET_PAT = Pattern.compile("^(\\s*)[-*+]\\s+(.*)$");
    private static final Pattern ORDERED_PAT = Pattern.compile("^(\\s*)(\\d+)\\.\\s+(.*)$");
    private static final Pattern QUOTE_PAT = Pattern.compile("^>\\s?(.*)$");
    private static final Pattern RULE_PAT = Pattern.compile("^([-*_])\\1{2,}\\s*$");
    private static final Pattern INLINE_PAT = Pattern.compile(
            "(\\*\\*(.+?)\\*\\*|__(.+?)__|~~(.+?)~~|`([^`]+)`|\\[([^\\]]+)\\]\\((https?://[^)\\s]+)\\)|(?<!\\*)\\*([^*]+)\\*(?!\\*))"
    );

    public static List<MdBlock> parseDocument(String raw) {
        List<MdBlock> blocks = new ArrayList<>();
        if (raw == null || raw.trim().isEmpty()) {
            return blocks;
        }
        String normalized = raw.replace("\r\n", "\n").replace('\r', '\n');
        String[] lines = normalized.split("\n", -1);

        boolean inCodeFence = false;
        StringBuilder codeBuf = new StringBuilder();
        StringBuilder paraBuf = new StringBuilder();

        for (int i = 0; i < lines.length; i++) {
            String line = lines[i];
            String trimmed = line.trim();

            if (trimmed.startsWith("```")) {
                flushParagraph(blocks, paraBuf);
                if (inCodeFence) {
                    blocks.add(new MdBlock(BlockType.CODE_BLOCK, 0, 0, "",
                            codeBuf.toString(), Collections.singletonList(new InlineRun(RunType.CODE, codeBuf.toString(), ""))));
                    codeBuf.setLength(0);
                    inCodeFence = false;
                } else {
                    inCodeFence = true;
                }
                continue;
            }

            if (inCodeFence) {
                if (codeBuf.length() > 0) codeBuf.append('\n');
                codeBuf.append(line);
                continue;
            }

            if (trimmed.isEmpty()) {
                flushParagraph(blocks, paraBuf);
                continue;
            }

            if (RULE_PAT.matcher(trimmed).matches()) {
                flushParagraph(blocks, paraBuf);
                blocks.add(new MdBlock(BlockType.RULE, 0, 0, "────────", "", Collections.<InlineRun>emptyList()));
                continue;
            }

            Matcher hm = HEADING_PAT.matcher(trimmed);
            if (hm.matches()) {
                flushParagraph(blocks, paraBuf);
                int level = hm.group(1).length();
                String text = hm.group(2).trim();
                blocks.add(new MdBlock(BlockType.HEADING, level, 0, "", text, parseInline(text)));
                continue;
            }

            Matcher qm = QUOTE_PAT.matcher(trimmed);
            if (qm.matches()) {
                flushParagraph(blocks, paraBuf);
                String text = qm.group(1).trim();
                blocks.add(new MdBlock(BlockType.QUOTE, 0, 1, "", text, parseInline(text)));
                continue;
            }

            Matcher bm = BULLET_PAT.matcher(line);
            if (bm.matches()) {
                flushParagraph(blocks, paraBuf);
                int spaces = bm.group(1).length();
                int indent = spaces >= 2 ? 1 : 0;
                String bullet = indent > 0 ? "◦ " : "• ";
                String text = bm.group(2).trim();
                blocks.add(new MdBlock(BlockType.BULLET, 0, indent, bullet, text, parseInline(text)));
                continue;
            }

            Matcher om = ORDERED_PAT.matcher(line);
            if (om.matches()) {
                flushParagraph(blocks, paraBuf);
                int spaces = om.group(1).length();
                int indent = spaces >= 2 ? 1 : 0;
                String prefix = om.group(2) + ". ";
                String text = om.group(3).trim();
                blocks.add(new MdBlock(BlockType.ORDERED, 0, indent, prefix, text, parseInline(text)));
                continue;
            }

            if (paraBuf.length() > 0) paraBuf.append(' ');
            paraBuf.append(trimmed);
        }

        if (inCodeFence && codeBuf.length() > 0) {
            blocks.add(new MdBlock(BlockType.CODE_BLOCK, 0, 0, "",
                    codeBuf.toString(), Collections.singletonList(new InlineRun(RunType.CODE, codeBuf.toString(), ""))));
        }
        flushParagraph(blocks, paraBuf);
        return blocks;
    }

    private static void flushParagraph(List<MdBlock> blocks, StringBuilder paraBuf) {
        if (paraBuf.length() == 0) return;
        String text = paraBuf.toString().trim();
        paraBuf.setLength(0);
        if (!text.isEmpty()) {
            blocks.add(new MdBlock(BlockType.PARAGRAPH, 0, 0, "", text, parseInline(text)));
        }
    }

    public static List<InlineRun> parseInline(String raw) {
        List<InlineRun> runs = new ArrayList<>();
        if (raw == null || raw.isEmpty()) return runs;
        Matcher m = INLINE_PAT.matcher(raw);
        int last = 0;
        while (m.find()) {
            if (m.start() > last) {
                runs.add(new InlineRun(RunType.TEXT, raw.substring(last, m.start()), ""));
            }
            if (m.group(2) != null) {
                runs.add(new InlineRun(RunType.BOLD, m.group(2), ""));
            } else if (m.group(3) != null) {
                runs.add(new InlineRun(RunType.BOLD, m.group(3), ""));
            } else if (m.group(4) != null) {
                runs.add(new InlineRun(RunType.STRIKE, m.group(4), ""));
            } else if (m.group(5) != null) {
                runs.add(new InlineRun(RunType.CODE, m.group(5), ""));
            } else if (m.group(6) != null) {
                runs.add(new InlineRun(RunType.LINK, m.group(6), m.group(7)));
            } else if (m.group(8) != null) {
                runs.add(new InlineRun(RunType.ITALIC, m.group(8), ""));
            }
            last = m.end();
        }
        if (last < raw.length()) {
            runs.add(new InlineRun(RunType.TEXT, raw.substring(last), ""));
        }
        return runs;
    }

    public static SpannableStringBuilder render(
            Context ctx,
            String raw,
            int inkColor,
            int mutedColor,
            int accentColor,
            int codeBgColor
    ) {
        return renderBlocks(ctx, parseDocument(raw), inkColor, mutedColor, accentColor, codeBgColor);
    }

    static SpannableStringBuilder renderBlocks(Context ctx, List<MdBlock> blocks, int inkColor,
                                               int mutedColor, int accentColor, int codeBgColor) {
        float density = ctx.getResources().getDisplayMetrics().density;
        int dp8 = Math.round(8f * density);
        int dp14 = Math.round(14f * density);

        SpannableStringBuilder sb = new SpannableStringBuilder();

        for (int i = 0; i < blocks.size(); i++) {
            MdBlock b = blocks.get(i);
            if (i > 0) {
                sb.append('\n');
                boolean prevCompact = (blocks.get(i - 1).type == BlockType.BULLET || blocks.get(i - 1).type == BlockType.ORDERED)
                        && (b.type == BlockType.BULLET || b.type == BlockType.ORDERED);
                if (!prevCompact) {
                    int gapStart = sb.length();
                    sb.append('\n');
                    sb.setSpan(new RelativeSizeSpan(0.45f), gapStart, sb.length(), Spanned.SPAN_EXCLUSIVE_EXCLUSIVE);
                }
            }

            int blockStart = sb.length();
            switch (b.type) {
                case RULE:
                    sb.append(b.prefix);
                    sb.setSpan(new ForegroundColorSpan(mutedColor), blockStart, sb.length(), Spanned.SPAN_EXCLUSIVE_EXCLUSIVE);
                    break;

                case HEADING: {
                    appendRuns(sb, b.runs, inkColor, accentColor, codeBgColor);
                    int blockEnd = sb.length();
                    float scale = b.level == 1 ? 1.24f : (b.level == 2 ? 1.15f : 1.07f);
                    sb.setSpan(new RelativeSizeSpan(scale), blockStart, blockEnd, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE);
                    sb.setSpan(new StyleSpan(Typeface.BOLD), blockStart, blockEnd, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE);
                    sb.setSpan(new ForegroundColorSpan(inkColor), blockStart, blockEnd, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE);
                    break;
                }

                case CODE_BLOCK: {
                    sb.append(b.rawText);
                    int blockEnd = sb.length();
                    sb.setSpan(new TypefaceSpan("monospace"), blockStart, blockEnd, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE);
                    sb.setSpan(new RelativeSizeSpan(0.92f), blockStart, blockEnd, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE);
                    sb.setSpan(new BackgroundColorSpan(codeBgColor), blockStart, blockEnd, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE);
                    sb.setSpan(new ForegroundColorSpan(inkColor), blockStart, blockEnd, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE);
                    sb.setSpan(new LeadingMarginSpan.Standard(dp8), blockStart, blockEnd, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE);
                    break;
                }

                case QUOTE: {
                    sb.append("│ ");
                    sb.setSpan(new ForegroundColorSpan(accentColor), blockStart, sb.length(), Spanned.SPAN_EXCLUSIVE_EXCLUSIVE);
                    sb.setSpan(new StyleSpan(Typeface.BOLD), blockStart, sb.length(), Spanned.SPAN_EXCLUSIVE_EXCLUSIVE);
                    int textStart = sb.length();
                    appendRuns(sb, b.runs, mutedColor, accentColor, codeBgColor);
                    int blockEnd = sb.length();
                    sb.setSpan(new ForegroundColorSpan(mutedColor), textStart, blockEnd, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE);
                    sb.setSpan(new LeadingMarginSpan.Standard(dp8, dp14), blockStart, blockEnd, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE);
                    break;
                }

                case BULLET:
                case ORDERED: {
                    int firstMargin = b.indentLevel > 0 ? dp14 : dp8 / 2;
                    int restMargin = firstMargin + dp14;
                    sb.append(b.prefix);
                    sb.setSpan(new ForegroundColorSpan(accentColor), blockStart, sb.length(), Spanned.SPAN_EXCLUSIVE_EXCLUSIVE);
                    if (b.type == BlockType.ORDERED) {
                        sb.setSpan(new StyleSpan(Typeface.BOLD), blockStart, sb.length(), Spanned.SPAN_EXCLUSIVE_EXCLUSIVE);
                    }
                    appendRuns(sb, b.runs, mutedColor, accentColor, codeBgColor);
                    int blockEnd = sb.length();
                    sb.setSpan(new LeadingMarginSpan.Standard(firstMargin, restMargin),
                            blockStart, blockEnd, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE);
                    break;
                }

                case PARAGRAPH:
                default:
                    appendRuns(sb, b.runs, mutedColor, accentColor, codeBgColor);
                    break;
            }
        }
        return sb;
    }

    private static void appendRuns(
            SpannableStringBuilder sb,
            List<InlineRun> runs,
            int baseColor,
            int accentColor,
            int codeBgColor
    ) {
        for (InlineRun r : runs) {
            int s = sb.length();
            sb.append(r.text);
            int e = sb.length();
            switch (r.type) {
                case BOLD:
                    sb.setSpan(new StyleSpan(Typeface.BOLD), s, e, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE);
                    break;
                case ITALIC:
                    sb.setSpan(new StyleSpan(Typeface.ITALIC), s, e, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE);
                    break;
                case STRIKE:
                    sb.setSpan(new StrikethroughSpan(), s, e, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE);
                    break;
                case CODE:
                    sb.setSpan(new TypefaceSpan("monospace"), s, e, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE);
                    sb.setSpan(new RelativeSizeSpan(0.92f), s, e, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE);
                    sb.setSpan(new BackgroundColorSpan(codeBgColor), s, e, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE);
                    break;
                case LINK:
                    sb.setSpan(new URLSpan(r.url), s, e, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE);
                    sb.setSpan(new ForegroundColorSpan(accentColor), s, e, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE);
                    break;
                case TEXT:
                default:
                    if (baseColor != 0) {
                        sb.setSpan(new ForegroundColorSpan(baseColor), s, e, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE);
                    }
                    break;
            }
        }
    }
}
