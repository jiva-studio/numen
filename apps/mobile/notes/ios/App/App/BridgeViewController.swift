import Capacitor

/// Shows the page and gives it the plugins of the app.
final class BridgeViewController: CAPBridgeViewController {
    override func router() -> Router { PageRouter() }

    override func capacitorDidLoad() {
        bridge?.registerPluginInstance(NumenCorePlugin())
        bridge?.registerPluginInstance(AppStorePlugin(transactions: .shared, pages: AppStorePages()))
    }
}
