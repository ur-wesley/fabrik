package io.w4y.fabrik.feature.environments.ui

import android.Manifest
import android.content.Context
import android.content.pm.PackageManager
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.camera.core.CameraSelector
import androidx.camera.core.ExperimentalGetImage
import androidx.camera.core.ImageAnalysis
import androidx.camera.core.ImageProxy
import androidx.camera.core.Preview
import androidx.camera.lifecycle.ProcessCameraProvider
import androidx.camera.view.PreviewView
import androidx.compose.foundation.background
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.rememberUpdatedState
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LifecycleResumeEffect
import io.w4y.fabrik.core.protocol.PairLinkParser
import io.w4y.fabrik.core.protocol.PairLinkParseResult
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.lifecycle.LifecycleOwner
import androidx.lifecycle.compose.LocalLifecycleOwner
import com.google.mlkit.vision.barcode.BarcodeScanner
import com.google.mlkit.vision.barcode.BarcodeScannerOptions
import com.google.mlkit.vision.barcode.BarcodeScanning
import com.google.mlkit.vision.barcode.common.Barcode
import com.google.mlkit.vision.common.InputImage
import io.w4y.fabrik.core.designsystem.theme.FabrikRadius
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.suspendCancellableCoroutine
import java.util.concurrent.ExecutionException
import java.util.concurrent.Executors
import java.util.concurrent.atomic.AtomicBoolean
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException

/**
 * Full-screen CameraX + ML Kit QR scanner. Requests the CAMERA runtime permission, shows a
 * polite fallback when denied or when no camera is available, and delivers the first valid
 * `fabrik://pair` payload exactly once.
 */
@Composable
fun QrScannerScreen(
    onScanned: (String) -> Unit,
    onClose: () -> Unit,
    modifier: Modifier = Modifier,
) {
    var candidate by remember { mutableStateOf<String?>(null) }
    var resumed by remember { mutableStateOf(false) }
    val context = LocalContext.current
    BackHandler(onBack = onClose)
    var hasPermission by remember {
        mutableStateOf(
            context.checkSelfPermission(Manifest.permission.CAMERA) == PackageManager.PERMISSION_GRANTED,
        )
    }
    LifecycleResumeEffect(context) {
        hasPermission = context.checkSelfPermission(Manifest.permission.CAMERA) == PackageManager.PERMISSION_GRANTED
        resumed = true
        onPauseOrDispose { resumed = false }
    }
    var permissionRequested by remember { mutableStateOf(false) }
    val permissionLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.RequestPermission(),
    ) { granted ->
        hasPermission = granted
        permissionRequested = true
    }
    LaunchedEffect(Unit) {
        if (!hasPermission) {
            permissionLauncher.launch(Manifest.permission.CAMERA)
        }
    }
    Box(
        modifier = modifier
            .fillMaxSize()
            .background(Color.Black),
    ) {
        if (hasPermission) {
            val raw = candidate
            if (raw != null) {
                ReviewScan(raw, onConfirm = { onScanned(raw) }, onRetry = { candidate = null })
            } else if (resumed) {
                CameraScannerPreview(onScanned = { candidate = it }, modifier = Modifier.fillMaxSize())
            }
        } else {
            CameraPermissionFallback(
                permissionRequested = permissionRequested,
                onRequestPermission = { permissionLauncher.launch(Manifest.permission.CAMERA) },
                onClose = onClose,
                modifier = Modifier.fillMaxSize(),
            )
        }
        ScannerTopBar(
            onClose = onClose,
            modifier = Modifier
                .align(Alignment.TopCenter)
                .statusBarsPadding()
                .padding(12.dp),
        )
        if (hasPermission) {
            ScannerHint(
                modifier = Modifier
                    .align(Alignment.BottomCenter)
                    .navigationBarsPadding()
                    .padding(16.dp),
            )
        }
    }
}

@Composable
private fun ReviewScan(raw: String, onConfirm: () -> Unit, onRetry: () -> Unit) {
    val parsed = remember(raw) { PairLinkParser.parseResult(raw) }
    EnvironmentDialog("Review pairing", onRetry) {
        when (parsed) {
            is PairLinkParseResult.Success -> {
                val link = parsed.link
                Text("Pair only if you recognize this host and certificate.")
                Spacer(Modifier.height(12.dp))
                HostFingerprintChip(link.host, link.port, link.fingerprint)
                Spacer(Modifier.height(16.dp))
                EnvironmentActionButton("Pair with host", onConfirm, modifier = Modifier.fillMaxWidth())
            }
            is PairLinkParseResult.Failure -> Text(parsed.message)
        }
        Spacer(Modifier.height(8.dp))
        EnvironmentActionButton("Scan again", onRetry, primary = false, modifier = Modifier.fillMaxWidth())
    }
}

