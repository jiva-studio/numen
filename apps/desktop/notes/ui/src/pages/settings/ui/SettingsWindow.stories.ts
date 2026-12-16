/**
 * The window around the settings, the tab the window adds to what the library draws.
 *
 * No vault is contacted. The tab receives its state as input, so it
 * renders in its settled state and can be captured as a screenshot.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, within } from 'storybook/test'
import { WorkspaceLayout, createPane } from '@numen/workbench'
import type { Tab, Workspace } from '@numen/workbench'
import { Settings as SettingsIcon } from '@lucide/vue'
import { computed, ref, shallowReactive, type Component } from 'vue'

import type { Installation } from '../types'
import SettingsTab from './SettingsTab.vue'
import { asFailure, asValue } from '@numen/result'
import type { PluginAudit } from '@numen/plugin-manager'
import { createMockReport } from '@numen/plugin-manager/testing'
import type { AuditAnswer, PluginHealthItem } from '@/entities/plugin'
import type { PluginInfo, SettingEdit } from '@/entities/settings'
import type { JsonValue } from '@/shared/api/json'
import { SETTINGS } from '@/entities/tab'
import { createInstallation, createSettingsState } from '@/testing/settings/installation'
import {
  SHIPPED_CATALOG,
  SHIPPED_PLUGINS,
  SHIPPED_READMES,
} from '@/testing/settings/shippedPlugins'

/** Every tab this file draws, under the identity the window opens it at. */
const TABS: readonly Tab[] = [{ id: SETTINGS, title: 'Settings' }]

const getTabIcon = () => SettingsIcon

const window = (tab: string, tabPane: Component, state: unknown) => ({
  components: { WorkspaceLayout },
  setup() {
    const layout = ref<Workspace>({
      root: createPane(
        'main',
        TABS.map((one) => one.id),
        tab,
      ),
      axis: 'horizontal',
      focus: 'main',
    })
    return { layout, TABS, tab, tabPane, state, getTabIcon }
  },
  template: `
    <div style="height: 100vh">
      <WorkspaceLayout v-model="layout" :tabs="TABS" handle-label="Resize panes">
        <!-- Lucide draws on a 24 grid, and the stroke is given in those units. -->
        <template #icon="{ id }">
          <component
            :is="getTabIcon(id)"
            v-if="getTabIcon(id)"
            style="inline-size: 100%; block-size: 100%; stroke-width: 1.75; opacity: 0.75"
          />
        </template>

        <template #tab="{ id }">
          <component :is="tabPane" v-if="id === tab" :state="state" />
          <div v-else />
        </template>
      </WorkspaceLayout>
    </div>
  `,
})

const meta: Meta = {
  title: 'Desktop/Window',
  parameters: { layout: 'fullscreen' },
}

export default meta
type Story = StoryObj

/* The settings. ------------------------------------------------------------ */

/** Document OCR suspended after a failed start. */
const HEALTH: readonly PluginHealthItem[] = [
  {
    pluginId: 'md.numen.engines.ocr',
    key: 'start',
    severity: 'error',
    text: 'The engine exited while starting: the model file pp-ocrv6-tiny.onnx is missing.',
    detail: 'open models/pp-ocrv6-tiny.onnx: no such file or directory',
  },
]

/** What numen.json holds: EPUB Book Reader turned off and two values changed from their defaults. */
const VALUES = shallowReactive(
  new Map<string, JsonValue>([
    ['md.numen.readers.epub/enabled', false],
    ['md.numen.agents.numen/temperature', 0.4],
    ['md.numen.tools.media.importer/copyMaxSizeMb', 2000],
  ]),
)

const readValue = (path: readonly string[]) => VALUES.get(path.join('/'))

const writeValues = (edits: readonly SettingEdit[]) => {
  for (const edit of edits) VALUES.set(edit.at.join('/'), JSON.parse(edit.value))
}

