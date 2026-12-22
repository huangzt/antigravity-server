import org.jetbrains.kotlin.gradle.dsl.JvmTarget

plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
}

// FCM：只有存在 google-services.json 且未传入 -PskipGoogleServices=true 时才启用 Google Services 插件，
// 没有这个文件（或编译通用无私钥版 APK）时照常编译。运行时用 BuildConfig.HAS_FIREBASE_CONFIG 判断能否取 FCM token。
val skipGoogleServices = findProperty("skipGoogleServices")?.toString()?.toBooleanStrictOrNull() == true
val hasGoogleServicesConfig = !skipGoogleServices && listOf(
    "google-services.json",
    "src/debug/google-services.json",
    "src/release/google-services.json",
).any { file(it).exists() }
if (hasGoogleServicesConfig) {
    apply(plugin = "com.google.gms.google-services")
}

android {
    namespace = "com.antigravity.mobile"
    // 本机 SDK 已装的最新稳定平台是 android-36.1（Android 16 QPR2），需用 minor API level 写法
    compileSdk {
        version = release(36) {
            minorApiLevel = 1
        }
    }

    // 固定为本机已装的 build-tools，避免 AGP 自动下载 36.0.0
    buildToolsVersion = "36.1.0"

    defaultConfig {
        applicationId = "com.antigravity.mobile"
        minSdk = 26
        targetSdk = 36
        versionCode = 2
        versionName = "0.3.3"
        buildConfigField("boolean", "HAS_FIREBASE_CONFIG", hasGoogleServicesConfig.toString())
    }

    buildTypes {
        release {
            isMinifyEnabled = false
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro")
        }
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    buildFeatures {
        buildConfig = true
    }
}

kotlin {
    compilerOptions {
        jvmTarget.set(JvmTarget.JVM_17)
    }
}

// 零重型依赖：不用 Compose / AppCompat / Material。新增依赖前请在看板说明，避免并行改这个文件冲突。
dependencies {
    implementation("androidx.core:core-ktx:1.17.0")
    implementation("androidx.activity:activity-ktx:1.11.0")          // ComponentActivity + enableEdgeToEdge
    implementation("androidx.lifecycle:lifecycle-runtime-ktx:2.9.4") // lifecycleScope / repeatOnLifecycle
    implementation("androidx.webkit:webkit:1.14.0")                  // WebViewCompat.addDocumentStartJavaScript
    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-android:1.10.2")
    implementation(platform("com.google.firebase:firebase-bom:34.4.0"))
    implementation("com.google.firebase:firebase-messaging")          // FCM（无 google-services.json 也能编译）
    implementation("com.journeyapps:zxing-android-embedded:4.3.0")    // 扫码（View 体系，纯 androidx）
    implementation("androidx.fragment:fragment-ktx:1.6.2")           // 覆盖 zxing 传递的 fragment 1.1.0（registerForActivityResult 需 ≥1.3.0）

    testImplementation("junit:junit:4.13.2")                          // 纯 JVM 单测
    testImplementation("org.json:json:20250517")                    // JVM 单测里替换 android 的 org.json 桩
}
