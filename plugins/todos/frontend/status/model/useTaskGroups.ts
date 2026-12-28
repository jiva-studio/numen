import { ref, type Ref } from 'vue'
import type { DueFilter, Filter, Task, TaskReader } from '../../types'
import type { ShownGroups } from './chip'

/** How many tasks of a group the popover shows. */
const GROUP_LIMIT = 20

type GroupKey = Extract<DueFilter, 'overdue' | 'today' | 'nextSevenDays' | 'none'>

/** One list of the popover: the tasks of a due filter and how many there are in all. */
export interface TaskGroup {
  readonly key: GroupKey
  readonly tasks: readonly Task[]
  readonly total: number
}

const GROUPS: readonly { key: GroupKey; setting: keyof ShownGroups }[] = [
  { key: 'overdue', setting: 'overdue' },
  { key: 'today', setting: 'today' },
  { key: 'nextSevenDays', setting: 'nextSevenDays' },
  { key: 'none', setting: 'noDate' },
]

const openTasksDue = (due: DueFilter): Filter => ({
  status: ['open'],
  due,
  from: '',
  to: '',
  projects: [],
  contexts: [],
  priorities: [],
  path: '',
  text: '',
})

/** Returns the title of the note at a path: its file name without the extension. */
export function getNoteTitle(path: string): string {
  const name = path.slice(path.lastIndexOf('/') + 1)
  const dot = name.lastIndexOf('.')
  return dot > 0 ? name.slice(0, dot) : name
}

interface TaskGroups {
  readonly groups: Readonly<Ref<readonly TaskGroup[]>>
  /** Reads the lists of the shown groups at the day getToday gives now. */
  load(): Promise<void>
}

export function useTaskGroups(
  api: TaskReader,
  getToday: () => string,
  getShown: () => ShownGroups,
): TaskGroups {
  const groups = ref<readonly TaskGroup[]>([])
  let latest = 0

  // Only the answer to the last load is kept: an earlier load that answers later holds older lists.
  const load = async (): Promise<void> => {
    latest += 1
    const asked = latest
    const today = getToday()
    const shown = getShown()
    const read = await Promise.all(
      GROUPS.filter(({ setting }) => shown[setting]).map(async ({ key }): Promise<TaskGroup> => {
        const result = await api.listTasks(today, openTasksDue(key), GROUP_LIMIT)
        return result.ok
          ? { key, tasks: result.value.tasks, total: result.value.total }
          : { key, tasks: [], total: 0 }
      }),
    )
    if (asked === latest) groups.value = read.filter((group) => group.total > 0)
  }

  return { groups, load }
}
