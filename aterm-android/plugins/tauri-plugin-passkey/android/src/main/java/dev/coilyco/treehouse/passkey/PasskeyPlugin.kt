package dev.coilyco.treehouse.passkey

import android.app.Activity
import android.util.Log
import androidx.credentials.CredentialManager
import androidx.credentials.CredentialManagerCallback
import androidx.credentials.GetCredentialRequest
import androidx.credentials.GetCredentialResponse
import androidx.credentials.GetPublicKeyCredentialOption
import androidx.credentials.PublicKeyCredential
import androidx.credentials.exceptions.GetCredentialCancellationException
import androidx.credentials.exceptions.GetCredentialException
import androidx.credentials.exceptions.GetCredentialProviderConfigurationException
import androidx.credentials.exceptions.GetCredentialUnsupportedException
import androidx.credentials.exceptions.NoCredentialException
import app.tauri.annotation.Command
import app.tauri.annotation.InvokeArg
import app.tauri.annotation.TauriPlugin
import app.tauri.plugin.Invoke
import app.tauri.plugin.JSObject
import app.tauri.plugin.Plugin

@InvokeArg
class GetArgs {
    var requestJson: String = ""
}

private const val TAG = "TreehousePasskey"

// The page at tauri.localhost cannot assert for coilyco.dev, so it runs here (COI-6530).
// tooling-aterm-client/references/android-passkey.md
@TauriPlugin
class PasskeyPlugin(private val activity: Activity) : Plugin(activity) {
    private val manager by lazy { CredentialManager.create(activity) }

    @Command
    fun get(invoke: Invoke) {
        val args = invoke.parseArgs(GetArgs::class.java)
        if (args.requestJson.isBlank()) {
            invoke.reject("The passkey request was empty.", "other")
            return
        }
        val request = GetCredentialRequest(listOf(GetPublicKeyCredentialOption(args.requestJson)))
        manager.getCredentialAsync(
            activity,
            request,
            null,
            activity.mainExecutor,
            object : CredentialManagerCallback<GetCredentialResponse, GetCredentialException> {
                override fun onResult(result: GetCredentialResponse) {
                    val credential = result.credential
                    if (credential is PublicKeyCredential) {
                        invoke.resolve(JSObject().apply { put("responseJson", credential.authenticationResponseJson) })
                    } else {
                        invoke.reject("Credential Manager answered with something other than a passkey.", "other")
                    }
                }

                override fun onError(e: GetCredentialException) {
                    Log.w(TAG, "get failed: ${e.javaClass.simpleName} ${e.message}")
                    invoke.reject(e.message ?: e.javaClass.simpleName, codeOf(e), e)
                }
            },
        )
    }

    // The page words each code. `no_credential` is no passkey for the site on this phone.
    private fun codeOf(e: GetCredentialException): String = when (e) {
        is GetCredentialCancellationException -> "cancelled"
        is NoCredentialException -> "no_credential"
        is GetCredentialProviderConfigurationException, is GetCredentialUnsupportedException -> "unsupported"
        else -> "other"
    }
}
