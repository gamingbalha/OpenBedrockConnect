package org.openbedrockconnect.app

import android.Manifest
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.provider.Settings
import androidx.activity.ComponentActivity
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.contract.ActivityResultContracts.CreateDocument
import androidx.activity.result.contract.ActivityResultContracts.OpenDocument
import androidx.activity.result.contract.ActivityResultContracts.RequestMultiplePermissions
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.repeatOnLifecycle
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.openbedrockconnect.app.ui.Banner
import org.openbedrockconnect.app.ui.BlockButton
import org.openbedrockconnect.app.ui.HelpScreen
import org.openbedrockconnect.app.ui.LicencesScreen
import org.openbedrockconnect.app.ui.ListActions
import org.openbedrockconnect.app.ui.ListScreen
import org.openbedrockconnect.app.ui.LocalColors
import org.openbedrockconnect.app.ui.MainButton
import org.openbedrockconnect.app.ui.Message
import org.openbedrockconnect.app.ui.ObcTheme
import org.openbedrockconnect.app.ui.ServerForm
import org.openbedrockconnect.app.ui.StopSetting
import org.openbedrockconnect.app.ui.Window
import java.io.ByteArrayOutputStream
import java.io.IOException

private const val MAX_IMPORT = 1 shl 20

// Which window is open. A server's ID means that it is being edited.
private const val ADD = "add"
private const val SETTINGS = "settings"
private const val HELP = "help"
private const val LICENCES = "licences"
private const val EXPLAIN = "explain"
private const val REFUSED = "refused"

private const val ALL = "" // instead of a server's ID: start all

