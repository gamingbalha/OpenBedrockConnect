package org.openbedrockconnect.app

import org.json.JSONObject
import java.util.Locale

data class UiState(val supportedVersion: String, val note: String, val stop: StopRule, val favourites: List<Fav>, val update: Update)

/** core.UpdateView */
data class Update(val version: String, val newer: String, val latest: Boolean, val ask: Boolean)

enum class StopAfter { TIME, JOIN, NEVER } // "time", "join", "never" in Go

data class StopRule(val after: StopAfter, val minutes: Int)

data class Fav(
    val id: String, val name: String, val host: String, val port: Int, val running: Boolean, val startError: String,
    val stopsAt: Long, // Unix seconds, 0 = no end known
    val info: Info?,
)

/** core.EmulatorInfo; its JSON keys are Go's field names. */
data class Info(
    val online: Boolean, val players: Int, val maxPlayers: Int, val serverVersion: String, val transfers: Int,
    val lastError: String, val hint: String, val consoleChecked: Boolean, val consoleProblem: String,
)

fun parseState(json: String): UiState {
    val s = JSONObject(json)
    val stop = s.getJSONObject("stop")
    val favs = s.getJSONArray("favourites")
    val update = s.getJSONObject("update")
    return UiState(
        s.getString("supportedVersion"), s.getString("note"),
        StopRule(StopAfter.valueOf(stop.getString("after").uppercase(Locale.ROOT)), stop.getInt("minutes")),
        List(favs.length()) { parseFav(favs.getJSONObject(it)) },
        Update(update.getString("version"), update.getString("newer"), update.getBoolean("latest"), update.getBoolean("ask")),
    )
}

private fun parseFav(f: JSONObject) = Fav(
    f.getString("id"), f.getString("name"), f.getString("host"), f.getInt("port"), f.getBoolean("running"),
    f.getString("startError"), f.getLong("stopsAt"), f.optJSONObject("info")?.let(::parseInfo),
)

private fun parseInfo(i: JSONObject) = Info(
    i.getBoolean("Online"), i.getInt("Players"), i.getInt("MaxPlayers"), i.getString("ServerVersion"), i.getInt("Transfers"),
    i.getString("LastError"), i.getString("Hint"), i.getBoolean("ConsoleChecked"), i.getString("ConsoleProblem"),
)
