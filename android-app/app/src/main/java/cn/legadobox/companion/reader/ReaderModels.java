package cn.legadobox.companion.reader;

import java.util.ArrayList;
import java.util.List;
import org.json.JSONArray;
import org.json.JSONException;
import org.json.JSONObject;

public final class ReaderModels {
    private ReaderModels() {}

    public static final class ChapterEntry {
        public final int index;
        public final String title;
        public final String path;
        public final long start;
        public final long end;
        public final long length;

        public ChapterEntry(int index, String title, String path, long start, long end, long length) {
            this.index = index;
            this.title = title != null ? title : "";
            this.path = path != null ? path : "";
            this.start = start;
            this.end = end;
            this.length = length;
        }

        public JSONObject toJson() throws JSONException {
            JSONObject o = new JSONObject();
            o.put("index", index);
            o.put("title", title);
            if (!path.isEmpty()) o.put("path", path);
            if (start >= 0) o.put("start", start);
            if (end >= 0) o.put("end", end);
            if (length > 0) o.put("length", length);
            return o;
        }

        public static ChapterEntry fromJson(JSONObject o, int fallbackIndex) {
            if (o == null) return new ChapterEntry(fallbackIndex, "", "", -1, -1, 0);
            int idx = o.has("index") ? o.optInt("index", fallbackIndex) : fallbackIndex;
            long st = o.has("start") && !o.isNull("start") ? o.optLong("start", -1) : -1;
            long en = o.has("end") && !o.isNull("end") ? o.optLong("end", -1) : -1;
            return new ChapterEntry(
                    idx,
                    o.optString("title", ""),
                    o.optString("path", ""),
                    st,
                    en,
                    o.optLong("length", 0)
            );
        }
    }

    public static final class ReadingProgress {
        public final String chapter;
        public final int chapterIndex;
        public final long offset;
        public final String context;
        public final boolean finished;
        public final long updatedAt;

        public final boolean localOnly;

        public ReadingProgress(String chapter, int chapterIndex, long offset, String context, boolean finished, long updatedAt) {
            this(chapter, chapterIndex, offset, context, finished, updatedAt, false);
        }

        public ReadingProgress(String chapter, int chapterIndex, long offset, String context, boolean finished, long updatedAt, boolean localOnly) {
            this.localOnly = localOnly;
            this.chapter = chapter != null ? chapter : "";
            this.chapterIndex = Math.max(0, chapterIndex);
            this.offset = Math.max(0, offset);
            this.context = context != null ? context : "";
            this.finished = finished;
            this.updatedAt = updatedAt;
        }

        public boolean samePosition(ReadingProgress other) {
            if (other == null) return false;
            return chapterIndex == other.chapterIndex && offset == other.offset && finished == other.finished;
        }

        public boolean emptyResetFrom(ReadingProgress previous) {
            return !finished && offset == 0 && context.trim().isEmpty()
                    && previous.chapterIndex == chapterIndex && (previous.offset > 0 || previous.finished);
        }

        public JSONObject toJson() throws JSONException {
            JSONObject o = new JSONObject();
            o.put("chapter", chapter);
            o.put("chapterIndex", chapterIndex);
            o.put("offset", offset);
            o.put("context", context);
            o.put("finished", finished);
            if (localOnly) o.put("localOnly", true);
            o.put("updatedAt", updatedAt);
            return o;
        }

        public static ReadingProgress fromJson(JSONObject o) {
            if (o == null) return new ReadingProgress("", 0, 0, "", false, 0);
            return new ReadingProgress(
                    o.optString("chapter", ""),
                    o.optInt("chapterIndex", 0),
                    o.optLong("offset", 0),
                    o.optString("context", ""),
                    o.optBoolean("finished", false),
                    o.optLong("updatedAt", 0),
                    o.optBoolean("localOnly", false)
            );
        }
    }

    public static final class ReaderAnnotation {
        public final String id;
        public final String kind;
        public final String chapter;
        public final String quote;
        public final String note;
        public final long start;
        public final long end;
        public final long updatedAt;
        public final boolean deleted;
        final boolean pending;
        final String nonce, document, before, after;
        final boolean uniqueQuote;

