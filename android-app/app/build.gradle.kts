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
        versionCode = propVersionCode ?: 2010399
        versionName = if (propVersionName.isNotEmpty()) propVersionName else "2.1.3"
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
    implementation("com.squareup.okhttp3:okhttp:4.12.0")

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

// Reuse the Box UI in an isolated, local WebView. Never bootstrap a live
// connection or hydrate an IP-scoped snapshot before checking the saved device.
val offlineAssets = layout.buildDirectory.dir("generated/boxOffline")
val prepareOfflineBox by tasks.registering(Sync::class) {
    val web = rootProject.file("../kindle-server/web")
    from(web) {
        include("*.js", "*.css", "*.html", "*.woff2", "*.png")
        into("offline")
    }
    into(offlineAssets)
    doLast {
        val output = destinationDir.resolve("offline")
        val app = output.resolve("app.js")
        val source = app.readText().replace("\r\n", "\n")
        val start = source.indexOf("\nbootstrapApp();\n(function initSnapshotPreHydrate()")
        val end = source.indexOf("\n})();", start)
        check(start >= 0 && end > start) { "Check the offline Box startup against the current web UI" }
        app.writeText(source.removeRange(start, end + "\n})();".length))
        val index = output.resolve("index.html")
        val html = index.readText().replace("\r\n", "\n").lineSequence()
            .filterNot { it.startsWith("<link rel=\"manifest\"") || it.startsWith("<link rel=\"icon\"") }
            .joinToString("\n")
        index.writeText(html.replace("</body>", """
            <script src="/assets/offline-device.js"></script>
            <script src="/assets/offline-entry.js"></script>
            </body>""".trimIndent()))
    }
}
android.sourceSets.getByName("main").assets.srcDir(offlineAssets)
tasks.named("preBuild") { dependsOn(prepareOfflineBox) }
