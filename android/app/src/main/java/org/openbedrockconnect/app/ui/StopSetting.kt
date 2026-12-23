package org.openbedrockconnect.app.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.defaultMinSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.launch
import org.openbedrockconnect.app.StopAfter
import org.openbedrockconnect.app.StopRule
import org.openbedrockconnect.app.durationText

/** save returns why it did not work, or null. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun StopSetting(rule: StopRule, save: suspend (StopRule) -> String?, close: () -> Unit) {
    var after by rememberSaveable { mutableStateOf(rule.after) }
    var minutes by rememberSaveable { mutableIntStateOf(rule.minutes) }
    var error by rememberSaveable { mutableStateOf("") }
    val scope = rememberCoroutineScope()
    val gap = Arrangement.spacedBy(8.dp)

    Window("When worlds stop by themselves", close) {
        Column(Modifier.selectableGroup(), gap) {
            Choice(after == StopAfter.TIME, "After a time:", "${durationText(minutes)}. Each world stops this long after you switch it on.") { after = StopAfter.TIME }
            if (after == StopAfter.TIME) FlowRow(Modifier.padding(start = 36.dp), gap, gap) {
                for (m in listOf(15, 30, 60, 120, 240, 480)) {
                    val c = LocalColors.current
                    val on = m == minutes
                    BlockButton(durationText(m), Modifier.semantics { selected = on }, if (on) c.green else c.plain, if (on) c.onGreen else c.text) { minutes = m }
                }
            }
            Choice(after == StopAfter.JOIN, "After a player has joined.", "The world stops one minute later. A second player can still follow in that minute.") { after = StopAfter.JOIN }
            Choice(after == StopAfter.NEVER, "Always on.", "Worlds run until you stop them.") { after = StopAfter.NEVER }
        }
        Text("In every case, all worlds stop one minute after this phone has left the WiFi, and when you swipe this app away. Games that are already running go on.")
        ErrorText(error)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(10.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            MainButton("Save") {
                scope.launch {
                    error = save(StopRule(after, minutes)).orEmpty()
                    if (error.isEmpty()) close()
                }
            }
            BlockButton("Cancel", onClick = close)
        }
    }
}

@Composable
private fun Choice(on: Boolean, title: String, text: String, choose: () -> Unit) {
    val c = LocalColors.current
    Row(Modifier.fillMaxWidth().selectable(on, role = Role.RadioButton, onClick = choose).defaultMinSize(minHeight = 48.dp).padding(vertical = 4.dp),
        Arrangement.spacedBy(12.dp)) {
        Box(Modifier.size(24.dp).background(c.field).border(Border, c.muted).drawBehind {
            if (on) (7.dp.toPx()).let { drawRect(c.ok, Offset(it, it), Size(size.width - 2 * it, size.height - 2 * it)) }
        })
        Text(buildAnnotatedString {
            withStyle(SpanStyle(fontWeight = FontWeight.Bold)) { append(title) }
            append(" $text")
        })
    }
}
