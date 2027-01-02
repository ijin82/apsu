package io.github.ijin.apsu

data class ApsuEngineState(
    val available: Boolean,
    val abi: String,
    val error: String? = null
) {
    companion object {
        fun fromLoadResult(loaded: Boolean, abi: String, error: String?): ApsuEngineState =
            if (loaded) {
                ApsuEngineState(available = true, abi = abi)
            } else {
                ApsuEngineState(available = false, abi = abi, error = error ?: "unknown")
            }
    }
}
