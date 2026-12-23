package org.openbedrockconnect.app

import android.annotation.SuppressLint
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.net.wifi.WifiManager
import android.os.PowerManager
import android.util.Log
import androidx.core.app.NotificationCompat
import androidx.core.app.ServiceCompat
import androidx.core.content.ContextCompat
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.MainScope
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/** Keeps the app alive while LAN worlds run, also with the screen off. */
class WorldsService : Service() {
    private val engine get() = (application as ObcApplication).engine
    private val scope = MainScope()
    private var finished = 0 // ID of the last start command whose world is started or has failed
    private var shown = 0 // worlds in the notification

    private val multicast by lazy { // without it the WiFi chip drops the consoles' searches
        getSystemService(WifiManager::class.java).createMulticastLock("obc:worlds").apply { setReferenceCounted(false) }
    }
    private val awake by lazy {
        getSystemService(PowerManager::class.java).newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "obc:worlds").apply { setReferenceCounted(false) }
    }

    override fun onBind(intent: Intent?) = null

    override fun onCreate() {
        super.onCreate()
        getSystemService(NotificationManager::class.java).createNotificationChannel(
            NotificationChannel(CHANNEL, "Running LAN worlds", NotificationManager.IMPORTANCE_LOW),
        )
        scope.launch {
            while (true) {
                delay(2000)
                update()
            }
        }
    }

    @SuppressLint("WakelockTimeout") // the worlds stop by the user's setting, and onDestroy releases it
    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        ServiceCompat.startForeground(this, NOTIFICATION, notification(), ServiceInfo.FOREGROUND_SERVICE_TYPE_CONNECTED_DEVICE)
        multicast.acquire()
        awake.acquire()
        val id = intent?.getStringExtra(EXTRA_ID)
        val stop = intent?.action == ACTION_STOP
        scope.launch {
            try {
                if (stop) engine.stop(null) else engine.start(id)
            } catch (e: Exception) { // the screen shows the reason from the next state
                Log.w("obc", "start or stop failed: ${e.message}")
            }
            finished = startId
            update()
        }
        return START_NOT_STICKY
    }

    private suspend fun update() {
        val done = finished
        val n = try { engine.running() } catch (_: Exception) { 0 } // fails only if the saved list can't be read
        if (n == 0) {
            if (done != 0) stopSelf(done) // Android ignores this when a newer start command has arrived
        } else if (n != shown) {
            shown = n
            getSystemService(NotificationManager::class.java).notify(NOTIFICATION, notification())
        }
    }

    private fun notification(): Notification {
        val open = PendingIntent.getActivity(this, 0, Intent(this, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE)
        val stop = PendingIntent.getService(this, 0, Intent(this, WorldsService::class.java).setAction(ACTION_STOP), PendingIntent.FLAG_IMMUTABLE)
        return NotificationCompat.Builder(this, CHANNEL)
            .setSmallIcon(R.drawable.ic_notification)
            .setContentTitle(if (shown == 0) "Starting" else "$shown LAN ${if (shown == 1) "world" else "worlds"} running")
            .setContentIntent(open)
            .addAction(0, "Stop all", stop)
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .setCategory(NotificationCompat.CATEGORY_SERVICE)
            .setForegroundServiceBehavior(NotificationCompat.FOREGROUND_SERVICE_IMMEDIATE)
            .build()
    }

    override fun onDestroy() {
        scope.cancel()
        val engine = engine
        // Queued now, so it comes before the start of a new service.
        CoroutineScope(engine.worker).launch {
            try { // when none runs, a stop would only erase why the last start failed
                if (engine.running() > 0) engine.stop(null)
            } catch (e: Exception) {
                Log.w("obc", "stop failed: ${e.message}")
            }
        }
        multicast.release()
        awake.release()
        super.onDestroy()
    }

    companion object {
        private const val CHANNEL = "worlds"
        private const val NOTIFICATION = 1
        private const val EXTRA_ID = "id"
        private const val ACTION_STOP = "stop"

        /** Starts one LAN world, or all when id is null. This is the only way worlds are started. */
        fun start(context: Context, id: String?) =
            ContextCompat.startForegroundService(context, Intent(context, WorldsService::class.java).putExtra(EXTRA_ID, id))
    }
}
