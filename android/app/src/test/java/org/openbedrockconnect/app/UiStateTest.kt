package org.openbedrockconnect.app

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test
import java.io.File

class UiStateTest {
    /** mobile/app_test.go checks that Go really writes this file. */
    @Test fun readsTheSampleFromGo() {
        val s = parseState(File("../../mobile/testdata/state.json").readText())
        assertEquals("", s.note)
        assertEquals(StopRule(StopAfter.TIME, 120), s.stop)
        assertEquals(Update("1.0.3", "1.0.4", latest = false, ask = true), s.update)
        assertEquals(true, s.supportedVersion.startsWith("1."))
        assertEquals(4, s.favourites.size)
        val (online, problem, failed, off) = s.favourites
        assertEquals(
            Fav("a1", "Creative", "play.example.com", 19132, true, "", 1800007200,
                Info(true, 3, 20, "1.26.71", 2, "", "", true, "")),
            online,
        )
        assertEquals(Info(false, 0, 0, "", 0, "no answer", "A hint.", true, "It has no HTTPS."), problem.info)
        assertEquals("UDP port 7551 is already in use on this device (is Minecraft running here?)", failed.startError)
        assertEquals(Fav("d4", "Lobby", "lobby.example.com", 19132, false, "", 0, null), off)
        assertNull(failed.info)
    }
}
