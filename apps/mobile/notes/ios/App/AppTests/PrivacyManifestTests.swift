import XCTest

/// App Store Connect refuses an app whose binary calls an API that requires a reason and whose bundle declares none. The
/// core, SQLite and the preferences of Capacitor are linked into the binary, so the app declares their calls.
final class PrivacyManifestTests: XCTestCase {
    func testTheAppDeclaresTheReasonOfEachSystemCall() throws {
        let entries = try XCTUnwrap(readManifest()["NSPrivacyAccessedAPITypes"] as? [[String: Any]])
        let reasons = try entries.map { entry in
            (
                try XCTUnwrap(entry["NSPrivacyAccessedAPIType"] as? String),
                try XCTUnwrap(entry["NSPrivacyAccessedAPITypeReasons"] as? [String])
            )
        }

        XCTAssertEqual(
            Dictionary(reasons, uniquingKeysWith: +),
            [
                "NSPrivacyAccessedAPICategoryDiskSpace": ["E174.1"],
                "NSPrivacyAccessedAPICategoryFileTimestamp": ["C617.1"],
                "NSPrivacyAccessedAPICategorySystemBootTime": ["35F9.1"],
                "NSPrivacyAccessedAPICategoryUserDefaults": ["CA92.1"],
            ])
    }

    func testTheAppDeclaresNoTracking() throws {
        let manifest = try readManifest()
        XCTAssertEqual(manifest["NSPrivacyTracking"] as? Bool, false)
        XCTAssertEqual(manifest["NSPrivacyTrackingDomains"] as? [String], [])

        let collected = try XCTUnwrap(manifest["NSPrivacyCollectedDataTypes"] as? [[String: Any]])
        XCTAssertFalse(collected.isEmpty)
        for entry in collected {
            XCTAssertEqual(entry["NSPrivacyCollectedDataTypeTracking"] as? Bool, false, "\(entry)")
        }
    }

    private func readManifest() throws -> [String: Any] {
        let file = try XCTUnwrap(
            Bundle.main.url(forResource: "PrivacyInfo", withExtension: "xcprivacy"), "the app has no privacy manifest")
        let content = try PropertyListSerialization.propertyList(from: Data(contentsOf: file), format: nil)
        return try XCTUnwrap(content as? [String: Any])
    }
}
