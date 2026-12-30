import XCTest

@testable import App

final class VaultFileTests: XCTestCase {
    private let vault = CoreHost.dataFolder.appendingPathComponent("vaults/test-\(UUID().uuidString)")
    private let link = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)

    override func setUpWithError() throws {
        try FileManager.default.createDirectory(at: vault, withIntermediateDirectories: true)
        try Data("invented".utf8).write(to: vault.appendingPathComponent("plan.pdf"))
    }

    override func tearDownWithError() throws {
        try? FileManager.default.removeItem(at: link)
        try FileManager.default.removeItem(at: vault)
    }

    /// On a phone `/var` is a link to `/private/var`, and both name the folder of the app.
    func testAFileReachedThroughALinkToTheDataFolderIsInAVault() throws {
        try FileManager.default.createSymbolicLink(at: link, withDestinationURL: CoreHost.dataFolder)

        XCTAssertTrue(VaultFile.isInVault("\(link.path)/vaults/\(vault.lastPathComponent)/plan.pdf"))
    }

    func testALinkInAVaultToAFileOutsideIsNotInAVault() throws {
        let inside = vault.appendingPathComponent("Info.plist")
        try FileManager.default.createSymbolicLink(
            at: inside, withDestinationURL: Bundle.main.bundleURL.appendingPathComponent("Info.plist"))

        XCTAssertFalse(VaultFile.isInVault(inside.path))
    }

    func testAMissingFileIsNotInAVault() {
        XCTAssertFalse(VaultFile.isInVault(vault.appendingPathComponent("missing.pdf").path))
    }
}
