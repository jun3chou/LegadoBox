package com.kindledrop.app

import com.kindledrop.app.net.DiscoveryClient
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Test

class DiscoveryParserTest {
    @Test
    fun parseValidDiscoveryReply() {
        val json = """
            {
              "magic": "KINDLE_DROP_HERE",
              "version": "1.0.0",
              "deviceName": "MyKindle",
              "port": 18951,
              "legadoVersion": "0.2.0",
              "legadoRunning": false,
              "freeBytes": 9000000000,
              "totalBytes": 12000000000,
              "mode": "manual",
              "idleTimeoutSec": 900,
              "idleRemainingSec": 840,
              "nonce": "abc123"
            }
        """.trimIndent()
        val dev = DiscoveryClient.parseDiscoveryReply(json, "192.168.31.150", "abc123")
        assertNotNull(dev)
        assertEquals("192.168.31.150", dev?.host)
        assertEquals(18951, dev?.port)
        assertEquals("0.2.0", dev?.legadoVersion)
        assertEquals("MyKindle", dev?.deviceName)
    }

    @Test
    fun rejectMismatchedMagicOrNonce() {
        val wrongMagic = """{"magic":"OTHER","port":18951}"""
        assertNull(DiscoveryClient.parseDiscoveryReply(wrongMagic, "192.168.31.150", null))

        val wrongNonce = """{"magic":"KINDLE_DROP_HERE","port":18951,"nonce":"zzz"}"""
        assertNull(DiscoveryClient.parseDiscoveryReply(wrongNonce, "192.168.31.150", "abc"))
    }
}
