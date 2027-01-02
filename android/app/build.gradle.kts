import java.io.File
import java.io.FileInputStream
import java.util.Properties

plugins {
    alias(libs.plugins.android.application)
    alias(libs.plugins.kotlin.compose)
    jacoco
}

val signingProperties = Properties().apply {
    val signingFile = File(System.getProperty("user.home"), ".gradle/apsu-signing.properties")
    if (signingFile.exists()) {
        FileInputStream(signingFile).use { load(it) }
    }
}

fun signingValue(envName: String, propertyName: String): String? =
    System.getenv(envName)?.takeIf { it.isNotBlank() }
        ?: signingProperties.getProperty(propertyName)?.takeIf { it.isNotBlank() }

android {
    namespace = "io.github.ijin.apsu"
    compileSdk = 35

    val appVersion = project.findProperty("appVersion") as? String ?: "1.6.0"

    defaultConfig {
        applicationId = "io.github.ijin.apsu"
        minSdk = 26
        targetSdk = 34
        versionCode = 2
        versionName = appVersion

        testInstrumentationRunner = "androidx.test.runner.AndroidJUnitRunner"
    }

    val storeFilePath = signingValue("APSU_KEYSTORE_FILE", "APSU_KEYSTORE_FILE")
    val storePassword = signingValue("APSU_KEYSTORE_PASSWORD", "APSU_KEYSTORE_PASSWORD")
    val keyAlias = signingValue("APSU_KEY_ALIAS", "APSU_KEY_ALIAS")
    val keyPassword = signingValue("APSU_KEY_PASSWORD", "APSU_KEY_PASSWORD")

    val hasReleaseSigning = !storeFilePath.isNullOrEmpty() &&
            file(storeFilePath).exists() &&
            !storePassword.isNullOrEmpty() &&
            !keyAlias.isNullOrEmpty()

    signingConfigs {
        if (hasReleaseSigning) {
            create("release") {
                storeFile = file(storeFilePath)
                this.storePassword = storePassword
                this.keyAlias = keyAlias
                this.keyPassword = keyPassword ?: storePassword
            }
        }
    }

    buildTypes {
        debug {
            enableUnitTestCoverage = true
        }
        release {
            isMinifyEnabled = false
            if (hasReleaseSigning) {
                signingConfig = signingConfigs.getByName("release")
            }
            proguardFiles(
                getDefaultProguardFile("proguard-android-optimize.txt"),
                "proguard-rules.pro"
            )
        }
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    buildFeatures {
        compose = true
        buildConfig = true
    }
}

dependencies {
    implementation(platform(libs.androidx.compose.bom))
    implementation(libs.androidx.activity.compose)
    implementation(libs.androidx.compose.material3)
    implementation(libs.androidx.compose.ui)
    implementation(libs.androidx.compose.ui.graphics)
    implementation(libs.androidx.compose.ui.tooling.preview)
    implementation(libs.androidx.core.ktx)
    implementation(libs.androidx.lifecycle.runtime.ktx)
    // Material icons core (minimal base set of icons)
    implementation("androidx.compose.material:material-icons-core")

    testImplementation(libs.junit)
    testImplementation("org.json:json:20240303")

    debugImplementation(libs.androidx.compose.ui.tooling)
}

val verifyNativeLibraries = tasks.register("verifyNativeLibraries") {
    val jniRoot = layout.projectDirectory.dir("src/main/jniLibs").asFile
    val failOnMissing = providers.gradleProperty("requireNativeLibraries").orNull?.toBoolean() ?: false
    doLast {
        val abiDirs = jniRoot.listFiles()?.filter { it.isDirectory } ?: emptyList()
        val missing = abiDirs.filter { !File(it, "libapsuserver.so").isFile }
        if (abiDirs.isEmpty()) {
            val message = "No native engine ABI directories found under src/main/jniLibs; " +
                "run scripts/build_android_native.sh before building the APK"
            if (failOnMissing) {
                throw IllegalStateException(message)
            }
            logger.warn(message)
            return@doLast
        }
        if (missing.isNotEmpty()) {
            val message = "Missing libapsuserver.so in ABI directories: " +
                missing.joinToString(", ") { it.name }
            if (failOnMissing) {
                throw IllegalStateException(message)
            }
            logger.warn(message)
        }
    }
}

tasks.named("preBuild") {
    dependsOn(verifyNativeLibraries)
}
