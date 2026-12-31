package io.github.ijin.apsu

import java.io.File

object FolderPolicy {
    private val rootStoragePaths = setOf(
        "/storage/emulated/0",
        "/storage/emulated",
        "/storage"
    )

    fun pathFromDocumentId(docId: String): String {
        val parts = docId.split(":")
        return if (parts.size > 1) {
            if (parts[0].equals("primary", ignoreCase = true)) {
                "/storage/emulated/0/" + parts[1]
            } else {
                "/storage/" + parts[0] + "/" + parts[1]
            }
        } else {
            "/storage/emulated/0"
        }
    }

    fun normalizedPath(path: String): String = path.trim().trimEnd('/')

    fun isRootStoragePath(path: String): Boolean = normalizedPath(path) in rootStoragePaths

    fun defaultNameForPath(path: String, fallback: String): String {
        val base = File(path).name
        return if (base.isEmpty() || base == "0") fallback else base
    }

    fun resolveName(inputName: String, path: String, fallback: String): String =
        inputName.trim().ifEmpty { defaultNameForPath(path, fallback) }
}
