package io.w4y.fabrik.core.protocol

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/** Capability strings granted to a paired device. */
object Capability {
    const val VIEW = "view"
    const val CHAT = "chat"
    const val RUN = "run"
    const val EDIT = "edit"
    const val GIT_WRITE = "git_write"
    const val TERMINAL = "terminal"
    const val ADD_PROJECTS = "add_projects"
    const val MACHINE_SETUP = "machine_setup"
    const val PORT_FORWARD = "port_forward"

    val ALL: List<String> = listOf(
        VIEW,
        CHAT,
        RUN,
        EDIT,
        GIT_WRITE,
        TERMINAL,
        ADD_PROJECTS,
        MACHINE_SETUP,
        PORT_FORWARD,
    )
    val PRESET_FULL: List<String> = ALL
    val PRESET_WORK: List<String> = listOf(VIEW, CHAT, RUN, EDIT, GIT_WRITE, ADD_PROJECTS)
    val PRESET_VIEW: List<String> = listOf(VIEW)
}

/** Permission preset identifiers. */
object PermissionPreset {
    const val FULL = "full"
    const val WORK = "work"
    const val VIEW = "view"
    const val CUSTOM = "custom"
}

/** Answer to `$server.Permissions`: the device's effective permissions and limits. */
@Serializable
data class PermissionsView(
    val preset: String = "",
    @SerialName("all_projects") val allProjects: Boolean = false,
    val projects: List<String> = emptyList(),
    val caps: List<String> = emptyList(),
    val roots: List<String> = emptyList(),
    val terminal: Boolean = false,
    @SerialName("port_forward") val portForward: Boolean = false,
    @SerialName("device_id") val deviceId: String = "",
    @SerialName("device_name") val deviceName: String = "",
) {
    /** Reports whether [cap] is granted to this device. */
    fun has(cap: String): Boolean = caps.contains(cap)
}
