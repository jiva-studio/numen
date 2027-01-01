import Capacitor
import StoreKit
import StoreKitTest
import XCTest

@testable import App

/// What the page buys, lists and opens. The test sessions share one App Store, so these tests run one after another.
@MainActor
final class AppStorePluginTests: XCTestCase {
    private var stand: AppStoreStand!

    override func setUp() async throws {
        stand = try await AppStoreStand()
        stand.loadPlugin()
        stand.listen()
        stand.transactions.start()
    }

    override func tearDown() async throws {
        try await stand?.close()
        stand = nil
    }

    // MARK: Offers

    func testTheOffersHaveThePricesOfTheStore() async throws {
        let answer = try await stand.call("getOffers", ["productIds": AppStoreStand.productIds + ["numen_unknown"]])

        let offers = try XCTUnwrap(answer["offers"] as? [[String: Any]])
        let prices = Dictionary(
            uniqueKeysWithValues: offers.map { ($0["productId"] as? String ?? "", $0["price"] as? String ?? "") })
        XCTAssertEqual(
            prices,
            [
                "numen_light_monthly": "$5.00", "numen_light_yearly": "$48.00",
                "numen_plus_monthly": "$12.00", "numen_plus_yearly": "$119.99",
                "numen_max_monthly": "$25.00", "numen_max_yearly": "$239.99",
                "numen_ultra_monthly": "$50.00", "numen_ultra_yearly": "$479.99",
            ])
        let plusYearly = try XCTUnwrap(offers.first { $0["productId"] as? String == "numen_plus_yearly" })
        XCTAssertEqual(plusYearly["priceMicros"] as? Int, 119_990_000)
        XCTAssertEqual(plusYearly["currency"] as? String, "USD")
        XCTAssertEqual(plusYearly["basePlanId"] as? String, "")
    }

    // MARK: Purchase

    func testAPurchaseKeepsItsPurchaserAndStaysUnfinishedUntilThePageFinishesIt() async throws {
        let purchaserId = UUID()

        let bought = try await stand.purchase("numen_plus_monthly", for: purchaserId)

        XCTAssertEqual(bought.purchaserId, purchaserId.uuidString.lowercased())
        XCTAssertEqual((bought.signed["appAccountToken"] as? String)?.lowercased(), purchaserId.uuidString.lowercased())
        XCTAssertEqual(bought.productId, "numen_plus_monthly")
        let open = try await stand.waitForPurchases("lists the purchase") { $0.count == 1 }
        XCTAssertEqual(open.map(\.id), [bought.id])
        XCTAssertEqual(open.map(\.isAcknowledged), [false])
        let age = Date().timeIntervalSince1970 * 1000 - Double(open.first?.purchasedAt ?? 0)
        XCTAssertLessThan(abs(age), 600_000)

        try await stand.finish(bought)

        let finished = try await stand.getPurchases()
        XCTAssertEqual(finished.map(\.id), [bought.id])
        XCTAssertEqual(finished.map(\.isAcknowledged), [true])
        let unfinished = await getUnfinished()
        XCTAssertEqual(unfinished.count, 0)
    }

    func testFinishingAnotherPurchaseLeavesThisOneOpen() async throws {
        let bought = try await stand.purchase("numen_plus_monthly")

        _ = try await stand.call("finishPurchase", ["purchaseId": bought.id + "0"])

        let unfinished = await getUnfinished()
        XCTAssertEqual(unfinished.map { String($0.originalID) }, [bought.id])
    }

    func testAPurchaseWithoutAnIdOfTheAccountServerIsNotStarted() async throws {
        for purchaserId in ["", "someone"] {
            let code = await stand.getRejectionCode(
                "purchase", ["productId": "numen_plus_monthly", "purchaserId": purchaserId])
            XCTAssertEqual(code, "failed", purchaserId)
        }
        XCTAssertEqual(stand.session.allTransactions().count, 0)
    }

    func testASecondPurchaseIsNotStartedWhileOneRuns() async throws {
        let stand = try XCTUnwrap(stand)
        let options = ["productId": "numen_plus_monthly", "purchaserId": UUID().uuidString]

        async let first = stand.call("purchase", options)["result"] as? String
        async let second = stand.getRejectionCode("purchase", options)
        async let third = stand.getRejectionCode("purchase", options)

        let codes = await [second, third]
        XCTAssertTrue(codes.contains("failed"), "two purchases run at once")
        _ = try? await first
        XCTAssertEqual(stand.session.allTransactions().count, 1)
    }

