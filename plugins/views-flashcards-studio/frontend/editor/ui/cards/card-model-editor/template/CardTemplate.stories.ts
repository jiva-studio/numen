/**
 * Every situation one template of a card model has to survive. Also the test corpus:
 * each story is run in a browser by `@storybook/addon-vitest`.
 *
 * What the template returns is applied here, which is the card model's part.
 */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor } from 'storybook/test'
import { computed, ref, watch } from 'vue'
import CardTemplate from './CardTemplate.vue'
import { getDeclaredFields, type Half } from '../../../../../lib/cards'
import { templateRows, type TemplateRow, type CardModelTemplate } from '../../../../../lib/cards'
import { sampleValues } from '../../../../../lib/cards'
import { createFieldNames, getElement } from '../../fixtures/cards'

interface Corpus {
  readonly template: CardModelTemplate
  readonly fields: readonly string[]
  readonly sample?: ReturnType<typeof sampleValues>
  readonly taken?: readonly string[]
  readonly wrong?: readonly string[]
}

const ANIMAL = ['Name', 'Height', 'Weight', 'Life span']

const CORPORA = {
  'a template': {
    fields: ANIMAL,
    template: {
      id: 'recognise',
      name: 'Recognise',
      front: '{{Name}}',
      back: '<b>Height:</b> {{Height}}\n<b>Weight:</b> {{Weight}}\n<b>Life span:</b> {{Life span}}',
    },
    sample: [
      { field: 'Name', text: 'Llama' },
      { field: 'Height', text: 'about 45" at the shoulder' },
      { field: 'Weight', text: '130 kg' },
      { field: 'Life span', text: '20 years' },
    ],
    taken: ['Name it'],
  },
  /* A template naming slots the card model does not declare, in both halves. */
  'a stray slot': {
    fields: ['Name', 'Height'],
    template: {
      id: 'stray',
      name: 'Stray',
      front: '{{Name}} the {{Colour}} one',
      back: '<b>Height:</b> {{Height}}\n<b>Weight:</b> {{Weight}}',
    },
  },
  /* A template with nothing in either half, and no name either. */
  'nothing in it': {
    fields: ANIMAL,
    template: { id: 'blank', name: '', front: '', back: '' },
  },
  /* Marks the user wrote, which render as text, and tags, which are rendered as HTML. */
  'marks a person wrote': {
    fields: ['Name', 'Height'],
    template: {
      id: 'tagged',
      name: 'Tagged',
      front: '**{{Name}}** and <b>{{Name}}</b>',
      back: '<span style="color: teal">{{Height}}</span>\n<script>window.stolen = 1</script>',
    },
  },
  /* Forty fields, more than the strip can display. */
  'far too many fields': {
    fields: createFieldNames(40),
    template: {
      id: 'crowded',
      name: 'Crowded',
      front: '{{Field 1}}',
      back: createFieldNames(40)
        .map((field) => `<b>${field}:</b> {{${field}}}`)
        .join('\n'),
    },
  },
  /* What the vault found wrong with the template, and a name another template has. */
  'something wrong with it': {
    fields: ANIMAL,
    template: { id: 'amiss', name: 'Recall', front: '{{Name}}', back: '' },
    taken: ['Recognise'],
    wrong: ['this template has no back', 'and nothing fills it'],
  },
} satisfies Record<string, Corpus>

type Corpora = keyof typeof CORPORA

interface Knobs {
  corpus: Corpora
  width: string
  template?: never
  fields?: never
  taken?: never
  wrong?: never
  words?: never
}

