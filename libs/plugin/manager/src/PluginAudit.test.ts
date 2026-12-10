import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import PluginDetail from './PluginDetail.vue'
import { createManagedPlugins, type PluginAudit } from './plugins'
import { createMockAudit } from './testing/audits'
import { createMockListing, createMockPluginInfo } from './testing/listing'

const PASSED = createMockAudit('2.0.0', {
  auditedAt: '2026-12-05T10:00:00Z',
  summary: 'Reads books with `pdftotext` and opens no network connection.',
  charsRead: 3000,
  charsTotal: 4000,
  findings: [
    {
      severity: 'info',
      rule: 'go-exec',
      file: 'backend/adapter/open.go',
      line: 52,
      message: 'Runs a program.',
      explanation: 'It runs the `pdftotext` tool.',
    },
    {
      severity: 'info',
      rule: 'go-exec',
      file: 'backend/adapter/open.go',
      line: 60,
      message: 'Runs a program.',
      explanation: 'It runs the `pdftotext` tool.',
    },
  ],
})
const WARNED = createMockAudit('1.0.0', { auditedAt: '2026-11-20T08:00:00Z', status: 'warn' })

const managePdf = (version: string) => {
  const [plugin] = createManagedPlugins(
    [createMockPluginInfo('org.example.pdf', 'PDF Reader', { version })],
    [createMockListing('org.example.pdf', { version })],
    [],
  )
  if (!plugin) throw new Error('the plugin did not merge')
  return plugin
}

const openAudit = async (
  version: string,
  audits: readonly PluginAudit[],
  isAuditUnavailable = false,
) => {
  const wrapper = mount(PluginDetail, {
    props: {
      plugin: { ...managePdf(version), audits, isAuditUnavailable },
      isEnabled: true,
      dataFileCount: 0,
      problem: '',
      canInstall: false,
      hasSettings: false,
    },
  })
  const tab = wrapper.findAll('[role="tab"]').find((one) => one.text() === 'Code audit')
  await tab?.trigger('click')
  return wrapper.get('[role="tabpanel"]')
}

describe('the Code audit tab', () => {
  it('shows the result, the facts and the summary of the audit of the installed version', async () => {
    const panel = await openAudit('2.0.0', [PASSED, WARNED])

    expect(panel.get('.plugin-audit__status').text()).toBe('Passed')
    expect(panel.findAll('.plugin-audit__fact').map((one) => one.text())).toStrictEqual([
      'Version 2.0.0',
      'Dec 5, 2026',
      'Commit 4f0c2a9',
      'Reviewed by Example Model',
      'Read 75% of the code',
    ])
    expect(panel.get('.plugin-audit__summary').text()).toBe(
      'Reads books with pdftotext and opens no network connection.',
    )
    expect(panel.get('.plugin-audit__summary code').text()).toBe('pdftotext')
    expect(panel.find('.plugin-audit__other').exists()).toBe(false)
  })

  it('folds away the findings, grouped with their lines, and the earlier audits', async () => {
    const panel = await openAudit('2.0.0', [PASSED, WARNED])
    const [findings, earlier] = panel.findAll('details')

    expect(findings?.get('summary').text()).toBe('Findings (1)')
    expect(findings?.get('.plugin-audit-finding__severity').text()).toBe('Note')
    expect(findings?.get('.plugin-audit-finding__place').text()).toBe('open.go:52, 60')
    expect(findings?.get('.plugin-audit-finding__explanation').text()).toBe(
      'It runs the pdftotext tool.',
    )
    expect(earlier?.get('summary').text()).toBe('Earlier audits (1)')
    expect(earlier?.get('.plugin-audit-record').text()).toContain('v1.0.0')
    expect(earlier?.get('.plugin-audit-record').text()).toContain('Warning')
  })

  it('says the installed version is not audited yet and shows the latest audit', async () => {
    const panel = await openAudit('3.0.0', [PASSED, WARNED])

    expect(panel.get('.plugin-audit__other').text()).toBe(
      'Version 3.0.0 is not audited yet. The latest audit is of version 2.0.0.',
    )
    expect(panel.get('.plugin-audit__status').text()).toBe('Passed')
    expect(panel.findAll('.plugin-audit__fact')[0]?.text()).toBe('Version 2.0.0')
  })

  it('says no audit is recorded for a plugin the registry has not audited', async () => {
    const panel = await openAudit('1.0.0', [])

    expect(panel.text()).toBe('No automated code audit has been recorded for this plugin yet.')
    expect(panel.find('.plugin-audit__status').exists()).toBe(false)
  })

  it('says the audits could not be read where the core gave none', async () => {
    const panel = await openAudit('1.0.0', [], true)

    expect(panel.text()).toBe('The code audits of this plugin could not be read.')
  })

  it('leaves out the folds where the audit found nothing and has no earlier audit', async () => {
    const panel = await openAudit('1.0.0', [WARNED])

    expect(panel.get('.plugin-audit__status').text()).toBe('Warning')
    expect(panel.find('details').exists()).toBe(false)
  })
})
