import XCTest

/// App Store Connect refuses an app whose nested framework names no identifier, no version or another minimum iOS than
/// the one its binary was linked for.
final class RuntimeFrameworkTests: XCTestCase {
    func testTheAppCarriesOnnxRuntimeWithItsPropertiesAndLicense() throws {
        let folder = try XCTUnwrap(Bundle.main.privateFrameworksURL).appending(path: "onnxruntime.framework")
        let framework = try XCTUnwrap(Bundle(url: folder), "the app carries no onnxruntime.framework")

        XCTAssertEqual(framework.bundleIdentifier, "com.microsoft.onnxruntime")
        XCTAssertEqual(getProperty("CFBundlePackageType", of: framework), "FMWK")
        XCTAssertEqual(getProperty("CFBundleExecutable", of: framework), "onnxruntime")
        XCTAssertNotNil(getProperty("CFBundleVersion", of: framework))
        XCTAssertNotNil(getProperty("CFBundleShortVersionString", of: framework))
        XCTAssertEqual(getProperty("MinimumOSVersion", of: framework), getProperty("MinimumOSVersion", of: .main))
        for name in ["LICENSE", "ThirdPartyNotices.txt"] {
            XCTAssertTrue(FileManager.default.fileExists(atPath: folder.appending(path: name).path), name)
        }
    }

    private func getProperty(_ name: String, of bundle: Bundle) -> String? {
        bundle.object(forInfoDictionaryKey: name) as? String
    }
}
