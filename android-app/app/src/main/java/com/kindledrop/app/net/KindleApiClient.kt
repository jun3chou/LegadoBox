package com.kindledrop.app.net

import com.kindledrop.app.model.KindleDevice
import com.kindledrop.app.model.RollbackResult
import com.kindledrop.app.model.SourcesUploadResult
import com.kindledrop.app.model.UpdateResult
import com.kindledrop.app.model.UploadResult
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONArray
import org.json.JSONObject
import java.io.BufferedOutputStream
import java.io.InputStream
import java.net.HttpURLConnection
import java.net.URL
import java.net.URLEncoder

object KindleApiClient {
    private const val CONNECT_TIMEOUT_MS = 5000
    private const val READ_TIMEOUT_MS = 180000

    suspend fun fetchStatus(host: String, port: Int, passive: Boolean = false): KindleDevice =
        withContext(Dispatchers.IO) {
            val suffix = if (passive) "?passive=1" else ""
            val conn = openConn("http://$host:$port/api/status$suffix", "GET")
            try {
                val (code, body) = readResponse(conn)
                val obj = JSONObject(body)
                if (code !in 200..299 || !obj.optBoolean("ok", true)) {
                    throw IllegalStateException(obj.optString("error", "状态查询失败 ($code)"))
                }
                val backups = mutableListOf<String>()
                val bArr = obj.optJSONArray("backups") ?: JSONArray()
                for (i in 0 until bArr.length()) {
                    backups.add(bArr.optString(i))
                }
                KindleDevice(
                    host = host,
                    port = obj.optInt("port", port),
                    deviceName = obj.optString("deviceName", "Kindle"),
                    version = obj.optString("version", ""),
                    legadoVersion = obj.optString("legadoVersion", ""),
                    legadoRunning = obj.optBoolean("legadoRunning", false),
                    freeBytes = obj.optLong("freeBytes", 0L),
                    totalBytes = obj.optLong("totalBytes", 0L),
                    mode = obj.optString("mode", "manual"),
                    idleTimeoutSec = obj.optLong("idleTimeoutSec", 0L),
                    idleRemainingSec = obj.optLong("idleRemainingSec", 0L),
                    backups = backups,
                    sourcesCount = obj.optInt("sourcesCount", 0)
                )
            } finally {
                conn.disconnect()
            }
        }

    suspend fun uploadBook(
        host: String,
        port: Int,
        target: String,
        fileName: String,
        inputStream: InputStream,
        totalBytes: Long,
        onProgress: (Long, Long) -> Unit
    ): UploadResult = withContext(Dispatchers.IO) {
        val encTarget = URLEncoder.encode(target, "UTF-8")
        val (code, body) = postMultipartStream(
            "http://$host:$port/api/books?target=$encTarget",
            fileName,
            inputStream,
            totalBytes,
            onProgress
        )
        val obj = parseJsonSafe(body)
        if (code in 200..299 && obj.optBoolean("ok", false)) {
            UploadResult(
                ok = true,
                target = obj.optString("target", target),
                fileName = obj.optString("fileName", fileName),
                size = obj.optLong("size", totalBytes)
            )
        } else {
            UploadResult(
                ok = false,
                target = target,
                fileName = fileName,
                size = 0L,
                error = obj.optString("error", "上传失败 ($code)")
            )
        }
    }

    suspend fun uploadSources(
        host: String,
        port: Int,
        mode: String,
        fileName: String,
        inputStream: InputStream,
        totalBytes: Long
    ): SourcesUploadResult = withContext(Dispatchers.IO) {
        val encMode = URLEncoder.encode(mode, "UTF-8")
        val (code, body) = postMultipartStream(
            "http://$host:$port/api/sources?mode=$encMode",
            fileName,
            inputStream,
            totalBytes
        ) { _, _ -> }
        val obj = parseJsonSafe(body)
        if (code in 200..299 && obj.optBoolean("ok", false)) {
            SourcesUploadResult(
                ok = true,
                mode = obj.optString("mode", mode),
                added = obj.optInt("added", 0),
                updated = obj.optInt("updated", 0),
                total = obj.optInt("total", 0),
                size = obj.optLong("size", 0L)
            )
        } else {
            SourcesUploadResult(
                ok = false,
                mode = mode,
                added = 0,
                updated = 0,
                total = 0,
                size = 0L,
                error = obj.optString("error", "导入失败 ($code)")
            )
        }
    }

