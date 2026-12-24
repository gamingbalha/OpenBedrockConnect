package org.openbedrockconnect.app.ui

import android.text.format.DateFormat
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.WindowInsetsSides
import androidx.compose.foundation.layout.displayCutout
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.only
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawing
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.systemBars
import androidx.compose.foundation.layout.union
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.RectangleShape
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.LinkAnnotation
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextLinkStyles
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.withLink
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import org.openbedrockconnect.app.Fav
import org.openbedrockconnect.app.R
import org.openbedrockconnect.app.StopRule
import org.openbedrockconnect.app.Tone
import org.openbedrockconnect.app.UiState
import org.openbedrockconnect.app.Update
import org.openbedrockconnect.app.pictureOf
import org.openbedrockconnect.app.statusOf
import org.openbedrockconnect.app.stopLine
import java.util.Date
import kotlin.math.ceil

const val DISCLAIMER = "Not an official Minecraft product. Not approved by or associated with Mojang or Microsoft."
private const val PROJECT = "https://github.com/gamingbalha/OpenBedrockConnect"
private const val HINT_NEWER = "newer than this version" // as in web/static/app.js

/** What the list can ask for. */
class ListActions(
    val add: () -> Unit, val edit: (Fav) -> Unit, val switch: (Fav, Boolean) -> Unit, val startAll: () -> Unit, val stopAll: () -> Unit,
    val importFile: () -> Unit, val exportFile: () -> Unit, val notices: () -> Unit, val settings: () -> Unit, val help: () -> Unit,
)

/** A note above the list, for example what an import did. */
data class Message(val text: String, val bad: Boolean)

