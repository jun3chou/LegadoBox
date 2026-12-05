package com.kindledrop.app.model

import android.net.Uri

enum class DetectedAction(val label: String) {
    BOOKS("电子书传书"),
    SOURCES("导入书源"),
    UPDATE("更新开源阅读")
}

data class KindleDevice(
    val host: String,
    val port: Int,
    val deviceName: String,
    val version: String,
    val legadoVersion: String,
    val legadoRunning: Boolean,
    val freeBytes: Long,
    val totalBytes: Long,
    val mode: String,
    val idleTimeoutSec: Long,
    val idleRemainingSec: Long,
    val backups: List<String> = emptyList(),
    val sourcesCount: Int = 0
)

data class UploadResult(
    val ok: Boolean,
    val target: String,
    val fileName: String,
    val size: Long,
    val error: String? = null
)

data class SourcesUploadResult(
    val ok: Boolean,
    val mode: String,
    val added: Int,
    val updated: Int,
    val total: Int,
    val size: Long,
    val error: String? = null
)

data class UpdateResult(
    val ok: Boolean,
    val oldVersion: String,
    val newVersion: String,
    val backupName: String,
    val filesUpdated: Int,
    val preserved: List<String>,
    val message: String,
    val error: String? = null
)

data class RollbackResult(
    val ok: Boolean,
    val restoredVersion: String,
    val backupName: String,
    val message: String,
    val error: String? = null
)

data class SharedFileItem(
    val uri: Uri,
    val fileName: String,
    val sizeBytes: Long,
    val detectedAction: DetectedAction
)

data class TransferHistoryItem(
    val title: String,
    val detail: String,
    val isSuccess: Boolean
)
