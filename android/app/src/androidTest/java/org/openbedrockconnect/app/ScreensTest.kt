package org.openbedrockconnect.app

import android.app.Instrumentation
import android.content.Intent
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsOff
import androidx.compose.ui.test.assertIsOn
import androidx.compose.ui.test.assertIsSelected
import androidx.compose.ui.test.assertTextContains
import androidx.compose.ui.test.hasContentDescription
import androidx.compose.ui.test.hasScrollAction
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.junit4.v2.createAndroidComposeRule
import androidx.compose.ui.test.onLast
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performScrollToNode
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.test.performTextReplacement
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.rules.ExternalResource
import org.junit.rules.RuleChain
import org.junit.runner.RunWith
import java.net.DatagramSocket

@RunWith(AndroidJUnit4::class)
class ScreensTest {
    private val ui = createAndroidComposeRule<MainActivity>()

    /** Empties the list before the screen opens. */
    @get:Rule val rules: RuleChain = RuleChain.outerRule(object : ExternalResource() {
        override fun before() = Phone.prepare()
    }).around(ui)

    @After fun stop() = runBlocking { Phone.engine.stop(null) }

    private fun waitForText(text: String) =
        ui.waitUntil("text \"$text\"", 15_000) { ui.onAllNodes(hasText(text, substring = true)).fetchSemanticsNodes().isNotEmpty() }

    private fun click(text: String) = ui.onNodeWithText(text).performClick()

    private fun menu(item: String) {
        click("Menu")
        waitForText(item)
        click(item)
    }

    private fun add(name: String, port: String = "19132") {
        waitForText("Servers")
        click("Add server")
        ui.waitUntil(15_000) { ui.onAllNodes(hasContentDescription("Port")).fetchSemanticsNodes().isNotEmpty() }
        ui.onNodeWithContentDescription("Name (shown on consoles)").performTextInput(name)
        ui.onNodeWithContentDescription("Address (hostname or IP)").performTextInput("example.invalid")
        ui.onNodeWithContentDescription("Port").performTextReplacement(port)
        click("Save")
    }

    private fun switch(name: String) = ui.onNodeWithContentDescription("Show $name on consoles")

    @Test fun wrongPortShowsReasonAndKeepsInput() {
        add("Creative", port = "0")
        waitForText("port 0 is not between 1 and 65535")
        ui.onNodeWithContentDescription("Name (shown on consoles)").assertTextContains("Creative")
    }

    @Test fun addSwitchDelete() {
        waitForText("No servers yet. Add one to show it as a LAN world on your consoles.")
        add("Creative")
        waitForText("0 of 1 shown on your consoles")
        switch("Creative").performClick()
        waitForText("1 of 1 shown on your consoles")
        switch("Creative").assertIsOn().performClick()
        waitForText("0 of 1 shown on your consoles")
        switch("Creative").assertIsOff()
        click("Edit")
        waitForText("Edit server")
        ui.onNodeWithText("Delete").performScrollTo().performClick()
        waitForText("Delete \"Creative\"? Its LAN world disappears from all consoles.")
        ui.onNodeWithContentDescription("Delete Creative").performClick()
        waitForText("No servers yet.")
    }

    @Test fun failedStartTurnsSwitchBack() {
        add("Creative")
        waitForText("0 of 1 shown on your consoles")
        DatagramSocket(7551).use {
            repeat(2) {
                switch("Creative").performClick().assertIsOn()
                ui.waitUntil(15_000) { runCatching { switch("Creative").assertIsOff() }.isSuccess }
                waitForText("Couldn't start")
                waitForText("7551")
            }
        }
    }

    @Test fun importBringsServersBack() {
        val before = runBlocking {
            Phone.addServer("Creative")
            val fav = Phone.engine.state().favourites.single()
            val file = Phone.engine.exportFile()
            Phone.engine.remove(fav.id)
            assertEquals(1, Phone.engine.importFile(file))
            fav
        }
        assertEquals(before, runBlocking { Phone.engine.state().favourites.single() })
        waitForText("Creative")
    }

    @Test fun footerStaysInViewAndLinksOut() {
        waitForText("Servers")
        repeat(8) { Phone.addServer("Server $it") }
        waitForText("0 of 8 shown on your consoles")
        ui.onNodeWithText("Copyright © 2026 Ben Kasdaoui", substring = true).assertIsDisplayed()
        ui.onNodeWithText("Not an official Minecraft product.", substring = true).assertIsDisplayed()

        val opened = mutableListOf<String?>()
        val browser = object : Instrumentation.ActivityMonitor() { // answers instead of a real browser
            override fun onStartActivity(intent: Intent) = Instrumentation.ActivityResult(0, null).also { opened += intent.dataString }
        }
        val phone = InstrumentationRegistry.getInstrumentation()
        phone.addMonitor(browser)
        try {
            for (link in listOf("Ben-Makes.com", "Open Bedrock Connect on GitHub")) ui.onNodeWithContentDescription(link).performClick()
        } finally {
            phone.removeMonitor(browser)
        }
        assertEquals(listOf("https://www.ben-makes.com", "https://github.com/gamingbalha/OpenBedrockConnect"), opened)
    }

    @Test fun helpLeadsToLicences() {
        waitForText("Servers")
        menu("Help")
        waitForText("How to use")
        ui.onNodeWithText("Licences").performScrollTo().performClick()
        waitForText("Licences of the software inside Open Bedrock Connect")
        for (name in listOf("Jetpack Compose", "The Pion community", "DM Sans")) {
            ui.onAllNodes(hasScrollAction()).onLast().performScrollToNode(hasText(name, substring = true)) // the first is the server list behind it
            ui.onNodeWithText(name, substring = true).assertIsDisplayed()
        }
        click("Back")
        waitForText("How to use")
    }

    @Test fun stopSettingWorks() {
        add("Creative")
        waitForText("0 of 1 shown on your consoles")
        switch("Creative").performClick()
        waitForText("Stops at ")
        menu("Settings")
        waitForText("After a player has joined.")
        ui.onNodeWithText("After a player has joined.", substring = true).performScrollTo().performClick()
        ui.onNodeWithText("Save").performScrollTo().performClick()
        waitForText("Stops after a player has joined")
        ui.activityRule.scenario.recreate()
        waitForText("Servers")
        menu("Settings")
        waitForText("After a player has joined.")
        ui.onNodeWithText("After a player has joined.", substring = true).assertIsSelected()
    }
}
