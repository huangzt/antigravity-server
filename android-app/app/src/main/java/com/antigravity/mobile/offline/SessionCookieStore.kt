package com.antigravity.mobile.offline

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Base64
import java.security.KeyStore
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

/**
 * 持久化存储 agy_session 会话令牌，对照 iOS SessionCookieStore.swift。
 *
 * 网页加载于本地回环 origin（http://127.0.0.1:18765）后，CookieManager 里不再直接持有
 * 远端 origin 的 agy_session，因此由网关与原生推送/路由请求统一从这里读取和更新会话令牌。
 * 在 Android 上使用 Android Keystore AES-256-GCM 加密后写入应用私有 SharedPreferences；
 * 若极少数设备 Keystore 不可用，则自动退回进程内缓存而不崩溃。
 */
object SessionCookieStore {
    interface Backend {
        fun load(): String?
        fun save(token: String)
        fun delete()
    }

    private const val PREFS_NAME = "agy_session_store"
    private const val PREF_KEY = "agy_session_enc_v1"
    private const val KEYSTORE_PROVIDER = "AndroidKeyStore"
    private const val KEY_ALIAS = "agy_session_aes_key_v1"
    private const val GCM_TAG_BITS = 128
    private const val IV_BYTES = 12

    private val lock = Any()
    private var cachedToken: String? = null
    private var cacheLoaded = false
    @Volatile
    private var backend: Backend? = null

    fun init(context: Context) {
        synchronized(lock) {
            if (backend == null) {
                backend = KeystorePrefsBackend(context.applicationContext)
                cacheLoaded = false
                cachedToken = null
            }
        }
    }

    /** 仅用于 JVM 单元测试替换存储后端。 */
    fun setBackendForTest(testBackend: Backend?) {
        synchronized(lock) {
            backend = testBackend
            cacheLoaded = false
            cachedToken = null
        }
    }

    fun load(): String? {
        synchronized(lock) {
            if (cacheLoaded) return cachedToken
            val value = try {
                backend?.load()?.takeIf { it.isNotEmpty() }
            } catch (_: Throwable) {
                null
            }
            cachedToken = value
            cacheLoaded = true
            return value
        }
    }

    fun save(token: String) {
        val trimmed = token.trim()
        if (trimmed.isEmpty()) {
            delete()
            return
        }
        synchronized(lock) {
            cachedToken = trimmed
            cacheLoaded = true
            try {
                backend?.save(trimmed)
            } catch (_: Throwable) {
                // Keystore 异常时保留内存态，不阻断当前会话
            }
        }
    }

    fun delete() {
        synchronized(lock) {
            cachedToken = null
            cacheLoaded = true
            try {
                backend?.delete()
            } catch (_: Throwable) {
                // ignore
            }
        }
    }

    private class KeystorePrefsBackend(context: Context) : Backend {
        private val prefs = context.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)

        override fun load(): String? {
            val encoded = prefs.getString(PREF_KEY, null)?.takeIf { it.isNotEmpty() } ?: return null
            val raw = Base64.decode(encoded, Base64.NO_WRAP)
            if (raw.size <= IV_BYTES) return null
            val iv = raw.copyOfRange(0, IV_BYTES)
            val cipherBytes = raw.copyOfRange(IV_BYTES, raw.size)
            val key = getOrCreateKey() ?: return null
            val cipher = Cipher.getInstance("AES/GCM/NoPadding")
            cipher.init(Cipher.DECRYPT_MODE, key, GCMParameterSpec(GCM_TAG_BITS, iv))
            return String(cipher.doFinal(cipherBytes), Charsets.UTF_8).takeIf { it.isNotEmpty() }
        }

        override fun save(token: String) {
            val key = getOrCreateKey() ?: return
            val cipher = Cipher.getInstance("AES/GCM/NoPadding")
            cipher.init(Cipher.ENCRYPT_MODE, key)
            val iv = cipher.iv
            val encrypted = cipher.doFinal(token.toByteArray(Charsets.UTF_8))
            val combined = ByteArray(iv.size + encrypted.size)
            System.arraycopy(iv, 0, combined, 0, iv.size)
            System.arraycopy(encrypted, 0, combined, iv.size, encrypted.size)
            val encoded = Base64.encodeToString(combined, Base64.NO_WRAP)
            prefs.edit().putString(PREF_KEY, encoded).apply()
        }

        override fun delete() {
            prefs.edit().remove(PREF_KEY).apply()
        }

        private fun getOrCreateKey(): SecretKey? {
            val ks = KeyStore.getInstance(KEYSTORE_PROVIDER).apply { load(null) }
            val existing = ks.getKey(KEY_ALIAS, null) as? SecretKey
            if (existing != null) return existing
            val gen = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, KEYSTORE_PROVIDER)
            val spec = KeyGenParameterSpec.Builder(
                KEY_ALIAS,
                KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT,
            )
                .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                .setKeySize(256)
                .setUserAuthenticationRequired(false)
                .build()
            gen.init(spec)
            return gen.generateKey()
        }
    }
}
