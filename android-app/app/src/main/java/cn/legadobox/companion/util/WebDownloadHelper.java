package cn.legadobox.companion.util;

import java.io.UnsupportedEncodingException;
import java.net.URLDecoder;
import java.nio.charset.StandardCharsets;
import java.text.SimpleDateFormat;
import java.util.Base64;
import java.util.Date;
import java.util.Locale;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

public final class WebDownloadHelper {
    private static final Pattern FILENAME_STAR_PATTERN =
            Pattern.compile("filename\\*\\s*=\\s*(?:UTF-8''|utf-8'')([^;]+)");
    private static final Pattern FILENAME_QUOTED_PATTERN =
            Pattern.compile("filename\\s*=\\s*\"([^\"]+)\"", Pattern.CASE_INSENSITIVE);
    private static final Pattern FILENAME_PLAIN_PATTERN =
            Pattern.compile("filename\\s*=\\s*([^;\\s]+)", Pattern.CASE_INSENSITIVE);

    private WebDownloadHelper() {}

    public static final class DecodedDataUrl {
        public final String mimeType;
        public final byte[] bytes;

        public DecodedDataUrl(String mimeType, byte[] bytes) {
            this.mimeType = mimeType;
            this.bytes = bytes;
        }
    }

    public static String extractFileName(String url, String contentDisposition, String mimeType) {
        String name = "";
        if (contentDisposition != null && !contentDisposition.trim().isEmpty()) {
            Matcher star = FILENAME_STAR_PATTERN.matcher(contentDisposition);
            if (star.find()) {
                name = urlDecodeQuiet(star.group(1));
            }
            if (name.isEmpty()) {
                Matcher quoted = FILENAME_QUOTED_PATTERN.matcher(contentDisposition);
                if (quoted.find()) {
                    name = quoted.group(1);
                }
            }
            if (name.isEmpty()) {
                Matcher plain = FILENAME_PLAIN_PATTERN.matcher(contentDisposition);
                if (plain.find()) {
                    name = plain.group(1);
                }
            }
        }

        if (name.isEmpty() && url != null) {
            String lower = url.trim().toLowerCase(Locale.ROOT);
            if (lower.startsWith("http://") || lower.startsWith("https://")) {
                String pathPart = url.trim();
                int qIdx = pathPart.indexOf('?');
                if (qIdx >= 0) pathPart = pathPart.substring(0, qIdx);
                int hashIdx = pathPart.indexOf('#');
                if (hashIdx >= 0) pathPart = pathPart.substring(0, hashIdx);
                int slash = pathPart.lastIndexOf('/');
                if (slash >= 0 && slash + 1 < pathPart.length()) {
                    name = urlDecodeQuiet(pathPart.substring(slash + 1));
                }
            }
        }

        name = sanitizeFileName(name);
        String ext = extensionForMime(mimeType);
        if (name.isEmpty()) {
            String ts = new SimpleDateFormat("yyyyMMddHHmmss", Locale.US).format(new Date());
            String lowerMime = mimeType != null ? mimeType.trim().toLowerCase(Locale.ROOT) : "";
            if ("image/png".equals(lowerMime)) {
                return "kindle-screenshot-" + ts + ".png";
            }
            if (lowerMime.startsWith("image/")) {
                return "legadobox-image-" + ts + (ext.isEmpty() ? ".png" : ext);
            }
            return "legadobox-download-" + ts + (ext.isEmpty() ? ".bin" : ext);
        }

        if (!name.contains(".") && !ext.isEmpty()) {
            name = name + ext;
        }
        return name;
    }

    public static boolean isImageDownload(String fileName, String mimeType) {
        String lowerMime = mimeType != null ? mimeType.trim().toLowerCase(Locale.ROOT) : "";
        if (lowerMime.startsWith("image/")) {
            return true;
        }
        String lowerName = fileName != null ? fileName.trim().toLowerCase(Locale.ROOT) : "";
        return lowerName.endsWith(".png")
                || lowerName.endsWith(".jpg")
                || lowerName.endsWith(".jpeg")
                || lowerName.endsWith(".webp")
                || lowerName.endsWith(".gif");
    }

