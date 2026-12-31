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
                ,"events":[{"timestamp":"2026-01-02T03:04:06Z","folder":"Music","operation":"CREATE FILE","path":"song.mp3","details":"5 bytes"}]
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
        assertEquals(1, session.events.size)
        assertEquals("CREATE FILE", session.events[0].operation)
        assertEquals("song.mp3", session.events[0].path)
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
        assertEquals(
            "03:04:05",
            SyncTimeFormatter.formatClockSeconds("2026-01-02T03:04:05Z", ZoneId.of("UTC"))
        )
    }

    @Test
    fun parseHistoryList() {
        val history = ApsuSyncSession.parseList(
            """[
                {"id":"sync-2","status":"completed","summary":"done","events":[]},
                {"id":"sync-1","status":"warning","error":"one file failed"}
            ]"""
        )
        assertEquals(2, history.size)
        assertEquals("sync-2", history[0].id)
        assertEquals("completed", history[0].status)
        assertEquals("sync-1", history[1].id)
        assertEquals("one file failed", history[1].error)
        assertTrue(ApsuSyncSession.parseList("bad").isEmpty())
        assertTrue(ApsuSyncSession.parseList(null).isEmpty())
    }
}
