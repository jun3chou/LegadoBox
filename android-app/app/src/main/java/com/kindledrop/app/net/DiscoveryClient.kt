package com.kindledrop.app.net

import android.content.Context
import android.net.wifi.WifiManager
import com.kindledrop.app.model.KindleDevice
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.net.DatagramPacket
import java.net.DatagramSocket
import java.net.Inet4Address
import java.net.InetAddress
import java.net.NetworkInterface
import java.net.SocketTimeoutException
import java.util.UUID

object DiscoveryClient {
    const val DISCOVER_PORT = 18950
    private const val MAGIC_REQ = "KINDLE_DROP_DISCOVER"
    private const val MAGIC_RESP = "KINDLE_DROP_HERE"

    suspend fun discover(context: Context, timeoutMs: Int = 2500): List<KindleDevice> =
        withContext(Dispatchers.IO) {
            val wifi = context.applicationContext.getSystemService(Context.WIFI_SERVICE) as? WifiManager
            val lock = wifi?.createMulticastLock("kindledrop-discovery")?.apply {
                setReferenceCounted(false)
                acquire()
            }
            val found = LinkedHashMap<String, KindleDevice>()
            try {
                val nonce = UUID.randomUUID().toString().take(8)
                val probeBytes = JSONObject()
                    .put("magic", MAGIC_REQ)
                    .put("nonce", nonce)
                    .toString()
                    .toByteArray(Charsets.UTF_8)

                DatagramSocket().use { socket ->
                    socket.broadcast = true
                    socket.soTimeout = 350

                    val targets = collectBroadcastAddresses()
                    for (addr in targets) {
                        runCatching {
                            val packet = DatagramPacket(probeBytes, probeBytes.size, addr, DISCOVER_PORT)
                            socket.send(packet)
                        }
                    }

                    val deadline = System.currentTimeMillis() + timeoutMs
                    val buf = ByteArray(4096)
                    while (System.currentTimeMillis() < deadline) {
                        val dp = DatagramPacket(buf, buf.size)
                        try {
                            socket.receive(dp)
                            val senderIp = dp.address?.hostAddress ?: continue
                            val text = String(dp.data, 0, dp.length, Charsets.UTF_8)
                            val device = parseDiscoveryReply(text, senderIp, nonce)
                            if (device != null) {
                                found["${device.host}:${device.port}"] = device
                            }
                        } catch (_: SocketTimeoutException) {
                            // Continue polling until deadline
                        }
                    }
                }
            } finally {
                runCatching {
                    if (lock?.isHeld == true) lock.release()
                }
            }
            found.values.toList()
        }

    fun parseDiscoveryReply(rawJson: String, senderIp: String, expectedNonce: String? = null): KindleDevice? {
        return runCatching {
            val obj = JSONObject(rawJson)
            if (obj.optString("magic") != MAGIC_RESP) return null
            val nonce = obj.optString("nonce", "")
            if (!expectedNonce.isNullOrEmpty() && nonce.isNotEmpty() && nonce != expectedNonce) {
                return null
            }
            KindleDevice(
                host = senderIp,
                port = obj.optInt("port", 18951),
                deviceName = obj.optString("deviceName", "Kindle"),
                version = obj.optString("version", ""),
                legadoVersion = obj.optString("legadoVersion", ""),
                legadoRunning = obj.optBoolean("legadoRunning", false),
                freeBytes = obj.optLong("freeBytes", 0L),
                totalBytes = obj.optLong("totalBytes", 0L),
                mode = obj.optString("mode", "manual"),
                idleTimeoutSec = obj.optLong("idleTimeoutSec", 0L),
                idleRemainingSec = obj.optLong("idleRemainingSec", 0L)
            )
        }.getOrNull()
    }

    private fun collectBroadcastAddresses(): List<InetAddress> {
        val addrs = LinkedHashSet<InetAddress>()
        runCatching {
            val ifaces = NetworkInterface.getNetworkInterfaces()
            while (ifaces.hasMoreElements()) {
                val nif = ifaces.nextElement()
                if (!nif.isUp || nif.isLoopback) continue
                for (ia in nif.interfaceAddresses) {
                    if (ia.address is Inet4Address && ia.broadcast != null) {
                        addrs.add(ia.broadcast)
                    }
                }
            }
        }
        runCatching { addrs.add(InetAddress.getByName("255.255.255.255")) }
        return addrs.toList()
    }
}
