package io.github.ijin.apsu

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class PinPolicyTest {

    @Test
    fun acceptsExactlySixDigits() {
        assertTrue(PinPolicy.isValid("123456"))
        assertTrue(PinPolicy.isValid("000000"))
        assertFalse(PinPolicy.isValid("12345"))
        assertFalse(PinPolicy.isValid("1234567"))
        assertFalse(PinPolicy.isValid("12a456"))
        assertFalse(PinPolicy.isValid(" 123456"))
        assertFalse(PinPolicy.isValid(""))
    }
}
