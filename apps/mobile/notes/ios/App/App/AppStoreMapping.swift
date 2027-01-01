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

    /// Returns the type and the code of the error, with the error under it in brackets, such as "StoreKitError.unknown".
    static func getDetail(_ error: Error) -> String {
        switch error {
        case let failure as AppStoreFailure: return failure.rawValue
        case StoreKitError.systemError(let cause): return "StoreKitError.systemError (\(getDetail(cause)))"
        case StoreKitError.networkError(let cause): return "StoreKitError.networkError (\(getDetail(cause)))"
        case is StoreKitError, is Product.PurchaseError: return "\(type(of: error)).\(error)"
        default:
            let other = error as NSError
            let cause = other.underlyingErrors.first.map { " (\(getDetail($0)))" } ?? ""
            return "\(other.domain) \(other.code)\(cause)"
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

    /// Returns the product the subscription renews as, nil when that is the current one or it does not renew.
    static func getNextProductId(_ renewal: VerificationResult<Product.SubscriptionInfo.RenewalInfo>) -> String? {
        guard case .verified(let info) = renewal, info.willAutoRenew, info.autoRenewPreference != info.currentProductID
        else { return nil }
        return info.autoRenewPreference
    }

    /// Returns a `StorePurchase`.
    static func createPurchase(
        _ transaction: Transaction, token: String, isAcknowledged: Bool, nextProductId: String?
    ) -> [String: Any] {
        var purchase = createReference(transaction, token: token)
        purchase["productId"] = transaction.productID
        purchase["isAcknowledged"] = isAcknowledged
        purchase["purchasedAt"] = Int(transaction.purchaseDate.timeIntervalSince1970 * 1000)
        purchase["nextProductId"] = nextProductId
        return purchase
    }
}
