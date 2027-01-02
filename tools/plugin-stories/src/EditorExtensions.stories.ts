import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor } from 'storybook/test'
import { onBeforeUnmount } from 'vue'
import { createEditorHost } from './fixtures/editorHost'
import { getEditorPluginId } from './fixtures/editorPlugins'

const meta: Meta = {
  title: 'Components/Common/Controls/Markdown note editor',
  parameters: {
    frame: { place: 'tab', tab: { title: 'Lake survey' }, files: false },
    reach: { keeps: 'Escape hands Tab back to the page' },
  },
  loaders: [
    async ({ parameters }) => {
      const host = createEditorHost(
        parameters.frame.place === 'phone' ? 'mobile.notes' : 'desktop.notes',
        {
          hasCopies: parameters.hasCopies === true,
          hasTasks: parameters.hasTasks === true,
          isCalloutOpen: parameters.isCalloutOpen === true,
          sample: parameters.sample,
        },
      )
      return { host, ...(await host.openNote()) }
    },
  ],
  render: (_, { loaded }) => ({
    components: { EditorPane: loaded.pane },
    setup() {
      onBeforeUnmount(() => loaded.host.close())
      return { state: loaded.state, original: loaded.original }
    },
    template: loaded.original
      ? `<div style="display:grid;grid-template-columns:1fr 1fr;height:100%;min-height:0">
          <EditorPane :state="state" />
          <EditorPane :state="original" />
        </div>`
      : '<EditorPane :state="state" />',
  }),
}

export default meta
type Story = StoryObj

function getEditor(canvas: HTMLElement): HTMLElement {
  const editor = canvas
    .querySelector('.plugin-pane-wrapper')
    ?.shadowRoot?.querySelector<HTMLElement>('.cm-content')
  if (!editor) throw new Error('The note editor is missing')
  return editor
}

async function checkExtensions(editor: HTMLElement) {
  await waitFor(
    async () => {
      await expect(editor.querySelector('.cm-table td')).toHaveTextContent('North shore')
      await expect(
        editor.querySelector<HTMLImageElement>('.cm-picture img')?.naturalWidth,
      ).toBeGreaterThan(0)
      await expect(editor.querySelector('.cm-callout-title')).toBeInTheDocument()
      await expect(editor.querySelector('svg[id^="numen-mermaid-"]')).toBeInTheDocument()
      await expect(editor.querySelectorAll('.katex')).toHaveLength(2)
      await expect(editor.querySelector('.cm-embed .cm-content')).toHaveTextContent(
        'wind picked up',
      )
    },
    { timeout: 10000 },
  )
}

/** The survey in a desktop tab, with the six extensions active together. */
export const LakeSurvey: Story = {
  parameters: { isCalloutOpen: true },
  play: async ({ canvasElement, loaded }) => {
    const editor = getEditor(canvasElement)
    await checkExtensions(editor)
    await expect(editor).toHaveTextContent('The water was still')
    if (!('__vitest_browser__' in window)) return
    const { userEvent } = await import('vitest/browser')
    const before = loaded.host.readBody()
    editor.focus()
    await userEvent.keyboard('{End}')
    await userEvent.keyboard('x')
    await waitFor(() => expect(loaded.host.readBody()).toContain('Lake surveyx'))
    await userEvent.keyboard('{Backspace}')
    await waitFor(() => expect(loaded.host.readBody()).toBe(before))
  },
}

/** The same note in a narrow phone editor. */
export const PhoneSurvey: Story = {
  parameters: {
    isCalloutOpen: true,
    frame: { place: 'phone', tab: { title: 'Lake survey' }, isPhoneEditor: true },
  },
  play: async ({ canvasElement }) => {
    const editor = getEditor(canvasElement)
    await checkExtensions(editor)
    if (!('__vitest_browser__' in window)) return
    const getTitle = () => {
      const title = editor.querySelector<HTMLElement>('.cm-callout-title')
      if (!title) throw new Error('The callout is missing')
      return title
    }
    await userEvent.click(getTitle())
    await waitFor(() => expect(editor).not.toHaveTextContent('The water was still'))
    await userEvent.click(getTitle())
    await waitFor(() => expect(editor).toHaveTextContent('The water was still'))
  },
}

