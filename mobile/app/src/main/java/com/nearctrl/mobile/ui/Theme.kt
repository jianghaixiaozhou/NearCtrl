package com.nearctrl.mobile.ui

import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.graphics.Color

private val NearCtrlLightScheme = lightColorScheme(
    primary = Color(0xFF0F62FE),
    onPrimary = Color.White,
    background = Color(0xFFFFFFFF),
    onBackground = Color(0xFF0F172A),
    surface = Color(0xFFF4F6F8),
    onSurface = Color(0xFF0F172A),
    surfaceVariant = Color(0xFFE9EEF5),
    onSurfaceVariant = Color(0xFF526071),
    outline = Color(0xFFDFE4EA),
    error = Color(0xFFDC2626),
    onError = Color.White
)

@Composable
fun NearCtrlTheme(content: @Composable () -> Unit) {
    MaterialTheme(
        colorScheme = NearCtrlLightScheme,
        content = content
    )
}
