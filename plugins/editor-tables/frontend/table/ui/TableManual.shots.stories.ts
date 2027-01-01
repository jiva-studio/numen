import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { renderTable } from './fixtures/table'

const meta: Meta = {
  title: 'Screenshots/Desktop/Manual/Table',
  parameters: { layout: 'fullscreen', reach: { keeps: 'Escape returns focus to the editor' } },
  render: renderTable,
}

export default meta

export const Table: StoryObj = {
  tags: ['screenshot'],
  parameters: { screenshot: [{ name: 'table', app: 'docs' }] },
}
