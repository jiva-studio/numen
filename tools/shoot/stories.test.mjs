/**
 * The walk over the story files reads the tree, and names each story as Storybook does.
 */
import assert from 'node:assert/strict'
import { mkdir, mkdtemp, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import test from 'node:test'
import { modules } from '../shared/modules.mjs'
import { readStories } from './shots.mjs'

/**
 * A walk that read the wrong folders finds nothing, so the stories it must have found are named:
 * one from the library, one from the shell, one from a window and one from a plugin, with the
 * Storybook each is drawn in.
 */
test('every story the tree declares is found where it stands', async () => {
  const declared = await readStories()
  for (const [one, book] of [
    ['components-common-controls-menu--grouped', 'ui'],
    ['components-desktop-workspace-layout--crowded', 'shell'],
    ['screenshots-desktop-manual-settings--settings', 'editor'],
    ['screenshots-desktop-manual-flashcards-window--cards-due', 'plugins'],
  ]) {
    assert.equal(declared.get(one), book, `${one} is declared in the ${book} Storybook`)
  }
})

/** A tree with every folder the walk reads and one story file in the components' library. */
const plantTree = async (text) => {
  const at = await mkdtemp(join(tmpdir(), 'stories-'))
  for (const folder of [...modules.map((one) => one.written), 'plugins']) {
    await mkdir(join(at, folder), { recursive: true })
  }
  await writeFile(join(at, 'libs/ui/components/src/Shed.stories.ts'), text)
  return at
}

test('the stories of another tree are read from its folders', async () => {
  const at = await plantTree(
    "const meta: Meta = { title: 'Garden/Shed' }\nexport default meta\nexport const Tools: Story = {}\n",
  )
  try {
    assert.deepEqual([...(await readStories(at))], [['garden-shed--tools', 'ui']])
  } finally {
    await rm(at, { recursive: true, force: true })
  }
})

test('a story file whose title cannot be read stops the walk', async () => {
  const at = await plantTree('const meta: Meta = { title: TITLE }\nexport default meta\nexport const Tools: Story = {}\n')
  try {
    await assert.rejects(readStories(at), /Shed\.stories\.ts has no literal title in its meta/)
  } finally {
    await rm(at, { recursive: true, force: true })
  }
})

test('a story in a comment or in a text is not declared', async () => {
  const at = await plantTree(
    [
      "const meta: Meta = { title: 'Garden/Shed' }",
      'export default meta',
      'export const Tools: Story = {}',
      '/*',
      'export const Seeds: Story = {}',
      '*/',
      'const SOURCE = `',
      'export const Rakes: Story = {}',
      '`',
    ].join('\n'),
  )
  try {
    assert.deepEqual([...(await readStories(at))], [['garden-shed--tools', 'ui']])
  } finally {
    await rm(at, { recursive: true, force: true })
  }
})
