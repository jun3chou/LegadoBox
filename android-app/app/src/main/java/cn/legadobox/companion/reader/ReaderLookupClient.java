package cn.legadobox.companion.reader;

import java.io.ByteArrayOutputStream;
import java.io.InputStream;
import java.net.HttpURLConnection;
import java.net.URL;
import java.net.URLEncoder;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.regex.Pattern;
import org.json.JSONArray;
import org.json.JSONException;
import org.json.JSONObject;

public final class ReaderLookupClient {
    private static final int MAX_CACHE = 64;
    private static final int MAX_QUERY_LEN = 28;
    private static final Pattern EN_WORD_PATTERN = Pattern.compile("^[A-Za-z][A-Za-z'\\- ]{0,36}$");
    private static final Pattern TRIM_PUNCT_PATTERN = Pattern.compile(
            "^[\\s\"'“”‘’「」『』《》〈〉（）()\\[\\]【】.,!?;:，。！？；：、…—\\-]+|[\\s\"'“”‘’「」『』《》〈〉（）()\\[\\]【】.,!?;:，。！？；：、…—\\-]+$"
    );

    private static final Map<String, JSONObject> CACHE = new LinkedHashMap<>(32, 0.75f, true) {
        @Override
        protected boolean removeEldestEntry(Map.Entry<String, JSONObject> eldest) {
            return size() > MAX_CACHE;
        }
    };

    private ReaderLookupClient() {}

    public static final class GlossEntry {
        public final String entry;
        public final String explain;

        public GlossEntry(String entry, String explain) {
            this.entry = entry != null ? entry : "";
            this.explain = explain != null ? explain : "";
        }
    }

    public static final class FreeDictResult {
        public final String phonetic;
        public final List<JSONObject> defs;

        public FreeDictResult(String phonetic, List<JSONObject> defs) {
            this.phonetic = phonetic != null ? phonetic : "";
            this.defs = defs != null ? defs : new ArrayList<>();
        }
    }

    public static final class BaikeResult {
        public final String title;
        public final String desc;
        public final String summary;

        public BaikeResult(String title, String desc, String summary) {
            this.title = title != null ? title : "";
            this.desc = desc != null ? desc : "";
            this.summary = summary != null ? summary : "";
        }
    }

    public static String cleanQuery(String raw) {
        if (raw == null) return "";
        String s = raw.replaceAll("\\s+", " ").trim();
        s = TRIM_PUNCT_PATTERN.matcher(s).replaceAll("").trim();
        return s;
    }

    public static List<GlossEntry> parseYoudaoSuggestJson(String body) {
        List<GlossEntry> out = new ArrayList<>();
        if (body == null || body.trim().isEmpty()) return out;
        try {
            JSONObject root = new JSONObject(body);
            JSONObject data = root.optJSONObject("data");
            if (data == null) return out;
            JSONArray arr = data.optJSONArray("entries");
            if (arr == null) return out;
            for (int i = 0; i < arr.length(); i++) {
                JSONObject item = arr.optJSONObject(i);
                if (item == null) continue;
                String entry = item.optString("entry", "").trim();
                String explain = item.optString("explain", "").trim();
                if (!entry.isEmpty() && !explain.isEmpty()) {
                    out.add(new GlossEntry(entry, explain));
                }
            }
        } catch (Exception ignored) {
        }
        return out;
    }

    public static FreeDictResult parseFreeDictJson(String body) {
        String phonetic = "";
        List<JSONObject> defs = new ArrayList<>();
        if (body == null || body.trim().isEmpty()) return new FreeDictResult(phonetic, defs);
        try {
            JSONArray arr = new JSONArray(body);
            if (arr.length() == 0) return new FreeDictResult(phonetic, defs);
            JSONObject first = arr.optJSONObject(0);
            if (first == null) return new FreeDictResult(phonetic, defs);
            phonetic = first.optString("phonetic", "").trim();
            if (phonetic.isEmpty()) {
                JSONArray phonetics = first.optJSONArray("phonetics");
                if (phonetics != null) {
                    for (int i = 0; i < phonetics.length(); i++) {
                        JSONObject p = phonetics.optJSONObject(i);
                        if (p != null) {
                            String txt = p.optString("text", "").trim();
                            if (!txt.isEmpty()) {
                                phonetic = txt;
                                break;
                            }
                        }
                    }
                }
            }
            JSONArray meanings = first.optJSONArray("meanings");
            if (meanings != null) {
                for (int i = 0; i < meanings.length() && defs.size() < 6; i++) {
                    JSONObject m = meanings.optJSONObject(i);
                    if (m == null) continue;
                    String pos = m.optString("partOfSpeech", "").trim();
                    JSONArray mDefs = m.optJSONArray("definitions");
                    if (mDefs == null) continue;
                    for (int j = 0; j < mDefs.length() && j < 2 && defs.size() < 6; j++) {
                        JSONObject d = mDefs.optJSONObject(j);
                        if (d == null) continue;
                        String text = d.optString("definition", "").trim();
                        String example = d.optString("example", "").trim();
                        if (!text.isEmpty()) {
                            JSONObject o = new JSONObject();
                            o.put("pos", pos);
                            o.put("text", text);
                            if (!example.isEmpty()) o.put("example", example);
                            defs.add(o);
                        }
                    }
                }
            }
        } catch (Exception ignored) {
        }
        return new FreeDictResult(phonetic, defs);
    }

