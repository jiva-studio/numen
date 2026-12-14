import { describe, expect, it } from 'vitest'
import {
  formatAuditDate,
  getAuditFacts,
  getAuditView,
  getFindingPlace,
  splitAuditText,
} from './audit'
import type { PluginAuditFinding } from './plugins'
import { createMockAudit } from './testing/audits'

const finding = (overrides: Partial<PluginAuditFinding> = {}): PluginAuditFinding => ({
  severity: 'info',
  rule: 'go-exec',
  file: 'backend/adapter/open.go',
  line: 52,
  message: 'Runs a program.',
  explanation: 'It runs the `pdftotext` tool.',
  ...overrides,
})

describe('getAuditView', () => {
  const newest = createMockAudit('2.0.0', { auditedAt: '2026-12-07T08:00:00Z' })
  const ownOlder = createMockAudit('1.0.0', { auditedAt: '2026-12-01T08:00:00Z', status: 'warn' })
  const ownNewer = createMockAudit('1.0.0', { auditedAt: '2026-12-03T08:00:00Z' })
  const first = createMockAudit('0.9.0', { auditedAt: '2026-11-20T08:00:00Z' })
  const firstAgain = createMockAudit('0.9.0', { auditedAt: '2026-11-10T08:00:00Z' })

  it('shows the newest audit of the version and lists the newest audit of each earlier version', () => {
    const view = getAuditView([newest, ownNewer, ownOlder, first, firstAgain], '1.0.0')

    expect(view.shown).toBe(ownNewer)
    expect(view.isOtherVersion).toBe(false)
    expect(view.earlier).toStrictEqual([first])
  })

  it('shows the newest audit of another version where none is of the version', () => {
    const view = getAuditView([newest, ownNewer], '3.0.0')

    expect(view.shown).toBe(newest)
    expect(view.isOtherVersion).toBe(true)
    expect(view.earlier).toStrictEqual([ownNewer])
  })

  it('shows nothing where the plugin has no audit', () => {
    expect(getAuditView([], '1.0.0')).toStrictEqual({
      shown: null,
      isOtherVersion: false,
      findings: [],
      earlier: [],
      readShare: null,
    })
  })

  it('gives the share of the code read in whole percent, and none where the total is unknown', () => {
    expect(
      getAuditView([createMockAudit('1.0.0', { charsRead: 2, charsTotal: 3 })], '1.0.0').readShare,
    ).toBe(67)
    expect(
      getAuditView([createMockAudit('1.0.0', { charsRead: 0, charsTotal: 0 })], '1.0.0').readShare,
    ).toBeNull()
  })

  it('groups the findings of one rule and text in one file with their lines, most serious first', () => {
    const audit = createMockAudit('1.0.0', {
      findings: [
        finding({ line: 52 }),
        finding({
          severity: 'warning',
          file: 'manifest.json',
          line: null,
          rule: '',
          message: 'Asks to read the vault.',
          explanation: '',
        }),
        finding({ line: 60 }),
        finding({ severity: 'critical', message: 'Sends notes away.', line: 9 }),
      ],
    })

    const { findings } = getAuditView([audit], '1.0.0')

    expect(findings.map((one) => [one.severity, one.message, one.lines])).toStrictEqual([
      ['critical', 'Sends notes away.', [9]],
      ['warning', 'Asks to read the vault.', []],
      ['info', 'Runs a program.', [52, 60]],
    ])
  })
})

describe('splitAuditText', () => {
  it('marks the parts between backticks as code', () => {
    expect(splitAuditText('It runs `pdftotext` on `a.pdf`.')).toStrictEqual([
      { text: 'It runs ', isCode: false },
      { text: 'pdftotext', isCode: true },
      { text: ' on ', isCode: false },
      { text: 'a.pdf', isCode: true },
      { text: '.', isCode: false },
    ])
  })

  it('keeps a lone backtick as text', () => {
    expect(splitAuditText('A ` mark.')).toStrictEqual([{ text: 'A ` mark.', isCode: false }])
  })
})

describe('getFindingPlace', () => {
  it('names the file without its folders, with its lines', () => {
    expect(
      getFindingPlace({
        severity: 'info',
        file: 'backend/open.go',
        lines: [52, 60],
        message: '',
        explanation: '',
      }),
    ).toBe('open.go:52, 60')
    expect(
      getFindingPlace({
        severity: 'info',
        file: 'manifest.json',
        lines: [],
        message: '',
        explanation: '',
      }),
    ).toBe('manifest.json')
  })
})

describe('formatAuditDate', () => {
  it('gives the day in UTC, and nothing for a time that cannot be read', () => {
    expect(formatAuditDate('2026-12-05T23:30:00Z')).toBe('Dec 5, 2026')
    expect(formatAuditDate('')).toBe('')
    expect(formatAuditDate('yesterday')).toBe('')
  })
})

describe('getAuditFacts', () => {
  it('gives the version, the day, the short commit, the reviewer and the share read', () => {
    const view = getAuditView([createMockAudit('1.0.0', { charsRead: 3, charsTotal: 4 })], '1.0.0')

    expect(getAuditFacts(view)).toStrictEqual([
      { label: 'Version', value: '1.0.0', isCode: false },
      { label: 'Audited', value: 'Dec 5, 2026', isCode: false },
      { label: 'Commit', value: '4f0c2a9', isCode: true },
      { label: 'Reviewed by', value: 'Example Model', isCode: false },
      { label: 'Code read', value: '75%', isCode: false },
    ])
  })

  it('leaves out what the audit does not know', () => {
    const audit = createMockAudit('1.0.0', {
      auditedAt: '',
      commit: '',
      reviewer: '',
      charsTotal: 0,
    })

    expect(getAuditFacts(getAuditView([audit], '1.0.0')).map((one) => one.label)).toStrictEqual([
      'Version',
    ])
    expect(getAuditFacts(getAuditView([], '1.0.0'))).toStrictEqual([])
  })
})
