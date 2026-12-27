/**
 * The views plugins declare for other plugins, and the instances of them mounted into the elements of
 * the plugins that mount them.
 *
 * One plugin at a time draws a capability: a second registration of it throws. A mount waits for a
 * declaration of its capability, which starts the plugin that declares it, and goes back to waiting
 * when the plugin that drew it is disposed. Each view is its own Vue application, given the mounting plugin's context as
 * its `context` prop and, for a capability the window keeps state for, that state as its `state` prop, behind the
 * stylesheet of the plugin that declared it.
 */
import { createApp, effectScope, type App, type Component, type EffectScope } from 'vue'
import type { Disposable, MountedView } from '@numen/plugin-sdk'
import type { ContributionMatch } from './loading'
import type { PluginStyles, StyleRoot } from './styles'

/** A view as the registry keeps it. The registry matches capabilities by name and knows no list of them. */
export interface DeclaredViewRegistration {
  readonly capability: string
  readonly component: Component
}

interface DeclaredView {
  readonly pluginId: string
  readonly vaultPermissions: readonly string[]
  readonly registration: DeclaredViewRegistration
}

interface ViewInstance {
  readonly view: DeclaredView
  readonly app: App
  readonly nodes: readonly HTMLElement[]
  readonly release?: (() => void) | undefined
  readonly exposed: { focus?: () => void }
}

/**
 * What a mounting plugin holds. For a view kind with no permissions of its own (`inherits`), the mount
 * also needs every vault permission the registering plugin holds, because the view reads through
 * the services of that plugin.
 */
export interface MountAccess {
  readonly inherits: boolean
  readonly permissions: readonly string[]
  readonly requirePerm: (permission: string, operation: string) => void
}

interface Mount {
  readonly capability: string
  readonly access: MountAccess
  readonly element: HTMLElement
  readonly context: object
  readonly state: object | undefined
  readonly scope: EffectScope
  instance?: ViewInstance | undefined
}

function createRoot(): HTMLElement {
  const root = document.createElement('div')
  root.className = 'plugin-view'
  Object.assign(root.style, {
    display: 'flex',
    flexDirection: 'column',
    flex: '1 1 0%',
    minWidth: '0',
    minHeight: '0',
  })
  return root
}

function createStyle(styles: PluginStyles, pluginId: string): HTMLElement[] {
  const href = styles.getUrl(pluginId)
  if (!href) return []
  const link = document.createElement('link')
  link.rel = 'stylesheet'
  link.href = href
  link.dataset['pluginId'] = pluginId
  return [link]
}

function isAllowed(mount: Mount, view: DeclaredView): boolean {
  const { inherits, permissions } = mount.access
  return !inherits || view.vaultPermissions.every((one) => permissions.includes(one))
}

function drawView(styles: PluginStyles, mount: Mount, view: DeclaredView): ViewInstance {
  const root = createRoot()
  const release = styles.adopt(view.pluginId, mount.element.getRootNode() as StyleRoot)
  const nodes = release ? [root] : [...createStyle(styles, view.pluginId), root]
  mount.element.append(...nodes)
  const props = mount.state ? { context: mount.context, state: mount.state } : { context: mount.context }
  const app = createApp(view.registration.component, props)
  try {
    const exposed = app.mount(root) as { focus?: () => void }
    return { view, app, nodes, exposed, release }
  } catch (error) {
    for (const node of nodes) node.remove()
    release?.()
    throw error
  }
}

function eraseView(mount: Mount): void {
  if (!mount.instance) return
  mount.instance.app.unmount()
  for (const node of mount.instance.nodes) node.remove()
  mount.instance.release?.()
  mount.instance = undefined
}

/**
 * Starts the plugins that declare a capability under `contributes.viewCapabilities`. A start reports
 * its own failure, and the mount goes on waiting.
 */
export interface ViewRegistryDeps {
  readonly styles: PluginStyles
  readonly startPluginsOf?: (match: ContributionMatch) => Promise<void>
  readonly createViewState?: ViewStateFactory
}

