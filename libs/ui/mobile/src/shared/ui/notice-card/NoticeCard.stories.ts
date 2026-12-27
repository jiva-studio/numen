/** A notice of a settings page on its card: a title and a text. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { ARABIC, LONG, RUSSIAN, UNBREAKABLE } from '@/shared/fixtures/prose'
import { SettingsGroup } from '../settings-group'
import { ValueRow } from '../value-row'
import NoticeCard from './NoticeCard.vue'

interface Knobs {
  title: string
  text: string
}

const meta: Meta<Knobs> = {
  title: 'Components/Phone/Feedback/Notice card',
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

/** Texts far too long, with nothing to break at, in Cyrillic and in Arabic wrap inside their cards. */
export const AwkwardText: Story = {
  render: (args) => ({
    components: { NoticeCard },
    setup: () => ({
      notices: [
        { title: LONG, text: `${LONG} ${LONG}` },
        { title: RUSSIAN, text: ARABIC },
        { title: UNBREAKABLE, text: args.text },
      ],
    }),
    template: `
      <div style="display: grid; gap: 1rem; padding: 1rem; max-inline-size: 24rem; background: var(--numen-surface)">
        <NoticeCard v-for="notice in notices" :key="notice.title" :title="notice.title" :text="notice.text" />
      </div>
    `,
  }),
}
