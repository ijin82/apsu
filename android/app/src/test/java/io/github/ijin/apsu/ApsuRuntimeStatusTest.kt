package io.github.ijin.apsu

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class ApsuRuntimeStatusTest {

    @Test
    fun parseRunningStatus() {
        val status = ApsuRuntimeStatus.parse(
            """{"running":true,"port":8484,"tls_port":8485,"client_connected":true,"last_client_activity":"2026-01-02T03:04:05Z"}"""
        )
        assertTrue(status!!.running)
        assertEquals(8484, status.port)
        assertTrue(status.clientConnected)
        assertEquals("2026-01-02T03:04:05Z", status.lastClientActivity)
    }

    @Test
    fun parseMissingFieldsUsesDefaults() {
        val status = ApsuRuntimeStatus.parse("""{"running":true}""")
        assertTrue(status!!.running)
        assertEquals(0, status.port)
        assertFalse(status.clientConnected)
        assertEquals("", status.lastClientActivity)
    }

    @Test
    fun parseMalformedOrMissingReturnsNull() {
        assertNull(ApsuRuntimeStatus.parse(null))
        assertNull(ApsuRuntimeStatus.parse("{"))
        assertNull(ApsuRuntimeStatus.parse("not json"))
    }
}
