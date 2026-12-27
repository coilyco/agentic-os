package dev.coilyco.treehouse.homewidgets

import android.app.Activity
import android.appwidget.AppWidgetManager
import android.content.Intent
import android.os.Bundle
import android.widget.ArrayAdapter
import android.widget.ListView
import android.widget.TextView

// What Android opens when a person drags the Treehouse widget out of the system picker.
class HomePickActivity : Activity() {
    override fun onCreate(saved: Bundle?) {
        super.onCreate(saved)
        setResult(RESULT_CANCELED)
        val manager = AppWidgetManager.getInstance(this)
        val slot = intent.getIntExtra(AppWidgetManager.EXTRA_APPWIDGET_ID, AppWidgetManager.INVALID_APPWIDGET_ID)
        // Any app may start this screen, so only a slot this widget holds is filled.
        if (slot !in manager.getAppWidgetIds(HomeWidgetProvider.component(this))) return finish()
        setContentView(R.layout.hw_pick)
        val tiles = HomeStore.all(this).sortedBy { it.title.lowercase() }
        val note = findViewById<TextView>(R.id.hw_note)
        note.setText(if (tiles.isEmpty()) R.string.hw_none else R.string.hw_how_often)
        val list = findViewById<ListView>(R.id.hw_list)
        list.adapter = ArrayAdapter(this, android.R.layout.simple_list_item_1, tiles.map { it.title })
        list.setOnItemClickListener { _, _, position, _ ->
            val tile = tiles[position]
            HomeStore.show(this, slot, tile.host, tile.id)
            HomeDraw.draw(this, manager, slot)
            HomeRefresh.keepUp(this)
            setResult(RESULT_OK, Intent().putExtra(AppWidgetManager.EXTRA_APPWIDGET_ID, slot))
            finish()
        }
    }
}
