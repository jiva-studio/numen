import AVFoundation
import XCTest

@testable import App

/// How a recording starts, goes on and ends.
final class MicrophoneRecordingTests: XCTestCase {
    private let stand = MicrophoneStand()

    func testReadingThePermissionAsksNothing() async throws {
        for permission in [MicrophonePermission.prompt, .granted, .denied] {
            stand.input.permission = permission

            let answer = try await stand.checkPermissions()

            XCTAssertEqual(answer, permission.rawValue)
        }
        XCTAssertEqual(stand.input.permissionRequestCount, 0)
    }

    func testARefusedPermissionIsReportedAsDenied() async throws {
        stand.input.isPermitted = false

        let rejection = await getRejection { _ = try await self.stand.openAudio() }

        XCTAssertEqual(rejection?.code, "microphone-denied")
        XCTAssertFalse(stand.input.isRunning)
        XCTAssertEqual(stand.core.openedRates, [])
    }

    func testTheInputStartsInARecordingSessionThatAllowsAHeadset() async throws {
        try AVAudioSession.sharedInstance().setCategory(.ambient)

        _ = try await stand.openAudio()

        let session = try XCTUnwrap(stand.input.sessionsAtStart.first)
        XCTAssertEqual(session.category, .record)
        XCTAssertTrue(session.options.contains(.allowBluetoothHFP))
    }

    func testAnInputThatDoesNotStartLeavesNothingOpen() async throws {
        stand.input.isAvailable = false

        let rejection = await getRejection { _ = try await self.stand.openAudio() }

        XCTAssertNotNil(rejection)
        XCTAssertNil(rejection?.code)
        XCTAssertEqual(stand.core.discardedSources.count, stand.core.openedRates.count)
        stand.input.isAvailable = true
        _ = try await stand.openAudio()
        XCTAssertTrue(stand.input.isRunning)
    }

    func testACoreThatIsNotRunningOpensNoMicrophone() async throws {
        stand.core.isRunning = false

        let rejection = await getRejection { _ = try await self.stand.openAudio() }

        XCTAssertNotNil(rejection)
        XCTAssertNil(rejection?.code)
        XCTAssertFalse(stand.input.isRunning)
    }

    func testASecondRecordingIsRefusedAndTheFirstGoesOn() async throws {
        let sourceId = try await stand.openAudio()

        let rejection = await getRejection { _ = try await self.stand.openAudio() }

        XCTAssertNotNil(rejection)
        try await expectRecording(sourceId)
    }

    func testAnotherInputContinuesTheSameRecordingInItsOwnFormat() async throws {
        let sourceId = try await stand.openAudio()
        stand.input.play(Sound(rate: 48000, seconds: 0.5, channelCount: 2))

        postInputChange()
        try await waitUntil("the input runs again") { stand.input.sessionsAtStart.count == 2 && stand.input.isRunning }
        stand.input.play(Sound(rate: 16000, seconds: 0.5))
        try await stand.closeAudio(sourceId)

        let samples = stand.core.getSamples(sourceId)
        XCTAssertEqual(Double(samples.count), 16000, accuracy: 4)
        XCTAssertEqual(getDecibels(samples.prefix(8000)), -20, accuracy: 0.5)
        XCTAssertEqual(getDecibels(samples.suffix(8000)), -20, accuracy: 0.5)
        XCTAssertEqual(stand.core.openedRates, [16000])
        XCTAssertEqual(stand.core.closedSources, [sourceId])
        XCTAssertEqual(stand.errors, [])
    }

    func testAnotherInputThatDoesNotStartEndsTheRecordingWithAnError() async throws {
        let sourceId = try await stand.openAudio()
        stand.input.isAvailable = false

        postInputChange()

        try await expectFailure(sourceId)
    }

    func testABegunInterruptionEndsTheRecordingWithAnError() async throws {
        let sourceId = try await stand.openAudio()

        postInterruption(.began)

        try await expectFailure(sourceId)
    }

    func testAnEndedInterruptionLeavesTheRecordingAsItIs() async throws {
        let sourceId = try await stand.openAudio()

        postInterruption(.ended)

        try await expectRecording(sourceId)
    }

    func testAResetOfTheMediaServicesEndsTheRecordingWithAnError() async throws {
        let sourceId = try await stand.openAudio()

        postMediaServicesReset()

        try await expectFailure(sourceId)
    }

    func testARecordingFailsOnlyOnce() async throws {
        let sourceId = try await stand.openAudio()

        postInterruption(.began)
        postMediaServicesReset()

        try await expectFailure(sourceId)
    }

    func testARecordingCanStartAfterAFailedOne() async throws {
        let failed = try await stand.openAudio()
        postInterruption(.began)
        try await expectFailure(failed)

        let sourceId = try await stand.openAudio()

        XCTAssertNotEqual(sourceId, failed)
        stand.input.play(Sound(rate: 16000, seconds: 0.25))
        try await stand.closeAudio(sourceId)
        XCTAssertEqual(stand.core.getSamples(sourceId).count, 4000)
        XCTAssertEqual(stand.errors, [failed])
    }

