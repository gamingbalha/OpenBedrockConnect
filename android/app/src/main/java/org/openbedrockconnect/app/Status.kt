package org.openbedrockconnect.app

import java.util.Locale

enum class Tone { NEUTRAL, GOOD, BAD }

data class Status(val main: String, val tone: Tone, val facts: String, val why: String)

private fun num(n: Int) = String.format(Locale.ENGLISH, "%,d", n)

fun count(n: Int, word: String) = "${num(n)} $word${if (n == 1) "" else "s"}"

/** Puts a server's state into the words of statusOf in web/static/app.js. */
fun statusOf(f: Fav): Status {
    if (f.startError.isNotEmpty()) return Status("Couldn't start", Tone.BAD, "", f.startError)
    val info = f.info ?: return Status("", Tone.NEUTRAL, "Not shown on consoles", "")

    var problem = ""
    val (main, tone) = when {
        info.consoleProblem.isNotEmpty() -> {
            problem = "${info.consoleProblem} PCs may still get in."
            "Consoles can't join" to Tone.BAD
        }
        info.consoleChecked -> "Consoles can join" to Tone.GOOD
        else -> "Checking if consoles can join" to Tone.NEUTRAL
    }
    val first = when {
        info.online -> "${num(info.players)} of ${num(info.maxPlayers)} players\n"
        info.lastError.isNotEmpty() -> "Not answering\n" // empty until the first status request is back
        else -> ""
    }
    val version = if (info.online && info.serverVersion.isNotEmpty()) "Version ${info.serverVersion}, " else ""
    return Status(main, tone, "$first$version${count(info.transfers, "console")} sent",
        listOf(info.hint, problem).filter { it.isNotEmpty() }.joinToString(" "))
}

/** The left half of a picture, 6 rows of 3, lightness in percent. The right half mirrors it; saturation is 48 %. */
class Picture(val hue: Double, val light: List<Int>)

/** The rule of drawIcon in web/static/app.js, so a server has the same picture everywhere. */
fun pictureOf(name: String): Picture {
    var h = 0x811C9DC5.toInt()
    name.codePoints().forEach { h = (h xor it) * 16777619 }
    fun next(): Double {
        h = h xor (h shl 13)
        h = h xor (h ushr 17)
        h = h xor (h shl 5)
        return h.toUInt().toDouble() / 4294967296.0
    }
    val hue = 180 + next() * 160
    return Picture(hue, List(18) {
        val r = next()
        if (r < 0.3) 30 else if (r < 0.62) 46 else if (r < 0.85) 58 else 74
    })
}

/** When a running world stops by itself. time writes the clock time as the phone does. */
fun stopLine(f: Fav, rule: StopRule, time: (Long) -> String): String = when {
    !f.running -> ""
    f.stopsAt != 0L -> "Stops at ${time(f.stopsAt)}"
    rule.after == StopAfter.JOIN -> "Stops after a player has joined"
    else -> ""
}

fun durationText(minutes: Int) = if (minutes % 60 == 0) count(minutes / 60, "hour") else count(minutes, "minute")
