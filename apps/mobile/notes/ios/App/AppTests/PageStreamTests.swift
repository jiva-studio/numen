import WebKit
import XCTest

@testable import App

/// The page the app shows, on the core the app runs. WebKit opens at most six connections to one port, and a stream
/// holds one for as long as it is open.
@MainActor
final class PageStreamTests: XCTestCase {
    private static let streamCount = 20

    func testACallIsAnsweredWhileThePageHoldsManyStreams() async throws {
        let page = try await findPage()

        let answer = try await page.callAsyncJavaScript(
            Self.script, arguments: ["count": Self.streamCount], contentWorld: .page)

        let result = try XCTUnwrap(answer as? [String: Any])
        XCTAssertEqual(result["callError"] as? String, "", "a call beside \(Self.streamCount) streams failed")
        XCTAssertEqual(result["openCount"] as? Int, Self.streamCount, "some streams sent no event")
    }

    /// Opens the streams through the client the page shares with its plugins, then makes one call. The revision is none
    /// the history has, so each stream sends the current one at once and stays open.
    private static let script = """
        const { createApi } = await import('/sdk/plugin-sdk.js')
        const wait = (ms) => new Promise((resolve) => setTimeout(resolve, ms))
        const answerWithin = (ms, problem, answer) =>
          Promise.race([answer, wait(ms).then(() => ({ problem }))])

        const vaults = createApi('numen.v1.VaultService')
        let vaultId = ''
        for (let attempt = 0; attempt < 120 && !vaultId; attempt += 1) {
          const state = await vaults.call('GetVaultState', {})
          if (state.ok && state.value.id) vaultId = state.value.id
          else await wait(500)
        }
        if (!vaultId) return { callError: 'the page did not reach the core', openCount: 0 }

        const history = createApi('md.numen.agents.chat.history')
        const stop = new AbortController()
        try {
          const request = { vaultId, revision: Number.MAX_SAFE_INTEGER }
          const first = Array.from({ length: count }, () =>
            history.stream('WatchChanges', request, { signal: stop.signal }).next())
          const call = await answerWithin(
            10000, 'no answer in 10 seconds', history.call('ListChats', { vaultId, limit: 1, cursor: '' }))
          const callError = call.problem ?? (call.ok ? '' : `${call.error.code}: ${call.error.message}`)
          if (callError) return { callError, openCount: 0 }
          const events = await answerWithin(30000, 'silent', Promise.all(first))
          return { callError, openCount: events.problem ? 0 : events.filter((event) => !event.done).length }
        } finally {
          stop.abort()
        }
        """

    private func findPage() async throws -> WKWebView {
        for _ in 0..<60 {
            let windows = UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }.flatMap(\.windows)
            let pages = windows.compactMap { ($0.rootViewController as? BridgeViewController)?.bridge?.webView }
            if let page = pages.first { return page }
            try await Task.sleep(for: .milliseconds(500))
        }
        throw PageError.noPage
    }

    private enum PageError: Error { case noPage }
}
