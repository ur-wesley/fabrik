package io.w4y.fabrik.feature.environments.store

import android.content.Context
import android.os.Build
import androidx.core.content.edit
import io.w4y.fabrik.core.protocol.FabrikJson
import kotlinx.serialization.SerializationException
import kotlinx.serialization.builtins.ListSerializer
import java.util.UUID

/** Persistence boundary for environment metadata and stable device identity. */
interface EnvironmentStore {
    /** Returns all saved environments, newest first as stored. */
    fun getAll(): List<SavedEnvironment>

    /** Replaces the stored environment list atomically. */
    fun saveAll(list: List<SavedEnvironment>)

    /** Returns the currently active environment id, if any. */
    fun getActiveId(): String?

    /** Persists the active environment id, or clears it when null. */
    fun setActiveId(id: String?)

    /** Returns a stable UUID identifying this phone to paired servers, creating it on first use. */
    fun getOrCreateDeviceId(): String

    /** Returns a friendly device name for pairing requests, defaulting to the phone model. */
    fun getDeviceName(): String
}

/** [EnvironmentStore] backed by private SharedPreferences with JSON-encoded metadata only. */
class SharedPrefsEnvironmentStore(context: Context) : EnvironmentStore {
    private val prefs = context.applicationContext.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)

    override fun getAll(): List<SavedEnvironment> {
        val raw = prefs.getString(KEY_ENVIRONMENTS, null) ?: return emptyList()
        return try {
            FabrikJson.decodeFromString(ENVIRONMENT_LIST_SERIALIZER, raw)
        } catch (_: SerializationException) {
            emptyList()
        } catch (_: IllegalArgumentException) {
            emptyList()
        }
    }

    override fun saveAll(list: List<SavedEnvironment>) {
        val raw = FabrikJson.encodeToString(ENVIRONMENT_LIST_SERIALIZER, list)
        prefs.edit { putString(KEY_ENVIRONMENTS, raw) }
    }

    override fun getActiveId(): String? = prefs.getString(KEY_ACTIVE_ID, null)

    override fun setActiveId(id: String?) {
        prefs.edit {
            if (id == null) {
                remove(KEY_ACTIVE_ID)
            } else {
                putString(KEY_ACTIVE_ID, id)
            }
        }
    }

    override fun getOrCreateDeviceId(): String {
        val existing = prefs.getString(KEY_DEVICE_ID, null)
        if (!existing.isNullOrBlank()) return existing
        val created = UUID.randomUUID().toString()
        prefs.edit { putString(KEY_DEVICE_ID, created) }
        return created
    }

    override fun getDeviceName(): String {
        val existing = prefs.getString(KEY_DEVICE_NAME, null)
        if (!existing.isNullOrBlank()) return existing
        val model = Build.MODEL.orEmpty().trim()
        val name = model.ifEmpty { FALLBACK_DEVICE_NAME }
        prefs.edit { putString(KEY_DEVICE_NAME, name) }
        return name
    }

    private companion object {
        const val PREFS_NAME = "fabrik_environments"
        const val KEY_ENVIRONMENTS = "environments_json"
        const val KEY_ACTIVE_ID = "active_environment_id"
        const val KEY_DEVICE_ID = "device_id"
        const val KEY_DEVICE_NAME = "device_name"
        const val FALLBACK_DEVICE_NAME = "Android"
        val ENVIRONMENT_LIST_SERIALIZER = ListSerializer(SavedEnvironment.serializer())
    }
}

/** In-memory [EnvironmentStore] for JVM tests and mock mode. */
class InMemoryEnvironmentStore(
    initial: List<SavedEnvironment> = emptyList(),
    private var activeId: String? = null,
    private val deviceId: String = "test-device-id",
    private val deviceName: String = "Test Android",
) : EnvironmentStore {
    private var environments: List<SavedEnvironment> = initial.toList()

    override fun getAll(): List<SavedEnvironment> = environments

    override fun saveAll(list: List<SavedEnvironment>) {
        environments = list.toList()
    }

    override fun getActiveId(): String? = activeId

    override fun setActiveId(id: String?) {
        activeId = id
    }

    override fun getOrCreateDeviceId(): String = deviceId

    override fun getDeviceName(): String = deviceName
}
