import Security
import XCTest

@testable import App

/// Runs against the Keychain of the simulator, which refuses an app with no signature. Every test has a service and a
/// folder of its own; an empty folder is a new installation.
final class KeychainKeyVaultTests: XCTestCase {
    private let service = "md.numen.notes.tests.\(UUID().uuidString)"
    private let secret = "anemone birch clover"
    private let container = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    private var folder: URL { container.appendingPathComponent("numen") }

    override func setUpWithError() throws {
        try createFolder(folder)
    }

    override func tearDownWithError() throws {
        try? setPermissions(0o700, of: folder)
        try? FileManager.default.removeItem(at: container)
        let status = SecItemDelete(getQuery())
        XCTAssertTrue([errSecSuccess, errSecItemNotFound].contains(status), "the Keychain answered \(status)")
    }

    // MARK: Keys

    func testANameWithNoKeyReadsAsEmptyAndHasNothing() throws {
        let vault = createVault()

        XCTAssertFalse(vault.has("identity"))
        XCTAssertEqual(try readKey("identity", from: vault), "")
    }

    func testAKeyIsReadBackUnderItsOwnName() throws {
        let vault = createVault()

        try vault.set("identity", value: secret)
        try vault.set("provider", value: "ключ 🔑")

        XCTAssertTrue(vault.has("identity"))
        XCTAssertEqual(try readKey("identity", from: vault), secret)
        XCTAssertEqual(try readKey("provider", from: vault), "ключ 🔑")
        XCTAssertFalse(vault.has("Identity"))
    }

    func testASecondSetReplacesTheKey() throws {
        let vault = createVault()
        try vault.set("identity", value: secret)

        try vault.set("identity", value: "another")

        XCTAssertEqual(try readKey("identity", from: vault), "another")
        XCTAssertEqual(try readItems().count, 1)
    }

    /// A key that is deleted first is lost when the app stops before the new one is written.
    func testAKeyIsReplacedWithoutBeingDeleted() throws {
        try createVault().set("identity", value: secret)
        let vault = createVault(delete: { _ in errSecInteractionNotAllowed })

        try vault.set("identity", value: "another")

        XCTAssertEqual(try readKey("identity", from: vault), "another")
    }

    func testOnlyTheDeletedKeyIsGone() throws {
        let vault = createVault()
        try vault.set("identity", value: secret)
        try vault.set("provider", value: "another")

        try vault.delete("identity")

        XCTAssertFalse(vault.has("identity"))
        XCTAssertEqual(try readKey("identity", from: vault), "")
        XCTAssertEqual(try readKey("provider", from: vault), "another")
    }

    func testDeletingANameWithNoKeyIsNoError() {
        XCTAssertNoThrow(try createVault().delete("identity"))
    }

    func testADeleteTheKeychainRefusesIsAnError() throws {
        try createVault().set("identity", value: secret)
        let vault = createVault(delete: { _ in errSecInteractionNotAllowed })

        XCTAssertThrowsError(try vault.delete("identity"))
    }

    func testAKeyStaysOnThisDeviceAndIsReadableAfterTheFirstUnlock() throws {
        let vault = createVault()
        for value in [secret, "another"] {
            try vault.set("identity", value: value)

            let item = try XCTUnwrap(try readItems().first)
            XCTAssertEqual(
                item[kSecAttrAccessible as String] as? String, kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly as String)
            XCTAssertNotEqual(item[kSecAttrSynchronizable as String] as? Bool, true)
        }
    }

    // MARK: A failure to read

    /// The core creates a new identity where `has` says there is no key.
    func testAKeyTheKeychainRefusesToReadIsAnErrorAndNotAMissingKey() throws {
        try createVault().set("identity", value: secret)
        for status in [errSecInteractionNotAllowed, errSecNotAvailable, errSecMissingEntitlement, errSecAuthFailed] {
            let vault = createVault(copyMatching: { _, _ in status })

            XCTAssertTrue(vault.has("identity"), "status \(status)")
            XCTAssertThrowsError(try readKey("identity", from: vault), "status \(status)")
        }
    }

    func testAKeyThatIsNotTextIsAnErrorAndNotAMissingKey() throws {
        let vault = createVault()
        try vault.set("identity", value: secret)
        let broken = [kSecValueData: Data([0xFF, 0xFE])] as CFDictionary
        XCTAssertEqual(SecItemUpdate(getQuery(), broken), errSecSuccess)

        XCTAssertTrue(vault.has("identity"))
        XCTAssertThrowsError(try readKey("identity", from: vault))
    }

    // MARK: Installations

    func testTheFirstStartOfANewInstallationDeletesTheKeysOfAnEarlierOne() throws {
        let earlier = createVault()
        try earlier.set("identity", value: secret)
        try earlier.set("provider", value: "another")
        try reinstall()

        let vault = createVault()

        XCTAssertFalse(vault.has("identity"))
        XCTAssertEqual(try readKey("provider", from: vault), "")
        XCTAssertEqual(try readItems().count, 0)
    }