const stations = Array.from({ length: 16 }, (_, index) => `Station ${index + 1}`)
const readings = stations.map((_, index) => `x_{${index + 1}}`).join(' + ')

export const WideContent: Story = {
  tags: ['behavior'],
  parameters: {
    frame: { place: 'phone', tab: { title: 'Lake survey' }, isPhoneEditor: true },
    sample: [
      '# Lake survey',
      '![Lake|1200](lake.png)',
      `$$\n${readings}\n$$`,
      `The sum is $${readings}$.`,
      `\`\`\`mermaid\nflowchart LR\n  ${stations.map((_, index) => `s${index}`).join(' --> ')}\n\`\`\``,
      [
        `| ${stations.join(' | ')} |`,
        `| ${stations.map(() => '---').join(' | ')} |`,
        `| ${stations.map(() => 'Depth').join(' | ')} |`,
      ].join('\n'),
    ].join('\n\n'),
  },
  play: async ({ canvasElement }) => {
    const editor = getEditor(canvasElement)
    const page = editor.closest<HTMLElement>('.cm-scroller')
    if (!page) throw new Error('The editor is missing its scroll area')
    // The phone application insets blocks by the gutter of the text.
    editor.style.setProperty('--editor-block-gutter', '24px')
    await waitFor(
      async () => {
        const image = editor.querySelector<HTMLImageElement>('.cm-picture img')
        await expect(image?.naturalWidth).toBeGreaterThan(0)
        await expect(image?.clientWidth).toBeLessThanOrEqual(editor.clientWidth)
        const diagram = editor.querySelector('svg[id^="numen-mermaid-"]')
        const blocks = [
          editor.querySelector<HTMLElement>('.cm-table-scroll'),
          editor.querySelector('.katex-display')?.closest<HTMLElement>('.cm-scroll-block'),
          editor.querySelector<HTMLElement>('.cm-inline-math'),
        ]
        const scrollBlock = diagram?.closest<HTMLElement>('.cm-scroll-block')
        if (!diagram || !scrollBlock) throw new Error('The diagram is missing')
        await expect(scrollBlock.scrollWidth).toBe(scrollBlock.clientWidth)
        // A wide block clips at the edges of the page.
        for (const block of [blocks[0], blocks[1], scrollBlock]) {
          const edges = block?.getBoundingClientRect()
          await expect(edges?.left).toBeCloseTo(editor.getBoundingClientRect().left, 0)
          await expect(edges?.right).toBeCloseTo(editor.getBoundingClientRect().right, 0)
          // Its content starts where the text does.
          if (block) block.scrollLeft = 0
          const content = block?.querySelector('.cm-scroll-content > *')
          await expect(content?.getBoundingClientRect().left).toBeCloseTo(
            (edges?.left ?? 0) + 24,
            0,
          )
        }
        for (const block of blocks) {
          if (!block) throw new Error('A wide block is missing')
          await expect(block.scrollWidth).toBeGreaterThan(block.clientWidth)
          block.scrollLeft = block.scrollWidth
          await expect(block.scrollLeft).toBeGreaterThan(0)
        }
        await expect(page.scrollWidth).toBe(page.clientWidth)
        await expect(page.scrollLeft).toBe(0)
      },
      { timeout: 10000 },
    )
    const block = editor
      .querySelector('svg[id^="numen-mermaid-"]')
      ?.closest<HTMLElement>('.cm-scroll-block')
    const button = block?.querySelector('button')
    if (!block || !button) throw new Error('The diagram has no size button')
    await userEvent.click(button)
    await waitFor(() => expect(block.scrollWidth).toBeGreaterThan(block.clientWidth))
    block.scrollLeft = block.scrollWidth
    await expect(button.getBoundingClientRect().right).toBeLessThanOrEqual(
      page.getBoundingClientRect().right,
    )
    await userEvent.click(button)
    await waitFor(() => expect(block.scrollWidth).toBe(block.clientWidth))
  },
}

