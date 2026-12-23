package org.openbedrockconnect.app

import org.junit.Assert.assertEquals
import org.junit.Test

/** The expected values are what statusOf and drawIcon in web/static/app.js return. */
class StatusTest {
    private val just = Info(false, 0, 0, "", 0, "", "", false, "")
    private val fine = Info(true, 3, 20, "1.26.71", 2, "", "", true, "")

    private fun fav(info: Info?, startError: String = "", stopsAt: Long = 0) =
        Fav("a1", "Creative", "example.invalid", 19132, info != null, startError, stopsAt, info)

    @Test fun offAndFailed() {
        assertEquals(Status("", Tone.NEUTRAL, "Not shown on consoles", ""), statusOf(fav(null)))
        assertEquals(Status("Couldn't start", Tone.BAD, "", "x"), statusOf(fav(null, "x")))
    }

    @Test fun justSwitchedOn() {
        assertEquals(Status("Checking if consoles can join", Tone.NEUTRAL, "0 consoles sent", ""), statusOf(fav(just)))
        assertEquals("Not answering\n0 consoles sent", statusOf(fav(just.copy(lastError = "no answer"))).facts)
    }

    @Test fun running() {
        assertEquals(Status("Consoles can join", Tone.GOOD, "3 of 20 players\nVersion 1.26.71, 2 consoles sent", ""), statusOf(fav(fine)))
        assertEquals("1,234 of 50,000 players\nVersion 1.26.71, 1 console sent",
            statusOf(fav(fine.copy(players = 1234, maxPlayers = 50000, transfers = 1))).facts)
        val s = statusOf(fav(fine.copy(consoleProblem = "It has no HTTPS.", hint = "A hint.")))
        assertEquals("Consoles can't join", s.main)
        assertEquals(Tone.BAD, s.tone)
        assertEquals("A hint. It has no HTTPS. PCs may still get in.", s.why)
    }

    @Test fun picture() {
        val p = pictureOf("Creative")
        assertEquals(270.2382, p.hue, 0.0001)
        assertEquals(listOf(74, 46, 74, 46, 30, 74, 30, 74, 46, 30, 58, 58, 46, 30, 30, 58, 46, 58), p.light)
    }

    @Test fun stopLines() {
        val time = { s: Long -> if (s == 1800007200L) "21:30" else "?" }
        val hours = StopRule(StopAfter.TIME, 120)
        assertEquals("Stops at 21:30", stopLine(fav(fine, stopsAt = 1800007200), hours, time))
        assertEquals("Stops at 21:30", stopLine(fav(fine, stopsAt = 1800007200), StopRule(StopAfter.JOIN, 120), time))
        assertEquals("Stops after a player has joined", stopLine(fav(fine), StopRule(StopAfter.JOIN, 120), time))
        assertEquals("", stopLine(fav(fine), StopRule(StopAfter.NEVER, 120), time))
        assertEquals("", stopLine(fav(null), StopRule(StopAfter.JOIN, 120), time))
    }

    @Test fun durations() {
        assertEquals(listOf("15 minutes", "1 hour", "8 hours", "90 minutes"), listOf(15, 60, 480, 90).map(::durationText))
    }
}
