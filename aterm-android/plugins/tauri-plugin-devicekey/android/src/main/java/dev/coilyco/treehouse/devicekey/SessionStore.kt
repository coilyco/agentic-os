package dev.coilyco.treehouse.devicekey

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Base64
import java.security.KeyStore
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

/** A stored value under a name (COI-4667): AES-GCM under a KeyStore key, no prompt.
 *  A restored backup has no key, so it reads empty. Names share the key (COI-5411). */
class SessionStore(context: Context, private val name: String = SIGN_IN) {
    private val prefs = context.getSharedPreferences("treehouse-session", Context.MODE_PRIVATE)

    fun read(): String? {
        val kept = prefs.getString(name, null)?.split(':') ?: return null
        val key = key() ?: return null
        return try {
            val (iv, sealed) = kept.map { Base64.decode(it, Base64.NO_WRAP) }
            val cipher = Cipher.getInstance(TRANSFORM)
            cipher.init(Cipher.DECRYPT_MODE, key, GCMParameterSpec(128, iv))
            String(cipher.doFinal(sealed), Charsets.UTF_8)
        } catch (e: Exception) {
            null
        }
    }

    fun write(value: String) {
        val cipher = Cipher.getInstance(TRANSFORM)
        cipher.init(Cipher.ENCRYPT_MODE, sealingKey())
        val sealed = cipher.doFinal(value.toByteArray(Charsets.UTF_8))
        val text = listOf(cipher.iv, sealed).joinToString(":") { Base64.encodeToString(it, Base64.NO_WRAP) }
        // The old token is already spent, so this is on disk before the call returns.
        check(prefs.edit().putString(name, text).commit()) { "the value could not be saved" }
    }

    fun clear() {
        prefs.edit().remove(name).commit()
    }

    private fun key(): SecretKey? =
        KeyStore.getInstance(PROVIDER).apply { load(null) }.getKey(ALIAS, null) as? SecretKey

    // Two names writing first at once must not make two keys.
    private fun sealingKey(): SecretKey = synchronized(KEY_LOCK) { key() ?: newKey() }

    private fun newKey(): SecretKey =
        KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, PROVIDER).apply {
            init(
                KeyGenParameterSpec.Builder(ALIAS, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
                    .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                    .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                    .setKeySize(256)
                    .build(),
            )
        }.generateKey()

    companion object {
        /** The refresh token's name, and the one an older build wrote under. */
        const val SIGN_IN = "refresh-token"
        const val RESUME = "resume-proof"
        private val KEY_LOCK = Any()
        private const val ALIAS = "dev.coilyco.treehouse.session"
        private const val PROVIDER = "AndroidKeyStore"
        private const val TRANSFORM = "AES/GCM/NoPadding"
    }
}
