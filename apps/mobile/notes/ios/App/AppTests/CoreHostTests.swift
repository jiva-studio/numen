import XCTest

@testable import App

final class CoreHostTests: XCTestCase {
    func testThePageGetsTheSubscriptionsPageOfTheAppStore() async throws {
        let answer = try await CoreHost.shared.start()

        XCTAssertEqual(answer["subscriptionsUrl"] as? String, "https://apps.apple.com/account/subscriptions")
    }
}
