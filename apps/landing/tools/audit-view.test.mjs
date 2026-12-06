import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { renderAudit } from '../src/components/plugins/auditView.ts'

const SOURCE = { repo: 'jiva-studio/numen', path: 'plugins/views-plex-graph' }

const record = (fields) => ({
  version: '1.2.0',
  commit: 'abc123',
  auditedAt: '2026-12-06T17:40:00Z',
  status: 'pass',
  model: 'claude-sonnet-5-5',
  modelName: 'Claude Sonnet 5.5',
  summary: 'No malicious behavior was found.',
  coverage: { charsRead: 1000, charsTotal: 1000 },
  findings: [],
  ...fields,
})

describe('Code audit tab', () => {
  it('shows the newest audit of the plugin version with its model and the share of code read', () => {
    const html = renderAudit(
      [record({ version: '1.3.0', status: 'fail' }), record({}), record({ status: 'warn' })],
      '1.2.0',
      SOURCE,
    )
    assert.match(html, /<strong>Passed<\/strong>/)
    assert.match(html, /Reviewed by Claude Sonnet 5\.5/)
    assert.match(html, /read 100% of the code/)
    assert.match(html, /Earlier audits \(2\)/)
  })

  it('renders backtick spans as code and escapes the rest of the text', () => {
    const html = renderAudit(
      [
        record({
          summary: 'Uses `innerHTML` on <b>trusted</b> text.',
          findings: [
            {
              severity: 'warning',
              file: 'src/view.ts',
              line: 12,
              message: 'Calls `fetch("<x>")`.',
            },
          ],
        }),
      ],
      '1.2.0',
      SOURCE,
    )
    assert.match(html, /Uses <code>innerHTML<\/code> on &lt;b&gt;trusted&lt;\/b&gt; text\./)
    assert.match(html, /<code>fetch\(&quot;&lt;x&gt;&quot;\)<\/code>/)
    assert.match(
      html,
      /href="https:\/\/github\.com\/jiva-studio\/numen\/blob\/abc123\/plugins\/views-plex-graph\/src\/view\.ts#L12"/,
    )
  })

  it('shows a static finding the agent explained once, with its lines and the reason', () => {
    const exec = (line) => ({
      severity: 'info',
      rule: 'go-exec',
      file: 'backend/ownstack.go',
      line,
      message: 'Executes external process via `exec.CommandContext`.',
      explanation: 'Runs `docker compose` for the tests.',
    })
    const html = renderAudit(
      [record({ findings: [exec(234), exec(247), exec(256)] })],
      '1.2.0',
      SOURCE,
    )
    assert.match(html, /Findings \(1\)/)
    assert.match(html, /ownstack\.go:234, 247, 256/)
    assert.match(
      html,
      /class="plugin-audit__explanation">Runs <code>docker compose<\/code> for the tests\.</,
    )
    assert.match(html, /ownstack\.go#L234"/)
  })

  it('says no audit was recorded when no record has the plugin version', () => {
    assert.match(
      renderAudit([record({ version: '1.0.0' })], '1.2.0', SOURCE),
      /No automated code audit/,
    )
  })
})
