package io.github.ijin.apsu

import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class ApsuConfigCodecTest {

    @Test
    fun parseCurrentConfig() {
        val config = ApsuConfigCodec.parse(
            CURRENT_CONFIG,
            defaultServerName = "Default Phone",
            defaultFolderName = "Folder",
            defaultDeviceName = "Unknown PC"
        )

        assertNotNull(config)
        assertEquals("My Phone", config!!.serverName)
        assertEquals(2, config.folders.size)
        assertEquals(
            SharedFolder("f_1", "Music", "/storage/emulated/0/Music", true),
            config.folders[0]
        )
        assertEquals(
            SharedFolder("f_2", "Docs", "/storage/emulated/0/Docs", false),
            config.folders[1]
        )
        assertEquals(1, config.trustedDevices.size)
        assertEquals(
            TrustedDeviceItem(
                token = "hash-1",
                deviceName = "Desktop",
                createdAt = "2025-01-02T03:04:05Z",
                lastUsed = "2025-01-03T04:05:06Z"
            ),
            config.trustedDevices[0]
        )
    }

    @Test
    fun parseMissingOptionalFieldsUsesDefaults() {
        val config = ApsuConfigCodec.parse(
            """{"folders":[{"path":"/storage/emulated/0/DCIM"}],"trusted_devices":{"hash-2":{"device_name":"Old PC"}}}""",
            defaultServerName = "Default Phone",
            defaultFolderName = "Folder",
            defaultDeviceName = "Unknown PC"
        )

        assertNotNull(config)
        assertEquals("Default Phone", config!!.serverName)
        assertEquals(
            SharedFolder("0", "Folder", "/storage/emulated/0/DCIM", false),
            config.folders[0]
        )
        assertEquals(TrustedDeviceItem("hash-2", "Old PC", "", ""), config.trustedDevices[0])
    }

    @Test
    fun parseBlankServerNameKeepsItUnset() {
        val config = ApsuConfigCodec.parse(
            """{"server_name":"   ","folders":[],"trusted_devices":{}}""",
            defaultServerName = "Default Phone",
            defaultFolderName = "Folder",
            defaultDeviceName = "Unknown PC"
        )

        assertNotNull(config)
        assertNull(config!!.serverName)
        assertTrue(config.folders.isEmpty())
        assertTrue(config.trustedDevices.isEmpty())
    }

    @Test
    fun parseMalformedOrMissingConfigReturnsNull() {
        assertNull(ApsuConfigCodec.parse(null, "Phone", "Folder", "Unknown PC"))
        assertNull(ApsuConfigCodec.parse("{", "Phone", "Folder", "Unknown PC"))
        assertNull(ApsuConfigCodec.parse("not json", "Phone", "Folder", "Unknown PC"))
    }

    @Test
    fun parseIgnoresLegacyPlaintextTokenField() {
        val config = ApsuConfigCodec.parse(
            """{"trusted_devices":{"hash-key":{"token":"legacy-plain-token","device_name":"PC"}}}""",
            defaultServerName = "Phone",
            defaultFolderName = "Folder",
            defaultDeviceName = "Unknown PC"
        )

        assertNotNull(config)
        assertEquals("hash-key", config!!.trustedDevices[0].token)
    }

    @Test
    fun updateFoldersPreservesUnrelatedFields() {
        val updated = ApsuConfigCodec.updateFolders(
            """{"port":8484,"server_name":"Old","extra":"keep","trusted_devices":{"hash":{"device_name":"PC"}}}""",
            listOf(SharedFolder("f_9", "Books", "/storage/emulated/0/Books", true)),
            "New Phone"
        )

        val json = JSONObject(updated)
        assertEquals(8484, json.getInt("port"))
        assertEquals("keep", json.getString("extra"))
        assertEquals("New Phone", json.getString("server_name"))
        assertTrue(json.has("trusted_devices"))
        val folders = json.getJSONArray("folders")
        assertEquals(1, folders.length())
        val folder = folders.getJSONObject(0)
        assertEquals("f_9", folder.getString("id"))
        assertEquals("Books", folder.getString("name"))
        assertEquals("/storage/emulated/0/Books", folder.getString("path"))
        assertTrue(folder.getBoolean("is_sync"))
    }

    @Test
    fun updateFoldersFromNullCreatesDocument() {
        val json = JSONObject(
            ApsuConfigCodec.updateFolders(
                null,
                listOf(SharedFolder("f_1", "Docs", "/storage/emulated/0/Docs")),
                "Phone"
            )
        )
        assertEquals("Phone", json.getString("server_name"))
        assertEquals(1, json.getJSONArray("folders").length())
    }

    @Test
    fun updateDeviceNamePreservesOtherFields() {
        val json = JSONObject(
            ApsuConfigCodec.updateDeviceName(
                """{"port":8484,"folders":[{"id":"f_1"}],"server_name":"Old"}""",
                "New Name"
            )
        )
        assertEquals("New Name", json.getString("server_name"))
        assertEquals(8484, json.getInt("port"))
        assertEquals(1, json.getJSONArray("folders").length())
    }

    @Test
    fun removeTrustedDeviceRemovesOnlyRequestedToken() {
        val updated = ApsuConfigCodec.removeTrustedDevice(
            """{"port":8484,"trusted_devices":{"hash-1":{"device_name":"One"},"hash-2":{"device_name":"Two"}}}""",
            "hash-1"
        )

        assertNotNull(updated)
        val devices = JSONObject(updated!!).getJSONObject("trusted_devices")
        assertFalse(devices.has("hash-1"))
        assertTrue(devices.has("hash-2"))
        assertEquals(8484, JSONObject(updated).getInt("port"))
        assertNull(ApsuConfigCodec.removeTrustedDevice(null, "hash-1"))
        assertNull(ApsuConfigCodec.removeTrustedDevice("""{"server_name":"Phone"}""", "hash-1"))
    }

    @Test
    fun updateMalformedJsonThrows() {
        assertThrows(Exception::class.java) {
            ApsuConfigCodec.updateFolders("{", emptyList(), "Phone")
        }
        assertThrows(Exception::class.java) {
            ApsuConfigCodec.updateDeviceName("{", "Phone")
        }
    }

    @Test
    fun createDefaultConfigEscapesServerAndFolderNames() {
        for (name in listOf("He\"llo\\World", "📱 Phone", "\u0647\u0627\u062a\u0641")) {
            val jsonText = ApsuConfigCodec.createDefaultConfig(
                serverName = name,
                port = 8484,
                folder = SharedFolder("downloads", "Down\"loads\\", "/storage/emulated/0/Download")
            )

            val json = JSONObject(jsonText)
            assertEquals(name, json.getString("server_name"))
            assertEquals(8484, json.getInt("port"))
            val parsed = ApsuConfigCodec.parse(jsonText, "Default", "Folder", "Unknown PC")
            assertNotNull(parsed)
            assertEquals(name, parsed!!.serverName)
            assertEquals("Down\"loads\\", parsed.folders[0].name)
            assertTrue(parsed.folders[0].isSync.not())
        }
    }

    companion object {
        private const val CURRENT_CONFIG = """
            {
              "server_name": "My Phone",
              "folders": [
                {"id": "f_1", "name": "Music", "path": "/storage/emulated/0/Music", "is_sync": true},
                {"id": "f_2", "name": "Docs", "path": "/storage/emulated/0/Docs"}
              ],
              "trusted_devices": {
                "hash-1": {
                  "token_hash": "hash-1",
                  "device_name": "Desktop",
                  "created_at": "2025-01-02T03:04:05Z",
                  "last_used": "2025-01-03T04:05:06Z"
                }
              }
            }
        """
    }
}
