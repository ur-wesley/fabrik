package io.w4y.fabrik.core.protocol

import kotlinx.serialization.ExperimentalSerializationApi
import kotlinx.serialization.json.Json

/** Shared JSON configuration for every wire DTO in the Fabrik remote protocol. */
@OptIn(ExperimentalSerializationApi::class)
val FabrikJson: Json = Json {
    ignoreUnknownKeys = true
    encodeDefaults = false
    isLenient = false
    explicitNulls = false
}
