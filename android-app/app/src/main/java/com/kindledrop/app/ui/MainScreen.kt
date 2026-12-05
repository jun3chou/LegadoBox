package com.kindledrop.app.ui

import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.CloudUpload
import androidx.compose.material.icons.filled.Edit
import androidx.compose.material.icons.filled.PowerSettingsNew
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Tab
import androidx.compose.material3.TabRow
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import com.kindledrop.app.model.DetectedAction
import com.kindledrop.app.model.KindleDevice
import com.kindledrop.app.util.FileClassifier

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun MainScreen(vm: MainViewModel) {
    val state by vm.ui.collectAsState()
    var selectedTab by remember { mutableIntStateOf(0) }
    var showManualDialog by remember { mutableStateOf(false) }
    var showRollbackDialog by remember { mutableStateOf(false) }
    var showShutdownDialog by remember { mutableStateOf(false) }

    val bookPicker = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.OpenMultipleDocuments()
    ) { uris ->
        if (uris.isNotEmpty()) vm.uploadBooks(uris)
    }

    val sourcePicker = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.OpenDocument()
    ) { uri ->
        if (uri != null) vm.uploadSources(uri)
    }

    val updatePicker = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.OpenDocument()
    ) { uri ->
        if (uri != null) vm.uploadUpdate(uri)
    }

    Scaffold(
        topBar = {
            TopAppBar(
                title = { Text("Kindle 传书更新助手") },
                actions = {
                    IconButton(onClick = { showManualDialog = true }) {
                        Icon(Icons.Default.Edit, contentDescription = "手动输入IP")
                    }
                    IconButton(onClick = { vm.scanAndReconnect() }, enabled = !state.isScanning) {
                        Icon(Icons.Default.Refresh, contentDescription = "重新搜索")
                    }
                }
            )
        }
    ) { padding ->
        Column(
            modifier = Modifier
                .padding(padding)
                .fillMaxSize()
                .verticalScroll(rememberScrollState())
                .padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp)
        ) {
            DeviceStatusCard(
                device = state.selectedDevice,
                devices = state.devices,
                isScanning = state.isScanning,
                connectionHint = state.connectionHint,
                onSelectDevice = { vm.selectDevice(it) },
                onScan = { vm.scanAndReconnect() },
                onShutdown = { showShutdownDialog = true }
            )

            if (state.isBusy) {
                Card(modifier = Modifier.fillMaxWidth()) {
                    Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        Text(state.busyLabel ?: "正在处理…", style = MaterialTheme.typography.bodyMedium)
                        val p = state.progress
                        if (p != null) {
                            LinearProgressIndicator(progress = { p }, modifier = Modifier.fillMaxWidth())
                            Text("${(p * 100).toInt()}%", style = MaterialTheme.typography.labelSmall)
                        } else {
                            LinearProgressIndicator(modifier = Modifier.fillMaxWidth())
                        }
                    }
                }
            }

            if (state.statusBanner != null) {
                val bg = if (state.statusIsError) Color(0xFFFDECEC) else Color(0xFFEAF7EE)
                val fg = if (state.statusIsError) Color(0xFFCF222E) else Color(0xFF1A7F37)
                Card(
                    modifier = Modifier.fillMaxWidth(),
                    colors = CardDefaults.cardColors(containerColor = bg)
                ) {
                    Row(
                        modifier = Modifier.padding(12.dp),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Text(
                            text = state.statusBanner ?: "",
                            color = fg,
                            style = MaterialTheme.typography.bodyMedium,
                            modifier = Modifier.weight(1f)
                        )
                        TextButton(onClick = { vm.clearStatusBanner() }) {
                            Text("知道了")
                        }
                    }
                }
            }

            if (state.sharedItems.isNotEmpty()) {
                val currentAction = state.sharedActionOverride ?: state.sharedItems.first().detectedAction
                Card(
                    modifier = Modifier.fillMaxWidth(),
                    colors = CardDefaults.cardColors(containerColor = Color(0xFFE8F1FF))
                ) {
                    Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        Text("收到系统分享文件 (${state.sharedItems.size} 个)", fontWeight = FontWeight.Bold)
                        state.sharedItems.take(4).forEach { item ->
                            Text(
                                "• ${item.fileName} (${FileClassifier.formatBytes(item.sizeBytes)})",
                                style = MaterialTheme.typography.bodySmall
                            )
                        }
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            DetectedAction.entries.forEach { act ->
                                FilterChip(
                                    selected = currentAction == act,
                                    onClick = { vm.setSharedActionOverride(act) },
                                    label = { Text(act.label) }
                                )
                            }
                        }
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            Button(
                                onClick = { vm.sendSharedItems() },
                                enabled = !state.isBusy && state.selectedDevice != null,
                                modifier = Modifier.weight(1f)
                            ) {
                                Text("立即发送到 Kindle")
                            }
                            OutlinedButton(onClick = { vm.clearSharedItems() }) {
                                Text("取消")
                            }
                        }
                    }
                }
            }

            val tabs = listOf("传书", "传书源", "更新阅读")
            TabRow(selectedTabIndex = selectedTab) {
                tabs.forEachIndexed { idx, title ->
                    Tab(
                        selected = selectedTab == idx,
                        onClick = { selectedTab = idx },
                        text = { Text(title) }
                    )
                }
            }

            when (selectedTab) {
                0 -> BooksTab(
                    target = state.bookTarget,
                    enabled = !state.isBusy && state.selectedDevice != null,
                    onTargetChange = { vm.setBookTarget(it) },
                    onPickBooks = { bookPicker.launch(arrayOf("*/*")) }
                )
                1 -> SourcesTab(
                    mode = state.sourcesMode,
                    sourcesCount = state.selectedDevice?.sourcesCount ?: 0,
                    enabled = !state.isBusy && state.selectedDevice != null,
                    onModeChange = { vm.setSourcesMode(it) },
                    onPickSources = { sourcePicker.launch(arrayOf("*/*")) }
                )
                2 -> UpdateTab(
                    device = state.selectedDevice,
                    enabled = !state.isBusy && state.selectedDevice != null,
                    onPickUpdate = { updatePicker.launch(arrayOf("application/zip", "application/octet-stream", "*/*")) },
                    onRollbackClick = { showRollbackDialog = true }
                )
            }

            if (state.history.isNotEmpty()) {
                Card(modifier = Modifier.fillMaxWidth()) {
                    Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        Text("最近操作记录", fontWeight = FontWeight.SemiBold)
                        state.history.forEach { item ->
                            val color = if (item.isSuccess) Color(0xFF1A7F37) else Color(0xFFCF222E)
                            Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                                Text(item.title, color = color, style = MaterialTheme.typography.bodySmall, fontWeight = FontWeight.Medium)
                                Spacer(Modifier.width(8.dp))
                                Text(item.detail, style = MaterialTheme.typography.bodySmall)
                            }
                        }
                    }
                }
            }
        }
    }

    if (showManualDialog) {
        var ipText by remember { mutableStateOf(state.selectedDevice?.host ?: "192.168.31.150") }
        AlertDialog(
            onDismissRequest = { showManualDialog = false },
            title = { Text("手动输入 Kindle IP") },
            text = {
                OutlinedTextField(
                    value = ipText,
                    onValueChange = { ipText = it },
                    label = { Text("IP 地址（端口默认 18951）") },
                    singleLine = true
                )
            },
            confirmButton = {
                Button(onClick = {
                    showManualDialog = false
                    vm.connectManual(ipText)
                }) { Text("连接") }
            },
            dismissButton = {
                TextButton(onClick = { showManualDialog = false }) { Text("取消") }
            }
        )
    }

    if (showRollbackDialog) {
        AlertDialog(
            onDismissRequest = { showRollbackDialog = false },
            title = { Text("确认回退版本") },
            text = { Text("将恢复最近一次更新前备份的开源阅读程序与启动入口（你的书架和书源会保留）。确定继续吗？") },
            confirmButton = {
                Button(onClick = {
                    showRollbackDialog = false
                    vm.rollbackLatest()
                }) { Text("确认回退") }
            },
            dismissButton = {
                TextButton(onClick = { showRollbackDialog = false }) { Text("取消") }
            }
        )
    }

    if (showShutdownDialog) {
        AlertDialog(
            onDismissRequest = { showShutdownDialog = false },
            title = { Text("关闭 Kindle 服务") },
            text = { Text("关闭后手机将无法继续传输，需要重新在 Kindle 上点击开启。确定关闭吗？") },
            confirmButton = {
                Button(
                    onClick = {
                        showShutdownDialog = false
                        vm.shutdownRemote()
                    },
                    colors = ButtonDefaults.buttonColors(containerColor = Color(0xFFCF222E))
                ) { Text("关闭") }
            },
            dismissButton = {
                TextButton(onClick = { showShutdownDialog = false }) { Text("取消") }
            }
        )
    }
}

