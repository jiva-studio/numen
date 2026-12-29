import { computed, ref, shallowRef, type Ref } from 'vue'
import { getLanguage, runInBackground, reportFailure } from '@numen/ui'
import type { SyncApi } from '../api/syncService'
import type { SyncedDataEntry } from '../lib/syncedData'

interface SyncedDataRow {
  readonly owner: string
  readonly id: string
  readonly title: string
  readonly description: string
  readonly isOn: boolean
}

export interface SyncedData {
  readonly rows: Readonly<Ref<readonly SyncedDataRow[]>>
  readonly problem: Readonly<Ref<string>>
  load(): void
  toggle(row: SyncedDataRow, isOn: boolean): void
}

const getText = (texts: SyncedDataEntry['titles']): string => texts[getLanguage()] ?? texts['en']

export function createSyncedData(
  api: Pick<SyncApi, 'listSyncedData' | 'setSyncedData'>,
): SyncedData {
  const entries = shallowRef<readonly SyncedDataEntry[]>([])
  const problem = ref('')
  let latest = 0
  let pending = 0
  let writes = Promise.resolve()

  async function read(): Promise<void> {
    const asked = ++latest
    const answer = await api.listSyncedData()
    if (asked !== latest || pending > 0) return
    if (answer.ok) entries.value = answer.value
    else problem.value = answer.error
  }

  async function write(row: SyncedDataRow, isOn: boolean): Promise<void> {
    const answer = await api.setSyncedData(row.owner, row.id, isOn)
    if (!answer.ok) problem.value = answer.error
    pending--
    if (pending === 0) await read()
  }

  return {
    rows: computed(() =>
      entries.value.map((one) => ({
        owner: one.owner,
        id: one.id,
        title: getText(one.titles),
        description: getText(one.descriptions),
        isOn: one.isOn,
      })),
    ),
    problem,
    load: () => {
      problem.value = ''
      runInBackground(read(), reportFailure)
    },
    toggle: (row, isOn) => {
      latest++
      problem.value = ''
      entries.value = entries.value.map((one) =>
        one.owner === row.owner && one.id === row.id ? { ...one, isOn } : one,
      )
      pending++
      writes = writes.then(() => write(row, isOn))
      runInBackground(writes, reportFailure)
    },
  }
}
