package org.openbedrockconnect.app.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsFocusedAsState
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.defaultMinSize
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties

val Border = 3.dp

/** Draws a block between left and right: line around it, then --raised or --sunken from style.css. */
private fun DrawScope.block(c: Colors, fill: Color, sunken: Boolean, left: Float = 0f, right: Float = size.width) {
    val b = Border.toPx()
    drawRect(c.line, Offset(left, 0f), Size(right - left, size.height))
    val x = left + b
    val w = right - left - 2 * b
    drawRect(fill, Offset(x, b), Size(w, size.height - 2 * b))
    if (sunken) {
        drawRect(c.shade, Offset(x, b), Size(w, 4.dp.toPx()))
    } else {
        drawRect(c.shine, Offset(x, b), Size(w, 3.dp.toPx()))
        drawRect(c.shade, Offset(x, size.height - b - 5.dp.toPx()), Size(w, 5.dp.toPx()))
    }
}

@Composable
fun Modifier.block(fill: Color, sunken: Boolean = false): Modifier {
    val c = LocalColors.current
    return drawBehind { block(c, fill, sunken) }
}

/** The frame that shows where a keyboard's focus is. */
@Composable
private fun Modifier.focusFrame(source: MutableInteractionSource): Modifier {
    val focused by source.collectIsFocusedAsState()
    val color = LocalColors.current.text
    return if (!focused) this else drawBehind {
        val o = 5.dp.toPx()
        drawRect(color, Offset(-o, -o), Size(size.width + 2 * o, size.height + 2 * o))
    }
}

@Composable
fun BlockButton(
    text: String, modifier: Modifier = Modifier, fill: Color = LocalColors.current.plain, color: Color = LocalColors.current.text,
    enabled: Boolean = true, description: String? = null, start: Boolean = false, onClick: () -> Unit,
) {
    val source = remember { MutableInteractionSource() }
    val pressed by source.collectIsPressedAsState()
    Box(
        modifier.alpha(if (enabled) 1f else 0.6f).focusFrame(source).block(fill, pressed)
            .clickable(source, null, enabled, role = Role.Button, onClick = onClick)
            .then(if (description == null) Modifier else Modifier.semantics { contentDescription = description })
            .defaultMinSize(60.dp, 48.dp).padding(12.dp, if (pressed) 11.dp else 9.dp, 12.dp, if (pressed) 9.dp else 11.dp),
        contentAlignment = if (start) Alignment.CenterStart else Alignment.Center,
    ) { Text(text, color = color, fontWeight = FontWeight.Bold, textAlign = if (start) TextAlign.Start else TextAlign.Center) }
}

/** The green button. */
@Composable
fun MainButton(text: String, modifier: Modifier = Modifier, enabled: Boolean = true, onClick: () -> Unit) =
    BlockButton(text, modifier, LocalColors.current.green, LocalColors.current.onGreen, enabled, onClick = onClick)

@Composable
fun BlockSwitch(on: Boolean, description: String, enabled: Boolean, onChange: (Boolean) -> Unit) {
    val c = LocalColors.current
    val source = remember { MutableInteractionSource() }
    Box(
        Modifier.alpha(if (enabled) 1f else 0.6f).focusFrame(source).size(60.dp, 48.dp)
            .drawBehind {
                val b = Border.toPx()
                drawRect(c.line)
                drawRect(if (on) c.green else c.track, Offset(b, b), Size(size.width - 2 * b, size.height - 2 * b))
                val half = (size.width - 2 * b) / 2
                val x = if (on) b + half else b
                drawRect(if (on) Color(0xFFF2F5F2) else c.knob, Offset(x, b), Size(half, size.height - 2 * b))
                drawRect(c.shine, Offset(x, b), Size(half, 3.dp.toPx()))
                drawRect(c.shade, Offset(x, size.height - b - 5.dp.toPx()), Size(half, 5.dp.toPx()))
            }
            .toggleable(on, source, null, enabled, Role.Switch, onChange)
            .semantics { contentDescription = description },
    )
}

/** Opens a web page in the browser. */
@Composable
fun browser(): (String) -> Unit {
    val browser = LocalUriHandler.current
    return { url -> try { browser.openUri(url) } catch (_: IllegalArgumentException) { } } // this phone has no browser
}

/** A picture that opens a web page in the browser. */
@Composable
fun IconLink(picture: Int, description: String, url: String) {
    val c = LocalColors.current
    val source = remember { MutableInteractionSource() }
    val pressed by source.collectIsPressedAsState()
    val open = browser()
    Box(
        Modifier.focusFrame(source).background(c.card).size(48.dp).alpha(if (pressed) 0.6f else 1f)
            .clickable(source, null, onClickLabel = "open in the browser") { open(url) },
        contentAlignment = Alignment.Center,
    ) { Icon(painterResource(picture), description, Modifier.size(24.dp), tint = c.logo) }
}

@Composable
fun Heading(text: String, modifier: Modifier = Modifier, size: Float = 18f) =
    Text(text, modifier.semantics { heading() }, fontSize = size.sp, lineHeight = (size * 1.2f).sp, fontWeight = FontWeight.Bold)

/** A note in the page. Screen readers read it out when it appears. */
@Composable
fun Banner(text: String, color: Color = LocalColors.current.text) = Text(
    text,
    Modifier.fillMaxWidth().block(LocalColors.current.card).padding(16.dp, 13.dp, 16.dp, 17.dp).semantics { liveRegion = LiveRegionMode.Polite },
    color = color, fontSize = 13.sp, lineHeight = 18.sp,
)

/** The reason why something in a window did not work. */
@Composable
fun ErrorText(text: String) {
    if (text.isNotEmpty()) Text(text, Modifier.semantics { liveRegion = LiveRegionMode.Polite }, color = LocalColors.current.bad)
}

/** A window above the page. It stays clear of Android's bars and the keyboard, and scrolls if it is too tall, unless content does that itself. */
@Composable
fun Window(title: String, onClose: () -> Unit, width: Dp = 416.dp, scroll: Boolean = true, content: @Composable ColumnScope.() -> Unit) {
    Dialog(onClose, DialogProperties(usePlatformDefaultWidth = false, decorFitsSystemWindows = false)) {
        Box(Modifier.fillMaxSize().safeDrawingPadding().padding(12.dp), contentAlignment = Alignment.Center) {
            Column(
                Modifier.widthIn(max = width).fillMaxWidth().block(LocalColors.current.card).padding(Border)
                    .then(if (scroll) Modifier.verticalScroll(rememberScrollState()) else Modifier).padding(15.dp, 15.dp, 15.dp, 19.dp),
                verticalArrangement = Arrangement.spacedBy(14.dp),
            ) {
                if (title.isNotEmpty()) Heading(title)
                content()
            }
        }
    }
}