@Composable
private fun DeviceStatusCard(
    device: KindleDevice?,
    devices: List<KindleDevice>,
    isScanning: Boolean,
    connectionHint: String?,
    onSelectDevice: (KindleDevice) -> Unit,
    onScan: () -> Unit,
    onShutdown: () -> Unit
) {
    Card(modifier = Modifier.fillMaxWidth()) {
        Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            if (isScanning) {
                LinearProgressIndicator(modifier = Modifier.fillMaxWidth())
            }
            if (device == null) {
                Text("未连接到 Kindle", fontWeight = FontWeight.Bold)
                if (!connectionHint.isNullOrBlank()) {
                    Text(connectionHint, style = MaterialTheme.typography.bodySmall, color = Color(0xFF68707D))
                }
                Button(onClick = onScan, enabled = !isScanning, modifier = Modifier.fillMaxWidth()) {
                    Text(if (isScanning) "正在搜索…" else "重新搜索局域网 Kindle")
                }
            } else {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Column {
                        Text("${device.deviceName} (${device.host}:${device.port})", fontWeight = FontWeight.Bold)
                        val modeText = if (device.mode == "daemon") {
                            "常驻模式"
                        } else {
                            val mins = ((device.idleRemainingSec + 59) / 60).coerceAtLeast(0)
                            "自动关闭倒计时 ${mins}m"
                        }
                        Text(
                            "开源阅读: ${device.legadoVersion.ifBlank { "未安装" }} · 可用 ${FileClassifier.formatBytes(device.freeBytes)} · $modeText",
                            style = MaterialTheme.typography.bodySmall,
                            color = Color(0xFF68707D)
                        )
                    }
                    IconButton(onClick = onShutdown) {
                        Icon(Icons.Default.PowerSettingsNew, contentDescription = "关闭 Kindle 服务", tint = Color(0xFFCF222E))
                    }
                }
                if (devices.size > 1) {
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        devices.forEach { d ->
                            FilterChip(
                                selected = d.host == device.host,
                                onClick = { onSelectDevice(d) },
                                label = { Text(d.host) }
                            )
                        }
                    }
                }
                if (device.legadoRunning) {
                    Card(colors = CardDefaults.cardColors(containerColor = Color(0xFFFFF6E6))) {
                        Text(
                            "提示：Kindle 上开源阅读正在运行。如果要更新或回退，请先在 Kindle 顶部「设置」→「退出开源阅读」。",
                            style = MaterialTheme.typography.bodySmall,
                            color = Color(0xFFB54708),
                            modifier = Modifier.padding(10.dp)
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun BooksTab(
    target: String,
    enabled: Boolean,
    onTargetChange: (String) -> Unit,
    onPickBooks: () -> Unit
) {
    Card(modifier = Modifier.fillMaxWidth()) {
        Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            Text("选择传书目标目录", fontWeight = FontWeight.SemiBold)
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                FilterChip(
                    selected = target == "legado",
                    onClick = { onTargetChange("legado") },
                    label = { Text("开源阅读书架 (inbox/books)") }
                )
                FilterChip(
                    selected = target == "documents",
                    onClick = { onTargetChange("documents") },
                    label = { Text("Kindle 原生书库") }
                )
            }
            Text(
                "支持批量选择 TXT / EPUB / AZW3 / MOBI / PDF，也可以在微信或文件管理器里直接用系统「分享」发送到本应用。",
                style = MaterialTheme.typography.bodySmall,
                color = Color(0xFF68707D)
            )
            Button(onClick = onPickBooks, enabled = enabled, modifier = Modifier.fillMaxWidth()) {
                Icon(Icons.Default.CloudUpload, contentDescription = null)
                Spacer(Modifier.width(8.dp))
                Text("选择电子书并传输")
            }
        }
    }
}

@Composable
private fun SourcesTab(
    mode: String,
    sourcesCount: Int,
    enabled: Boolean,
    onModeChange: (String) -> Unit,
    onPickSources: () -> Unit
) {
    Card(modifier = Modifier.fillMaxWidth()) {
        Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            Text("当前 inbox/sources.json：$sourcesCount 条书源", fontWeight = FontWeight.SemiBold)
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                FilterChip(
                    selected = mode == "merge",
                    onClick = { onModeChange("merge") },
                    label = { Text("合并去重（推荐）") }
                )
                FilterChip(
                    selected = mode == "replace",
                    onClick = { onModeChange("replace") },
                    label = { Text("覆盖原有书源") }
                )
            }
            Text(
                "支持标准 Legado 3.0 书源文件（含无后缀的 shuyuan 文件）。传完后在开源阅读「搜书」→「书源管理」→「导入书源」即可。",
                style = MaterialTheme.typography.bodySmall,
                color = Color(0xFF68707D)
            )
            Button(onClick = onPickSources, enabled = enabled, modifier = Modifier.fillMaxWidth()) {
                Icon(Icons.Default.CloudUpload, contentDescription = null)
                Spacer(Modifier.width(8.dp))
                Text("选择书源文件并上传")
            }
        }
    }
}

