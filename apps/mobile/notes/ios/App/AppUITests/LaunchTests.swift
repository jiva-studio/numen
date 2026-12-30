import XCTest

/// Starts the app with every server on a closed port of the simulator. The proxy refuses any other address, so a build
/// that ignores the settings file reaches no server either.
final class LaunchTests: XCTestCase {
    private static let closedAddress = "http://127.0.0.1:9"
    private static let answerTimeout: TimeInterval = 60

    override func setUpWithError() throws {
        continueAfterFailure = false
    }

    func testANoteMadeOnThePageIsListedAfterARestart() throws {
        let title = "Anemone \(Int(Date().timeIntervalSince1970))"
        let app = try createApp(settings: Self.closedServers)

        app.launch()
        openNotes(in: app)
        app.buttons["Create note"].firstMatch.tap()
        let field = app.searchFields.firstMatch
        XCTAssertTrue(field.waitForExistence(timeout: Self.answerTimeout), "the page asks for no title")
        field.typeText(title)
        let create = app.buttons["Create note “\(title)”"]
        XCTAssertTrue(create.waitForExistence(timeout: Self.answerTimeout), "the page offers no note “\(title)”")
        create.tap()
        XCTAssertTrue(
            getNote(title, in: app).waitForExistence(timeout: Self.answerTimeout),
            "the core did not create “\(title)”")
        app.terminate()

        app.launch()
        openNotes(in: app)
        XCTAssertTrue(
            getNote(title, in: app).waitForExistence(timeout: Self.answerTimeout),
            "the notes do not list “\(title)” after a restart")
    }

    func testThePageSaysThatTheCoreDidNotStart() throws {
        let app = try createApp(settings: "{\"v\":1,")

        app.launch()

        XCTAssertTrue(
            app.staticTexts["Numen could not start"].waitForExistence(timeout: Self.answerTimeout),
            "the page does not say that the core did not start")
    }

    private static let closedServers = """
        {
          "v": 1,
          "md.numen.account": {"server": "\(closedAddress)"},
          "md.numen.sync": {"server": "\(closedAddress)", "signInServer": "\(closedAddress)"},
          "md.numen.compute": {"server": "\(closedAddress)", "signInServer": "\(closedAddress)"}
        }
        """

    private func createApp(settings: String) throws -> XCUIApplication {
        let file = FileManager.default.temporaryDirectory.appendingPathComponent("\(UUID().uuidString).json")
        try settings.write(to: file, atomically: true, encoding: .utf8)
        addTeardownBlock { try FileManager.default.removeItem(at: file) }

        let app = XCUIApplication()
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US"]
        app.launchEnvironment["NUMEN_SETTINGS_FILE"] = file.path
        for name in ["HTTP_PROXY", "HTTPS_PROXY", "http_proxy", "https_proxy"] {
            app.launchEnvironment[name] = Self.closedAddress
        }
        return app
    }

    private func openNotes(in app: XCUIApplication) {
        let notes = app.buttons["Notes"].firstMatch
        XCTAssertTrue(notes.waitForExistence(timeout: Self.answerTimeout), "the page did not open the vault of the core")
        notes.tap()
    }

    private func getNote(_ title: String, in app: XCUIApplication) -> XCUIElement {
        app.webViews.buttons.matching(NSPredicate(format: "label BEGINSWITH %@", title)).firstMatch
    }
}
