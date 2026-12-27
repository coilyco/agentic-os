package dev.coilyco.treehouse.homewidgets

import android.app.PendingIntent
import android.appwidget.AppWidgetManager
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.view.View
import android.widget.RemoteViews
import org.json.JSONObject

// Lays one tile out. Every word arrives from the page, so nothing is composed here.
object HomeDraw {
    fun draw(context: Context, manager: AppWidgetManager, slot: Int) {
        val tile = HomeStore.shown(context, slot)
        val views = RemoteViews(context.packageName, R.layout.hw_widget)
        views.removeAllViews(R.id.hw_blocks)
        val readable = tile != null && HomeStore.readUrl(context, tile.host) != null
        views.setViewVisibility(R.id.hw_refresh, if (readable) View.VISIBLE else View.GONE)
        if (readable) views.setOnClickPendingIntent(R.id.hw_refresh, HomeWidgetProvider.refresh(context))
        if (tile == null) {
            views.setTextViewText(R.id.hw_title, context.getString(R.string.hw_gone))
            views.setTextViewText(R.id.hw_status, context.getString(R.string.hw_gone_hint))
            views.setTextColor(R.id.hw_status, context.getColor(R.color.hw_muted))
        } else {
            views.setTextViewText(R.id.hw_title, tile.title)
            blocks(context, views, tile.json)
            val missed = HomeStore.missed(context, tile.host)
            val status = tile.json.optString("status")
            views.setTextViewText(R.id.hw_status, if (missed) context.getString(R.string.hw_missed, status) else status)
            val tone = if (missed || tile.json.optBoolean("warn")) R.color.hw_warn else R.color.hw_muted
            views.setTextColor(R.id.hw_status, context.getColor(tone))
        }
        tap(context, slot, tile)?.let { views.setOnClickPendingIntent(R.id.hw_root, it) }
        manager.updateAppWidget(slot, views)
    }

    private fun blocks(context: Context, into: RemoteViews, tile: JSONObject) {
        val list = tile.optJSONArray("blocks") ?: return
        for (index in 0 until list.length()) {
            val block = list.optJSONObject(index) ?: continue
            when (block.optString("type")) {
                "stat" -> add(context, into, R.layout.hw_stat) {
                    setTextViewText(R.id.hw_label, block.optString("label"))
                    setTextViewText(R.id.hw_value, block.optString("value"))
                }
                "text" -> line(context, into, block.optString("text"))
                "rows" -> rows(context, into, block)
                "progress" -> add(context, into, R.layout.hw_progress) {
                    setTextViewText(R.id.hw_label, block.optString("label"))
                    setTextViewText(R.id.hw_value, context.getString(R.string.hw_of, block.optString("value"), block.optString("of")))
                    // A null fraction means the two were not numbers, so there is no bar.
                    if (block.isNull("fraction")) setViewVisibility(R.id.hw_bar, View.GONE)
                    else setProgressBar(R.id.hw_bar, 100, (block.optDouble("fraction") * 100).toInt(), false)
                }
            }
        }
    }

    private fun rows(context: Context, into: RemoteViews, block: JSONObject) {
        val list = block.optJSONArray("rows") ?: return
        if (list.length() == 0) return line(context, into, context.getString(R.string.hw_nothing))
        for (index in 0 until list.length()) {
            val row = list.optJSONObject(index) ?: continue
            add(context, into, R.layout.hw_row) {
                setTextViewText(R.id.hw_label, row.optString("title"))
                setTextViewText(R.id.hw_value, row.optString("detail"))
            }
        }
        val more = block.optInt("more")
        if (more > 0) line(context, into, context.getString(R.string.hw_more, more))
    }

    private fun line(context: Context, into: RemoteViews, text: String) =
        add(context, into, R.layout.hw_text) { setTextViewText(R.id.hw_label, text) }

    private fun add(context: Context, into: RemoteViews, layout: Int, fill: RemoteViews.() -> Unit) {
        into.addView(R.id.hw_blocks, RemoteViews(context.packageName, layout).apply(fill))
    }

    /** A tap opens the widget's https link, and otherwise Treehouse. */
    private fun tap(context: Context, slot: Int, tile: Tile?): PendingIntent? {
        val link = tile?.json?.optString("link").orEmpty()
        val intent = if (link.startsWith("https://")) Intent(Intent.ACTION_VIEW, Uri.parse(link))
        else context.packageManager.getLaunchIntentForPackage(context.packageName) ?: return null
        return PendingIntent.getActivity(context, slot, intent, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
    }
}
