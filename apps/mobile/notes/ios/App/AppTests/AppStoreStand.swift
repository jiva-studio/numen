import Capacitor
import StoreKit
import StoreKitTest
import XCTest

@testable import App

/// The plugin with the App Store of the simulator, which sells the products of Numen.storekit, and with stand-ins for
/// what it opens over the page.
@MainActor
final class AppStoreStand {
    static let productIds = ["ultra", "max", "plus", "light"].flatMap { ["numen_\($0)_monthly", "numen_\($0)_yearly"] }

    let session: SKTestSession
    let bridge: CAPBridgeProtocol
    let transactions = AppStoreTransactions()
    let pages = PageRecorder()
    let plugin: AppStorePlugin
    private let events = EventRecorder()

    var changeCount: Int { events.list("purchasesChanged").count }
    var intents: [String] { events.list("purchaseIntent").compactMap { $0["productId"] as? String } }

    init(isOnMac: Bool = false) async throws {
        let file = try XCTUnwrap(Bundle(for: AppStoreStand.self).url(forResource: "Numen", withExtension: "storekit"))
        let session = try SKTestSession(contentsOf: file)
        self.session = session
        // Without the session the products would come from Apple. This purchase asks the session alone and fails then.
        try await session.buyProduct(identifier: "numen_light_monthly")
        try await AppStoreStand.reset(session)
        session.disableDialogs = true
        bridge = try await AppStoreStand.findBridge()
        plugin = AppStorePlugin(transactions: transactions, pages: pages.createPages(isOnMac: isOnMac))
        let productIds = AppStoreStand.productIds
        try await waitUntilStore("sells the products of the file") {
            try await Product.products(for: productIds).count == productIds.count
        }
    }

    func close() async throws {
        try await AppStoreStand.reset(session)
    }

    /// The default state ends the billing retry of a subscription with a renewal, so the subscription goes first.
    private static func reset(_ session: SKTestSession) async throws {
        session.clearTransactions()
        // A transaction the App Store loads while the session clears it stays listed until the next clear.
        try await waitUntilStore("has no transactions") {
            for await _ in Transaction.all {
                session.clearTransactions()
                return false
            }
            return true
        }
        session.resetToDefaultState()
    }

    /// Loads the plugin as the bridge does.
    func loadPlugin() {
        plugin.eventListeners = NSMutableDictionary()
        plugin.retainedEventArguments = NSMutableDictionary()
        plugin.bridge = bridge
        plugin.load()
    }

    /// Adds the listeners the page adds.
    func listen() {
        for name in ["purchasesChanged", "purchaseIntent"] {
            let listener = CAPPluginCall(
                callbackId: name,
                methodName: "addListener",
                options: ["eventName": name],
                success: { [events] result, _ in events.append(name, result?.data ?? [:]) },
                error: { _ in }
            )!
            plugin.addListener(listener)
        }
    }

    /// Calls a method of the plugin by the name the page uses.
    func call(
        _ name: String, _ options: [String: Any] = [:], on other: AppStorePlugin? = nil
    ) async throws -> [String: Any] {
        let plugin = other ?? self.plugin
        let method = try XCTUnwrap(plugin.pluginMethods.first { $0.name == name }, "the page cannot call \(name)")
        return try await withCheckedThrowingContinuation { answer in
            let call = CAPPluginCall(
                callbackId: UUID().uuidString,
                methodName: name,
                options: options,
                success: { result, _ in answer.resume(returning: result?.data ?? [:]) },
                error: { answer.resume(throwing: Rejection(code: $0?.code, message: $0?.message)) }
            )!
            _ = plugin.perform(method.selector, with: call)
        }
    }

    func getRejectionCode(_ name: String, _ options: [String: Any] = [:]) async -> String? {
        do {
            _ = try await call(name, options)
            return nil
        } catch {
            return (error as? Rejection)?.code
        }
    }

    func purchase(_ productId: String, for purchaserId: UUID = UUID()) async throws -> Purchase {
        let answer = try await call("purchase", ["productId": productId, "purchaserId": purchaserId.uuidString])
        XCTAssertEqual(answer["result"] as? String, "purchased")
        return try Purchase(answer["purchase"])
    }

    func getPurchases(from plugin: AppStorePlugin? = nil) async throws -> [Purchase] {
        let answer = try await call("getPurchases", on: plugin)
        return try XCTUnwrap(answer["purchases"] as? [[String: Any]]).map(Purchase.init)
    }

