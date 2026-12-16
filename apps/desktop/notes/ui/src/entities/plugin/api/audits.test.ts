import { describe, expect, it } from 'vitest'
import { asValue } from '@numen/result'
import { createAnsweredClients } from '@/testing/coreAnswers'
import { createAuditReader } from './audits'

const AUDIT = {
  version: '2.0.0',
  commit: '4f0c2a9',
  auditedAt: '2026-12-05T10:00:00Z',
  status: 'warn',
  reviewer: 'Example Model',
  summary: 'Sends book titles to a server.',
  charsRead: 3000n,
  charsTotal: 4000n,
  findings: [
    {
      severity: 'warning',
      rule: 'network',
      file: 'backend/send.go',
      line: 12,
      message: 'Posts titles.',
      explanation: 'The address is fixed.',
    },
    {
      severity: 'unknown',
      rule: '',
      file: 'manifest.json',
      line: 0,
      message: 'Asks to read the vault.',
      explanation: '',
    },
  ],
}

const createReader = (answer: (request: { id: string }) => object) =>
  createAuditReader(
    createAnsweredClients({ pluginCatalog: { listCatalogAudits: answer } }).pluginCatalog,
  )

describe('createAuditReader', () => {
  it('returns the audits of the plugin and leaves out an audit of an unknown result', async () => {
    const asked: string[] = []
    const read = createReader((request) => {
      asked.push(request.id)
      return {
        audits: [AUDIT, { ...AUDIT, version: '1.0.0', status: 'skipped', findings: [] }],
      }
    })

    const audits = await read('org.example.pdf')

    expect(asked).toStrictEqual(['org.example.pdf'])
    expect(audits).toStrictEqual(
      asValue([
        {
          version: '2.0.0',
          commit: '4f0c2a9',
          auditedAt: '2026-12-05T10:00:00Z',
          status: 'warn',
          reviewer: 'Example Model',
          summary: 'Sends book titles to a server.',
          charsRead: 3000,
          charsTotal: 4000,
          findings: [
            {
              severity: 'warning',
              rule: 'network',
              file: 'backend/send.go',
              line: 12,
              message: 'Posts titles.',
              explanation: 'The address is fixed.',
            },
            {
              severity: 'info',
              rule: '',
              file: 'manifest.json',
              line: null,
              message: 'Asks to read the vault.',
              explanation: '',
            },
          ],
        },
      ]),
    )
  })

  it('returns a failure, not an empty list, where the core cannot answer', async () => {
    const read = createReader(() => {
      throw new Error('the core is closed')
    })

    const answer = await read('org.example.pdf')

    expect(answer.ok).toBe(false)
  })
})