class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        val engine = (application as ObcApplication).engine
        setContent { ObcTheme { App(engine) } }
    }

    @Composable
    private fun App(engine: Engine) {
        var state by remember { mutableStateOf<UiState?>(null) }
        var broken by remember { mutableStateOf<String?>(null) }
        var message by remember { mutableStateOf<Message?>(null) }
        var window by rememberSaveable { mutableStateOf<String?>(null) }
        var wanted by rememberSaveable { mutableStateOf(ALL) } // what to start once Android's question is answered
        val switching = remember { mutableStateMapOf<String, Boolean>() }
        val scope = rememberCoroutineScope()

        suspend fun refresh() {
            try {
                state = engine.state()
                broken = null
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) { // only opening the list can fail
                broken = e.message
            }
        }

        // attempt returns the reason if the call did not work.
        suspend fun attempt(call: suspend () -> Unit): String? {
            val reason = try {
                call()
                null
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                e.message ?: e.toString()
            }
            refresh()
            return reason
        }

        fun act(call: suspend () -> Unit) {
            scope.launch { message = attempt(call)?.let { Message(it, true) } }
        }

        fun startNow(id: String) {
            val favs = state?.favourites.orEmpty().filter { !it.running && (id == ALL || it.id == id) }
            message = null
            WorldsService.start(this, id.ifEmpty { null })
            favs.forEach { switching[it.id] = true }
            scope.launch {
                try { // the service starts them; give it 2 s, then show how things really are
                    for (i in 1..10) {
                        delay(200)
                        refresh()
                        if (favs.all { f -> state?.favourites.orEmpty().any { it.id == f.id && it.running } }) break
                    }
                } finally {
                    favs.forEach { switching.remove(it.id) }
                }
            }
        }

        val ask = rememberLauncherForActivityResult(RequestMultiplePermissions()) {
            if (mayUseLocalNetwork()) startNow(wanted) else window = REFUSED
        }

        fun start(id: String) {
            wanted = id
            when {
                !mayUseLocalNetwork() -> window = EXPLAIN
                // Once refused, Android would show the question a second time. The app works without notifications.
                Build.VERSION.SDK_INT >= 33 && !has(Manifest.permission.POST_NOTIFICATIONS) &&
                    !shouldShowRequestPermissionRationale(Manifest.permission.POST_NOTIFICATIONS) ->
                    ask.launch(arrayOf(Manifest.permission.POST_NOTIFICATIONS))
                else -> startNow(id)
            }
        }

        val importFile = rememberLauncherForActivityResult(OpenDocument()) { uri ->
            if (uri != null) scope.launch {
                var n = 0
                message = attempt { n = engine.importFile(read(uri)) }?.let { Message(it, true) }
                    ?: Message("Imported. You now have ${count(n, "server")}.", false)
            }
        }
        val exportFile = rememberLauncherForActivityResult(CreateDocument("application/json")) { uri ->
            if (uri != null) act { write(uri, engine.exportFile()) }
        }

        LaunchedEffect(engine) {
            repeatOnLifecycle(Lifecycle.State.STARTED) {
                while (true) {
                    refresh()
                    delay(2000)
                }
            }
        }

        val s = state
        val reason = broken
        if (reason != null) {
            Box(Modifier.fillMaxSize().background(LocalColors.current.page).safeDrawingPadding().verticalScroll(rememberScrollState()).padding(12.dp)) {
                Banner("Your saved servers can't be read: $reason", LocalColors.current.bad)
            }
            return
        }
        if (s == null) {
            Box(Modifier.fillMaxSize().background(LocalColors.current.page))
            return
        }

        ListScreen(s, message, switching, ListActions(
            add = { window = ADD },
            edit = { window = it.id },
            switch = { f, on -> if (on) start(f.id) else act { engine.stop(f.id) } },
            startAll = { start(ALL) },
            stopAll = { act { engine.stop(null) } },
            importFile = { importFile.launch(arrayOf("*/*")) },
            exportFile = { exportFile.launch("open-bedrock-connect-favourites.json") },
            notices = {
                val on = !s.update.ask
                scope.launch {
                    message = attempt { engine.setAsk(on) }?.let { Message(it, true) }
                        ?: Message("Update notices are ${if (on) "on" else "off"}.", false)
                }
            },
            settings = { window = SETTINGS },
            help = { window = HELP },
        ))
        val close = { window = null }
        when (val w = window) {
            null -> {}
            ADD -> ServerForm(null, { n, h, p -> attempt { engine.create(n, h, p) } }, { null }, close)
            SETTINGS -> StopSetting(s.stop, { attempt { engine.setStop(it) } }, close)
            HELP -> HelpScreen({ window = LICENCES }, close)
            LICENCES -> LicencesScreen(produceState("") { value = engine.licences() }.value) { window = HELP }
            EXPLAIN -> Question(
                "Android now asks about nearby devices. Please allow it: consoles can't see your worlds without it. " +
                    "The app uses it only to talk to consoles in this WiFi.", "Continue", close,
            ) {
                close()
                ask.launch(arrayOf(Manifest.permission.ACCESS_LOCAL_NETWORK, Manifest.permission.POST_NOTIFICATIONS))
            }
            REFUSED -> Question(
                "Consoles can't see your worlds, because Android blocks this app from the local network. " +
                    "Open the settings, go to the permissions and allow \"${nearbyDevices()}\".", "Open settings", close,
            ) {
                close()
                startActivity(Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.fromParts("package", packageName, null)))
            }
            else -> s.favourites.find { it.id == w }?.let { f ->
                ServerForm(f, { n, h, p -> attempt { engine.edit(f.id, n, h, p) } }, { attempt { engine.remove(f.id) } }, close)
            }
        }
    }

    private fun has(permission: String) = checkSelfPermission(permission) == PackageManager.PERMISSION_GRANTED

    /** Android asks about the local network since Android 17. */
    private fun mayUseLocalNetwork() = Build.VERSION.SDK_INT < 37 || has(Manifest.permission.ACCESS_LOCAL_NETWORK)

    /** Android's own name for the permission, in the phone's language. */
    private fun nearbyDevices(): CharSequence = try {
        packageManager.getPermissionGroupInfo("android.permission-group.NEARBY_DEVICES", 0).loadLabel(packageManager)
    } catch (_: PackageManager.NameNotFoundException) {
        "Nearby devices"
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Question(text: String, yes: String, close: () -> Unit, onYes: () -> Unit) = Window("", close) {
    Text(text)
    FlowRow(horizontalArrangement = Arrangement.spacedBy(10.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
        MainButton(yes, onClick = onYes)
        BlockButton("Cancel", onClick = close)
    }
}

/** Reads at most one byte more than Go accepts, so that Go refuses a larger file with its own text. */
private suspend fun Context.read(uri: Uri): ByteArray = withContext(Dispatchers.IO) {
    val out = ByteArrayOutputStream()
    (contentResolver.openInputStream(uri) ?: throw IOException("the file can't be opened")).use { file ->
        val buf = ByteArray(64 shl 10)
        while (out.size() <= MAX_IMPORT) {
            val n = file.read(buf, 0, minOf(buf.size, MAX_IMPORT + 1 - out.size()))
            if (n <= 0) break
            out.write(buf, 0, n)
        }
    }
    out.toByteArray()
}

private suspend fun Context.write(uri: Uri, data: ByteArray) = withContext(Dispatchers.IO) {
    (contentResolver.openOutputStream(uri, "wt") ?: throw IOException("the file can't be written")).use { it.write(data) }
}