const meta: Meta<Knobs> = {
  title: 'Plugins/Flashcards Studio/Template',
  component: CardTemplate,
  parameters: { layout: 'padded' },
  argTypes: {
    corpus: {
      control: 'select',
      options: Object.keys(CORPORA),
      description: 'What the template starts as. Changing it starts afresh.',
    },
    width: { control: 'text' },
    template: { table: { disable: true } },
    fields: { table: { disable: true } },
    taken: { table: { disable: true } },
    wrong: { table: { disable: true } },
    words: { table: { disable: true } },
  },
  args: { corpus: 'a template', width: '64rem' },
  render: (args) => ({
    components: { CardTemplate },
    setup() {
      const target = ref<Corpus>(CORPORA[args.corpus])
      const content = ref<CardModelTemplate>(CORPORA[args.corpus].template)

      watch(
        () => args.corpus,
        (next) => {
          target.value = CORPORA[next]
          content.value = CORPORA[next].template
        },
      )

      const renderedRow = computed<TemplateRow>(() => {
        const fields = getDeclaredFields(target.value.fields)
        const arrangedRow = templateRows(
          [content.value],
          fields,
          target.value.sample ?? sampleValues(fields),
        )[0]
        if (!arrangedRow) throw new Error('a corpus holding no template')
        return { ...arrangedRow, taken: target.value.taken ?? [] }
      })

      return {
        args,
        drawn: renderedRow,
        wrong: () => target.value.wrong ?? [],
        onRename: (name: string) => {
          content.value = { ...content.value, name }
        },
        onWrite: (half: Half, text: string) => {
          content.value = { ...content.value, [half]: text }
        },
      }
    },
    template: `
      <div :style="{ width: args.width }">
        <CardTemplate
          :template="drawn"
          :wrong="wrong()"
          @rename="onRename"
          @write="onWrite"
        />
      </div>
    `,
  }),
}

export default meta
type Story = StoryObj<Knobs>

const getBox = (canvas: HTMLElement, half: Half): HTMLTextAreaElement => {
  const box = canvas.querySelector<HTMLTextAreaElement>(`[data-half="${half}"]`)
  if (!box) throw new Error(`no ${half}`)
  return box
}

/**
 * One template of a card model of four fields, its previews standing for what a card fills them with.
 * The preview shows the card with the slots filled, and a field chip inserts its slot into the half last typed in.
 */
export const ATemplate: Story = {
  play: async ({ canvasElement }) => {
    const back = getBox(canvasElement, 'back')
    back.focus()
    back.setSelectionRange(0, 0)
    await userEvent.click(getElement(canvasElement, '[data-insert="Height"]'))
    await waitFor(() =>
      expect(getBox(canvasElement, 'back').value.startsWith('{{Height}}')).toBe(true),
    )
  },
}

/** A template naming slots the card model does not declare, in both halves. */
export const AStraySlot: Story = {
  args: { corpus: 'a stray slot' },
}

/** A template with nothing in either half, and no name either. */
export const NothingInIt: Story = {
  args: { corpus: 'nothing in it' },
}

/**
 * A card is HTML: a tag the user wrote is rendered, and the marks of another
 * format render as literal characters.
 */
export const MarksAPersonWrote: Story = {
  args: { corpus: 'marks a person wrote' },
  play: async ({ canvasElement }) => {
    await expect(canvasElement.querySelector('script')).toBeNull()
    await expect((window as unknown as Record<string, unknown>)['stolen']).toBeUndefined()

    // The tag is drawn; the asterisks around the same value are four characters
    // of the answer, and nothing about them is bold.
    const front = getElement(canvasElement, '[data-preview="front"]')
    await expect(front.textContent).toBe('**Name** and Name')
    await expect(front.querySelectorAll('b, strong')).toHaveLength(1)

    // The user's text is editable and shown as the text of a box.
    await expect(getBox(canvasElement, 'back').value).toContain('<script>')
  },
}

/** Forty fields, more than the strip can display: every one of them is still there to insert. */
export const FarTooManyFields: Story = {
  args: { corpus: 'far too many fields' },
  play: async ({ canvasElement }) => {
    await expect(canvasElement.querySelectorAll('[data-insert]')).toHaveLength(40)
  },
}

/**
 * What the vault found wrong with the template, and a name another template carries.
 * The errors found against the template are listed, and the error for a name being typed is shown at the box.
 */
export const WhatIsWrongWithIt: Story = {
  args: { corpus: 'something wrong with it' },
}
