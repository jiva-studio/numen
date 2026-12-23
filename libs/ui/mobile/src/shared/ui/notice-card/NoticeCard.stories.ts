/** A notice of a settings page on its card: a title and a text. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, within } from 'storybook/test'
import { ARABIC, LONG, RUSSIAN, UNBREAKABLE } from '@/shared/fixtures/prose'
import { DARK, expectDark } from '@/shared/fixtures/theme'
import { SettingsGroup } from '../settings-group'
import { ValueRow } from '../value-row'
import NoticeCard from './NoticeCard.vue'

interface Knobs {
  title: string
  text: string
}

const meta: Meta<Knobs> = {
  title: 'Phone/Notice card',
  component: NoticeCard,
  args: {
    title: 'No seeds in the shed',
    text: 'Check the shelf by the window, or bring some from the greenhouse.',
  },
  render: (args) => ({
    components: { NoticeCard, SettingsGroup, ValueRow },
    setup: () => ({ args }),
    template: `
      <div style="padding: 1rem; max-inline-size: 24rem; background: var(--numen-surface)">
        <NoticeCard :title="args.title" :text="args.text" />
        <SettingsGroup><ValueRow title="Seeds" value="0" is-static /></SettingsGroup>
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

/** Above a group, whose card has the same width. */
export const ANoticeCard: Story = {}

/** A title and a text far too long wrap. */
export const FarTooLong: Story = { args: { title: LONG, text: `${LONG} ${LONG}` } }

/** Cyrillic and Arabic. */
export const OtherScripts: Story = { args: { title: RUSSIAN, text: ARABIC } }

/** A title with nothing to break at. */
export const NothingToBreakAt: Story = { args: { title: UNBREAKABLE } }

export const Dark: Story = {
  globals: DARK,
  play: async ({ canvasElement }) => {
    await expectDark(canvasElement)
    await expect(within(canvasElement).getByRole('status')).toBeVisible()
  },
}
