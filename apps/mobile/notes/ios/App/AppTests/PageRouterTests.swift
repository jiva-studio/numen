import Capacitor
import XCTest

@testable import App

/// The Go runtime makes the app bundle the current directory when it loads. A router that resolves the empty path
/// against it answers the bundle in place of the page.
@MainActor
final class PageRouterTests: XCTestCase {
    private let previousDirectory = FileManager.default.currentDirectoryPath
    private var router: Router!

    override func setUp() async throws {
        XCTAssertTrue(FileManager.default.changeCurrentDirectoryPath(Bundle.main.bundlePath))
        router = BridgeViewController().router()
        router.basePath = "/app/public"
    }

    override func tearDown() async throws {
        XCTAssertTrue(FileManager.default.changeCurrentDirectoryPath(previousDirectory))
    }

    func testTheEmptyPathOpensThePage() {
        XCTAssertEqual(router.route(for: ""), "/app/public/index.html")
        XCTAssertEqual(router.route(for: "/"), "/app/public/index.html")
    }

    func testAFileOfThePageIsServedFromItsPath() {
        XCTAssertEqual(router.route(for: "/assets/index.js"), "/app/public/assets/index.js")
    }
}
