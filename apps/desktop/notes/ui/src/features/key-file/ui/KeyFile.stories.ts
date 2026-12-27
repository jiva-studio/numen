/** The questions about where the keys are kept on a computer without a system keychain, in a tab-sized frame. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, fn, userEvent, within } from 'storybook/test'
import type { Component } from 'vue'
import KeyFilePassphraseDialog from './KeyFilePassphraseDialog.vue'
import KeyFileStart from './KeyFileStart.vue'
import KeyFileUnlockDialog from './KeyFileUnlockDialog.vue'

const onChoose = fn()
const onUnlock = fn()
const onCancel = fn()
const onPlaintext = fn()
const onPassphrase = fn()

const FRAME =
  'position:relative;contain:strict;inline-size:48rem;block-size:34rem;background:var(--numen-surface)'

const meta: Meta = {
  title: 'Screens/Desktop/Identity/Keychain',
  parameters: { layout: 'fullscreen' },
}

export default meta
type Story = StoryObj

const frame = (body: string, components: Record<string, Component>) => ({
  components,
  setup: () => ({ onChoose, onUnlock, onCancel, onPlaintext, onPassphrase }),
  template: `<div class="numen" style="${FRAME}">${body}</div>`,
})

const START =
  '<div style="padding:1rem"><KeyFileStart problem="" :is-busy="false" @plaintext="onPlaintext" @passphrase="onPassphrase" /></div>'

/** Before the way is chosen, the card on Identity and licenses asks it with two links. */
export const StartUnset: Story = {
  render: () => frame(START, { KeyFileStart }),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement.ownerDocument.body)
    await expect(canvas.getByText('This computer has no system keychain')).toBeVisible()
    await userEvent.click(canvas.getByRole('button', { name: 'Keep in a plain file' }))
    await expect(onPlaintext).toHaveBeenCalledOnce()
    await userEvent.click(canvas.getByRole('button', { name: 'Protect with a passphrase' }))
    await expect(onPassphrase).toHaveBeenCalledOnce()
  },
}

const PASSPHRASE =
  '<KeyFilePassphraseDialog problem="" :is-busy="false" @choose="onChoose" @cancel="onCancel" />'

/** The passphrase dialog says when the passphrase is asked and waits for it to be repeated. */
export const Passphrase: Story = {
  render: () => frame(PASSPHRASE, { KeyFilePassphraseDialog }),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement.ownerDocument.body)
    const dialog = canvas.getByRole('dialog', { name: 'Protect with a passphrase' })
    await expect(dialog).toBeVisible()
    await expect(within(dialog).getByText(/once each time it starts/)).toBeVisible()
    await expect(canvas.getByRole('button', { name: 'Continue' })).toBeDisabled()
    await userEvent.type(canvas.getByLabelText('Passphrase'), 'moon river')
    await userEvent.type(canvas.getByLabelText('Repeat the passphrase'), 'moon river')
    await userEvent.click(canvas.getByRole('button', { name: 'Continue' }))
    await expect(onChoose).toHaveBeenCalledWith('passphrase', 'moon river')
  },
}

/** A repeat that differs is named. */
export const PassphraseMismatch: Story = {
  render: () => frame(PASSPHRASE, { KeyFilePassphraseDialog }),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement.ownerDocument.body)
    await userEvent.type(canvas.getByLabelText('Passphrase'), 'moon river')
    await userEvent.type(canvas.getByLabelText('Repeat the passphrase'), 'moon')
    await expect(canvas.getByRole('alert')).toHaveTextContent('not the same')
    await expect(canvas.getByRole('button', { name: 'Continue' })).toBeDisabled()
  },
}

/** The refusal of the core stays in the dialog. */
export const PassphraseRefused: Story = {
  render: () =>
    frame(
      '<KeyFilePassphraseDialog problem="The choice could not be saved. Try again." :is-busy="false" @choose="onChoose" @cancel="onCancel" />',
      { KeyFilePassphraseDialog },
    ),
  play: async ({ canvasElement }) => {
    await expect(
      within(canvasElement.ownerDocument.body).getByText(/could not be saved/),
    ).toBeVisible()
  },
}

/** At the start the passphrase opens the keys. */
export const UnlockAtStart: Story = {
  render: () =>
    frame(
      '<KeyFileUnlockDialog problem="" :is-busy="false" @unlock="onUnlock" @cancel="onCancel" />',
      { KeyFileUnlockDialog },
    ),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement.ownerDocument.body)
    await userEvent.type(canvas.getByLabelText('Passphrase'), 'moon river')
    await userEvent.click(canvas.getByRole('button', { name: 'Unlock' }))
    await expect(onUnlock).toHaveBeenCalledWith('moon river')
  },
}

/** A wrong passphrase is named. */
export const UnlockWrongPassphrase: Story = {
  render: () =>
    frame(
      '<KeyFileUnlockDialog problem="This passphrase does not open your keys. Try again." :is-busy="false" @unlock="onUnlock" @cancel="onCancel" />',
      { KeyFileUnlockDialog },
    ),
  play: async ({ canvasElement }) => {
    await expect(within(canvasElement.ownerDocument.body).getByRole('alert')).toHaveTextContent(
      'does not open',
    )
  },
}