        public ReaderAnnotation(String id, String kind, String chapter, String quote, String note, long start, long end, long updatedAt, boolean deleted) {
            this(id, kind, chapter, quote, note, start, end, updatedAt, deleted, true, null);
        }

        private ReaderAnnotation(String id, String kind, String chapter, String quote, String note, long start,
                                 long end, long updatedAt, boolean deleted, boolean pending, JSONObject wire) {
            nonce = wire==null?"":wire.optString("syncNonce");
            document = wire==null?"":wire.optString("document");
            before = wire==null?"":wire.optString("before");
            after = wire==null?"":wire.optString("after");
            uniqueQuote = wire!=null && wire.optBoolean("uniqueQuote");
            this.pending = pending;
            this.id = id != null ? id : "";
            this.kind = wire != null && wire.has("start") && wire.has("end") && start == end
                    && !document.isEmpty() ? "bookmark" : kind != null && !kind.isEmpty() ? kind : "highlight";
            this.chapter = chapter != null ? chapter : "";
            this.quote = quote != null ? quote : "";
            this.note = note != null ? note : "";
            this.start = Math.max(0, start);
            this.end = Math.max(this.start, end);
            this.updatedAt = updatedAt;
            this.deleted = deleted;
        }

        public JSONObject toJson() throws JSONException {
            JSONObject o = new JSONObject();
            o.put("id", id);
            o.put("kind", kind);
            o.put("chapter", chapter);
            o.put("quote", quote);
            if (!note.isEmpty()) o.put("note", note);
            o.put("start", start);
            o.put("end", end);
            o.put("updatedAt", updatedAt);
            if (deleted) o.put("deleted", true);
            if (!nonce.isEmpty()) o.put("syncNonce",nonce);
            if (!document.isEmpty()) o.put("document",document);
            if (!before.isEmpty()) o.put("before",before);
            if (!after.isEmpty()) o.put("after",after);
            if (uniqueQuote) o.put("uniqueQuote",true);
            return o;
        }

        ReaderAnnotation acknowledged() {
            return withOrigin(this,false);
        }

        ReaderAnnotation withOrigin(ReaderAnnotation original, boolean dirty) {
            try {
                return new ReaderAnnotation(id,kind,chapter,quote,note,start,end,updatedAt,deleted,dirty,original.toJson());
            } catch (JSONException e) { throw new IllegalStateException(e); }
        }

        public static ReaderAnnotation fromJson(JSONObject o) {
            if (o == null) return null;
            return new ReaderAnnotation(
                    o.optString("id", ""),
                    o.optString("kind", "highlight"),
                    o.optString("chapter", ""),
                    o.optString("quote", ""),
                    o.optString("note", ""),
                    o.optLong("start", 0),
                    o.optLong("end", 0),
                    o.optLong("updatedAt", 0),
                    o.optBoolean("deleted", false),
                    // Older files have no flag. Native notes normally have no edit timestamp.
                    o.optBoolean("pending", o.optBoolean("deleted") || o.optString("id").startsWith("m_")
                            || o.optLong("updatedAt") > 0), o
            );
        }
    }

    public static final class CachedFont {
        public final String name;
        public final String displayName;
        public final long size;
        public final long modTime;
        public final boolean downloaded;

        public CachedFont(String name, String displayName, long size, long modTime, boolean downloaded) {
            this.name = name != null ? name : "";
            this.displayName = displayName != null && !displayName.isEmpty() ? displayName : this.name;
            this.size = size;
            this.modTime = modTime;
            this.downloaded = downloaded;
        }

        public JSONObject toJson() throws JSONException {
            JSONObject o = new JSONObject();
            o.put("name", name);
            o.put("displayName", displayName);
            o.put("size", size);
            o.put("modTime", modTime);
            o.put("downloaded", downloaded);
            return o;
        }

        public static CachedFont fromJson(JSONObject o) {
            if (o == null) return null;
            return new CachedFont(
                    o.optString("name", ""),
                    o.optString("displayName", ""),
                    o.optLong("size", 0),
                    o.optLong("modTime", 0),
                    o.optBoolean("downloaded", false)
            );
        }
    }

