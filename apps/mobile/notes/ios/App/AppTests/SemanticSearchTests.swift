import XCTest

@testable import App

/// Search by meaning in the app, on the model of Fixtures/EmbeddingModel, which the scheme names in
/// `NUMEN_EMBEDDING_DIR`. That model gives "wetland" the vector of "heron" and every other word another one.
final class SemanticSearchTests: XCTestCase {
    private static let plugin = "md.numen.engines.embeddings"
    private static let heron = "Heron of the semantic search test.md"
    private static let granite = "Granite of the semantic search test.md"
    private static let indexTimeout: TimeInterval = 120

    private var core: CoreClient!

    override func setUp() async throws {
        core = try CoreClient(answer: await CoreHost.shared.start())
        try core.writeNote(Self.heron, "The heron stands still in the shallow water by the reeds at dawn.\n")
        try core.writeNote(Self.granite, "Granite cools slowly deep under the ground and holds large crystals.\n")
    }

    override func tearDown() async throws {
        try await core.writeSettings(of: Self.plugin, ["enabled": "false"])
        try core.deleteNote(Self.heron)
        try core.deleteNote(Self.granite)
    }

    func testANoteIsFoundByItsMeaning() async throws {
        try await core.writeSettings(of: Self.plugin, ["enabled": "true", "source": "\"local\""])

        let nearHeron = try await waitForNote(Self.heron, meaning: "wetland")
        let nearGranite = try await waitForNote(Self.granite, meaning: "basalt")

        XCTAssertFalse(nearHeron.contains(Self.granite), "\(nearHeron)")
        XCTAssertFalse(nearGranite.contains(Self.heron), "\(nearGranite)")
        let byWords = try await core.findNotes("wetland", mode: "SEARCH_MODE_WORDS")
        XCTAssertFalse(byWords.contains(Self.heron), "\(byWords)")
    }

    private func waitForNote(_ name: String, meaning query: String) async throws -> [String] {
        let deadline = Date(timeIntervalSinceNow: Self.indexTimeout)
        var last = "no answer"
        while Date() < deadline {
            do {
                let found = try await core.findNotes(query, mode: "SEARCH_MODE_MEANING")
                if found.contains(name) { return found }
                last = "\(found)"
            } catch let error as CoreClient.CallError {
                last = error.answer
            }
            try await Task.sleep(for: .milliseconds(500))
        }
        throw CoreClient.CallError(answer: "searching \"\(query)\" by meaning did not find \(name): \(last)")
    }
}
