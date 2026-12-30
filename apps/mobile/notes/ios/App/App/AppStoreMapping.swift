import Foundation
import StoreKit

/// Why a call of the App Store failed. The raw value is the code the page receives, `StoreFailure` in
/// ui/src/features/store-purchase/api/store.ts.
enum AppStoreFailure: String, Error {
    case noConnection
    case billingUnavailable
    case notOffered
    case failed
}

/// Turns what StoreKit returns into the answers of the AppStore plugin.
enum AppStoreMapping {
    static func getFailure(_ error: Error) -> AppStoreFailure {
        switch error {
        case let failure as AppStoreFailure: failure
        case StoreKitError.networkError: .noConnection
        case Product.PurchaseError.purchaseNotAllowed: .billingUnavailable
        case Product.PurchaseError.productUnavailable, StoreKitError.notAvailableInStorefront: .notOffered
        default: .failed
        }
    }

    /// Returns the price in millionths of its currency.
    static func getPriceMicros(_ price: Decimal) -> Int {
        var exact = price * 1_000_000
        var rounded = Decimal()
        NSDecimalRound(&rounded, &exact, 0, .plain)
        return NSDecimalNumber(decimal: rounded).intValue
    }

    /// Whether the Apple Account still pays for a subscription in this state, or is still asked to.
    static func isPaid(_ state: Product.SubscriptionInfo.RenewalState) -> Bool {
        [.subscribed, .inGracePeriod, .inBillingRetryPeriod].contains(state)
    }

    /// Returns a `PlanOffer`. The App Store has no base plans.
    static func createOffer(_ product: Product) -> [String: Any] {
        [
            "productId": product.id,
            "basePlanId": "",
            "price": product.displayPrice,
            "priceMicros": getPriceMicros(product.price),
            "currency": product.priceFormatStyle.currencyCode,
        ]
    }

    /// Returns a `PurchaseReference` with the id the purchase was made for, which is empty when it was made outside the
    /// app.
    static func createReference(_ transaction: Transaction, token: String) -> [String: Any] {
        [
            "purchaseId": String(transaction.originalID),
            "purchaseToken": token,
            "purchaserId": transaction.appAccountToken?.uuidString.lowercased() ?? "",
        ]
    }

    /// Returns a `StorePurchase`.
    static func createPurchase(_ transaction: Transaction, token: String, isAcknowledged: Bool) -> [String: Any] {
        createReference(transaction, token: token).merging([
            "isAcknowledged": isAcknowledged,
            "purchasedAt": Int(transaction.purchaseDate.timeIntervalSince1970 * 1000),
        ]) { $1 }
    }
}
