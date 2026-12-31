package io.github.ijin.apsu

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.time.ZoneId

class ApsuSyncSessionTest {

    @Test
    fun parseActiveSyncSession() {
        val session = ApsuSyncSession.parse(
            """{
                "id":"sync-1",
                "device_name":"Phone",
                "status":"active",
                "folder":"Music",
                "current_item":"song.mp3",
                "created":2,
                "updated":1,
                "deleted":3,
                "errors":1,
                "total_ops":10,
                "processed_ops":4,
                "started_at":"2026-01-02T03:04:05Z"
            }"""
        )
        assertTrue(session!!.isActive)
        assertEquals("sync-1", session.id)
        assertEquals("Music", session.folder)
        assertEquals("song.mp3", session.currentItem)
        assertEquals(2, session.created)
        assertEquals(1, session.updated)
        assertEquals(3, session.deleted)
        assertEquals(1, session.errors)
        assertEquals(10, session.totalOps)
        assertEquals(4, session.processedOps)
        assertEquals(40, session.progressPercent)
    }

    @Test
    fun parseCompletedSessionWithSummary() {
        val session = ApsuSyncSession.parse(
            """{"id":"sync-2","status":"completed","summary":"2 created","finished_at":"2026-01-02T03:05:05Z"}"""
        )
        assertFalse(session!!.isActive)
        assertEquals("completed", session.status)
        assertEquals("2 created", session.summary)
        assertEquals("2026-01-02T03:05:05Z", session.finishedAt)
    }

    @Test
    fun parseMalformedOrMissingReturnsNull() {
        assertNull(ApsuSyncSession.parse(null))
        assertNull(ApsuSyncSession.parse("{"))
        assertNull(ApsuSyncSession.parse("not json"))
    }

    @Test
    fun formatFinishedClockTime() {
        assertEquals(
            "03:04",
            SyncTimeFormatter.formatClock("2026-01-02T03:04:05Z", ZoneId.of("UTC"))
        )
        assertEquals(
            "05:04",
            SyncTimeFormatter.formatClock("2026-01-02T03:04:05Z", ZoneId.of("Europe/Kaliningrad"))
        )
        assertNull(SyncTimeFormatter.formatClock(""))
        assertNull(SyncTimeFormatter.formatClock("not-a-time"))
    }
}
