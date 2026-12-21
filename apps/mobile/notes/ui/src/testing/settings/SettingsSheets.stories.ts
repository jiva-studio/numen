/** The sheets of the settings of the phone that ask before they act, each opened by its row. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import { getCanvas, SETTINGS_STORY, type SettingsKnobs } from './settingsStory'

const meta: Meta<SettingsKnobs> = { title: 'Phone/Settings/Sheets', ...SETTINGS_STORY }
export default meta
type Story = StoryObj<SettingsKnobs>

async function openSheet(canvasElement: HTMLElement, row: RegExp, button: string | RegExp): Promise<void> {
  await userEvent.click(await getCanvas(canvasElement).findByRole('button', { name: row }))
  const shown = await within(document.body).findByRole('button', { name: button })
  await waitFor(() => expect(shown).toBeVisible())
}

/** Another device of the identity asks before it is removed, in the alarm colour. */
export const AccountRemoveDevice: Story = {
  args: { start: ['account'] },
  play: ({ canvasElement }) => openSheet(canvasElement, /MacBook Air/, 'Remove'),
}

/** A synced vault of the phone offers its removal from the phone, in the alarm colour. */
export const SyncVaultActions: Story = {
  args: { start: ['sync'] },
  play: ({ canvasElement }) => openSheet(canvasElement, /Garden/, 'Remove from this phone'),
}

/** New vault asks for the name of the vault. */
export const SyncNewVaultSheet: Story = {
  args: { start: ['sync'] },
  play: ({ canvasElement }) => openSheet(canvasElement, /^New vault$/, 'Create'),
}

/** Pill background draws the plex in small above its options. */
export const PlexPills: Story = {
  args: { start: ['plex'] },
  play: ({ canvasElement }) => openSheet(canvasElement, /Pill background/, 'Done'),
}

/** Animation draws the plex in small above its options. */
export const PlexAnimation: Story = {
  args: { start: ['plex'] },
  play: ({ canvasElement }) => openSheet(canvasElement, /Animation/, 'Done'),
}

/** References lists its directions, each with what it shows. */
export const PlexReferences: Story = {
  args: { start: ['plex'] },
  play: ({ canvasElement }) => openSheet(canvasElement, /References/, /Outgoing/),
}

/** The temperature of Numen Agent as a list of a few values. */
export const AgentTemperature: Story = {
  args: { start: ['agent'] },
  play: ({ canvasElement }) => openSheet(canvasElement, /Temperature/, /^0.7/),
}

/** The sync interval lists a few lengths. */
export const SyncIntervalSheet: Story = {
  args: { start: ['sync'] },
  play: ({ canvasElement }) => openSheet(canvasElement, /Sync interval/, '30 seconds'),
}

/** The tab transition lists Standard and Simple. */
export const TabTransitionSheet: Story = {
  args: { start: ['appearance'] },
  play: ({ canvasElement }) => openSheet(canvasElement, /Tab transition/, 'Simple'),
}
