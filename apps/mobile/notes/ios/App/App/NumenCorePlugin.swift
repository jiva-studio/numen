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
        CAPPluginMethod(name: "openAudio", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "closeAudio", returnType: CAPPluginReturnPromise),
    ]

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
