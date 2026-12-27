/**
 * What `findPluginCommandMismatches` finds between the manifest of a plugin and its handlers.
 */
import assert from 'node:assert/strict'
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import test from 'node:test'
import { findPluginCommandMismatches } from './registrations.mjs'

const withPluginsFixture = (setup, verify) => {
  const root = mkdtempSync(join(tmpdir(), 'plugin-commands-'))
  try {
    setup(root)
    verify(root)
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
}

const writePluginFixture = (root, name, { manifest, frontend, backend }) => {
  const dir = join(root, name)
  mkdirSync(dir, { recursive: true })
  writeFileSync(
    join(dir, 'manifest.json'),
    JSON.stringify({
      id: `md.numen.${name.replaceAll('-', '.')}`,
      name,
      version: '2026.11.1',
      targets: ['desktop.notes'],
      ...manifest,
    }),
  )
  if (frontend) {
    mkdirSync(join(dir, 'frontend'), { recursive: true })
    for (const [file, text] of Object.entries(frontend)) {
      writeFileSync(join(dir, 'frontend', file), text)
    }
  }
  if (backend) {
    mkdirSync(join(dir, 'backend'), { recursive: true })
    for (const [file, text] of Object.entries(backend)) {
      writeFileSync(join(dir, 'backend', file), text)
    }
  }
}

test('findPluginCommandMismatches reports a declared command with no handler', () =>
  withPluginsFixture(
    (root) => {
      writePluginFixture(root, 'views-sample', {
        manifest: {
          frontend: { entrypoint: 'dist/index.js' },
          contributes: {
            commands: [
              { id: 'sample.open', title: 'Open sample', icon: 'file' },
              { id: 'sample.close', title: 'Close sample', icon: 'x' },
            ],
          },
        },
        frontend: {
          'index.ts': "context.register.addCommand({ id: 'sample.open', handler: () => undefined })\n",
        },
      })
    },
    (root) => {
      assert.deepEqual(findPluginCommandMismatches(root), [
        'views-sample: command "sample.close" is declared in manifest.contributes.commands, missing handler in code',
      ])
    },
  ))

test('findPluginCommandMismatches reports a declared shared handler with no handler in code', () =>
  withPluginsFixture(
    (root) => {
      writePluginFixture(root, 'engines-sample', {
        manifest: {
          backend: { entrypoint: 'bin/engines-sample' },
          contributes: {
            handlers: [{ command: 'app:file.createText', title: 'Extract text' }],
          },
        },
        backend: {
          'server.go': 'package service\nfunc newCommands() {}\n',
        },
      })
    },
    (root) => {
      assert.deepEqual(findPluginCommandMismatches(root), [
        'engines-sample: handler "app:file.createText" is declared in manifest.contributes.handlers, missing handler in code',
      ])
    },
  ))

test('findPluginCommandMismatches reports a frontend command registration missing from the manifest', () =>
  withPluginsFixture(
    (root) => {
      writePluginFixture(root, 'views-sample', {
        manifest: {
          frontend: { entrypoint: 'dist/index.js' },
          contributes: {
            commands: [{ id: 'sample.open', title: 'Open sample', icon: 'file' }],
          },
        },
        frontend: {
          'index.ts': [
            "context.register.addCommand({ id: 'sample.open', handler: () => undefined })",
            "context.register.addCommand({ id: 'sample.typo', handler: () => undefined })",
          ].join('\n'),
        },
      })
    },
    (root) => {
      const mismatches = findPluginCommandMismatches(root)
      assert.equal(mismatches.length, 1)
      assert.match(
        mismatches[0],
        /^views-sample: command "sample\.typo" is registered in frontend \(.+\), missing from manifest$/,
      )
    },
  ))

test('findPluginCommandMismatches reports a backend command registration missing from the manifest', () =>
  withPluginsFixture(
    (root) => {
      writePluginFixture(root, 'tools-sample', {
        manifest: {
          backend: { entrypoint: 'bin/tools-sample' },
          contributes: {
            commands: [{ id: 'sample.run', title: 'Run sample', icon: 'play' }],
          },
        },
        backend: {
          'commands.go': [
            'package service',
            'import "github.com/jiva-studio/numen/libs/plugin/sdk-go/command"',
            'func newCommands() *command.Registry {',
            '\tcommands := command.New()',
            '\t_ = commands.Add("sample.run", nil)',
            '\t_ = commands.AddWithItems("sample.extra", nil, nil)',
            '\treturn commands',
            '}',
          ].join('\n'),
        },
      })
    },
    (root) => {
      const mismatches = findPluginCommandMismatches(root)
      assert.equal(mismatches.length, 1)
      assert.match(
        mismatches[0],
        /^tools-sample: command "sample\.extra" is registered in backend \(.+\), missing from manifest$/,
      )
    },
  ))