    public static final class ReaderSettings {
        public final String theme;
        public final int fontSize;
        public final double lineHeight;
        public final int marginH;
        public final int marginTop;
        public final int marginBottom;
        public final String fontFamily;
        public final String pageMode;
        public final String screenDirection;
        public final String landscapeLayout;
        public final boolean volumeTurn;
        public final boolean keepScreenOn;
        public final boolean firstLineIndent;
        public final boolean paragraphSpacing;
        public final int activeType;
        private final JSONObject[] customTypes = new JSONObject[2];
        public final String paperStyle;
        private final JSONObject background;
        public final boolean tapLeftNext;
        public final boolean followSystemDark;
        public final boolean bionicReading;
        public final boolean showTopStatus;
        public final boolean showClock;
        public final boolean showProgress;
        public final int fontWeight;
        public final String chapterStyle;
        public final String turnSpeed;
        public final boolean showLine;
        public final boolean motion;
        public final boolean pullBookmark;
        public final boolean pinchFont;
        public final boolean swipeProgress;
        public final boolean twoTapNight;
        public final boolean haptic;

        public ReaderSettings(String theme, int fontSize, double lineHeight, int marginH, String fontFamily, String pageMode, boolean volumeTurn, boolean keepScreenOn) {
            this(theme, fontSize, lineHeight, marginH, fontFamily, pageMode, volumeTurn, keepScreenOn, true, "pure", false, false, false, true, true, true, 400);
        }

        public ReaderSettings(String theme, int fontSize, double lineHeight, int marginH, String fontFamily, String pageMode, boolean volumeTurn, boolean keepScreenOn, boolean firstLineIndent, String paperStyle) {
            this(theme, fontSize, lineHeight, marginH, fontFamily, pageMode, volumeTurn, keepScreenOn, firstLineIndent, paperStyle, false, false, false, true, true, true, 400);
        }

        public ReaderSettings(String theme, int fontSize, double lineHeight, int marginH, String fontFamily, String pageMode, boolean volumeTurn, boolean keepScreenOn, boolean firstLineIndent, String paperStyle, boolean tapLeftNext) {
            this(theme, fontSize, lineHeight, marginH, fontFamily, pageMode, volumeTurn, keepScreenOn, firstLineIndent, paperStyle, tapLeftNext, false, false, true, true, true, 400);
        }

        public ReaderSettings(String theme, int fontSize, double lineHeight, int marginH, String fontFamily, String pageMode, boolean volumeTurn, boolean keepScreenOn, boolean firstLineIndent, String paperStyle, boolean tapLeftNext, boolean followSystemDark) {
            this(theme, fontSize, lineHeight, marginH, fontFamily, pageMode, volumeTurn, keepScreenOn, firstLineIndent, paperStyle, tapLeftNext, followSystemDark, false, true, true, true, 400);
        }

        public ReaderSettings(String theme, int fontSize, double lineHeight, int marginH, String fontFamily, String pageMode, boolean volumeTurn, boolean keepScreenOn, boolean firstLineIndent, String paperStyle, boolean tapLeftNext, boolean followSystemDark, boolean bionicReading) {
            this(theme, fontSize, lineHeight, marginH, fontFamily, pageMode, volumeTurn, keepScreenOn, firstLineIndent, paperStyle, tapLeftNext, followSystemDark, bionicReading, true, true, true, 400);
        }

        public ReaderSettings(String theme, int fontSize, double lineHeight, int marginH, String fontFamily, String pageMode, boolean volumeTurn, boolean keepScreenOn, boolean firstLineIndent, String paperStyle, boolean tapLeftNext, boolean followSystemDark, boolean bionicReading, boolean showTopStatus, boolean showClock, boolean showProgress) {
            this(theme, fontSize, lineHeight, marginH, fontFamily, pageMode, volumeTurn, keepScreenOn, firstLineIndent, paperStyle, tapLeftNext, followSystemDark, bionicReading, showTopStatus, showClock, showProgress, 400);
        }