/** Editing a cell survives removing and restoring its table extension. */
export const KeepsCellEdits: Story = {
  tags: ['behavior'],
  play: async ({ canvasElement, loaded }) => {
    if (!('__vitest_browser__' in window)) return
    const { userEvent: browser } = await import('vitest/browser')
    const editor = getEditor(canvasElement)
    await checkExtensions(editor)
    const original = loaded.host.readBody()
    const cell = editor.querySelector<HTMLElement>('.cm-table td')
    if (!cell) throw new Error('The first cell is missing')
    cell.focus()
    await browser.keyboard('{End}x')
    await waitFor(() => expect(loaded.host.readBody()).toContain('| North shorex | 1.2 | 08:00 |'))
    const tables = getEditorPluginId('tables')
    await loaded.activation.deactivatePlugin(tables)
    await waitFor(async () => {
      await expect(editor.querySelector('.cm-table')).toBeNull()
      await expect(editor).toHaveTextContent('| North shorex | 1.2 | 08:00 |')
    })
    editor.focus()
    const isMac = /Mac|iPhone|iPad/u.test(navigator.platform)
    await browser.keyboard(isMac ? '{Meta>}z{/Meta}' : '{Control>}z{/Control}')
    await waitFor(() => expect(loaded.host.readBody()).toBe(original))
    await browser.keyboard(isMac ? '{Meta>}{Shift>}z{/Shift}{/Meta}' : '{Control>}y{/Control}')
    await waitFor(() => expect(loaded.host.readBody()).toContain('| North shorex | 1.2 | 08:00 |'))
    await loaded.activation.startPlugin(tables)
    await waitFor(() =>
      expect(editor.querySelector('.cm-table td')).toHaveTextContent('North shorex'),
    )
    const images = getEditorPluginId('images')
    await loaded.activation.deactivatePlugin(images)
    await waitFor(async () => {
      await expect(editor.querySelector('.cm-picture')).toBeNull()
      await expect(editor).toHaveTextContent('![The lake at sunrise](lake.png)')
    })
    await loaded.activation.startPlugin(images)
    await waitFor(async () => {
      await expect(
        editor.querySelector<HTMLImageElement>('.cm-picture img')?.naturalWidth,
      ).toBeGreaterThan(0)
      await expect(editor.querySelector('.cm-table td')).toHaveTextContent('North shorex')
    })
  },
}

/** An embedded section, a full copy and the open original share the log. */
export const EditsTheLog: Story = {
  tags: ['behavior'],
  parameters: { hasCopies: true },
  play: async ({ canvasElement, loaded }) => {
    if (!('__vitest_browser__' in window)) return
    const { userEvent: browser } = await import('vitest/browser')
    const editor = getEditor(canvasElement)
    await checkExtensions(editor)
    const getCopies = () => editor.querySelectorAll<HTMLElement>('.cm-embed .cm-content')
    const getOriginal = () =>
      canvasElement
        .querySelectorAll('.plugin-pane-wrapper')[1]
        ?.shadowRoot?.querySelector('.cm-content')
    await waitFor(async () => {
      await expect(getCopies()).toHaveLength(2)
      await expect(getCopies()[1]).toHaveTextContent('The depth gauge is in the boat.')
      await expect(getOriginal()).toHaveTextContent('The depth gauge is in the boat.')
    })
    const embedded = getCopies()[0]
    if (!embedded) throw new Error('The survey log is missing')
    const before = loaded.host.readBody()
    const log = loaded.host.readNoteBody('Survey log.md')
    const undo = /Mac|iPhone|iPad/u.test(navigator.platform)
      ? '{Meta>}z{/Meta}'
      : '{Control>}z{/Control}'
    embedded.focus()
    await browser.keyboard('{End}')
    await browser.keyboard('x')
    await waitFor(async () => {
      await expect(loaded.host.readNoteBody('Survey log.md')).toContain('x')
      await expect(getCopies()[1]).toHaveTextContent('x')
      await expect(getOriginal()).toHaveTextContent('x')
    })
    await expect(loaded.host.readNoteBody('Survey log.md')).toContain(
      'The depth gauge is in the boat.',
    )
    await expect(loaded.host.readBody()).toBe(before)
    editor.focus()
    await browser.keyboard('{End}')
    await browser.keyboard('y')
    await waitFor(() => expect(loaded.host.readBody()).toContain('Lake surveyy'))
    await browser.keyboard(undo)
    await waitFor(() => expect(loaded.host.readBody()).toBe(before))
    await expect(loaded.host.readNoteBody('Survey log.md')).toContain('x')
    embedded.focus()
    await browser.keyboard(undo)
    await waitFor(async () => {
      await expect(loaded.host.readNoteBody('Survey log.md')).toBe(log)
      await expect(getCopies()[1]).not.toHaveTextContent('x')
      await expect(getOriginal()).not.toHaveTextContent('x')
    })
    await expect(loaded.host.readBody()).toBe(before)
  },
}

