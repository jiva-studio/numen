# Worked examples

Each example cites code in `apps/desktop` or `libs/ui/workbench` that has the shape the skill describes. Paths are relative to the repository root.

## A call to the core is an `api` file that maps into the slice's type

Adding a query about the vaults of the installation. The call and the mapping live in the `api` segment of the entity that owns the result.

`apps/desktop/cards/ui/src/entities/vault/api/vaults.ts`:

- `createVaultLister` takes the client it calls and returns the query. The client is a parameter, so a test passes one over an in-memory transport.
- Each answer of the vaults service is mapped field by field into `Vault`, a type the slice declares in `lib/vault.ts`; no wire type leaves the file.
- `VaultLister`, the return type of the factory, is what a model names as its dependency.

The shape:

```ts
// entities/<thing>/api/<query>.ts
import type { WindowClients } from '@/shared/api/clients'
import type { Thing } from '../lib/thing'

export const createThingsApi = ({ things }: Pick<WindowClients, 'things'>) => ({
  listThings: async (): Promise<readonly Thing[]> =>
    (await things.listThings({})).things.map(({ id, name }) => ({ id, name })),
})

export type ThingsApi = ReturnType<typeof createThingsApi>
```

The editor calls each factory in `apps/desktop/notes/ui/src/app/window/createWindowApi.ts`.

## A model receives its port

Adding a scenario with state that writes to the core: linking tabs across windows.

`apps/desktop/notes/ui/src/features/tab-linking/`:

- `model/useTabLinks.ts` is `useTabLinks(deps)`. `TabLinksDeps` holds the port `write` and the callback `onError`; the model imports no client. It returns eight properties, the most a composable may return.
- `api/tab-links.ts` is `createTabLinksApi`, the calls to the workspace service.
- `model/createTabLinking.ts` gives `useTabLinks` a `write` over `writeTabLinks` of the api, which it takes as a parameter and names by the type `TabLinksApi`.
- `index.ts` is the public file: the types, the factories and the component `TabLinkIndicator`.

The shape:

```ts
// features/<scenario>/model/useScenario.ts
export interface ScenarioDeps {
  readonly write: (change: Change) => Promise<void>
  readonly onError: (error: unknown) => void
}

export function useScenario(deps: ScenarioDeps): ScenarioState {
  /* refs, handlers */
}
```

## A scenario against ports, with no client

`apps/desktop/notes/ui/src/features/file-conflict/model/bufferFlush.ts`:

- The parameter is the port the function needs: `flush` and `getUnsaved` of the open files of the window.
- `createBufferFlushHandler(buffers)` returns the handler that writes the open files when the window quits and answers one conflict for each file whose text could not be written.
- The test, `quitFlush.test.ts`, passes the real open notes and checks the conflicts the flush shows.

A scenario like this is a feature because it is something a person resolves, and it reads the open files through a port and knows no slice that opens them.

## Wiring is `app`: hand a slice's state to a host contract

`apps/desktop/notes/ui/src/app/window/createPluginServices.ts` builds the services a plugin is given from slices of the window: it passes `createWindowVaults` of `apps/desktop/notes/ui/src/features/plugin-host/model/window/createWindowVaults.ts` the vault list and the function that opens a vault, and gets the plugin host's `VaultsHost` back. `createWindowVaults(deps)` holds no rule of its own; it connects two lower things to a contract of `@numen/plugin-host`. The `app` file holds only the choice of what is connected to what.

`createWindowVaults.test.ts` beside it calls the function with a real reactive vault list and checks the state a plugin reads and the vault it opens; a spy is only on `openVault`, the edge.

The vault list comes from the `entities/vault` slice.

## The shape of a slice with a public file and few segments

`libs/ui/workbench/src/features/notices/` is a feature with `lib/` (types, a tally) and `model/` (the queue and its test) and an `index.ts` that exports the creator functions and the types a window needs. It has no `ui/` because it draws nothing, and no `api/` because it calls nothing. A window slice has only the segments it needs.

## What a plugin-facing window part looks like

`apps/desktop/cards/ui/src/app/plugins/host.ts` creates the plugin host for the target `desktop.cards` and passes a stated absence (`NO_COMMANDS`, `NO_WORK`) for each service the window does not offer. The contracts of `@numen/plugin-host` that need a thing or a scenario are in its slice: `createVaultsHost.ts` in `entities/vault/model`, `createWindowCommands.ts` in `entities/plugin/model`, the background tasks in `features/window-tasks`. None holds a card rule: study, scheduling and card drawing are in `plugins/views-flashcards-studio`.
