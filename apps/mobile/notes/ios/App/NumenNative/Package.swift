// swift-tools-version: 6.0
import PackageDescription

/// The core and the speech library it calls, which `make ios_libraries` builds.
let package = Package(
    name: "NumenNative",
    platforms: [.iOS(.v18)],
    products: [.library(name: "NumenNative", targets: ["Numen", "NumenSpeech"])],
    targets: [
        .binaryTarget(name: "Numen", path: "Numen.xcframework"),
        .binaryTarget(name: "NumenSpeech", path: "NumenSpeech.xcframework"),
    ]
)
