import Capacitor
import XCTest

/// Capacitor prints every answer of a plugin while its log is on, and the answer of `start` holds the token of the core.
final class PageLogTests: XCTestCase {
    func testTheAnswersOfTheCoreAreNotLogged() {
        for isDebug in [true, false] {
            let configuration = InstanceConfiguration(with: InstanceDescriptor(), isDebug: isDebug)
            XCTAssertFalse(configuration.loggingEnabled, "the log is on with isDebug \(isDebug)")
        }
    }
}
