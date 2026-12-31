import AVFoundation

/// Records the microphone into an audio session of the core, one recording at a time.
/// Its state is used on `queue` alone.
final class MicrophoneStream: @unchecked Sendable {
    var onLevel: ((_ sourceId: String, _ level: Double) -> Void)?
    /// Called once when a recording ends by itself with an error. Its source is discarded by then.
    var onError: ((_ sourceId: String) -> Void)?

    private let input: MicrophoneInput
    private let receiver: AudioReceiver
    private let queue = DispatchQueue(label: "md.numen.notes.microphone", qos: .userInitiated)
    private var sourceId: String?
    private var converter: SpeechConverter?
    private var observers: [NSObjectProtocol] = []

    init(input: MicrophoneInput, receiver: AudioReceiver) {
        self.input = input
        self.receiver = receiver
    }

    func getPermission() -> MicrophonePermission { input.getPermission() }

    func requestPermission() async -> Bool {
        await withCheckedContinuation { continuation in
            input.requestPermission { continuation.resume(returning: $0) }
        }
    }

    /// Starts a recording and returns the id of its source.
    func open() async throws -> String {
        try await withCheckedThrowingContinuation { continuation in
            queue.async { continuation.resume(with: Result { try self.startRecording() }) }
        }
    }

    /// Ends the recording of the source. A source that is no longer recorded can still be discarded.
    func close(_ sourceId: String, shouldDiscard: Bool) async {
        await withCheckedContinuation { continuation in
            queue.async {
                if sourceId == self.sourceId {
                    self.stopRecording(shouldDiscard: shouldDiscard)
                } else if shouldDiscard {
                    self.receiver.discard(sourceId)
                }
                continuation.resume()
            }
        }
    }

    private func startRecording() throws -> String {
        guard sourceId == nil else { throw MicrophoneError.alreadyRecording }
        do {
            try activateSession()
            let sourceId = try receiver.open(sampleRate: SpeechConverter.sampleRate)
            self.sourceId = sourceId
            observeSystem(sourceId)
            try startInput(sourceId)
            return sourceId
        } catch {
            stopRecording(shouldDiscard: true)
            throw error
        }
    }

    private func stopRecording(shouldDiscard: Bool) {
        observers.forEach(NotificationCenter.default.removeObserver)
        observers = []
        input.stop()
        if let sourceId {
            if shouldDiscard {
                receiver.discard(sourceId)
            } else {
                try? writeRest(sourceId)
                receiver.close(sourceId)
            }
        }
        converter = nil
        sourceId = nil
        releaseSession()
    }

    private func failRecording(_ sourceId: String) {
        guard sourceId == self.sourceId else { return }
        stopRecording(shouldDiscard: true)
        onError?(sourceId)
    }

    /// Continues the recording with the input the phone uses now, such as a headset that was just connected.
    private func restartInput(_ sourceId: String) {
        guard sourceId == self.sourceId else { return }
        input.stop()
        do {
            try writeRest(sourceId)
            try startInput(sourceId)
        } catch {
            failRecording(sourceId)
        }
    }

    private func startInput(_ sourceId: String) throws {
        try input.start { [weak self] buffer in
            self?.queue.async { self?.receive(buffer, for: sourceId) }
        }
    }

    private func receive(_ buffer: AVAudioPCMBuffer, for sourceId: String) {
        guard sourceId == self.sourceId else { return }
        do {
            let chunk = try getConverter(for: buffer.format).convert(buffer)
            guard !chunk.isEmpty else { return }
            guard try receiver.write(sourceId, chunk: chunk) else { return stopRecording(shouldDiscard: false) }
            onLevel?(sourceId, SpeechLevel.measure(chunk))
        } catch {
            failRecording(sourceId)
        }
    }

    private func getConverter(for format: AVAudioFormat) throws -> SpeechConverter {
        if let converter, converter.inputFormat == format { return converter }
        let converter = try SpeechConverter(from: format)
        self.converter = converter
        return converter
    }

    /// Writes the samples the converter still holds and drops the converter, which takes no sound after its end.
    private func writeRest(_ sourceId: String) throws {
        guard let chunk = try converter?.finish() else { return }
        converter = nil
        if !chunk.isEmpty { _ = try receiver.write(sourceId, chunk: chunk) }
    }

    private func observeSystem(_ sourceId: String) {
        observers = [
            observe(AVAudioSession.interruptionNotification) { stream, notification in
                let type = notification.userInfo?[AVAudioSessionInterruptionTypeKey] as? UInt
                if type == AVAudioSession.InterruptionType.began.rawValue { stream.failRecording(sourceId) }
            },
            observe(AVAudioSession.mediaServicesWereResetNotification) { stream, _ in stream.failRecording(sourceId) },
            observe(.AVAudioEngineConfigurationChange) { stream, _ in stream.restartInput(sourceId) },
        ]
    }

    private func observe(
        _ name: Notification.Name, _ handle: @escaping (MicrophoneStream, Notification) -> Void
    ) -> NSObjectProtocol {
        NotificationCenter.default.addObserver(forName: name, object: nil, queue: nil) { [weak self] notification in
            self?.queue.async {
                if let self { handle(self, notification) }
            }
        }
    }

    private func activateSession() throws {
        let session = AVAudioSession.sharedInstance()
        try session.setCategory(.record, mode: .default, options: [.allowBluetoothHFP])
        try session.setActive(true)
    }

    /// Lets the sound of other apps come back.
    private func releaseSession() {
        try? AVAudioSession.sharedInstance().setActive(false, options: .notifyOthersOnDeactivation)
    }
}
