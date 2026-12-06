import assert from 'node:assert/strict'
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { describe, it } from 'node:test'
import { execTool } from '../shared/tools.mjs'
import { auditPlugins } from './audit.mjs'
import { PROMPT_VERSION } from './llm/prompt.mjs'

const PROMPT = { systemPrompt: 'audit', promptVersion: PROMPT_VERSION }

const writeRepository = (root) => {
  const write = (path, text) => {
    mkdirSync(join(root, path, '..'), { recursive: true })
    writeFileSync(join(root, path), text)
  }
  write(
    'plugins/demo/manifest.json',
    JSON.stringify({
      id: 'org.example.demo',
      name: 'Demo',
      version: '2.0.0',
      targets: ['desktop.editor'],
      permissions: ['vault:read'],
    }),
  )
  write(
    'plugins/demo/frontend/api.ts',
    "export const load = () => fetch('https://api.numen.md/notes')\n",
  )
  write('plugins/broken/manifest.json', '{ not json')
  const git = (args) =>
    execTool('git', ['-c', 'user.name=Test', '-c', 'user.email=test@example.org', ...args], {
      cwd: root,
      encoding: 'utf8',
    })
  git(['init', '--quiet'])
  git(['add', '-A'])
  git(['commit', '--quiet', '-m', 'init'])
}

const createRecord = (index) => ({
  version: '1.0.0',
  commit: `old-${index}`,
  auditedAt: '2026-11-01T00:00:00Z',
  status: 'pass',
  mode: 'full',
  promptVersion: PROMPT_VERSION,
  model: null,
  summary: 'No issues.',
  findings: [],
  signals: { isNetworked: false, hosts: [], hasExec: false, dependencies: [] },
  permissions: [],
})

const readJson = (file) => JSON.parse(readFileSync(file, 'utf8'))

describe('plugin audit run', () => {
  it('keeps the whole published history and reads the plugin from the checkout', async () => {
    const root = mkdtempSync(join(tmpdir(), 'plugin-audit-run-'))
    try {
      writeRepository(root)
      const catalogDir = join(root, 'published')
      const published = Array.from({ length: 25 }, (_, index) => createRecord(index))
      mkdirSync(join(catalogDir, 'org.example.demo'), { recursive: true })
      writeFileSync(
        join(catalogDir, 'org.example.demo', 'audit.json'),
        JSON.stringify({ pluginId: 'org.example.demo', records: published }),
      )
      const outDir = join(root, 'out')

      const { updatedPlugins, failedPlugins } = await auditPlugins({
        root,
        outDir,
        catalogDir,
        promptConfig: PROMPT,
      })

      assert.deepEqual(updatedPlugins, ['org.example.demo'])
      assert.deepEqual(failedPlugins, ['broken'])
      const history = readJson(join(outDir, 'catalog', 'org.example.demo', 'audit.json'))
      assert.equal(history.records.length, 26)
      assert.deepEqual(history.records.slice(1), published)
      const [record] = history.records
      assert.equal(record.version, '2.0.0')
      assert.deepEqual(record.permissions, ['vault:read'])
      assert.equal(record.signals.isNetworked, true)
      assert.deepEqual(record.signals.hosts, ['api.numen.md'])
      const index = readJson(join(outDir, 'registry', 'audits.json'))
      assert.equal(index.plugins['org.example.demo'].version, '2.0.0')
    } finally {
      rmSync(root, { recursive: true, force: true })
    }
  })

  it('takes no history from the summary index', async () => {
    const root = mkdtempSync(join(tmpdir(), 'plugin-audit-run-'))
    try {
      writeRepository(root)
      const outDir = join(root, 'out')
      await auditPlugins({
        root,
        outDir,
        existingAudits: { plugins: { 'org.example.demo': { records: [createRecord(0)] } } },
        catalogDir: join(root, 'published'),
        promptConfig: PROMPT,
      })
      const history = readJson(join(outDir, 'catalog', 'org.example.demo', 'audit.json'))
      assert.equal(history.records.length, 1)
      assert.equal(history.records[0].mode, 'full')
    } finally {
      rmSync(root, { recursive: true, force: true })
    }
  })

  it('writes the index and leaves no record for a plugin whose audit throws', async () => {
    const root = mkdtempSync(join(tmpdir(), 'plugin-audit-run-'))
    try {
      writeRepository(root)
      const outDir = join(root, 'out')
      const provider = {
        kind: 'http',
        model: 'test-model',
        complete: async () => {
          throw new Error('LLM request failed with HTTP 500')
        },
      }
      const { updatedPlugins, failedPlugins } = await auditPlugins({
        root,
        outDir,
        provider,
        promptConfig: PROMPT,
      })
      assert.deepEqual(updatedPlugins, [])
      assert.deepEqual(failedPlugins, ['broken', 'org.example.demo'])
      assert.equal(existsSync(join(outDir, 'catalog', 'org.example.demo', 'audit.json')), false)
      assert.equal(existsSync(join(outDir, 'registry', 'audits.json')), true)
    } finally {
      rmSync(root, { recursive: true, force: true })
    }
  })
})