@Composable
private fun ScannerTopBar(
    onClose: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val colors = LocalFabrikColors.current
    Surface(
        modifier = modifier.fillMaxWidth(),
        shape = RoundedCornerShape(FabrikRadius.Floating),
        color = colors.bgElevated.copy(alpha = 0.94f),
        contentColor = colors.textFg,
        tonalElevation = 0.dp,
        shadowElevation = 4.dp,
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(start = 16.dp, end = 4.dp, top = 4.dp, bottom = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                text = "Scan QR code",
                style = FabrikTextStyles.Title,
                color = colors.textFg,
                modifier = Modifier.weight(1f),
            )
            IconButton(onClick = onClose, modifier = Modifier.size(48.dp)) {
                Icon(
                    imageVector = Icons.Rounded.Close,
                    contentDescription = "Close scanner",
                    tint = colors.textFg,
                )
            }
        }
    }
}

@Composable
private fun ScannerHint(modifier: Modifier = Modifier) {
    val colors = LocalFabrikColors.current
    Surface(
        modifier = modifier,
        shape = RoundedCornerShape(FabrikRadius.Card),
        color = colors.bgElevated.copy(alpha = 0.94f),
        contentColor = colors.textFg,
        tonalElevation = 0.dp,
    ) {
        Text(
            text = "Frame the pairing QR code from Fabrik.",
            style = FabrikTextStyles.Body,
            color = colors.textFg,
            textAlign = TextAlign.Center,
            modifier = Modifier.padding(horizontal = 14.dp, vertical = 10.dp),
        )
    }
}

@Composable
private fun CameraPermissionFallback(
    permissionRequested: Boolean,
    onRequestPermission: () -> Unit,
    onClose: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val colors = LocalFabrikColors.current
    Column(
        modifier = modifier
            .background(colors.bgBase)
            .statusBarsPadding()
            .navigationBarsPadding()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 24.dp, vertical = 96.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center,
    ) {
        Text(
            text = "Camera access needed",
            style = FabrikTextStyles.Heading,
            color = colors.textFg,
            textAlign = TextAlign.Center,
        )
        Spacer(Modifier.height(8.dp))
        Text(
            text = if (permissionRequested) {
                "Camera permission was denied. You can allow it in system settings, or go back " +
                    "and paste the pair link or host address instead."
            } else {
                "Allow camera access to scan the pairing QR code, or go back and paste the pair " +
                    "link or host address instead."
            },
            style = FabrikTextStyles.Body,
            color = colors.textMuted,
            textAlign = TextAlign.Center,
        )
        Spacer(Modifier.height(20.dp))
        EnvironmentActionButton(
            text = "Allow camera",
            onClick = onRequestPermission,
            modifier = Modifier.fillMaxWidth(),
        )
        Spacer(Modifier.height(8.dp))
        EnvironmentActionButton(
            text = "Use an address instead",
            onClick = onClose,
            primary = false,
            modifier = Modifier.fillMaxWidth(),
        )
    }
}

@Composable
@Suppress("TooGenericExceptionCaught")
private fun CameraScannerPreview(
    onScanned: (String) -> Unit,
    modifier: Modifier = Modifier,
) {
    val context = LocalContext.current
    val lifecycleOwner = LocalLifecycleOwner.current
    val previewView = remember {
        PreviewView(context).apply { scaleType = PreviewView.ScaleType.FILL_CENTER }
    }
    val scanner = remember { createQrScanner() }
    val analysisExecutor = remember { Executors.newSingleThreadExecutor() }
    val currentOnScanned by rememberUpdatedState(onScanned)
    val delivered = remember(lifecycleOwner) { AtomicBoolean(false) }
    val binding = remember { CameraBindingHolder() }
    var errorMessage by remember { mutableStateOf<String?>(null) }

    DisposableEffect(delivered) {
        onDispose { delivered.set(true) }
    }
    DisposableEffect(Unit) {
        onDispose {
            binding.unbind()
            scanner.close()
            analysisExecutor.shutdown()
        }
    }

    LaunchedEffect(lifecycleOwner) {
        val provider = try {
            awaitCameraProvider(context)
        } catch (e: CancellationException) {
            throw e
        } catch (_: Exception) {
            errorMessage = CAMERA_UNAVAILABLE
            null
        }
        if (provider != null) {
            val preview = Preview.Builder().build().also {
                it.setSurfaceProvider(previewView.surfaceProvider)
            }
            val analysis = ImageAnalysis.Builder()
                .setBackpressureStrategy(ImageAnalysis.STRATEGY_KEEP_ONLY_LATEST)
                .build()
                .also { analyzer ->
                    analyzer.setAnalyzer(analysisExecutor) { imageProxy ->
                        analyzeImage(imageProxy, scanner, delivered) { raw ->
                            if (lifecycleOwner.lifecycle.currentState.isAtLeast(Lifecycle.State.RESUMED)) {
                                currentOnScanned(raw)
                            }
                        }
                    }
                }
            val bindError = bindCamera(provider, lifecycleOwner, preview, analysis)
            if (bindError != null) {
                errorMessage = bindError
            } else {
                binding.bind(provider, preview, analysis)
                try {
                    awaitCancellation()
                } finally {
                    binding.unbind()
                }
            }
        }
    }

    Box(modifier = modifier) {
        AndroidView(factory = { previewView }, modifier = Modifier.fillMaxSize())
        val message = errorMessage
        if (message != null) {
            Text(
                text = message,
                style = FabrikTextStyles.Body,
                color = Color.White,
                textAlign = TextAlign.Center,
                modifier = Modifier
                    .align(Alignment.Center)
                    .padding(24.dp),
            )
        }
    }
}

