package dev.coilyco.treehouse

import android.content.Intent
import android.view.View
import android.webkit.JavascriptInterface
import android.webkit.WebView
import androidx.core.view.ViewCompat
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat

// Replaces the activity Tauri generates (scripts/ci/aterm-android.sh, ime-patch).
class MainActivity : TauriActivity() {
  // The page's theme (COI-3554) sets the bar icons: dark ones on a light page.
  private inner class TreehouseTheme {
    @JavascriptInterface
    fun set(theme: String) {
      runOnUiThread {
        val bars = WindowCompat.getInsetsController(window, window.decorView)
        bars.isAppearanceLightStatusBars = theme == "light"
        bars.isAppearanceLightNavigationBars = theme == "light"
      }
    }
  }

  // The page reads the window's bar and cutout insets here, since the WebView can report
  // none while it draws under them (COI-3907). "top,right,bottom,left" in CSS pixels.
  @Volatile private var safe = "0,0,0,0"

  private inner class TreehouseInsets {
    @JavascriptInterface
    fun get(): String = safe
  }

  // A cold push tap arrives here before any plugin is registered, so a plugin reads it
  // from the activity's intent at load instead (COI-3750).
  override fun onNewIntent(intent: Intent) {
    setIntent(intent)
    super.onNewIntent(intent)
  }

  // Edge to edge on Android 15 puts the keyboard over the message box (COI-3575). Pad the
  // content by the part it covers, none if the window already resizes.
  override fun onWebViewCreate(webView: WebView) {
    super.onWebViewCreate(webView)
    webView.addJavascriptInterface(TreehouseTheme(), "TreehouseTheme")
    webView.addJavascriptInterface(TreehouseInsets(), "TreehouseInsets")
    val content = findViewById<View>(android.R.id.content)
    ViewCompat.setOnApplyWindowInsetsListener(content) { view, insets ->
      val keyboard = insets.getInsets(WindowInsetsCompat.Type.ime()).bottom
      val where = IntArray(2)
      view.getLocationOnScreen(where)
      val covered = (where[1] + view.height - (view.rootView.height - keyboard)).coerceAtLeast(0)
      view.setPadding(view.paddingLeft, view.paddingTop, view.paddingRight, covered)
      // Only the part of a bar over the page counts, so a window inside the bars sends
      // zeros. With the keyboard up its padding already clears the bottom.
      val bars = insets.getInsets(WindowInsetsCompat.Type.systemBars() or WindowInsetsCompat.Type.displayCutout())
      val density = resources.displayMetrics.density
      val root = view.rootView
      val top = (bars.top - where[1]).coerceAtLeast(0)
      val left = (bars.left - where[0]).coerceAtLeast(0)
      val right = (where[0] + view.width - (root.width - bars.right)).coerceAtLeast(0)
      val bottom = if (covered > 0) 0 else (where[1] + view.height - (root.height - bars.bottom)).coerceAtLeast(0)
      val next = listOf(top, right, bottom, left).joinToString(",") { "%.1f".format(java.util.Locale.ROOT, it / density) }
      if (next != safe) {
        safe = next
        webView.post { webView.evaluateJavascript("window.__treehouseInsets && window.__treehouseInsets()", null) }
      }
      insets
    }
    ViewCompat.requestApplyInsets(content)
  }
}
