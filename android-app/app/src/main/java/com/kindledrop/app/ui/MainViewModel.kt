package com.kindledrop.app.ui

import android.app.Application
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.provider.OpenableColumns
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import com.kindledrop.app.model.DetectedAction
import com.kindledrop.app.model.KindleDevice
import com.kindledrop.app.model.SharedFileItem
import com.kindledrop.app.model.TransferHistoryItem
import com.kindledrop.app.net.DiscoveryClient
import com.kindledrop.app.net.KindleApiClient
import com.kindledrop.app.util.FileClassifier
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.InputStream

data class MainUiState(
    val isScanning: Boolean = false,
    val devices: List<KindleDevice> = emptyList(),
    val selectedDevice: KindleDevice? = null,
    val connectionHint: String? = null,
    val bookTarget: String = "legado",
    val sourcesMode: String = "merge",
    val isBusy: Boolean = false,
    val busyLabel: String? = null,
    val progress: Float? = null,
    val statusBanner: String? = null,
    val statusIsError: Boolean = false,
    val history: List<TransferHistoryItem> = emptyList(),
    val sharedItems: List<SharedFileItem> = emptyList(),
    val sharedActionOverride: DetectedAction? = null
)

class MainViewModel(application: Application) : AndroidViewModel(application) {
    private val prefs = application.getSharedPreferences("kindledrop_prefs", Context.MODE_PRIVATE)

    private val _ui = MutableStateFlow(MainUiState())
    val ui: StateFlow<MainUiState> = _ui.asStateFlow()

    private var pollJob: Job? = null

    init {
        scanAndReconnect()
    }

    fun scanAndReconnect() {
        viewModelScope.launch {
            _ui.update { it.copy(isScanning = true, connectionHint = "正在局域网搜索 Kindle…") }
            val discovered = DiscoveryClient.discover(getApplication())
            if (discovered.isNotEmpty()) {
                val first = discovered.first()
                val detailed = runCatching {
                    KindleApiClient.fetchStatus(first.host, first.port, passive = true)
                }.getOrDefault(first)
                saveLastEndpoint(detailed.host, detailed.port)
                _ui.update {
                    it.copy(
                        isScanning = false,
                        devices = discovered,
                        selectedDevice = detailed,
                        connectionHint = null
                    )
                }
                startStatusPolling()
                return@launch
            }

            val lastHost = prefs.getString("last_host", null)
            val lastPort = prefs.getInt("last_port", 18951)
            if (!lastHost.isNullOrBlank()) {
                val cached = runCatching {
                    KindleApiClient.fetchStatus(lastHost, lastPort, passive = true)
                }.getOrNull()
                if (cached != null) {
                    _ui.update {
                        it.copy(
                            isScanning = false,
                            devices = listOf(cached),
                            selectedDevice = cached,
                            connectionHint = null
                        )
                    }
                    startStatusPolling()
                    return@launch
                }
            }

            _ui.update {
                it.copy(
                    isScanning = false,
                    devices = emptyList(),
                    selectedDevice = null,
                    connectionHint = "未发现 Kindle。请确认 Kindle 与手机在同一 Wi-Fi，并在 Kindle 上开启「传书更新助手」。"
                )
            }
        }
    }

    fun connectManual(hostInput: String, portInput: Int = 18951) {
        val host = hostInput.trim()
        if (host.isEmpty()) return
        viewModelScope.launch {
            _ui.update { it.copy(isScanning = true, connectionHint = "正在连接 $host:$portInput …") }
            val res = runCatching { KindleApiClient.fetchStatus(host, portInput, passive = false) }
            res.onSuccess { dev ->
                saveLastEndpoint(dev.host, dev.port)
                _ui.update {
                    it.copy(
                        isScanning = false,
                        devices = (listOf(dev) + it.devices).distinctBy { d -> "${d.host}:${d.port}" },
                        selectedDevice = dev,
                        connectionHint = null
                    )
                }
                startStatusPolling()
            }.onFailure { err ->
                _ui.update {
                    it.copy(
                        isScanning = false,
                        connectionHint = "连接 $host 失败：${err.message ?: "请检查 IP 和服务状态"}"
                    )
                }
            }
        }
    }

