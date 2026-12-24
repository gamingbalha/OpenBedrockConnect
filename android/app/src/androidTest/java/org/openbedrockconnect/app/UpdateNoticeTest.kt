package org.openbedrockconnect.app

import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.junit4.v2.createComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.test.ext.junit.runners.AndroidJUnit4
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.openbedrockconnect.app.ui.ListActions
import org.openbedrockconnect.app.ui.ListScreen
import org.openbedrockconnect.app.ui.ObcTheme

/** The list with a made up answer from GitHub, after a console with a newer Minecraft tried to join. */
@RunWith(AndroidJUnit4::class)
class UpdateNoticeTest {
    @get:Rule val ui = createComposeRule()

    private fun show(update: Update) {
        val hint = "Minecraft on a console is newer than this version of Open Bedrock Connect supports."
        val fav = Fav("a1", "Creative", "example.invalid", 19132, true, "", 0, Info(false, 0, 0, "", 0, "", hint, false, ""))
        val state = UiState("1.26.70", "", StopRule(StopAfter.TIME, 120), listOf(fav), update)
        ui.setContent { ObcTheme { ListScreen(state, null, emptyMap(), ListActions({}, {}, { _, _ -> }, {}, {}, {}, {}, {}, {}, {})) } }
    }

    private fun shows(text: String) = ui.onNodeWithText(text).assertIsDisplayed()

    private fun hides(text: String) = ui.onNodeWithText(text, substring = true).assertDoesNotExist()

    @Test fun newerVersionIsOut() {
        show(Update("1.0.3", "1.0.4", latest = false, ask = true))
        shows("Version 1.0.3, supports Minecraft 1.26.70")
        shows("Version 1.0.4 is out. You have 1.0.3.")
        shows("A console with a newer Minecraft tried to join. Update Open Bedrock Connect.")
        val releases = "https://github.com/gamingbalha/OpenBedrockConnect/releases"
        assertEquals(
            listOf("$releases/latest", "$releases/download/v1.0.4/open-bedrock-connect-1.0.4.apk"),
            Phone.opened { for (button in listOf("What is new", "Download")) ui.onNodeWithText(button).performClick() },
        )
    }

    @Test fun nothingNewer() {
        show(Update("1.0.4", "", latest = true, ask = true))
        hides("is out")
        shows("A console with a newer Minecraft tried to join. There is no newer version of Open Bedrock Connect yet.")
    }

    @Test fun buildWithoutReleaseNumber() {
        show(Update("", "", latest = false, ask = true))
        shows("Supports Minecraft 1.26.70")
        ui.onNodeWithText("Menu").performClick()
        shows("Settings")
        hides("Update notices")
    }
}
