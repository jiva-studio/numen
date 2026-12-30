import AVFoundation

/// The hardware a recording takes its sound from.
protocol MicrophoneInput: AnyObject {
    func requestPermission(_ onAnswer: @escaping (Bool) -> Void)
    /// Starts the input the phone uses now. `onBuffer` is called off the main thread.
    func start(onBuffer: @escaping (AVAudioPCMBuffer) -> Void) throws
    func stop()
}