    public static BaikeResult parseBaiduBaikeJson(String body) {
        if (body == null || body.trim().isEmpty()) return null;
        try {
            JSONObject root = new JSONObject(body);
            String title = root.optString("title", "").trim();
            String desc = root.optString("desc", "").trim();
            String summary = root.optString("abstract", "").trim();
            if (title.isEmpty() && summary.isEmpty()) return null;
            return new BaikeResult(title, desc, summary);
        } catch (Exception ignored) {
            return null;
        }
    }

    public static JSONObject lookup(String rawWord) {
        String word = cleanQuery(rawWord);
        JSONObject out = new JSONObject();
        try {
            out.put("word", word);
            if (word.isEmpty()) {
                out.put("ok", false);
                out.put("message", "未检测到可查询词条");
                return out;
            }
            if (word.length() > MAX_QUERY_LEN) {
                out.put("ok", false);
                out.put("tooLong", true);
                out.put("message", "选段较长，建议点「问 AI」解读或切换「书内搜索」");
                return out;
            }

            synchronized (CACHE) {
                JSONObject hit = CACHE.get(word.toLowerCase(java.util.Locale.US));
                if (hit != null) {
                    return new JSONObject(hit.toString());
                }
            }

            String enc;
            try {
                enc = URLEncoder.encode(word, StandardCharsets.UTF_8.name());
            } catch (java.io.UnsupportedEncodingException ignored) {
                enc = word;
            }
            boolean isEn = EN_WORD_PATTERN.matcher(word).matches();
            boolean anyNetOk = false;

            JSONArray glosses = new JSONArray();
            JSONArray enDefs = new JSONArray();
            String phonetic = "";
            String baikeTitle = "";
            String baikeDesc = "";
            String baikeSummary = "";

            String youdaoBody = httpGet("https://dict.youdao.com/suggest?num=5&ver=3.0&doctype=json&cache=false&le=en&q=" + enc, 3000, 5000);
            if (youdaoBody != null) {
                anyNetOk = true;
                for (GlossEntry g : parseYoudaoSuggestJson(youdaoBody)) {
                    JSONObject go = new JSONObject();
                    go.put("entry", g.entry);
                    go.put("explain", g.explain);
                    glosses.put(go);
                }
            }

            if (isEn) {
                String fdBody = httpGet("https://api.dictionaryapi.dev/api/v2/entries/en/" + enc, 2500, 4500);
                if (fdBody != null) {
                    anyNetOk = true;
                    FreeDictResult fd = parseFreeDictJson(fdBody);
                    phonetic = fd.phonetic;
                    for (JSONObject d : fd.defs) enDefs.put(d);
                }
            } else {
                String bkBody = httpGet("https://baike.baidu.com/api/openapi/BaikeLemmaCardApi?scope=103&format=json&appid=379020&bk_key=" + enc + "&bk_length=420", 3000, 5000);
                if (bkBody != null) {
                    anyNetOk = true;
                    BaikeResult bk = parseBaiduBaikeJson(bkBody);
                    if (bk != null) {
                        baikeTitle = bk.title;
                        baikeDesc = bk.desc;
                        baikeSummary = bk.summary;
                    }
                }
            }

            boolean hasData = glosses.length() > 0 || enDefs.length() > 0 || !baikeSummary.isEmpty();
            out.put("ok", hasData);
            out.put("isEnglish", isEn);
            out.put("phonetic", phonetic);
            out.put("glosses", glosses);
            out.put("definitions", enDefs);
            if (!baikeSummary.isEmpty()) {
                JSONObject bkObj = new JSONObject();
                bkObj.put("title", baikeTitle);
                bkObj.put("desc", baikeDesc);
                bkObj.put("summary", baikeSummary);
                out.put("baike", bkObj);
            }
            if (!hasData) {
                if (!anyNetOk) {
                    out.put("offline", true);
                    out.put("message", "当前网络不可用，可切换「书内搜索」");
                } else {
                    out.put("message", "未找到该词条释义，可试试「问 AI」或「书内搜索」");
                }
            } else {
                synchronized (CACHE) {
                    CACHE.put(word.toLowerCase(java.util.Locale.US), new JSONObject(out.toString()));
                }
            }
            return out;
        } catch (JSONException e) {
            return out;
        }
    }

    private static String httpGet(String urlStr, int connectMs, int readMs) {
        HttpURLConnection conn = null;
        try {
            conn = (HttpURLConnection) new URL(urlStr).openConnection();
            conn.setRequestMethod("GET");
            conn.setConnectTimeout(connectMs);
            conn.setReadTimeout(readMs);
            conn.setUseCaches(true);
            conn.setRequestProperty("User-Agent", "LegadoBoxReader/1.0");
            int code = conn.getResponseCode();
            if (code != 200) return null;
            try (InputStream is = conn.getInputStream();
                 ByteArrayOutputStream bos = new ByteArrayOutputStream()) {
                byte[] buf = new byte[4096];
                int total = 0;
                int n;
                while ((n = is.read(buf)) != -1) {
                    total += n;
                    if (total > 512 * 1024) break;
                    bos.write(buf, 0, n);
                }
                return new String(bos.toByteArray(), StandardCharsets.UTF_8);
            }
        } catch (Throwable ignored) {
            return null;
        } finally {
            if (conn != null) conn.disconnect();
        }
    }
}
