import { describe, expect, it } from 'vitest'
import { getBuildProvenance, hasVulnerabilityResult } from './quality'
import type { PluginCheck } from './report'
import { createMockReport } from './testing/report'

const PROVENANCE = {
  commit: 'c210469d0d3c0ef2e7d4cd12bce3c1b5d1a1f0e2',
  commitUrl: 'https://github.com/jiva-studio/numen/commit/c210469',
  runUrl: 'https://github.com/jiva-studio/numen/actions/runs/1',
}

describe('the build provenance of a check row', () => {
  it('is the provenance on the build provenance check that passed', () => {
    const check: PluginCheck = { id: 'attestation', status: 'pass', detail: '' }

    expect(getBuildProvenance(check, PROVENANCE)).toBe(PROVENANCE)
  })

  it.each<PluginCheck>([
    { id: 'attestation', status: 'warn', detail: '' },
    { id: 'attestation', status: 'skipped', detail: '' },
    { id: 'license', status: 'pass', detail: '' },
  ])('is none on $id with status $status', (check) => {
    expect(getBuildProvenance(check, PROVENANCE)).toBeNull()
  })

  it('is none where the provenance names no commit or there is none', () => {
    const check: PluginCheck = { id: 'attestation', status: 'pass', detail: '' }

    expect(getBuildProvenance(check, { ...PROVENANCE, commit: '' })).toBeNull()
    expect(getBuildProvenance(check, null)).toBeNull()
  })
})

describe('the result of the vulnerability scan', () => {
  it('is there where the scan passed with no vulnerability', () => {
    expect(hasVulnerabilityResult(createMockReport())).toBe(true)
  })

  it('is there where vulnerabilities are listed whatever the check says', () => {
    const { dependencies } = createMockReport()
    if (!dependencies) throw new Error('the mock report has dependencies')
    const listed = createMockReport({
      checks: [{ id: 'vulnerabilities', status: 'fail', detail: '1 known vulnerability.' }],
      dependencies: {
        ...dependencies,
        vulnerabilities: [
          {
            id: 'GO-2026-7051',
            url: 'https://osv.dev/vulnerability/GO-2026-7051',
            summary: 'Panic on a crafted input',
            ecosystem: 'go',
            name: 'golang.org/x/text',
            version: 'v0.44.0',
          },
        ],
      },
    })

    expect(hasVulnerabilityResult(listed)).toBe(true)
  })

  it.each<PluginCheck['status']>(['skipped', 'warn', 'info'])(
    'is not there where the scan is %s and lists nothing',
    (status) => {
      const report = createMockReport({
        checks: [
          { id: 'vulnerabilities', status, detail: 'The release source could not be read.' },
        ],
      })

      expect(hasVulnerabilityResult(report)).toBe(false)
    },
  )

  it('is not there where no check of vulnerabilities was run', () => {
    expect(hasVulnerabilityResult(createMockReport({ checks: [] }))).toBe(false)
  })
})
