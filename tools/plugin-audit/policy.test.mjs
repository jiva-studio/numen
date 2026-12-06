import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { countFindings, prependAuditRecord } from './history.mjs'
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

  it('audits a commit again when the latest record came from another model or none', () => {
    const decision = decideAuditMode({
      commit: 'abc123',
      promptVersion: PROMPT_VERSION,
      model: 'claude-sonnet-5-5',
      records: [{ commit: 'abc123', promptVersion: PROMPT_VERSION, model: null, mode: 'full' }],
    })
    assert.equal(decision.mode, 'full')
  })

  it('runs a full audit after a record that did not pass or lacks signals or permissions', () => {
    const passing = {
      commit: 'c1',
      promptVersion: PROMPT_VERSION,
      model: null,
      mode: 'full',
      status: 'pass',
      permissions: [],
      signals: { isNetworked: false, hosts: [], hasExec: false, dependencies: [] },
    }
    const decide = (latest) =>
      decideAuditMode({
        commit: 'c2',
        promptVersion: PROMPT_VERSION,
        records: [latest],
        changedFiles: ['src/view.ts'],
      }).mode
    assert.equal(decide(passing), 'diff')
    assert.equal(decide({ ...passing, status: 'warn' }), 'full')
    assert.equal(decide({ ...passing, status: 'fail' }), 'full')
    assert.equal(decide({ ...passing, signals: undefined }), 'full')
    assert.equal(decide({ ...passing, permissions: undefined }), 'full')
  })

  it('runs a full audit when the files changed since the latest record are unknown', () => {
    const decision = decideAuditMode({
      commit: 'c2',
      promptVersion: PROMPT_VERSION,
      records: [
        {
          commit: 'c1',
          promptVersion: PROMPT_VERSION,
          model: null,
          mode: 'full',
          status: 'pass',
          permissions: [],
          signals: { isNetworked: false, hosts: [], hasExec: false, dependencies: [] },
        },
      ],
      changedFiles: null,
    })
    assert.deepEqual(decision, {
      mode: 'full',
      reason: 'files changed since the previous audit are unknown',
    })
  })

  it('runs a full audit when process execution or the dependency list changed', () => {
    const latest = {
      commit: 'c1',
      promptVersion: PROMPT_VERSION,
      model: null,
      mode: 'full',
      status: 'pass',
      permissions: [],
      signals: { isNetworked: false, hosts: [], hasExec: false, dependencies: ['npm:a'] },
    }
    const decide = (signals) =>
      decideAuditMode({
        commit: 'c2',
        promptVersion: PROMPT_VERSION,
        records: [latest],
        changedFiles: ['src/view.ts'],
        signals,
      }).mode
    assert.equal(decide({ hasExec: false, dependencies: ['npm:a'] }), 'diff')
    assert.equal(decide({ hasExec: true, dependencies: ['npm:a'] }), 'full')
    assert.equal(decide({ hasExec: false, dependencies: ['npm:a', 'npm:b'] }), 'full')
  })

  it('forces full audit after MAX_CONSECUTIVE_DIFFS consecutive diff audits (diff-smuggling defense)', () => {
    const records = Array.from({ length: MAX_CONSECUTIVE_DIFFS }, (_, index) => ({
      commit: `c${index}`,
      promptVersion: PROMPT_VERSION,
      mode: 'diff',
      status: 'pass',
      permissions: [],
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
      status: 'pass',
      permissions: [],
      signals: { isNetworked: false, hosts: [] },
    }

    const permEsc = decideAuditMode({
      commit: 'c2',
      promptVersion: PROMPT_VERSION,
      records: [baseRecord],
      permissions: ['network'],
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
      network: { isNetworked: false, hosts: [] },
    })
    assert.equal(normalDiff.mode, 'diff')
  })

  it('prepends audit records and counts their findings by severity', () => {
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
    assert.equal(updated.records.length, 1)
    assert.equal(updated.records[0].status, 'warn')
    assert.deepEqual(countFindings(updated.records[0].findings), {
      critical: 0,
      warning: 1,
      info: 0,
    })
  })
})
