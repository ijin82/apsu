package io.github.ijin.apsu

object PinPolicy {
    private val pattern = Regex("^\\d{6}$")

    fun isValid(pin: String): Boolean = pattern.matches(pin)
}
