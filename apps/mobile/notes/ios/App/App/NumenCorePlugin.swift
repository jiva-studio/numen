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
        CAPPluginMethod(name: "checkPermissions", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "openAudio", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "closeAudio", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "checkScreenLock", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "shareText", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "copyText", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "copySensitiveText", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "openFile", returnType: CAPPluginReturnPromise),
    ]

    var screenLock = ScreenLock()
    var clipboard = SensitiveClipboard()
    lazy var getViewController: () -> UIViewController? = { [weak self] in self?.bridge?.viewController }
    var createShareSheet: ([Any]) -> UIActivityViewController = {
        UIActivityViewController(activityItems: $0, applicationActivities: nil)
    }
    var presentOpenInMenu: (UIDocumentInteractionController, CGRect, UIView) -> Bool = {
        $0.presentOpenInMenu(from: $1, in: $2, animated: true)
    }

    // The system does not keep the controller of the menu it shows.
    private var openInMenu: UIDocumentInteractionController?

    private let microphone: MicrophoneStream

    init(microphone: MicrophoneStream) {
        self.microphone = microphone
        super.init()
        microphone.onLevel = { [weak self] sourceId, level in
            self?.sendEvent("microphoneLevel", ["sourceId": sourceId, "level": level])
        }
        microphone.onError = { [weak self] sourceId in
            self?.sendEvent("microphoneError", ["sourceId": sourceId])
        }
    }

    override convenience init() {
        self.init(microphone: MicrophoneStream(input: EngineMicrophoneInput(), receiver: CoreHost.shared.getAudio()))
    }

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

    /// Answers the permission for the microphone and shows no question.
    @objc override func checkPermissions(_ call: CAPPluginCall) {
        call.resolve(["microphone": microphone.getPermission().rawValue])
    }

    /// Requests microphone access and starts a recording into the core.
    @objc func openAudio(_ call: CAPPluginCall) {
        Task {
            guard await microphone.requestPermission() else {
                return call.reject("Microphone access was denied.", "microphone-denied")
            }
            answer(call) { [microphone] in ["sourceId": try await microphone.open()] }
        }
    }

    /// Ends the recording of a source, or discards it when its recognition was cancelled.
    @objc func closeAudio(_ call: CAPPluginCall) {
        guard let sourceId = call.getString("sourceId"), !sourceId.isEmpty else {
            return call.reject("The audio source is missing.")
        }
        let shouldDiscard = call.getBool("shouldDiscard", false)
        answer(call) { [microphone] in
            await microphone.close(sourceId, shouldDiscard: shouldDiscard)
            return [:]
        }
    }

    private func sendEvent(_ name: String, _ data: [String: Any]) {
        DispatchQueue.main.async { [weak self] in self?.notifyListeners(name, data: data) }
    }

    /// Resolves once the screen lock passed, at once on a phone with none. The system shows the description.
    @objc func checkScreenLock(_ call: CAPPluginCall) {
        guard let reason = call.getString("description"), !reason.isEmpty else {
            return call.reject("The reason to ask for the screen lock is missing.")
        }
        Task { [screenLock] in
            do {
                switch try await screenLock.check(reason) {
                case .passed: call.resolve()
                case .canceled: call.reject("The screen lock was canceled.", "screen-lock-canceled")
                }
            } catch {
                call.reject(error.localizedDescription, nil, error)
            }
        }
    }

    /// Opens the share sheet with the text.
    @objc func shareText(_ call: CAPPluginCall) {
        let text = call.getString("text", "")
        DispatchQueue.main.async { [self] in
            guard let controller = getViewController(), let view = controller.view else {
                return call.reject("The app is not on screen.")
            }
            let sheet = createShareSheet([text])
            sheet.popoverPresentationController?.sourceView = view
            sheet.popoverPresentationController?.sourceRect = Self.getMenuAnchor(in: view)
            controller.present(sheet, animated: true)
            call.resolve()
        }
    }

    /// Copies the text to the clipboard.
    @objc func copyText(_ call: CAPPluginCall) {
        let text = call.getString("text", "")
        DispatchQueue.main.async {
            UIPasteboard.general.string = text
            call.resolve()
        }
    }

    /// Copies the text to the clipboard of this device for a minute.
    @objc func copySensitiveText(_ call: CAPPluginCall) {
        let text = call.getString("text", "")
        DispatchQueue.main.async { [clipboard] in
            clipboard.copy(text)
            call.resolve()
        }
    }

    /// Offers the apps that take the file at the absolute path. Rejects with "no-app" when none does, and with no code
    /// when the file is outside the vaults.
    @objc func openFile(_ call: CAPPluginCall) {
        let path = call.getString("path", "")
        guard VaultFile.isInVault(path) else {
            return call.reject("The file is not in a vault.")
        }
        DispatchQueue.main.async { [self] in
            guard let view = getViewController()?.view else {
                return call.reject("The app is not on screen.")
            }
            let menu = UIDocumentInteractionController(url: URL(fileURLWithPath: path))
            guard presentOpenInMenu(menu, Self.getMenuAnchor(in: view), view) else {
                return call.reject("No app opens the file.", "no-app")
            }
            openInMenu = menu
            call.resolve()
        }
    }

    private static func getMenuAnchor(in view: UIView) -> CGRect {
        CGRect(x: view.bounds.midX, y: view.bounds.midY, width: 1, height: 1)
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
