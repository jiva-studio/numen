import XCTest

/// These tests run inside the app, which starts the core before the first of them. The proxy of the scheme refuses
/// every address except those of this device.
final class ServerAddressTests: XCTestCase {
    func testTheAppUnderTestReachesNoServer() {
        let environment = ProcessInfo.processInfo.environment
        for name in ["HTTP_PROXY", "HTTPS_PROXY", "http_proxy", "https_proxy"] {
            XCTAssertEqual(environment[name], "http://127.0.0.1:9", name)
        }
    }
}
