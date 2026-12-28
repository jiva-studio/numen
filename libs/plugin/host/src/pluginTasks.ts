/**
 * The plugins' tasks from the window's task list, as a plugin watches them.
 */
import { watch, type Ref } from 'vue'
import { MANIFEST_NAME_KEY, type CoreTask } from '@numen/core-client'
import type { PluginTaskStatus, TaskHost } from '@numen/plugin-sdk'
import { getManifestText, getPluginText } from './manifestTexts'

/** One piece of work in the window's task list, as the window reports it. */
type WindowTask = Pick<CoreTask, 'id' | 'label' | 'about' | 'error' | 'params'> & {
  readonly progress: Pick<CoreTask['progress'], 'completedCount' | 'total'>
  readonly source: Pick<CoreTask['source'], 'pluginId' | 'pluginName'>
}

const toStatus = (task: WindowTask): PluginTaskStatus => ({
  id: task.id,
  pluginId: task.source.pluginId,
  pluginName: getManifestText(
    task.source.pluginId,
    MANIFEST_NAME_KEY,
    task.source.pluginName,
  ),
  title: getPluginText(task.source.pluginId, task.label, task.params),
  about: getPluginText(task.source.pluginId, task.about, task.params),
  done: task.progress.completedCount,
  total: task.progress.total,
  error: getPluginText(task.source.pluginId, task.error, task.params),
})

const watchTasks = (
  tasks: Readonly<Ref<readonly WindowTask[]>>,
  isIncluded: (task: WindowTask) => boolean,
  handler: (tasks: readonly PluginTaskStatus[]) => void,
) => {
  const stop = watch(
    () => tasks.value.filter(isIncluded).map(toStatus),
    (list) => handler(list),
    { immediate: true },
  )
  return { dispose: stop }
}

/** The task host one plugin is given, over the window's one task list. */
export const createPluginTasks = (
  tasks: Readonly<Ref<readonly WindowTask[]>>,
  pluginId: string,
): TaskHost => ({
  watch: (handler) => watchTasks(tasks, (task) => task.source.pluginId === pluginId, handler),
  watchAll: (handler) => watchTasks(tasks, (task) => task.source.pluginId !== '', handler),
})
