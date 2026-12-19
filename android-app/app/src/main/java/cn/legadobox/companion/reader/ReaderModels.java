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

        public ReadingProgress(String chapter, int chapterIndex, long offset, String context, boolean finished, long updatedAt) {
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

        public JSONObject toJson() throws JSONException {
            JSONObject o = new JSONObject();
            o.put("chapter", chapter);
            o.put("chapterIndex", chapterIndex);
            o.put("offset", offset);
            o.put("context", context);
            o.put("finished", finished);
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
                    o.optLong("updatedAt", 0)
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

        public ReaderAnnotation(String id, String kind, String chapter, String quote, String note, long start, long end, long updatedAt, boolean deleted) {
            this.id = id != null ? id : "";
            this.kind = kind != null && !kind.isEmpty() ? kind : "highlight";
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
            return o;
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
                    o.optBoolean("deleted", false)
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
        public final String fontFamily;
        public final String pageMode;
        public final boolean volumeTurn;
        public final boolean keepScreenOn;
        public final boolean firstLineIndent;
        public final String paperStyle;
        public final boolean tapLeftNext;

        public ReaderSettings(String theme, int fontSize, double lineHeight, int marginH, String fontFamily, String pageMode, boolean volumeTurn, boolean keepScreenOn) {
            this(theme, fontSize, lineHeight, marginH, fontFamily, pageMode, volumeTurn, keepScreenOn, true, "pure", false);
        }

        public ReaderSettings(String theme, int fontSize, double lineHeight, int marginH, String fontFamily, String pageMode, boolean volumeTurn, boolean keepScreenOn, boolean firstLineIndent, String paperStyle) {
            this(theme, fontSize, lineHeight, marginH, fontFamily, pageMode, volumeTurn, keepScreenOn, firstLineIndent, paperStyle, false);
        }

        public ReaderSettings(String theme, int fontSize, double lineHeight, int marginH, String fontFamily, String pageMode, boolean volumeTurn, boolean keepScreenOn, boolean firstLineIndent, String paperStyle, boolean tapLeftNext) {
            this.theme = theme != null && !theme.isEmpty() ? theme : "light";
            this.fontSize = Math.max(12, Math.min(32, fontSize));
            this.lineHeight = Math.max(1.2, Math.min(2.6, lineHeight));
            this.marginH = Math.max(10, Math.min(44, marginH));
            this.fontFamily = fontFamily != null && !fontFamily.isEmpty() ? fontFamily : "system-sans";
            this.pageMode = ("scroll".equals(pageMode) || "curl".equals(pageMode)) ? pageMode : "paged";
            this.volumeTurn = volumeTurn;
            this.keepScreenOn = keepScreenOn;
            this.firstLineIndent = firstLineIndent;
            this.paperStyle = ("paper".equals(paperStyle) || "linen".equals(paperStyle) || "mist".equals(paperStyle)) ? paperStyle : "pure";
            this.tapLeftNext = tapLeftNext;
        }

        public static ReaderSettings defaults() {
            return new ReaderSettings("light", 19, 1.82, 22, "system-sans", "paged", true, true, true, "pure", false);
        }

        public JSONObject toJson() throws JSONException {
            JSONObject o = new JSONObject();
            o.put("theme", theme);
            o.put("fontSize", fontSize);
            o.put("lineHeight", lineHeight);
            o.put("marginH", marginH);
            o.put("fontFamily", fontFamily);
            o.put("pageMode", pageMode);
            o.put("volumeTurn", volumeTurn);
            o.put("keepScreenOn", keepScreenOn);
            o.put("firstLineIndent", firstLineIndent);
            o.put("paperStyle", paperStyle);
            o.put("tapLeftNext", tapLeftNext);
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
                    o.optBoolean("tapLeftNext", false)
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

        public CachedBookMeta(
                String bookId, String name, String author, String format, String fileName,
                long fileSize, String fileEtag, boolean hasCover, List<ChapterEntry> chapters,
                ReadingProgress baseProgress, ReadingProgress localProgress, ReadingProgress remoteProgress,
                boolean progressDirty, boolean annotationsDirty, long lastSyncedAt, long cachedAt
        ) {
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
        }

        public int computeProgressPct() {
            ReadingProgress p = localProgress != null ? localProgress : baseProgress;
            if (p != null && p.finished) return 100;
            if (chapters == null || chapters.isEmpty() || p == null) return 0;
            int idx = Math.max(0, Math.min(chapters.size() - 1, p.chapterIndex));
            return Math.max(0, Math.min(100, ((idx + 1) * 100) / chapters.size()));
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
            o.put("baseProgress", baseProgress.toJson());
            o.put("localProgress", localProgress.toJson());
            o.put("remoteProgress", remoteProgress.toJson());
            o.put("progressDirty", progressDirty);
            o.put("annotationsDirty", annotationsDirty);
            o.put("lastSyncedAt", lastSyncedAt);
            o.put("cachedAt", cachedAt);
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
                    o.optLong("cachedAt", 0)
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

        public SyncConflict(
                String bookId, String bookName,
                ReadingProgress localProgress, ReadingProgress remoteProgress,
                String localChapterTitle, String remoteChapterTitle,
                int localPct, int remotePct
        ) {
            this.bookId = bookId;
            this.bookName = bookName;
            this.localProgress = localProgress;
            this.remoteProgress = remoteProgress;
            this.localChapterTitle = localChapterTitle != null ? localChapterTitle : "";
            this.remoteChapterTitle = remoteChapterTitle != null ? remoteChapterTitle : "";
            this.localPct = localPct;
            this.remotePct = remotePct;
        }
    }

    public static final class SyncResult {
        public final boolean ok;
        public final boolean legadoRunning;
        public final boolean needsAuth;
        public final SyncConflict conflict;
        public final String message;
        public final long readingTimeDeltaSec;

        public SyncResult(boolean ok, boolean legadoRunning, boolean needsAuth, SyncConflict conflict, String message, long readingTimeDeltaSec) {
            this.ok = ok;
            this.legadoRunning = legadoRunning;
            this.needsAuth = needsAuth;
            this.conflict = conflict;
            this.message = message != null ? message : "";
            this.readingTimeDeltaSec = readingTimeDeltaSec;
        }
    }
}
