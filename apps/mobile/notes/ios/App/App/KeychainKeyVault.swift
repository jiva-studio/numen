import Foundation
import Numen
import Security

/// The keys of the identity in the Keychain of this device: they go to no backup and to no other device.
///
/// The Keychain keeps its items when the app is deleted. A folder with no marker file is therefore a new installation,
/// whose first call deletes the keys of the earlier one.
final class KeychainKeyVault: NSObject, CoreKeyVaultProtocol {
    typealias CopyMatching = (CFDictionary, UnsafeMutablePointer<CFTypeRef?>?) -> OSStatus
    typealias Delete = (CFDictionary) -> OSStatus

    private let service: String
    private let marker: URL
    private let copyMatching: CopyMatching
    private let deleteItems: Delete
    private let lock = NSLock()
    private var isInstallationRecorded = false

    init(
        service: String, folder: URL, copyMatching: @escaping CopyMatching = SecItemCopyMatching,
        delete: @escaping Delete = SecItemDelete
    ) {
        self.service = service
        self.marker = folder.appending(path: "installation", directoryHint: .notDirectory)
        self.copyMatching = copyMatching
        self.deleteItems = delete
    }

    /// Returns the key under the name, and the empty string where there is none.
    func get(_ name: String?, error: NSErrorPointer) -> String {
        do {
            return try lock.withLock { try readKey(name ?? "") } ?? ""
        } catch let failure {
            error?.pointee = failure as NSError
            return ""
        }
    }

    /// Returns false only where the Keychain says that there is no key. The core creates a new identity then.
    func has(_ name: String?) -> Bool {
        lock.withLock {
            do {
                try recordInstallation()
                return copyMatching(createQuery(name ?? ""), nil) != errSecItemNotFound
            } catch {
                return true
            }
        }
    }

    /// Stores the key under the name and replaces the one there.
    func set(_ name: String?, value: String?) throws {
        try lock.withLock {
            try recordInstallation()
            let query = createQuery(name ?? "")
            let attributes: [CFString: Any] = [
                kSecValueData: Data((value ?? "").utf8),
                kSecAttrAccessible: kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly,
            ]
            var status = SecItemUpdate(query, attributes as CFDictionary)
            if status == errSecItemNotFound {
                let item = NSMutableDictionary(dictionary: query)
                item.addEntries(from: attributes)
                status = SecItemAdd(item, nil)
            }
            guard status == errSecSuccess else { throw KeyVaultError.keychain(status) }
        }
    }

    /// Deletes the key under the name. A name with no key is no error.
    func delete(_ name: String?) throws {
        try lock.withLock {
            try recordInstallation()
            try deleteAll(createQuery(name ?? ""))
        }
    }

    private func readKey(_ name: String) throws -> String? {
        try recordInstallation()
        let query = NSMutableDictionary(dictionary: createQuery(name))
        query[kSecReturnData] = true
        var found: CFTypeRef?
        let status = copyMatching(query, &found)
        if status == errSecItemNotFound { return nil }
        guard status == errSecSuccess else { throw KeyVaultError.keychain(status) }
        guard let data = found as? Data, let key = String(data: data, encoding: .utf8) else {
            throw KeyVaultError.notText
        }
        return key
    }

    private func recordInstallation() throws {
        if isInstallationRecorded { return }
        if try !hasMarker() {
            try deleteAll(createQuery())
            try writeMarker()
        }
        isInstallationRecorded = true
    }

    private func hasMarker() throws -> Bool {
        do {
            _ = try FileManager.default.attributesOfItem(atPath: marker.path)
            return true
        } catch CocoaError.fileReadNoSuchFile {
            return false
        }
    }

    private func writeMarker() throws {
        try Data().write(to: marker)
        let file = try FileHandle(forWritingTo: marker)
        defer { try? file.close() }
        try file.synchronize()
    }

    private func deleteAll(_ query: CFDictionary) throws {
        let status = deleteItems(query)
        guard status == errSecSuccess || status == errSecItemNotFound else { throw KeyVaultError.keychain(status) }
    }

    private func createQuery(_ name: String? = nil) -> CFDictionary {
        var query: [CFString: Any] = [kSecClass: kSecClassGenericPassword, kSecAttrService: service]
        query[kSecAttrAccount] = name
        return query as CFDictionary
    }
}