    func waitForPurchases(
        _ what: String, from plugin: AppStorePlugin? = nil, _ isExpected: ([Purchase]) -> Bool
    ) async throws -> [Purchase] {
        var purchases: [Purchase] = []
        try await waitUntilStore(what) {
            purchases = try await getPurchases(from: plugin)
            return isExpected(purchases)
        }
        return purchases
    }

    func finish(_ purchase: Purchase) async throws {
        _ = try await call("finishPurchase", ["purchaseId": purchase.id])
    }

    /// Waits for the events the plugin has already sent.
    func deliverEvents() async {
        await withCheckedContinuation { done in DispatchQueue.main.async { done.resume() } }
    }

    private static func findBridge() async throws -> CAPBridgeProtocol {
        var bridge: CAPBridgeProtocol?
        try await waitUntilStore("has a page to sell on") {
            let scene = UIApplication.shared.connectedScenes.first { $0.activationState == .foregroundActive }
            let window = (scene as? UIWindowScene)?.windows.first { $0.rootViewController is BridgeViewController }
            bridge = (window?.rootViewController as? BridgeViewController)?.bridge
            return bridge != nil
        }
        return try XCTUnwrap(bridge)
    }
}

/// A purchase as the page receives it, and the transaction its token signs.
struct Purchase {
    let id: String
    let token: String
    let purchaserId: String
    let isAcknowledged: Bool?
    let purchasedAt: Int?
    let listedProductId: String?
    let nextProductId: String?
    let signed: [String: Any]

    var productId: String? { signed["productId"] as? String }

    init(_ answer: Any?) throws {
        let fields = try XCTUnwrap(answer as? [String: Any])
        id = try XCTUnwrap(fields["purchaseId"] as? String)
        token = try XCTUnwrap(fields["purchaseToken"] as? String)
        purchaserId = try XCTUnwrap(fields["purchaserId"] as? String)
        isAcknowledged = fields["isAcknowledged"] as? Bool
        purchasedAt = fields["purchasedAt"] as? Int
        listedProductId = fields["productId"] as? String
        nextProductId = fields["nextProductId"] as? String
        let parts = token.split(separator: ".")
        XCTAssertEqual(parts.count, 3, "the token is not signed")
        var payload = String(parts[1]).replacingOccurrences(of: "-", with: "+").replacingOccurrences(of: "_", with: "/")
        payload += String(repeating: "=", count: (4 - payload.count % 4) % 4)
        let data = try XCTUnwrap(Data(base64Encoded: payload))
        signed = try XCTUnwrap(try JSONSerialization.jsonObject(with: data) as? [String: Any])
    }
}

/// Stands for the sheet of the App Store and for the apps that open a link.
@MainActor
final class PageRecorder {
    private(set) var groups: [String?] = []
    private(set) var links: [String] = []
    var canShowSubscriptions = true

    func createPages(isOnMac: Bool) -> AppStorePages {
        AppStorePages(
            isOnMac: isOnMac,
            showSubscriptions: { [weak self] _, groupId in
                guard let self, self.canShowSubscriptions else { throw StoreKitError.unknown }
                self.groups.append(groupId)
            },
            openLink: { [weak self] url in
                self?.links.append(url.absoluteString)
                return true
            })
    }
}

private final class EventRecorder {
    private let lock = NSLock()
    private var events: [(name: String, data: [String: Any])] = []

    func append(_ name: String, _ data: [String: Any]) { lock.withLock { events.append((name, data)) } }

    func list(_ name: String) -> [[String: Any]] {
        lock.withLock { events.filter { $0.name == name }.map(\.data) }
    }
}

/// Waits until the App Store of the simulator, a process of its own, has applied a change.
@MainActor
func waitUntilStore(
    _ what: String, file: StaticString = #filePath, line: UInt = #line, _ isTrue: () async throws -> Bool
) async throws {
    let deadline = Date().addingTimeInterval(15)
    while !(try await isTrue()) {
        guard Date() < deadline else {
            XCTFail("timed out waiting until the store \(what)", file: file, line: line)
            throw CancellationError()
        }
        try await Task.sleep(nanoseconds: 50_000_000)
    }
}

func getUnfinished() async -> [Transaction] {
    var unfinished: [Transaction] = []
    for await transaction in Transaction.unfinished { unfinished.append(transaction.unsafePayloadValue) }
    return unfinished
}
