package io.github.ijin.apsu

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class FolderPolicyTest {

    @Test
    fun pathFromDocumentIdHandlesPrimaryAndRemovableStorage() {
        assertEquals("/storage/emulated/0/DCIM", FolderPolicy.pathFromDocumentId("primary:DCIM"))
        assertEquals(
            "/storage/emulated/0/Download/Sub",
            FolderPolicy.pathFromDocumentId("primary:Download/Sub")
        )
        assertEquals(
            "/storage/1234-5678/Music",
            FolderPolicy.pathFromDocumentId("1234-5678:Music")
        )
        assertEquals("/storage/emulated/0/", FolderPolicy.pathFromDocumentId("primary:"))
        assertEquals("/storage/emulated/0", FolderPolicy.pathFromDocumentId("no-colon"))
        assertEquals("/storage/emulated/0/DCIM", FolderPolicy.pathFromDocumentId("PRIMARY:DCIM"))
    }

    @Test
    fun normalizedPathTrimsWhitespaceAndTrailingSlashes() {
        assertEquals("/storage/emulated/0", FolderPolicy.normalizedPath("  /storage/emulated/0/  "))
        assertEquals("/storage/emulated/0/DCIM", FolderPolicy.normalizedPath("/storage/emulated/0/DCIM"))
    }

    @Test
    fun isRootStoragePathProtectsAllStorageRoots() {
        for (path in listOf(
            "/storage/emulated/0",
            "/storage/emulated/0/",
            " /storage/emulated/0 ",
            "/storage/emulated",
            "/storage"
        )) {
            assertTrue("expected $path to be protected", FolderPolicy.isRootStoragePath(path))
        }
        for (path in listOf(
            "/storage/emulated/0/DCIM",
            "/storage/1234-5678",
            "/storage/emulated/0/Download",
            ""
        )) {
            assertFalse("expected $path to be allowed", FolderPolicy.isRootStoragePath(path))
        }
    }

    @Test
    fun defaultNameForPathFallsBackForRootAndZero() {
        assertEquals("DCIM", FolderPolicy.defaultNameForPath("/storage/emulated/0/DCIM", "Storage"))
        assertEquals("Download", FolderPolicy.defaultNameForPath("/storage/emulated/0/Download/", "Storage"))
        assertEquals("Storage", FolderPolicy.defaultNameForPath("/storage/emulated/0", "Storage"))
        assertEquals("Storage", FolderPolicy.defaultNameForPath("/storage/emulated/0/0", "Storage"))
        assertEquals("Storage", FolderPolicy.defaultNameForPath("/", "Storage"))
    }

    @Test
    fun resolveNameUsesTrimmedInputOrPathFallback() {
        assertEquals("My Folder", FolderPolicy.resolveName("  My Folder  ", "/storage/emulated/0/DCIM", "Storage"))
        assertEquals("Docs", FolderPolicy.resolveName("   ", "/storage/emulated/0/Docs", "Storage"))
        assertEquals("Storage", FolderPolicy.resolveName("", "/storage/emulated/0", "Storage"))
        assertEquals("Name", FolderPolicy.resolveName("Name", "/storage/emulated/0", "Storage"))
    }

    @Test
    fun rejectsAmbiguousOrInvalidShareNames() {
        val existing = listOf("Music", "\u0414ocs")
        for (name in listOf("music", "\u0434ocs", "", ".", "..", "a/b", "a\\b", "a\u0000b")) {
            assertFalse(name, FolderPolicy.isAvailableShareName(name, existing))
        }
        assertTrue(FolderPolicy.isAvailableShareName("Music Archive", existing))
    }
}
