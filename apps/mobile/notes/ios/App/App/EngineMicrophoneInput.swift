import AVFoundation

/// The microphone of the phone or of a connected headset.
final class EngineMicrophoneInput: MicrophoneInput {
    private static let buffersPerSecond = 12.0

    private var engine: AVAudioEngine?

    func getPermission() -> MicrophonePermission {
        switch AVAudioApplication.shared.recordPermission {
        case .undetermined: .prompt
        case .granted: .granted
        default: .denied
        }
    }

    func requestPermission(_ onAnswer: @escaping (Bool) -> Void) {
        AVAudioApplication.requestRecordPermission(completionHandler: onAnswer)
    }

    func start(onBuffer: @escaping (AVAudioPCMBuffer) -> Void) throws {
        guard AVAudioSession.sharedInstance().isInputAvailable else { throw MicrophoneError.noInput }
        // An engine keeps the format of the input it was created with.
        let engine = AVAudioEngine()
        let node = engine.inputNode
        let format = node.outputFormat(forBus: 0)
        guard format.sampleRate > 0, format.channelCount > 0 else { throw MicrophoneError.noInput }
        let bufferSize = AVAudioFrameCount(format.sampleRate / Self.buffersPerSecond)
        node.installTap(onBus: 0, bufferSize: bufferSize, format: format) { buffer, _ in onBuffer(buffer) }
        do {
            try engine.start()
        } catch {
            node.removeTap(onBus: 0)
            throw error
        }
        self.engine = engine
    }

    func stop() {
        engine?.inputNode.removeTap(onBus: 0)
        engine?.stop()
        engine = nil
    }
}
