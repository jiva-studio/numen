/**
 * A stand-in for the vaults of the phone core behind `fetch`: the list of vaults, the one it shows and the synced
 * vaults of the identity, answered in the JSON encoding of the protocol. Each vault is a folder in `/data/vaults`
 * except the first, as on the phone.
 */

export interface CoreVault {
  readonly id: string
  readonly name: string
  readonly path: string
}

export interface CoreRemoteVault {
  readonly remoteId: string
  readonly name: string
  readonly vaultId: string
}

export const VAULTS_FOLDER = '/data/vaults'

/** A stream of the core that sends nothing and stays open until `signal` aborts. */
export const answerOpenStream = (signal: AbortSignal): Response =>
  new Response(
    new ReadableStream<Uint8Array>({
      start: (controller) => {
        signal.addEventListener('abort', () =>
          controller.error(new DOMException('The operation was aborted.', 'AbortError')),
        )
      },
    }),
    { headers: { 'content-type': 'application/connect+json' } },
  )

/** The vaults core, its first vault shown. `answer` is the answer of a method, or undefined when it is no vault call. */
export function createVaultsCore(
  vaults: readonly CoreVault[],
  remote: readonly CoreRemoteVault[] = [],
) {
  const list = [...vaults]
  const synced = [...remote]
  const calls: { method: string; body: Record<string, unknown> }[] = []
  let openId = list[0]?.id ?? ''

  const addVault = (path: string, name: string): CoreVault => {
    const made = { id: `vault-${list.length + 1}`, name, path }
    list.push(made)
    return made
  }

  const answers: Partial<Record<string, (body: Record<string, unknown>) => object>> = {
    GetVaultState: () => {
      const open = list.find((one) => one.id === openId)
      return { id: open?.id ?? '', name: open?.name ?? '', path: open?.path ?? '' }
    },
    ListVaults: () => ({ vaults: list }),
    OpenVault: (body) => {
      if (!list.some((one) => one.id === body.id)) return { error: 'ERROR_CODE_NOT_FOUND' }
      openId = String(body.id)
      return {}
    },
    SuggestVaultPath: (body) => {
      const folder = String(body.folder)
      const isTaken = (path: string) => list.some((one) => one.path === path)
      let path = `${folder}/${String(body.name)}`
      for (let number = 2; isTaken(path); number++)
        path = `${folder}/${String(body.name)} ${number}`
      return { folder, path, isTaken: path !== `${folder}/${String(body.name)}` }
    },
    AddVault: (body) => ({ vault: addVault(String(body.path), String(body.name)) }),
    ListRemoteVaults: () => ({ vaults: synced }),
    OpenRemoteVault: (body) => {
      const target = synced.find((one) => one.remoteId === body.remoteId)
      if (target === undefined)
        return { error: 'ERROR_CODE_INVALID', detail: 'no such synced vault' }
      const made = addVault(String(body.path), target.name)
      synced.splice(synced.indexOf(target), 1, { ...target, vaultId: made.id })
      return { vaultId: made.id }
    },
    RemoveVaultCopy: (body) => {
      if (body.vaultId === openId) return { error: 'ERROR_CODE_VAULT_CURRENT', detail: 'the vault is open' }
      const target = list.find((one) => one.id === body.vaultId)
      const remote = synced.find((one) => one.vaultId === body.vaultId)
      if (target === undefined || remote === undefined)
        return { error: 'ERROR_CODE_UNAVAILABLE', detail: 'the vault is not connected to a synced vault' }
      list.splice(list.indexOf(target), 1)
      synced.splice(synced.indexOf(remote), 1, { ...remote, vaultId: '' })
      return {}
    },
  }

  return {
    calls,
    getOpenId: () => openId,
    answer(method: string, body: Record<string, unknown>): object | undefined {
      const handler = answers[method]
      if (handler === undefined) return undefined
      calls.push({ method, body })
      return handler(body)
    },
  }
}

export type VaultsCore = ReturnType<typeof createVaultsCore>

/**
 * Answers every call of the vaults core through `fetch`, the health items of the plugins with a stream that stays open,
 * and any other call with an empty message.
 */
export function stubVaultsFetch(
  core: VaultsCore,
  other: (method: string, body: Record<string, unknown>) => object = () => ({}),
) {
  return async (input: RequestInfo | URL, init?: RequestInit): Promise<Response> => {
    const request = input instanceof Request ? input : new Request(String(input), init)
    const method = request.url.split('/').pop() ?? ''
    if (method === 'WatchHealth') return answerOpenStream(init?.signal ?? request.signal)
    const text = await request.text()
    const body = (text === '' ? {} : JSON.parse(text)) as Record<string, unknown>
    const payload = core.answer(method, body) ?? other(method, body)
    return new Response(JSON.stringify(payload), {
      headers: { 'content-type': 'application/json' },
    })
  }
}
