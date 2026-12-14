import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import PluginDetail from './PluginDetail.vue'
import { createManagedPlugins, type PluginAudit } from './plugins'
import type { PluginReport } from './report'
import { createMockAudit } from './testing/audits'
import { createMockListing, createMockPluginInfo } from './testing/listing'
import { createMockReport } from './testing/report'

const manageSync = (isInstalled: boolean) => {
  const [plugin] = createManagedPlugins(
    isInstalled
      ? [createMockPluginInfo('org.example.sync', 'Sync', { version: '2026.12.10' })]
      : [],
    [createMockListing('org.example.sync', { version: '2026.12.11', isAvailable: true })],
    [],
  )
  if (!plugin) throw new Error('the plugin did not merge')
  return plugin
}

const drawPage = (
  report: PluginReport | null,
  audits: readonly PluginAudit[] = [],
  isInstalled = true,
) =>
  mount(PluginDetail, {
    props: {
      plugin: { ...manageSync(isInstalled), report, audits },
      isEnabled: true,
      dataFileCount: 0,
      problem: '',
      canInstall: false,
      hasSettings: false,
    },
  })

const openVersions = async (
  report: PluginReport,
  audits: readonly PluginAudit[] = [],
  isInstalled = true,
) => {
  const wrapper = drawPage(report, audits, isInstalled)
  const tab = wrapper.findAll('[role="tab"]').find((one) => one.text() === 'Version history')
  if (!tab) throw new Error('no Version history tab')
  await tab.trigger('click')
  return wrapper.get('[role="tabpanel"]')
}

describe('the Version history tab', () => {
  it('is the last tab where the registry lists releases of the plugin', () => {
    const tabs = drawPage(createMockReport())
      .findAll('[role="tab"]')
      .map((one) => one.text())

    expect(tabs.at(-1)).toBe('Version history')
  })

  it('is left out where the registry lists no release', () => {
    const tabs = drawPage(createMockReport({ releases: [] }))
      .findAll('[role="tab"]')
      .map((one) => one.text())

    expect(tabs).not.toContain('Version history')
  })

  it('shows each version with its day, newest first, and marks the installed one', async () => {
    const panel = await openVersions(createMockReport())

    expect(panel.findAll('.island-card__title').map((one) => one.text())).toStrictEqual([
      '2026.12.11',
      '2026.12.10 · Installed',
    ])
    expect(panel.findAll('.island-card__aside').map((one) => one.text())).toStrictEqual([
      'Dec 10, 2026',
      'Dec 4, 2026',
    ])
  })

  it('marks no version installed on the page of a plugin that is not installed', async () => {
    const panel = await openVersions(createMockReport(), [], false)

    expect(panel.text()).not.toContain('Installed')
  })

  it('shows the first three changes and the rest behind a button', async () => {
    const panel = await openVersions(createMockReport())
    const [newest] = panel.findAll('.island-card')

    expect(newest?.findAll('li').map((one) => one.text())).toStrictEqual([
      'read and hash each byte of a big upload once (#3902)',
      'tell the person when an error stops the sync',
      'list the cloud vaults every 15 seconds while the store drives the view',
    ])
    const more = newest?.get('button')
    expect(more?.text()).toBe('2 more changes')

    await more?.trigger('click')

    expect(newest?.findAll('li')).toHaveLength(5)
    expect(newest?.find('button').exists()).toBe(false)
  })

  it('shows the notes of a release its author wrote instead of changes', async () => {
    const report = createMockReport({
      releases: [
        { version: '1.0.0', date: '2026-11-01T00:00:00Z', changes: [], notes: 'Shares a folder.' },
      ],
    })

    const panel = await openVersions(report)

    expect(panel.get('.plugin-release__notes').text()).toBe('Shares a folder.')
    expect(panel.find('li').exists()).toBe(false)
  })

  it('shows the code audit of a version that has one and no audit row where it has none', async () => {
    const audit = createMockAudit('2026.12.11', {
      auditedAt: '2026-12-12T06:45:27.560Z',
      commit: 'e549fca909eed954b25e29fbb892401e01f6b10a',
      findings: [
        { severity: 'info', rule: 'r', file: 'a.go', line: 1, message: 'm', explanation: '' },
        { severity: 'info', rule: 'r', file: 'b.go', line: 2, message: 'm', explanation: '' },
        { severity: 'info', rule: 'r', file: 'c.go', line: 3, message: 'm', explanation: '' },
      ],
    })

    const panel = await openVersions(createMockReport(), [audit])
    const [newest, older] = panel.findAll('.island-card')

    const auditRow = newest?.get('.plugin-release-audit')
    expect(auditRow?.get('.plugin-release-audit__text').text()).toBe('Code audit')
    expect(auditRow?.get('.plugin-release-audit__note').text().replace(/\s+/g, ' ')).toBe(
      'Dec 12, 2026 · e549fca',
    )
    expect(auditRow?.get('.plugin-release-audit__result').text()).toBe('Passed · 3 findings')
    expect(older?.find('.plugin-release-audit').exists()).toBe(false)
  })
})