    func testAProductTheStoreDoesNotSellIsNotOffered() async throws {
        let code = await stand.getRejectionCode(
            "purchase", ["productId": "numen_unknown", "purchaserId": UUID().uuidString])

        XCTAssertEqual(code, "notOffered")
    }

    func testAClosedPurchaseSheetIsCancelled() async throws {
        try await stand.session.setSimulatedError(.generic(.userCancelled), forAPI: .purchase)

        let answer = try await stand.call(
            "purchase", ["productId": "numen_plus_monthly", "purchaserId": UUID().uuidString])

        XCTAssertEqual(answer["result"] as? String, "cancelled")
        let unfinished = await getUnfinished()
        XCTAssertEqual(unfinished.count, 0)
    }

    func testAFailedPurchaseSaysWhy() async throws {
        let failures: [(SKTestFailures.Purchase, String)] = [
            (.generic(.networkError(URLError(.notConnectedToInternet))), "noConnection"),
            (.purchase(.purchaseNotAllowed), "billingUnavailable"),
            (.purchase(.productUnavailable), "notOffered"),
            (.generic(.unknown), "failed"),
        ]
        for (failure, reason) in failures {
            try await stand.session.setSimulatedError(failure, forAPI: .purchase)
            let code = await stand.getRejectionCode(
                "purchase", ["productId": "numen_plus_monthly", "purchaserId": UUID().uuidString])
            XCTAssertEqual(code, reason)
        }
    }

    func testAFailureNamesTheErrorOfStoreKit() async throws {
        try await stand.session.setSimulatedError(.generic(.unknown), forAPI: .purchase)

        do {
            _ = try await stand.call(
                "purchase", ["productId": "numen_plus_monthly", "purchaserId": UUID().uuidString])
            XCTFail("the purchase did not fail")
        } catch let rejection as Rejection {
            XCTAssertEqual(rejection.message, "StoreKitError.unknown")
        }
    }

    func testAnUnverifiedPurchaseIsNeitherReportedNorFinished() async throws {
        try await stand.session.setSimulatedError(.verification(.invalidSignature), forAPI: .verification)

        let code = await stand.getRejectionCode(
            "purchase", ["productId": "numen_plus_monthly", "purchaserId": UUID().uuidString])

        XCTAssertEqual(code, "failed")
        let listed = try await stand.getPurchases()
        XCTAssertEqual(listed.count, 0)
        await stand.deliverEvents()
        XCTAssertEqual(stand.changeCount, 0)
        try await stand.session.setSimulatedError(nil, forAPI: .verification)
        try await waitUntilStore("keeps the purchase unfinished") { await getUnfinished().count == 1 }
    }

    func testAPurchaseThatArrivesDuringItsCallIsNotReported() async throws {
        stand.transactions.beginPurchase()
        let bought = try await stand.session.buyProduct(identifier: "numen_plus_monthly")
        try await waitUntilStore("has the purchase") { await getUnfinished().count == 1 }
        await stand.transactions.handleUnfinished()

        stand.transactions.endPurchase(transactionId: bought.id)
        await stand.transactions.handleUnfinished()

        await stand.deliverEvents()
        XCTAssertEqual(stand.changeCount, 0)
    }

    func testAnotherPurchaseThatArrivesDuringACallIsReportedAfterIt() async throws {
        stand.transactions.beginPurchase()
        _ = try await stand.session.buyProduct(identifier: "numen_plus_monthly")
        try await waitUntilStore("has the purchase") { await getUnfinished().count == 1 }
        await stand.transactions.handleUnfinished()
        await stand.deliverEvents()
        XCTAssertEqual(stand.changeCount, 0)

        stand.transactions.endPurchase(transactionId: nil)

        try await waitUntilStore("tells of the purchase") { stand.changeCount == 1 }
    }

    // MARK: Ask to Buy

