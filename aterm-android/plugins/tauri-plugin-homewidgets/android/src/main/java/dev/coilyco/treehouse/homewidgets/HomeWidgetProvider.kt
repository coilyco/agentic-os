package dev.coilyco.treehouse.homewidgets

import android.app.PendingIntent
import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.widget.RemoteViews

class HomeWidgetProvider : AppWidgetProvider() {
    override fun onUpdate(context: Context, manager: AppWidgetManager, slots: IntArray) {
        slots.forEach { HomeDraw.draw(context, manager, it) }
    }

    // Not from onUpdate: WorkManager's bookkeeping sends APPWIDGET_UPDATE, which loops.
    override fun onEnabled(context: Context) = HomeRefresh.keepUp(context)

    override fun onDisabled(context: Context) = HomeRefresh.stop(context)

    override fun onDeleted(context: Context, slots: IntArray) {
        slots.forEach { HomeStore.drop(context, it) }
    }

    // A widget added in the app skips the picker, so Android names its slot here.
    override fun onReceive(context: Context, intent: Intent) {
        if (intent.action == REFRESH) return refreshNow(context)
        if (intent.action != PINNED) return super.onReceive(context, intent)
        val slot = intent.getIntExtra(AppWidgetManager.EXTRA_APPWIDGET_ID, AppWidgetManager.INVALID_APPWIDGET_ID)
        val host = intent.getStringExtra("host") ?: return
        val id = intent.getStringExtra("id") ?: return
        if (slot == AppWidgetManager.INVALID_APPWIDGET_ID) return
        HomeStore.show(context, slot, host, id)
        HomeDraw.draw(context, AppWidgetManager.getInstance(context), slot)
        HomeRefresh.keepUp(context)
    }

    // Says it heard the tap. The job draws every widget again when it ends.
    private fun refreshNow(context: Context) {
        val manager = AppWidgetManager.getInstance(context)
        val views = RemoteViews(context.packageName, R.layout.hw_widget)
        views.setTextViewText(R.id.hw_refresh, context.getString(R.string.hw_refreshing))
        manager.getAppWidgetIds(component(context)).forEach { manager.partiallyUpdateAppWidget(it, views) }
        HomeRefresh.now(context)
    }

    companion object {
        const val PINNED = "dev.coilyco.treehouse.homewidgets.PINNED"
        const val REFRESH = "dev.coilyco.treehouse.homewidgets.REFRESH"

        fun refresh(context: Context): PendingIntent = PendingIntent.getBroadcast(
            context, 0, Intent(context, HomeWidgetProvider::class.java).setAction(REFRESH),
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
        )

        fun component(context: Context) = ComponentName(context, HomeWidgetProvider::class.java)

        fun redraw(context: Context) {
            val manager = AppWidgetManager.getInstance(context)
            val refreshing = RemoteViews(context.packageName, R.layout.hw_widget)
            refreshing.setTextViewText(R.id.hw_refresh, context.getString(R.string.hw_refresh))
            manager.getAppWidgetIds(component(context)).forEach {
                manager.partiallyUpdateAppWidget(it, refreshing)
                HomeDraw.draw(context, manager, it)
            }
        }
    }
}
