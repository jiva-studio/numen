import Foundation
import Security

enum KeyVaultError: LocalizedError {
    case keychain(OSStatus)
    case notText

    var errorDescription: String? {
        switch self {
        case .keychain(let status):
            "The Keychain refused the key: \(SecCopyErrorMessageString(status, nil) as String? ?? "") (\(status))"
        case .notText: "The key in the Keychain is not text."
        }
    }
}
