/** The question before the cloud data is deleted, for each thing the deletion does to the subscription. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, fn, userEvent, within } from 'storybook/test'
import type { SubscriptionRole, SubscriptionStore } from '../../types'
import DeleteCloudDataDialog from './DeleteCloudDataDialog.vue'
import '../../ui/settings.css'

interface Knobs {
  role: SubscriptionRole
  store: SubscriptionStore
  isChargedAgain: boolean
  onOpenPage: (url: string) => void
}

const meta: Meta<Knobs> = {
  title: 'Plugins/Numen Account/Delete cloud data',
  component: DeleteCloudDataDialog,
  parameters: { layout: 'fullscreen' },
  argTypes: {
    role: { control: 'inline-radio', options: ['owner', 'member'] },
    store: { control: 'inline-radio', options: ['website', 'googlePlay', 'appStore', 'other'] },
  },
  args: { role: 'owner', store: 'website', isChargedAgain: true, onOpenPage: fn() },
  render: (args) => ({
    components: { DeleteCloudDataDialog },
    setup: () => ({ args }),
    template: `<DeleteCloudDataDialog :role="args.role" :store="args.store" :is-charged-again="args.isChargedAgain" @open-page="args.onOpenPage" />`,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** The server cancels a subscription of the website. */
export const Website: Story = {}

/** The server cannot cancel a subscription of the App Store: the page of Apple opens and the question stays. */
export const AppStore: Story = {
  args: { store: 'appStore' },
  play: async ({ args }) => {
    const dialog = within(await within(document.body).findByRole('alertdialog'))
    await userEvent.click(dialog.getByRole('button', { name: 'Manage in the store' }))
    await expect(args.onOpenPage).toHaveBeenCalledWith(
      'https://apps.apple.com/account/subscriptions',
    )
    await expect(dialog.getByRole('button', { name: 'Delete cloud data' })).toBeVisible()
  },
}
