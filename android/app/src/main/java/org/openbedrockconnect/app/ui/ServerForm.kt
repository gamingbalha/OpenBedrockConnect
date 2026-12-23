package org.openbedrockconnect.app.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.defaultMinSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.LocalTextStyle
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.launch
import org.openbedrockconnect.app.Fav

/** Adds a server, or edits fav. save and delete return why it did not work, or null. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun ServerForm(fav: Fav?, save: suspend (String, String, Int) -> String?, delete: suspend () -> String?, close: () -> Unit) {
    var name by rememberSaveable { mutableStateOf(fav?.name.orEmpty()) }
    var host by rememberSaveable { mutableStateOf(fav?.host.orEmpty()) }
    var port by rememberSaveable { mutableStateOf((fav?.port ?: 19132).toString()) }
    var error by rememberSaveable { mutableStateOf("") }
    var asking by rememberSaveable { mutableStateOf(false) }
    var busy by remember { mutableStateOf(false) }
    val scope = rememberCoroutineScope()
    fun send(call: suspend () -> String?) {
        if (busy) return
        busy = true
        scope.launch {
            error = call().orEmpty()
            busy = false
            if (error.isEmpty()) close()
        }
    }
    fun save() = send { save(name, host, port.toIntOrNull() ?: 0) }

    Window(if (fav == null) "Add server" else "Edit server", close) {
        Field("Name (shown on consoles)", name, KeyboardOptions(KeyboardCapitalization.Sentences, imeAction = ImeAction.Next)) { name = it.take(32) }
        Field("Address (hostname or IP)", host, KeyboardOptions(autoCorrectEnabled = false, keyboardType = KeyboardType.Uri, imeAction = ImeAction.Next)) { host = it }
        Field("Port", port, KeyboardOptions(keyboardType = KeyboardType.Number, imeAction = ImeAction.Done), Modifier.width(128.dp), ::save) {
            port = it.filter(Char::isDigit).take(5)
        }
        ErrorText(error)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(10.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            MainButton("Save", enabled = !busy) { save() }
            BlockButton("Cancel", onClick = close)
            if (fav != null) BlockButton("Delete", color = LocalColors.current.bad, enabled = !busy) { asking = true }
        }
    }
    if (asking && fav != null) Window("", { asking = false }) {
        Text("Delete \"${fav.name}\"? Its LAN world disappears from all consoles.")
        FlowRow(horizontalArrangement = Arrangement.spacedBy(10.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            BlockButton("Delete", color = LocalColors.current.bad, description = "Delete ${fav.name}") { asking = false; send(delete) }
            BlockButton("Cancel") { asking = false }
        }
    }
}

@Composable
private fun Field(label: String, value: String, options: KeyboardOptions, modifier: Modifier = Modifier.fillMaxWidth(), done: () -> Unit = {}, onChange: (String) -> Unit) {
    val c = LocalColors.current
    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
        Text(label, fontSize = 12.5.sp, fontWeight = FontWeight.SemiBold)
        BasicTextField(
            value, onChange,
            modifier.semantics { contentDescription = label }.block(c.field, sunken = true).defaultMinSize(minHeight = 48.dp).padding(14.dp, 13.dp, 14.dp, 11.dp),
            textStyle = LocalTextStyle.current, singleLine = true, keyboardOptions = options,
            keyboardActions = KeyboardActions(onDone = { done() }), cursorBrush = SolidColor(c.text),
        )
    }
}
