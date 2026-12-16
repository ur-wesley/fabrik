import io.gitlab.arturbosch.detekt.Detekt
import io.gitlab.arturbosch.detekt.extensions.DetektExtension

plugins {
    alias(libs.plugins.android.application) apply false
    alias(libs.plugins.android.library) apply false
    alias(libs.plugins.kotlin.android) apply false
    alias(libs.plugins.kotlin.jvm) apply false
    alias(libs.plugins.kotlin.serialization) apply false
    alias(libs.plugins.kotlin.compose) apply false
    alias(libs.plugins.detekt) apply false
}

subprojects {
    val moduleDir = projectDir
    apply(plugin = "io.gitlab.arturbosch.detekt")

    extensions.configure<DetektExtension> {
        buildUponDefaultConfig = true
        parallel = true
        basePath = rootProject.projectDir.absolutePath
        config.setFrom(rootProject.file("config/detekt/detekt.yml"))
        source.setFrom(
            moduleDir.resolve("src/main/kotlin"),
            moduleDir.resolve("src/test/kotlin"),
        )
    }

    tasks.withType<Detekt>().configureEach {
        jvmTarget = "17"
        reports {
            html.required.set(true)
            xml.required.set(false)
            txt.required.set(false)
            sarif.required.set(false)
        }
    }
}

tasks.register("detekt") {
    group = "verification"
    description = "Runs Detekt static analysis across all modules."
    dependsOn(
        subprojects
            .filter { it.buildFile.exists() }
            .map { "${it.path}:detekt" },
    )
}
