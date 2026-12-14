import { describe, expect, it } from 'vitest'
import { mount, type DOMWrapper } from '@vue/test-utils'
import PluginDetail from './PluginDetail.vue'
import { createManagedPlugins, type PluginAudit } from './plugins'
import { createMockAudit } from './testing/audits'
import { createMockListing, createMockPluginInfo } from './testing/listing'

type Wrapper = Omit<DOMWrapper<Element>, 'exists'>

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

const getIsland = (panel: Wrapper, title: string): Wrapper => {
  const island = panel.findAll('section').find((one) => one.get('h3').text() === title)
  if (!island) throw new Error(`no island "${title}"`)
  return island
}

const getAside = (island: Wrapper): string =>
  island.get('header').text().replace(island.get('h3').text(), '').trim()

describe('the Code audit tab', () => {
  it('shows the result of the audit of the installed version in the header and its facts as rows', async () => {
    const panel = await openAudit('2.0.0', [PASSED, WARNED])
    const latest = getIsland(panel, 'Latest audit')

    expect(getAside(latest)).toBe('Passed')
    expect(
      latest.findAll('dt').map((one, index) => [one.text(), latest.findAll('dd')[index]?.text()]),
    ).toStrictEqual([
      ['Version', '2.0.0'],
      ['Audited', 'Dec 5, 2026'],
      ['Commit', '4f0c2a9'],
      ['Reviewed by', 'Example Model'],
      ['Code read', '75%'],
    ])
    expect(panel.find('.plugin-audit__other').exists()).toBe(false)
  })

  it('leaves out the rows of the facts the audit does not know', async () => {
    const panel = await openAudit('1.0.0', [
      createMockAudit('1.0.0', { commit: '', reviewer: '', charsRead: 0, charsTotal: 0 }),
    ])

    expect(getIsland(panel, 'Latest audit').findAll('dt').map((one) => one.text())).toStrictEqual([
      'Version',
      'Audited',
    ])
  })

  it('shows the summary with its code marked', async () => {
    const summary = getIsland(await openAudit('2.0.0', [PASSED, WARNED]), 'Summary')

    expect(summary.get('p').text()).toBe(
      'Reads books with pdftotext and opens no network connection.',
    )
    expect(summary.get('p code').text()).toBe('pdftotext')
  })

  it('lists the findings, grouped with their lines, with their count in the header', async () => {
    const findings = getIsland(await openAudit('2.0.0', [PASSED, WARNED]), 'Findings')
    const [row] = findings.findAll('li')

    expect(getAside(findings)).toBe('1')
    expect(row?.get('.settings-badge').text()).toBe('Note')
    expect(row?.findAll('code').map((one) => one.text())).toContain('open.go:52, 60')
    expect(row?.text()).toContain('It runs the pdftotext tool.')
  })

  it('lists the audit of each earlier version with its day, commit, result and findings', async () => {
    const earlier = getIsland(await openAudit('2.0.0', [PASSED, WARNED]), 'Audits of earlier versions')
    const [row, ...rest] = earlier.findAll('li')

    expect(getAside(earlier)).toBe('1')
    expect(rest).toHaveLength(0)
    expect(row?.get('time').text()).toBe('Nov 20, 2026')
    expect(row?.get('code').text()).toBe('4f0c2a9')
    expect(row?.findAll('span, strong').map((one) => one.text())).toContain('v1.0.0')
    expect(row?.get('strong').text()).toBe('Warning')
    expect(row?.text()).toContain('No findings')
  })

  it('opens nothing: no group is folded away', async () => {
    const panel = await openAudit('2.0.0', [PASSED, WARNED])

    expect(panel.find('details').exists()).toBe(false)
  })

  it('says the installed version is not audited yet and shows the latest audit', async () => {
    const panel = await openAudit('3.0.0', [PASSED, WARNED])

    expect(panel.get('.plugin-audit__other').text()).toBe(
      'Version 3.0.0 is not audited yet. The latest audit is of version 2.0.0.',
    )
    const latest = getIsland(panel, 'Latest audit')
    expect(getAside(latest)).toBe('Passed')
    expect(latest.get('dd').text()).toBe('2.0.0')
  })

  it('says no audit is recorded for a plugin the registry has not audited', async () => {
    const panel = await openAudit('1.0.0', [])

    expect(panel.text()).toBe('No automated code audit has been recorded for this plugin yet.')
    expect(panel.find('section').exists()).toBe(false)
  })

  it('says the audits could not be read where the core gave none', async () => {
    const panel = await openAudit('1.0.0', [], true)

    expect(panel.text()).toBe('The code audits of this plugin could not be read.')
  })

  it('leaves out the findings and the earlier versions where the audit has neither', async () => {
    const panel = await openAudit('1.0.0', [WARNED])

    expect(getAside(getIsland(panel, 'Latest audit'))).toBe('Warning')
    expect(panel.findAll('h3').map((one) => one.text())).toStrictEqual([
      'Latest audit',
      'Summary',
    ])
  })
})
