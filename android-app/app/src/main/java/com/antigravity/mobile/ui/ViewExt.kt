package com.antigravity.mobile.ui

import android.content.Context
import android.view.View
import android.widget.LinearLayout
import android.widget.TextView
import androidx.core.view.ViewCompat
import androidx.core.view.WindowInsetsCompat
import androidx.core.view.updatePadding

/** 边到边模式下给根布局加系统栏 + 输入法的内边距。 */
fun View.applySystemBarPadding() {
    val base = paddingTop
    ViewCompat.setOnApplyWindowInsetsListener(this) { v, insets ->
        val bars = insets.getInsets(WindowInsetsCompat.Type.systemBars() or WindowInsetsCompat.Type.ime())
        v.updatePadding(left = base + bars.left, top = base + bars.top, right = base + bars.right, bottom = base + bars.bottom)
        insets
    }
}

fun Context.dp(value: Int): Int = (value * resources.displayMetrics.density).toInt()

/** 空壳页面通用的竖向根布局。 */
fun Context.verticalScreen(title: String): LinearLayout = LinearLayout(this).apply {
    orientation = LinearLayout.VERTICAL
    val p = dp(20)
    setPadding(p, p, p, p)
    addView(TextView(context).apply {
        text = title
        textSize = 22f
    })
    applySystemBarPadding()
}