        public ReaderSettings(String theme, int fontSize, double lineHeight, int marginH, String fontFamily, String pageMode, boolean volumeTurn, boolean keepScreenOn, boolean firstLineIndent, String paperStyle, boolean tapLeftNext, boolean followSystemDark, boolean bionicReading, boolean showTopStatus, boolean showClock, boolean showProgress, int fontWeight) {
            this(theme, fontSize, lineHeight, marginH, fontFamily, pageMode, volumeTurn, keepScreenOn,
                    firstLineIndent, paperStyle, tapLeftNext, followSystemDark, bionicReading,
                    showTopStatus, showClock, showProgress, fontWeight, null);
        }

        private static int verticalMargin(JSONObject display, String key) {
            if (display == null) return 8;
            int legacy = Math.min(40, display.optInt("marginV", 8));
            return Math.max(0, Math.min(120, display.optInt(key, legacy)));
        }

        private ReaderSettings(String theme, int fontSize, double lineHeight, int marginH, String fontFamily,
                               String pageMode, boolean volumeTurn, boolean keepScreenOn, boolean firstLineIndent,
                               String paperStyle, boolean tapLeftNext, boolean followSystemDark, boolean bionicReading,
                               boolean showTopStatus, boolean showClock, boolean showProgress, int fontWeight,
                               JSONObject display) {
            String style = display == null ? "" : display.optString("chapterStyle");
            String speed = display == null ? "" : display.optString("turnSpeed");
            chapterStyle = "plain".equals(style) || "center".equals(style) ? style : "landscape";
            turnSpeed = "slow".equals(speed) || "fast".equals(speed) ? speed : "normal";
            showLine = display != null && display.optBoolean("showLine", false);
            motion = display == null || display.optBoolean("motion", true);
            pullBookmark = display == null || display.optBoolean("pullBookmark", true);
            pinchFont = display == null || display.optBoolean("pinchFont", true);
            swipeProgress = display == null || display.optBoolean("swipeProgress", true);
            twoTapNight = display == null || display.optBoolean("twoTapNight", true);
            haptic = display == null || display.optBoolean("haptic", true);
            this.theme = "dusk".equals(theme) ? "black" : theme != null && !theme.isEmpty() ? theme : "light";
            background = display == null ? null : display.optJSONObject("background");
            this.fontSize = Math.max(12, Math.min(32, fontSize));
            this.lineHeight = Math.max(1.2, Math.min(2.6, lineHeight));
            this.marginH = Math.max(10, Math.min(44, marginH));
            this.marginTop = verticalMargin(display, "marginTop");
            this.marginBottom = verticalMargin(display, "marginBottom");
            this.fontFamily = fontFamily != null && !fontFamily.isEmpty() ? fontFamily : "system-sans";
            String direction = display == null ? "" : display.optString("screenDirection");
            screenDirection = "portrait".equals(direction) || "left".equals(direction) || "right".equals(direction)
                    ? direction : "system";
            landscapeLayout = display != null && "single".equals(display.optString("landscapeLayout"))
                    ? "single" : "spread";
            this.pageMode = ("scroll".equals(pageMode) || "curl".equals(pageMode) || "instant".equals(pageMode)) ? pageMode : "paged";
            this.volumeTurn = volumeTurn;
            this.keepScreenOn = keepScreenOn;
            this.firstLineIndent = firstLineIndent;
            paragraphSpacing = display == null || display.optBoolean("paragraphSpacing", true);
            JSONArray saved = display == null ? null : display.optJSONArray("customTypes");
            if (saved != null) {
                for (int i = 0; i < customTypes.length; i++) customTypes[i] = saved.optJSONObject(i);
            }
            int selected = display == null ? -1 : display.optInt("activeType", -1);
            activeType = selected >= 0 && selected < customTypes.length && customTypes[selected] != null ? selected : -1;
            this.paperStyle = ("paper".equals(paperStyle) || "linen".equals(paperStyle) || "mist".equals(paperStyle)) ? paperStyle : "pure";
            this.tapLeftNext = tapLeftNext;
            this.followSystemDark = followSystemDark;
            this.bionicReading = bionicReading;
            this.showTopStatus = showTopStatus;
            this.showClock = showClock;
            this.showProgress = showProgress;
            this.fontWeight = Math.max(300, Math.min(700, fontWeight));
        }

