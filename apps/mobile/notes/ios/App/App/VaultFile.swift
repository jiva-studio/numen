import Foundation

/// The files the page may hand to another app: those of the vaults.
enum VaultFile {
    /// Whether an existing file is in a vault once the links and the dots of its path are resolved. `/var` is a link to
    /// `/private/var`.
    static func isInVault(_ path: String) -> Bool {
        guard let file = getRealPath(path), let folder = getRealPath(CoreHost.dataFolder.path) else { return false }
        return ["vault", "vaults"].contains { file.hasPrefix("\(folder)/\($0)/") }
    }

    private static func getRealPath(_ path: String) -> String? {
        guard let resolved = realpath(path, nil) else { return nil }
        defer { free(resolved) }
        return String(cString: resolved)
    }
}
