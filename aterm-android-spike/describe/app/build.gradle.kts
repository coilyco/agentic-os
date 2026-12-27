plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
}

android {
    namespace = "dev.coilyco.treehouse.spike.describe"
    compileSdk = 36
    defaultConfig {
        // Its own id, so it installs beside the real app and uninstalls alone.
        applicationId = "dev.coilyco.treehouse.spike.describe"
        minSdk = 33
        targetSdk = 36
        versionCode = 1
        versionName = "spike"
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
}

kotlin {
    jvmToolchain(17)
}

dependencies {
    implementation("com.google.mlkit:genai-image-description:1.0.0-beta2")
    implementation("com.google.mlkit:genai-prompt:1.0.0")
    implementation("com.google.mlkit:text-recognition:16.0.1")
    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-android:1.10.2")
    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-guava:1.10.2")
    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-play-services:1.10.2")
}
