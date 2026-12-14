import java.util.Properties

plugins {
    id("com.android.application")
}

val signingPropsFile = rootProject.file(".signing/signing.properties")
val signingKeystoreFile = rootProject.file(".signing/release.jks")
val hasCustomSigning = signingPropsFile.exists() && signingKeystoreFile.exists()

android {
    namespace = "cn.legadobox.companion"
    compileSdk = 35

    val propVersionName = (project.findProperty("appVersionName") as String?)?.trim().orEmpty()
    val propVersionCode = (project.findProperty("appVersionCode") as String?)?.trim()?.toIntOrNull()

    defaultConfig {
        applicationId = "cn.legadobox.companion"
        minSdk = 26
        targetSdk = 35
        versionCode = propVersionCode ?: 1020099
        versionName = if (propVersionName.isNotEmpty()) propVersionName else "1.2.0"
    }

    androidResources {
        noCompress += "zip"
    }

    signingConfigs {
        if (hasCustomSigning) {
            create("release") {
                val props = Properties()
                signingPropsFile.inputStream().use { props.load(it) }
                storeFile = signingKeystoreFile
                storePassword = props.getProperty("storePassword")
                keyAlias = props.getProperty("keyAlias")
                keyPassword = props.getProperty("keyPassword")
            }
        }
    }

    buildTypes {
        release {
            isMinifyEnabled = false
            signingConfig = if (hasCustomSigning) {
                signingConfigs.getByName("release")
            } else {
                signingConfigs.getByName("debug")
            }
            proguardFiles(
                getDefaultProguardFile("proguard-android-optimize.txt"),
                "proguard-rules.pro"
            )
        }
        create("showcase") {
            initWith(getByName("release"))
            applicationIdSuffix = ".showcase"
            versionNameSuffix = "-showcase"
            matchingFallbacks += listOf("release")
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
}

dependencies {
    implementation("com.google.zxing:core:3.5.3")
    implementation("com.github.mwiede:jsch:0.2.21")

    testImplementation("junit:junit:4.13.2")
    testImplementation("org.json:json:20240303")
}

// Optional local UI and Bluetooth callback tests. No emulator, APK or runtime dependency.
if (providers.gradleProperty("remoteUiTests").isPresent) {
    android.sourceSets.getByName("test").java.srcDir("src/remoteTest/java")
    dependencies {
        testImplementation("org.robolectric:robolectric:4.14.1")
    }
    tasks.withType<Test>().configureEach {
        systemProperty("robolectric.dependency.repo.url", "https://repo.maven.apache.org/maven2")
    }
}
