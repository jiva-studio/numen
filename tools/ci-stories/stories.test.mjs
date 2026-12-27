/** A story has the id Storybook gives it. */
import assert from 'node:assert/strict'
import test from 'node:test'
import { getStoryId } from './stories.mjs'

test('a story id is the title and the export name in lower case and dashes', () => {
  assert.equal(
    getStoryId('Plugins/Flashcards Studio/Due count', 'FarTooMany'),
    'plugins-flashcards-studio-due-count--far-too-many',
  )
  assert.equal(getStoryId('Components/Desktop/Palette', 'Nesting'), 'components-desktop-palette--nesting')
})
