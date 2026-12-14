package dev.coilyco.treehouse.homewidgets

import android.app.Activity
import android.app.PendingIntent
import android.appwidget.AppWidgetManager
import android.content.Intent
import android.os.Build
import app.tauri.annotation.Command
import app.tauri.annotation.InvokeArg
import app.tauri.annotation.TauriPlugin
import app.tauri.plugin.Invoke
import app.tauri.plugin.JSObject
import app.tauri.plugin.Plugin
import org.json.JSONException

@InvokeArg
class SyncArgs {
    var host: String? = null
    var tiles: String? = null
    var read: String? = null
}

@InvokeArg
class PinArgs {
    var host: String? = null
    var id: String? = null
}

@TauriPlugin
class HomeWidgetsPlugin(private val activity: Activity) : Plugin(activity) {
    @Command
    fun sync(invoke: Invoke) {
        val args = invoke.parseArgs(SyncArgs::class.java)
        try {
            HomeStore.keep(activity, args.host ?: "", args.tiles ?: "[]")
        } catch (e: JSONException) {
            return invoke.reject("The widgets were not a list.", "bad_data", e)
        }
        HomeStore.readAt(activity, args.host ?: "", args.read ?: "")
        HomeWidgetProvider.redraw(activity)
        // An app update or a force stop drops the job, so opening Treehouse asks again.
        if (HomeStore.shownHosts(activity).isNotEmpty()) HomeRefresh.keepUp(activity)
        invoke.resolve()
    }

    @Command
    fun pin(invoke: Invoke) {
        val args = invoke.parseArgs(PinArgs::class.java)
        val host = args.host ?: ""
        val id = args.id ?: ""
        val manager = AppWidgetManager.getInstance(activity)
        val asked = HomeStore.find(activity, host, id) != null && manager.isRequestPinAppWidgetSupported && run {
            val done = Intent(activity, HomeWidgetProvider::class.java)
                .setAction(HomeWidgetProvider.PINNED)
                .putExtra("host", host)
                .putExtra("id", id)
            // Mutable, because Android writes the new slot's number into it.
            val mutable = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) PendingIntent.FLAG_MUTABLE else 0
            val callback = PendingIntent.getBroadcast(activity, "$host\n$id".hashCode(), done, mutable or PendingIntent.FLAG_UPDATE_CURRENT)
            manager.requestPinAppWidget(HomeWidgetProvider.component(activity), null, callback)
        }
        invoke.resolve(JSObject().apply { put("asked", asked) })
    }
}
