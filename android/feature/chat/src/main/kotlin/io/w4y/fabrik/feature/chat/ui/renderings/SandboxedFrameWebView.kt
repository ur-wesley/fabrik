package io.w4y.fabrik.feature.chat.ui.renderings

import android.annotation.SuppressLint
import android.content.Context
import android.graphics.Color as AndroidColor
import android.os.Handler
import android.os.Looper
import android.view.View
import android.webkit.JavascriptInterface
import android.webkit.WebResourceRequest
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.ui.Modifier
import androidx.compose.ui.viewinterop.AndroidView

private class FrameJavascriptBridge(
    private val mainHandler: Handler,
    private val onRawMessage: (String) -> Unit,
) {
    @JavascriptInterface
    fun postMessage(raw: String?) {
        val payload = raw ?: return
        mainHandler.post { onRawMessage(payload) }
    }
}

/**
 * Sandboxed WebView used by inline HTML renders, Mermaid diagrams and SVG artifacts.
 *
 * File/content access is disabled, mixed content is refused, popups are blocked and every
 * navigation attempt is intercepted and routed through [onOpenExternalLink] only for safe
 * http/https URLs. The page talks back through the [FrameJavascriptBridge] named
 * `FabrikBridge`.
 */
@SuppressLint("SetJavaScriptEnabled")
@Composable
internal fun SandboxedFrameWebView(
    document: String,
    modifier: Modifier = Modifier,
    onFrameEvent: (FrameBridgeEvent) -> Unit,
    onOpenExternalLink: (String) -> Unit = {},
) {
    val mainHandler = remember { Handler(Looper.getMainLooper()) }
    val latestEvent = rememberUpdatedState(onFrameEvent)
    val latestOpen = rememberUpdatedState(onOpenExternalLink)
    val rawHandler = remember(mainHandler) {
        { raw: String ->
            when (val event = parseFrameBridgeMessage(raw)) {
                is FrameBridgeEvent.OpenLink -> {
                    if (isSafeExternalHttpUrl(event.url)) latestOpen.value(event.url)
                }

                null -> Unit
                else -> latestEvent.value(event)
            }
        }
    }
    val bridge = remember(mainHandler, rawHandler) { FrameJavascriptBridge(mainHandler, rawHandler) }
    AndroidView(
        modifier = modifier,
        factory = { context ->
            createSandboxedWebView(context, bridge) { url ->
                if (isSafeExternalHttpUrl(url)) latestOpen.value(url)
            }.also { view ->
                view.tag = document
                view.loadDataWithBaseURL(null, document, HTML_MIME, UTF8, null)
            }
        },
        update = { view ->
            if (view.tag != document) {
                view.tag = document
                view.loadDataWithBaseURL(null, document, HTML_MIME, UTF8, null)
            }
        },
        onRelease = { view ->
            view.removeJavascriptInterface(BRIDGE_NAME)
            view.stopLoading()
            view.destroy()
        },
    )
}

private fun createSandboxedWebView(
    context: Context,
    bridge: FrameJavascriptBridge,
    openExternal: (String) -> Unit,
): WebView {
    val webView = WebView(context)
    webView.settings.apply {
        javaScriptEnabled = true
        domStorageEnabled = false
        databaseEnabled = false
        setGeolocationEnabled(false)
        allowFileAccess = false
        allowContentAccess = false
        mixedContentMode = WebSettings.MIXED_CONTENT_NEVER_ALLOW
        javaScriptCanOpenWindowsAutomatically = false
        setSupportMultipleWindows(false)
        mediaPlaybackRequiresUserGesture = true
        loadsImagesAutomatically = true
    }
    webView.setBackgroundColor(AndroidColor.TRANSPARENT)
    webView.isVerticalScrollBarEnabled = false
    webView.isHorizontalScrollBarEnabled = false
    webView.addJavascriptInterface(bridge, BRIDGE_NAME)
    webView.webViewClient = object : WebViewClient() {
        override fun shouldOverrideUrlLoading(view: WebView?, request: WebResourceRequest?): Boolean {
            val url = request?.url?.toString().orEmpty()
            if (isSafeExternalHttpUrl(url)) openExternal(url)
            return true
        }

        @Deprecated("Deprecated in Java")
        override fun shouldOverrideUrlLoading(view: WebView?, url: String?): Boolean {
            val target = url.orEmpty()
            if (isSafeExternalHttpUrl(target)) openExternal(target)
            return true
        }

        override fun shouldInterceptRequest(
            view: WebView?,
            request: WebResourceRequest?,
        ): android.webkit.WebResourceResponse? {
            // Only http(s) frames and data/blob resources are ever needed; block file/content schemes.
            val scheme = request?.url?.scheme?.lowercase() ?: return null
            if (scheme == "file" || scheme == "content") {
                return android.webkit.WebResourceResponse(
                    "text/plain",
                    UTF8,
                    403,
                    "Blocked",
                    emptyMap(),
                    null,
                )
            }
            return null
        }
    }
    webView.visibility = View.VISIBLE
    return webView
}

private const val BRIDGE_NAME = "FabrikBridge"
private const val HTML_MIME = "text/html"
private const val UTF8 = "utf-8"
