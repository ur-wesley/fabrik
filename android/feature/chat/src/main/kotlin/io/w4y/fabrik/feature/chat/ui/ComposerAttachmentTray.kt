package io.w4y.fabrik.feature.chat.ui

import android.graphics.BitmapFactory
import android.util.Base64
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.Description
import androidx.compose.material.icons.rounded.Image
import androidx.compose.material3.Icon
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.key
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.w4y.fabrik.core.designsystem.theme.FabrikRadius
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors
import io.w4y.fabrik.core.protocol.ChatAttachment
import io.w4y.fabrik.feature.chat.viewmodel.formatAttachmentSize

/** Horizontal strip of staged attachment chips shown above the composer text field. */
@Composable
fun ComposerAttachmentTray(
    attachments: List<ChatAttachment>,
    onRemove: (String) -> Unit,
    modifier: Modifier = Modifier,
) {
    Row(
        modifier = modifier.fillMaxWidth().horizontalScroll(rememberScrollState()),
        horizontalArrangement = Arrangement.spacedBy(6.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        attachments.forEach { attachment ->
            key(attachment.id) {
                AttachmentChip(attachment = attachment, onRemove = { onRemove(attachment.id) })
            }
        }
    }
}

@Composable
private fun AttachmentChip(attachment: ChatAttachment, onRemove: () -> Unit) {
    val colors = LocalFabrikColors.current
    Surface(
        shape = RoundedCornerShape(FabrikRadius.Control),
        color = colors.bgSunken,
        border = BorderStroke(1.dp, colors.borderLineSubtle),
        tonalElevation = 0.dp,
    ) {
        Row(
            modifier = Modifier.heightIn(min = 40.dp).padding(start = 6.dp, end = 2.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            AttachmentPreview(attachment)
            Column {
                Text(
                    text = attachment.name,
                    style = FabrikTextStyles.Meta.copy(fontWeight = FontWeight.Medium),
                    color = colors.textFg,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.widthIn(max = 130.dp),
                )
                Text(
                    text = formatAttachmentSize(attachment.size),
                    style = FabrikTextStyles.Meta.copy(fontSize = 11.sp, lineHeight = 14.sp),
                    color = colors.textMuted,
                    maxLines = 1,
                )
            }
            Box(
                modifier = Modifier
                    .size(36.dp)
                    .clip(CircleShape)
                    .clickable(role = Role.Button, onClick = onRemove)
                    .semantics { this.contentDescription = "Remove ${attachment.name}" },
                contentAlignment = Alignment.Center,
            ) {
                Icon(
                    imageVector = Icons.Rounded.Close,
                    contentDescription = null,
                    tint = colors.textMuted,
                    modifier = Modifier.size(16.dp),
                )
            }
        }
    }
}

@Composable
private fun AttachmentPreview(attachment: ChatAttachment) {
    val colors = LocalFabrikColors.current
    val thumbnail = remember(attachment.dataBase64) { decodeAttachmentBitmap(attachment) }
    val shape = RoundedCornerShape(8.dp)
    if (attachment.kind == "image" && thumbnail != null) {
        Image(
            bitmap = thumbnail,
            contentDescription = attachment.name,
            contentScale = ContentScale.Crop,
            modifier = Modifier.size(28.dp).clip(shape),
        )
    } else {
        Box(
            modifier = Modifier.size(28.dp).clip(shape).background(colors.bgCard),
            contentAlignment = Alignment.Center,
        ) {
            Icon(
                imageVector = if (attachment.kind == "image") Icons.Rounded.Image else Icons.Rounded.Description,
                contentDescription = null,
                tint = colors.textMuted,
                modifier = Modifier.size(16.dp),
            )
        }
    }
}

private fun decodeAttachmentBitmap(attachment: ChatAttachment): ImageBitmap? {
    if (attachment.kind != "image") return null
    val encoded = attachment.dataBase64 ?: return null
    return try {
        val bytes = Base64.decode(encoded, Base64.DEFAULT)
        BitmapFactory.decodeByteArray(bytes, 0, bytes.size)?.asImageBitmap()
    } catch (_: IllegalArgumentException) {
        null
    }
}
