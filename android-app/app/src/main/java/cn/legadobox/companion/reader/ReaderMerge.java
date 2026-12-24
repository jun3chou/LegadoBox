package cn.legadobox.companion.reader;

import cn.legadobox.companion.reader.ReaderModels.*;
import java.io.IOException;
import java.util.*;
import org.json.*;
import static cn.legadobox.companion.reader.NativeReaderData.*;

/**
 * Pure three-way comparison. Each observer has an independent acknowledged version.
 * Re-run on the new ETag before committing anything to the phone.
 */
final class ReaderMerge {
    static final String LOCAL = "手机", LAN = "Kindle", CLOUD = "WebDAV";
    final JSONObject receipts;
    final String choice, url;
    final CachedBookMeta meta;
    final ReaderAnchors anchors;
    final List<ReaderAnnotation> local;
    final JSONObject lan;
    final JSONArray send = new JSONArray();
    final List<ReaderAnnotation> merged = new ArrayList<>();
    JSONObject conflict;
    ReadingProgress target;
    boolean push, changed, bindingVerified;

    ReaderMerge(JSONObject receipts, String choice, String url, CachedBookMeta meta, List<ReaderAnnotation> local,
            JSONObject lan, ReaderAnchors anchors) throws Exception {
        this.receipts = new JSONObject(receipts.toString());
        this.choice = choice;
        this.url = url;
        this.meta = meta;
        this.local = local;
        this.lan = lan;
        this.anchors = anchors;
        target = meta.localProgress;
    }

    static String location(ReadingProgress p) {
        return p.chapterIndex + ":" + p.offset + ":" + p.finished;
    }

    private static String description(ReadingProgress p) {
        return "第 " + (p.chapterIndex + 1) + " 章 · "
                + (p.finished                         ? "已读完"
                                : p.context.isEmpty() ? "位置 " + p.offset
                                                      : p.context);
    }

    private final class Versions {
        final String key;
        final JSONObject base;
        final Map<String, String> values = new LinkedHashMap<>();
        final Map<String, String> labels = new LinkedHashMap<>();
        final Set<String> changes = new LinkedHashSet<>();
        boolean bookmark;

        Versions(String key) throws Exception {
            this.key = key;
            base = child(receipts, key);
        }

        void consider(String origin, String version, String label, String fallback) {
            values.put(origin, version);
            labels.put(origin, label);
            String prior = base.optString(origin, fallback);
            if (!prior.equals(version)) {
                changes.add(version);
                // This route missed a previous update. Both its new value and
                // the phone branch descend from the older, shared position.
                if (!origin.equals(LOCAL) && base.has(LOCAL) && !prior.equals(base.optString(LOCAL))
                        && values.containsKey(LOCAL))
                    changes.add(values.get(LOCAL));
            }
        }

        String resolve(Map<String, ReadingProgress> positions) throws Exception {
            Set<String> distinct = new LinkedHashSet<>(values.values());
            String selected = null;
            if (distinct.size() == 1)
                selected = distinct.iterator().next();
            else if (changes.size() == 1)
                selected = changes.iterator().next();
            else if (changes.isEmpty() && values.containsKey(LOCAL))
                selected = values.get(LOCAL);
            else {
                String token = id(key + canonical(new JSONObject(values)));
                JSONArray options = new JSONArray();
                for (String origin : values.keySet()) {
                    String value = values.get(origin);
                    if (!distinct.remove(value)) continue;
                    String action = token + "-" + options.length();
                    JSONObject option = new JSONObject()
                            .put("source", origin)
                            .put("text", labels.get(origin))
                            .put("action", action);
                    // Display the same normalized positions used to resolve the conflict.
                    // Keep the choice token independent of display data.
                    ReadingProgress position = positions.get(value);
                    if (position != null) {
                        LocalBookEngine.ProgressEstimate estimate = anchors.estimate(position);
                        option.put("progress", position.toJson())
                                .put("bookPct", estimate.bookPct)
                                .put("chapterPct", estimate.chapterPct);
                    }
                    options.put(option);
                    if (action.equals(choice)) selected = value;
                }
                if (selected == null && conflict == null)
                    conflict = new JSONObject()
                                       .put("title", key.equals("position") ? "选择阅读位置"
                                               : bookmark ? "选择要保留的书签" : "选择要保留的笔记")
                                       .put("options", options);
            }
            if (selected != null)
                for (String origin : values.keySet()) base.put(origin, selected);
            return selected;
        }
    }

