import UIKit
import UniformTypeIdentifiers

/// Puts a text on the clipboard of this device alone, which the system clears a minute later.
struct SensitiveClipboard {
    private static let lifetime: TimeInterval = 60

    var setItems: ([[String: Any]], [UIPasteboard.OptionsKey: Any]) -> Void = {
        UIPasteboard.general.setItems($0, options: $1)
    }

    func copy(_ text: String) {
        setItems(
            [[UTType.utf8PlainText.identifier: text]],
            [.localOnly: true, .expirationDate: Date(timeIntervalSinceNow: Self.lifetime)])
    }
}
