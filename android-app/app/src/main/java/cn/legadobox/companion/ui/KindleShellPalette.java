package cn.legadobox.companion.ui;

import java.util.Arrays;
import java.util.Collections;
import java.util.List;
import java.util.Locale;
import org.json.JSONObject;

public final class KindleShellPalette {
    private KindleShellPalette() {}

    private static int parseHexColor(String hex) {
        if (hex == null) return 0;
        String s = hex.trim();
        if (s.startsWith("#")) s = s.substring(1);
        long v = Long.parseLong(s, 16);
        if (s.length() == 6) v |= 0xFF000000L;
        return (int) v;
    }

    public static final class ShellColor {
        public final String id;
        public final String name;
        public final int hi;
        public final int mid;
        public final int lo;
        public final int well;
        public final int chin;
        public final int btnHi;
        public final int btnLo;
        public final boolean whiteMat;

        public ShellColor(
                String id,
                String name,
                String hiHex,
                String midHex,
                String loHex,
                String wellHex,
                int chinColor,
                String btnHiHex,
                String btnLoHex,
                boolean whiteMat
        ) {
            this.id = id;
            this.name = name;
            this.hi = parseHexColor(hiHex);
            this.mid = parseHexColor(midHex);
            this.lo = parseHexColor(loHex);
            this.well = wellHex != null ? parseHexColor(wellHex) : this.lo;
            this.chin = chinColor;
            this.btnHi = btnHiHex != null ? parseHexColor(btnHiHex) : 0;
            this.btnLo = btnLoHex != null ? parseHexColor(btnLoHex) : 0;
            this.whiteMat = whiteMat;
        }
    }

    private static final List<ShellColor> KT6_COLORS = Collections.unmodifiableList(Arrays.asList(
            new ShellColor("matcha", "抹茶绿", "#AEC69F", "#96B186", "#7E996D", "#5B724E", 0x9422301C, null, null, false),
            new ShellColor("black", "经典黑", "#282A2F", "#1E1F23", "#141518", "#0E0F12", 0x75FFFFFF, null, null, false),
            new ShellColor("denim", "牛仔蓝", "#566E8B", "#435873", "#30435B", "#1F2D3F", 0x85FFFFFF, null, null, false)
    ));

    private static final List<ShellColor> KT7_COLORS = Collections.unmodifiableList(Arrays.asList(
            new ShellColor("alpine_sky", "高山蓝", "#ACC5DC", "#8FAAC4", "#7491AD", null, 0x8F1A2A3A, null, null, false),
            new ShellColor("graphite", "石墨黑", "#373940", "#2A2C32", "#1D1F23", null, 0x7AFFFFFF, null, null, false),
            new ShellColor("ube", "香芋紫", "#88779F", "#716087", "#5B4B70", null, 0x8AFFFFFF, null, null, false),
            new ShellColor("seaglass", "海玻璃绿", "#B3D0C9", "#97B7AE", "#7C9E95", null, 0x8F1A302A, null, null, false)
    ));

    private static final List<ShellColor> PW5_COLORS = Collections.unmodifiableList(Arrays.asList(
            new ShellColor("black", "经典黑", "#26282D", "#1B1C20", "#111215", null, 0x73FFFFFF, null, null, false),
            new ShellColor("agave", "龙舌兰绿", "#6B857B", "#4E665D", "#384D45", null, 0x8AF0F8F4, null, null, false),
            new ShellColor("denim", "牛仔蓝", "#516682", "#3E5069", "#2C3B50", null, 0x85FFFFFF, null, null, false)
    ));

    private static final List<ShellColor> PW6_COLORS = Collections.unmodifiableList(Arrays.asList(
            new ShellColor("m_jade", "金属翡翠绿", "#61877B", "#4A6B60", "#365249", null, 0x94F0FAF6, null, null, false),
            new ShellColor("m_black", "金属黑", "#272930", "#191B20", "#0F1013", null, 0x73FFFFFF, null, null, false),
            new ShellColor("m_raspberry", "金属树莓红", "#AF4967", "#923450", "#73223B", null, 0x94FFEBF0, null, null, false),
            new ShellColor("pw_seaglass", "海玻璃绿 (2026)", "#B1CFC7", "#95B5AC", "#7B9C93", null, 0x8F1A302A, null, null, false)
    ));

