import { describe, expect, it } from 'vitest'
import { asValue } from '@numen/result'
import { createAnsweredClients } from '@/testing/coreAnswers'
import { createReportReader } from './report'

const REPORT = {
  releases: [
    {
      version: '2026.12.11',
      date: '2026-12-10T04:57:21+01:00',
      changes: ['tell the person when an error stops the sync'],
      notes: '',
    },
  ],
  checks: [
    { id: 'license', status: 'pass', detail: 'AGPL-3.0' },
    { id: 'future', status: 'unknown', detail: 'A check of a later registry.' },
  ],
  quality: {
    isReportedByAuthor: false,
    targets: [
      { kind: 'go', mutationScore: 82.2, coverage: 72.6 },
      { kind: '', coverage: 93 },
      { kind: 'rust', mutationScore: 50, coverage: 50 },
    ],
    goTests: 1980,
    typescriptTests: 584,
    stories: 70,
  },
  dependencies: {
    packages: [{ ecosystem: 'npm', name: '@lucide/vue', version: '1.83.0', license: '' }],
    indirectGo: 5,
    indirectNpm: 0,
    vulnerabilities: [
      {
        id: 'GO-2026-7051',
        url: 'https://osv.dev/vulnerability/GO-2026-7051',
        summary: 'Excessive CPU consumption',
        ecosystem: 'Go',
        name: 'golang.org/x/net',
        version: '0.62.0',
      },
    ],
  },
  downloads: [
    {
      id: 'onnxruntime',
      kind: 'runtime',
      version: '1.23.0',
      platforms: [
        { platform: 'linux/amd64', size: 8257032n, sha256: 'b6de' },
        { platform: 'darwin/arm64', sha256: '8182' },
      ],
    },
  ],
  artifacts: [
    {
      name: 'sync.zip',
      platform: 'linux',
      arch: 'amd64',
      size: 2048n,
      sha256: 'a1b2',
      url: 'https://dl.example.org/sync.zip',
    },
  ],
}

const createReader = (answer: (request: { id: string }) => object) =>
  createReportReader(
    createAnsweredClients({ pluginCatalog: { getCatalogReport: answer } }).pluginCatalog,
  )

describe('createReportReader', () => {
  it('returns the report of the plugin and leaves out what this window does not know', async () => {
    const asked: string[] = []
    const read = createReader((request) => {
      asked.push(request.id)
      return { report: REPORT }
    })

    const answer = await read('org.example.sync')

    expect(asked).toStrictEqual(['org.example.sync'])
    expect(answer).toStrictEqual(
      asValue({
        releases: [
          {
            version: '2026.12.11',
            date: '2026-12-10T04:57:21+01:00',
            changes: ['tell the person when an error stops the sync'],
            notes: '',
          },
        ],
        checks: [{ id: 'license', status: 'pass', detail: 'AGPL-3.0' }],
        quality: {
          isReportedByAuthor: false,
          targets: [
            { kind: 'go', mutationScore: 82.2, coverage: 72.6 },
            { kind: 'all', mutationScore: null, coverage: 93 },
          ],
          goTests: 1980,
          typescriptTests: 584,
          stories: 70,
        },
        dependencies: {
          packages: [{ ecosystem: 'npm', name: '@lucide/vue', version: '1.83.0', license: '' }],
          indirectGo: 5,
          indirectNpm: 0,
          vulnerabilities: [
            {
              id: 'GO-2026-7051',
              url: 'https://osv.dev/vulnerability/GO-2026-7051',
              summary: 'Excessive CPU consumption',
              ecosystem: 'Go',
              name: 'golang.org/x/net',
              version: '0.62.0',
            },
          ],
        },
        downloads: [
          {
            id: 'onnxruntime',
            kind: 'runtime',
            version: '1.23.0',
            platforms: [
              { platform: 'linux/amd64', size: 8257032, sha256: 'b6de' },
              { platform: 'darwin/arm64', size: null, sha256: '8182' },
            ],
          },
        ],
        artifacts: [
          {
            name: 'sync.zip',
            platform: 'linux',
            arch: 'amd64',
            size: 2048,
            sha256: 'a1b2',
            url: 'https://dl.example.org/sync.zip',
          },
        ],
      }),
    )
  })

  it('returns no quality and no dependencies where the registry measured and read none', async () => {
    const read = createReader(() => ({ report: { releases: [], checks: [] } }))

    const answer = await read('org.example.notes')

    expect(answer.ok && answer.value.quality).toBeNull()
    expect(answer.ok && answer.value.dependencies).toBeNull()
  })

  it('returns a failure, not an empty report, where the core cannot answer', async () => {
    const read = createReader(() => {
      throw new Error('the core is closed')
    })

    const answer = await read('org.example.sync')

    expect(answer.ok).toBe(false)
  })
})