    func testALaterStartKeepsTheKeys() throws {
        try createVault().set("identity", value: secret)

        XCTAssertEqual(try readKey("identity", from: createVault()), secret)
    }

    func testALaterStartKeepsAKeyWrittenAfterTheOldOnesWereDeleted() throws {
        try createVault().set("identity", value: secret)
        try reinstall()
        try createVault().set("identity", value: "another")

        XCTAssertEqual(try readKey("identity", from: createVault()), "another")
    }

    /// iOS gives an updated app its files under a new path.
    func testAnUpdateThatMovesTheFilesOfTheAppKeepsTheKeys() throws {
        try createVault().set("identity", value: secret)
        let moved = container.appendingPathComponent("moved")
        try FileManager.default.moveItem(at: folder, to: moved)

        XCTAssertEqual(try readKey("identity", from: createVault(folder: moved)), secret)
    }

    func testAFolderThatCannotBeReadIsNotANewInstallation() throws {
        try createVault().set("identity", value: secret)
        try setPermissions(0o000, of: folder)

        XCTAssertTrue(createVault().has("identity"))
        try setPermissions(0o700, of: folder)

        XCTAssertEqual(try readKey("identity", from: createVault()), secret)
    }

    /// Otherwise the next start takes the installation for a new one and deletes the key.
    func testNoKeyIsAcceptedWhileTheInstallationCannotBeRecorded() throws {
        try setPermissions(0o500, of: folder)
        let vault = createVault()

        XCTAssertThrowsError(try vault.set("identity", value: secret))
        try setPermissions(0o700, of: folder)
        try vault.set("identity", value: secret)

        XCTAssertEqual(try readKey("identity", from: createVault()), secret)
    }

    /// The Keychain is closed from the start of the phone until its first unlock.
    func testKeysOfAnEarlierInstallationAreDeletedOnceTheKeychainOpens() throws {
        try createVault().set("identity", value: secret)
        try reinstall()
        var isOpen = false
        let vault = createVault(
            copyMatching: { isOpen ? SecItemCopyMatching($0, $1) : errSecInteractionNotAllowed },
            delete: { isOpen ? SecItemDelete($0) : errSecInteractionNotAllowed })

        XCTAssertTrue(vault.has("identity"))
        XCTAssertThrowsError(try readKey("identity", from: vault))
        XCTAssertThrowsError(try vault.set("provider", value: "another"))
        isOpen = true

        XCTAssertFalse(vault.has("identity"))
        XCTAssertEqual(try readKey("identity", from: vault), "")
    }

    func testTheFirstCallsAtTheSameTimeLoseNoKey() throws {
        let vault = createVault(delete: { query in
            Thread.sleep(forTimeInterval: 0.05)
            return SecItemDelete(query)
        })
        let names = (0..<8).map { "key-\($0)" }

        DispatchQueue.concurrentPerform(iterations: names.count) { index in
            do {
                try vault.set(names[index], value: names[index])
            } catch {
                XCTFail("\(names[index]): \(error)")
            }
        }

        for name in names {
            XCTAssertEqual(try readKey(name, from: vault), name)
        }
    }

    // MARK: Helpers

    private func createVault(
        folder: URL? = nil,
        copyMatching: @escaping (CFDictionary, UnsafeMutablePointer<CFTypeRef?>?) -> OSStatus = SecItemCopyMatching,
        delete: @escaping (CFDictionary) -> OSStatus = SecItemDelete
    ) -> KeychainKeyVault {
        KeychainKeyVault(
            service: service, folder: folder ?? self.folder, copyMatching: copyMatching, delete: delete)
    }

    /// The core reads the error through the pointer and ignores the text beside it.
    private func readKey(_ name: String, from vault: KeychainKeyVault) throws -> String {
        var failure: NSError?
        let value = vault.get(name, error: &failure)
        if let failure { throw failure }
        return value
    }

    private func getQuery() -> CFDictionary {
        [
            kSecClass: kSecClassGenericPassword,
            kSecAttrService: service,
            kSecAttrSynchronizable: kSecAttrSynchronizableAny,
        ] as CFDictionary
    }

    private func readItems() throws -> [[String: Any]] {
        let query = NSMutableDictionary(dictionary: getQuery())
        query[kSecMatchLimit] = kSecMatchLimitAll
        query[kSecReturnAttributes] = true
        var found: CFTypeRef?
        let status = SecItemCopyMatching(query, &found)
        if status == errSecItemNotFound { return [] }
        XCTAssertEqual(status, errSecSuccess)
        return try XCTUnwrap(found as? [[String: Any]])
    }

    /// Deleting the app removes its files and leaves its items in the Keychain.
    private func reinstall() throws {
        try FileManager.default.removeItem(at: folder)
        try createFolder(folder)
    }

    private func createFolder(_ url: URL) throws {
        try FileManager.default.createDirectory(at: url, withIntermediateDirectories: true)
    }

    private func setPermissions(_ permissions: Int, of url: URL) throws {
        try FileManager.default.setAttributes([.posixPermissions: permissions], ofItemAtPath: url.path)
    }
}
