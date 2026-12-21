package cn.legadobox.companion.reader;

import cn.legadobox.companion.reader.ReaderModels.CachedBookMeta;
import cn.legadobox.companion.reader.ReaderModels.ReadingProgress;
import java.io.File;
import java.util.LinkedHashMap;
import org.json.JSONObject;

/** Display only. Never use a percentage to reconstruct a reading position. */
final class ShelfProgress {
    final int percent, index, total;
    final String title;
    final boolean finished;

    private ShelfProgress(int percent, int index, int total, String title, boolean finished) {
        this.percent = percent;
        this.index = index;
        this.total = total;
        this.title = title;
        this.finished = finished;
    }

    static int percent(JSONObject book) {
        if (book == null) return -1;
        if (book.optBoolean("finished")) return 100;
        int value = book.optInt("progressPct", -1);
        return value >= 0 && value <= 100 ? value : -1;
    }

    // Stored with baseProgress. A push confirms a new position but does not return
    // its percentage. Keep the timestamp even then to supersede older snapshots.
    static final class Stamp {
        static final Stamp NONE = new Stamp(0, -1);
        final long at;
        final int percent;

        Stamp(long at, int percent) {
            this.at = at;
            this.percent = percent;
        }

        static Stamp observed(JSONObject book, long at) {
            return new Stamp(at, percent(book));
        }

        static Stamp synced(ReadingProgress result, ReadingProgress before, JSONObject book, long observedAt) {
            return result.samePosition(before) ? observed(book, observedAt)
                    : new Stamp(System.currentTimeMillis(), -1);
        }
    }

    // Rebuilding the shelf for a download or cover must not repeatedly unzip
    // the current chapter. Only retain a small number of file/position keys.
    private static final class Estimate {
        final long modified, length, offset, cachedAt;
        final int chapter, percent;
        final String etag;

        Estimate(File file, CachedBookMeta m) {
            modified = file.lastModified();
            length = file.length();
            cachedAt = m.cachedAt;
            etag = m.fileEtag;
            chapter = m.localProgress.chapterIndex;
            offset = m.localProgress.offset;
            percent = LocalBookEngine.computeWeightedProgress(file, m.format, m.chapters, m.localProgress).bookPct;
        }

        boolean matches(File file, CachedBookMeta m) {
            return modified == file.lastModified() && length == file.length() && cachedAt == m.cachedAt
                    && etag.equals(m.fileEtag) && chapter == m.localProgress.chapterIndex && offset == m.localProgress.offset;
        }
    }

    static final class Resolver {
        private final LinkedHashMap<File, Estimate> estimates = new LinkedHashMap<>(16, 0.75f, true);

        ShelfProgress resolve(File file, CachedBookMeta m, JSONObject book, long shelfAt) {
            ReadingProgress p = m.localProgress;
            int index = p.chapterIndex + 1, total = m.chapters.size();
            String title = m.currentChapterTitle();
            if (!m.progressDirty && !p.localOnly) {
                int pct = percent(book);
                if (pct >= 0 && shelfAt >= m.shelfStamp.at) {
                    int remoteIndex = book.optInt("chapterIndex", index);
                    String remoteTitle = book.optString("chapterTitle");
                    if (remoteTitle.isEmpty() && remoteIndex == index) remoteTitle = title;
                    return new ShelfProgress(pct, remoteIndex, book.optInt("chapterTotal", total),
                            remoteTitle, book.optBoolean("finished"));
                }
                if (m.shelfStamp.percent >= 0) {
                    return new ShelfProgress(m.shelfStamp.percent, index, total, title, p.finished);
                }
            }
            int pct = p.finished ? 100 : p.chapterIndex == 0 && p.offset == 0 ? 0
                    : Math.min(99, estimate(file, m));
            return new ShelfProgress(pct, index, total, title, p.finished);
        }

        private int estimate(File file, CachedBookMeta m) {
            synchronized (estimates) {
                Estimate hit = estimates.get(file);
                if (hit != null && hit.matches(file, m)) return hit.percent;
            }
            Estimate result = new Estimate(file, m);
            synchronized (estimates) {
                estimates.put(file, result);
                if (estimates.size() > 64) estimates.remove(estimates.keySet().iterator().next());
            }
            return result.percent;
        }
    }
}