    fun selectDevice(device: KindleDevice) {
        viewModelScope.launch {
            val detailed = runCatching {
                KindleApiClient.fetchStatus(device.host, device.port, passive = true)
            }.getOrDefault(device)
            saveLastEndpoint(detailed.host, detailed.port)
            _ui.update { it.copy(selectedDevice = detailed, connectionHint = null) }
            startStatusPolling()
        }
    }

    fun setBookTarget(target: String) {
        _ui.update { it.copy(bookTarget = target) }
    }

    fun setSourcesMode(mode: String) {
        _ui.update { it.copy(sourcesMode = mode) }
    }

    fun setSharedActionOverride(action: DetectedAction) {
        _ui.update { it.copy(sharedActionOverride = action) }
    }

    fun clearSharedItems() {
        _ui.update { it.copy(sharedItems = emptyList(), sharedActionOverride = null) }
    }

    fun clearStatusBanner() {
        _ui.update { it.copy(statusBanner = null) }
    }

    fun handleIncomingIntent(intent: Intent?) {
        if (intent == null) return
        val action = intent.action ?: return
        val uris = when (action) {
            Intent.ACTION_SEND -> {
                @Suppress("DEPRECATION")
                val u = intent.getParcelableExtra<Uri>(Intent.EXTRA_STREAM)
                if (u != null) listOf(u) else emptyList()
            }
            Intent.ACTION_SEND_MULTIPLE -> {
                @Suppress("DEPRECATION")
                intent.getParcelableArrayListExtra<Uri>(Intent.EXTRA_STREAM) ?: emptyList()
            }
            else -> emptyList()
        }
        if (uris.isEmpty()) return

        viewModelScope.launch {
            val items = withContext(Dispatchers.IO) {
                uris.mapNotNull { resolveSharedItem(it, intent.type) }
            }
            if (items.isNotEmpty()) {
                val primaryAction = items.first().detectedAction
                _ui.update {
                    it.copy(
                        sharedItems = items,
                        sharedActionOverride = primaryAction
                    )
                }
            }
        }
    }

    fun sendSharedItems() {
        val state = _ui.value
        val items = state.sharedItems
        if (items.isEmpty()) return
        val action = state.sharedActionOverride ?: items.first().detectedAction
        val uris = items.map { it.uri }
        when (action) {
            DetectedAction.BOOKS -> uploadBooks(uris) { clearSharedItems() }
            DetectedAction.SOURCES -> uploadSources(uris.first()) { clearSharedItems() }
            DetectedAction.UPDATE -> uploadUpdate(uris.first()) { clearSharedItems() }
        }
    }

    fun uploadBooks(uris: List<Uri>, onFinished: (() -> Unit)? = null) {
        val dev = _ui.value.selectedDevice ?: run {
            showBanner("请先连接 Kindle", isError = true)
            return
        }
        if (uris.isEmpty()) return
        val target = _ui.value.bookTarget

        viewModelScope.launch {
            _ui.update { it.copy(isBusy = true, busyLabel = "准备上传书籍…", progress = 0f, statusBanner = null) }
            val succeeded = mutableListOf<String>()
            var failMsg: String? = null

            for ((idx, uri) in uris.withIndex()) {
                val info = withContext(Dispatchers.IO) { resolveSharedItem(uri, null) }
                if (info == null) {
                    failMsg = "无法读取第 ${idx + 1} 个文件"
                    break
                }
                _ui.update {
                    it.copy(busyLabel = "正在上传 (${idx + 1}/${uris.size}): ${info.fileName}", progress = 0f)
                }
                val result = withContext(Dispatchers.IO) {
                    openStream(uri).use { stream ->
                        KindleApiClient.uploadBook(
                            dev.host, dev.port, target, info.fileName, stream, info.sizeBytes
                        ) { sent, total ->
                            val frac = if (total > 0) (sent.toFloat() / total.toFloat()).coerceIn(0f, 1f) else null
                            _ui.update { st -> st.copy(progress = frac) }
                        }
                    }
                }
                if (result.ok) {
                    succeeded.add(result.fileName)
                    addHistory("传书成功", "${result.fileName} (${FileClassifier.formatBytes(result.size)})", true)
                } else {
                    failMsg = result.error ?: "上传失败"
                    addHistory("传书失败", "${info.fileName}: $failMsg", false)
                    break
                }
            }

            _ui.update { it.copy(isBusy = false, busyLabel = null, progress = null) }
            if (failMsg == null) {
                val targetLabel = if (target == "legado") "开源阅读书架" else "Kindle 原生书库"
                showBanner("已将 ${succeeded.size} 本书传至「$targetLabel」", isError = false)
                refreshSelectedStatus(passive = true)
                onFinished?.invoke()
            } else {
                showBanner(failMsg, isError = true)
            }
        }
    }

