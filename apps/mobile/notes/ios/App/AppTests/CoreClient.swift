import Foundation

/// Calls the running core as the page does, and writes notes into its first vault.
struct CoreClient {
    /// The core answered a call with an error.
    struct CallError: LocalizedError {
        let answer: String
        var errorDescription: String? { answer }
    }

    private let address: URL
    private let token: String
    private let vault: URL

    /// `answer` is what `CoreHost.start` returned.
    init(answer: [String: Any]) throws {
        guard let port = answer["port"] as? Int, let token = answer["token"] as? String,
            let folder = answer["dir"] as? String, let address = URL(string: "http://127.0.0.1:\(port)")
        else { throw CallError(answer: "the core did not start: \(answer)") }
        self.address = address
        self.token = token
        vault = URL(filePath: folder).appending(path: "vault")
    }

    func writeNote(_ name: String, _ text: String) throws {
        try text.write(to: vault.appending(path: name), atomically: true, encoding: .utf8)
    }

    func deleteNote(_ name: String) throws {
        try FileManager.default.removeItem(at: vault.appending(path: name))
    }

    /// Writes the settings of a plugin, each value as JSON text.
    func writeSettings(of plugin: String, _ values: [String: String]) async throws {
        let settings = values.map { key, value in ["keyPath": [plugin, key], "value": value] as [String: Any] }
        _ = try await call("numen.v1.SettingsService/WriteSettings", ["settings": settings])
    }

    /// Returns the paths of the notes a text search finds.
    func findNotes(_ query: String, mode: String) async throws -> [String] {
        let answer = try await call("numen.v1.SearchService/SearchText", ["query": query, "mode": mode])
        let results = answer["results"] as? [[String: Any]] ?? []
        return results.compactMap { $0["path"] as? String }
    }

    private func call(_ method: String, _ message: [String: Any]) async throws -> [String: Any] {
        var request = URLRequest(url: address.appending(path: method))
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        request.httpBody = try JSONSerialization.data(withJSONObject: message)
        let (body, response) = try await URLSession.shared.data(for: request)
        guard (response as? HTTPURLResponse)?.statusCode == 200,
            let answer = try JSONSerialization.jsonObject(with: body) as? [String: Any]
        else { throw CallError(answer: "\(method): \(String(decoding: body, as: UTF8.self))") }
        return answer
    }
}