        public static ReaderSettings defaults() {
            return new ReaderSettings("sepia", 19, 1.85, 25, "system-serif", "paged", true, true, true, "pure", false, false, false, true, true, true, 400);
        }

        public JSONObject toJson() throws JSONException {
            JSONObject o = new JSONObject();
            o.put("theme", theme);
            o.put("fontSize", fontSize);
            o.put("lineHeight", lineHeight);
            o.put("marginH", marginH);
            o.put("marginTop", marginTop);
            o.put("marginBottom", marginBottom);
            o.put("fontFamily", fontFamily);
            o.put("pageMode", pageMode);
            o.put("screenDirection", screenDirection);
            o.put("landscapeLayout", landscapeLayout);
            o.put("volumeTurn", volumeTurn);
            o.put("keepScreenOn", keepScreenOn);
            o.put("firstLineIndent", firstLineIndent);
            o.put("paragraphSpacing", paragraphSpacing);
            o.put("activeType", activeType);
            JSONArray saved = new JSONArray();
            for (JSONObject custom : customTypes) saved.put(custom == null ? JSONObject.NULL : custom);
            o.put("customTypes", saved);
            o.put("paperStyle", paperStyle);
            if (background != null) o.put("background", background);
            o.put("tapLeftNext", tapLeftNext);
            o.put("followSystemDark", followSystemDark);
            o.put("bionicReading", bionicReading);
            o.put("showTopStatus", showTopStatus);
            o.put("showClock", showClock);
            o.put("showProgress", showProgress);
            o.put("fontWeight", fontWeight);
            o.put("chapterStyle", chapterStyle);
            o.put("turnSpeed", turnSpeed);
            o.put("showLine", showLine);
            o.put("motion", motion);
            o.put("pullBookmark", pullBookmark);
            o.put("pinchFont", pinchFont);
            o.put("swipeProgress", swipeProgress);
            o.put("twoTapNight", twoTapNight);
            o.put("haptic", haptic);
            return o;
        }

        public static ReaderSettings fromJson(JSONObject o) {
            if (o == null) return defaults();
            return new ReaderSettings(
                    o.optString("theme", "light"),
                    o.optInt("fontSize", 19),
                    o.optDouble("lineHeight", 1.82),
                    o.optInt("marginH", 22),
                    o.optString("fontFamily", "system-sans"),
                    o.optString("pageMode", "paged"),
                    o.optBoolean("volumeTurn", true),
                    o.optBoolean("keepScreenOn", true),
                    o.optBoolean("firstLineIndent", true),
                    o.optString("paperStyle", "pure"),
                    o.optBoolean("tapLeftNext", false),
                    o.optBoolean("followSystemDark", false),
                    o.optBoolean("bionicReading", false),
                    o.optBoolean("showTopStatus", true),
                    o.optBoolean("showClock", true),
                    o.optBoolean("showProgress", true),
                    o.optInt("fontWeight", 400), o
            );
        }
    }

    public static final class AiConfig {
        public final String provider;
        public final String baseUrl;
        public final String apiKey;
        public final String model;

        public AiConfig(String provider, String baseUrl, String apiKey, String model) {
            this.provider = (provider != null && !provider.trim().isEmpty()) ? provider.trim() : "custom";
            this.baseUrl = baseUrl != null ? baseUrl.trim() : "";
            this.apiKey = apiKey != null ? apiKey.trim() : "";
            this.model = model != null ? model.trim() : "";
        }

        public boolean isConfigured() {
            return !baseUrl.isEmpty() && !apiKey.isEmpty() && !model.isEmpty();
        }

        public static AiConfig defaults() {
            return new AiConfig("deepseek", "https://api.deepseek.com/v1", "", "deepseek-chat");
        }

