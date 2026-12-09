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
import type { CatalogEntry, PluginHealthItem } from '@/entities/plugin'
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

const createShippedInstallation = (catalog: readonly CatalogEntry[] = SHIPPED_CATALOG): Installation =>
  createInstallation({
    getSetting: readValue,
    write: writeValues,
    app: APP_SETTINGS,
    plugins: computed<readonly PluginInfo[]>(() => SHIPPED_PLUGINS.map(withShownSettings)),
    catalog: ref(catalog),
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
    await expect(within(path).getByRole('heading', { level: 1, name: 'Appearance' })).toHaveAttribute(
      'aria-current',
      'page',
    )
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

/* The code audit of a plugin. ---------------------------------------------- */

const AUDITED_PLUGIN = 'md.numen.agents.claude'

const AUDITED_VERSION =
  SHIPPED_CATALOG.find((one) => one.id === AUDITED_PLUGIN)?.version ?? '1.0.0'

type CatalogAudit = NonNullable<CatalogEntry['audits']>[number]

/** An audit that passed with one note, and an earlier one that warned. */
const createAudits = (version: string): readonly CatalogAudit[] => [
  {
    version,
    commit: '4f0c2a9e1b',
    auditedAt: '2026-12-05T10:00:00Z',
    status: 'pass',
    reviewer: 'Example Model',
    summary: 'Starts the `claude` program and reads the notes of the vault it is asked about.',
    charsRead: 3000,
    charsTotal: 4000,
    findings: [
      {
        severity: 'info',
        rule: 'go-exec',
        file: 'backend/adapter/process/child.go',
        line: 52,
        message: 'Runs a program.',
        explanation: 'It runs the `claude` program that the person installed.',
      },
    ],
  },
  {
    version: '2026.1.1',
    commit: '1a2b3c4d5e',
    auditedAt: '2026-01-10T08:00:00Z',
    status: 'warn',
    reviewer: 'Example Model',
    summary: 'Writes a log file outside the vault.',
    charsRead: 2000,
    charsTotal: 2000,
    findings: [],
  },
]

const drawCodeAudit = (catalog: readonly CatalogEntry[]) => ({
  components: { SettingsTab },
  setup: () => ({
    state: createSettingsState(createShippedInstallation(catalog), {
      initialPluginId: ref(AUDITED_PLUGIN),
    }),
  }),
  template: `
    <div class="numen" style="block-size: 40rem; background: var(--numen-surface)">
      <SettingsTab :state="state" />
    </div>
  `,
})

const withAudits = (audits: readonly CatalogAudit[]): readonly CatalogEntry[] =>
  SHIPPED_CATALOG.map((one) => (one.id === AUDITED_PLUGIN ? { ...one, audits } : one))

/**
 * The Code audit tab of a plugin whose version is audited: the result, the version, the day, the
 * commit, the model and the share of the code read, the summary, and the findings and the earlier
 * audits folded away until opened.
 */
export const SettingsCodeAuditOfAPlugin: Story = {
  render: () => drawCodeAudit(withAudits(createAudits(AUDITED_VERSION))),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await userEvent.click(await canvas.findByRole('tab', { name: 'Code audit' }))
    const panel = canvas.getByRole('tabpanel')

    await expect(within(panel).getByText('Passed')).toBeVisible()
    await expect(within(panel).getByText(`Version ${AUDITED_VERSION}`)).toBeVisible()
    await expect(within(panel).getByText('Commit 4f0c2a9')).toBeVisible()
    await expect(within(panel).getByText('Read 75% of the code')).toBeVisible()
    await expect(within(panel).queryByText(/is not audited yet/)).toBeNull()
    await expect(within(panel).getByText('child.go:52')).not.toBeVisible()

    await userEvent.click(within(panel).getByText('Findings (1)'))
    await expect(within(panel).getByText('child.go:52')).toBeVisible()
    await userEvent.click(within(panel).getByText('Earlier audits (1)'))
    await expect(within(panel).getByText('v2026.1.1')).toBeVisible()
  },
}

/** The Code audit tab of a plugin whose version is not audited yet: it shows the latest audit. */
export const SettingsCodeAuditOfAVersionNotAuditedYet: Story = {
  render: () => drawCodeAudit(withAudits(createAudits('2026.1.2').slice(0, 1))),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await userEvent.click(await canvas.findByRole('tab', { name: 'Code audit' }))
    const panel = canvas.getByRole('tabpanel')

    await expect(
      within(panel).getByText(
        `Version ${AUDITED_VERSION} is not audited yet. The latest audit is of version 2026.1.2.`,
      ),
    ).toBeVisible()
    await expect(within(panel).getByText('Passed')).toBeVisible()
  },
}