private fun createQrScanner(): BarcodeScanner {
    val options = BarcodeScannerOptions.Builder()
        .setBarcodeFormats(Barcode.FORMAT_QR_CODE)
        .build()
    return BarcodeScanning.getClient(options)
}

private suspend fun awaitCameraProvider(context: Context): ProcessCameraProvider =
    suspendCancellableCoroutine { continuation ->
        val future = ProcessCameraProvider.getInstance(context)
        future.addListener(
            {
                if (continuation.isActive) {
                    try {
                        continuation.resume(future.get())
                    } catch (e: ExecutionException) {
                        continuation.resumeWithException(e.cause ?: e)
                    } catch (e: InterruptedException) {
                        continuation.resumeWithException(e)
                    }
                }
            },
            context.mainExecutor,
        )
        continuation.invokeOnCancellation { future.cancel(true) }
    }

private fun bindCamera(
    provider: ProcessCameraProvider,
    lifecycleOwner: LifecycleOwner,
    preview: Preview,
    analysis: ImageAnalysis,
): String? = try {
    provider.bindToLifecycle(
        lifecycleOwner,
        CameraSelector.DEFAULT_BACK_CAMERA,
        preview,
        analysis,
    )
    null
} catch (_: IllegalArgumentException) {
    CAMERA_UNAVAILABLE
} catch (_: IllegalStateException) {
    CAMERA_UNAVAILABLE
} catch (_: SecurityException) {
    "Camera permission is required to scan a QR code."
}

@androidx.annotation.OptIn(markerClass = [ExperimentalGetImage::class])
@Suppress("TooGenericExceptionCaught")
private fun analyzeImage(
    imageProxy: ImageProxy,
    scanner: BarcodeScanner,
    delivered: AtomicBoolean,
    onScanned: (String) -> Unit,
) {
    val mediaImage = imageProxy.image
    if (mediaImage == null) {
        imageProxy.close()
        return
    }
    try {
        val input = InputImage.fromMediaImage(mediaImage, imageProxy.imageInfo.rotationDegrees)
        scanner.process(input)
            .addOnSuccessListener { barcodes ->
                val raw = firstPairUri(barcodes)
                if (raw != null && delivered.compareAndSet(false, true)) {
                    onScanned(raw)
                }
            }
            .addOnCompleteListener { imageProxy.close() }
    } catch (_: Exception) {
        imageProxy.close()
    }
}

/** Tracks the currently bound camera so disposal can clear the analyzer and unbind first. */
private class CameraBindingHolder {
    private var provider: ProcessCameraProvider? = null
    private var preview: Preview? = null
    private var analysis: ImageAnalysis? = null

    fun bind(provider: ProcessCameraProvider, preview: Preview, analysis: ImageAnalysis) {
        this.provider = provider
        this.preview = preview
        this.analysis = analysis
    }

    fun unbind() {
        analysis?.clearAnalyzer()
        val boundPreview = preview
        val boundAnalysis = analysis
        if (boundPreview != null && boundAnalysis != null) {
            provider?.unbind(boundPreview, boundAnalysis)
        }
        preview = null
        analysis = null
        provider = null
    }
}

private fun firstPairUri(barcodes: List<Barcode>): String? {
    for (barcode in barcodes) {
        val raw = barcode.rawValue?.trim().orEmpty()
        if (raw.startsWith(PAIR_URI_PREFIX, ignoreCase = true)) {
            return raw
        }
    }
    return null
}

private const val CAMERA_UNAVAILABLE = "Camera preview is not available on this device."
private const val PAIR_URI_PREFIX = "fabrik://pair"
