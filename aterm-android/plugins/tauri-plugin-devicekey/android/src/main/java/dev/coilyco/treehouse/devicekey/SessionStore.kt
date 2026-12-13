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

/** The app's stored sign-in (COI-4667): AES-GCM under an AndroidKeyStore key, with no
 *  prompt. A restored backup has no key, so it reads as empty. */
class SessionStore(context: Context) {
    private val prefs = context.getSharedPreferences("treehouse-session", Context.MODE_PRIVATE)

    fun read(): String? {
        val kept = prefs.getString(VALUE, null)?.split(':') ?: return null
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
        cipher.init(Cipher.ENCRYPT_MODE, key() ?: newKey())
        val sealed = cipher.doFinal(value.toByteArray(Charsets.UTF_8))
        val text = listOf(cipher.iv, sealed).joinToString(":") { Base64.encodeToString(it, Base64.NO_WRAP) }
        // The old token is already spent, so this is on disk before the call returns.
        check(prefs.edit().putString(VALUE, text).commit()) { "the sign-in could not be saved" }
    }

    fun clear() {
        prefs.edit().remove(VALUE).commit()
    }

    private fun key(): SecretKey? =
        KeyStore.getInstance(PROVIDER).apply { load(null) }.getKey(ALIAS, null) as? SecretKey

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

    private companion object {
        const val ALIAS = "dev.coilyco.treehouse.session"
        const val PROVIDER = "AndroidKeyStore"
        const val TRANSFORM = "AES/GCM/NoPadding"
        const val VALUE = "refresh-token"
    }
}