/**
 * Makes the state the window keeps for a mount of a capability, or nothing for a capability it keeps
 * none for. It runs in an effect scope that stops when the mount is disposed, and throws where the
 * window cannot keep the state, which refuses the mount.
 */
export type ViewStateFactory = (capability: string, context: object) => object | undefined

function createMountState(
  deps: ViewRegistryDeps,
  capability: string,
  context: object,
): { readonly scope: EffectScope; readonly state: object | undefined } {
  const scope = effectScope(true)
  try {
    return { scope, state: scope.run(() => deps.createViewState?.(capability, context)) }
  } catch (error) {
    scope.stop()
    throw error
  }
}

function requireInheritedPermissions(access: MountAccess, view: DeclaredView | undefined): void {
  for (const permission of access.inherits ? (view?.vaultPermissions ?? []) : []) {
    access.requirePerm(permission, 'mountView')
  }
}

function openMount(
  deps: ViewRegistryDeps,
  request: Pick<Mount, 'capability' | 'element' | 'context' | 'access'>,
  draw: (mount: Mount) => void,
): Mount {
  const { scope, state } = createMountState(deps, request.capability, request.context)
  const mount: Mount = { ...request, state, scope }
  try {
    draw(mount)
  } catch (error) {
    scope.stop()
    throw error
  }
  return mount
}

function startDeclaringPlugins(deps: ViewRegistryDeps, capability: string): void {
  deps
    .startPluginsOf?.((manifest) =>
      (manifest.contributes?.viewCapabilities ?? []).includes(capability),
    )
    .catch(() => undefined)
}

function requireFreeCapability(
  declared: readonly DeclaredView[],
  pluginId: string,
  capability: string,
): void {
  const registrant = declared.find((one) => one.registration.capability === capability)
  if (!registrant) return
  throw new Error(
    `Plugin "${pluginId}" registers a view of "${capability}", which plugin "${registrant.pluginId}" already draws`,
  )
}

export function createViewRegistry(deps: ViewRegistryDeps) {
  const declared: DeclaredView[] = []
  const mounts = new Set<Mount>()

  const draw = (mount: Mount) => {
    const view = declared.find((one) => one.registration.capability === mount.capability)
    if (view && isAllowed(mount, view)) mount.instance = drawView(deps.styles, mount, view)
  }

  const registerView = (
    pluginId: string,
    registration: DeclaredViewRegistration,
    permissions: readonly string[] = [],
  ): Disposable => {
    requireFreeCapability(declared, pluginId, registration.capability)
    const vaultPermissions = permissions.filter((one) => one.startsWith('vault:'))
    const view: DeclaredView = { pluginId, vaultPermissions, registration }
    declared.push(view)
    const dispose = () => {
      const index = declared.indexOf(view)
      if (index === -1) return
      declared.splice(index, 1)
      for (const mount of mounts) {
        if (mount.instance?.view !== view) continue
        eraseView(mount)
        draw(mount)
      }
    }
    try {
      for (const mount of mounts) if (!mount.instance) draw(mount)
    } catch (error) {
      dispose()
      throw error
    }
    return { dispose }
  }

  const mountView = (
    capability: string,
    element: HTMLElement,
    ...[context, access]: [context: object, access: MountAccess]
  ): MountedView => {
    const declaredView = declared.find((one) => one.registration.capability === capability)
    requireInheritedPermissions(access, declaredView)
    const mount = openMount(deps, { capability, element, context, access }, draw)
    mounts.add(mount)
    if (!declaredView) startDeclaringPlugins(deps, capability)
    return {
      focus: () => mount.instance?.exposed.focus?.(),
      dispose: () => {
        mounts.delete(mount)
        eraseView(mount)
        mount.scope.stop()
      },
    }
  }

  return { registerView, mountView }
}

export type ViewRegistry = ReturnType<typeof createViewRegistry>
