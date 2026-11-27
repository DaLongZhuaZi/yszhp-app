package yszhp_mygo_spike.internal.securestore

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyPermanentlyInvalidatedException
import android.security.keystore.KeyProperties
import android.util.Base64
import dev.mygo.Native
import java.security.KeyStore
import javax.crypto.AEADBadTagException
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

// The implementation of package securestore on Android: the Auth token
// store in the Android Keystore, at the same level as the Flutter build's
// flutter_secure_storage.
//
// Scheme (hand-rolled: androidx EncryptedSharedPreferences is deprecated
// and is not used): one AES-256-GCM key lives in the Android Keystore
// (KEY_ALIAS, generated on first use, never leaves the Keystore). Each
// value is encrypted with a fresh random 12-byte IV; IV || ciphertext+tag
// is Base64'd into a private SharedPreferences file (PREFS_NAME), which
// holds ciphertext only. No StrongBox requirement (not every device has
// one) and no user-authentication requirement (no biometric prompt on
// every read: the token must be readable for background refresh).
//
// Failure semantics (see securestore.go): a stored entry that no longer
// decrypts — tampered/truncated blob, or a key permanently invalidated by
// a lock-screen change — is deleted and reads as missing, so Auth falls
// back to guest mode and the next login restores it. An invalidated key
// is dropped and regenerated on next use, so later writes keep working.
// A failure of the Keystore/provider itself throws
// SecurestoreException(UNAVAILABLE), so Go surfaces it instead of
// silently losing credentials.

fun makeStore(): Store = AndroidSecurestore()

private class AndroidSecurestore : Store {
    companion object {
        private const val KEYSTORE_PROVIDER = "AndroidKeyStore"
        private const val KEY_ALIAS = "yszhp_securestore_key"
        private const val PREFS_NAME = "yszhp_securestore"
        private const val TRANSFORMATION = "AES/GCM/NoPadding"
        private const val IV_BYTES = 12
        private const val TAG_BITS = 128
    }

    // One lock for Keystore + preferences: Go may call from any goroutine,
    // and each call arrives on its own JVM-attached thread.
    private val lock = Any()

    private val prefs
        get() = Native.context.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)

    override fun get(key: String): String {
        requireKey(key)
        val encoded = synchronized(lock) { prefs.getString(key, null) } ?: return ""
        val blob = try {
            Base64.decode(encoded, Base64.NO_WRAP)
        } catch (e: IllegalArgumentException) {
            remove(key)
            return ""
        }
        if (blob.size <= IV_BYTES) {
            remove(key)
            return ""
        }
        return try {
            decrypt(blob)
        } catch (e: KeyPermanentlyInvalidatedException) {
            // Lock-screen change invalidated the key: drop the key and
            // the entry so the next Set generates a fresh key.
            synchronized(lock) {
                dropKey()
                removeLocked(key)
            }
            ""
        } catch (e: AEADBadTagException) {
            // Tampered or truncated ciphertext: unrecoverable, drop it.
            remove(key)
            ""
        } catch (e: javax.crypto.BadPaddingException) {
            remove(key)
            ""
        } catch (e: java.security.InvalidKeyException) {
            remove(key)
            ""
        } catch (e: java.security.InvalidAlgorithmParameterException) {
            remove(key)
            ""
        }
    }

    override fun set(key: String, value: String) {
        requireKey(key)
        if (value.isEmpty()) {
            delete(key)
            return
        }
        val blob = encrypt(value.toByteArray(Charsets.UTF_8))
        val encoded = Base64.encodeToString(blob, Base64.NO_WRAP)
        synchronized(lock) { prefs.edit().putString(key, encoded).commit() }
    }

    override fun delete(key: String) {
        requireKey(key)
        remove(key)
    }

    override fun clear() {
        // Values only: the Keystore key stays, for future writes.
        synchronized(lock) { prefs.edit().clear().commit() }
    }

    private fun requireKey(key: String) {
        require(key.isNotEmpty()) { "securestore: empty key" }
    }

    private fun remove(key: String) {
        synchronized(lock) { removeLocked(key) }
    }

    private fun removeLocked(key: String) {
        prefs.edit().remove(key).commit()
    }

    private fun encrypt(plain: ByteArray): ByteArray {
        val cipher = try {
            Cipher.getInstance(TRANSFORMATION).apply {
                init(Cipher.ENCRYPT_MODE, key())
            }
        } catch (e: SecurestoreException) {
            throw e
        } catch (e: Exception) {
            throw unavailable(e)
        }
        val ciphertext = try {
            cipher.doFinal(plain)
        } catch (e: Exception) {
            throw unavailable(e)
        }
        // cipher.iv is the fresh random 12-byte IV.
        return cipher.iv + ciphertext
    }

    private fun decrypt(blob: ByteArray): String {
        val iv = blob.copyOfRange(0, IV_BYTES)
        val ciphertext = blob.copyOfRange(IV_BYTES, blob.size)
        val cipher = try {
            Cipher.getInstance(TRANSFORMATION).apply {
                init(Cipher.DECRYPT_MODE, key(), GCMParameterSpec(TAG_BITS, iv))
            }
        } catch (e: SecurestoreException) {
            throw e
        } catch (e: KeyPermanentlyInvalidatedException) {
            throw e
        } catch (e: Exception) {
            throw unavailable(e)
        }
        // AEADBadTagException and friends propagate to get(), which drops
        // the entry; they are not provider failures.
        return String(cipher.doFinal(ciphertext), Charsets.UTF_8)
    }

    /** The Keystore key, generating it on first use. */
    private fun key(): SecretKey {
        val store = try {
            KeyStore.getInstance(KEYSTORE_PROVIDER).apply { load(null) }
        } catch (e: Exception) {
            throw unavailable(e)
        }
        try {
            if (store.containsAlias(KEY_ALIAS)) {
                val entry = store.getEntry(KEY_ALIAS, null)
                val secret = (entry as? KeyStore.SecretKeyEntry)?.secretKey
                if (secret != null) return secret
            }
        } catch (e: KeyPermanentlyInvalidatedException) {
            // Lock-screen change killed the key: drop it and generate a
            // fresh one below. Entries encrypted under the old key are
            // unrecoverable either way; get() drops them as undecryptable.
            dropKey()
        } catch (e: Exception) {
            throw unavailable(e)
        }
        return generateKey()
    }

    private fun generateKey(): SecretKey {
        return try {
            val generator = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, KEYSTORE_PROVIDER)
            val spec = KeyGenParameterSpec.Builder(
                KEY_ALIAS,
                KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT,
            )
                .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                .setKeySize(256)
                .setRandomizedEncryptionRequired(true)
                .build()
            generator.init(spec)
            generator.generateKey()
        } catch (e: Exception) {
            throw unavailable(e)
        }
    }

    private fun dropKey() {
        try {
            KeyStore.getInstance(KEYSTORE_PROVIDER).apply { load(null) }.deleteEntry(KEY_ALIAS)
        } catch (e: Exception) {
            // Best effort: the entry is already unusable.
        }
    }

    private fun unavailable(cause: Exception): SecurestoreException =
        SecurestoreException(SecurestoreError.UNAVAILABLE, "securestore: keystore unavailable: $cause")
}
