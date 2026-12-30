import Foundation

/// The audio sessions that take the recorded sound: 16-bit little-endian samples of one channel.
protocol AudioReceiver: AnyObject {
    func open(sampleRate: Int) throws -> String
    /// Returns false when the session has ended.
    func write(_ sourceId: String, chunk: Data) throws -> Bool
    func close(_ sourceId: String)
    func discard(_ sourceId: String)
}
