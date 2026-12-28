/**
 * Tab kinds created dynamically for plugins and readers.
 */
import {
  computed,
  defineComponent,
  onBeforeUnmount,
  onMounted,
  ref,
  shallowReactive,
  shallowRef,
  type Component,
} from 'vue'
import {
  isNotePath,
  type EditorHandle,
  type PluginContext,
  type ReaderRegistration,
  type TabKindRegistration,
} from '@numen/plugin-sdk'
import type { PluginStyles } from '../styles'
import {
  getReaderKindId,
  type AnyTabKind,
  type TabKind,
  type TabKindAddress,
  type TabKindDisplay,
  type TabKindEvents,
} from './tabKinds'
import {
  attachPluginRoot,
  extractFilename,
  parsePluginComponent,
  parseTitle,
  renderFallback,
  renderPaneContent,
  renderWrapper,
  stripMarkdownExtension,
  useCapturedError,
  type PluginComponentSource,
} from './pane/pluginView'
import { createReaderState, getReaderOpenTab, type ReaderState } from './readerTabState'
import { createLineReveal } from './customTabReveal'
import { createNoteWriter, startNoteRead } from './customTabNote'
import type { TabKindHost } from './noteHost'
import { pickDeclaredParts, type DeclaredParts } from './pluginTabKind'
import { createBufferedNoteState } from './customTabBuffer'

/** What a pane takes of its host: the stylesheets it adopts, and the name and the context of its plugin. */
interface PaneHost {
  readonly styles: PluginStyles
  readonly pluginName?: string | undefined
  readonly getContext?: (() => PluginContext | undefined) | undefined
}

function createPluginPaneWrapper(
  pluginId: string,
  rawComponent: PluginComponentSource,
  host: PaneHost,
): Component {
  const { styles, pluginName = pluginId, getContext } = host
  const component = parsePluginComponent(rawComponent)
  const sanitizedId = pluginId.replace(/[^a-zA-Z0-9_-]/g, '-')
  const classes = {
    wrapper: `plugin-pane-wrapper plugin-pane-${sanitizedId}`,
    container: `plugin-view-container plugin-view-${sanitizedId}`,
  }

  return defineComponent({
    // Stryker disable next-line StringLiteral: Vue component debug name
    name: `PluginPaneWrapper[${pluginId}]`,
    // Stryker disable next-line ObjectLiteral,BooleanLiteral: Vue prop descriptor
    props: { state: { type: null, required: true } },
    setup(props) {
      const error = useCapturedError()
      const hostEl = shallowRef<HTMLElement | null>(null)
      const shadowRoot = shallowRef<ShadowRoot | null>(null)
      const isReady = ref(false)
      let releaseStyle: (() => void) | undefined

      onMounted(() => {
        shadowRoot.value = attachPluginRoot(hostEl.value)
        if (shadowRoot.value) releaseStyle = styles.adopt(pluginId, shadowRoot.value)
        isReady.value = true
      })
      onBeforeUnmount(() => releaseStyle?.())

      return () => {
        if (error.value) return renderFallback(pluginName, error.value)
        const content = isReady.value
          ? renderPaneContent({
              pluginId,
              component,
              styles,
              state: props.state,
              shadowRoot: shadowRoot.value,
              containerClass: classes.container,
              context: getContext?.(),
              hasAdoptedStyle: releaseStyle !== undefined,
            })
          : null
        return renderWrapper({ wrapperClass: classes.wrapper, pluginId, hostEl, content })
      }
    },
  })
}

const createExtensionTest = (extensions: readonly string[]) => {
  const accepted = new Set(
    extensions.map((ext) => (ext.startsWith('.') ? ext.slice(1) : ext).toLowerCase()),
  )
  return (path: string): boolean => {
    const name = extractFilename(path)
    const dot = name.lastIndexOf('.')
    return dot > 0 && accepted.has(name.slice(dot + 1).toLowerCase())
  }
}

