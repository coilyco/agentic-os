package dev.coilyco.treehouse.push

import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat

/** Shows a push, and carries what a tap needs back to the app in the launch intent. */
object PushNotifier {
    private const val ALERT = "treehouse-push-alert"
    private const val QUIET = "treehouse-push-quiet"
    private const val KEYS = "treehouse-push-keys"
    private const val NOTES = "treehouse-push-notes"
    // One notification per tag, so a second push for a seat replaces the first.
    // A note's tag carries its own id, so two notes never replace each other.
    private const val ID = 1
    private const val EXTRA = "dev.coilyco.treehouse.push."
    const val OPEN = EXTRA + "OPEN"
    const val TAP = EXTRA + "tap"
    const val KIND = EXTRA + "kind"
    const val DAEMON_ID = EXTRA + "daemon_id"
    const val SESSION = EXTRA + "session"
    const val PAGE = EXTRA + "page"
    const val TAG = EXTRA + "tag"
    /** Approve or deny, from an approval's buttons (COI-3960). The app signs it. */
    const val CHOICE = EXTRA + "choice"
    const val ID_FOR_CANCEL = ID

    fun show(context: Context, message: PushMessage) {
        val manager = NotificationManagerCompat.from(context)
        // No permission: the person said no to the page's one ask.
        if (!manager.areNotificationsEnabled()) return
        channels(context)
        val builder = NotificationCompat.Builder(context, channel(message))
            .setSmallIcon(smallIcon(context))
            .setContentTitle(message.title)
            .setContentText(message.body)
            .setStyle(NotificationCompat.BigTextStyle().bigText(message.body))
            .setCategory(NotificationCompat.CATEGORY_MESSAGE)
            .setPriority(if (message.quiet) NotificationCompat.PRIORITY_LOW else NotificationCompat.PRIORITY_HIGH)
            .setSilent(message.quiet)
            .setAutoCancel(true)
            .setContentIntent(tapIntent(context, message, null))
        // Each button opens the app, which asks the key to sign. Unlock comes first,
        // so a locked phone on a table cannot answer.
        if (message.kind == "approval") {
            for ((choice, label) in listOf("deny" to "Deny", "approve" to "Approve")) {
                val action = NotificationCompat.Action.Builder(0, label, tapIntent(context, message, choice))
                    .setAuthenticationRequired(true)
                    .build()
                builder.addAction(action)
            }
        }
        val notification = builder.build()
        try {
            manager.notify(message.tag, ID, notification)
        } catch (e: SecurityException) {
            // The permission went away between the check and the post.
        }
    }

    private fun channel(message: PushMessage) = when (message.lane) {
        PushMessage.Lane.KEYS -> KEYS
        PushMessage.Lane.QUIET -> QUIET
        PushMessage.Lane.NOTES -> NOTES
        PushMessage.Lane.ALERT -> ALERT
    }

    private fun channels(context: Context) {
        val system = context.getSystemService(NotificationManager::class.java) ?: return
        system.createNotificationChannel(
            NotificationChannel(ALERT, "Seats asking", NotificationManager.IMPORTANCE_HIGH),
        )
        system.createNotificationChannel(
            NotificationChannel(QUIET, "Seats done", NotificationManager.IMPORTANCE_LOW),
        )
        system.createNotificationChannel(
            NotificationChannel(KEYS, "Keys and approvals", NotificationManager.IMPORTANCE_HIGH),
        )
        system.createNotificationChannel(
            NotificationChannel(NOTES, "Notes", NotificationManager.IMPORTANCE_HIGH),
        )
    }

    // The flat canopy the build copies in (COI-3613), else the launcher icon.
    private fun smallIcon(context: Context): Int {
        val canopy = context.resources.getIdentifier("ic_stat_treehouse", "drawable", context.packageName)
        return if (canopy != 0) canopy else context.applicationInfo.icon
    }

    private fun tapIntent(context: Context, message: PushMessage, choice: String?): PendingIntent? {
        val launch = context.packageManager.getLaunchIntentForPackage(context.packageName) ?: return null
        // Its own action, or Android resumes the launcher's task and drops the extras.
        launch.action = OPEN
        launch.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        launch.putExtra(TAP, true)
        launch.putExtra(KIND, message.kind)
        launch.putExtra(DAEMON_ID, message.daemonId)
        launch.putExtra(SESSION, message.session)
        launch.putExtra(PAGE, message.page)
        launch.putExtra(TAG, message.tag)
        if (choice != null) launch.putExtra(CHOICE, choice)
        return PendingIntent.getActivity(
            context,
            // A request code per button, or the three intents collapse into one.
            (message.tag + (choice ?: "")).hashCode(),
            launch,
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
        )
    }
}
