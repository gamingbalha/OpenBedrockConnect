package org.openbedrockconnect.app

import android.Manifest
import android.app.ActivityManager
import android.app.NotificationManager
import android.os.Build
import android.os.SystemClock
import androidx.test.platform.app.InstrumentationRegistry
import kotlinx.coroutines.runBlocking

/** What the tests share: the app with an empty list, the default setting and all permissions. */
object Phone {
    val context = InstrumentationRegistry.getInstrumentation().targetContext.applicationContext as ObcApplication
    val engine get() = context.engine

    fun prepare() {
        val ui = InstrumentationRegistry.getInstrumentation().uiAutomation
        if (Build.VERSION.SDK_INT >= 33) ui.grantRuntimePermission(context.packageName, Manifest.permission.POST_NOTIFICATIONS)
        if (Build.VERSION.SDK_INT >= 37) ui.grantRuntimePermission(context.packageName, Manifest.permission.ACCESS_LOCAL_NETWORK)
        runBlocking {
            engine.stop(null)
            engine.state().favourites.forEach { engine.remove(it.id) }
            engine.setStop(StopRule(StopAfter.TIME, 120))
        }
        check(waitFor(10) { !serviceRuns() }) { "the service of the last test still runs" }
    }

    fun running() = runBlocking { engine.running() }

    fun addServer(name: String): String = runBlocking {
        engine.create(name, "example.invalid", 19132)
        engine.state().favourites.last().id
    }

    @Suppress("DEPRECATION") // still returns the app's own services
    fun serviceRuns() = context.getSystemService(ActivityManager::class.java).getRunningServices(100)
        .any { it.service.className == WorldsService::class.java.name }

    fun notificationTitle(): String? = context.getSystemService(NotificationManager::class.java).activeNotifications
        .firstOrNull()?.notification?.extras?.getCharSequence("android.title")?.toString()

    fun waitFor(seconds: Int, ok: () -> Boolean): Boolean {
        val end = SystemClock.elapsedRealtime() + seconds * 1000L
        while (!ok()) {
            if (SystemClock.elapsedRealtime() > end) return false
            Thread.sleep(50)
        }
        return true
    }
}
