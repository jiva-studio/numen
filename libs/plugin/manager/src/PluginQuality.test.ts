import { describe, expect, it } from 'vitest'
import { mount, type DOMWrapper } from '@vue/test-utils'
import PluginDetail from './PluginDetail.vue'
import { createManagedPlugins, type PluginProvenance } from './plugins'
import type { PluginReport } from './report'
import { createMockListing, createMockPluginInfo } from './testing/listing'
import { createMockReport } from './testing/report'

const PROVENANCE: PluginProvenance = {
  commit: 'c2104695f015b47a0a95809e46f277df98bb7d79',
  commitUrl: 'https://github.com/example/sync/tree/c2104695f015b47a0a95809e46f277df98bb7d79',
  runUrl: 'https://github.com/example/sync/actions/runs/49176923994',
}

const manageSync = () => {
  const [plugin] = createManagedPlugins(
    [createMockPluginInfo('org.example.sync', 'Sync', { version: '2026.12.11' })],
    [createMockListing('org.example.sync', { version: '2026.12.11' })],
    [],
  )
  if (!plugin) throw new Error('the plugin did not merge')
  return plugin
}

const drawPage = (report: PluginReport | null, provenance: PluginProvenance | null = null) =>
  mount(PluginDetail, {
    props: {
      plugin: { ...manageSync(), report, provenance },
      isEnabled: true,
      dataFileCount: 0,
      problem: '',
      canInstall: false,
      hasSettings: false,
    },
  })

const openQuality = async (report: PluginReport, provenance: PluginProvenance | null = null) => {
  const wrapper = drawPage(report, provenance)
  const tab = wrapper.findAll('[role="tab"]').find((one) => one.text() === 'Quality')
  if (!tab) throw new Error('no Quality tab')
  await tab.trigger('click')
  return wrapper.get('[role="tabpanel"]')
}

const findIsland = (panel: Pick<DOMWrapper<Element>, 'findAll'>, title: string) =>
  panel.findAll('.island-card').find((one) => one.get('.island-card__title').text() === title)

const getRowTexts = (island: DOMWrapper<Element> | undefined) =>
  (island?.findAll('li') ?? []).map((row) =>
    row.findAll(':scope > *').map((cell) => cell.text().replace(/\s+/g, ' ')),
  )