/**
 * What a reader takes of its host: what its pane takes, the title of its tab kind, and the extensions
 * of the files it shows, each with or without its dot.
 */
interface ReaderHost extends PaneHost {
  readonly getKindTitle: () => string
  readonly extensions: readonly string[]
}

export function createReaderTabKind(
  pluginId: string,
  registration: ReaderRegistration,
  host: ReaderHost,
): AnyTabKind {
  const kindId = getReaderKindId(registration.id)
  const display: TabKindDisplay<ReaderState> = {
    onShow: (state) => {
      state.measure()
      state.focusTab()
    },
    ...(registration.icon ? { icon: registration.icon } : {}),
  }
  const kind: TabKind<ReaderState> = {
    kind: kindId,
    pluginId,
    open: (targetPath, _id, saved) => createReaderState(pluginId, targetPath, saved),
    pane: createPluginPaneWrapper(pluginId, registration.component, host),
    // A reader may keep the title as a ref, which the state of a tab does not unwrap.
    getTitle: (state) =>
      parseTitle(state.title) || extractFilename(state.path) || host.getKindTitle(),
    display,
    events: {
      onClose: (state) => state.close(),
      onDiscard: (state) => state.discard(),
    },
    address: {
      getState: (state) => state.place ?? undefined,
      getIdentity: (targetPath) => targetPath,
      canShow: createExtensionTest(host.extensions),
      getTarget: (state) => ({ file: state.path, path: state.path, title: state.title }),
      getOpenTab: getReaderOpenTab,
    },
  }
  return kind
}

interface CustomTabStateDeps {
  readonly pluginId: string
  readonly hostDeps?: Pick<TabKindHost, 'kinds'> | undefined
}

function createCustomTabState(targetPath: string, deps: CustomTabStateDeps) {
  const defaultName = stripMarkdownExtension(extractFilename(targetPath))
  const noteRef = ref({ path: targetPath, body: '' })
  const errorMessageRef = ref('')
  const isLoading = ref(false)
  let currentPath = targetPath
  let hasEdited = false
  const lines = createLineReveal()
  let write = createNoteWriter(targetPath, deps.hostDeps?.kinds.writeNote, errorMessageRef)

  const readAt = (pathToRead: string): void => {
    const readNote = deps.hostDeps?.kinds.readNote
    if (!readNote) return
    isLoading.value = true
    startNoteRead(pathToRead, readNote, {
      note: noteRef,
      errorMessage: errorMessageRef,
      isLoading,
      hasEdited: () => hasEdited || currentPath !== pathToRead,
    })
  }

  readAt(targetPath)

  const state = shallowReactive({
    at: targetPath,
    path: targetPath,
    pluginId: deps.pluginId,
    title: defaultName,
    note: noteRef,
    errorMessage: errorMessageRef,
    isLoading,
    body: computed(() => noteRef.value.body),
    attachEditor: (attached: EditorHandle | null): Promise<void> => lines.attach(attached),
    revealLine: lines.reveal,
    measure: lines.measure,
    updateBody: (body: string) => {
      hasEdited = true
      noteRef.value = { path: currentPath, body }
      write(body)
    },
    save: () => {
      if (isLoading.value && !hasEdited) return
      write(noteRef.value.body)
    },
    navigate: (nextPath: string, nextTitle?: string) => {
      if (!nextPath || nextPath === currentPath) return
      currentPath = nextPath
      hasEdited = false
      state.at = nextPath
      state.path = nextPath
      state.title = resolveTargetTitle(nextTitle, stripMarkdownExtension(extractFilename(nextPath)))
      errorMessageRef.value = ''
      noteRef.value = { path: nextPath, body: '' }
      write = createNoteWriter(nextPath, deps.hostDeps?.kinds.writeNote, errorMessageRef)
      readAt(nextPath)
    },
  })
  return state
}

