package cl.example.portero

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class InviteParseTest {
    @Test
    fun compactJwsFromFragment() {
        val inv = Invite("abc", "/v#header.payload.sig", "/v/opaque", "x")
        assertEquals("header.payload.sig", inv.compactJws)
        assertTrue(inv.opaqueUrl.startsWith("/v/"))
    }

    @Test
    fun parseInviteUsesShippedMapper() {
        val body = """{"request_id":"r","data":{"jti":"j1","fragment_url":"/v#aaa.bbb.ccc","opaque_url":"/v/tok","exp":"t"}}"""
        val inv = parseInviteBody(body)
        assertEquals("aaa.bbb.ccc", inv.compactJws)
        assertEquals("j1", inv.jti)
        assertFalse(body.contains("visitor_name"))
    }

    @Test
    fun parseDirectoryOpaqueOnly() {
        val body = """{"data":[{"unit_token":"11111111-1111-1111-1111-111111111111","label":"Unidad"}]}"""
        val d = parseDirectoryBody(body)
        assertEquals(1, d.size)
        assertEquals("Unidad", d[0].label)
        assertTrue(d[0].token.contains("-"))
    }

    @Test
    fun parseLoginToken() {
        val tok = parseLoginBody("""{"data":{"token":"abc123","role":"resident"}}""")
        assertEquals("abc123", tok)
    }
}