    fun uploadSources(uri: Uri, onFinished: (() -> Unit)? = null) {
        val dev = _ui.value.selectedDevice ?: run {
            showBanner("请先连接 Kindle", isError = true)
            return
        }
        val mode = _ui.value.sourcesMode
        viewModelScope.launch {
            val info = withContext(Dispatchers.IO) { resolveSharedItem(uri, null) }
            if (info == null) {
                showBanner("无法读取书源文件", isError = true)
                return@launch
            }
            _ui.update { it.copy(isBusy = true, busyLabel = "正在上传书源: ${info.fileName}", progress = null) }
            val result = runCatching {
                withContext(Dispatchers.IO) {
                    openStream(uri).use { stream ->
                        KindleApiClient.uploadSources(dev.host, dev.port, mode, info.fileName, stream, info.sizeBytes)
                    }
                }
            }.getOrElse {
                _ui.update { st -> st.copy(isBusy = false, busyLabel = null) }
                showBanner("上传书源失败: ${it.message}", isError = true)
                return@launch
            }
            _ui.update { it.copy(isBusy = false, busyLabel = null) }
            if (result.ok) {
                val msg = "已保存 sources.json（总计 ${result.total} 条，新增 ${result.added} 条，更新 ${result.updated} 条）。请在开源阅读「搜书」→「书源管理」→「导入书源」确认导入。"
                addHistory("书源已传", "共 ${result.total} 条 (新增 ${result.added}/更新 ${result.updated})", true)
                showBanner(msg, isError = false)
                refreshSelectedStatus(passive = true)
                onFinished?.invoke()
            } else {
                val err = result.error ?: "导入失败"
                addHistory("书源失败", err, false)
                showBanner(err, isError = true)
            }
        }
    }

    fun uploadUpdate(uri: Uri, onFinished: (() -> Unit)? = null) {
        val dev = _ui.value.selectedDevice ?: run {
            showBanner("请先连接 Kindle", isError = true)
            return
        }
        viewModelScope.launch {
            val info = withContext(Dispatchers.IO) { resolveSharedItem(uri, null) }
            if (info == null) {
                showBanner("无法读取安装包", isError = true)
                return@launch
            }
            _ui.update { it.copy(isBusy = true, busyLabel = "正在上传更新包并校验…", progress = 0f, statusBanner = null) }
            val result = runCatching {
                withContext(Dispatchers.IO) {
                    openStream(uri).use { stream ->
                        KindleApiClient.uploadUpdate(dev.host, dev.port, info.fileName, stream, info.sizeBytes) { sent, total ->
                            val frac = if (total > 0) (sent.toFloat() / total.toFloat()).coerceIn(0f, 1f) else null
                            _ui.update { st ->
                                val lbl = if (frac != null && frac >= 0.99f) "上传完成，Kindle 正在校验并替换文件…" else "正在上传更新包: ${info.fileName}"
                                st.copy(progress = frac, busyLabel = lbl)
                            }
                        }
                    }
                }
            }.getOrElse {
                _ui.update { st -> st.copy(isBusy = false, busyLabel = null, progress = null) }
                showBanner("更新失败: ${it.message}", isError = true)
                return@launch
            }
            _ui.update { it.copy(isBusy = false, busyLabel = null, progress = null) }
            if (result.ok) {
                val kept = if (result.preserved.isEmpty()) "无" else result.preserved.joinToString(", ")
                val msg = "更新成功：${result.oldVersion} → ${result.newVersion}\n已保留：$kept\n备份：${result.backupName}"
                addHistory("更新成功", "${result.oldVersion} → ${result.newVersion}", true)
                showBanner(msg, isError = false)
                refreshSelectedStatus(passive = true)
                onFinished?.invoke()
            } else {
                val err = result.error ?: "更新失败"
                addHistory("更新失败", err, false)
                showBanner(err, isError = true)
            }
        }
    }

