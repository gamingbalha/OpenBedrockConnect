package org.openbedrockconnect.app

import android.content.Context
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import mobile.App
import mobile.Mobile
import java.util.Locale

/**
 * The only way into Go. Every call runs on one worker, one at a time and in order, never on the main
 * thread. Go's errors arrive as exceptions with Go's text. If the saved list can't be read, every call fails.
 */
class Engine(context: Context) {
    val worker: CoroutineDispatcher = Dispatchers.IO.limitedParallelism(1)

    private val dir = context.noBackupFilesDir.path // Android leaves this folder out of backups
    private val version = context.packageManager.getPackageInfo(context.packageName, 0).versionName.orEmpty()
    private var app: App? = null // only used on worker

    private suspend fun <T> go(call: App.() -> T): T =
        withContext(worker) { (app ?: Mobile.open(dir, version).also { app = it }).call() }

    suspend fun state(): UiState = go { parseState(state()) }
    suspend fun running(): Int = go { running().toInt() }
    suspend fun create(name: String, host: String, port: Int) = go { create(name, host, port.toLong()) }
    suspend fun edit(id: String, name: String, host: String, port: Int) = go { edit(id, name, host, port.toLong()) }
    suspend fun remove(id: String) = go { remove(id) }
    /** null = all. Only WorldsService calls this, because worlds need the service to stay alive. */
    suspend fun start(id: String?) = go { if (id == null) startAll() else start(id) }
    /** null = all */
    suspend fun stop(id: String?) = go { if (id == null) stopAll() else stop(id) }
    suspend fun exportFile(): ByteArray = go { exportFile() }
    suspend fun importFile(data: ByteArray): Int = go { importFile(data).toInt() }
    suspend fun setStop(rule: StopRule) = go { setStop(rule.after.name.lowercase(Locale.ROOT), rule.minutes.toLong()) }
    suspend fun setAsk(on: Boolean) = go { setAsk(on) }
    suspend fun licences(): String = withContext(worker) { Mobile.licences() }
}
