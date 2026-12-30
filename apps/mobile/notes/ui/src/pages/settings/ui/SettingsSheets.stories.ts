/** The sheets of the settings of the phone, each opened by its row. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import { chooseInSheet, getCanvas, SETTINGS_STORY, type SettingsKnobs } from '@/testing/settings/settingsStory'

const meta: Meta<SettingsKnobs> = { title: 'Screens/Phone/Settings/Sheets', ...SETTINGS_STORY }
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

/** What can be done with a synced vault of the phone, its removal in the alarm colour. */
export const VaultActions: Story = {
  args: { start: ['vaults'] },
  play: ({ canvasElement }) => openSheet(canvasElement, /Garden/, 'Remove from this phone'),
}

/** A tap on a vault in the cloud asks to get it onto this phone. */
export const VaultFromCloud: Story = {
  args: { start: ['vaults'] },
  play: ({ canvasElement }) => openSheet(canvasElement, /Work/, 'Turn on sync'),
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

/** A tap on Dark mode opens its sheet; a choice applies and closes it. */
export const AppearanceDarkMode: Story = {
  args: { start: ['appearance'] },
  play: async ({ canvasElement }) => {
    const canvas = getCanvas(canvasElement)
    await userEvent.click(await canvas.findByRole('button', { name: /Dark mode/ }))
    await chooseInSheet('On')
    await waitFor(() => expect(canvas.getByRole('button', { name: /Dark mode/ })).toHaveTextContent('On'))
    await userEvent.click(canvas.getByRole('button', { name: /Dark mode/ }))
    await chooseInSheet('Off')
    await waitFor(() => expect(canvas.getByRole('button', { name: /Dark mode/ })).toHaveTextContent('Off'))
  },
}
