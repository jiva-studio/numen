/** What did not work, told in a toast near the top of the phone, above every page and sheet. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, fireEvent, userEvent, waitFor, within } from 'storybook/test'
import { getButton, openNote, openView, writeInNote } from '@/testing/home'
import { PHONE_STORY } from '@/testing/home/phoneStory'

const meta: Meta = { title: 'Screens/Phone/Home/Failures', ...PHONE_STORY }

export default meta
type Story = StoryObj

const getBody = (canvasElement: HTMLElement) => within(canvasElement.ownerDocument.body)

async function expectToast(canvasElement: HTMLElement, title: string, reason: string) {
  const toast = getBody(canvasElement).getByTestId('error')
  await waitFor(() => expect(within(toast).getByText(title)).toBeVisible())
  await expect(within(toast).getByText(reason)).toBeVisible()
}

/** A note that another app changed is not written, and stays in editing. */
export const ANoteNotSaved: Story = {
  parameters: {
    trouble: { health: [], failing: ['saveNote'] },
    // The note stays in editing, where Tab indents.
    reach: { keeps: 'Escape hands Tab back to the page' },
  },
  play: async ({ canvasElement }) => {
    await openNote(canvasElement)
    await userEvent.click(getButton(canvasElement, 'Edit'))
    writeInNote(canvasElement, 'Read again.')
    await userEvent.click(getButton(canvasElement, 'Done'))
    await expectToast(canvasElement, 'Note not saved', 'It was changed outside Numen')
  },
}

/** A photo that no app of the phone shows. */
export const AFileNotOpened: Story = {
  parameters: { trouble: { health: [], failing: ['openFile'] } },
  play: async ({ canvasElement }) => {
    await openView(canvasElement, 'Notes')
    const [file] = await within(canvasElement).findAllByRole('button', { name: /^alfama\.jpg/ })
    // A click while the view still slides in scrolls the row to it.
    const [view] = within(canvasElement).getAllByRole('region', { name: 'Notes' })
    await Promise.allSettled(view.getAnimations().map((slide) => slide.finished))
    await userEvent.click(file)
    await expectToast(
      canvasElement,
      'alfama.jpg not opened',
      'No app on this phone opens this file',
    )
  },
}

/** A search the core does not answer in time; the titles found stay. */
export const ASearchThatFails: Story = {
  parameters: { trouble: { health: [], failing: ['search'] } },
  play: async ({ canvasElement }) => {
    await openView(canvasElement, 'Notes')
    await userEvent.click(getButton(canvasElement, 'Search Notebook'))
    await userEvent.type(within(canvasElement).getByRole('searchbox'), 'offline')
    await expectToast(canvasElement, 'Search failed', 'The request timed out')
  },
}

/** A vault whose folder cannot be read: the toast lies above the list of vaults. */
export const AVaultNotOpened: Story = {
  parameters: { trouble: { subscription: 'readOnly', health: [], failing: ['openVault'] } },
  play: async ({ canvasElement }) => {
    await userEvent.click(getButton(canvasElement, 'Notebook, switch vault'))
    const sheet = await getBody(canvasElement).findByRole('dialog', { name: 'Vaults' })
    await userEvent.click(await within(sheet).findByRole('button', { name: /^Family/ }))
    await expectToast(canvasElement, 'Vault “Family” not opened', 'The folder cannot be read')
  },
}

/** An ended subscription is announced over the screen the person is on, once. */
export const AnEndedSubscription: Story = {
  parameters: { trouble: { health: [], subscription: 'readOnly' } },
  play: async ({ canvasElement }) => {
    await userEvent.click(getButton(canvasElement, 'Notebook, switch vault'))
    const body = getBody(canvasElement)
    await body.findByRole('dialog', { name: 'Vaults' })
    await expectToast(canvasElement, 'Subscription ended', 'Changes stay on this device')
    await userEvent.keyboard('{Escape}')
    await waitFor(() => expect(body.queryByRole('dialog')).toBeNull())
    await expect(body.getByTestId('error')).toHaveTextContent('Subscription ended')
  },
}

/** A swipe up puts the toast away and leaves the list of vaults under it open. */
export const AToastSwipedAway: Story = {
  tags: ['behavior'],
  parameters: { trouble: { health: [], subscription: 'readOnly' } },
  play: async ({ canvasElement }) => {
    await userEvent.click(getButton(canvasElement, 'Notebook, switch vault'))
    const body = getBody(canvasElement)
    await body.findByRole('dialog', { name: 'Vaults' })
    await expectToast(canvasElement, 'Subscription ended', 'Changes stay on this device')
    const title = within(body.getByTestId('error')).getByText('Subscription ended')

    await fireEvent.pointerDown(title, { clientX: 200, clientY: 80, pointerType: 'touch' })
    await fireEvent.pointerUp(title, { clientX: 200, clientY: 30, pointerType: 'touch' })
    await fireEvent.click(title)

    await waitFor(() => expect(body.getByTestId('error')).toBeEmptyDOMElement())
    await expect(body.getByRole('dialog', { name: 'Vaults' })).toBeVisible()
  },
}
