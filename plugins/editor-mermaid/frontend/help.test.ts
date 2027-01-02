import mermaid from 'mermaid'
import { expect, it } from 'vitest'
import help from '../help/diagrams.md?raw'

const examples = [...help.matchAll(/^```mermaid\n([\s\S]*?)^```$/gm)].map((match) => match[1] ?? '')

it('reads every Mermaid block of the help', () => {
  expect(examples).toHaveLength(help.split('\n```mermaid\n').length - 1)
  expect(examples.length).toBeGreaterThan(0)
})

it.each(examples)('parses the example %s', async (example) => {
  await expect(mermaid.parse(example)).resolves.toBeTruthy()
})