@Composable
private fun UpdateTab(
    device: KindleDevice?,
    enabled: Boolean,
    onPickUpdate: () -> Unit,
    onRollbackClick: () -> Unit
) {
    Card(modifier = Modifier.fillMaxWidth()) {
        Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            val curVer = device?.legadoVersion?.ifBlank { "未安装" } ?: "-"
            Text("当前开源阅读版本：$curVer", fontWeight = FontWeight.SemiBold)
            Text(
                "选择作者发布的新版 kindle-legado-*.zip（单层或双层压缩包均可）。更新时会自动校验文件哈希、备份旧版，并完整保留书架、书源、离线缓存与自定义字体。",
                style = MaterialTheme.typography.bodySmall,
                color = Color(0xFF68707D)
            )
            Button(
                onClick = onPickUpdate,
                enabled = enabled && !(device?.legadoRunning ?: false),
                modifier = Modifier.fillMaxWidth()
            ) {
                Icon(Icons.Default.CloudUpload, contentDescription = null)
                Spacer(Modifier.width(8.dp))
                Text("选择新版 ZIP 并一键更新")
            }
            val hasBackups = !(device?.backups.isNullOrEmpty())
            OutlinedButton(
                onClick = onRollbackClick,
                enabled = enabled && hasBackups && !(device?.legadoRunning ?: false),
                modifier = Modifier.fillMaxWidth()
            ) {
                Text(if (hasBackups) "回退到上一版本 (${device?.backups?.firstOrNull()})" else "暂无可回退的历史备份")
            }
        }
    }
}
