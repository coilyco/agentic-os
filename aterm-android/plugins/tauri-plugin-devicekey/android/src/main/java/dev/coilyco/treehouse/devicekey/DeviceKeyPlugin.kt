package dev.coilyco.treehouse.devicekey

import android.app.Activity
import app.tauri.annotation.Command
import app.tauri.annotation.InvokeArg
import app.tauri.annotation.TauriPlugin
import app.tauri.plugin.JSArray
import app.tauri.plugin.JSObject
import app.tauri.plugin.Invoke
import app.tauri.plugin.Plugin
import org.json.JSONObject

// `label` names the trust domain whose key a call reads or makes (COI-4006).
@InvokeArg
class LabelArgs {
    var label: String? = null
}

@InvokeArg
class EnrollArgs {
    var challenge: String? = null
    var label: String? = null
}

@InvokeArg
class SignArgs {
    var challenge: String? = null
    var prompt: String? = null
    var label: String? = null
}

@InvokeArg
class ValueArgs {
    var value: String? = null
}

/** The page-facing commands. The Rust types in models.rs pin their shapes. */
@TauriPlugin
class DeviceKeyPlugin(activity: Activity) : Plugin(activity) {
    private val store = DeviceKeyStore(activity)
    private val prompt = AssertPrompt(activity)
    private val session = SessionStore(activity)
    private val resume = SessionStore(activity, SessionStore.RESUME)

    @Command
    fun sessionRead(invoke: Invoke) = guarded(invoke) {
        invoke.resolve(JSObject().apply { put("value", session.read() ?: JSONObject.NULL) })
    }

    @Command
    fun sessionWrite(invoke: Invoke) = guarded(invoke) {
        session.write(requireNotNull(invoke.parseArgs(ValueArgs::class.java).value) { "no value" })
        invoke.resolve()
    }

    @Command
    fun sessionClear(invoke: Invoke) = guarded(invoke) {
        session.clear()
        invoke.resolve()
    }

    // A direct connection's unlock proof, a slot of its own (COI-5411).
    @Command
    fun resumeRead(invoke: Invoke) = guarded(invoke) {
        invoke.resolve(JSObject().apply { put("value", resume.read() ?: JSONObject.NULL) })
    }

    @Command
    fun resumeWrite(invoke: Invoke) = guarded(invoke) {
        resume.write(requireNotNull(invoke.parseArgs(ValueArgs::class.java).value) { "no value" })
        invoke.resolve()
    }

    @Command
    fun resumeClear(invoke: Invoke) = guarded(invoke) {
        resume.clear()
        invoke.resolve()
    }

    @Command
    fun status(invoke: Invoke) = guarded(invoke) {
        val status = store.status(invoke.parseArgs(LabelArgs::class.java).label)
        invoke.resolve(JSObject().apply {
            put("enrolled", status.enrolled)
            put("key_id", status.keyId ?: JSONObject.NULL)
            put("biometric", status.biometric)
        })
    }

    @Command
    fun enroll(invoke: Invoke) = guarded(invoke) {
        val args = invoke.parseArgs(EnrollArgs::class.java)
        val key = store.enroll(DeviceKeyCodec.decodeChallenge(args.challenge), args.label)
        invoke.resolve(JSObject().apply {
            put("key_id", key.keyId)
            put("public_key", key.publicKey)
            put("attestation", JSArray(key.attestation))
        })
    }

    @Command
    fun sign(invoke: Invoke) = guarded(invoke) {
        val args = invoke.parseArgs(SignArgs::class.java)
        signPrompted(invoke, args, DeviceKeyCodec.assertionMessage(DeviceKeyCodec.decodeChallenge(args.challenge)), "Unlock Treehouse typing")
    }

    /** Signs an approval's challenge under a prefix fixed here, never by the page. */
    @Command
    fun signApproval(invoke: Invoke) = guarded(invoke) {
        val args = invoke.parseArgs(SignArgs::class.java)
        signPrompted(invoke, args, DeviceKeyCodec.approvalMessage(DeviceKeyCodec.decodeChallenge(args.challenge)), "Approve on Treehouse")
    }

    private fun signPrompted(invoke: Invoke, args: SignArgs, message: ByteArray, defaultTitle: String) {
        val (signature, keyId) = store.signatureForPrompt(args.label)
        val title = args.prompt?.trim()?.take(64)?.takeIf { it.isNotEmpty() } ?: defaultTitle
        prompt.sign(
            signature, message, title,
            onSigned = { der ->
                invoke.resolve(JSObject().apply {
                    put("key_id", keyId)
                    put("signature", DeviceKeyCodec.encode(der))
                })
            },
            onFailed = { e -> invoke.reject(e.message, e.code, e) },
        )
    }

    @Command
    fun forget(invoke: Invoke) = guarded(invoke) {
        store.forget(invoke.parseArgs(LabelArgs::class.java).label)
        invoke.resolve()
    }

    private fun guarded(invoke: Invoke, body: () -> Unit) {
        try {
            body()
        } catch (e: DeviceKeyException) {
            invoke.reject(e.message, e.code, e)
        } catch (e: Exception) {
            invoke.reject(e.message ?: "unexpected failure", Codes.OTHER, e)
        }
    }
}
