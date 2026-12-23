package org.openbedrockconnect.app

import androidx.test.ext.junit.runners.AndroidJUnit4
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import org.junit.runner.RunWith

@RunWith(AndroidJUnit4::class)
class WorldsServiceTest {
    @Before fun prepare() = Phone.prepare()

    @After fun stop() = runBlocking { Phone.engine.stop(null) }

    @Test fun startShowsWorldAndStopEndsService() {
        val id = Phone.addServer("Service test")
        WorldsService.start(Phone.context, id)
        assertTrue("no world runs", Phone.waitFor(10) { Phone.running() == 1 })
        assertTrue("notification: ${Phone.notificationTitle()}", Phone.waitFor(10) { Phone.notificationTitle() == "1 LAN world running" })
        runBlocking { Phone.engine.stop(null) }
        assertTrue("the service still runs", Phone.waitFor(5) { !Phone.serviceRuns() })
    }

    @Test fun startRightAfterStopIsNotLost() {
        val id = Phone.addServer("Service test")
        WorldsService.start(Phone.context, id)
        assertTrue("no world runs", Phone.waitFor(10) { Phone.running() == 1 })
        repeat(20) {
            Thread.sleep(it * 100L) // hits a different moment of the service's 2 s rhythm each time
            runBlocking { Phone.engine.stop(null) }
            WorldsService.start(Phone.context, id)
            Thread.sleep(5000)
            assertEquals("round $it", 1, Phone.running())
        }
    }
}