    func testAClosedRecordingIgnoresTheSystem() async throws {
        let sourceId = try await stand.openAudio()
        try await stand.closeAudio(sourceId)

        postInputChange()
        postInterruption(.began)
        postMediaServicesReset()
        try await stand.closeAudio(sourceId)

        XCTAssertEqual(stand.errors, [])
        XCTAssertFalse(stand.input.isRunning)
        XCTAssertEqual(stand.input.sessionsAtStart.count, 1)
    }

    func testClosingHandsTheSoundToTheCore() async throws {
        let sourceId = try await stand.openAudio()
        stand.input.play(Sound(rate: 16000, seconds: 0.25))

        try await stand.closeAudio(["sourceId": sourceId])

        XCTAssertFalse(stand.input.isRunning)
        XCTAssertEqual(stand.core.getSamples(sourceId).count, 4000)
        XCTAssertEqual(stand.core.closedSources, [sourceId])
        XCTAssertEqual(stand.core.discardedSources, [])
        XCTAssertEqual(stand.errors, [])
    }

    func testDiscardingDropsTheSource() async throws {
        let sourceId = try await stand.openAudio()
        stand.input.play(Sound(rate: 16000, seconds: 0.25))

        try await stand.closeAudio(sourceId, shouldDiscard: true)

        XCTAssertFalse(stand.input.isRunning)
        XCTAssertEqual(Set(stand.core.discardedSources), [sourceId])
        XCTAssertEqual(stand.core.closedSources, [])
        XCTAssertEqual(stand.errors, [])
    }

    func testAClosedSourceCanStillBeDiscarded() async throws {
        let sourceId = try await stand.openAudio()
        try await stand.closeAudio(sourceId)

        try await stand.closeAudio(sourceId, shouldDiscard: true)

        XCTAssertEqual(stand.core.discardedSources, [sourceId])
    }

    func testClosingAnotherSourceLeavesTheRecordingAsItIs() async throws {
        let sourceId = try await stand.openAudio()

        try await stand.closeAudio("another")

        try await expectRecording(sourceId)
    }

    func testClosingWithoutASourceIsRefused() async throws {
        let sourceId = try await stand.openAudio()

        for options in [[:], ["sourceId": ""]] {
            let rejection = await getRejection { try await self.stand.closeAudio(options) }
            XCTAssertNotNil(rejection)
        }

        try await expectRecording(sourceId)
    }

    func testTheRecordingStopsWithoutAnErrorWhenItsDictationHasEnded() async throws {
        let sourceId = try await stand.openAudio()
        stand.core.isAccepting = false

        stand.input.play(Sound(rate: 16000, seconds: 0.25))

        try await waitUntil("the input stops") { !stand.input.isRunning }
        try await stand.closeAudio(sourceId)
        XCTAssertEqual(stand.errors, [])
    }

    func testTheRecordingFailsWhenTheCoreStops() async throws {
        let sourceId = try await stand.openAudio()
        stand.core.isRunning = false

        stand.input.play(Sound(rate: 16000, seconds: 0.25))

        try await expectFailure(sourceId)
    }

    /// Proves that the recording still runs: its next sound reaches the core and no error reached the page.
    private func expectRecording(_ sourceId: String, line: UInt = #line) async throws {
        let before = stand.core.getSamples(sourceId).count
        XCTAssertTrue(stand.input.isRunning, "the input has stopped", line: line)
        stand.input.play(Sound(rate: 16000, seconds: 0.25))
        try await stand.closeAudio(sourceId)
        XCTAssertEqual(stand.core.getSamples(sourceId).count - before, 4000, line: line)
        XCTAssertEqual(stand.errors, [], line: line)
    }

    private func expectFailure(_ sourceId: String, line: UInt = #line) async throws {
        try await waitUntil("the page has the error", line: line) { !stand.errors.isEmpty }
        // The answer comes after the work the plugin still had to do.
        try await stand.closeAudio(sourceId)
        XCTAssertEqual(stand.errors, [sourceId], line: line)
        XCTAssertFalse(stand.input.isRunning, "the input still runs", line: line)
        XCTAssertEqual(Set(stand.core.discardedSources), [sourceId], line: line)
        XCTAssertEqual(stand.core.closedSources, [], line: line)
    }

    private func getRejection(_ call: () async throws -> Void) async -> Rejection? {
        do { try await call() } catch { return error as? Rejection }
        return nil
    }

    private func postInputChange() {
        NotificationCenter.default.post(name: .AVAudioEngineConfigurationChange, object: AVAudioEngine())
    }

    private func postInterruption(_ type: AVAudioSession.InterruptionType) {
        NotificationCenter.default.post(
            name: AVAudioSession.interruptionNotification,
            object: AVAudioSession.sharedInstance(),
            userInfo: [AVAudioSessionInterruptionTypeKey: type.rawValue]
        )
    }

    private func postMediaServicesReset() {
        NotificationCenter.default.post(
            name: AVAudioSession.mediaServicesWereResetNotification, object: AVAudioSession.sharedInstance())
    }
}
