import { describe, expect, it } from 'vitest'
import { getBuildProvenance } from './quality'
import type { PluginCheck } from './report'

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