    private JSONObject book(JSONObject doc, boolean create) throws Exception {
        JSONObject books = doc.getJSONObject("books");
        if (!books.has(meta.bookId) && create) {
            books.put(meta.bookId,
                    new JSONObject()
                            .put("binding",
                                    new JSONObject()
                                            .put("source", "local-book")
                                            .put("bookUrl", url)
                                            .put("tocUrl", url))
                            .put("marks", new JSONObject()));
        }
        JSONObject b = books.getJSONObject(meta.bookId);
        JSONObject binding = b.getJSONObject("binding");
        if (!url.equals(binding.getString("bookUrl")) || !"local-book".equals(binding.getString("source"))
                || !url.equals(binding.optString("tocUrl", url)))
            throw new IOException("原书绑定不一致");
        return b;
    }

    void positions(JSONObject doc) throws Exception {
        JSONObject entry = doc == null ? null : book(doc, false);
        bindingVerified = entry != null;
        JSONObject positions = entry == null ? null : entry.getJSONObject("positions");
        ReadingProgress phone = anchors.position(meta.localProgress);
        if (phone.localOnly) return;
        Versions versions = new Versions("position");
        String initial = location(meta.baseProgress);
        // Migrate only the acknowledged coordinate of this exact text. Leave
        // unrelated advances on either route visible to conflict resolution.
        ReadingProgress base = anchors.position(meta.baseProgress);
        if (!location(base).equals(initial)) {
            for (String origin : Arrays.asList(LOCAL, LAN, CLOUD)) {
                if (initial.equals(versions.base.optString(origin))) versions.base.put(origin, location(base));
            }
            initial = location(base);
        }
        // Retain the initial LAN baseline even when the first sync is cloud-only.
        if (!versions.base.has(LAN)) versions.base.put(LAN, initial);
        if (!versions.base.has(CLOUD)) versions.base.put(CLOUD, initial);
        Map<String, ReadingProgress> candidates = new LinkedHashMap<>();
        versions.consider(LOCAL, location(phone), description(phone), initial);
        candidates.put(location(phone), phone);
        ReadingProgress kindle = null;
        if (lan != null) {
            kindle = ReadingProgress.fromJson(lan.getJSONObject("progress"));
            if (location(kindle).equals(versions.base.optString("normalized"))) {
                ReadingProgress prior = ReadingProgress.fromJson(versions.base.optJSONObject("sentPosition"));
                if (location(prior).equals(versions.base.optString(LAN))) kindle = prior;
            }
            kindle = anchors.position(kindle);
            versions.consider(LAN, location(kindle), description(kindle), initial);
            candidates.put(location(kindle), kindle);
        }
        Map<String, String> stored = new LinkedHashMap<>();
        Set<String> observed = new LinkedHashSet<>();
        if (positions != null) {
            for (String key : keys(positions)) {
                JSONObject value = positions.getJSONObject(key);
                if (!positionId(value).equals(key)) throw new IOException("无法识别云端位置");
                ReadingProgress remote = progress(url, value, meta.chapters.size());
                ReadingProgress normalized = anchors.position(remote);
                String where = location(normalized);
                // Keep the actual native document if present. Two offsets for
                // a uniquely located snippet count as one observed position.
                if (normalized == remote) stored.put(where, key);
                if (!observed.add(where)) continue;
                String origin = observed.size() == 1 ? CLOUD : CLOUD + " " + observed.size();
                versions.consider(origin, where, description(normalized), initial);
                candidates.put(where, normalized);
            }
            if (observed.size() > 1) versions.changes.addAll(observed);
            if (!versions.base.has(LOCAL) && !meta.progressDirty && !initial.equals("0:0:false")
                    && !observed.isEmpty() && !observed.contains(initial)) {
                // There is no trustworthy timestamp on an imported native position.
                versions.changes.add(initial);
            }
        }
        // A failed relocation can be echoed by both routes. Agreement on a
        // blank chapter start isn't evidence of an intentional rewind.
        if (versions.changes.size() == 1) {
            ReadingProgress changedPosition = candidates.get(versions.changes.iterator().next());
            if (changedPosition != null && changedPosition.emptyResetFrom(phone))
                versions.changes.add(location(phone));
        }
        String selected = versions.resolve(candidates);
        if (selected == null) return;
        target = candidates.get(selected);
        push = kindle != null && !target.samePosition(kindle);
        if (positions != null) {
            versions.base.put(CLOUD, selected);
            if (positions.length() != 1 || !stored.containsKey(selected)) {
                JSONObject value = stored.containsKey(selected) ? positions.getJSONObject(stored.get(selected))
                                                                : anchors.wirePosition(url, target);
                for (String k : keys(positions)) positions.remove(k);
                positions.put(positionId(value), value);
                changed = true;
            }
        }
    }

