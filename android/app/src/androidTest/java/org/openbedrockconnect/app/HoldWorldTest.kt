package org.openbedrockconnect.app

import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.Test
import org.junit.runner.RunWith

/** Shows a world for "-e seconds N", so that TestPhone (core/phone_test.go) can find it from the PC. */
@RunWith(AndroidJUnit4::class)
class HoldWorldTest {
    @Test fun hold() {
        val args = InstrumentationRegistry.getArguments()
        val seconds = args.getString("seconds")?.toLong() ?: 0
        assumeTrue("only with -e seconds N", seconds > 0)
        Phone.prepare()
        args.getString("stopMinutes")?.let { runBlocking { Phone.engine.setStop(StopRule(StopAfter.TIME, it.toInt())) } }
        WorldsService.start(Phone.context, Phone.addServer("Phone test"))
        assertTrue("no world runs", Phone.waitFor(10) { Phone.running() == 1 })
        Thread.sleep(seconds * 1000)
    }
}
