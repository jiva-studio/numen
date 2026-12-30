import Foundation
import Numen

/// The one core of the process. Its calls run one after another, off the main thread.
final class CoreHost {
    static let shared = CoreHost()

    private let core: CoreCore = CoreNewCore()!
    private let queue = DispatchQueue(label: "md.numen.notes.core", qos: .userInitiated)

    private init() {
        #if DEBUG
            if let file = ProcessInfo.processInfo.environment["NUMEN_SETTINGS_FILE"] {
                core.setSettingsFile(file)
            }
        #endif
    }

    /// Starts the core and returns what the page needs to call it. A running core keeps its port.
    func start() async throws -> [String: Any] {
        try await run { [core] in
            let folder = try Self.createDataFolder()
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
                "subscriptionsUrl": "",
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
        let folder = URL.applicationSupportDirectory.appending(path: "numen", directoryHint: .isDirectory)
        try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        return folder
    }
}
