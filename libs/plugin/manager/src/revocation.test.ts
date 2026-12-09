import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { Button, Menu, Switch } from '@numen/ui'
import PluginDetail from './PluginDetail.vue'
import PluginHeader from './PluginHeader.vue'
import PluginRow from './PluginRow.vue'
import { createManagedPlugins, type PluginRevocation } from './plugins'
import { createMockAudit } from './testing/audits'
import { createMockListing, createMockPluginInfo } from './testing/listing'

const LEAK = 'Sends opened books to a third-party server'

const pdfInfo = createMockPluginInfo('org.example.pdf', 'PDF Reader', { version: '1.0.0' })
const offeredPdf = createMockListing('org.example.pdf', {
  name: 'PDF Reader',
  version: '2.0.0',
  isAvailable: true,
})

const managePdf = (revocations: readonly PluginRevocation[], installed = true) => {
  const [plugin] = createManagedPlugins(installed ? [pdfInfo] : [], [offeredPdf], revocations)
  if (!plugin) throw new Error('the plugin did not merge')
  return plugin
}

describe('createManagedPlugins with revoked versions', () => {
  it('prefers the revocation of the exact version to one of every version', () => {
    const revocations: readonly PluginRevocation[] = [
      { id: 'org.example.pdf', version: '*', reason: 'Withdrawn by the author' },
      { id: 'org.example.pdf', version: '1.0.0', reason: LEAK },
    ]

    expect(managePdf(revocations).revocationReason).toBe(LEAK)
    expect(managePdf(revocations, false).revocationReason).toBe('Withdrawn by the author')
  })

  it('marks an installed 1.0.0 revoked when 1.0.0 is revoked and the catalog offers 2.0.0', () => {
    const plugin = managePdf([{ id: 'org.example.pdf', version: '1.0.0', reason: LEAK }])

    expect(plugin.version).toBe('1.0.0')
    expect(plugin.revocationReason).toBe(LEAK)
  })

  it('marks an installed 1.0.0 revoked when every version is revoked', () => {
    const plugin = managePdf([{ id: 'org.example.pdf', version: '*', reason: LEAK }])

    expect(plugin.revocationReason).toBe(LEAK)
  })

  it('does not mark an installed 1.0.0 revoked when only 2.0.0 is revoked', () => {
    const plugin = managePdf([{ id: 'org.example.pdf', version: '2.0.0', reason: LEAK }])

    expect(plugin.revocationReason).toBeNull()
  })

  it('checks a plugin on offer at the version the catalog offers', () => {
    const plugin = managePdf([{ id: 'org.example.pdf', version: '2.0.0', reason: LEAK }], false)

    expect(plugin.version).toBe('2.0.0')
    expect(plugin.revocationReason).toBe(LEAK)
  })

  it('takes the audit and the provenance only from a listing of the installed version', () => {
    const audited = {
      ...offeredPdf,
      auditStatus: 'fail' as const,
      provenance: { commit: '4f0c2a9', commitUrl: 'https://example.org/commit/4f0c2a9' },
    }
    const [other] = createManagedPlugins([pdfInfo], [audited], [])
    const [same] = createManagedPlugins([pdfInfo], [{ ...audited, version: '1.0.0' }], [])

    expect(other?.auditStatus).toBeNull()
    expect(other?.provenance).toBeNull()
    expect(same?.auditStatus).toBe('fail')
    expect(same?.provenance?.commit).toBe('4f0c2a9')
  })

  it('carries the audits of every version, whichever version is installed', () => {
    const audits = [createMockAudit('2.0.0'), createMockAudit('1.0.0', { status: 'warn' })]

    const [installed] = createManagedPlugins([pdfInfo], [{ ...offeredPdf, audits }], [])
    const [offered] = createManagedPlugins([], [{ ...offeredPdf, audits }], [])
    const [unaudited] = createManagedPlugins([pdfInfo], [offeredPdf], [])

    expect(installed?.audits).toStrictEqual(audits)
    expect(offered?.audits).toStrictEqual(audits)
    expect(unaudited?.audits).toStrictEqual([])
  })
})

describe('a revoked plugin in the plugin manager', () => {
  const revoked = managePdf([{ id: 'org.example.pdf', version: '1.0.0', reason: LEAK }])

  it('shows the Security alert mark with the reason', async () => {
    const wrapper = mount(PluginHeader, { props: { plugin: revoked }, attachTo: document.body })
    const alert = wrapper.get('.plugin-marks__item--alert')

    await alert.trigger('focus')

    expect(alert.attributes('aria-label')).toBe('Security alert')
    expect(document.body.textContent).toContain(`This version is revoked: ${LEAK}`)
    wrapper.unmount()
  })

  it('shows the reason on its page and locks its switch off', () => {
    const wrapper = mount(PluginDetail, {
      props: {
        plugin: revoked,
        isEnabled: true,
        dataFileCount: 0,
        problem: '',
        canInstall: false,
        hasSettings: false,
      },
    })

    expect(wrapper.get('[role="alert"]').text()).toBe(
      `Version 1.0.0 is revoked and cannot be enabled: ${LEAK}`,
    )
    const toggle = wrapper.getComponent(Switch)
    expect(toggle.props('modelValue')).toBe(false)
    expect(toggle.props('isDisabled')).toBe(true)
  })

  it('offers no install of a revoked version on offer', () => {
    const offered = managePdf([{ id: 'org.example.pdf', version: '2.0.0', reason: LEAK }], false)
    const wrapper = mount(PluginDetail, {
      props: {
        plugin: offered,
        isEnabled: false,
        dataFileCount: 0,
        problem: '',
        canInstall: true,
        hasSettings: false,
      },
    })

    expect(wrapper.findComponent(Button).exists()).toBe(false)
    expect(wrapper.get('[role="alert"]').text()).toContain(LEAK)
  })

  it('lists it disabled with no item to enable it', async () => {
    const wrapper = mount(PluginRow, { props: { plugin: revoked, isEnabled: true } })

    await wrapper.get('button').trigger('contextmenu', { clientX: 1, clientY: 2 })

    expect(wrapper.get('button').attributes('aria-label')).toBe('PDF Reader, Off')
    expect(wrapper.getComponent(Menu).props('items')).toStrictEqual([
      { id: 'configure', text: 'Settings' },
    ])
  })
})
