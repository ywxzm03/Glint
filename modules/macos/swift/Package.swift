// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "Macos",
    platforms: [.macOS(.v13)],
    products: [
        .library(name: "Macos", type: .dynamic, targets: ["Macos"]),
        .executable(name: "MacosChecks", targets: ["MacosChecks"]),
    ],
    dependencies: [],
    targets: [
        .target(name: "Macos"),
        .executableTarget(name: "MacosChecks", dependencies: ["Macos"]),
    ],
    swiftLanguageModes: [.v5]
)
