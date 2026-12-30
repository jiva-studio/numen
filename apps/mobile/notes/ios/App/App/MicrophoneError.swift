import Foundation

enum MicrophoneError: LocalizedError {
    case alreadyRecording
    case noInput
    case unsupportedFormat

    var errorDescription: String? {
        switch self {
        case .alreadyRecording: "The microphone is already recording."
        case .noInput: "The microphone could not be opened."
        case .unsupportedFormat: "The sound of the microphone could not be converted."
        }
    }
}
