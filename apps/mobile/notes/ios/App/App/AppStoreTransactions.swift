import StoreKit

/// Listens to what the App Store reports while no purchase call waits for it: a transaction made outside the app or
/// approved later, a renewal, and a plan the person chose on the page of the app in the App Store.
@MainActor
final class AppStoreTransactions {
    static let shared = AppStoreTransactions()

    /// Receives each verified, unfinished transaction that is not a renewal.
    var onChange: (() -> Void)?

    /// Receives the product of each purchase intent. The last intent that came earlier is received at once.
    var onIntent: ((String) -> Void)? {
        didSet {
            guard let onIntent, let productId = pendingIntent else { return }
            pendingIntent = nil
            onIntent(productId)
        }
    }

    private var pendingIntent: String?
    private var listeners: [Task<Void, Never>] = []

    deinit {
        for listener in listeners { listener.cancel() }
    }

    func start() {
        listeners = [
            Task { [weak self] in
                for await update in Transaction.updates { await self?.receiveUpdate(update) }
            },
            Task { [weak self] in
                for await intent in PurchaseIntent.intents { self?.receiveIntent(productId: intent.product.id) }
            },
        ]
    }

    func receiveIntent(productId: String) {
        if let onIntent { onIntent(productId) } else { pendingIntent = productId }
    }

    private func receiveUpdate(_ update: VerificationResult<Transaction>) async {
        guard case .verified(let transaction) = update else { return }
        if transaction.reason == .renewal {
            // The App Store tells the account server of a renewal by itself.
            await transaction.finish()
        } else if await Self.isUnfinished(transaction) {
            onChange?()
        }
    }

    /// A renewal also sends the finished purchase it follows.
    private static func isUnfinished(_ transaction: Transaction) async -> Bool {
        for await unfinished in Transaction.unfinished where unfinished.unsafePayloadValue.id == transaction.id {
            return true
        }
        return false
    }
}