    public static String normalizeMimeType(String fileName, String mimeType) {
        String raw = mimeType != null ? mimeType.trim() : "";
        int semi = raw.indexOf(';');
        if (semi >= 0) {
            raw = raw.substring(0, semi).trim();
        }
        if (!raw.isEmpty() && !"application/octet-stream".equalsIgnoreCase(raw)) {
            return raw.toLowerCase(Locale.ROOT);
        }
        String lowerName = fileName != null ? fileName.trim().toLowerCase(Locale.ROOT) : "";
        if (lowerName.endsWith(".png")) return "image/png";
        if (lowerName.endsWith(".jpg") || lowerName.endsWith(".jpeg")) return "image/jpeg";
        if (lowerName.endsWith(".webp")) return "image/webp";
        if (lowerName.endsWith(".json")) return "application/json";
        if (lowerName.endsWith(".md")) return "text/markdown";
        if (lowerName.endsWith(".txt")) return "text/plain";
        if (lowerName.endsWith(".zip")) return "application/zip";
        if (lowerName.endsWith(".epub")) return "application/epub+zip";
        return raw.isEmpty() ? "application/octet-stream" : raw.toLowerCase(Locale.ROOT);
    }

    public static DecodedDataUrl decodeDataUrl(String dataUrl) {
        if (dataUrl == null) {
            throw new IllegalArgumentException("data URL is null");
        }
        String trimmed = dataUrl.trim();
        if (!trimmed.regionMatches(true, 0, "data:", 0, 5)) {
            throw new IllegalArgumentException("unsupported URI scheme");
        }
        int commaIdx = trimmed.indexOf(',');
        if (commaIdx < 0) {
            throw new IllegalArgumentException("malformed data URL");
        }
        String header = trimmed.substring(5, commaIdx);
        String payload = trimmed.substring(commaIdx + 1);
        if (payload.isEmpty()) {
            throw new IllegalArgumentException("empty data URL payload");
        }

        boolean isBase64 = false;
        String mime = "";
        if (!header.isEmpty()) {
            String[] parts = header.split(";");
            for (String p : parts) {
                String tok = p.trim();
                if ("base64".equalsIgnoreCase(tok)) {
                    isBase64 = true;
                } else if (mime.isEmpty() && tok.contains("/")) {
                    mime = tok.toLowerCase(Locale.ROOT);
                }
            }
        }
        if (mime.isEmpty()) {
            mime = "application/octet-stream";
        }

        byte[] decoded;
        if (isBase64) {
            decoded = Base64.getMimeDecoder().decode(payload);
        } else {
            String text = decodeUtf8(payload);
            decoded = text.getBytes(StandardCharsets.UTF_8);
        }
        if (decoded.length == 0) {
            throw new IllegalArgumentException("decoded download data is empty");
        }
        return new DecodedDataUrl(mime, decoded);
    }

    private static String sanitizeFileName(String raw) {
        if (raw == null) return "";
        String cleaned = raw.trim()
                .replaceAll("[\\\\/:*?\"<>|\\r\\n\\t]+", "_")
                .replaceAll("^\\.+", "");
        if (".".equals(cleaned) || "..".equals(cleaned)) {
            return "";
        }
        return cleaned;
    }

    private static String decodeUtf8(String raw) {
        try {
            // The Charset overload requires Android 13. UTF-8 is available on every supported API.
            return URLDecoder.decode(raw, StandardCharsets.UTF_8.name());
        } catch (UnsupportedEncodingException impossible) {
            throw new AssertionError(impossible);
        }
    }

    private static String urlDecodeQuiet(String raw) {
        if (raw == null) return "";
        try {
            return decodeUtf8(raw.trim());
        } catch (IllegalArgumentException ignored) {
            return raw.trim();
        }
    }

    private static String extensionForMime(String mimeType) {
        if (mimeType == null) return "";
        String lower = mimeType.trim().toLowerCase(Locale.ROOT);
        int semi = lower.indexOf(';');
        if (semi >= 0) lower = lower.substring(0, semi).trim();
        switch (lower) {
            case "image/png":
                return ".png";
            case "image/jpeg":
            case "image/jpg":
                return ".jpg";
            case "image/webp":
                return ".webp";
            case "application/json":
                return ".json";
            case "text/markdown":
                return ".md";
            case "text/plain":
                return ".txt";
            case "application/zip":
                return ".zip";
            case "application/epub+zip":
                return ".epub";
            default:
                return "";
        }
    }
}