    private static final List<ShellColor> COLORSOFT_COLORS = Collections.unmodifiableList(Arrays.asList(
            new ShellColor("m_black", "金属黑", "#272930", "#191B20", "#0F1013", null, 0x73FFFFFF, null, null, false),
            new ShellColor("m_jade", "金属翡翠绿", "#61877B", "#4A6B60", "#365249", null, 0x94F0FAF6, null, null, false),
            new ShellColor("fig", "无花果", "#764B5E", "#5D3748", "#462635", null, 0x85FFECF4, null, null, false)
    ));

    private static final List<ShellColor> OASIS_COLORS = Collections.unmodifiableList(Arrays.asList(
            new ShellColor("o_champagne", "香槟金", "#E2D5BD", "#CBB899", "#B39E7B", null, 0x94443622, "#ECE2CE", "#AB9775", false),
            new ShellColor("o_graphite", "石墨灰", "#4E525C", "#3A3D44", "#27292E", null, 0x7AFFFFFF, "#5F636E", "#2A2C32", false)
    ));

    private static final List<ShellColor> VOYAGE_COLORS = Collections.singletonList(
            new ShellColor("v_black", "镁合金黑", "#282A30", "#1E2025", "#131418", null, 0x7AFFFFFF, null, null, false)
    );

    private static final List<ShellColor> SCRIBE_COLORS = Collections.unmodifiableList(Arrays.asList(
            new ShellColor("s_jade_white", "翡翠绿 · 白框", "#61867A", "#4B6B60", "#365248", null, 0x99263830, null, null, true),
            new ShellColor("s_tungsten", "钨灰", "#4B4F57", "#373940", "#26282D", null, 0x75FFFFFF, null, null, false)
    ));

    public static String resolveProfileId(String modelFamily, String modelCode, String model) {
        String fam = modelFamily != null ? modelFamily.trim().toLowerCase(Locale.ROOT) : "";
        String code = modelCode != null ? modelCode.trim().toUpperCase(Locale.ROOT) : "";
        String rawModel = model != null ? model.trim().toLowerCase(Locale.ROOT) : "";
        if ("oasis".equals(fam) || code.startsWith("KOA")) return "oasis";
        if ("voyage".equals(fam) || "KV".equals(code)) return "voyage";
        if ("scribe".equals(fam) || code.startsWith("KS")) return "scribe";
        if ("colorsoft".equals(fam) || "KCS".equals(code)) return "colorsoft";
        if ("PW5".equals(code) || "PW5SE".equals(code) || "PW4".equals(code)
                || "PW3".equals(code) || "PW2".equals(code) || "PW1".equals(code)) {
            return "pw5";
        }
        if ("paperwhite".equals(fam) || code.startsWith("PW")) return "pw6";
        if ("basic2026".equals(fam) || "KT7".equals(code)
                || rawModel.contains("kt7") || rawModel.contains("2026")) {
            return "kt7";
        }
        return "kt6";
    }

    public static List<ShellColor> colorsForProfile(String profileId) {
        if ("kt7".equals(profileId)) return KT7_COLORS;
        if ("pw5".equals(profileId)) return PW5_COLORS;
        if ("pw6".equals(profileId)) return PW6_COLORS;
        if ("colorsoft".equals(profileId)) return COLORSOFT_COLORS;
        if ("oasis".equals(profileId)) return OASIS_COLORS;
        if ("voyage".equals(profileId)) return VOYAGE_COLORS;
        if ("scribe".equals(profileId)) return SCRIBE_COLORS;
        return KT6_COLORS;
    }

    public static ShellColor resolveColor(String profileId, String colorId) {
        List<ShellColor> list = colorsForProfile(profileId);
        if (colorId != null && !colorId.trim().isEmpty()) {
            String wanted = colorId.trim();
            for (ShellColor c : list) {
                if (c.id.equalsIgnoreCase(wanted)) {
                    return c;
                }
            }
        }
        return list.get(0);
    }

    public static String extractColorIdFromWebAppearanceJson(String rawJson, String profileId) {
        if (rawJson == null || rawJson.trim().isEmpty()) return "";
        try {
            JSONObject obj = new JSONObject(rawJson.trim());
            JSONObject byProfile = obj.optJSONObject("byProfile");
            if (byProfile == null) return "";
            JSONObject entry = byProfile.optJSONObject(profileId);
            if (entry == null) return "";
            String cid = entry.optString("colorId", "").trim();
            if (cid.isEmpty()) return "";
            for (ShellColor c : colorsForProfile(profileId)) {
                if (c.id.equalsIgnoreCase(cid)) {
                    return c.id;
                }
            }
        } catch (Exception ignored) {
        }
        return "";
    }
}