    func testAPurchaseThatIsApprovedLaterTellsThePage() async throws {
        stand.session.askToBuyEnabled = true

        let answer = try await stand.call(
            "purchase", ["productId": "numen_light_monthly", "purchaserId": UUID().uuidString])

        XCTAssertEqual(answer["result"] as? String, "pending")
        XCTAssertEqual(stand.changeCount, 0)
        let request = try XCTUnwrap(stand.session.allTransactions().first { $0.pendingAskToBuyConfirmation })
        try stand.session.approveAskToBuyTransaction(identifier: request.identifier)
        try await waitUntilStore("has the approved purchase") { await getUnfinished().count == 1 }
        try await waitUntilStore("tells of the approved purchase") { stand.changeCount > 0 }
        let listed = try await stand.waitForPurchases("lists the approved purchase") { $0.count == 1 }
        XCTAssertEqual(listed.map(\.isAcknowledged), [false])
    }

    func testADeclinedPurchaseIsNotListed() async throws {
        stand.session.askToBuyEnabled = true
        let answer = try await stand.call(
            "purchase", ["productId": "numen_light_monthly", "purchaserId": UUID().uuidString])
        XCTAssertEqual(answer["result"] as? String, "pending")

        let request = try XCTUnwrap(stand.session.allTransactions().first { $0.pendingAskToBuyConfirmation })
        try stand.session.declineAskToBuyTransaction(identifier: request.identifier)

        try await waitUntilStore("has no open request") {
            !stand.session.allTransactions().contains { $0.pendingAskToBuyConfirmation }
        }
        let listed = try await stand.getPurchases()
        XCTAssertEqual(listed.count, 0)
        await stand.deliverEvents()
        XCTAssertEqual(stand.changeCount, 0)
    }

    // MARK: Subscriptions

    func testAnUnfinishedPurchaseIsListedAfterARestart() async throws {
        let bought = try await stand.purchase("numen_plus_monthly")

        let restarted = AppStorePlugin(
            transactions: AppStoreTransactions(), pages: stand.pages.createPages(isOnMac: false))
        let listed = try await stand.waitForPurchases("lists the purchase", from: restarted) { $0.count == 1 }

        XCTAssertEqual(listed.map(\.id), [bought.id])
        XCTAssertEqual(listed.map(\.isAcknowledged), [false])
    }

    func testARenewalIsFinishedWithoutTellingThePage() async throws {
        let bought = try await stand.purchase("numen_plus_monthly")
        try await stand.finish(bought)
        try await waitUntilStore("has finished the purchase") { await getUnfinished().isEmpty }

        try stand.session.forceRenewalOfSubscription(productIdentifier: "numen_plus_monthly")

        try await waitForRenewal(of: "numen_plus_monthly")
        try await waitUntilStore("has finished the renewal") { await getUnfinished().isEmpty }
        await stand.deliverEvents()
        XCTAssertEqual(stand.changeCount, 0)
        let listed = try await stand.getPurchases()
        XCTAssertEqual(listed.map(\.id), [bought.id])
        XCTAssertEqual(listed.map(\.isAcknowledged), [true])
    }

    func testARenewalLeavesAnUnreportedPurchaseOpen() async throws {
        let bought = try await stand.purchase("numen_plus_monthly")

        try stand.session.forceRenewalOfSubscription(productIdentifier: "numen_plus_monthly")

        try await waitForRenewal(of: "numen_plus_monthly")
        let open = try await stand.getPurchases()
        XCTAssertEqual(open.map(\.id), [bought.id])
        XCTAssertEqual(open.map(\.isAcknowledged), [false])

        try await stand.finish(bought)

        let unfinished = await getUnfinished()
        XCTAssertEqual(unfinished.count, 0)
    }

    func testASubscriptionInItsGracePeriodIsListed() async throws {
        try await checkFailedPayment(hasGracePeriod: true, state: .inGracePeriod)
    }

    func testASubscriptionWhosePaymentIsRetriedIsListed() async throws {
        try await checkFailedPayment(hasGracePeriod: false, state: .inBillingRetryPeriod)
    }

    func testARefundedPurchaseIsNotListed() async throws {
        _ = try await stand.purchase("numen_plus_monthly")
        _ = try await stand.waitForPurchases("lists the purchase") { $0.count == 1 }
        let transaction = try XCTUnwrap(stand.session.allTransactions().first)

        try stand.session.refundTransaction(identifier: transaction.identifier)

        _ = try await stand.waitForPurchases("lists no refunded purchase") { $0.isEmpty }
    }

    func testAnEndedSubscriptionIsNotListed() async throws {
        _ = try await stand.purchase("numen_plus_monthly")
        _ = try await stand.waitForPurchases("lists the purchase") { $0.count == 1 }

        try stand.session.expireSubscription(productIdentifier: "numen_plus_monthly")

        _ = try await stand.waitForPurchases("lists no ended subscription") { $0.isEmpty }
    }

