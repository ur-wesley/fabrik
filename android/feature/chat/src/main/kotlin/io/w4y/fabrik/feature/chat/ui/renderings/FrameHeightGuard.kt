package io.w4y.fabrik.feature.chat.ui.renderings

/** Clamps frame heights to `80..2000` and stops runaway ResizeObserver growth. */
internal class FrameHeightGuard(initialHeight: Int) {
    private val growthTimes = ArrayDeque<Long>()

    var height: Int = clampHeight(initialHeight)
        private set

    var frozen: Boolean = false
        private set

    fun accept(rawHeight: Int, nowMs: Long): Int {
        if (frozen) return height
        val next = clampHeight(rawHeight)
        if (next > height) {
            growthTimes.addLast(nowMs)
            while (growthTimes.isNotEmpty() && nowMs - growthTimes.first() > RUNAWAY_WINDOW_MS) {
                growthTimes.removeFirst()
            }
            if (growthTimes.size > RUNAWAY_GROWTH_LIMIT) {
                frozen = true
                return height
            }
        }
        height = next
        return height
    }

    fun reset(hint: Int) {
        growthTimes.clear()
        frozen = false
        height = clampHeight(hint)
    }

    private fun clampHeight(raw: Int): Int = raw.coerceIn(MIN_HEIGHT, MAX_HEIGHT)

    private companion object {
        const val MIN_HEIGHT = 80
        const val MAX_HEIGHT = 2000
        const val RUNAWAY_WINDOW_MS = 1000L
        const val RUNAWAY_GROWTH_LIMIT = 20
    }
}
