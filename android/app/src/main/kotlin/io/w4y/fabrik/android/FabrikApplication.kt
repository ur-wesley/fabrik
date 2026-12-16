package io.w4y.fabrik.android

import android.app.Application
import io.w4y.fabrik.android.di.AppContainer
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob

/** Application entry point owning the process-wide [AppContainer]. */
class FabrikApplication : Application() {
    /** Manual DI container retained for the whole process lifetime. */
    lateinit var container: AppContainer
        private set

    private val appScope: CoroutineScope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)

    override fun onCreate() {
        super.onCreate()
        container = AppContainer(
            context = this,
            appScope = appScope,
            appVersion = BuildConfig.VERSION_NAME,
        )
    }
}
