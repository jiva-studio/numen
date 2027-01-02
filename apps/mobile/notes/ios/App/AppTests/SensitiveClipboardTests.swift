import UIKit
import XCTest

@testable import App

@MainActor
final class SensitiveClipboardTests: XCTestCase {
    private let request = ["text": "anemone birch clover", "label": "Recovery words"]

    func testTheTextIsOnTheClipboardOfThePhone() async throws {
        defer { UIPasteboard.general.items = [] }

        let answer = try await NumenCorePlugin().answer(to: "copySensitiveText", request)

        XCTAssertEqual(answer, .resolved)
        XCTAssertEqual(UIPasteboard.general.string, "anemone birch clover")
    }

    func testAnOrdinaryTextIsOnTheClipboardOfThePhone() async throws {
        defer { UIPasteboard.general.items = [] }

        let answer = try await NumenCorePlugin().answer(to: "copyText", ["text": "Peas go out in March."])

        XCTAssertEqual(answer, .resolved)
        XCTAssertEqual(UIPasteboard.general.string, "Peas go out in March.")
    }

    func testTheTextStaysOnThisDeviceAndExpiresAfterAMinute() async throws {
        var copies: [(items: [[String: Any]], options: [UIPasteboard.OptionsKey: Any])] = []
        let plugin = NumenCorePlugin()
        plugin.clipboard = SensitiveClipboard(setItems: { items, options in
            XCTAssertTrue(Thread.isMainThread)
            copies.append((items, options))
        })
        let before = Date()

        let answer = try await plugin.answer(to: "copySensitiveText", request)

        let after = Date()
        XCTAssertEqual(answer, .resolved)
        XCTAssertEqual(copies.count, 1)
        let copy = try XCTUnwrap(copies.first)
        XCTAssertEqual(copy.items.count, 1)
        XCTAssertEqual(copy.options[.localOnly] as? Bool, true)
        let expiry = try XCTUnwrap(copy.options[.expirationDate] as? Date)
        XCTAssertGreaterThanOrEqual(expiry, before.addingTimeInterval(60))
        XCTAssertLessThanOrEqual(expiry, after.addingTimeInterval(60))
    }
}
