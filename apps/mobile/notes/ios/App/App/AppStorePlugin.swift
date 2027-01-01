import Capacitor
import StoreKit
import UIKit
import os

/// Sells the subscriptions through the App Store. A purchase stays unfinished until the page calls `finishPurchase`,
/// which it does after the account server answered. Sends `purchasesChanged` for a purchase no running call waits for,
/// and `purchaseIntent` with the product of a plan chosen in the App Store.
@objc(AppStorePlugin)
final class AppStorePlugin: CAPPlugin, CAPBridgedPlugin {
    let identifier = "AppStorePlugin"
    let jsName = "AppStore"
    let pluginMethods: [CAPPluginMethod] = [
        CAPPluginMethod(name: "getOffers", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "purchase", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "getPurchases", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "syncPurchases", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "finishPurchase", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "openManagement", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "openPaymentMethod", returnType: CAPPluginReturnPromise),
    ]

    private static let log = Logger(subsystem: "md.numen.notes", category: "AppStore")
    private static let paymentMethodUrl = "https://apps.apple.com/account/billing"

    private let transactions: AppStoreTransactions
    private let pages: AppStorePages

    init(transactions: AppStoreTransactions, pages: AppStorePages) {
        self.transactions = transactions
        self.pages = pages
        super.init()
    }

    override func load() {
        MainActor.assumeIsolated {
            transactions.onChange = { [weak self] in self?.notifyListeners("purchasesChanged", data: [:]) }
            transactions.onIntent = { [weak self] productId in
                // An intent can start the app, before the page listens.
                self?.notifyListeners("purchaseIntent", data: ["productId": productId], retainUntilConsumed: true)
            }
        }
    }

    /// Returns the price of each product; a product the App Store does not return is left out.
    @objc func getOffers(_ call: CAPPluginCall) {
        let productIds = call.getArray("productIds", String.self) ?? []
        answer(call) {
            ["offers": try await Product.products(for: productIds).map(AppStoreMapping.createOffer)]
        }
    }

    /// Opens the purchase sheet and answers when the person has paid or closed it, or has to wait for an approval. For a
    /// plan that starts at the next renewal the purchase it answers with is the one that runs until then.
    @objc func purchase(_ call: CAPPluginCall) {
        let productId = call.getString("productId", "")
        let purchaserId = UUID(uuidString: call.getString("purchaserId", ""))
        answer(call) { [self] in
            guard let purchaserId, !transactions.isPurchasing else { throw AppStoreFailure.failed }
            var transactionId: UInt64?
            transactions.beginPurchase()
            defer { transactions.endPurchase(transactionId: transactionId) }
            return try await buyProduct(productId, purchaserId: purchaserId) { transactionId = $0 }
        }
    }

    /// Returns the subscriptions the Apple Account pays for, one with a failed payment too.
    @objc func getPurchases(_ call: CAPPluginCall) {
        answer(call) { ["purchases": await Self.listPurchases()] }
    }

    /// Asks the App Store for the purchases of the Apple Account, which may ask the person for the password.
    @objc func syncPurchases(_ call: CAPPluginCall) {
        answer(call) {
            try await AppStore.sync()
            return [:]
        }
    }

    /// Finishes the transactions of a purchase the account server has answered.
    @objc func finishPurchase(_ call: CAPPluginCall) {
        let purchaseId = call.getString("purchaseId", "")
        answer(call) {
            for await case .verified(let transaction) in Transaction.unfinished
            where String(transaction.originalID) == purchaseId {
                await transaction.finish()
            }
            return [:]
        }
    }

    /// Shows the subscriptions of the Apple Account, or opens `subscriptionsUrl` where the sheet cannot be shown.
    @objc func openManagement(_ call: CAPPluginCall) {
        let subscriptionsUrl = call.getString("subscriptionsUrl", "")
        answer(call) { [self] in
            if !(await showSubscriptions()) { try await openLink(subscriptionsUrl) }
            return [:]
        }
    }

    @objc func openPaymentMethod(_ call: CAPPluginCall) {
        answer(call) { [self] in
            try await openLink(Self.paymentMethodUrl)
            return [:]
        }
    }

    @MainActor
    private func buyProduct(
        _ productId: String, purchaserId: UUID, onTransaction: (UInt64) -> Void
    ) async throws -> [String: Any] {
        guard AppStore.canMakePayments else { throw AppStoreFailure.billingUnavailable }
        guard let product = try await Product.products(for: [productId]).first else { throw AppStoreFailure.notOffered }
        guard let scene = getScene() else { throw AppStoreFailure.failed }
        switch try await product.purchase(confirmIn: scene, options: [.appAccountToken(purchaserId)]) {
        case .success(let result):
            guard case .verified(let transaction) = result else { throw AppStoreFailure.failed }
            onTransaction(transaction.id)
            let purchase = AppStoreMapping.createReference(transaction, token: result.jwsRepresentation)
            return ["result": "purchased", "purchase": purchase]
        case .pending: return ["result": "pending"]
        case .userCancelled: return ["result": "cancelled"]
        @unknown default: throw AppStoreFailure.failed
        }
    }

    private static func listPurchases() async -> [[String: Any]] {
        var paid: [Product.SubscriptionInfo.Status] = []
        for await (_, statuses) in Product.SubscriptionInfo.Status.all {
            paid += statuses.filter { AppStoreMapping.isPaid($0.state) }
        }
        // Read after the statuses: the App Store can load a purchase between the two.
        var unreported: Set<UInt64> = []
        for await case .verified(let transaction) in Transaction.unfinished where transaction.reason == .purchase {
            unreported.insert(transaction.originalID)
        }
        return paid.compactMap { status in
            guard case .verified(let transaction) = status.transaction, transaction.ownershipType == .purchased
            else { return nil }
            return AppStoreMapping.createPurchase(
                transaction,
                token: status.transaction.jwsRepresentation,
                isAcknowledged: !unreported.contains(transaction.originalID),
                nextProductId: AppStoreMapping.getNextProductId(status.renewalInfo))
        }
    }

    /// Returns false when the sheet cannot be shown here.
    @MainActor
    private func showSubscriptions() async -> Bool {
        guard !pages.isOnMac, let scene = getScene() else { return false }
        let groupId = await Product.SubscriptionInfo.Status.all.first { _ in true }?.groupID
        return (try? await pages.showSubscriptions(scene, groupId)) != nil
    }

    @MainActor
    private func openLink(_ address: String) async throws {
        guard let url = URL(string: address), await pages.openLink(url) else { throw AppStoreFailure.failed }
    }

    @MainActor
    private func getScene() -> UIWindowScene? {
        bridge?.viewController?.view.window?.windowScene
    }

    private func answer(
        _ call: CAPPluginCall, with operation: @escaping @MainActor () async throws -> [String: Any]
    ) {
        Task { @MainActor in
            do {
                call.resolve(try await operation())
            } catch {
                let method = (call.methodName as String?) ?? ""
                let detail = AppStoreMapping.getDetail(error)
                Self.log.error("\(method, privacy: .public) failed: \(detail, privacy: .public)")
                call.reject(detail, AppStoreMapping.getFailure(error).rawValue)
            }
        }
    }
}
