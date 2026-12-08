package com.trackferry.tv

import android.graphics.BitmapFactory
import android.util.Base64
import android.util.LruCache
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.TextUnit
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.tv.material3.Text
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

/*
 * 歌的来源怎么显示，和网页 route.ts、SourceIcon.tsx 同一套规矩：
 * Subsonic 服务器上的歌显示它真正出自的平台（QQ 音乐、网易云、酷我……），服务器作为右下角角标。
 */

/** 一台音乐服务器的角标：服务器软件，或用户自己换上的图（data URL）。 */
internal data class TvServerMark(val brand: String, val badge: String)

/** 自己加的音乐服务器的角标，最近一次从 NAS 读到的；读到新的，图标跟着重画。 */
internal var tvServers: Map<String, TvServerMark> by mutableStateOf(emptyMap())

/** 来源分类的标准名字。 */
private val originLabels = mapOf(
    "qq" to "QQ 音乐", "qishui" to "汽水音乐", "netease" to "网易云", "kuwo" to "酷我", "kugou" to "酷狗", "migu" to "咪咕",
    "bili" to "哔哩哔哩", "ytm" to "YouTube Music", "apple" to "Apple Music", "deezer" to "Deezer", "qianqian" to "千千音乐", "xiami" to "虾米",
)

internal fun resolveOrigin(origin: String): String? = origin.trim().lowercase().takeIf { it in originLabels }
internal fun isServer(source: String) = source.startsWith("subsonic-")

/** 一首歌出自哪：先写原始平台，没有再写音源或服务器的名字。 */
internal fun tvSourceName(source: String, origin: String = ""): String {
    resolveOrigin(origin)?.let { up -> originLabels[up]?.let { return it } }
    return when (source) {
        "kuwo" -> "酷我"
        "kugou" -> "酷狗"
        "migu" -> "咪咕"
        "netease" -> "网易云"
        "" -> "曲库"
        else -> tvLabels[source] ?: if (isServer(source)) "我的服务器" else source
    }
}

/** 名字后面补一句经过哪台服务器，和网页悬停提示一样：「QQ 音乐（经 家里的 Navidrome）」。 */
internal fun tvSourceVia(source: String, origin: String): String {
    val up = resolveOrigin(origin)
    if (up != null && originLabels[up] != null && isServer(source)) return "${originLabels[up]}（经 ${tvLabels[source] ?: "我的服务器"}）"
    return tvSourceName(source, origin)
}

/** 平台自己的图标。 */
private fun platformIcon(key: String): Int? = when (key) {
    "kuwo" -> R.drawable.source_kuwo
    "kugou" -> R.drawable.source_kugou
    "migu" -> R.drawable.source_migu
    "netease" -> R.drawable.source_netease
    "qq" -> R.drawable.source_qq
    "qishui" -> R.drawable.source_qishui
    "bili" -> R.drawable.source_bili
    "ytm" -> R.drawable.source_ytm
    "deezer" -> R.drawable.source_deezer
    "qianqian" -> R.drawable.source_qianqian
    else -> null
}

/** 服务器软件的徽标，认不出的用 Subsonic 的。 */
private fun serverIcon(brand: String): Int = when (brand) {
    "navidrome" -> R.drawable.server_navidrome
    "gonic" -> R.drawable.server_gonic
    "airsonic", "airsonic-advanced" -> R.drawable.server_airsonic
    "funkwhale" -> R.drawable.server_funkwhale
    "jellyfin" -> R.drawable.server_jellyfin
    "emby" -> R.drawable.server_emby
    else -> R.drawable.server_subsonic
}

/** 用户换上的角标图：在后台解码、缩到够用的大小，最多记 2 MB。 */
private val badges = object : LruCache<String, ImageBitmap>(2 * 1024 * 1024) {
    override fun sizeOf(key: String, value: ImageBitmap) = value.width * value.height * 4
}
private fun decodeBadge(data: String): ImageBitmap? = try {
    val bytes = Base64.decode(data.substringAfter(','), Base64.DEFAULT)
    val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
    BitmapFactory.decodeByteArray(bytes, 0, bytes.size, bounds)
    // 角标最大画到几十个点，缩到边长不小于 96 像素就够
    var sample = 1
    while (bounds.outWidth / (sample * 2) >= 96 && bounds.outHeight / (sample * 2) >= 96) sample *= 2
    BitmapFactory.decodeByteArray(bytes, 0, bytes.size, BitmapFactory.Options().apply { inSampleSize = sample })?.asImageBitmap()
} catch (e: Exception) { null }

@Composable
private fun ServerMark(source: String, modifier: Modifier) {
    val mark = tvServers[source]
    val data = mark?.badge?.takeIf { it.startsWith("data:image/") }
    var custom by remember(data) { mutableStateOf(data?.let { badges.get(it) }) }
    LaunchedEffect(data) {
        if (data != null && custom == null) custom = withContext(Dispatchers.IO) { decodeBadge(data) }?.also { badges.put(data, it) }
    }
    val shown = custom
    if (shown != null) Image(shown, null, modifier, contentScale = ContentScale.Crop)
    else Image(painterResource(serverIcon(mark?.brand.orEmpty())), null, modifier.background(Color.White).padding(1.dp), contentScale = ContentScale.Fit)
}

/**
 * 来源图标：内置平台画它自己的；Subsonic 服务器上的歌画原始平台，右下角叠服务器角标。
 * 角标画在图标外框之内（外框比图标大一圈），列表、焦点框都裁不到它。
 */
@Composable
internal fun SourceIcon(source: String, origin: String, size: Dp, modifier: Modifier = Modifier) {
    val up = resolveOrigin(origin)
    val main = platformIcon(up ?: source)
    val server = isServer(source)
    val corner = size * .52f
    Box(modifier.size(size + if (server && main != null) corner * .3f else 0.dp)) {
        val shape = RoundedCornerShape(size * .24f)
        when {
            main != null -> Image(painterResource(main), null, Modifier.size(size).clip(shape), contentScale = ContentScale.Crop)
            server -> ServerMark(source, Modifier.size(size).clip(shape))
            else -> Box(Modifier.size(size).clip(shape).background(Teal.copy(alpha = .3f)))
        }
        if (server && main != null) ServerMark(source, Modifier.align(Alignment.BottomEnd).size(corner).clip(CircleShape)
            .border(1.dp, Color(0xFF16222B), CircleShape))
    }
}

/** 图标加名字，列表右侧、播放页歌手那一行用。 */
@Composable
internal fun SourceTag(source: String, origin: String, modifier: Modifier = Modifier, size: Dp = 16.dp, text: TextUnit = 12.sp, color: Color = Muted) {
    Row(modifier, horizontalArrangement = Arrangement.spacedBy(6.dp), verticalAlignment = Alignment.CenterVertically) {
        SourceIcon(source, origin, size)
        FitText(tvSourceName(source, origin), color = color, fontSize = text)
    }
}

/** 列表右侧那一格：在线歌的来源图标加名字。 */
@Composable
internal fun TrackOrigin(t: NasTrack, modifier: Modifier = Modifier) {
    if (t.id <= 0 && !t.byName && t.source.isNotBlank()) SourceTag(t.source, t.origin, modifier)
}
