/**
 * The window a plugin's tab is drawn in on the phone: the note it opens goes to the note sheet, and the note last
 * opened is the one in focus.
 */
import { describe, expect, it } from 'vitest'
import { ref } from 'vue'
import { createPhoneWorkspace } from './createPhoneWorkspace'

function createWorkspace(initialPath: string | null) {
  const lastPath = ref<string | null>(initialPath)
  const opened: string[] = []
  const errors: string[] = []
  const workspace = createPhoneWorkspace({
    lastPath,
    readOpeningPath: async () => 'Cooking.md',
    open: (path) => opened.push(path),
    showError: (text) => errors.push(text),
  })
  return { workspace, lastPath, opened, errors }
}

describe('createPhoneWorkspace', () => {
  it('opens the note the plex asks to open', () => {
    const { workspace, opened } = createWorkspace('Cooking.md')

    workspace.files.open('Bread.md')
    workspace.files.openAt('Soup.md', [])

    expect(opened).toStrictEqual(['Bread.md', 'Soup.md'])
  })

  it('names the note last opened as the one the window opens with and the one in focus', () => {
    const { workspace, lastPath } = createWorkspace('Cooking.md')
    expect(workspace.window.openingPath.value).toBe('Cooking.md')
    expect(workspace.getNoteInFocus().path).toBe('Cooking.md')

    lastPath.value = 'Bread.md'

    expect(workspace.window.openingPath.value).toBe('Bread.md')
    expect(workspace.getNoteInFocus().path).toBe('Bread.md')
  })

  it('names no note while none was opened', () => {
    const { workspace } = createWorkspace(null)

    expect(workspace.window.openingPath.value).toBe('')
    expect(workspace.getNoteInFocus().path).toBe('')
  })

  it('is ready, and reads the note the vault opens with', async () => {
    const { workspace } = createWorkspace(null)

    expect(workspace.window.isReady.value).toBe(true)
    expect(await workspace.window.readOpeningPath()).toBe('Cooking.md')
  })

  it('links no tab, since the phone draws one plex', () => {
    const { workspace } = createWorkspace('Cooking.md')

    expect(workspace.files.syncPath('plex-1', 'Bread.md')).toBe(false)
  })

  it('shows what a plugin reports as an error', () => {
    const { workspace, errors } = createWorkspace('Cooking.md')

    workspace.messages.showError('Bread could not be linked')

    expect(errors).toStrictEqual(['Bread could not be linked'])
  })
})
