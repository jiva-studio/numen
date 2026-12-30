import LocalAuthentication

/// Asks the person for the screen lock of the phone: Face ID, Touch ID or the passcode.
struct ScreenLock {
    enum Outcome {
        case passed
        case canceled
    }

    var createContext: () -> LAContext = { LAContext() }

    /// Shows the reason and waits for the person. A phone with no passcode passes, and a lock that did not pass throws.
    func check(_ reason: String) async throws -> Outcome {
        do {
            let hasPassed = try await createContext().evaluatePolicy(
                .deviceOwnerAuthentication, localizedReason: reason)
            guard hasPassed else { throw LAError(.authenticationFailed) }
            return .passed
        } catch LAError.passcodeNotSet {
            return .passed
        } catch LAError.userCancel, LAError.systemCancel, LAError.appCancel {
            return .canceled
        }
    }
}
