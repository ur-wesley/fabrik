package io.w4y.fabrik.core.network

import java.util.concurrent.CopyOnWriteArrayList
import java.util.concurrent.ExecutorService

/** Delegating executor that records which threads called [shutdown] / [shutdownNow]. */
class RecordingExecutor(private val delegate: ExecutorService) : ExecutorService by delegate {
    val shutdownThreads = CopyOnWriteArrayList<Thread>()

    override fun shutdown() {
        shutdownThreads += Thread.currentThread()
        delegate.shutdown()
    }

    override fun shutdownNow(): MutableList<Runnable> {
        shutdownThreads += Thread.currentThread()
        return delegate.shutdownNow()
    }
}