function resolveTargetTitle(title?: string, defaultName?: string, fallback = ''): string {
  return title || defaultName || fallback
}

type CustomTabState =
  ReturnType<typeof createCustomTabState> | ReturnType<typeof createBufferedNoteState>

function resolveCustomTabTarget(state: CustomTabState, kindTitle: string) {
  const defaultName = stripMarkdownExtension(extractFilename(state.path))
  const title = resolveTargetTitle(state.title, defaultName, kindTitle)

  return {
    ...(state.path ? { file: state.path, path: state.path } : {}),
    title,
  }
}

function notifyCustomTabShown(
  state: CustomTabState,
  id: string | undefined,
  deps: Pick<TabKindHost, 'window'>,
): void {
  state.measure()
  if (!id) return
  if (state.path) deps.window.getWorkspace()?.files.syncPath(id, state.path, state.title)
}

/** The closing of the tabs of a note editor, whose text is in the window's store of open notes. */
const NOTE_EDITOR_EVENTS: TabKindEvents<CustomTabState> = {
  onClose: (state) => ('close' in state ? state.close() : Promise.resolve(true)),
  onDiscard: (state) => {
    if ('discard' in state) state.discard()
  },
}

/** What a custom tab kind reads of the window, the title of the kind, the name and the context of its plugin, and whether it edits notes. */
type CustomTabKindDeps = Pick<TabKindHost, 'window' | 'kinds' | 'vault'> & {
  readonly styles: PluginStyles
  readonly pluginName?: string | undefined
  readonly getKindTitle: () => string
  readonly getContext?: (() => PluginContext | undefined) | undefined
  readonly isNoteEditor?: boolean
}

/** What a custom tab kind takes of its registration: the kind and pane, and the hooks the window takes unchanged. */
export interface CustomTabRegistration extends Pick<TabKindRegistration, 'kind' | 'component'> {
  readonly declared: DeclaredParts<object>
}

export function pickCustomTabParts(registration: TabKindRegistration): CustomTabRegistration {
  const { kind, component } = registration
  return {
    kind,
    component,
    declared: pickDeclaredParts(registration),
  }
}

/** isNoteEditor marks a kind the manifest declares as the editor of the text of a note: its tabs hold the note in the store of open notes. */
export function createCustomTabKind(
  pluginId: string,
  registration: CustomTabRegistration,
  deps: CustomTabKindDeps,
): AnyTabKind {
  const { declared } = registration
  const getKindTitle = () => deps.getKindTitle() || registration.kind
  const display: TabKindDisplay<CustomTabState> = {
    onShow: (state, id) => notifyCustomTabShown(state, id, deps),
    ...declared.display,
  }
  const address: TabKindAddress<CustomTabState> = {
    getIdentity: (targetPath) => targetPath || registration.kind,
    canShow: isNotePath,
    navigate: (state, targetPath, title) => {
      if (!isNotePath(targetPath)) return
      state.navigate(targetPath, title)
    },
    getTarget: (state) => resolveCustomTabTarget(state, getKindTitle()),
    getOpenTab: (state) => ({ path: state.path }),
    ...declared.address,
  }
  const kind: TabKind<CustomTabState> = {
    kind: registration.kind,
    pluginId,
    open: (targetPath, id) => {
      const buffer = deps.isNoteEditor ? deps.kinds.getNoteBuffer() : undefined
      if (!buffer) return createCustomTabState(targetPath, { pluginId, hostDeps: deps })
      return createBufferedNoteState(
        { targetPath, id, buffer },
        {
          pluginId,
          deps,
        },
      )
    },
    pane: createPluginPaneWrapper(pluginId, registration.component, deps),
    getTitle: (state) =>
      state.title || stripMarkdownExtension(extractFilename(state.path)) || getKindTitle(),
    display,
    events: deps.isNoteEditor ? { ...declared.events, ...NOTE_EDITOR_EVENTS } : declared.events,
    address,
  }
  return kind
}