const APP_SETTINGS: Installation['settings']['app'] = ref([
  {
    key: 'appearance.theme',
    type: 'enum',
    title: 'Theme',
    description: 'The stylesheet the window is drawn with.',
    default: 'preset:numen',
    optionsFrom: 'themes',
    preview: true,
    activeOptions: [
      { value: 'preset:numen', title: 'numen', detail: '' },
      { value: 'preset:dracula', title: 'dracula', detail: '' },
    ],
    isShown: true,
    value: 'preset:numen',
  },
  {
    key: 'appearance.textScale',
    type: 'range',
    title: 'Reading size',
    description: 'Scale of note and book text. 1 is the default.',
    default: 1,
    min: 0.8,
    max: 1.75,
    step: 0.1,
    preview: true,
    isShown: true,
    value: 1.25,
  },
])

const withShownSettings = (plugin: PluginInfo): PluginInfo => {
  const valueOf = (key: string) =>
    VALUES.get(`${plugin.id}/${key}`) ?? plugin.settings.find((one) => one.key === key)?.default
  return {
    ...plugin,
    settings: plugin.settings.map((one) => ({
      ...one,
      isShown:
        one.when === undefined || one.when.is.includes(String(valueOf(one.when.setting) ?? '')),
    })),
  }
}

/** The places of the slots the shipped plugins draw, as the window names them. */
const SLOT_PLACES = new Map([['fileTree.context', 'File Tree Explorer › Row menu']])

const createShippedInstallation = (
  getAudits: Installation['plugin']['getAudits'] = () => Promise.resolve(asValue([])),
  getReport?: Installation['plugin']['getReport'],
): Installation =>
  createInstallation({
    getSetting: readValue,
    write: writeValues,
    app: APP_SETTINGS,
    plugins: computed<readonly PluginInfo[]>(() => SHIPPED_PLUGINS.map(withShownSettings)),
    catalog: ref(SHIPPED_CATALOG),
    getAudits,
    ...(getReport ? { getReport } : {}),
    getSlotPlace: (slot) => SLOT_PLACES.get(slot) ?? '',
    getReadme: (pluginId) => Promise.resolve(SHIPPED_READMES[pluginId] ?? ''),
    getPluginData: () => Promise.resolve(42),
    items: ref(HEALTH),
  })

const drawSettings = () =>
  window(
    SETTINGS,
    SettingsTab,
    createSettingsState(createShippedInstallation(), { initialPluginId: ref(null) }),
  )

/** The settings of the window and of every plugin installed, each reached from its row. */
export const Settings: Story = {
  tags: ['screenshot'],
  parameters: {
    screenshot: [{ name: 'settings', app: 'docs' }],
  },
  render: () => drawSettings(),
}

/**
 * The page of a plugin: the heading is the path from Settings to the plugin,
 * the plugin its title, and the switch of the plugin is at the right. Settings returns to the
 * list with the search kept; there is no back arrow.
 */
export const SettingsHeadingOfAPluginPage: Story = {
  render: () => ({
    components: { SettingsTab },
    setup: () => ({
      state: createSettingsState(createShippedInstallation(), {
        initialPluginId: ref('md.numen.agents.claude'),
        initialSearchQuery: ref('claude'),
      }),
    }),
    template: `
      <div class="numen" style="block-size: 40rem; background: var(--numen-surface)">
        <SettingsTab :state="state" />
      </div>
    `,
  }),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    const path = await canvas.findByRole('navigation', { name: 'Path' })
    await expect(within(path).getByRole('button', { name: 'Settings' })).toBeVisible()
    await expect(within(path).queryByRole('button', { name: 'Agents' })).toBeNull()
    await expect(within(path).getByText('Claude Code Agent')).toHaveAttribute(
      'aria-current',
      'page',
    )
    await expect(canvas.getByRole('switch', { name: 'Enabled Claude Code Agent' })).toBeVisible()
    await expect(canvas.queryByRole('button', { name: 'Back' })).toBeNull()

    await userEvent.click(within(path).getByRole('button', { name: 'Settings' }))
    await expect(await canvas.findByRole('searchbox', { name: 'Search plugins' })).toHaveValue(
      'claude',
    )
  },
}

