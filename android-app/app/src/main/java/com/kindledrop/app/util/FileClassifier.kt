package com.kindledrop.app.util

import com.kindledrop.app.model.DetectedAction
import java.util.Locale

object FileClassifier {
    fun classify(fileName: String, mimeType: String? = null): DetectedAction {
        val lower = fileName.trim().lowercase(Locale.ROOT)
        if (lower.startsWith("kindle-legado") && lower.endsWith(".zip")) {
            return DetectedAction.UPDATE
        }
        if (lower.endsWith(".zip")) {
            return DetectedAction.UPDATE
        }
        if (lower.endsWith(".json") || lower == "shuyuan" || lower.contains("书源") || lower.contains("sources")) {
            return DetectedAction.SOURCES
        }
        if (mimeType != null && mimeType.equals("application/json", ignoreCase = true)) {
            return DetectedAction.SOURCES
        }
        return DetectedAction.BOOKS
    }

    fun formatBytes(bytes: Long): String {
        if (bytes <= 0L) return "0 B"
        val units = arrayOf("B", "KB", "MB", "GB", "TB")
        var v = bytes.toDouble()
        var idx = 0
        while (v >= 1024.0 && idx < units.lastIndex) {
            v /= 1024.0
            idx++
        }
        return if (idx == 0) "$bytes B" else String.format(Locale.US, "%.1f %s", v, units[idx])
    }
}
