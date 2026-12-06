import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { buildAuditSummary, prependAuditRecord } from './history.mjs'
import { PROMPT_VERSION } from './llm/prompt.mjs'
import { MAX_CONSECUTIVE_DIFFS, decideAuditMode } from './policy.mjs'

describe('Audit scheduling policy and history', () => {
  it('skips when commit and promptVersion match the latest record', () => {
    const decision = decideAuditMode({
      commit: 'abc123',
      promptVersion: PROMPT_VERSION,
      records: [{ commit: 'abc123', promptVersion: PROMPT_VERSION, mode: 'full' }],
    })
    assert.equal(decision.mode, 'skip')
  })

  it('forces full audit after MAX_CONSECUTIVE_DIFFS consecutive diff audits (diff-smuggling defense)', () => {
    const records = Array.from({ length: MAX_CONSECUTIVE_DIFFS }, (_, index) => ({
      commit: `c${index}`,
      promptVersion: PROMPT_VERSION,
      mode: 'diff',
      signals: { isNetworked: false, hosts: [] },
    }))
    const decision = decideAuditMode({
      commit: 'c-next',
      promptVersion: PROMPT_VERSION,
      records,
      changedFiles: ['src/ui.ts'],
    })
    assert.equal(decision.mode, 'full')
    assert.match(decision.reason, /consecutive diff/)
  })

  it('escalates to full audit on permission, dependency manifest, or network changes', () => {
    const baseRecord = {
      commit: 'c1',
      promptVersion: PROMPT_VERSION,
      mode: 'full',
      signals: { isNetworked: false, hosts: [] },
    }

    const permEsc = decideAuditMode({
      commit: 'c2',
      promptVersion: PROMPT_VERSION,
      records: [baseRecord],
      permissions: ['network'],
      previousPermissions: [],
    })
    assert.equal(permEsc.mode, 'full')

    const depEsc = decideAuditMode({
      commit: 'c2',
      promptVersion: PROMPT_VERSION,
      records: [baseRecord],
      changedFiles: ['backend/go.mod'],
    })
    assert.equal(depEsc.mode, 'full')

    const netEsc = decideAuditMode({
      commit: 'c2',
      promptVersion: PROMPT_VERSION,
      records: [baseRecord],
      changedFiles: ['src/api.ts'],
      network: { isNetworked: true, hosts: ['api.example.com'] },
    })
    assert.equal(netEsc.mode, 'full')

    const normalDiff = decideAuditMode({
      commit: 'c2',
      promptVersion: PROMPT_VERSION,
      records: [baseRecord],
      changedFiles: ['src/view.vue'],
      permissions: [],
      previousPermissions: [],
      network: { isNetworked: false, hosts: [] },
    })
    assert.equal(normalDiff.mode, 'diff')
  })

  it('prepends audit records and builds compact summary', () => {
    const initial = { pluginId: 'md.numen.demo', records: [] }
    const updated = prependAuditRecord(initial, {
      version: '1.0.0',
      commit: 'abc123',
      auditedAt: '2026-12-06T00:00:00Z',
      status: 'warn',
      mode: 'full',
      promptVersion: PROMPT_VERSION,
      model: null,
      summary: 'One warning.',
      findings: [
        {
          severity: 'warning',
          layer: 'static',
          rule: 'go-unsafe',
          file: 'a.go',
          line: 3,
          message: 'unsafe',
        },
      ],
    })
    const summary = buildAuditSummary(updated)
    assert.equal(summary.status, 'warn')
    assert.deepEqual(summary.findingCounts, { critical: 0, warning: 1, info: 0 })
    assert.equal(summary.records.length, 1)
  })
})
