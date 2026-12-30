import XCTest

/// App Store Connect refuses an app whose binary calls an API that requires a reason and whose bundle declares none. The
/// core, SQLite and the preferences of Capacitor are linked into the binary, so the app declares their calls. A
/// framework has a binary of its own and declares its own.
final class PrivacyManifestTests: XCTestCase {
    func testTheAppDeclaresTheReasonOfEachSystemCall() throws {
        XCTAssertEqual(
            try getReasons(in: readManifest(of: .main)),
            [
                "NSPrivacyAccessedAPICategoryDiskSpace": ["E174.1"],
                "NSPrivacyAccessedAPICategoryFileTimestamp": ["C617.1"],
                "NSPrivacyAccessedAPICategorySystemBootTime": ["35F9.1"],
                "NSPrivacyAccessedAPICategoryUserDefaults": ["CA92.1"],
            ])
    }

    func testOnnxRuntimeDeclaresTheReasonOfItsSystemCalls() throws {
        let folder = try XCTUnwrap(Bundle.main.privateFrameworksURL).appending(path: "onnxruntime.framework")
        let manifest = try readManifest(of: XCTUnwrap(Bundle(url: folder), "the app carries no onnxruntime.framework"))

        XCTAssertEqual(try getReasons(in: manifest), ["NSPrivacyAccessedAPICategoryFileTimestamp": ["C617.1"]])
        XCTAssertEqual(manifest["NSPrivacyTracking"] as? Bool, false)
    }

    func testTheAppDeclaresNoTracking() throws {
        let manifest = try readManifest(of: .main)
        XCTAssertEqual(manifest["NSPrivacyTracking"] as? Bool, false)
        XCTAssertEqual(manifest["NSPrivacyTrackingDomains"] as? [String], [])

        let collected = try XCTUnwrap(manifest["NSPrivacyCollectedDataTypes"] as? [[String: Any]])
        XCTAssertFalse(collected.isEmpty)
        for entry in collected {
            XCTAssertEqual(entry["NSPrivacyCollectedDataTypeTracking"] as? Bool, false, "\(entry)")
        }
    }

    private func getReasons(in manifest: [String: Any]) throws -> [String: [String]] {
        let entries = try XCTUnwrap(manifest["NSPrivacyAccessedAPITypes"] as? [[String: Any]])
        let reasons = try entries.map { entry in
            (
                try XCTUnwrap(entry["NSPrivacyAccessedAPIType"] as? String),
                try XCTUnwrap(entry["NSPrivacyAccessedAPITypeReasons"] as? [String])
            )
        }
        return Dictionary(reasons, uniquingKeysWith: +)
    }

    private func readManifest(of bundle: Bundle) throws -> [String: Any] {
        let file = try XCTUnwrap(
            bundle.url(forResource: "PrivacyInfo", withExtension: "xcprivacy"),
            "no privacy manifest in \(bundle.bundleURL.lastPathComponent)")
        let content = try PropertyListSerialization.propertyList(from: Data(contentsOf: file), format: nil)
        return try XCTUnwrap(content as? [String: Any])
    }
}
