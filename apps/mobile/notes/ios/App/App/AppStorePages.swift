import StoreKit
import UIKit

/// What the AppStore plugin opens over the page: the subscriptions of the Apple Account and a link outside the app.
struct AppStorePages {
    var isOnMac = ProcessInfo.processInfo.isiOSAppOnMac

    /// Shows the sheet of a subscription group, or of all subscriptions without one, until the person closes it.
    var showSubscriptions: @MainActor (UIWindowScene, String?) async throws -> Void = { scene, groupId in
        if let groupId {
            try await AppStore.showManageSubscriptions(in: scene, subscriptionGroupID: groupId)
        } else {
            try await AppStore.showManageSubscriptions(in: scene)
        }
    }

    /// Returns false when nothing opened the link.
    var openLink: @MainActor (URL) async -> Bool = { await UIApplication.shared.open($0) }
}
