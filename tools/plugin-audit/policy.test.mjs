import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { countFindings, prependAuditRecord } from './history.mjs'
import { PROMPT_VERSION } from './llm/prompt.mjs'
import { decideAuditMode } from './policy.mjs'

const READ_ALL = { filesRead: 1, filesTotal: 1, charsRead: 10, charsTotal: 10 }

describe('Audit scheduling policy and history', () => {
  it('skips when commit and promptVersion match the latest record', () => {
    const decision = decideAuditMode({
      commit: 'abc123',
      promptVersion: PROMPT_VERSION,
      coverage: READ_ALL,
      records: [
        { commit: 'abc123', promptVersion: PROMPT_VERSION, mode: 'full', coverage: READ_ALL },
      ],
    })
    assert.equal(decision.mode, 'skip')
  })

  it('rescans a commit audited with other scanners and audits it when they find other things', () => {
    const finding = (rule, file, message) => ({
      severity: 'warning',
      layer: 'static',
      rule,
      file,
      line: 3,
      message,
    })
    const exec = finding('go-exec', 'main.go', 'Executes external process via exec.Command.')
    const shift = finding('behavioral-shift', '', 'The plugin now executes external processes.')
    const record = {
      commit: 'abc123',
      promptVersion: PROMPT_VERSION,
      model: null,
      mode: 'full',
      status: 'pass',
      coverage: READ_ALL,
      scannerVersion: 's1-old',
      findings: [
        { ...exec, severity: 'info', staticSeverity: 'warning', explanation: 'Runs git.' },
        shift,
        { ...finding('exfiltration', 'main.go', 'Sends notes.'), layer: 'llm' },
      ],
    }
    const decide = (scannerVersion, staticFindings) =>
      decideAuditMode({
        commit: 'abc123',
        promptVersion: PROMPT_VERSION,
        scannerVersion,
        staticFindings,
        records: [record],
      })
    assert.equal(decide('s1-old', [exec]).mode, 'skip')
    assert.deepEqual(decide('s1-new', [exec]), {
      mode: 'rescan',
      reason: 'the changed scanners find what the audit recorded',
    })
    assert.deepEqual(decide('s1-new', null), {
      mode: 'full',
      reason: 'the scanners changed since the audit of this commit',
    })
    const binary = finding('binary-trailing-data', 'icon.png', 'icon.png holds 8 bytes.')
    for (const staticFindings of [[exec, binary], [], [{ ...exec, severity: 'critical' }]]) {
      assert.deepEqual(decide('s1-new', staticFindings), {
        mode: 'full',
        reason: 'the changed scanners find other things than the audit recorded',
      })
    }
  })

  it('audits a commit again when its audit did not read all the code', () => {
    const decision = decideAuditMode({
      commit: 'abc123',
      promptVersion: PROMPT_VERSION,
      records: [
        {
          commit: 'abc123',
          promptVersion: PROMPT_VERSION,
          mode: 'full',
          coverage: { filesRead: 3, filesTotal: 805, charsRead: 9000, charsTotal: 3000000 },
        },
      ],
    })
    assert.equal(decision.mode, 'full')
  })

  it('audits a commit again when the latest record came from another model or none', () => {
    const decision = decideAuditMode({
      commit: 'abc123',
      promptVersion: PROMPT_VERSION,
      coverage: READ_ALL,
      model: 'claude-sonnet-5-5',
      records: [{ commit: 'abc123', promptVersion: PROMPT_VERSION, model: null, mode: 'full' }],
    })
    assert.equal(decision.mode, 'full')
  })

  it('runs a full audit after a record that did not pass or lacks signals or permissions', () => {
    const passing = {
      commit: 'c1',
      promptVersion: PROMPT_VERSION,
      coverage: READ_ALL,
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
        coverage: READ_ALL,
        records: [latest],
        changedFiles: ['src/view.ts'],
      }).mode
    assert.equal(decide(passing), 'diff')
    assert.equal(decide({ ...passing, status: 'warn' }), 'full')
    assert.equal(decide({ ...passing, status: 'fail' }), 'full')
    assert.equal(decide({ ...passing, signals: undefined }), 'full')
    assert.equal(decide({ ...passing, permissions: undefined }), 'full')
  })

  it('runs a full audit when the files changed since the full audit are unknown', () => {
    const decision = decideAuditMode({
      commit: 'c2',
      promptVersion: PROMPT_VERSION,
      coverage: READ_ALL,
      records: [
        {
          commit: 'c1',
          promptVersion: PROMPT_VERSION,
          coverage: READ_ALL,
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
      reason: 'files changed since the full audit are unknown',
    })
  })

  it('runs a full audit when process execution or the dependency list changed', () => {
    const latest = {
      commit: 'c1',
      promptVersion: PROMPT_VERSION,
      coverage: READ_ALL,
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
        coverage: READ_ALL,
        records: [latest],
        changedFiles: ['src/view.ts'],
        signals,
      }).mode
    assert.equal(decide({ hasExec: false, dependencies: ['npm:a'] }), 'diff')
    assert.equal(decide({ hasExec: true, dependencies: ['npm:a'] }), 'full')
    assert.equal(decide({ hasExec: false, dependencies: ['npm:a', 'npm:b'] }), 'full')
  })

  it('compares a diff audit with the last full audit, not the last audit', () => {
    const full = {
      commit: 'c1',
      promptVersion: PROMPT_VERSION,
      coverage: READ_ALL,
      mode: 'full',
      status: 'pass',
      permissions: [],
      signals: { isNetworked: false, hosts: [], hasExec: false, dependencies: [] },
    }
    const diff = {
      ...full,
      commit: 'c2',
      mode: 'diff',
      signals: { ...full.signals, hasExec: true },
    }
    const decide = (input) =>
      decideAuditMode({
        commit: 'c3',
        promptVersion: PROMPT_VERSION,
        coverage: READ_ALL,
        records: [diff, full],
        changedFiles: ['src/ui.ts'],
        signals: { hasExec: true, dependencies: [] },
        ...input,
      })
    assert.equal(decide({}).mode, 'full')
    assert.match(decide({}).reason, /process execution/)
    assert.equal(decide({ signals: { hasExec: false, dependencies: [] } }).mode, 'diff')
  })

  it('runs a full audit again after a full audit that did not read all the code', () => {
    const full = {
      commit: 'c1',
      promptVersion: PROMPT_VERSION,
      coverage: READ_ALL,
      mode: 'full',
      status: 'pass',
      permissions: [],
      signals: { isNetworked: false, hosts: [], hasExec: false, dependencies: [] },
    }
    const decide = (coverage) =>
      decideAuditMode({
        commit: 'c2',
        promptVersion: PROMPT_VERSION,
        coverage: READ_ALL,
        records: [{ ...full, coverage }],
        changedFiles: ['src/ui.ts'],
      }).mode
    assert.equal(decide({ filesRead: 3, filesTotal: 4, charsRead: 900, charsTotal: 1000 }), 'full')
    assert.equal(decide({ filesRead: 4, filesTotal: 4, charsRead: 1000, charsTotal: 1000 }), 'diff')
  })

  it('runs a full audit when a build file or a binary file changed', () => {
    const full = {
      commit: 'c1',
      promptVersion: PROMPT_VERSION,
      coverage: READ_ALL,
      mode: 'full',
      status: 'pass',
      permissions: [],
      signals: { isNetworked: false, hosts: [], hasExec: false, dependencies: [] },
    }
    const decide = (changedFiles) =>
      decideAuditMode({
        commit: 'c2',
        promptVersion: PROMPT_VERSION,
        coverage: READ_ALL,
        records: [full],
        changedFiles,
        binaryFiles: ['assets/icon.webp'],
      }).mode
    assert.equal(decide(['frontend/src/view.ts']), 'diff')
    for (const file of [
      'go.sum',
      'package-lock.json',
      'vite.config.ts',
      'scripts/build.sh',
      'assets/icon.webp',
    ]) {
      assert.equal(decide([file]), 'full', file)
    }
  })

  it('runs a full audit once the changes since the full audit pass 30% of the plugin', () => {
    const full = {
      commit: 'c1',
      promptVersion: PROMPT_VERSION,
      coverage: READ_ALL,
      mode: 'full',
      status: 'pass',
      permissions: [],
      signals: { isNetworked: false, hosts: [], hasExec: false, dependencies: [] },
    }
    const decide = (changedShare) =>
      decideAuditMode({
        commit: 'c2',
        promptVersion: PROMPT_VERSION,
        coverage: READ_ALL,
        records: [full],
        changedFiles: ['src/ui.ts'],
        changedShare,
      }).mode
    assert.equal(decide(0.3), 'diff')
    assert.equal(decide(0.31), 'full')
  })

  it('escalates to full audit on permission, dependency manifest, or network changes', () => {
    const baseRecord = {
      commit: 'c1',
      promptVersion: PROMPT_VERSION,
      coverage: READ_ALL,
      mode: 'full',
      status: 'pass',
      permissions: [],
      signals: { isNetworked: false, hosts: [] },
    }

    const permEsc = decideAuditMode({
      commit: 'c2',
      promptVersion: PROMPT_VERSION,
      coverage: READ_ALL,
      records: [baseRecord],
      permissions: ['network'],
    })
    assert.equal(permEsc.mode, 'full')

    const depEsc = decideAuditMode({
      commit: 'c2',
      promptVersion: PROMPT_VERSION,
      coverage: READ_ALL,
      records: [baseRecord],
      changedFiles: ['backend/go.mod'],
    })
    assert.equal(depEsc.mode, 'full')

    const netEsc = decideAuditMode({
      commit: 'c2',
      promptVersion: PROMPT_VERSION,
      coverage: READ_ALL,
      records: [baseRecord],
      changedFiles: ['src/api.ts'],
      network: { isNetworked: true, hosts: ['api.example.com'] },
    })
    assert.equal(netEsc.mode, 'full')

    const normalDiff = decideAuditMode({
      commit: 'c2',
      promptVersion: PROMPT_VERSION,
      coverage: READ_ALL,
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
      coverage: READ_ALL,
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

  it('carries the full audit when no file changed, and runs a full one when files were only removed', () => {
    const finding = { rule: 'go-exec', file: 'run.go', line: 3, message: 'Runs a program.' }
    const full = {
      commit: 'c1',
      promptVersion: PROMPT_VERSION,
      coverage: READ_ALL,
      mode: 'full',
      status: 'pass',
      permissions: [],
      signals: { isNetworked: false, hosts: [], hasExec: false, dependencies: [] },
      findings: [{ ...finding, layer: 'static', severity: 'info', staticSeverity: 'warning' }],
    }
    const decide = (input) =>
      decideAuditMode({
        commit: 'c2',
        promptVersion: PROMPT_VERSION,
        records: [full],
        staticFindings: [{ ...finding, layer: 'static', severity: 'warning' }],
        files: ['run.go'],
        changedFiles: [],
        ...input,
      }).mode
    assert.equal(decide({}), 'carry')
    assert.equal(decide({ staticFindings: [] }), 'full')
    assert.equal(decide({ permissions: ['vault:read'] }), 'full')
    assert.equal(decide({ changedFiles: ['gone.ts'] }), 'full')
    assert.equal(decide({ changedFiles: ['gone.ts', 'run.go'] }), 'diff')
  })
})