/** Delete at the end of a folded title exposes the body and preserves the following blocks. */
export const EditsFoldedTitle: Story = {
  tags: ['behavior'],
  play: async ({ canvasElement, loaded }) => {
    if (!('__vitest_browser__' in window)) return
    const { userEvent: browser } = await import('vitest/browser')
    const editor = getEditor(canvasElement)
    await checkExtensions(editor)
    const line = editor.querySelector<HTMLElement>('.cm-callout')
    if (!line) throw new Error('The callout is missing')
    const original = loaded.host.readBody()
    await browser.click(line)
    await browser.keyboard('{End}x')
    await waitFor(() =>
      expect(loaded.host.readBody()).toBe(original.replace('Field notes', 'Field notesx')),
    )
    await expect(line.querySelector('.cm-callout-title')).toHaveAttribute('aria-expanded', 'false')
    await browser.keyboard('{Delete}')
    await waitFor(() => expect(editor).toHaveTextContent('The water was still'))
    await expect(loaded.host.readBody()).toBe(original.replace('Field notes', 'Field notesx'))
    await expect(editor.querySelector('svg[id^="numen-mermaid-"]')).toBeInTheDocument()
  },
}

export const SplitsFoldedTitle: Story = {
  tags: ['behavior'],
  play: async ({ canvasElement, loaded }) => {
    if (!('__vitest_browser__' in window)) return
    const { userEvent: browser } = await import('vitest/browser')
    const editor = getEditor(canvasElement)
    await checkExtensions(editor)
    const line = editor.querySelector<HTMLElement>('.cm-callout')
    if (!line) throw new Error('The callout is missing')
    const original = loaded.host.readBody()
    await browser.click(line)
    await browser.keyboard('{End}{Home}{Enter}')
    await waitFor(() =>
      expect(loaded.host.readBody()).toBe(original.replace('> [!note]-', '\n> [!note]-')),
    )
    const isMac = /Mac|iPhone|iPad/u.test(navigator.platform)
    await browser.keyboard(isMac ? '{Meta>}z{/Meta}' : '{Control>}z{/Control}')
    await waitFor(() => expect(loaded.host.readBody()).toBe(original))
    await browser.keyboard('{End}{ArrowLeft}{ArrowLeft}{ArrowLeft}{ArrowLeft}{ArrowLeft}{Enter}x')
    const expected = original.replace(
      'Field notes\n> The water was still at the start of the survey.',
      'Field\n> The water was still at the start of the survey.\nxnotes',
    )
    await waitFor(() => expect(loaded.host.readBody()).toBe(expected))
    await expect(editor).toHaveTextContent('xnotes')
    await expect(editor).not.toHaveTextContent('The water was still')
  },
}