/**
 * An application page, Appearance: the heading is the path Settings, Appearance. Settings returns to
 * the list and Appearance is the title.
 */
export const SettingsHeadingOfAnApplicationPage: Story = {
  render: () => ({
    components: { SettingsTab },
    setup: () => ({
      state: createSettingsState(createShippedInstallation(), {
        initialPluginId: ref('appearance'),
      }),
    }),
    template: `
      <div class="numen" style="block-size: 40rem; background: var(--numen-surface)">
        <SettingsTab :state="state" />
      </div>
    `,
  }),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    const path = await canvas.findByRole('navigation', { name: 'Path' })
    await expect(
      within(path).getByRole('heading', { level: 1, name: 'Appearance' }),
    ).toHaveAttribute('aria-current', 'page')
    await expect(canvas.queryByRole('button', { name: 'Back' })).toBeNull()

    await userEvent.click(within(path).getByRole('button', { name: 'Settings' }))
    await expect(await canvas.findByRole('searchbox', { name: 'Search plugins' })).toBeVisible()
  },
}

/** The settings of Plex Graph in four islands, each under its heading, in the order the manifest lists them. */
export const SettingsInGroups: Story = {
  render: () => ({
    components: { SettingsTab },
    setup: () => ({
      state: createSettingsState(createShippedInstallation(), {
        initialPluginId: ref('md.numen.views.plex.graph'),
      }),
    }),
    template: `
      <div class="numen" style="block-size: 60rem; background: var(--numen-surface)">
        <SettingsTab :state="state" />
      </div>
    `,
  }),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    const headings = await canvas.findAllByRole('heading', { level: 3 })
    await expect(headings.map((one) => one.textContent)).toStrictEqual([
      'Behavior',
      'Pills',
      'Lines',
      'Layout',
    ])
    await expect(canvasElement.querySelector('.settings-card')).toBeNull()
    await expect(canvas.getByText('Pill background')).toBeVisible()
    await expect(canvas.getByText('Line curvature')).toBeVisible()
  },
}

/* What a plugin contributes. ------------------------------------------------ */

/**
 * The Contributes tab of Numen Sync: each section its own titled group, the permissions first with
 * their meaning, then the settings with their descriptions, and the slots by their place with what
 * is placed there, and last the downloads and the release artifacts the registry lists.
 */
export const SettingsContributesOfAPlugin: Story = {
  render: () => ({
    components: { SettingsTab },
    setup: () => ({
      state: createSettingsState(
        createShippedInstallation(undefined, (pluginId) =>
          Promise.resolve(
            asValue(
              pluginId === 'md.numen.tools.sync'
                ? createMockReport()
                : createMockReport({ downloads: [], artifacts: [] }),
            ),
          ),
        ),
        { initialPluginId: ref('md.numen.tools.sync') },
      ),
    }),
    template: `
      <div class="numen" style="block-size: 60rem; background: var(--numen-surface)">
        <SettingsTab :state="state" />
      </div>
    `,
  }),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await userEvent.click(await canvas.findByRole('tab', { name: 'Contributes' }))
    const panel = canvas.getByRole('tabpanel')

    const headings = within(panel).getAllByRole('heading', { level: 3 })
    await expect(headings.slice(0, 3).map((one) => one.textContent)).toStrictEqual([
      'Permissions',
      'Settings',
      'Commands',
    ])
    const settings = headings[1]?.closest('section')
    if (!settings) throw new Error('no group of settings')
    await expect(within(settings).getByText('Sync server')).toBeVisible()

    const slots = within(panel).getByRole('heading', { level: 3, name: 'Slots' }).closest('section')
    if (!slots) throw new Error('no group of slots')
    await expect(within(slots).getByText('Title bar')).toBeVisible()
    await expect(within(slots).getByText('Sync status')).toBeVisible()
    await expect(within(slots).getByText('File Tree Explorer › Row menu')).toBeVisible()
    await expect(within(slots).getByText('Sync this vault, Stop syncing this vault')).toBeVisible()

    const downloads = (
      await within(panel).findByRole('heading', { level: 3, name: 'Downloads' })
    ).closest('section')
    if (!downloads) throw new Error('no group of downloads')
    await expect(within(downloads).getByText('onnxruntime 1.23.0')).toBeVisible()
    await expect(
      within(downloads).getByText('Linux amd64 8.3 MB, macOS arm64 size unknown'),
    ).toBeVisible()
    const artifacts = within(panel)
      .getByRole('heading', { level: 3, name: 'Release artifacts' })
      .closest('section')
    if (!artifacts) throw new Error('no group of release artifacts')
    await expect(
      within(artifacts).getByRole('link', { name: 'sync-linux-amd64.zip' }),
    ).toHaveAttribute('href', 'https://dl.example.org/sync-linux-amd64.zip')
  },
}