/** switching: ID → where the switch is going, while that is still under way. */
@Composable
fun ListScreen(state: UiState, message: Message?, switching: Map<String, Boolean>, actions: ListActions) {
    val c = LocalColors.current
    val sides = WindowInsets.safeDrawing.only(WindowInsetsSides.Horizontal)
    Column(Modifier.fillMaxSize().background(c.page)) {
        Header(state, actions)
        LazyColumn(
            Modifier.weight(1f).fillMaxWidth().windowInsetsPadding(sides),
            contentPadding = PaddingValues(12.dp, 20.dp, 12.dp, 12.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            val wide = Modifier.widthIn(max = 640.dp).fillMaxWidth()
            if (state.favourites.any { HINT_NEWER in it.info?.hint.orEmpty() }) item {
                val advice = if (state.update.latest) "There is no newer version of Open Bedrock Connect yet." else "Update Open Bedrock Connect."
                Box(wide) { Banner("A console with a newer Minecraft tried to join. $advice", c.why) }
            }
            if (state.update.newer.isNotEmpty()) item { UpdateNotice(state.update, wide) }
            if (state.note.isNotEmpty()) item { Box(wide) { Banner(state.note, c.why) } }
            if (message != null) item { Box(wide) { Banner(message.text, if (message.bad) c.bad else c.text) } }
            item { Head(state.favourites, wide, actions.add) }
            if (state.favourites.isEmpty()) item {
                Box(wide) { Banner("No servers yet. Add one to show it as a LAN world on your consoles.") }
            }
            items(state.favourites, key = { it.id }) { Server(it, state.stop, switching[it.id], wide, actions) }
        }
        Footer()
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun UpdateNotice(u: Update, modifier: Modifier) {
    val open = browser()
    Column(modifier.block(LocalColors.current.card).padding(16.dp, 13.dp, 16.dp, 17.dp), Arrangement.spacedBy(10.dp)) {
        Text("Version ${u.newer} is out. You have ${u.version}.", fontWeight = FontWeight.SemiBold)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(10.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            BlockButton("What is new") { open("$PROJECT/releases/latest") }
            MainButton("Download") { open("$PROJECT/releases/download/v${u.newer}/open-bedrock-connect-${u.newer}.apk") }
        }
    }
}

@Composable
private fun Header(state: UiState, actions: ListActions) {
    val c = LocalColors.current
    val own = state.update.version
    Box(Modifier.fillMaxWidth().background(c.card), contentAlignment = Alignment.BottomCenter) {
        Row(
            Modifier.windowInsetsPadding(WindowInsets.safeDrawing.only(WindowInsetsSides.Top + WindowInsetsSides.Horizontal))
                .widthIn(max = 664.dp).fillMaxWidth().padding(16.dp, 10.dp, 16.dp, 17.dp),
            horizontalArrangement = Arrangement.spacedBy(16.dp), verticalAlignment = Alignment.CenterVertically,
        ) {
            Column(Modifier.weight(1f)) {
                Heading("Open Bedrock Connect", size = 15f)
                Text("${if (own.isEmpty()) "Supports" else "Version $own, supports"} Minecraft ${state.supportedVersion}", color = c.muted, fontSize = 11.5.sp, lineHeight = 16.sp)
            }
            Menu(state.update, actions)
        }
        Column(Modifier.fillMaxWidth()) { // the lower edge of the block
            Box(Modifier.fillMaxWidth().height(5.dp).background(c.shade))
            Box(Modifier.fillMaxWidth().height(Border).background(c.line))
        }
    }
}

/** As on the web page: it stays at the bottom, the list scrolls behind it. */
@Composable
private fun Footer() {
    val c = LocalColors.current
    Column(Modifier.fillMaxWidth().background(c.card), horizontalAlignment = Alignment.CenterHorizontally) {
        Box(Modifier.fillMaxWidth().height(Border).background(c.line)) // the upper edge of the block
        Box(Modifier.fillMaxWidth().height(3.dp).background(c.shine))
        Row(
            Modifier.windowInsetsPadding(WindowInsets.systemBars.union(WindowInsets.displayCutout).only(WindowInsetsSides.Bottom + WindowInsetsSides.Horizontal))
                .widthIn(max = 664.dp).fillMaxWidth().padding(12.dp, 3.dp, 4.dp, 5.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Column(Modifier.weight(1f)) {
                val copyright = buildAnnotatedString {
                    append("Copyright © 2026 Ben Kasdaoui\n")
                    withLink(LinkAnnotation.Url(PROJECT, TextLinkStyles(SpanStyle(textDecoration = TextDecoration.Underline)))) { append("Open Bedrock Connect") }
                    append(", MIT License")
                }
                Text(copyright, color = c.muted, fontSize = 11.sp, lineHeight = 14.5.sp)
                Text(DISCLAIMER, color = c.muted, fontSize = 11.sp, lineHeight = 14.5.sp)
            }
            IconLink(R.drawable.ic_website, "Ben-Makes.com", "https://www.ben-makes.com")
            IconLink(R.drawable.ic_github, "Open Bedrock Connect on GitHub", PROJECT)
        }
    }
}

@Composable
private fun Menu(update: Update, actions: ListActions) {
    val c = LocalColors.current
    var open by remember { mutableStateOf(false) }
    Box {
        BlockButton("Menu") { open = true }
        DropdownMenu(open, { open = false }, shape = RectangleShape, containerColor = c.card, tonalElevation = 0.dp,
            shadowElevation = 0.dp, border = BorderStroke(Border, c.line)) {
            Column(Modifier.padding(horizontal = 12.dp, vertical = 4.dp).widthIn(min = 200.dp), Arrangement.spacedBy(6.dp)) {
                for ((text, action) in listOfNotNull(
                    "Start all" to actions.startAll, "Stop all" to actions.stopAll, "Import servers" to actions.importFile,
                    "Export servers" to actions.exportFile,
                    // Without a version of its own the app never asks for a newer one.
                    ("Update notices: ${if (update.ask) "on" else "off"}" to actions.notices).takeIf { update.version.isNotEmpty() },
                    "Settings" to actions.settings, "Help" to actions.help,
                )) BlockButton(text, Modifier.fillMaxWidth(), start = true) { open = false; action() }
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Head(favs: List<Fav>, modifier: Modifier, add: () -> Unit) {
    FlowRow(modifier.padding(bottom = 8.dp), Arrangement.SpaceBetween, Arrangement.spacedBy(12.dp), Alignment.Bottom) {
        Column {
            Heading("Servers", size = 21f)
            if (favs.isNotEmpty()) {
                Text("${favs.count { it.running }} of ${favs.size} shown on your consoles", color = LocalColors.current.muted, fontSize = 12.5.sp)
            }
        }
        MainButton("Add server", onClick = add)
    }
}

@Composable
private fun Server(f: Fav, rule: StopRule, switching: Boolean?, modifier: Modifier, actions: ListActions) {
    val c = LocalColors.current
    val context = LocalContext.current
    val s = statusOf(f)
    val off = !f.running && f.startError.isEmpty()
    val small = 12.5.sp
    Column(modifier.block(if (off) c.cardOff else c.card).padding(14.dp, 14.dp, 14.dp, 18.dp), Arrangement.spacedBy(10.dp)) {
        Row(horizontalArrangement = Arrangement.spacedBy(10.dp), verticalAlignment = Alignment.CenterVertically) {
            ServerPicture(f.name, off)
            Column(Modifier.weight(1f)) {
                Text(f.name, Modifier.semantics { heading() }, fontSize = 14.5.sp, fontWeight = FontWeight.Bold)
                Text("${f.host}:${f.port}", color = c.muted, fontSize = 11.5.sp, lineHeight = 16.sp, letterSpacing = 0.23.sp)
            }
            BlockSwitch(switching ?: f.running, "Show ${f.name} on consoles", switching == null) { actions.switch(f, it) }
        }
        Row(horizontalArrangement = Arrangement.spacedBy(10.dp), verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f)) {
                val color = when (s.tone) { Tone.GOOD -> c.ok; Tone.BAD -> c.bad; Tone.NEUTRAL -> c.text }
                if (s.main.isNotEmpty()) Text(s.main, color = color, fontWeight = FontWeight.Bold)
                val stop = stopLine(f, rule) { DateFormat.getTimeFormat(context).format(Date(it * 1000)) }
                for (line in listOf(s.facts, stop)) if (line.isNotEmpty()) Text(line, color = c.muted, fontSize = small, lineHeight = 16.5.sp)
            }
            BlockButton("Edit", Modifier.align(Alignment.Bottom), description = "Edit ${f.name}") { actions.edit(f) }
        }
        if (s.why.isNotEmpty()) Text(s.why, color = c.why, fontSize = small)
    }
}

@Composable
private fun ServerPicture(name: String, off: Boolean) {
    val line = LocalColors.current.line
    val blocks = remember(name, off) {
        val p = pictureOf(name)
        p.light.map { Color.hsl(p.hue.toFloat(), 0.48f, it / 100f).let { c -> if (off) c.greyed() else c } }
    }
    Canvas(Modifier.size(48.dp)) {
        drawRect(line)
        val b = Border.toPx()
        val side = (size.width - 2 * b) / 6
        blocks.forEachIndexed { i, color ->
            for (x in listOf(i % 3, 5 - i % 3)) { // whole pixels, so that no gaps show between them
                drawRect(color, Offset(b + x * side, b + i / 3 * side), Size(minOf(ceil(side), size.width - b - (b + x * side)), minOf(ceil(side), size.height - b - (b + i / 3 * side))))
            }
        }
    }
}

/** grayscale(1) brightness(0.75) in style.css */
private fun Color.greyed() = ((0.2126f * red + 0.7152f * green + 0.0722f * blue) * 0.75f).let { Color(it, it, it) }