    suspend fun uploadUpdate(
        host: String,
        port: Int,
        fileName: String,
        inputStream: InputStream,
        totalBytes: Long,
        onProgress: (Long, Long) -> Unit
    ): UpdateResult = withContext(Dispatchers.IO) {
        val (code, body) = postMultipartStream(
            "http://$host:$port/api/update",
            fileName,
            inputStream,
            totalBytes,
            onProgress
        )
        val obj = parseJsonSafe(body)
        if (code in 200..299 && obj.optBoolean("ok", false)) {
            val preserved = mutableListOf<String>()
            val pArr = obj.optJSONArray("preserved") ?: JSONArray()
            for (i in 0 until pArr.length()) {
                preserved.add(pArr.optString(i))
            }
            UpdateResult(
                ok = true,
                oldVersion = obj.optString("oldVersion", ""),
                newVersion = obj.optString("newVersion", ""),
                backupName = obj.optString("backupName", ""),
                filesUpdated = obj.optInt("filesUpdated", 0),
                preserved = preserved,
                message = obj.optString("message", "更新成功")
            )
        } else {
            UpdateResult(
                ok = false,
                oldVersion = "",
                newVersion = "",
                backupName = "",
                filesUpdated = 0,
                preserved = emptyList(),
                message = "",
                error = obj.optString("error", "更新失败 ($code)")
            )
        }
    }

    suspend fun rollback(host: String, port: Int, backupName: String? = null): RollbackResult =
        withContext(Dispatchers.IO) {
            val q = if (!backupName.isNullOrBlank()) "?backup=" + URLEncoder.encode(backupName, "UTF-8") else ""
            val conn = openConn("http://$host:$port/api/rollback$q", "POST")
            conn.doOutput = true
            try {
                conn.outputStream.close()
                val (code, body) = readResponse(conn)
                val obj = parseJsonSafe(body)
                if (code in 200..299 && obj.optBoolean("ok", false)) {
                    RollbackResult(
                        ok = true,
                        restoredVersion = obj.optString("restoredVersion", ""),
                        backupName = obj.optString("backupName", ""),
                        message = obj.optString("message", "回退成功")
                    )
                } else {
                    RollbackResult(
                        ok = false,
                        restoredVersion = "",
                        backupName = "",
                        message = "",
                        error = obj.optString("error", "回退失败 ($code)")
                    )
                }
            } finally {
                conn.disconnect()
            }
        }

    suspend fun shutdown(host: String, port: Int): Boolean = withContext(Dispatchers.IO) {
        val conn = openConn("http://$host:$port/api/shutdown", "POST")
        conn.doOutput = true
        try {
            conn.outputStream.close()
            val (code, _) = readResponse(conn)
            code in 200..299
        } catch (_: Exception) {
            false
        } finally {
            conn.disconnect()
        }
    }

    private fun postMultipartStream(
        urlStr: String,
        fileName: String,
        inputStream: InputStream,
        totalBytes: Long,
        onProgress: (Long, Long) -> Unit
    ): Pair<Int, String> {
        val boundary = "----KindleDropBoundary" + System.currentTimeMillis()
        val safeName = fileName.replace("\"", "_").replace("\r", "").replace("\n", "")
        val header = buildString {
            append("--").append(boundary).append("\r\n")
            append("Content-Disposition: form-data; name=\"file\"; filename=\"").append(safeName).append("\"\r\n")
            append("Content-Type: application/octet-stream\r\n\r\n")
        }.toByteArray(Charsets.UTF_8)
        val footer = "\r\n--$boundary--\r\n".toByteArray(Charsets.UTF_8)

        val conn = openConn(urlStr, "POST")
        conn.doOutput = true
        conn.setRequestProperty("Content-Type", "multipart/form-data; boundary=$boundary")
        conn.setChunkedStreamingMode(64 * 1024)

        try {
            BufferedOutputStream(conn.outputStream, 64 * 1024).use { out ->
                out.write(header)
                val buf = ByteArray(64 * 1024)
                var sent = 0L
                var lastReport = 0L
                while (true) {
                    val read = inputStream.read(buf)
                    if (read <= 0) break
                    out.write(buf, 0, read)
                    sent += read
                    val now = System.currentTimeMillis()
                    if (now - lastReport >= 120 || (totalBytes > 0 && sent >= totalBytes)) {
                        lastReport = now
                        onProgress(sent, totalBytes)
                    }
                }
                out.write(footer)
                out.flush()
            }
            return readResponse(conn)
        } finally {
            conn.disconnect()
        }
    }

    private fun openConn(urlStr: String, method: String): HttpURLConnection {
        return (URL(urlStr).openConnection() as HttpURLConnection).apply {
            requestMethod = method
            connectTimeout = CONNECT_TIMEOUT_MS
            readTimeout = READ_TIMEOUT_MS
            useCaches = false
        }
    }

    private fun readResponse(conn: HttpURLConnection): Pair<Int, String> {
        val code = conn.responseCode
        val stream = if (code in 200..299) conn.inputStream else conn.errorStream
        val text = stream?.bufferedReader(Charsets.UTF_8)?.use { it.readText() } ?: ""
        return code to text
    }

    private fun parseJsonSafe(raw: String): JSONObject {
        return runCatching { JSONObject(raw) }.getOrElse { JSONObject() }
    }
}
