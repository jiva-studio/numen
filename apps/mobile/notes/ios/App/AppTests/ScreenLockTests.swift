import LocalAuthentication
import XCTest

@testable import App

/// The page shows the recovery words once `checkScreenLock` resolves.
@MainActor
final class ScreenLockTests: XCTestCase {
    private let request = ["title": "Recovery words", "description": "Unlock to see the words"]

    /// The first context waits until a new simulator has started the service of the screen lock.
    override class func setUp() {
        super.setUp()
        _ = LAContext()
    }

    func testTheCallResolvesOnlyAfterTheScreenLockPassed() async throws {
        let context = PromptContext()
        let asked = expectation(description: "the system asks for the screen lock")
        context.onAsk = { asked.fulfill() }
        let call = try PluginCallProbe("checkScreenLock", request, to: createPlugin { context })
        await fulfillment(of: [asked], timeout: 5)

        XCTAssertFalse(call.isAnswered)
        context.finish(with: nil)

        let answer = try await call.getAnswer()
        XCTAssertEqual(answer, .resolved)
    }

    func testThePromptAcceptsThePasscodeAndShowsTheDescription() async throws {
        let context = PromptContext(answer: .success(()))

        _ = try await createPlugin { context }.answer(to: "checkScreenLock", request)

        XCTAssertEqual(context.policies, [.deviceOwnerAuthentication])
        XCTAssertEqual(context.reason, "Unlock to see the words")
    }

    func testAPromptClosedByThePersonTheSystemOrTheAppIsCanceled() async throws {
        for code in [LAError.userCancel, .systemCancel, .appCancel] {
            let plugin = createPlugin { PromptContext(answer: .failure(LAError(code))) }

            let answer = try await plugin.answer(to: "checkScreenLock", request)

            XCTAssertEqual(answer, .rejected(code: "screen-lock-canceled"), "LAError \(code.rawValue)")
        }
    }

    func testEveryOtherErrorOfThePromptFailsWithNoCode() async throws {
        let codes: [LAError.Code] = [
            .authenticationFailed, .userFallback, .biometryNotAvailable, .biometryNotEnrolled, .biometryLockout,
            .invalidContext, .notInteractive,
        ]
        for code in codes {
            let plugin = createPlugin { PromptContext(answer: .failure(LAError(code))) }

            let answer = try await plugin.answer(to: "checkScreenLock", request)

            XCTAssertEqual(answer, .rejected(code: nil), "LAError \(code.rawValue)")
        }
    }

    func testAPhoneWithNoPasscodeResolves() async throws {
        let plugin = createPlugin { PromptContext(refusal: LAError(.passcodeNotSet)) }

        let answer = try await plugin.answer(to: "checkScreenLock", request)

        XCTAssertEqual(answer, .resolved)
    }

    func testAPhoneThatCannotAskForAnotherReasonFails() async throws {
        let plugin = createPlugin { PromptContext(refusal: LAError(.notInteractive)) }

        let answer = try await plugin.answer(to: "checkScreenLock", request)

        XCTAssertEqual(answer, .rejected(code: nil))
    }

    /// A context that passed once passes again without asking.
    func testEveryCallAsksWithANewContext() async throws {
        var contexts: [PromptContext] = []
        let plugin = createPlugin {
            contexts.append(PromptContext(answer: .success(())))
            return contexts[contexts.count - 1]
        }

        for _ in 0..<2 {
            _ = try await plugin.answer(to: "checkScreenLock", request)
        }

        XCTAssertEqual(contexts.count, 2)
        XCTAssertTrue(contexts.allSatisfy { $0.reason != nil })
    }

    private func createPlugin(_ createContext: @escaping () -> LAContext) -> NumenCorePlugin {
        let plugin = NumenCorePlugin()
        plugin.screenLock = ScreenLock(createContext: createContext)
        return plugin
    }
}

/// Answers in place of the system prompt.
private final class PromptContext: LAContext {
    private let refusal: LAError?
    private let answer: Result<Void, LAError>?
    private var reply: ((Bool, Error?) -> Void)?
    private(set) var policies: Set<LAPolicy> = []
    private(set) var reason: String?
    var onAsk: () -> Void = {}

    /// With a refusal the phone cannot ask at all; with no answer the prompt stays open until `finish`.
    init(refusal: LAError? = nil, answer: Result<Void, LAError>? = nil) {
        self.refusal = refusal
        self.answer = answer
        super.init()
    }

    override func canEvaluatePolicy(_ policy: LAPolicy, error: NSErrorPointer) -> Bool {
        policies.insert(policy)
        error?.pointee = refusal.map { $0 as NSError }
        return refusal == nil
    }

    override func evaluatePolicy(
        _ policy: LAPolicy, localizedReason: String, reply: @escaping (Bool, Error?) -> Void
    ) {
        policies.insert(policy)
        reason = localizedReason
        self.reply = reply
        if let refusal {
            finish(with: refusal)
        } else if case .failure(let error) = answer {
            finish(with: error)
        } else if case .success = answer {
            finish(with: nil)
        }
        onAsk()
    }

    func finish(with error: LAError?) {
        let reply = self.reply
        DispatchQueue.global().async { reply?(error == nil, error.map { $0 as NSError }) }
    }
}
