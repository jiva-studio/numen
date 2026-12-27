/** A page of settings: its title and its groups. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, within } from 'storybook/test'
import { SettingsGroup } from '../settings-group'
import { ValueRow } from '../value-row'
import SettingsPage from './SettingsPage.vue'

const meta: Meta = {
  title: 'Components/Phone/Pages/Settings page',
  component: SettingsPage,
  render: () => ({
    components: { SettingsPage, SettingsGroup, ValueRow },
    template: `
      <div style="block-size: 100dvh">
        <SettingsPage heading="Garden">
          <SettingsGroup title="Beds">
            <ValueRow title="Roses" value="4 m" />
            <ValueRow title="Herbs" value="2 m" />
          </SettingsGroup>
        </SettingsPage>
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj

/** The title heads the page. */
export const Titled: Story = {
  play: async ({ canvasElement }) => {
    await expect(within(canvasElement).getByRole('heading', { name: 'Garden' })).toBeVisible()
  },
}
