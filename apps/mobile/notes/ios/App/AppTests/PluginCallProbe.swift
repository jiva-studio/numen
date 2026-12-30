import Capacitor
import XCTest

@testable import App

/// One call of the page to the plugin: found by its registered name and made off the main thread, as the bridge does.
final class PluginCallProbe {
    enum Answer: Equatable {
        case resolved
        case rejected(code: String?)
    }

    private let answered = XCTestExpectation(description: "the plugin answers the call")
    private let lock = NSLock()
    private var answers: [Answer] = []
    private var call: CAPPluginCall?

    init(_ name: String, _ options: [String: Any], to plugin: NumenCorePlugin) throws {
        let method = try XCTUnwrap(plugin.pluginMethods.first { $0.name == name }, "the page cannot call \(name)")
        let call = try XCTUnwrap(CAPPluginCall(
            callbackId: "1",
            methodName: name,
            options: options,
            success: { [weak self] _, _ in self?.add(.resolved) },
            error: { [weak self] failure in self?.add(.rejected(code: failure?.code)) }))
        self.call = call
        DispatchQueue(label: "bridge").async { _ = plugin.perform(method.selector, with: call) }
    }

    var isAnswered: Bool { lock.withLock { !answers.isEmpty } }

    func getAnswer() async throws -> Answer {
        _ = await XCTWaiter().fulfillment(of: [answered], timeout: 5)
        let answers = lock.withLock { self.answers }
        XCTAssertLessThanOrEqual(answers.count, 1, "the call was answered more than once")
        return try XCTUnwrap(answers.first, "the call was never answered")
    }

    private func add(_ answer: Answer) {
        lock.withLock { answers.append(answer) }
        answered.fulfill()
    }
}

extension NumenCorePlugin {
    func answer(to name: String, _ options: [String: Any]) async throws -> PluginCallProbe.Answer {
        try await PluginCallProbe(name, options, to: self).getAnswer()
    }
}
