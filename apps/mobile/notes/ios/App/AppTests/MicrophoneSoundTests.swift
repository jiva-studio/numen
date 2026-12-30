import XCTest

@testable import App

/// The sound the core receives and the loudness the page receives, for the formats the inputs of a phone give.
final class MicrophoneSoundTests: XCTestCase {
    private let stand = MicrophoneStand()

    func testTheCoreReceivesSamplesInLittleEndian() async throws {
        let sourceId = try await stand.openAudio()
        stand.input.play(Sound(rate: 16000, channels: [[-1, 0x1234 / 32768, -1 / 32768, 0]]))
        try await stand.closeAudio(sourceId)

        XCTAssertEqual(stand.core.openedRates, [16000])
        XCTAssertEqual(stand.core.getBytes(sourceId), [0x00, 0x80, 0x34, 0x12, 0xFF, 0xFF, 0x00, 0x00])
    }

    func testEveryFormatBecomesTheSameToneOfOneChannel() async throws {
        for rate in [48000.0, 16000.0] {
            for channelCount in [1, 2] {
                let format = "\(rate) Hz, \(channelCount) channels"
                let sourceId = try await stand.openAudio()
                stand.input.play(Sound(rate: rate, seconds: 1, decibels: -20, channelCount: channelCount))
                try await stand.closeAudio(sourceId)

                let samples = stand.core.getSamples(sourceId)
                XCTAssertEqual(Double(samples.count), 16000, accuracy: 16, format)
                XCTAssertEqual(getDecibels(samples), -20, accuracy: 0.5, format)
                XCTAssertEqual(Double(countRises(samples)), 440, accuracy: 2, format)
            }
        }
    }

    func testSoundInEitherChannelIsHeard() async throws {
        let tone = Sound(rate: 48000, seconds: 0.5).channels[0]
        let silence = [Float](repeating: 0, count: tone.count)
        for channels in [[tone, silence], [silence, tone]] {
            let sourceId = try await stand.openAudio()
            stand.input.play(Sound(rate: 48000, channels: channels))
            try await stand.closeAudio(sourceId)

            XCTAssertGreaterThan(getDecibels(stand.core.getSamples(sourceId)), -30)
        }
    }

    func testTheEndOfTheSoundIsNotLost() async throws {
        for rate in [48000.0, 16000.0] {
            let sourceId = try await stand.openAudio()
            stand.input.play(.createSilence(rate: rate, seconds: 0.51))
            // Shorter than what a converter from 48 kHz holds back until it is told that the sound has ended.
            stand.input.play(Sound(rate: rate, channels: [[Float](repeating: 0.5, count: Int(rate / 2000))]))
            try await stand.closeAudio(sourceId)

            let samples = stand.core.getSamples(sourceId)
            XCTAssertEqual(Double(samples.count), 0.5105 * 16000, accuracy: 4, "\(rate) Hz")
            XCTAssertGreaterThan(samples.suffix(16).max() ?? 0, 0.3, "\(rate) Hz")
        }
    }

    func testTheLevelIsZeroInSilenceAndInAQuietRoom() async throws {
        let silence = try await getLevel(of: .createSilence(rate: 16000, seconds: 0.25))
        XCTAssertEqual(silence, 0)
        for decibels in [-60.0, -55.0] {
            let level = try await getLevel(of: Sound(rate: 16000, seconds: 0.25, decibels: decibels))
            XCTAssertEqual(level, 0, "\(decibels) dB")
        }
    }

    func testTheLevelCoversTheRangeOfSpeechForEveryRate() async throws {
        for rate in [48000.0, 16000.0] {
            for (decibels, expected) in [(-44.0, 0.267), (-37.0, 0.5), (-26.0, 0.867), (-22.0, 1.0), (-6.0, 1.0)] {
                let level = try await getLevel(of: Sound(rate: rate, seconds: 0.25, decibels: decibels))
                XCTAssertEqual(level, expected, accuracy: 0.02, "\(decibels) dB at \(rate) Hz")
            }
        }
    }

    /// The level the page has once the sound has been played.
    private func getLevel(of sound: Sound) async throws -> Double {
        let sourceId = try await stand.openAudio()
        stand.input.play(sound)
        try await waitUntil("the page has a level") { stand.levels.contains { $0.sourceId == sourceId } }
        try await stand.closeAudio(sourceId)
        let levels = stand.levels.filter { $0.sourceId == sourceId }.compactMap(\.level)
        return try XCTUnwrap(levels.max())
    }

    private func countRises(_ samples: [Double]) -> Int {
        zip(samples, samples.dropFirst()).filter { $0 < 0 && $1 >= 0 }.count
    }
}
