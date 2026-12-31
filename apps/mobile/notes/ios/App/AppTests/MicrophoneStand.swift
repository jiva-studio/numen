import AVFoundation
import Capacitor
import XCTest

@testable import App

/// The plugin with the microphone of the app, a hardware input that plays invented sound and a core that keeps what it
/// receives.
final class MicrophoneStand {
    let input = InventedInput()
    let core = RecordingReceiver()
    let plugin: NumenCorePlugin
    private let events = EventLog()

    var errors: [String] { events.list("microphoneError").compactMap { $0["sourceId"] as? String } }
    var levels: [(sourceId: String?, level: Double?)] {
        events.list("microphoneLevel").map { ($0["sourceId"] as? String, $0["level"] as? Double) }
    }

    init() {
        plugin = NumenCorePlugin(microphone: MicrophoneStream(input: input, receiver: core))
        // The bridge does this when it loads a plugin.
        plugin.eventListeners = NSMutableDictionary()
        for name in ["microphoneError", "microphoneLevel"] {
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

    func checkPermissions() async throws -> String? {
        try await send("checkPermissions", [:]) { $0.checkPermissions($1) }["microphone"] as? String
    }

    func openAudio() async throws -> String {
        let answer = try await send("openAudio", [:]) { $0.openAudio($1) }
        return try XCTUnwrap(answer["sourceId"] as? String)
    }

    func closeAudio(_ sourceId: String, shouldDiscard: Bool = false) async throws {
        try await closeAudio(["sourceId": sourceId, "shouldDiscard": shouldDiscard])
    }

    func closeAudio(_ options: [String: Any]) async throws {
        _ = try await send("closeAudio", options) { $0.closeAudio($1) }
        await deliverEvents()
    }

    /// Waits for the events the plugin has already put on the main queue.
    func deliverEvents() async {
        await withCheckedContinuation { done in DispatchQueue.main.async { done.resume() } }
    }

    private func send(
        _ name: String, _ options: [String: Any], to method: (NumenCorePlugin, CAPPluginCall) -> Void
    ) async throws -> [String: Any] {
        try await withCheckedThrowingContinuation { answer in
            let call = CAPPluginCall(
                callbackId: UUID().uuidString,
                methodName: name,
                options: options,
                success: { result, _ in answer.resume(returning: result?.data ?? [:]) },
                error: { answer.resume(throwing: Rejection(code: $0?.code, message: $0?.message)) }
            )!
            method(plugin, call)
        }
    }
}

struct Rejection: Error {
    let code: String?
    let message: String?
}

struct Unavailable: Error {}

/// The hardware input: it asks for the permission and hands sound over off the main thread, as a tap does.
final class InventedInput: MicrophoneInput {
    private let lock = NSLock()
    private let queue = DispatchQueue(label: "invented input")
    private var onBuffer: ((AVAudioPCMBuffer) -> Void)?
    private var starts: [SessionSettings] = []
    private var requests = 0

    var permission = MicrophonePermission.granted
    var isPermitted = true
    var isAvailable = true

    struct SessionSettings {
        let category: AVAudioSession.Category
        let options: AVAudioSession.CategoryOptions
    }

    var isRunning: Bool { lock.withLock { onBuffer != nil } }
    var permissionRequestCount: Int { lock.withLock { requests } }
    /// The audio session at each start of the input.
    var sessionsAtStart: [SessionSettings] { lock.withLock { starts } }

    func getPermission() -> MicrophonePermission { permission }

    func requestPermission(_ onAnswer: @escaping (Bool) -> Void) {
        lock.withLock { requests += 1 }
        let isPermitted = isPermitted
        queue.async { onAnswer(isPermitted) }
    }

    func start(onBuffer: @escaping (AVAudioPCMBuffer) -> Void) throws {
        guard isAvailable else { throw Unavailable() }
        let session = AVAudioSession.sharedInstance()
        lock.withLock {
            XCTAssertNil(self.onBuffer, "the input is started twice without a stop")
            starts.append(SessionSettings(category: session.category, options: session.categoryOptions))
            self.onBuffer = onBuffer
        }
    }

    func stop() {
        lock.withLock { onBuffer = nil }
    }

    /// Plays the sound in the 12 buffers a second the app asks the input for.
    func play(_ sound: Sound) {
        queue.sync {
            for buffer in sound.createBuffers() {
                let onBuffer = lock.withLock { self.onBuffer }
                onBuffer?(buffer)
            }
        }
    }
}

/// The audio sessions of the core.
final class RecordingReceiver: AudioReceiver {
    private let lock = NSLock()
    private var rates: [Int] = []
    private var sound: [String: Data] = [:]
    private var closed: [String] = []
    private var discarded: [String] = []

    var isRunning = true
    /// False once the dictation that reads the sound has ended.
    var isAccepting = true

    var openedRates: [Int] { lock.withLock { rates } }
    var closedSources: [String] { lock.withLock { closed } }
    var discardedSources: [String] { lock.withLock { discarded } }

    func open(sampleRate: Int) throws -> String {
        guard isRunning else { throw Unavailable() }
        return lock.withLock {
            rates.append(sampleRate)
            return "source-\(rates.count)"
        }
    }

    func write(_ sourceId: String, chunk: Data) throws -> Bool {
        guard isRunning else { throw Unavailable() }
        guard isAccepting else { return false }
        lock.withLock {
            XCTAssertFalse(closed.contains(sourceId), "sound is written after its source was closed")
            sound[sourceId, default: Data()].append(chunk)
        }
        return true
    }

    func close(_ sourceId: String) { lock.withLock { closed.append(sourceId) } }

    func discard(_ sourceId: String) { lock.withLock { discarded.append(sourceId) } }

    func getBytes(_ sourceId: String) -> [UInt8] { lock.withLock { [UInt8](sound[sourceId] ?? Data()) } }

    /// The received sound read as 16-bit little-endian samples of one channel.
    func getSamples(_ sourceId: String) -> [Double] {
        let bytes = getBytes(sourceId)
        return stride(from: 0, to: bytes.count - 1, by: 2).map {
            Double(Int16(bitPattern: UInt16(bytes[$0]) | UInt16(bytes[$0 + 1]) << 8)) / 32768
        }
    }
}

private final class EventLog {
    private let lock = NSLock()
    private var events: [(name: String, data: [String: Any])] = []

    func append(_ name: String, _ data: [String: Any]) { lock.withLock { events.append((name, data)) } }

    func list(_ name: String) -> [[String: Any]] {
        lock.withLock { events.filter { $0.name == name }.map(\.data) }
    }
}

/// Sound in the float samples the input of a phone gives, one array for each channel.
struct Sound {
    let rate: Double
    let channels: [[Float]]

    init(rate: Double, channels: [[Float]]) {
        self.rate = rate
        self.channels = channels
    }

    /// A tone of a loudness in decibels, measured as the RMS against the loudest sample.
    init(rate: Double, seconds: Double, decibels: Double = -20, channelCount: Int = 1, frequency: Double = 440) {
        let amplitude = 2.0.squareRoot() * pow(10, decibels / 20)
        let tone = (0..<Int(rate * seconds)).map { Float(amplitude * sin(2 * .pi * frequency * Double($0) / rate)) }
        self.init(rate: rate, channels: Array(repeating: tone, count: channelCount))
    }

    static func createSilence(rate: Double, seconds: Double) -> Sound {
        Sound(rate: rate, channels: [Array(repeating: 0, count: Int(rate * seconds))])
    }

    func createBuffers() -> [AVAudioPCMBuffer] {
        let format = AVAudioFormat(standardFormatWithSampleRate: rate, channels: AVAudioChannelCount(channels.count))!
        let size = Int(rate / 12)
        let count = channels[0].count
        return stride(from: 0, to: count, by: size).map { start in
            let length = min(size, count - start)
            let buffer = AVAudioPCMBuffer(pcmFormat: format, frameCapacity: AVAudioFrameCount(length))!
            buffer.frameLength = AVAudioFrameCount(length)
            for (channel, samples) in channels.enumerated() {
                for frame in 0..<length { buffer.floatChannelData![channel][frame] = samples[start + frame] }
            }
            return buffer
        }
    }
}

func getDecibels(_ samples: some Collection<Double>) -> Double {
    20 * log10((samples.reduce(0) { $0 + $1 * $1 } / Double(samples.count)).squareRoot())
}

func waitUntil(_ what: String, file: StaticString = #filePath, line: UInt = #line, _ isTrue: () -> Bool) async throws {
    let deadline = Date().addingTimeInterval(5)
    while !isTrue() {
        guard Date() < deadline else { return XCTFail("timed out waiting until \(what)", file: file, line: line) }
        try await Task.sleep(nanoseconds: 5_000_000)
    }
}