        public JSONObject toJson() throws JSONException {
            JSONObject o = new JSONObject();
            o.put("provider", provider);
            o.put("baseUrl", baseUrl);
            o.put("apiKey", apiKey);
            o.put("model", model);
            return o;
        }

        public static AiConfig fromJson(JSONObject o) {
            if (o == null) return defaults();
            return new AiConfig(
                    o.optString("provider", "deepseek"),
                    o.optString("baseUrl", "https://api.deepseek.com/v1"),
                    o.optString("apiKey", ""),
                    o.optString("model", "deepseek-chat")
            );
        }
    }

    public static final class CachedBookMeta {
        public final String bookId;
        public final String name;
        public final String author;
        public final String format;
        public final String fileName;
        public final long fileSize;
        public final String fileEtag;
        public final boolean hasCover;
        public final List<ChapterEntry> chapters;
        public final ReadingProgress baseProgress;
        public final ReadingProgress localProgress;
        public final ReadingProgress remoteProgress;
        public final boolean progressDirty;
        public final boolean annotationsDirty;
        public final long lastSyncedAt;
        public final long cachedAt;
        public final ReadingProgress supersededRemote;
        public final long supersededAt;
        public final long remoteReadingSec;
        public final long lastOpenedAt;

        public CachedBookMeta(
                String bookId, String name, String author, String format, String fileName,
                long fileSize, String fileEtag, boolean hasCover, List<ChapterEntry> chapters,
                ReadingProgress baseProgress, ReadingProgress localProgress, ReadingProgress remoteProgress,
                boolean progressDirty, boolean annotationsDirty, long lastSyncedAt, long cachedAt
        ) {
            this(bookId, name, author, format, fileName, fileSize, fileEtag, hasCover, chapters,
                    baseProgress, localProgress, remoteProgress, progressDirty, annotationsDirty,
                    lastSyncedAt, cachedAt, null, 0L, 0L, 0L);
        }

        public CachedBookMeta(
                String bookId, String name, String author, String format, String fileName,
                long fileSize, String fileEtag, boolean hasCover, List<ChapterEntry> chapters,
                ReadingProgress baseProgress, ReadingProgress localProgress, ReadingProgress remoteProgress,
                boolean progressDirty, boolean annotationsDirty, long lastSyncedAt, long cachedAt,
                ReadingProgress supersededRemote, long supersededAt
        ) {
            this(bookId, name, author, format, fileName, fileSize, fileEtag, hasCover, chapters,
                    baseProgress, localProgress, remoteProgress, progressDirty, annotationsDirty,
                    lastSyncedAt, cachedAt, supersededRemote, supersededAt, 0L, 0L);
        }

        public CachedBookMeta(
                String bookId, String name, String author, String format, String fileName,
                long fileSize, String fileEtag, boolean hasCover, List<ChapterEntry> chapters,
                ReadingProgress baseProgress, ReadingProgress localProgress, ReadingProgress remoteProgress,
                boolean progressDirty, boolean annotationsDirty, long lastSyncedAt, long cachedAt,
                ReadingProgress supersededRemote, long supersededAt, long remoteReadingSec
        ) {
            this(bookId, name, author, format, fileName, fileSize, fileEtag, hasCover, chapters,
                    baseProgress, localProgress, remoteProgress, progressDirty, annotationsDirty,
                    lastSyncedAt, cachedAt, supersededRemote, supersededAt, remoteReadingSec, 0L);
        }

        final ShelfProgress.Stamp shelfStamp;

        public CachedBookMeta(
                String bookId, String name, String author, String format, String fileName,
                long fileSize, String fileEtag, boolean hasCover, List<ChapterEntry> chapters,
                ReadingProgress baseProgress, ReadingProgress localProgress, ReadingProgress remoteProgress,
                boolean progressDirty, boolean annotationsDirty, long lastSyncedAt, long cachedAt,
                ReadingProgress supersededRemote, long supersededAt, long remoteReadingSec, long lastOpenedAt
        ) {
            this(bookId, name, author, format, fileName, fileSize, fileEtag, hasCover, chapters,
                    baseProgress, localProgress, remoteProgress, progressDirty, annotationsDirty,
                    lastSyncedAt, cachedAt, supersededRemote, supersededAt, remoteReadingSec, lastOpenedAt,
                    ShelfProgress.Stamp.NONE);
        }

