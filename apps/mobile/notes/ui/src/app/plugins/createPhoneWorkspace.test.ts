/**
 * The window a plugin's tab is drawn in on the phone: the note it opens goes to the note sheet, and the note last
 * opened is the one in focus.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { createPhoneWorkspace } from './createPhoneWorkspace'

function createWorkspace(initialPath: string | null) {
  const lastPath = ref<string | null>(initialPath)
  const opened: string[] = []
  const selected: string[] = []
  const errors: string[] = []
  const workspace = createPhoneWorkspace({
    lastPath,
    readOpeningPath: async () => 'Cooking.md',
    open: (path) => opened.push(path),
    select: (path) => selected.push(path),
    showError: (text) => errors.push(text),
  })
  return { workspace, lastPath, opened, selected, errors }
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

  it('takes the note the vault opens with as the focus while it has none, as the first note of an empty vault', async () => {
    const { workspace, lastPath } = createWorkspace('')

    await workspace.window.readOpeningPath()

    expect(lastPath.value).toBe('Cooking.md')
    expect(workspace.window.openingPath.value).toBe('Cooking.md')
  })

  it('keeps the note in focus when it reads the note the vault opens with', async () => {
    const { workspace, lastPath } = createWorkspace('Bread.md')

    await workspace.window.readOpeningPath()

    expect(lastPath.value).toBe('Bread.md')
  })

  it('records the note the plex moved to as its focus, and links no tab, since the phone draws one plex', () => {
    const { workspace, selected } = createWorkspace('Cooking.md')

    expect(workspace.files.syncPath('plex-1', 'Bread.md')).toBe(false)
    expect(selected).toStrictEqual(['Bread.md'])
  })

  it('shows what a plugin reports as an error', () => {
    const { workspace, errors } = createWorkspace('Cooking.md')

    workspace.messages.showError('Bread could not be linked')

    expect(errors).toStrictEqual(['Bread could not be linked'])
  })

  it('writes what a plugin reports through its writer as an error', () => {
    const { workspace, errors } = createWorkspace('Cooking.md')

    workspace.messages.getWriter('plex')('Soup could not be moved')

    expect(errors).toStrictEqual(['Soup could not be moved'])
  })

  it('holds the notes dragged from a plugin tab, none at first', () => {
    const { workspace } = createWorkspace('Cooking.md')
    expect(workspace.dragged.paths.value).toStrictEqual([])

    workspace.dragged.setPaths(['Bread.md', 'Soup.md'])

    expect(workspace.dragged.paths.value).toStrictEqual(['Bread.md', 'Soup.md'])
  })

  it('gives no icon for a command', () => {
    const { workspace } = createWorkspace('Cooking.md')

    expect(workspace.icons.getCommand('plex.open')).toBeNull()
  })

  it('names today by the date of the phone, with two digits for the month and the day', () => {
    vi.useFakeTimers({ now: new Date(2026, 2, 5, 9, 30) })
    const { workspace } = createWorkspace('Cooking.md')

    expect(workspace.window.getToday()).toBe('2026-03-05')
  })
})

afterEach(() => {
  vi.useRealTimers()
})
