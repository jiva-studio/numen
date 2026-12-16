/**
 * The start of the plugins with an entry in a window slot, the only plugins a window starts with.
 * A window is drawn once they have started, or once INTERFACE_WAIT_MS has passed. A plugin of a
 * window slot that is not ready by then goes on starting and adds what it contributes when it is.
 */
import { INTERFACE_WAIT_MS } from './limits'

export interface InterfaceStartDeps<Loaded> {
  readonly ids: readonly string[]
  readonly isInterface: (id: string) => Promise<boolean>
  readonly load: (id: string) => Promise<Loaded>
  readonly start: (id: string, loaded: Loaded) => Promise<void>
}

export interface InterfaceStart {
  readonly started: Promise<void>
}

function createDeadline(): { readonly late: Promise<'late'>; readonly cancel: () => void } {
  let timer: ReturnType<typeof setTimeout> | undefined
  const late = new Promise<'late'>((resolve) => {
    timer = setTimeout(() => resolve('late'), INTERFACE_WAIT_MS)
  })
  return { late, cancel: () => clearTimeout(timer) }
}

async function startOnceKnown<Loaded>(
  deps: InterfaceStartDeps<Loaded>,
  id: string,
  isInterface: Promise<boolean>,
): Promise<void> {
  if (await isInterface) await deps.start(id, await deps.load(id))
}

/**
 * Starts the plugins of the window slots, all read at once and activated in the order of the list,
 * each after the one before it until INTERFACE_WAIT_MS has passed, and from then on without waiting
 * for a late one. A plugin whose manifest is read after INTERFACE_WAIT_MS starts once it is read.
 * Settles once they have all started or INTERFACE_WAIT_MS has passed, which also covers telling
 * them apart; `started` settles once each has started or failed. The plugins that fill no slot of
 * the window are left idle.
 */
export async function startInterfacePlugins<Loaded>(
  deps: InterfaceStartDeps<Loaded>,
): Promise<InterfaceStart> {
  const deadline = createDeadline()
  try {
    const answers = deps.ids.map((id) => deps.isInterface(id).catch(() => false))
    const kinds = await Promise.all(answers.map((answer) => Promise.race([answer, deadline.late])))
    const first = deps.ids.filter((_, index) => kinds[index] === true)
    const loads = first.map((id) => deps.load(id))
    let isLate = false
    const runs: Promise<void>[] = []
    for (const [index, id] of first.entries()) {
      const run = (loads[index] as Promise<Loaded>).then((loaded) => deps.start(id, loaded))
      runs.push(run)
      if (!isLate) isLate = (await Promise.race([run, deadline.late])) === 'late'
    }
    for (const [index, id] of deps.ids.entries()) {
      const answer = answers[index] as Promise<boolean>
      if (kinds[index] === 'late') runs.push(startOnceKnown(deps, id, answer))
    }
    const started = Promise.all(runs).then(() => undefined)
    await Promise.race([started, deadline.late])
    return { started }
  } finally {
    deadline.cancel()
  }
}
