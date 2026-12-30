import AVFoundation

/// Converts the sound of one input to the 16-bit samples of one channel that speech recognition takes.
final class SpeechConverter {
    static let sampleRate = 16000

    private static let headroom: AVAudioFrameCount = 1024

    private let converter: AVAudioConverter

    var inputFormat: AVAudioFormat { converter.inputFormat }

    init(from inputFormat: AVAudioFormat) throws {
        guard
            let outputFormat = AVAudioFormat(
                commonFormat: .pcmFormatInt16, sampleRate: Double(Self.sampleRate), channels: 1, interleaved: true),
            let converter = AVAudioConverter(from: inputFormat, to: outputFormat)
        else { throw MicrophoneError.unsupportedFormat }
        converter.downmix = true
        self.converter = converter
    }

    /// Returns the samples that are ready. The converter holds the last ones back until the next buffer or `finish`.
    func convert(_ buffer: AVAudioPCMBuffer) throws -> Data {
        var pending: AVAudioPCMBuffer? = buffer
        let frames = Double(buffer.frameLength) * converter.outputFormat.sampleRate / inputFormat.sampleRate
        return try readSamples(capacity: AVAudioFrameCount(frames) + Self.headroom) { status in
            defer { pending = nil }
            status.pointee = pending == nil ? .noDataNow : .haveData
            return pending
        }
    }

    /// Ends the sound and returns the samples the converter still holds.
    func finish() throws -> Data {
        try readSamples(capacity: Self.headroom) { status in
            status.pointee = .endOfStream
            return nil
        }
    }

    private func readSamples(
        capacity: AVAudioFrameCount,
        from source: @escaping (UnsafeMutablePointer<AVAudioConverterInputStatus>) -> AVAudioBuffer?
    ) throws -> Data {
        guard let output = AVAudioPCMBuffer(pcmFormat: converter.outputFormat, frameCapacity: capacity) else {
            throw MicrophoneError.unsupportedFormat
        }
        var error: NSError?
        let status = converter.convert(to: output, error: &error) { _, status in source(status) }
        guard status != .error, let samples = output.int16ChannelData else {
            throw error ?? MicrophoneError.unsupportedFormat
        }
        return Data(bytes: samples[0], count: Int(output.frameLength) * MemoryLayout<Int16>.size)
    }
}