        CachedBookMeta(
                String bookId, String name, String author, String format, String fileName,
                long fileSize, String fileEtag, boolean hasCover, List<ChapterEntry> chapters,
                ReadingProgress baseProgress, ReadingProgress localProgress, ReadingProgress remoteProgress,
                boolean progressDirty, boolean annotationsDirty, long lastSyncedAt, long cachedAt,
                ReadingProgress supersededRemote, long supersededAt, long remoteReadingSec, long lastOpenedAt,
                ShelfProgress.Stamp shelfStamp
        ) {
            this.shelfStamp = shelfStamp;
            this.bookId = bookId != null ? bookId : "";
            this.name = name != null ? name : "";
            this.author = author != null ? author : "";
            this.format = format != null ? format : "txt";
            this.fileName = fileName != null ? fileName : "";
            this.fileSize = fileSize;
            this.fileEtag = fileEtag != null ? fileEtag : "";
            this.hasCover = hasCover;
            this.chapters = chapters != null ? chapters : new ArrayList<>();
            this.baseProgress = baseProgress != null ? baseProgress : new ReadingProgress("", 0, 0, "", false, 0);
            this.localProgress = localProgress != null ? localProgress : this.baseProgress;
            this.remoteProgress = remoteProgress != null ? remoteProgress : this.baseProgress;
            this.progressDirty = progressDirty;
            this.annotationsDirty = annotationsDirty;
            this.lastSyncedAt = lastSyncedAt;
            this.cachedAt = cachedAt;
            this.supersededRemote = supersededRemote;
            this.supersededAt = supersededRemote != null ? supersededAt : 0L;
            this.remoteReadingSec = Math.max(0L, remoteReadingSec);
            this.lastOpenedAt = Math.max(0L, lastOpenedAt);
        }

        public String currentChapterTitle() {
            ReadingProgress p = localProgress != null ? localProgress : baseProgress;
            if (chapters == null || chapters.isEmpty() || p == null) return "";
            int idx = Math.max(0, Math.min(chapters.size() - 1, p.chapterIndex));
            return chapters.get(idx).title;
        }

        public JSONObject toJson() throws JSONException {
            JSONObject o = new JSONObject();
            o.put("bookId", bookId);
            o.put("name", name);
            o.put("author", author);
            o.put("format", format);
            o.put("fileName", fileName);
            o.put("fileSize", fileSize);
            o.put("fileEtag", fileEtag);
            o.put("hasCover", hasCover);
            JSONArray arr = new JSONArray();
            for (ChapterEntry ch : chapters) arr.put(ch.toJson());
            o.put("chapters", arr);
            if (shelfStamp.at > 0) {
                o.put("baseShelfAt", shelfStamp.at);
                o.put("baseShelfPct", shelfStamp.percent);
            }
            o.put("baseProgress", baseProgress.toJson());
            o.put("localProgress", localProgress.toJson());
            o.put("remoteProgress", remoteProgress.toJson());
            o.put("progressDirty", progressDirty);
            o.put("annotationsDirty", annotationsDirty);
            o.put("lastSyncedAt", lastSyncedAt);
            o.put("cachedAt", cachedAt);
            if (supersededRemote != null) {
                o.put("supersededRemote", supersededRemote.toJson());
                o.put("supersededAt", supersededAt);
            }
            if (remoteReadingSec > 0) {
                o.put("remoteReadingSec", remoteReadingSec);
            }
            if (lastOpenedAt > 0) {
                o.put("lastOpenedAt", lastOpenedAt);
            }
            return o;
        }

