import AVFoundation

/// The permission for the microphone, named as Capacitor names it to the page. It is `prompt` until the system asked.
enum MicrophonePermission: String {
    case prompt, granted, denied
}

/// The hardware a recording takes its sound from.
protocol MicrophoneInput: AnyObject {
    /// Reads the permission and shows no question.
    func getPermission() -> MicrophonePermission
    func requestPermission(_ onAnswer: @escaping (Bool) -> Void)
    /// Starts the input the phone uses now. `onBuffer` is called off the main thread.
    func start(onBuffer: @escaping (AVAudioPCMBuffer) -> Void) throws
    func stop()
}
