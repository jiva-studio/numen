// swift-tools-version: 6.0
import PackageDescription

/// The core, the speech library it calls and ONNX Runtime, which it opens. `make ios_libraries` builds them.
let package = Package(
    name: "NumenNative",
    platforms: [.iOS(.v18)],
    products: [.library(name: "NumenNative", targets: ["Numen", "NumenSpeech", "onnxruntime"])],
    targets: [
        .binaryTarget(name: "Numen", path: "Numen.xcframework"),
        .binaryTarget(name: "NumenSpeech", path: "NumenSpeech.xcframework"),
        .binaryTarget(name: "onnxruntime", path: "onnxruntime.xcframework"),
    ]
)