/** The task stays editable inside the callout and keeps its state across folding. */
export const ChecksTaskInCallout: Story = {
  tags: ['behavior'],
  parameters: { hasTasks: true },
  play: async ({ canvasElement, loaded }) => {
    if (!('__vitest_browser__' in window)) return
    const editor = getEditor(canvasElement)
    await checkExtensions(editor)
    const getTitle = () => {
      const title = editor.querySelector<HTMLElement>('.cm-callout-title')
      if (!title) throw new Error('The callout is missing')
      return title
    }
    const getBox = () => editor.querySelector<HTMLInputElement>('.cm-todo-box')
    await expect(getBox()).toBeNull()
    getTitle().click()
    await waitFor(() => expect(getBox()).toBeEnabled())
    const box = getBox()
    if (!box) throw new Error('The task is missing')
    const before = loaded.host.readBody()
    box.click()
    await waitFor(async () => {
      await expect(getBox()).toBeChecked()
      await expect(loaded.host.readBody()).toBe(
        before.replace('> - [ ] Collect a sample', '> - [x] Collect a sample'),
      )
    })
    getTitle().click()
    await waitFor(() => expect(getBox()).toBeNull())
    getTitle().click()
    await waitFor(() => expect(getBox()).toBeChecked())
    await expect(editor.querySelector('.cm-table td')).toHaveTextContent('North shore')
  },
}

/** Labels, quoted formulas and repeated formulas share the same editor. */
export const RendersDiagramAndFormulas: Story = {
  tags: ['behavior'],
  play: async ({ canvasElement, loaded }) => {
    if (!('__vitest_browser__' in window)) return
    const editor = getEditor(canvasElement)
    await checkExtensions(editor)
    const source = [
      '# Survey',
      '',
      'The mean depth',
      '$$x^2$$',
      '',
      '> [!note] Field notes',
      '> $$',
      '> y^2',
      '> $$',
      '',
      '```mermaid',
      'flowchart LR',
      '  A["North<br/>shore"] --> B',
      '```',
      '',
      Array.from({ length: 50 }, (_, index) => `$x_{${index}}$`).join(' '),
    ].join('\n')
    loaded.state.updateBody(source)
    await waitFor(
      async () => {
        const lines = editor.querySelectorAll('svg text tspan')
        await expect(lines[0]).toHaveTextContent('North')
        await expect(lines[1]).toHaveTextContent('shore')
        await expect(lines[0]?.getAttribute('y')).not.toBe(lines[1]?.getAttribute('y'))
        await expect(editor.querySelectorAll('.katex-display')).toHaveLength(2)
        await expect(editor.querySelectorAll('.katex')).toHaveLength(52)
      },
      { timeout: 10000 },
    )
    await expect(editor.querySelector('.cm-render-error')).toBeNull()
    await expect(editor.querySelector('.katex + style, .katex-display + style')).toBeNull()
    await expect(loaded.host.readBody()).toBe(source)
  },
}

/** The source of a broken diagram and formula stays editable alongside the other blocks. */
export const RepairsInvalidSource: Story = {
  tags: ['behavior'],
  play: async ({ canvasElement, loaded }) => {
    if (!('__vitest_browser__' in window)) return
    const editor = getEditor(canvasElement)
    await checkExtensions(editor)
    const original = loaded.host.readBody()
    const broken = original
      .replace('flowchart LR', 'unknown diagram')
      .replace('d = (d_1 + d_2) / 2', '\\frac{1}{')
    loaded.state.updateBody(broken)
    await waitFor(
      async () => {
        const errors = editor.querySelectorAll('.cm-render-error')
        await expect(errors).toHaveLength(2)
        await expect(errors[0]).toHaveTextContent('unknown diagram')
        await expect(errors[1]).toHaveTextContent('\\frac{1}{')
        await expect(editor.querySelectorAll('.katex')).toHaveLength(1)
        await expect(editor.querySelector('.cm-table td')).toHaveTextContent('North shore')
      },
      { timeout: 10000 },
    )
    await expect(loaded.host.readBody()).toBe(broken)
    await expect(document.querySelector('[id^="dnumen-mermaid-"]')).toBeNull()
    loaded.state.updateBody(original)
    await checkExtensions(editor)
    await expect(editor.querySelector('.cm-render-error')).toBeNull()
  },
}

