package com.antigravity.mobile.ui

import android.content.Context
import android.content.Intent
import android.graphics.Typeface
import android.graphics.drawable.GradientDrawable
import android.net.Uri
import android.os.Build
import android.provider.Settings
import android.text.TextUtils
import android.view.Gravity
import android.view.HapticFeedbackConstants
import android.view.View
import android.widget.Button
import android.widget.EditText
import android.widget.LinearLayout
import android.widget.Switch
import android.widget.TextView
import androidx.core.content.ContextCompat
import androidx.core.view.ViewCompat
import androidx.core.view.WindowInsetsCompat
import androidx.core.view.updatePadding
import com.antigravity.mobile.R

/** 边到边模式下给根布局加系统栏 + 刘海 + 输入法的内边距，保证输入框不被软键盘挡住。 */
fun View.applySystemBarPadding(extraHorizontalDp: Int = 0, extraVerticalDp: Int = 0) {
    val baseH = if (extraHorizontalDp > 0) context.dp(extraHorizontalDp) else paddingLeft
    val baseV = if (extraVerticalDp > 0) context.dp(extraVerticalDp) else paddingTop
    ViewCompat.setOnApplyWindowInsetsListener(this) { v, insets ->
        val bars = insets.getInsets(
            WindowInsetsCompat.Type.systemBars() or
                WindowInsetsCompat.Type.displayCutout() or
                WindowInsetsCompat.Type.ime(),
        )
        v.updatePadding(
            left = baseH + bars.left,
            top = baseV + bars.top,
            right = baseH + bars.right,
            bottom = baseV + bars.bottom,
        )
        insets
    }
    ViewCompat.requestApplyInsets(this)
}

fun Context.dp(value: Int): Int = (value * resources.displayMetrics.density).toInt()

fun Context.colorRes(id: Int): Int = ContextCompat.getColor(this, id)

fun Context.roundedBg(
    fillColorRes: Int,
    radiusDp: Int = 14,
    strokeColorRes: Int? = null,
    strokeWidthDp: Int = 1,
): GradientDrawable = GradientDrawable().apply {
    shape = GradientDrawable.RECTANGLE
    cornerRadius = dp(radiusDp).toFloat()
    setColor(colorRes(fillColorRes))
    if (strokeColorRes != null) {
        setStroke(dp(strokeWidthDp).coerceAtLeast(1), colorRes(strokeColorRes))
    }
}

fun View.performConfirmHaptic() {
    val flag = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
        HapticFeedbackConstants.CONFIRM
    } else {
        HapticFeedbackConstants.KEYBOARD_TAP
    }
    performHapticFeedback(flag)
}

fun Context.openAppNotificationSettings() {
    val intent = Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS).apply {
        putExtra(Settings.EXTRA_APP_PACKAGE, packageName)
    }
    val fallback = Intent(
        Settings.ACTION_APPLICATION_DETAILS_SETTINGS,
        Uri.fromParts("package", packageName, null),
    )
    runCatching { startActivity(intent) }.onFailure { runCatching { startActivity(fallback) } }
}

fun Context.openAppDetailsSettings() {
    val intent = Intent(
        Settings.ACTION_APPLICATION_DETAILS_SETTINGS,
        Uri.fromParts("package", packageName, null),
    )
    runCatching { startActivity(intent) }
}

fun Context.sectionHeader(title: String): TextView = TextView(this).apply {
    text = title
    textSize = 13f
    setTypeface(typeface, Typeface.BOLD)
    setTextColor(colorRes(R.color.agy_text_secondary))
    setPadding(dp(4), dp(16), dp(4), dp(8))
}

fun Context.cardContainer(): LinearLayout = LinearLayout(this).apply {
    orientation = LinearLayout.VERTICAL
    background = roundedBg(R.color.agy_surface, radiusDp = 14, strokeColorRes = R.color.agy_divider)
    val p = dp(14)
    setPadding(p, p, p, p)
    layoutParams = LinearLayout.LayoutParams(
        LinearLayout.LayoutParams.MATCH_PARENT,
        LinearLayout.LayoutParams.WRAP_CONTENT,
    )
}

fun Context.dividerView(): View = View(this).apply {
    setBackgroundColor(colorRes(R.color.agy_divider))
    layoutParams = LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, dp(1).coerceAtLeast(1)).apply {
        topMargin = dp(10)
        bottomMargin = dp(10)
    }
}

fun Context.styledInput(hintText: String): EditText = EditText(this).apply {
    hint = hintText
    textSize = 15f
    setTextColor(colorRes(R.color.agy_text_primary))
    setHintTextColor(colorRes(R.color.agy_text_secondary))
    background = roundedBg(R.color.agy_input_bg, radiusDp = 10, strokeColorRes = R.color.agy_divider)
    setPadding(dp(12), dp(11), dp(12), dp(11))
    isSingleLine = true
    layoutParams = LinearLayout.LayoutParams(
        LinearLayout.LayoutParams.MATCH_PARENT,
        LinearLayout.LayoutParams.WRAP_CONTENT,
    )
}

fun Context.primaryButton(label: String, onClick: () -> Unit): Button = Button(this).apply {
    text = label
    isAllCaps = false
    textSize = 15f
    setTypeface(typeface, Typeface.BOLD)
    setTextColor(colorRes(R.color.agy_accent_text))
    background = roundedBg(R.color.agy_accent, radiusDp = 12)
    setPadding(dp(16), dp(12), dp(16), dp(12))
    minHeight = dp(46)
    stateListAnimator = null
    setOnClickListener { onClick() }
}

fun Context.secondaryButton(label: String, onClick: () -> Unit): Button = Button(this).apply {
    text = label
    isAllCaps = false
    textSize = 14f
    setTextColor(colorRes(R.color.agy_text_primary))
    background = roundedBg(R.color.agy_input_bg, radiusDp = 10, strokeColorRes = R.color.agy_divider)
    setPadding(dp(14), dp(10), dp(14), dp(10))
    minHeight = dp(42)
    stateListAnimator = null
    setOnClickListener { onClick() }
}

fun Context.switchRow(
    title: String,
    checked: Boolean,
    onToggle: (Boolean) -> Unit,
): Pair<LinearLayout, Switch> {
    val sw = Switch(this).apply {
        isChecked = checked
        setOnCheckedChangeListener { _, isChecked -> onToggle(isChecked) }
    }
    val row = LinearLayout(this).apply {
        orientation = LinearLayout.HORIZONTAL
        gravity = Gravity.CENTER_VERTICAL
        addView(TextView(context).apply {
            text = title
            textSize = 15f
            setTextColor(colorRes(R.color.agy_text_primary))
            maxLines = 2
            ellipsize = TextUtils.TruncateAt.END
            layoutParams = LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f).apply {
                marginEnd = dp(12)
            }
        })
        addView(sw)
    }
    return row to sw
}

/** 通用竖向根布局。 */
fun Context.verticalScreen(title: String): LinearLayout = LinearLayout(this).apply {
    orientation = LinearLayout.VERTICAL
    setBackgroundColor(colorRes(R.color.agy_background))
    val p = dp(20)
    setPadding(p, p, p, p)
    addView(TextView(context).apply {
        text = title
        textSize = 22f
        setTypeface(typeface, Typeface.BOLD)
        setTextColor(colorRes(R.color.agy_text_primary))
    })
    applySystemBarPadding(extraHorizontalDp = 20, extraVerticalDp = 20)
}
