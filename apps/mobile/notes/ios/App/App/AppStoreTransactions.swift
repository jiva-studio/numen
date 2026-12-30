import StoreKit

/// Listens to what the App Store reports while no purchase call waits for it: a transaction made outside the app or
/// approved later, a renewal, and a plan the person chose on the page of the app in the App Store.
@MainActor
final class AppStoreTransactions {
    static let shared = AppStoreTransactions()

    /// Called once for each verified, unfinished purchase that no purchase call returned.
    var onChange: (() -> Void)?

    /// Receives the product of each purchase intent. The last intent that came earlier is received at once.
    var onIntent: ((String) -> Void)? {
        didSet {
            guard let onIntent, let productId = pendingIntent else { return }
            pendingIntent = nil
            onIntent(productId)
        }
    }

    private(set) var isPurchasing = false
    /// The purchases the page knows: reported by `onChange` or returned by a purchase call.
    private var knownPurchases: Set<UInt64> = []
    private var pendingIntent: String?
    private var listeners: [Task<Void, Never>] = []

    deinit {
        for listener in listeners { listener.cancel() }
    }

    func start() {
        listeners = [
            Task { [weak self] in
                for await _ in Transaction.updates { await self?.handleUnfinished() }
            },
            // A transaction the App Store loads for a query changes the status and sends no transaction update.
            Task { [weak self] in
                await self?.handleUnfinished()
                for await _ in Product.SubscriptionInfo.Status.updates { await self?.handleUnfinished() }
            },
            Task { [weak self] in
                for await intent in PurchaseIntent.intents { self?.receiveIntent(productId: intent.product.id) }
            },
        ]
    }

    /// Holds back the reports until `endPurchase`: the App Store can send a transaction before the call returns it.
    func beginPurchase() {
        isPurchasing = true
    }

    /// Reports the purchases that arrived during the call, except the one it returned.
    func endPurchase(transactionId: UInt64?) {
        isPurchasing = false
        if let transactionId { knownPurchases.insert(transactionId) }
        Task { await handleUnfinished() }
    }

    func receiveIntent(productId: String) {
        if let onIntent { onIntent(productId) } else { pendingIntent = productId }
    }

    /// Finishes the renewals, of which the App Store tells the account server by itself, and reports the new purchases.
    func handleUnfinished() async {
        for await case .verified(let transaction) in Transaction.unfinished {
            if transaction.reason == .renewal {
                await transaction.finish()
            } else if let onChange, !isPurchasing, knownPurchases.insert(transaction.id).inserted {
                onChange()
            }
        }
    }
}