/** Clicking a rendered image, diagram or formula opens its source for editing. */
export const EditsRenderedSource: Story = {
  tags: ['behavior'],
  play: async ({ canvasElement, loaded }) => {
    if (!('__vitest_browser__' in window)) return
    const { userEvent: browser } = await import('vitest/browser')
    const editor = getEditor(canvasElement)
    await checkExtensions(editor)
    const image = editor.querySelector<HTMLImageElement>('.cm-picture img')
    if (!image) throw new Error('The image is missing')
    image.click()
    await waitFor(() => expect(editor).toHaveTextContent('![The lake at sunrise](lake.png)'))
    await browser.keyboard('{Home}{ArrowRight}{ArrowRight}View of ')
    await waitFor(() =>
      expect(loaded.host.readBody()).toContain('![View of The lake at sunrise](lake.png)'),
    )
    const diagram = editor.querySelector<SVGElement>('svg[id^="numen-mermaid-"]')
    if (!diagram) throw new Error('The diagram is missing')
    diagram.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await waitFor(() => expect(editor).toHaveTextContent('Shore --> Pier'))
    await browser.keyboard('{End}2')
    await waitFor(() => expect(loaded.host.readBody()).toContain('Shore --> Pier2'))
    const formula = editor.querySelector<HTMLElement>('.katex')
    if (!formula) throw new Error('The formula is missing')
    formula.click()
    await waitFor(() => expect(editor).toHaveTextContent('$d = (d_1 + d_2) / 2$'))
    await browser.keyboard('{End}{ArrowLeft}{ArrowLeft}{Backspace}3')
    await waitFor(() => expect(loaded.host.readBody()).toContain('$d = (d_1 + d_2) / 3$'))
    await browser.keyboard('{ArrowDown}')
    await waitFor(
      async () => {
        await expect(editor.querySelectorAll('.katex')).toHaveLength(2)
        await expect(editor.querySelector('.cm-picture img')).toHaveAttribute(
          'alt',
          'View of The lake at sunrise',
        )
        await expect(editor.querySelector('svg[id^="numen-mermaid-"]')).toHaveTextContent('Pier2')
      },
      { timeout: 10000 },
    )
  },
}

/** A page outside the declared origins keeps its link and its editable source. */
export const WebEmbedFallback: Story = {
  tags: ['behavior'],
  parameters: {
    frame: { place: 'phone', tab: { title: 'Lake survey' }, isPhoneEditor: true },
    sample: [
      '# Lake survey',
      '<iframe src="https://example.org/weather"></iframe>',
      '![Lake](lake.png)',
      '![[Survey log#Conditions]]',
    ].join('\n\n'),
  },
  play: async ({ canvasElement, loaded }) => {
    const editor = getEditor(canvasElement)
    const original = loaded.host.readBody()
    await waitFor(async () => {
      await expect(editor.querySelector('.cm-picture img')).toBeInTheDocument()
      await expect(editor.querySelector('.cm-embed .cm-content')).toHaveTextContent(
        'wind picked up',
      )
      await expect(editor.querySelector('.cm-web-embed a')).toHaveAttribute(
        'href',
        'https://example.org/weather',
      )
    })
    const embed = editor.querySelector<HTMLElement>('.cm-web-embed')
    if (!embed) throw new Error('Missing web embed')
    await expect(embed.querySelector('iframe')).toBeNull()
    await userEvent.click(embed)
    await waitFor(() =>
      expect(editor).toHaveTextContent('<iframe src="https://example.org/weather"></iframe>'),
    )
    await expect(loaded.host.readBody()).toBe(original)
  },
}
