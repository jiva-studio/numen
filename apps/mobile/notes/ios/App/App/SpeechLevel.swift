import Foundation

/// The loudness of 16-bit samples in the range of speech, from 0 for its quietest to 1 for its loudest.
enum SpeechLevel {
    // Decibels below the loudest sample, the same range as on Android.
    private static let quietestSpeech = -52.0
    private static let loudestSpeech = -22.0
    private static let fullScale = 32768.0

    static func measure(_ chunk: Data) -> Double {
        let (sum, count) = chunk.withUnsafeBytes { bytes in
            let samples = bytes.bindMemory(to: Int16.self)
            return (samples.reduce(0.0) { $0 + Double($1) * Double($1) }, samples.count)
        }
        guard sum > 0 else { return 0 }
        let decibels = 20 * log10((sum / Double(count)).squareRoot() / fullScale)
        return min(1, max(0, (decibels - quietestSpeech) / (loudestSpeech - quietestSpeech)))
    }
}
