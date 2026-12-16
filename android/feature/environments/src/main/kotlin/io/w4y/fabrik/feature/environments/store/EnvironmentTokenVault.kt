package io.w4y.fabrik.feature.environments.store

import android.content.Context
import android.util.Base64
import androidx.core.content.edit
import com.google.crypto.tink.Aead
import com.google.crypto.tink.aead.AeadConfig
import com.google.crypto.tink.aead.AesGcmKeyManager
import com.google.crypto.tink.integration.android.AndroidKeysetManager
import java.io.IOException
import java.security.GeneralSecurityException

/** Encrypted storage boundary for paired device bearer tokens, keyed by environment id. */
interface EnvironmentTokenVault {
    /** Encrypts and stores [token] for [envId]. */
    fun saveToken(envId: String, token: String)

    /** Returns the decrypted token for [envId], or null when absent or unreadable. */
    fun getToken(envId: String): String?

    /** Deletes the stored token for [envId]. */
    fun deleteToken(envId: String)
}

/**
 * [EnvironmentTokenVault] using Google Tink AES256-GCM with an Android Keystore master key.
 * Ciphertexts are bound to their environment id as associated data and stored Base64-encoded in
 * private SharedPreferences. Tokens are never logged.
 */
class TinkEnvironmentTokenVault(context: Context) : EnvironmentTokenVault {
    private val appContext = context.applicationContext
    private val prefs = appContext.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)

    private val aeadLock = Any()

    @Volatile
    private var cachedAead: Aead? = null

    override fun saveToken(envId: String, token: String) {
        val cipher = aeadOrNull() ?: error("encrypted token storage is unavailable")
        val encrypted = cipher.encrypt(
            token.toByteArray(Charsets.UTF_8),
            associatedData(envId),
        )
        val encoded = Base64.encodeToString(encrypted, Base64.NO_WRAP)
        prefs.edit { putString(tokenKey(envId), encoded) }
    }

    override fun getToken(envId: String): String? {
        val encoded = prefs.getString(tokenKey(envId), null) ?: return null
        val cipher = aeadOrNull() ?: return null
        return try {
            val decrypted = cipher.decrypt(
                Base64.decode(encoded, Base64.NO_WRAP),
                associatedData(envId),
            )
            String(decrypted, Charsets.UTF_8)
        } catch (_: GeneralSecurityException) {
            null
        } catch (_: IllegalArgumentException) {
            null
        }
    }

    override fun deleteToken(envId: String) {
        prefs.edit { remove(tokenKey(envId)) }
    }

    /**
     * Returns the vault AEAD, building it at most once per success. A missing or corrupted keyset
     * (for example after a Keystore reset or restored prefs) is cleared and recreated once, and a
     * permanent failure is not cached so the next call can retry after recovery.
     */
    private fun aeadOrNull(): Aead? {
        cachedAead?.let { return it }
        synchronized(aeadLock) {
            cachedAead?.let { return it }
            val built = buildAead() ?: return null
            cachedAead = built
            return built
        }
    }

    private fun buildAead(): Aead? = try {
        createAead()
    } catch (_: GeneralSecurityException) {
        recoverAead()
    } catch (_: IOException) {
        recoverAead()
    }

    private fun recoverAead(): Aead? {
        clearStoredKeyset()
        return try {
            createAead()
        } catch (_: GeneralSecurityException) {
            null
        } catch (_: IOException) {
            null
        }
    }

    private fun createAead(): Aead {
        AeadConfig.register()
        val keysetHandle = AndroidKeysetManager.Builder()
            .withSharedPref(appContext, KEYSET_NAME, KEYSET_PREFS_NAME)
            .withKeyTemplate(AesGcmKeyManager.aes256GcmTemplate())
            .withMasterKeyUri(MASTER_KEY_URI)
            .build()
            .keysetHandle
        return keysetHandle.getPrimitive(Aead::class.java)
    }

    private fun clearStoredKeyset() {
        appContext.getSharedPreferences(KEYSET_PREFS_NAME, Context.MODE_PRIVATE).edit { clear() }
        prefs.edit { clear() }
    }

    private fun tokenKey(envId: String): String = "env_token_$envId"

    private fun associatedData(envId: String): ByteArray = envId.toByteArray(Charsets.UTF_8)

    private companion object {
        const val PREFS_NAME = "fabrik_environment_tokens"
        const val KEYSET_NAME = "fabrik_environment_token_keyset"
        const val KEYSET_PREFS_NAME = "fabrik_environment_token_keyset_prefs"
        const val MASTER_KEY_URI = "android-keystore://fabrik_environment_token_master_key"
    }
}

/** In-memory [EnvironmentTokenVault] for JVM tests and debug mock mode. */
class InMemoryEnvironmentTokenVault : EnvironmentTokenVault {
    private val tokens = LinkedHashMap<String, String>()

    override fun saveToken(envId: String, token: String) {
        tokens[envId] = token
    }

    override fun getToken(envId: String): String? = tokens[envId]

    override fun deleteToken(envId: String) {
        tokens.remove(envId)
    }
}
