import StoreKit
import XCTest

@testable import App

final class AppStoreMappingTests: XCTestCase {
    func testEachErrorOfStoreKitHasTheReasonThePageKnows() {
        let reasons: [(Error, String)] = [
            (StoreKitError.networkError(URLError(.notConnectedToInternet)), "noConnection"),
            (Product.PurchaseError.purchaseNotAllowed, "billingUnavailable"),
            (Product.PurchaseError.productUnavailable, "notOffered"),
            (StoreKitError.notAvailableInStorefront, "notOffered"),
            (StoreKitError.unknown, "failed"),
            (StoreKitError.systemError(URLError(.unknown)), "failed"),
            (Product.PurchaseError.invalidQuantity, "failed"),
            (URLError(.unknown), "failed"),
            (AppStoreFailure.notOffered, "notOffered"),
        ]
        for (error, reason) in reasons {
            XCTAssertEqual(AppStoreMapping.getFailure(error).rawValue, reason, "\(error)")
        }
    }

    func testTheDetailOfAnErrorHasItsTypeAndItsCode() {
        let cause = NSError(domain: "AMSErrorDomain", code: 301)
        let details: [(Error, String)] = [
            (StoreKitError.unknown, "StoreKitError.unknown"),
            (Product.PurchaseError.invalidQuantity, "PurchaseError.invalidQuantity"),
            (
                StoreKitError.systemError(
                    NSError(domain: "ASDErrorDomain", code: 500, userInfo: [NSUnderlyingErrorKey: cause])),
                "StoreKitError.systemError (ASDErrorDomain 500 (AMSErrorDomain 301))"
            ),
            (StoreKitError.networkError(URLError(.timedOut)), "StoreKitError.networkError (NSURLErrorDomain -1001)"),
            (AppStoreFailure.failed, "failed"),
        ]
        for (error, detail) in details {
            XCTAssertEqual(AppStoreMapping.getDetail(error), detail)
        }
    }

    func testAPriceIsGivenInMillionthsOfItsCurrency() throws {
        let micros = [
            "5.00": 5_000_000, "119.99": 119_990_000, "0.29": 290_000, "79900": 79_900_000_000, "1.2345678": 1_234_568,
        ]
        for (price, expected) in micros {
            XCTAssertEqual(AppStoreMapping.getPriceMicros(try XCTUnwrap(Decimal(string: price))), expected, price)
        }
    }

    func testASubscriptionIsPaidUntilItExpiresOrIsRevoked() {
        let states: [(Product.SubscriptionInfo.RenewalState, Bool)] = [
            (.subscribed, true),
            (.inGracePeriod, true),
            (.inBillingRetryPeriod, true),
            (.expired, false),
            (.revoked, false),
        ]
        for (state, isPaid) in states {
            XCTAssertEqual(AppStoreMapping.isPaid(state), isPaid, "state \(state.rawValue)")
        }
    }
}