        public static CachedBookMeta fromJson(JSONObject o) {
            if (o == null) return null;
            List<ChapterEntry> chs = new ArrayList<>();
            JSONArray arr = o.optJSONArray("chapters");
            if (arr != null) {
                for (int i = 0; i < arr.length(); i++) {
                    chs.add(ChapterEntry.fromJson(arr.optJSONObject(i), i));
                }
            }
            JSONObject srObj = o.optJSONObject("supersededRemote");
            ReadingProgress sr = srObj != null ? ReadingProgress.fromJson(srObj) : null;
            long srAt = sr != null ? o.optLong("supersededAt", 0) : 0L;
            return new CachedBookMeta(
                    o.optString("bookId", ""),
                    o.optString("name", ""),
                    o.optString("author", ""),
                    o.optString("format", "txt"),
                    o.optString("fileName", ""),
                    o.optLong("fileSize", 0),
                    o.optString("fileEtag", ""),
                    o.optBoolean("hasCover", false),
                    chs,
                    ReadingProgress.fromJson(o.optJSONObject("baseProgress")),
                    ReadingProgress.fromJson(o.optJSONObject("localProgress")),
                    ReadingProgress.fromJson(o.optJSONObject("remoteProgress")),
                    o.optBoolean("progressDirty", false),
                    o.optBoolean("annotationsDirty", false),
                    o.optLong("lastSyncedAt", 0),
                    o.optLong("cachedAt", 0),
                    sr,
                    srAt,
                    o.optLong("remoteReadingSec", 0),
                    o.optLong("lastOpenedAt", 0),
                    new ShelfProgress.Stamp(o.optLong("baseShelfAt"), o.optInt("baseShelfPct", -1))
            );
        }
    }

    public static final class SyncConflict {
        public final String bookId;
        public final String bookName;
        public final ReadingProgress localProgress;
        public final ReadingProgress remoteProgress;
        public final String localChapterTitle;
        public final String remoteChapterTitle;
        public final int localPct;
        public final int remotePct;
        public final int localChapterPct;
        public final int remoteChapterPct;

        public SyncConflict(
                String bookId, String bookName,
                ReadingProgress localProgress, ReadingProgress remoteProgress,
                String localChapterTitle, String remoteChapterTitle,
                int localPct, int remotePct
        ) {
            this(bookId, bookName, localProgress, remoteProgress, localChapterTitle, remoteChapterTitle, localPct, remotePct, -1, -1);
        }

        public SyncConflict(
                String bookId, String bookName,
                ReadingProgress localProgress, ReadingProgress remoteProgress,
                String localChapterTitle, String remoteChapterTitle,
                int localPct, int remotePct,
                int localChapterPct, int remoteChapterPct
        ) {
            this.bookId = bookId;
            this.bookName = bookName;
            this.localProgress = localProgress;
            this.remoteProgress = remoteProgress;
            this.localChapterTitle = localChapterTitle != null ? localChapterTitle : "";
            this.remoteChapterTitle = remoteChapterTitle != null ? remoteChapterTitle : "";
            this.localPct = localPct;
            this.remotePct = remotePct;
            this.localChapterPct = localChapterPct;
            this.remoteChapterPct = remoteChapterPct;
        }
    }

    public static final class SyncResult {
        public final boolean ok;
        public final boolean legadoRunning;
        public final boolean needsAuth;
        public final SyncConflict conflict;
        public final String message;
        public final long readingTimeDeltaSec;
        public final boolean unreachable;
        JSONObject dualConflict;
        boolean dual, lanConnected, lanPending, davComplete, pending, partial, cloudConnectionFailed;

        public boolean needsAttention() { return dual && (!ok || partial || dualConflict!=null); }

        public SyncResult(boolean ok, boolean legadoRunning, boolean needsAuth, SyncConflict conflict, String message, long readingTimeDeltaSec) {
            this(ok, legadoRunning, needsAuth, conflict, message, readingTimeDeltaSec, false);
        }

        public SyncResult(boolean ok, boolean legadoRunning, boolean needsAuth, SyncConflict conflict, String message, long readingTimeDeltaSec, boolean unreachable) {
            this.ok = ok;
            this.legadoRunning = legadoRunning;
            this.needsAuth = needsAuth;
            this.conflict = conflict;
            this.message = message != null ? message : "";
            this.readingTimeDeltaSec = readingTimeDeltaSec;
            this.unreachable = unreachable;
        }
    }
}
