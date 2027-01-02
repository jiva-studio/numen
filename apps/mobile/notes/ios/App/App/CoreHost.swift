import Numen
import UIKit

/// The one core of the process. Its calls run one after another, off the main thread.
final class CoreHost {
    static let shared = CoreHost()
    static let dataFolder = URL.applicationSupportDirectory.appending(path: "numen", directoryHint: .isDirectory)

    private let core: CoreCore = CoreNewCore()!
    private let queue = DispatchQueue(label: "md.numen.notes.core", qos: .userInitiated)

    private init() {
        core.setKeyVault(KeychainKeyVault(service: "md.numen.notes", folder: Self.dataFolder))
        core.setBuild(Self.getBuild())
        #if DEBUG
            if let file = ProcessInfo.processInfo.environment["NUMEN_SETTINGS_FILE"] {
                core.setSettingsFile(file)
            }
        #endif
    }

    /// Starts the core and returns what the page needs to call it. A running core keeps its port.
    func start() async throws -> [String: Any] {
        let deviceName = await UIDevice.current.name
        return try await run { [core] in
            let folder = try Self.createDataFolder()
            core.setDeviceName(deviceName)
            var port = 0
            try core.start(folder.path, ret0_: &port)
            return [
                "port": port,
                "token": core.token(),
                "dir": folder.path,
                "syncService": core.getServiceName("sync"),
                "accountService": core.getServiceName("account"),
                "computeService": core.getServiceName("compute"),
                "chatHistoryService": core.getServiceName("chatHistory"),
                "termsUrl": core.getLegalURL("terms"),
                "privacyUrl": core.getLegalURL("privacy"),
                "computePrivacyUrl": core.getLegalURL("computePrivacy"),
                "subscriptionsUrl": core.getSubscriptionsURL(),
                "appVersion": Self.getAppVersion(),
            ]
        }
    }

    /// Stops the core. A core that does not run stays stopped.
    func stop() async throws {
        try await run { [core] in try core.stop() }
    }

    /// Returns the audio sessions of the core, valid across `stop` and `start`.
    func getAudio() -> AudioReceiver {
        CoreAudioReceiver(audio: core.getAudio()!)
    }

    private func run<Value>(_ operation: @escaping () throws -> Value) async throws -> Value {
        try await withCheckedThrowingContinuation { continuation in
            queue.async { continuation.resume(with: Result { try operation() }) }
        }
    }

    private static func createDataFolder() throws -> URL {
        try FileManager.default.createDirectory(at: dataFolder, withIntermediateDirectories: true)
        return dataFolder
    }

    private static func getAppVersion() -> String {
        Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? ""
    }

    // The store requires a new build number for every upload; the time the app was written tells apart the builds that
    // are put on the phone under one number.
    private static func getBuild() -> String {
        let number = Bundle.main.object(forInfoDictionaryKey: "CFBundleVersion") as? String
        let values = try? Bundle.main.executableURL?.resourceValues(forKeys: [.contentModificationDateKey])
        let time = values?.contentModificationDate.map { String(Int($0.timeIntervalSince1970)) }
        return [number, time].compactMap { $0 }.joined(separator: "-")
    }
}
