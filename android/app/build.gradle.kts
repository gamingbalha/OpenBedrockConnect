import java.io.File

plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.plugin.compose")
}

android {
    namespace = "org.openbedrockconnect.app"
    compileSdk = 37
    buildToolsVersion = "36.0.0"
    ndkVersion = "28.2.13676358"

    defaultConfig {
        applicationId = "org.openbedrockconnect.app"
        minSdk = 26
        targetSdk = 37
        versionCode = 5
        versionName = "1.0.4"
        testInstrumentationRunner = "androidx.test.runner.AndroidJUnitRunner"
    }
    buildTypes {
        debug {
            applicationIdSuffix = ".debug"
            ndk { abiFilters += listOf("arm64-v8a", "armeabi-v7a", "x86_64") }
        }
        release { // unsigned: the owner signs it with android/sign.ps1
            isMinifyEnabled = false
            ndk { abiFilters += listOf("arm64-v8a", "armeabi-v7a") }
            vcsInfo { include = false }
        }
    }
    buildFeatures { compose = true }
    dependenciesInfo { // an encrypted list only Google can read
        includeInApk = false
        includeInBundle = false
    }
}

// The Go core: core/, licences/ and mobile/ become obc.aar.
val repo: Directory = rootProject.layout.projectDirectory.dir("..")
val goBin = layout.buildDirectory.dir("gotools")
val goInputs = files(repo.file("go.mod"), repo.file("go.sum"))

val goTools = tasks.register<Exec>("goTools") {
    description = "Installs gomobile and gobind in the versions from go.mod."
    inputs.files(goInputs)
    outputs.dir(goBin)
    workingDir(repo)
    environment("GOBIN", goBin.get().asFile.path)
    commandLine("go", "install", "golang.org/x/mobile/cmd/gomobile", "golang.org/x/mobile/cmd/gobind")
}

val bindCore = tasks.register<Exec>("bindCore") {
    description = "Builds the Go core for Android."
    val aar = layout.buildDirectory.file("go/obc.aar")
    val sdk = androidComponents.sdkComponents.sdkDirectory
    val tools = goBin.get().asFile
    val jdk = System.getProperty("java.home")
    dependsOn(goTools)
    inputs.files(goInputs)
    inputs.files(listOf("core", "licences", "mobile").map { repo.dir(it).asFileTree.matching { include("**/*.go", "**/*.txt"); exclude("**/*_test.go") } })
    outputs.file(aar)
    workingDir(repo)
    environment("PATH", listOf(tools.path, "$jdk${File.separator}bin", System.getenv("PATH")).joinToString(File.pathSeparator))
    environment("JAVA_HOME", jdk)
    // -checklinkname=0: anet, which reads the phone's networks, reaches into Go's net package.
    commandLine(File(tools, if (File.separatorChar == '\\') "gomobile.exe" else "gomobile").path, "bind",
        "-target=android/arm64,android/arm,android/amd64", "-androidapi", "26",
        "-ldflags=-checklinkname=0 -s -w", "-trimpath", "-o", aar.get().asFile.path, "./mobile")
    val ndk = android.ndkVersion
    doFirst {
        val root = sdk.get().asFile
        environment("ANDROID_HOME", root.path)
        environment("ANDROID_NDK_HOME", File(root, "ndk/$ndk").path)
    }
}

dependencies {
    implementation(files(bindCore))

    implementation(platform("androidx.compose:compose-bom:2026.09.00"))
    implementation("androidx.compose.material3:material3")
    implementation("androidx.activity:activity-compose:1.13.1")
    implementation("androidx.core:core-ktx:1.20.0")

    testImplementation("junit:junit:4.13.2")
    testImplementation("org.json:json:20261213") // Android's own org.json is empty in tests on the PC

    androidTestImplementation(platform("androidx.compose:compose-bom:2026.09.00"))
    androidTestImplementation("androidx.test:runner:1.7.0")
    androidTestImplementation("androidx.test.ext:junit:1.3.0")
    androidTestImplementation("androidx.compose.ui:ui-test-junit4")
    androidTestImplementation("androidx.test.espresso:espresso-core:3.7.0") // Compose brings an older one that fails on Android 17
    debugImplementation("androidx.compose.ui:ui-test-manifest")
}
