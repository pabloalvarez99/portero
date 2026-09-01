package cl.example.portero

import org.json.JSONArray
import org.json.JSONObject

fun parseInviteBody(body: String): Invite {
    val d = JSONObject(body).getJSONObject("data")
    return Invite(
        jti = d.getString("jti"),
        fragmentUrl = d.getString("fragment_url"),
        opaqueUrl = d.getString("opaque_url"),
        exp = d.optString("exp"),
    )
}

fun parseDirectoryBody(body: String): List<UnitEntry> {
    val arr = JSONObject(body).optJSONArray("data") ?: JSONArray()
    return buildList {
        for (i in 0 until arr.length()) {
            val o = arr.getJSONObject(i)
            require(!o.has("email") && !o.has("phone") && !o.has("name"))
            add(UnitEntry(o.getString("unit_token"), o.getString("label")))
        }
    }
}

fun parseLoginBody(body: String): String {
    val d = JSONObject(body).getJSONObject("data")
    return d.getString("token")
}
