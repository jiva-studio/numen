import Foundation
import Numen

/// The audio sessions of the core.
final class CoreAudioReceiver: AudioReceiver {
    private let audio: CoreAudio

    init(audio: CoreAudio) {
        self.audio = audio
    }

    func open(sampleRate: Int) throws -> String {
        var error: NSError?
        let sourceId = audio.open(sampleRate, error: &error)
        if let error { throw error }
        return sourceId
    }

    func write(_ sourceId: String, chunk: Data) throws -> Bool {
        var isOpen: ObjCBool = false
        try audio.write(sourceId, chunk: chunk, ret0_: &isOpen)
        return isOpen.boolValue
    }

    func close(_ sourceId: String) {
        audio.close(sourceId)
    }

    func discard(_ sourceId: String) {
        audio.discard(sourceId)
    }
}
