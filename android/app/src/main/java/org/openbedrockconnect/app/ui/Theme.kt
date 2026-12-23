package org.openbedrockconnect.app.ui

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.LocalTextStyle
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.ExperimentalTextApi
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.Font
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontVariation
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.sp
import org.openbedrockconnect.app.R

/** The variables in web/static/style.css. */
class Colors(
    val page: Color, val card: Color, val cardOff: Color, val field: Color, val line: Color, val text: Color, val muted: Color,
    val plain: Color, val green: Color, val onGreen: Color, val ok: Color, val bad: Color, val why: Color,
    val track: Color, val knob: Color, val logo: Color, val shine: Color, val shade: Color,
)

private val Light = Colors(
    page = Color(0xFFB9C2C6), card = Color(0xFFE4E9EA), cardOff = Color(0xFFCDD4D6), field = Color(0xFFF7F9F9),
    line = Color(0xFF2B3135), text = Color(0xFF15191B), muted = Color(0xFF3A4449), plain = Color(0xFFC3CCD0),
    green = Color(0xFF6CB556), onGreen = Color(0xFF0A1407), ok = Color(0xFF205F14), bad = Color(0xFF8F1D0B),
    why = Color(0xFF634200), track = Color(0xFF97A2A7), knob = Color(0xFFE4E9EA), logo = Color.Black,
    shine = Color.White.copy(alpha = 0.75f), shade = Color.Black.copy(alpha = 0.16f),
)

private val Dark = Colors(
    page = Color(0xFF202428), card = Color(0xFF353B40), cardOff = Color(0xFF2A2F33), field = Color(0xFF1A1D20),
    line = Color(0xFF14171A), text = Color(0xFFF1F3F2), muted = Color(0xFFB4BDC1), plain = Color(0xFF444B52),
    green = Color(0xFF5A9E46), onGreen = Color(0xFF0A1407), ok = Color(0xFF8FD675), bad = Color(0xFFFFA794),
    why = Color(0xFFFFCF6B), track = Color(0xFF1A1D20), knob = Color(0xFF99A3A8), logo = Color.White,
    shine = Color.White.copy(alpha = 0.13f), shade = Color.Black.copy(alpha = 0.24f),
)

val LocalColors = staticCompositionLocalOf { Light }

/** One file holds all weights. */
@OptIn(ExperimentalTextApi::class)
private val DmSans = FontFamily(listOf(FontWeight.Normal, FontWeight.SemiBold, FontWeight.Bold).map {
    Font(R.font.dm_sans, it, variationSettings = FontVariation.Settings(FontVariation.weight(it.weight)))
})

@Composable
fun ObcTheme(content: @Composable () -> Unit) {
    val dark = isSystemInDarkTheme()
    val c = if (dark) Dark else Light
    // Material only draws the text and the menu's frame; everything else comes from Blocks.kt.
    MaterialTheme(if (dark) darkColorScheme(primary = c.green) else lightColorScheme(primary = c.ok)) {
        CompositionLocalProvider(
            LocalColors provides c,
            LocalTextStyle provides TextStyle(color = c.text, fontFamily = DmSans, fontSize = 14.sp, lineHeight = 19.sp),
            content = content,
        )
    }
}
