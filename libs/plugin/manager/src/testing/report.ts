import type { PluginReport } from '../report'

/**
 * A report as the registry publishes it of a sync plugin of two languages: releases, checks of every
 * status, the quality of Go and TypeScript, dependencies of both ecosystems, a download and a release
 * file, with what a test cares about over it.
 */
export function createMockReport(overrides: Partial<PluginReport> = {}): PluginReport {
  return {
    releases: [
      {
        version: '2026.12.11',
        date: '2026-12-10T04:57:21+01:00',
        changes: [
          'read and hash each byte of a big upload once (#3902)',
          'tell the person when an error stops the sync',
          'list the cloud vaults every 15 seconds while the store drives the view',
          'keep a downloaded large file when the vault refuses to place it (#3858)',
          'send the other files when one file cannot be read (#3872)',
        ],
        notes: '',
      },
      {
        version: '2026.12.10',
        date: '2026-12-04T23:45:34+01:00',
        changes: ['seal and open notes with one zstd encoder and decoder (#3887)'],
        notes: '',
      },
    ],
    checks: [
      { id: 'manifest', status: 'pass', detail: 'The manifest matches the schema.' },
      { id: 'license', status: 'pass', detail: 'AGPL-3.0' },
      {
        id: 'attestation',
        status: 'pass',
        detail: '19 release artifacts with verified provenance.',
      },
      { id: 'tests', status: 'pass', detail: 'Passed' },
      {
        id: 'stories',
        status: 'warn',
        detail:
          '34 of 43 components have no story: DeleteCloudDataDialog.vue, GivenShareItem.vue and 32 more.',
      },
      {
        id: 'network',
        status: 'info',
        detail:
          'Yes, read from the code and the manifest.\nHosts in the code: docs.numen.md, numen.md.',
      },
      { id: 'vulnerabilities', status: 'pass', detail: 'No known vulnerabilities.' },
    ],
    quality: {
      isReportedByAuthor: false,
      targets: [
        { kind: 'go', mutationScore: 82.2, coverage: 72.6 },
        { kind: 'ts', mutationScore: 90.9, coverage: 93 },
      ],
      goTests: 1980,
      typescriptTests: 584,
      stories: 70,
    },
    dependencies: {
      packages: [
        {
          ecosystem: 'go',
          name: 'golang.org/x/crypto',
          version: 'v0.59.0',
          license: 'BSD-3-Clause',
        },
        { ecosystem: 'go', name: 'golang.org/x/text', version: 'v0.44.0', license: 'BSD-3-Clause' },
        { ecosystem: 'npm', name: '@lucide/vue', version: '1.83.0', license: 'ISC' },
      ],
      indirectGo: 5,
      indirectNpm: 0,
      vulnerabilities: [],
    },
    downloads: [
      {
        id: 'onnxruntime',
        kind: 'runtime',
        version: '1.23.0',
        platforms: [
          { platform: 'linux/amd64', size: 8257032, sha256: 'b6deea7f2e22c10c' },
          { platform: 'darwin/arm64', size: null, sha256: '8182db0ebb5caa21' },
        ],
      },
    ],
    artifacts: [
      {
        name: 'sync-linux-amd64.zip',
        platform: 'linux',
        arch: 'amd64',
        size: 10485760,
        sha256: 'a1b2c3d4',
        url: 'https://dl.example.org/sync-linux-amd64.zip',
      },
    ],
    ...overrides,
  }
}
