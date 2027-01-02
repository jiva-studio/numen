import {
  createPluginHost,
  createPluginLoader,
  NO_COMMANDS,
  NO_KINDS,
  NO_PLUGINS,
  NO_SLOTS,
  NO_TABS,
  NO_VAULT,
  NO_WINDOW,
  NO_WORK,
  type AnyTabKind,
} from '@numen/plugin-host'
import { createEditorPlugins, pluginIds, todosId } from './editorPlugins'
import { createEditorAttachments } from './editorAttachments'
import { createNoteBuffer } from './noteBuffer'
import survey from './Lake survey.md?raw'
import log from './Survey log.md?raw'

const path = 'Lake survey.md'

export function createEditorHost(
  target: 'desktop.notes' | 'mobile.notes',
  {
    hasCopies,
    hasTasks,
    isCalloutOpen,
    sample,
  }: { hasCopies?: boolean; hasTasks?: boolean; isCalloutOpen?: boolean; sample?: string },
) {
  let body = sample ?? survey
  if (isCalloutOpen) body = body.replace('[!note]-', '[!note]+')
  if (hasCopies) body += '\n![[Survey log]]\n'
  if (hasTasks)
    body = body.replace(
      '> [!note]- Field notes',
      '> [!note]- Field notes\n> - [ ] Collect a sample',
    )
  const notes = new Map([
    [path, body],
    ['Survey log.md', log],
  ])
  const attachments = createEditorAttachments()
  const buffer = createNoteBuffer(notes)
  let editor: AnyTabKind | undefined
  const host = createPluginHost({
    window: { ...NO_WINDOW, target },
    plugins: {
      ...NO_PLUGINS,
      getEditorSettings: () => ({ lineNumbers: false, softWrap: true }),
    },
    commands: NO_COMMANDS,
    slots: NO_SLOTS,
    tabs: NO_TABS,
    vault: {
      ...NO_VAULT,
      getAttachments: () => attachments,
      resolveLink: (_, name) => Promise.resolve(notes.has(`${name}.md`) ? `${name}.md` : ''),
    },
    work: NO_WORK,
    kinds: {
      ...NO_KINDS,
      getNoteBuffer: () => buffer,
      registerKind: (kind) => {
        if (kind.kind === 'note') editor = kind
        return () => {
          if (kind === editor) editor = undefined
        }
      },
      readNote: (name) => Promise.resolve(notes.get(name)),
      writeNote: (name, body) => {
        notes.set(name, body)
        return Promise.resolve()
      },
    },
  })
  const loader = createPluginLoader({
    host: host.lifecycle,
    styles: host.slotViews.styles,
    ...createEditorPlugins(({ path, line, raw, isDone }) => {
      const note = buffer.getOpenNote('survey')
      const lines = note.body.split('\n')
      if (path !== note.path || lines[line - 1] !== raw) throw new Error('Task line changed')
      lines[line - 1] = raw.replace(isDone ? '[ ]' : '[x]', isDone ? '[x]' : '[ ]')
      buffer.setBody('survey', lines.join('\n'))
      return Promise.resolve()
    }),
  })

  const ids = hasTasks ? [...pluginIds, todosId] : pluginIds

  async function openNote() {
    await loader.trackPlugins(ids)
    await loader.start()
    for (const id of ids) await loader.activation.startPlugin(id)
    const [failure] = loader.status.getFailedPlugins()
    if (failure) throw failure.error
    if (!editor) throw new Error('Notes did not register an editor')
    return {
      pane: editor.pane,
      state: editor.open(path, 'survey'),
      original: hasCopies ? editor.open('Survey log.md', 'log') : undefined,
      activation: loader.activation,
    }
  }

  return {
    openNote,
    close: loader.close,
    readBody: () => notes.get(path),
    readNoteBody: (name: string) => notes.get(name),
  }
}
