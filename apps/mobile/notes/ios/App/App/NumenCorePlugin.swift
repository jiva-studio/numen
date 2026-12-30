import Capacitor
import UIKit

/// The native half of the page: `NumenCorePlugin` in ui/src/shared/api/numenCore.ts.
@objc(NumenCorePlugin)
final class NumenCorePlugin: CAPPlugin, CAPBridgedPlugin {
    let identifier = "NumenCorePlugin"
    let jsName = "NumenCore"
    let pluginMethods: [CAPPluginMethod] = [
        CAPPluginMethod(name: "start", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "stop", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "setDarkMode", returnType: CAPPluginReturnPromise),
    ]

    @objc func start(_ call: CAPPluginCall) {
        answer(call) { try await CoreHost.shared.start() }
    }

    @objc func stop(_ call: CAPPluginCall) {
        answer(call) {
            try await CoreHost.shared.stop()
            return [:]
        }
    }

    @objc func setDarkMode(_ call: CAPPluginCall) {
        let style = Self.getInterfaceStyle(call.getString("mode"))
        DispatchQueue.main.async { [weak self] in
            self?.bridge?.viewController?.view.window?.overrideUserInterfaceStyle = style
            call.resolve()
        }
    }

    private func answer(_ call: CAPPluginCall, with operation: @escaping () async throws -> [String: Any]) {
        Task {
            do {
                call.resolve(try await operation())
            } catch {
                call.reject(error.localizedDescription, nil, error)
            }
        }
    }

    private static func getInterfaceStyle(_ mode: String?) -> UIUserInterfaceStyle {
        switch mode {
        case "dark": .dark
        case "light": .light
        default: .unspecified
        }
    }
}