/* The code audit of a plugin. ---------------------------------------------- */

const AUDITED_PLUGIN = 'md.numen.agents.claude'

const AUDITED_VERSION = SHIPPED_CATALOG.find((one) => one.id === AUDITED_PLUGIN)?.version ?? '1.0.0'

const createAudits = (version: string): readonly PluginAudit[] => [
  {
    version,
    commit: '4f0c2a9e1b',
    auditedAt: '2026-12-05T10:00:00Z',
    status: 'warn',
    reviewer: 'Example Model',
    summary:
      'Starts the `claude` program, reads the notes of the vault it is asked about and sends the question to the address in `api.url`.',
    charsRead: 3000,
    charsTotal: 4000,
    findings: [
      {
        severity: 'warning',
        rule: 'go-net',
        file: 'backend/adapter/transport/client.go',
        line: 88,
        message: 'Sends data to a server.',
        explanation: 'It sends the question and the notes it quotes to the address in `api.url`.',
      },
      {
        severity: 'info',
        rule: 'go-exec',
        file: 'backend/adapter/process/child.go',
        line: 52,
        message: 'Runs a program.',
        explanation: 'It runs the `claude` program that the person installed.',
      },
      {
        severity: 'info',
        rule: 'go-exec',
        file: 'backend/adapter/process/child.go',
        line: 71,
        message: 'Runs a program.',
        explanation: 'It runs the `claude` program that the person installed.',
      },
      {
        severity: 'info',
        rule: 'go-fs',
        file: 'backend/adapter/store/cache.go',
        line: 19,
        message: 'Writes files outside the vault.',
        explanation: 'It keeps the sessions of `claude` in its own cache folder.',
      },
    ],
  },
  {
    version: '2026.1.1',
    commit: '1a2b3c4d5e',
    auditedAt: '2026-01-10T08:00:00Z',
    status: 'pass',
    reviewer: 'Example Model',
    summary: 'Starts the `claude` program.',
    charsRead: 2000,
    charsTotal: 2000,
    findings: [],
  },
]

const drawCodeAudit = (answer: AuditAnswer) => ({
  components: { SettingsTab },
  setup: () => ({
    state: createSettingsState(
      createShippedInstallation((pluginId) =>
        Promise.resolve(pluginId === AUDITED_PLUGIN ? answer : asValue([])),
      ),
      { initialPluginId: ref(AUDITED_PLUGIN) },
    ),
  }),
  template: `
    <div class="numen" style="block-size: 60rem; background: var(--numen-surface)">
      <SettingsTab :state="state" />
    </div>
  `,
})

const openCodeAudit = async (canvasElement: HTMLElement) => {
  const canvas = within(canvasElement)
  await userEvent.click(await canvas.findByRole('tab', { name: 'Code audit' }))
  return canvas.getByRole('tabpanel')
}

const getIsland = (panel: HTMLElement, title: string): HTMLElement => {
  const heading = within(panel).getByRole('heading', { level: 3, name: title })
  const island = heading.closest('section')
  if (!island) throw new Error(`no island "${title}"`)
  return island
}

/**
 * The Code audit tab of a plugin whose version is audited: the result in the header of the latest
 * audit and its facts as rows, the summary, the findings with the icon of their severity, and the
 * audit of the earlier version, every group open.
 */
