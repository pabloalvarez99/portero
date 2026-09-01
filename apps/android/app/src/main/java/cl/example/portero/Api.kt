package cl.example.portero

import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONArray
import org.json.JSONObject
import java.util.concurrent.TimeUnit

data class Invite(
    val jti: String,
    val fragmentUrl: String,
    val opaqueUrl: String,
    val exp: String,
) {
    val compactJws: String get() = fragmentUrl.substringAfter("#")
}

data class UnitEntry(val token: String, val label: String)

class Api(private val base: String = BuildConfig.API_BASE) {
    @Volatile var token: String? = null
    private val json = "application/json; charset=utf-8".toMediaType()
    private val http = OkHttpClient.Builder()
        .connectTimeout(8, TimeUnit.SECONDS)
        .readTimeout(15, TimeUnit.SECONDS)
        .build()

    fun health(): Boolean {
        val data = JSONObject(get("/healthz")).optJSONObject("data") ?: return false
        return data.optBoolean("ok") && !data.optBoolean("biometrics", true)
    }

    fun login(email: String, password: String) {
        val payload = JSONObject().put("email", email).put("password", password)
        token = parseLoginBody(post("/v1/auth/login", payload.toString(), authed = false))
    }

    fun unlock(doorId: String = "door_lobby_a"): String {
        val req = Request.Builder()
            .url("$base/v1/doors/$doorId/unlock")
            .header("Authorization", "Bearer ${token.orEmpty()}")
            .post("{}".toRequestBody(json))
            .build()
        return exec(req)
    }

    fun createInvite(): Invite {
        val payload = JSONObject()
            .put("site_id", "site_lab")
            .put("doors", JSONArray().put("door_lobby_a"))
            .put("zn", JSONArray().put("lobby-main"))
            .put("ttl_min", 30)
            .put("cls", "visitor")
        return parseInviteBody(post("/v1/invites", payload.toString()))
    }

    fun revoke(jti: String) {
        post("/v1/invites/$jti/revoke", "{}")
    }

    fun directory(): List<UnitEntry> = parseDirectoryBody(get("/v1/public/sites/lab/directory"))

    fun ringing(): List<JSONObject> {
        val arr = JSONObject(getAuthed("/v1/calls")).optJSONArray("data") ?: JSONArray()
        return buildList { for (i in 0 until arr.length()) add(arr.getJSONObject(i)) }
    }

    fun answerCall(id: String): String = post("/v1/calls/$id/unlock", "{}")

    private fun getAuthed(path: String): String {
        val b = Request.Builder().url("$base$path").get()
        b.header("Authorization", "Bearer ${token.orEmpty()}")
        return exec(b.build())
    }

    private fun get(path: String): String =
        exec(Request.Builder().url("$base$path").get().build())

    private fun post(path: String, body: String, authed: Boolean = true): String {
        val b = Request.Builder().url("$base$path").post(body.toRequestBody(json))
        if (authed) b.header("Authorization", "Bearer ${token.orEmpty()}")
        return exec(b.build())
    }

    private fun exec(req: Request): String {
        http.newCall(req).execute().use { resp ->
            val s = resp.body?.string().orEmpty()
            if (!resp.isSuccessful) error("HTTP ${resp.code}: $s")
            return s
        }
    }
}
