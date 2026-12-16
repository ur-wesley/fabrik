package io.w4y.fabrik.core.protocol

import java.io.File
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.int
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive

internal object ProtocolFixtures {
    private const val FIXTURE_DIR = "test-fixtures/remote-v1"

    fun dir(): File {
        var current: File? = File(System.getProperty("user.dir")).absoluteFile
        while (current != null) {
            val candidate = File(current, FIXTURE_DIR)
            if (candidate.isDirectory) return candidate
            current = current.parentFile
        }
        error("could not locate $FIXTURE_DIR from ${System.getProperty("user.dir")}")
    }

    fun json(name: String): JsonObject {
        val file = File(dir(), name)
        return FabrikJson.parseToJsonElement(file.readText()).jsonObject
    }
}

internal fun JsonObject.string(key: String): String =
    getValue(key).jsonPrimitive.content

internal fun JsonObject.int(key: String): Int =
    getValue(key).jsonPrimitive.int

internal fun JsonObject.bool(key: String): Boolean =
    getValue(key).jsonPrimitive.content.toBooleanStrict()

internal fun JsonObject.obj(key: String): JsonObject =
    getValue(key).jsonObject

internal fun JsonObject.strings(key: String): List<String> =
    getValue(key).jsonArray.map { it.jsonPrimitive.content }
