import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor } from 'storybook/test'
import { renderTable } from './fixtures/table'

const meta: Meta = {
  title: 'Plugins/Tables/Table',
  parameters: { layout: 'fullscreen', reach: { keeps: 'Escape returns focus to the editor' } },
  render: renderTable,
}

export default meta
type Story = StoryObj

export const TableTypedInto: Story = {
  tags: ['behavior'],
  play: async ({ canvasElement }) => {
    const cells = canvasElement.querySelectorAll<HTMLElement>('.cm-table .cm-cell')
    await expect(cells).toHaveLength(9)
    const first = cells[0]
    const body = cells[3]
    if (!first || !body) throw new Error('The table has no cells')
    first.focus()
    await userEvent.tab()
    await expect(document.activeElement).toBe(cells[1])
    const context = await import('vitest/browser')
    await context.userEvent.fill(body, 'Enthalpy')
    const written = canvasElement.querySelector('[data-source]')
    await waitFor(() => expect(written).toHaveTextContent('| Enthalpy | parent | 1865 |'))
    await expect(written).toHaveTextContent('| Temperature | child | 1848 |')
    await expect(canvasElement.querySelector('.cm-table')).toBeInTheDocument()
  },
}

export const TableCaret: Story = {
  tags: ['behavior'],
  play: async ({ canvasElement }) => {
    if (!('__vitest_browser__' in window)) return
    const { userEvent: browser } = await import('vitest/browser')
    const cell = canvasElement.querySelector<HTMLElement>('.cm-table tbody .cm-cell')
    if (!cell) throw new Error('The table has no cells')
    cell.focus()
    await browser.keyboard('{End}{ArrowLeft}{ArrowLeft}abc')
    await expect(cell.textContent).toBe('Entroabcpy')
    await expect(canvasElement.querySelector('[data-source]')).toHaveTextContent('| Entroabcpy |')
    await browser.keyboard('{Backspace}d')
    await expect(cell.textContent).toBe('Entroabdpy')
    await expect(canvasElement.querySelector('[data-source]')).toHaveTextContent('| Entroabdpy |')
  },
}

export const TableGrown: Story = {
  tags: ['behavior'],
  play: async ({ canvasElement }) => {
    const addColumn = canvasElement.querySelector<HTMLElement>('.cm-add-column')
    if (!addColumn) throw new Error('The table has no column control')
    await userEvent.click(addColumn)
    await waitFor(() =>
      expect(canvasElement.querySelectorAll('.cm-table thead .cm-cell')).toHaveLength(4),
    )
    const addRow = canvasElement.querySelector<HTMLElement>('.cm-add-row')
    if (!addRow) throw new Error('The table has no row control')
    await userEvent.click(addRow)
    await waitFor(() =>
      expect(canvasElement.querySelectorAll('.cm-table tbody tr')).toHaveLength(3),
    )
    const rows = canvasElement.querySelectorAll<HTMLElement>('.cm-table tbody tr')
    await expect(rows[2]?.offsetHeight).toBe(rows[1]?.offsetHeight)
    await expect(canvasElement.querySelector('[data-source]')).toHaveTextContent('Temperature')
  },
}