    fun rollbackLatest() {
        val dev = _ui.value.selectedDevice ?: return
        viewModelScope.launch {
            _ui.update { it.copy(isBusy = true, busyLabel = "正在回退到上一版本…", progress = null) }
            val res = runCatching { KindleApiClient.rollback(dev.host, dev.port) }.getOrElse {
                _ui.update { st -> st.copy(isBusy = false, busyLabel = null) }
                showBanner("回退失败: ${it.message}", isError = true)
                return@launch
            }
            _ui.update { it.copy(isBusy = false, busyLabel = null) }
            if (res.ok) {
                addHistory("版本回退", res.message, true)
                showBanner(res.message, isError = false)
                refreshSelectedStatus(passive = true)
            } else {
                showBanner(res.error ?: "回退失败", isError = true)
            }
        }
    }

    fun shutdownRemote() {
        val dev = _ui.value.selectedDevice ?: return
        viewModelScope.launch {
            val ok = KindleApiClient.shutdown(dev.host, dev.port)
            if (ok) {
                pollJob?.cancel()
                _ui.update {
                    it.copy(
                        selectedDevice = null,
                        devices = emptyList(),
                        connectionHint = "Kindle 服务已关闭。",
                        statusBanner = "已通知 Kindle 关闭服务并释放防火墙端口",
                        statusIsError = false
                    )
                }
            } else {
                showBanner("关闭请求失败，Kindle 可能已离线", isError = true)
            }
        }
    }

    private fun startStatusPolling() {
        pollJob?.cancel()
        pollJob = viewModelScope.launch {
            while (isActive) {
                delay(5000)
                refreshSelectedStatus(passive = true)
            }
        }
    }

    private suspend fun refreshSelectedStatus(passive: Boolean) {
        val dev = _ui.value.selectedDevice ?: return
        val updated = runCatching { KindleApiClient.fetchStatus(dev.host, dev.port, passive) }.getOrNull()
        if (updated != null) {
            _ui.update { it.copy(selectedDevice = updated) }
        }
    }

    private fun resolveSharedItem(uri: Uri, fallbackMime: String?): SharedFileItem? {
        val cr = getApplication<Application>().contentResolver
        var name = ""
        var size = -1L
        runCatching {
            cr.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME, OpenableColumns.SIZE), null, null, null)?.use { c ->
                if (c.moveToFirst()) {
                    val ni = c.getColumnIndex(OpenableColumns.DISPLAY_NAME)
                    val si = c.getColumnIndex(OpenableColumns.SIZE)
                    if (ni >= 0) name = c.getString(ni) ?: ""
                    if (si >= 0 && !c.isNull(si)) size = c.getLong(si)
                }
            }
        }
        if (name.isBlank()) {
            name = uri.lastPathSegment?.substringAfterLast('/') ?: "file"
        }
        val mime = cr.getType(uri) ?: fallbackMime
        val action = FileClassifier.classify(name, mime)
        return SharedFileItem(uri = uri, fileName = name, sizeBytes = size, detectedAction = action)
    }

    private fun openStream(uri: Uri): InputStream {
        return getApplication<Application>().contentResolver.openInputStream(uri)
            ?: throw IllegalStateException("无法打开文件流")
    }

    private fun saveLastEndpoint(host: String, port: Int) {
        prefs.edit().putString("last_host", host).putInt("last_port", port).apply()
    }

    private fun showBanner(msg: String, isError: Boolean) {
        _ui.update { it.copy(statusBanner = msg, statusIsError = isError) }
    }

    private fun addHistory(title: String, detail: String, ok: Boolean) {
        _ui.update {
            it.copy(history = (listOf(TransferHistoryItem(title, detail, ok)) + it.history).take(10))
        }
    }
}
