package dev.coilyco.treehouse.homewidgets

import android.content.Context
import org.json.JSONArray
import org.json.JSONObject

/** One widget as the page worded it, and the host it came from. */
class Tile(val host: String, val json: JSONObject) {
    val id: String get() = json.optString("id")
    val title: String get() = json.optString("title")
}

// The page's last copy of each host's widgets, and which one each home-screen slot shows.
// It is a cache: the daemon stays the owner, and uninstalling the app drops it.
object HomeStore {
    private fun prefs(context: Context) = context.getSharedPreferences("treehouse.homewidgets", Context.MODE_PRIVATE)

    fun keep(context: Context, host: String, tiles: String) {
        JSONArray(tiles)
        prefs(context).edit().putString("host:$host", tiles).apply()
    }

    fun all(context: Context): List<Tile> = prefs(context).all.entries
        .filter { it.key.startsWith("host:") }
        .flatMap { (key, value) -> tiles(key.removePrefix("host:"), value as? String) }

    fun find(context: Context, host: String, id: String): Tile? =
        tiles(host, prefs(context).getString("host:$host", null)).firstOrNull { it.id == id }

    fun show(context: Context, slot: Int, host: String, id: String) {
        prefs(context).edit().putString("slot:$slot", "$host\n$id").apply()
    }

    fun shown(context: Context, slot: Int): Tile? {
        val (host, id) = prefs(context).getString("slot:$slot", null)?.split('\n', limit = 2)
            ?.takeIf { it.size == 2 } ?: return null
        return find(context, host, id)
    }

    fun drop(context: Context, slot: Int) {
        prefs(context).edit().remove("slot:$slot").apply()
    }

    private fun tiles(host: String, raw: String?): List<Tile> = try {
        val list = JSONArray(raw ?: "[]")
        (0 until list.length()).mapNotNull { list.optJSONObject(it) }.map { Tile(host, it) }
    } catch (e: org.json.JSONException) {
        emptyList()
    }
}