    func testAnUpgradeKeepsTheIdOfThePurchase() async throws {
        let bought = try await stand.purchase("numen_plus_monthly")
        try await stand.finish(bought)

        let upgraded = try await stand.purchase("numen_max_monthly")

        XCTAssertEqual(upgraded.id, bought.id)
        let listed = try await stand.waitForPurchases("lists the upgrade") {
            $0.map(\.productId) == ["numen_max_monthly"]
        }
        XCTAssertEqual(listed.map(\.id), [bought.id])
    }

    func testADowngradeKeepsThePlanAndNamesTheNextOne() async throws {
        try await checkLaterChange(from: "numen_max_monthly", to: "numen_light_monthly")
    }

    func testTheOtherPeriodOfAPlanStartsAtTheRenewal() async throws {
        try await checkLaterChange(from: "numen_plus_monthly", to: "numen_plus_yearly")
    }

    // MARK: Outside the app

    func testAPurchaseMadeOutsideTheAppIsReportedWithoutAnId() async throws {
        _ = try await stand.session.buyProduct(identifier: "numen_plus_monthly")

        try await waitUntilStore("has the purchase") { await getUnfinished().count == 1 }
        try await waitUntilStore("tells of the purchase") { stand.changeCount > 0 }
        let listed = try await stand.waitForPurchases("lists the purchase") { $0.count == 1 }
        XCTAssertEqual(listed.map(\.purchaserId), [""])
        XCTAssertNil(listed.first?.signed["appAccountToken"])
        XCTAssertEqual(listed.map(\.isAcknowledged), [false])
    }

    func testAPlanChosenInTheAppStoreIsGivenToThePageAndNotBought() async throws {
        stand.transactions.receiveIntent(productId: "numen_max_yearly")
        await stand.deliverEvents()

        XCTAssertEqual(stand.intents, ["numen_max_yearly"])
        XCTAssertEqual(stand.session.allTransactions().count, 0)
    }

    // MARK: Restore and management

    func testASyncThatFailsSaysWhy() async throws {
        try await stand.session.setSimulatedError(
            .generic(.networkError(URLError(.notConnectedToInternet))), forAPI: .appStoreSync)

        let code = await stand.getRejectionCode("syncPurchases")

        XCTAssertEqual(code, "noConnection")
    }

    func testTheManagementShowsTheGroupOfTheSubscription() async throws {
        _ = try await stand.purchase("numen_plus_monthly")
        _ = try await stand.waitForPurchases("lists the purchase") { $0.count == 1 }

        _ = try await stand.call("openManagement", Self.subscriptionsPage)

        XCTAssertEqual(stand.pages.groups, ["22783034"])
        XCTAssertEqual(stand.pages.links, [])
    }

    func testTheManagementOpensTheLinkWhereTheSheetCannotBeShown() async throws {
        stand.pages.canShowSubscriptions = false
        _ = try await stand.call("openManagement", Self.subscriptionsPage)
        XCTAssertEqual(stand.pages.links, ["https://apps.apple.com/account/subscriptions"])

        stand.pages.canShowSubscriptions = true
        stand.plugin.bridge = nil
        _ = try await stand.call("openManagement", Self.subscriptionsPage)
        XCTAssertEqual(stand.pages.links.count, 2)
        XCTAssertEqual(stand.pages.groups, [])

        let mac = try await AppStoreStand(isOnMac: true)
        mac.loadPlugin()
        _ = try await mac.call("openManagement", Self.subscriptionsPage)
        XCTAssertEqual(mac.pages.links, ["https://apps.apple.com/account/subscriptions"])
        XCTAssertEqual(mac.pages.groups, [])
    }

    func testThePaymentMethodOpensTheBillingPage() async throws {
        _ = try await stand.call("openPaymentMethod")

        XCTAssertEqual(stand.pages.links, ["https://apps.apple.com/account/billing"])
    }

    private static let subscriptionsPage = ["subscriptionsUrl": "https://apps.apple.com/account/subscriptions"]

