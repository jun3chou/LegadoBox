package cn.legadobox.companion.reader;

import java.util.ArrayList;
import java.util.Arrays;
import java.util.HashSet;
import java.util.List;
import java.util.Locale;
import java.util.Set;

public final class ReaderBionicHelper {
    private static final String SEP = "\u0001";

    private static final Set<String> STOPWORDS = new HashSet<>(Arrays.asList(
            "的", "了", "着", "过", "地", "得", "在", "和", "与", "及", "或", "而", "但", "却", "也", "都",
            "就", "又", "再", "才", "把", "被", "给", "向", "从", "到", "为", "以", "于", "之", "啊", "呢",
            "吧", "吗", "呀", "哦", "嘛", "哈", "啦", "么", "这", "那", "个", "只", "些", "很", "更", "最",
            "不", "没", "有", "是", "我", "你", "他", "她", "它", "们",
            "一个", "这种", "那种", "这个", "那个", "什么", "怎么", "因为", "所以", "但是", "可是",
            "如果", "时候", "已经", "就是", "还是", "或者", "而且", "并且", "只是", "不过", "虽然",
            "然而", "于是", "然后", "觉得", "知道", "可以", "不会", "没有", "不是", "自己", "我们",
            "他们", "她们", "它们", "你们", "里边", "里面", "上面", "下面", "旁边", "这里", "那里",
            "这么", "那么", "那样", "这样", "起来", "出来", "过来", "进去", "下去", "一些", "一样",
            "一定", "一直", "正在", "曾经", "为了", "由于", "关于", "按照", "通过", "似乎", "好像",
            "仿佛", "大概", "也许", "可能", "只有", "并不", "其实",
            "一棵", "一只", "一条", "一张", "一把", "一座", "一朵", "一片", "一次", "一天"
    ));

    private ReaderBionicHelper() {}

    public static String segmentBatch(String joinedTexts) {
        if (joinedTexts == null || joinedTexts.isEmpty()) {
            return "";
        }
        String[] parts = joinedTexts.split(SEP, -1);
        StringBuilder out = new StringBuilder(parts.length * 16);
        for (int i = 0; i < parts.length; i++) {
            if (i > 0) {
                out.append('|');
            }
            String text = parts[i];
            if (text == null || text.isEmpty()) {
                continue;
            }
            List<int[]> tokens = tokenize(text);
            out.append(computeRangesFromTokens(text, tokens));
        }
        return out.toString();
    }

    public static String computeRangesFromTokens(String text, List<int[]> tokenBounds) {
        if (text == null || text.isEmpty() || tokenBounds == null || tokenBounds.isEmpty()) {
            return "";
        }
        int textLen = text.length();
        StringBuilder sb = new StringBuilder();
        int charsSinceAnchor = 99;
        for (int[] bound : tokenBounds) {
            if (bound == null || bound.length < 2) continue;
            int start = bound[0];
            int end = bound[1];
            if (start < 0 || end <= start || end > textLen) continue;
            String s = text.substring(start, end);
            char first = s.charAt(0);
            if (isClauseBreak(s)) {
                charsSinceAnchor = 99;
                continue;
            }
            if (isCjk(first)) {
                int len = s.length();
                if (len == 1) {
                    charsSinceAnchor += 1;
                } else if (STOPWORDS.contains(s) || (len == 2 && isAspectSuffix(s.charAt(1)))) {
                    charsSinceAnchor += len;
                } else if (charsSinceAnchor >= 3) {
                    int boldLen = len <= 3 ? len : (len == 4 ? 2 : (int) Math.ceil(len * 0.45));
                    appendRange(sb, start, Math.min(end, start + boldLen));
                    charsSinceAnchor = 0;
                } else {
                    charsSinceAnchor += len;
                }
            } else if (isAsciiLetter(first)) {
                int len = s.length();
                if (len >= 2) {
                    int boldLen = len <= 3 ? 1 : (int) Math.ceil(len * 0.45);
                    appendRange(sb, start, Math.min(end, start + boldLen));
                }
                charsSinceAnchor = 0;
            }
        }
        return sb.toString();
    }

    public static String extractSample(String joinedTexts, String batchResult, int maxItems) {
        if (joinedTexts == null || batchResult == null || maxItems <= 0) {
            return "";
        }
        String[] texts = joinedTexts.split(SEP, -1);
        String[] results = batchResult.split("\\|", -1);
        StringBuilder sb = new StringBuilder();
        int count = 0;
        int limit = Math.min(texts.length, results.length);
        for (int i = 0; i < limit && count < maxItems; i++) {
            String t = texts[i];
            String r = results[i];
            if (t.isEmpty() || r.isEmpty()) continue;
            String[] pairs = r.split(";");
            for (String pair : pairs) {
                if (count >= maxItems) break;
                int comma = pair.indexOf(',');
                if (comma <= 0) continue;
                try {
                    int st = Integer.parseInt(pair.substring(0, comma));
                    int en = Integer.parseInt(pair.substring(comma + 1));
                    if (st >= 0 && en > st && en <= t.length()) {
                        if (sb.length() > 0) sb.append('/');
                        sb.append(t, st, en);
                        count++;
                    }
                } catch (NumberFormatException ignored) {
                }
            }
        }
        return sb.toString();
    }

    private static List<int[]> tokenize(String text) {
        List<int[]> tokens = new ArrayList<>();
        try {
            android.icu.text.BreakIterator it = android.icu.text.BreakIterator.getWordInstance(Locale.SIMPLIFIED_CHINESE);
            it.setText(text);
            int start = it.first();
            for (int end = it.next(); end != android.icu.text.BreakIterator.DONE; start = end, end = it.next()) {
                if (end > start) {
                    tokens.add(new int[]{start, end});
                }
            }
            return tokens;
        } catch (Throwable ignored) {
            // Pure JVM unit test fallback when Android ICU runtime isn't linked.
            java.text.BreakIterator it = java.text.BreakIterator.getWordInstance(Locale.SIMPLIFIED_CHINESE);
            it.setText(text);
            int start = it.first();
            for (int end = it.next(); end != java.text.BreakIterator.DONE; start = end, end = it.next()) {
                if (end > start) {
                    tokens.add(new int[]{start, end});
                }
            }
            return tokens;
        }
    }

    private static void appendRange(StringBuilder sb, int start, int end) {
        if (end <= start) return;
        if (sb.length() > 0) sb.append(';');
        sb.append(start).append(',').append(end);
    }

    private static boolean isCjk(char c) {
        return c >= '\u4e00' && c <= '\u9fff';
    }

    private static boolean isAsciiLetter(char c) {
        return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z');
    }

    private static boolean isAspectSuffix(char c) {
        return c == '着' || c == '了' || c == '过';
    }

    private static boolean isClauseBreak(String s) {
        for (int i = 0; i < s.length(); i++) {
            char c = s.charAt(i);
            if (c == '，' || c == '。' || c == '！' || c == '？' || c == '；' || c == '：' || c == '、'
                    || c == '.' || c == '!' || c == '?' || c == ';' || c == ':' || c == '\n') {
                return true;
            }
        }
        return false;
    }
}