    private static String noteText(ReaderAnnotation a) {
        if (a == null || a.deleted) return "已删除";
        if ("bookmark".equals(a.kind)) return "书签 · " + (!a.quote.isEmpty() ? a.quote : a.after.isEmpty() ? "位置 " + a.start : a.after);
        return "“" + a.quote + "”" + (a.note.isEmpty() ? " · 仅划线" : "\n" + a.note);
    }

    private String version(ReaderAnnotation a) throws Exception {
        if (a == null || a.deleted) return "-";
        return id(canonical(mark(url, a), "chapter", "start", "end", "quote", "note"));
    }

    private String logical(ReaderAnnotation a) throws Exception {
        // Legacy LAN records can lack a nonce. Remember their stable text anchor
        // so that the first DAV round trip does not create a second highlight.
        JSONObject aliases = child(receipts, "aliases");
        String anchor = id(canonical(mark(url, a), "chapter", "start", "end", "quote"));
        String nonce = a.nonce.isEmpty() ? id("ann:" + a.id).substring(0, 32) : a.nonce;
        String key = aliases.optString(nonce, aliases.optString(anchor, nonce));
        aliases.put(anchor, key).put(nonce, key);
        return key;
    }

    private static boolean syncable(ReaderAnnotation a) {
        if ("bookmark".equals(a.kind))
            return a.start == a.end && !a.chapter.isEmpty();
        return !a.quote.isEmpty();
    }

    private Map<String, ReaderAnnotation> index(List<ReaderAnnotation> list) throws Exception {
        Map<String, ReaderAnnotation> result = new LinkedHashMap<>();
        for (ReaderAnnotation a : list) {
            if (!syncable(a)) continue;
            if (result.put(logical(a), a) != null) throw new IOException("存在同位置的多条标注，已保留原记录");
        }
        return result;
    }

    // A phone-rendered paragraph can start at a different byte offset than
    // the native document. A cached native anchor can also differ from BOTH
    // rendered offsets. Compare both against the same chapter, not just one.
    private ReaderAnnotation onCloudRange(ReaderAnnotation phone, ReaderAnnotation cloud, boolean knownRecord)
            throws Exception {
        if (phone == null || phone.deleted || phone.start == phone.end || cloud.start == cloud.end
                || (phone.start == cloud.start && phone.end == cloud.end)
                || !phone.quote.equals(cloud.quote) || phone.quote.isEmpty()
                || !chapter(url, phone.chapter).equals(chapter(url, cloud.chapter))) return phone;
        ReaderAnnotation located = anchors.mark(cloud);
        ReaderAnnotation localRange = anchors.mark(phone);
        if (located.start != localRange.start || located.end != localRange.end) {
            // The native reader also records uniqueness in its own document.
            // When our renderer cannot locate it, only reuse the *unchanged*
            // receipt of an unedited copy. Never authorize a new write this way.
            if (!knownRecord || phone.pending || !phone.note.equals(cloud.note) || !cloud.uniqueQuote
                    || cloud.document.isEmpty() || cloud.document.equals("0000000000000000")
                    || anchors.repeated(cloud)) return phone;
        }
        // Only coordinates are equivalent. Keep the local edit and its dirty
        // flag so independent changes to note text still require a choice.
        return ReaderAnnotation.fromJson(cloud.toJson().put("id", phone.id)
                .put("kind", phone.kind).put("updatedAt", phone.updatedAt)
                .put("note", phone.note).put("pending", phone.pending));
    }

