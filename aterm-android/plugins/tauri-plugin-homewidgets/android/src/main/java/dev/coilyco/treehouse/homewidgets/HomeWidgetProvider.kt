package dev.coilyco.treehouse.homewidgets

import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.ComponentName
import android.content.Context
import android.content.Intent

class HomeWidgetProvider : AppWidgetProvider() {
    override fun onUpdate(context: Context, manager: AppWidgetManager, slots: IntArray) {
        slots.forEach { HomeDraw.draw(context, manager, it) }
    }

    override fun onDeleted(context: Context, slots: IntArray) {
        slots.forEach { HomeStore.drop(context, it) }
    }

    // A widget added in the app skips the picker, so Android names its slot here.
    override fun onReceive(context: Context, intent: Intent) {
        if (intent.action != PINNED) return super.onReceive(context, intent)
        val slot = intent.getIntExtra(AppWidgetManager.EXTRA_APPWIDGET_ID, AppWidgetManager.INVALID_APPWIDGET_ID)
        val host = intent.getStringExtra("host") ?: return
        val id = intent.getStringExtra("id") ?: return
        if (slot == AppWidgetManager.INVALID_APPWIDGET_ID) return
        HomeStore.show(context, slot, host, id)
        HomeDraw.draw(context, AppWidgetManager.getInstance(context), slot)
    }

    companion object {
        const val PINNED = "dev.coilyco.treehouse.homewidgets.PINNED"

        fun component(context: Context) = ComponentName(context, HomeWidgetProvider::class.java)

        fun redraw(context: Context) {
            val manager = AppWidgetManager.getInstance(context)
            manager.getAppWidgetIds(component(context)).forEach { HomeDraw.draw(context, manager, it) }
        }
    }
}
