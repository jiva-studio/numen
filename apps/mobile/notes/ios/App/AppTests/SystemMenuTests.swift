import UIKit
import XCTest

@testable import App

/// `shareText` and `openFile`, up to the menu the system draws.
@MainActor
final class SystemMenuTests: XCTestCase {
    private let plugin = NumenCorePlugin()
    private let screen = RecordingScreen()
    private let core = URL.applicationSupportDirectory.appendingPathComponent("numen")
    private let vault = "test-\(UUID().uuidString)"

    override func setUp() async throws {
        screen.view.frame = CGRect(x: 0, y: 0, width: 800, height: 600)
        plugin.getViewController = { [screen] in screen }
        plugin.presentOpenInMenu = { _, _, _ in
            XCTFail("the menu was opened")
            return false
        }
    }

    override func tearDown() async throws {
        for folder in ["vaults", "vault"] {
            try? FileManager.default.removeItem(at: core.appendingPathComponent(folder).appendingPathComponent(vault))
        }
    }

    // MARK: Sharing

    func testTheTextIsGivenToTheShareSheet() async throws {
        var shared: [Any] = []
        plugin.createShareSheet = { items in
            shared = items
            return UIActivityViewController(activityItems: items, applicationActivities: nil)
        }

        let answer = try await plugin.answer(to: "shareText", ["text": "anemone birch clover"])

        XCTAssertEqual(answer, .resolved)
        XCTAssertEqual(shared as? [String], ["anemone birch clover"])
        XCTAssertEqual(screen.presented.count, 1)
        XCTAssertTrue(screen.presented.first is UIActivityViewController)
    }

    /// iPadOS stops an app that presents the share sheet with no place to point it at.
    func testTheShareSheetPointsAtAPlaceOnTheScreen() async throws {
        _ = try await plugin.answer(to: "shareText", ["text": "anemone birch clover"])

        let popover = try XCTUnwrap(screen.presented.first?.popoverPresentationController)
        XCTAssertIdentical(popover.sourceView, screen.view)
        assertIsOnScreen(popover.sourceRect)
    }

    // MARK: Opening a file

    func testAFileOfAVaultIsGivenToTheMenu() async throws {
        for folder in ["vaults", "vault"] {
            let file = try createFile("\(folder)/\(vault)/Garden plan #1 50%.pdf")
            var opened: [URL?] = []
            plugin.presentOpenInMenu = { [screen] menu, rect, view in
                XCTAssertTrue(Thread.isMainThread)
                XCTAssertIdentical(view, screen.view)
                self.assertIsOnScreen(rect)
                opened.append(menu.url)
                return true
            }

            let answer = try await plugin.answer(to: "openFile", ["path": file.path])

            XCTAssertEqual(answer, .resolved)
            XCTAssertEqual(opened.map { $0?.path }, [file.path])
        }
    }

    /// The system does not keep the controller of the menu; without it the menu does nothing.
    func testTheMenuIsKeptWhileItIsOpen() async throws {
        let file = try createFile("vaults/\(vault)/plan.pdf")
        weak var opened: UIDocumentInteractionController?
        plugin.presentOpenInMenu = { menu, _, _ in
            opened = menu
            return true
        }

        _ = try await plugin.answer(to: "openFile", ["path": file.path])
        try await Task.sleep(for: .milliseconds(100))

        XCTAssertNotNil(opened)
    }

    func testAFileNoAppTakesIsRejectedWithNoApp() async throws {
        let file = try createFile("vaults/\(vault)/plan.invented")
        plugin.presentOpenInMenu = { _, _, _ in false }

        let answer = try await plugin.answer(to: "openFile", ["path": file.path])

        XCTAssertEqual(answer, .rejected(code: "no-app"))
    }

    func testAFileOutsideTheVaultsIsNotOpened() async throws {
        let outside = try createFile("vaults/\(vault)/../../\(vault).pdf")
        defer { try? FileManager.default.removeItem(at: outside) }
        let paths = [
            outside.standardizedFileURL.path,
            "\(core.path)/vaults/\(vault)/../../\(vault).pdf",
            Bundle.main.bundlePath + "/Info.plist",
            "",
        ]
        for path in paths {
            let answer = try await plugin.answer(to: "openFile", ["path": path])

            XCTAssertEqual(answer, .rejected(code: nil), path)
        }
    }

    // MARK: Helpers

    private func assertIsOnScreen(_ rect: CGRect, line: UInt = #line) {
        XCTAssertTrue(screen.view.bounds.contains(CGPoint(x: rect.midX, y: rect.midY)), "\(rect)", line: line)
        XCTAssertNotEqual(rect, .zero, line: line)
    }

    private func createFile(_ path: String) throws -> URL {
        try FileManager.default.createDirectory(
            at: core.appendingPathComponent("vaults/\(vault)"), withIntermediateDirectories: true)
        let file = core.appendingPathComponent(path)
        try FileManager.default.createDirectory(
            at: file.deletingLastPathComponent(), withIntermediateDirectories: true)
        try Data("invented".utf8).write(to: file)
        return file
    }
}

/// The screen of the app, which records what is presented on it.
private final class RecordingScreen: UIViewController {
    private(set) var presented: [UIViewController] = []

    override func present(_ controller: UIViewController, animated: Bool, completion: (() -> Void)? = nil) {
        XCTAssertTrue(Thread.isMainThread)
        presented.append(controller)
        completion?()
    }
}