export const SettingsCodeAuditOfAPlugin: Story = {
  render: () => drawCodeAudit(asValue(createAudits(AUDITED_VERSION))),
  play: async ({ canvasElement }) => {
    const panel = await openCodeAudit(canvasElement)
    await within(panel).findByRole('heading', { level: 3, name: 'Latest audit' })

    const latest = getIsland(panel, 'Latest audit')
    await expect(within(latest).getByText('Warning')).toBeVisible()
    await expect(within(latest).getByText(AUDITED_VERSION)).toBeVisible()
    await expect(within(latest).getByText('4f0c2a9')).toBeVisible()
    await expect(within(latest).getByText('75%')).toBeVisible()
    await expect(within(panel).queryByText(/is not audited yet/)).toBeNull()

    const findings = getIsland(panel, 'Findings')
    await expect(within(findings).getAllByRole('listitem')).toHaveLength(3)
    await expect(within(findings).getByRole('img', { name: 'Warning' })).toBeVisible()
    await expect(within(findings).getAllByRole('img', { name: 'Note' })).toHaveLength(2)
    await expect(within(findings).getByText('Sends data to a server.')).toBeVisible()

    const earlier = getIsland(panel, 'Audits of earlier versions')
    await expect(within(earlier).getByText('v2026.1.1')).toBeVisible()
    await expect(within(earlier).getByText('Jan 10, 2026 · 1a2b3c4')).toBeVisible()
    await expect(within(earlier).getByText('Passed')).toBeVisible()
    await expect(panel.querySelector('details')).toBeNull()
  },
}

/** The Code audit tab of a plugin whose audit found nothing: no group of findings. */
export const SettingsCodeAuditWithoutFindings: Story = {
  render: () => drawCodeAudit(asValue(createAudits('2026.1.1').slice(1))),
  play: async ({ canvasElement }) => {
    const panel = await openCodeAudit(canvasElement)
    await within(panel).findByRole('heading', { level: 3, name: 'Latest audit' })

    await expect(within(getIsland(panel, 'Latest audit')).getByText('Passed')).toBeVisible()
    await expect(within(panel).queryByRole('heading', { level: 3, name: 'Findings' })).toBeNull()
  },
}

/**
 * The Code audit tab of a plugin whose version is not audited yet: the latest audit, of another
 * version, says so in its first row.
 */
export const SettingsCodeAuditOfAVersionNotAuditedYet: Story = {
  render: () => drawCodeAudit(asValue(createAudits('2026.1.2').slice(0, 1))),
  play: async ({ canvasElement }) => {
    const panel = await openCodeAudit(canvasElement)
    await within(panel).findByRole('heading', { level: 3, name: 'Latest audit' })

    await expect(
      within(getIsland(panel, 'Latest audit')).getByText(
        `Version ${AUDITED_VERSION} is not audited yet. The latest audit is of version 2026.1.2.`,
      ),
    ).toBeVisible()
    await expect(within(getIsland(panel, 'Latest audit')).getByText('Warning')).toBeVisible()
  },
}

/** The Code audit tab of a plugin no audit is recorded of: the latest audit says so. */
export const SettingsCodeAuditNone: Story = {
  render: () => drawCodeAudit(asValue([])),
  play: async ({ canvasElement }) => {
    const panel = await openCodeAudit(canvasElement)
    await within(panel).findByRole('heading', { level: 3, name: 'Latest audit' })

    await expect(
      within(getIsland(panel, 'Latest audit')).getByText(
        'No automated code audit has been recorded for this plugin yet.',
      ),
    ).toBeVisible()
  },
}

/** The Code audit tab where the audits could not be read: the latest audit says so. */
export const SettingsCodeAuditUnavailable: Story = {
  render: () => drawCodeAudit(asFailure({ error: 'unavailable', message: 'the core is closed' })),
  play: async ({ canvasElement }) => {
    const panel = await openCodeAudit(canvasElement)
    await within(panel).findByRole('heading', { level: 3, name: 'Latest audit' })

    await expect(
      within(getIsland(panel, 'Latest audit')).getByText(
        'The code audits of this plugin could not be read.',
      ),
    ).toBeVisible()
  },
}

