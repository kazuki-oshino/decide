// swift-tools-version: 6.2
import PackageDescription

let package = Package(
    name: "Decide",
    platforms: [.macOS(.v26)],
    targets: [
        .target(name: "DecideCore"),
        .executableTarget(name: "Decide", dependencies: ["DecideCore"]),
        .testTarget(name: "DecideCoreTests", dependencies: ["DecideCore"]),
        .testTarget(name: "DecideTests", dependencies: ["Decide", "DecideCore"]),
    ]
)