    void notes(JSONObject doc) throws Exception {
        List<ReaderAnnotation> aligned = new ArrayList<>();
        for (ReaderAnnotation a : local) {
            // Existing native annotations carry their own document anchors.
            // Align edits and older mobile records before computing identity.
            aligned.add(a.pending || a.document.isEmpty() || a.document.equals("0000000000000000")
                    ? anchors.mark(a) : a);
        }
        Map<String, ReaderAnnotation> phone = index(aligned);
        for (ReaderAnnotation a : local)
            if (!syncable(a)) merged.add(a);
        Map<String, ReaderAnnotation> kindle = lan == null
                ? Collections.emptyMap()
                : index(ReaderSyncManager.parseAnnotations(lan.getJSONArray("annotations")));
        Map<String, Map<String, ReaderAnnotation>> remote = new LinkedHashMap<>();
        JSONObject marks = doc == null ? null : book(doc, true).getJSONObject("marks");
        if (marks != null)
            for (String k : keys(marks)) {
                if (marks.isNull(k)) continue;
                JSONObject record = marks.getJSONObject(k);
                // Native point marks carry an excerpt, just like highlights.
                boolean bookmark = record.optLong("start", -1) >= 0
                        && record.optLong("start") == record.optLong("end", -1);
                if (record.optString("chapter").isEmpty() || (!bookmark && record.optString("quote").isEmpty())) continue;
                if (!k.equals(id(canonical(record)))) throw new IOException("云端标注版本无法识别");
                JSONObject copy = new JSONObject(record.toString())
                                          .put("id", "dav_" + k)
                                          .put("pending", false)
                                          .put("kind", bookmark ? "bookmark" : record.optString("note").isEmpty() ? "highlight" : "note");
                ReaderAnnotation a = ReaderAnnotation.fromJson(copy);
                String key = logical(a);
                remote.computeIfAbsent(key, ignored -> new LinkedHashMap<>()).put(k, a);
            }
        Set<String> union = new LinkedHashSet<>(phone.keySet());
        union.addAll(kindle.keySet());
        union.addAll(remote.keySet());
        for (String key : union) {
            ReaderAnnotation p = phone.get(key), k = kindle.get(key);
            Map<String, ReaderAnnotation> candidates = remote.getOrDefault(key, Collections.emptyMap());
            Versions v = new Versions("mark:" + key);
            if (candidates.size() == 1) {
                Map.Entry<String, ReaderAnnotation> only = candidates.entrySet().iterator().next();
                p = onCloudRange(p, only.getValue(), only.getKey().equals(v.base.optString("record")));
            }
            ReaderAnnotation sample = p != null ? p : k != null ? k : candidates.values().iterator().next();
            v.bookmark = "bookmark".equals(sample.kind);
            String prev = v.base.optString("record");
            if (prev.isEmpty() && p != null) prev = id(canonical(mark(url, p)));
            boolean removed = marks != null && !prev.isEmpty() && marks.has(prev) && marks.isNull(prev);
            if (p != null) v.consider(LOCAL, version(p), noteText(p), p.pending || p.deleted ? "-" : version(p));
            if (lan != null && (k != null || v.base.has(LAN))) v.consider(LAN, version(k), noteText(k), "-");
            int number = 0;
            for (ReaderAnnotation candidate : candidates.values()) {
                String origin = ++number == 1 ? CLOUD : CLOUD + " " + number;
                v.consider(origin, version(candidate), noteText(candidate), "-");
            }
            if (candidates.size() > 1) v.changes.addAll(v.values.values());
            if (marks != null && candidates.isEmpty() && (removed || "-".equals(v.base.optString(CLOUD)))) {
                v.consider(CLOUD, "-", "已删除", removed ? "observed" : "-");
                // A disconnected peer may replay exactly the deleted record.
                if (k != null && marks.has(id(canonical(mark(url, k))))
                        && marks.isNull(id(canonical(mark(url, k))))) {
                    v.changes.remove(version(k));
                    v.changes.add("-");
                }
            }
            if (v.values.isEmpty()) continue;
            // Only a clean note in the original cache is evidence of a LAN baseline.
            // A later cloud-only pass must not turn a DAV receipt into a LAN receipt.
            if (!v.base.has(LOCAL) && !v.base.has(LAN) && lan == null && p != null && !p.pending)
                v.base.put(LAN, version(p));
            if (!v.base.has(LOCAL) && new HashSet<>(v.values.values()).size() > 1)
                v.changes.addAll(v.values.values());
            String selected = v.resolve(Collections.emptyMap());
            if (selected == null) {
                if (p != null) merged.add(p);
                continue;
            }
            String current = null;
            for (Map.Entry<String, ReaderAnnotation> item : candidates.entrySet()) {
                if (current == null || version(item.getValue()).equals(selected)) current = item.getKey();
            }
            ReaderAnnotation c = candidates.get(current);
            ReaderAnnotation winner = c != null && version(c).equals(selected) ? c
                    : k != null && version(k).equals(selected)                 ? k
                                                                               : p;
            boolean delete = selected.equals("-");
            if (delete) winner = p != null ? p : k != null ? k : c;
            if (winner == null) continue;
            JSONObject wire = mark(url, winner);
            if (c != null && !c.nonce.isEmpty()) wire.put("syncNonce", c.nonce);
            String androidId = p == null ? winner.id : p.id;
            JSONObject transfer = new JSONObject(wire.toString())
                                          .put("id", androidId)
                                          .put("deleted", delete)
                                          .put("pending", false)
                                          .put("kind", winner.kind)
                                          .put("updatedAt", winner.updatedAt);
            if (lan != null) {
                if (!version(k).equals(selected)) send.put(transfer);
                v.base.put(LAN, selected);
            }
            if (marks != null) {
                for (String duplicate : candidates.keySet()) {
                    if (!duplicate.equals(current)) {
                        marks.put(duplicate, JSONObject.NULL);
                        changed = true;
                    }
                }
                if (!version(c).equals(selected)) {
                    if (current != null) {
                        JSONObject original = marks.getJSONObject(current);
                        if (!delete) {
                            wire = new JSONObject(original.toString()).put("note", winner.note);
                            if (!version(ReaderAnnotation.fromJson(wire)).equals(selected)) {
                                if (!chapter(url,c.chapter).equals(chapter(url,winner.chapter)))
                                    throw new IOException("标注所在章节不同，已保留两个版本");
                                if (!c.quote.equals(winner.quote))
                                    throw new IOException("标注原文不同，已保留两个版本");
                                if (c.start == c.end || winner.start == winner.end)
                                    throw new IOException("书签位置不同，已保留两个版本");
                                // No identifiers, excerpts, coordinates or user content in diagnostics.
                                java.util.logging.Logger.getLogger("LBReader").warning("mark range mismatch: "
                                        + "edited=" + winner.pending + " source=" + (winner == k ? "lan" : "phone")
                                        + " known=" + current.equals(prev) + " unique=" + c.uniqueQuote
                                        + " sameDocument=" + c.document.equals(winner.document)
                                        + " sameContext=" + (c.before.equals(winner.before) && c.after.equals(winner.after))
                                        + " sameNonce=" + (!c.nonce.isEmpty() && c.nonce.equals(winner.nonce))
                                        + " candidates=" + candidates.size());
                                if (anchors.repeated(c))
                                    throw new IOException("划线原文在本章重复，已保留两个版本");
                                throw new IOException("本章未定位到划线原文，已保留两个版本");
                            }
                        }
                        marks.put(current, JSONObject.NULL);
                    }
                    if (!delete) {
                        current = id(canonical(wire));
                        if (marks.has(current) && marks.isNull(current)) {
                            // Recreating a previously deleted version needs a new identity.
                            wire.put("syncNonce", id("restore:" + current + ":" + prev).substring(0, 32));
                            transfer.put("syncNonce", wire.getString("syncNonce"));
                            current = id(canonical(wire));
                            if (marks.has(current)) throw new IOException("标注版本已删除");
                        }
                        marks.put(current, wire);
                    }
                    changed = true;
                }
                if (current != null) v.base.put("record", current);
                v.base.put(CLOUD, selected);
            }
            v.base.put(LOCAL, selected);
            if (!delete || lan == null || marks == null) merged.add(ReaderAnnotation.fromJson(transfer));
        }
        if (changed && marks != null) {
            int live = 0;
            for (String k : keys(marks)) if (!marks.isNull(k)) live++;
            if (live > 2048 || bytes(marks.toString()) > (4 << 20))
                throw new IOException("标注超过单书容量，已保留原件");
        }
    }
}