const QUALITY_PROVENANCE = {
  commit: 'c2104695f015b47a0a95809e46f277df98bb7d79',
  commitUrl: 'https://github.com/jiva-studio/numen/tree/c2104695f015b47a0a95809e46f277df98bb7d79',
  runUrl: 'https://github.com/jiva-studio/numen/actions/runs/49176923994/attempts/1',
}

/**
 * The Quality tab of a plugin the registry reports on: its checks with the build provenance, the
 * tests of Go and TypeScript side by side, its dependencies and no known vulnerabilities.
 */
export const SettingsQualityOfAPlugin: Story = {
  render: () => ({
    components: { SettingsTab },
    setup: () => {
      const installation = createShippedInstallation(undefined, (pluginId) =>
        Promise.resolve(
          asValue(
            createMockReport(
              pluginId === AUDITED_PLUGIN
                ? {}
                : { releases: [], checks: [], quality: null, dependencies: null },
            ),
          ),
        ),
      )
      const catalog = SHIPPED_CATALOG.map((one) =>
        one.id === AUDITED_PLUGIN ? { ...one, provenance: QUALITY_PROVENANCE } : one,
      )
      return {
        state: createSettingsState(
          { ...installation, plugin: { ...installation.plugin, catalog: ref(catalog) } },
          { initialPluginId: ref(AUDITED_PLUGIN) },
        ),
      }
    },
    template: `
      <div class="numen" style="block-size: 52rem; background: var(--numen-surface)">
        <SettingsTab :state="state" />
      </div>
    `,
  }),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await userEvent.click(await canvas.findByRole('tab', { name: 'Quality' }))
    const panel = canvas.getByRole('tabpanel')

    await expect(await within(panel).findByText('c210469')).toBeVisible()
    await expect(within(panel).getByRole('link', { name: 'Build log' })).toBeVisible()
    await expect(within(panel).getByRole('cell', { name: '84.6%' })).toBeVisible()
    await expect(within(panel).getByText('golang.org/x/crypto')).toBeVisible()
    await expect(within(panel).getAllByText('No known vulnerabilities.')).toHaveLength(1)
    await expect(within(panel).queryByText('Vulnerabilities')).toBeNull()
  },
}

/**
 * The Version history tab of a plugin: each release with its day and its changes, the installed one
 * marked, and the code audit only on the version that has one.
 */
export const SettingsVersionHistoryOfAPlugin: Story = {
  render: () => ({
    components: { SettingsTab },
    setup: () => {
      const report = createMockReport()
      const releases = [
        ...report.releases,
        {
          version: AUDITED_VERSION,
          date: '2026-11-19T15:41:34+01:00',
          changes: ['open the chat beside the note'],
          notes: '',
        },
      ]
      const installation = createShippedInstallation(
        (pluginId) =>
          Promise.resolve(asValue(pluginId === AUDITED_PLUGIN ? createAudits('2026.12.11') : [])),
        (pluginId) =>
          Promise.resolve(
            asValue(
              createMockReport(pluginId === AUDITED_PLUGIN ? { releases } : { releases: [] }),
            ),
          ),
      )
      return {
        state: createSettingsState(installation, { initialPluginId: ref(AUDITED_PLUGIN) }),
      }
    },
    template: `
      <div class="numen" style="block-size: 52rem; background: var(--numen-surface)">
        <SettingsTab :state="state" />
      </div>
    `,
  }),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await userEvent.click(await canvas.findByRole('tab', { name: 'Version history' }))
    const panel = canvas.getByRole('tabpanel')

    await expect(await within(panel).findByText(`${AUDITED_VERSION} · Installed`)).toBeVisible()
    await expect(within(panel).getByText('Warning · 4 findings')).toBeVisible()
    await expect(within(panel).getAllByText('Code audit')).toHaveLength(1)
    await userEvent.click(within(panel).getByRole('button', { name: '2 more changes' }))
    await expect(within(panel).getByText(/send the other files when one file/)).toBeVisible()
  },
}
