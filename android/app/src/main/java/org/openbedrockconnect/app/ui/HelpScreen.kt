package org.openbedrockconnect.app.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

private val sections = listOf(
    "How to use" to listOf(
        "Connect this phone to the same WiFi as the consoles. Or turn on this phone's hotspot and connect the consoles to it.",
        "Add a server and switch it on.",
        "On the console, open Minecraft, choose Play, then Friends. Your server is listed under LAN. This can take 10 seconds.",
        "Switch it off when you are done, or press Stop all in the notification. It also stops by itself after a time. You can change that under Menu, Settings.",
    ),
    "The world does not show up" to listOf(
        "Close Minecraft on this phone. Both use the same port (UDP 7551).",
        "Some guest and school networks keep devices apart. Use this phone's hotspot instead.",
        "Switch off VPN and ad blocker apps on this phone.",
        "PlayStation needs an active PS Plus subscription.",
        "It disappears when the screen is off? Allow this app unrestricted battery use in Android's settings.",
    ),
    "Joining fails" to listOf(
        "If a server says \"Consoles can't join\", the reason is below it. Since Minecraft 1.26.70, consoles only join servers that have HTTPS with a trusted certificate for exactly the address you typed in.",
        "After a Minecraft update, this app may need an update too. It tells you when there is one.",
    ),
    "Good to know" to listOf(
        "Everyone in the same WiFi can see and join your running worlds.",
        "All worlds stop when you swipe this app away, or one minute after the phone has left the WiFi.",
        "When a world stops, games that are already running go on. Only new players can't join.",
        DISCLAIMER,
    ),
)

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun HelpScreen(licences: () -> Unit, close: () -> Unit) = Window("Help", close, 640.dp) {
    sections.forEachIndexed { s, (title, lines) ->
        Column(Modifier.padding(bottom = 4.dp), Arrangement.spacedBy(6.dp)) {
            Heading(title, size = 15f)
            lines.forEachIndexed { i, line ->
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(if (s == 0) "${i + 1}." else "•")
                    Text(line)
                }
            }
        }
    }
    FlowRow(horizontalArrangement = Arrangement.spacedBy(10.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
        MainButton("Close", onClick = close)
        BlockButton("Licences", onClick = licences)
    }
}

@Composable
fun LicencesScreen(text: String, back: () -> Unit) = Window("Licences", back, 640.dp, scroll = false) {
    BlockButton("Back", onClick = back)
    LazyColumn(verticalArrangement = Arrangement.spacedBy(14.dp)) {
        items(text.split("\n\n")) { Text(it, fontSize = 11.5.sp, lineHeight = 16.sp) }
    }
}