describe('the Quality tab', () => {
  it('follows Contributes where the registry reports on the plugin', () => {
    const tabs = drawPage(createMockReport())
      .findAll('[role="tab"]')
      .map((one) => one.text())

    expect(tabs).toStrictEqual(['About', 'Contributes', 'Quality', 'Code audit'])
  })

  it.each([
    ['no report', null],
    [
      'a report of releases alone',
      createMockReport({ checks: [], quality: null, dependencies: null }),
    ],
  ])('is left out for %s', (_, report) => {
    const tabs = drawPage(report)
      .findAll('[role="tab"]')
      .map((one) => one.text())

    expect(tabs).not.toContain('Quality')
  })

  it('lists each check with its status, its name and its detail, and counts them in the header', async () => {
    const checks = findIsland(await openQuality(createMockReport()), 'Checks')

    expect(checks?.get('.island-card__aside').text()).toBe('5 passed · 1 warning')
    expect(getRowTexts(checks).slice(0, 2)).toStrictEqual([
      ['Passed', 'Manifest', 'The manifest matches the schema.'],
      ['Passed', 'License', 'AGPL-3.0'],
    ])
    const network = checks?.findAll('li').find((row) => row.text().includes('Network requests'))
    expect(network?.get('.plugin-check-row__status').text()).toBe('Info')
    expect(
      network?.findAll('.plugin-check-row__detail > span').map((one) => one.text()),
    ).toStrictEqual([
      'Yes, read from the code and the manifest.',
      'Hosts in the code: docs.numen.md, numen.md.',
    ])
  })

  it('counts the failed checks in the header where any failed', async () => {
    const report = createMockReport({
      checks: [
        { id: 'license', status: 'fail', detail: 'No license.' },
        { id: 'tests', status: 'pass', detail: 'Passed' },
      ],
    })

    const checks = findIsland(await openQuality(report), 'Checks')

    expect(checks?.get('.island-card__aside').text()).toBe('1 passed · 0 warnings · 1 failed')
  })

  it('shows the source commit and the build log on a passed build provenance', async () => {
    const checks = findIsland(await openQuality(createMockReport(), PROVENANCE), 'Checks')
    const provenance = checks?.get('.plugin-check-row__provenance')

    expect(provenance?.text()).toContain('Source commit')
    expect(provenance?.get('code').text()).toBe('c210469')
    expect(provenance?.get('a').text()).toBe('Build log')
    expect(provenance?.get('a').attributes('href')).toBe(PROVENANCE.runUrl)
  })

  it('shows no source commit where the registry publishes no provenance of the version', async () => {
    const checks = findIsland(await openQuality(createMockReport()), 'Checks')

    expect(checks?.find('.plugin-check-row__provenance').exists()).toBe(false)
  })

  it('sets the tests, the mutation score, the coverage and the stories of Go and TypeScript side by side', async () => {
    const tests = findIsland(await openQuality(createMockReport()), 'Tests')

    expect(tests?.findAll('thead th').map((one) => one.text())).toStrictEqual(['Go', 'TypeScript'])
    expect(
      tests?.findAll('tbody tr').map((row) => row.findAll('th, td').map((cell) => cell.text())),
    ).toStrictEqual([
      ['Tests', '1980', '584'],
      ['Mutation score', '82.2%', '90.9%'],
      ['Coverage', '72.6%', '93%'],
      ['Stories', '', '70'],
    ])
    expect(tests?.find('.island-card__aside').exists()).toBe(false)
  })

  it('puts the measures of a Go plugin measured as a whole under Go and leaves TypeScript blank', async () => {
    const report = createMockReport({
      quality: {
        isReportedByAuthor: true,
        targets: [{ kind: 'all', mutationScore: 89.45, coverage: null }],
        goTests: 129,
        typescriptTests: 0,
        stories: 0,
      },
    })

    const tests = findIsland(await openQuality(report), 'Tests')

    expect(
      tests?.findAll('tbody tr').map((row) => row.findAll('th, td').map((cell) => cell.text())),
    ).toStrictEqual([
      ['Tests', '129', ''],
      ['Mutation score', '89.5%', ''],
      ['Coverage', '', ''],
      ['Stories', '', ''],
    ])
    expect(tests?.get('.island-card__aside').text()).toBe('Reported by the author')
  })

  it('puts the measures of a TypeScript plugin measured as a whole under TypeScript', async () => {
    const report = createMockReport({
      quality: {
        isReportedByAuthor: false,
        targets: [{ kind: 'all', mutationScore: 75, coverage: 80 }],
        goTests: 0,
        typescriptTests: 40,
        stories: 3,
      },
    })

    const tests = findIsland(await openQuality(report), 'Tests')

    expect(
      tests
        ?.findAll('tbody tr')[1]
        ?.findAll('td')
        .map((cell) => cell.text()),
    ).toStrictEqual(['', '75%'])
  })

  it('lists the direct dependencies and counts the indirect ones in the header', async () => {
    const report = createMockReport()
    const dependencies = report.dependencies
    if (!dependencies) throw new Error('the mock report has dependencies')
    const withUnknown = createMockReport({
      dependencies: {
        ...dependencies,
        indirectNpm: 2,
        packages: [
          ...dependencies.packages,
          { ecosystem: 'npm', name: 'left-pad', version: '1.3.0', license: '' },
        ],
      },
    })

    const island = findIsland(await openQuality(withUnknown), 'Dependencies')

    expect(island?.get('.island-card__aside').text()).toBe('4 direct · 7 indirect')
    expect(getRowTexts(island)).toStrictEqual([
      ['golang.org/x/crypto', 'Go', 'v0.59.0', 'BSD-3-Clause'],
      ['golang.org/x/text', 'Go', 'v0.44.0', 'BSD-3-Clause'],
      ['@lucide/vue', 'npm', '1.83.0', 'ISC'],
      ['left-pad', 'npm', '1.3.0', 'license unknown'],
    ])
  })

  it('says a plugin whose dependencies were read has no known vulnerabilities', async () => {
    const island = findIsland(await openQuality(createMockReport()), 'Vulnerabilities')

    expect(island?.text()).toBe('VulnerabilitiesNo known vulnerabilities.')
    expect(island?.find('li').exists()).toBe(false)
  })

  it('links each known vulnerability to its advisory', async () => {
    const report = createMockReport()
    const dependencies = report.dependencies
    if (!dependencies) throw new Error('the mock report has dependencies')
    const vulnerable = createMockReport({
      dependencies: {
        ...dependencies,
        vulnerabilities: [
          {
            id: 'GO-2026-7051',
            url: 'https://osv.dev/vulnerability/GO-2026-7051',
            summary: 'Excessive CPU consumption in IDNA processing in net/http',
            ecosystem: 'Go',
            name: 'golang.org/x/net',
            version: '0.62.0',
          },
        ],
      },
    })

    const island = findIsland(await openQuality(vulnerable), 'Vulnerabilities')

    expect(getRowTexts(island)).toStrictEqual([
      [
        'GO-2026-7051',
        'golang.org/x/net 0.62.0',
        'Excessive CPU consumption in IDNA processing in net/http',
      ],
    ])
    expect(island?.get('a').attributes('href')).toBe('https://osv.dev/vulnerability/GO-2026-7051')
    expect(island?.find('.plugin-quality__none').exists()).toBe(false)
  })

  it('leaves out the vulnerabilities where their scan was skipped', async () => {
    const report = createMockReport({
      checks: [
        {
          id: 'vulnerabilities',
          status: 'skipped',
          detail: 'The release source could not be read.',
        },
      ],
    })

    const panel = await openQuality(report)

    expect(panel.findAll('.island-card__title').map((one) => one.text())).toStrictEqual([
      'Checks',
      'Tests',
      'Dependencies',
    ])
  })

  it('leaves out the dependencies and the vulnerabilities where the registry read none', async () => {
    const panel = await openQuality(createMockReport({ dependencies: null }))

    expect(panel.findAll('.island-card__title').map((one) => one.text())).toStrictEqual([
      'Checks',
      'Tests',
    ])
  })
})