    private func checkLaterChange(from productId: String, to nextProductId: String) async throws {
        let bought = try await stand.purchase(productId)
        try await stand.finish(bought)

        let changed = try await stand.purchase(nextProductId)

        XCTAssertEqual(changed.id, bought.id)
        try await stand.finish(changed)
        let listed = try await stand.waitForPurchases("lists the next plan") {
            $0.map(\.nextProductId) == [nextProductId]
        }
        XCTAssertEqual(listed.map(\.id), [bought.id])
        XCTAssertEqual(listed.map(\.listedProductId), [productId])
        XCTAssertEqual(listed.map(\.isAcknowledged), [true])
        await stand.deliverEvents()
        XCTAssertEqual(stand.changeCount, 0)
    }

    private func checkFailedPayment(
        hasGracePeriod: Bool, state: Product.SubscriptionInfo.RenewalState
    ) async throws {
        stand.session.shouldEnterBillingRetryOnRenewal = true
        stand.session.billingGracePeriodIsEnabled = hasGracePeriod
        let bought = try await stand.purchase("numen_plus_monthly")

        try stand.session.forceRenewalOfSubscription(productIdentifier: "numen_plus_monthly")

        try await waitForState(state)
        let listed = try await stand.getPurchases()
        XCTAssertEqual(listed.map(\.id), [bought.id])
    }

    private func waitForState(_ state: Product.SubscriptionInfo.RenewalState) async throws {
        try await waitUntilStore("has a subscription in state \(state.rawValue)") {
            for await (_, statuses) in Product.SubscriptionInfo.Status.all {
                if statuses.contains(where: { $0.state == state }) { return true }
            }
            return false
        }
    }
}

/// What works before the page listens, and in the app as it starts.
@MainActor
final class AppStoreLaunchTests: XCTestCase {
    private var stand: AppStoreStand!

    override func setUp() async throws {
        stand = try await AppStoreStand()
    }

    override func tearDown() async throws {
        try await stand?.close()
        stand = nil
    }

    func testAPlanChosenBeforeThePageListensReachesItOnce() async throws {
        stand.transactions.receiveIntent(productId: "numen_light_yearly")
        stand.loadPlugin()
        stand.listen()
        await stand.deliverEvents()

        XCTAssertEqual(stand.intents, ["numen_light_yearly"])
    }

    func testTheAppFinishesARenewalFromItsLaunch() async throws {
        try await buyAndFinish("numen_plus_monthly")

        try stand.session.forceRenewalOfSubscription(productIdentifier: "numen_plus_monthly")

        try await waitForRenewal(of: "numen_plus_monthly")
        try await waitUntilStore("has finished the renewal") { await getUnfinished().isEmpty }
    }

    func testTheAppFinishesARenewalLoadedByAQuery() async throws {
        try await buyAndFinish("numen_plus_monthly")
        try stand.session.forceRenewalOfSubscription(productIdentifier: "numen_plus_monthly")
        try stand.session.forceRenewalOfSubscription(productIdentifier: "numen_plus_monthly")
        let first = try XCTUnwrap(stand.session.allTransactions().map(\.identifier).sorted().dropFirst().first)

        // The App Store forgets its transactions, and the next query loads them again without an update.
        try stand.session.deleteTransaction(identifier: first)

        try await waitForRenewal(of: "numen_plus_monthly")
        try await waitUntilStore("has finished the renewal") { await getUnfinished().isEmpty }
    }

    /// Finishes the purchase again while it is listed: one finished while the App Store loads it stays unfinished.
    private func buyAndFinish(_ productId: String) async throws {
        _ = try await stand.session.buyProduct(identifier: productId)
        try await waitUntilStore("has the purchase") { await getUnfinished().count == 1 }
        try await waitUntilStore("has finished the purchase") {
            let unfinished = await getUnfinished()
            for transaction in unfinished { await transaction.finish() }
            return unfinished.isEmpty
        }
    }

    func testThePageCanCallTheAppStore() {
        XCTAssertTrue(stand.bridge.plugin(withName: "AppStore") is AppStorePlugin)
    }

    func testTheProductsOfTheTestsAreNotInTheApp() {
        XCTAssertEqual(Bundle.main.paths(forResourcesOfType: "storekit", inDirectory: nil), [])
    }
}

@MainActor
private func waitForRenewal(of productId: String) async throws {
    try await waitUntilStore("has renewed \(productId)") {
        guard case .verified(let latest) = await Transaction.latest(for: productId) else { return false }
        return latest.reason == .renewal
    }
}
