import { ref } from 'vue'
import { closeTab } from '@/features/workspace'
import { DEMO_TABS, createDemoWorkspace } from '../lib/tabs'
import { createAgent } from './agent'

/**
 * The state of the demo window: its agent conversation, and the workspace of panes and tabs.
 */
export function useDemoWindow() {
  const agent = createAgent()
  const workspace = ref(createDemoWorkspace())
  const tabs = ref(DEMO_TABS)

  function close(id: string): void {
    workspace.value = closeTab(workspace.value, id)
    tabs.value = tabs.value.filter((one) => one.id !== id)
  }

  const getKind = (id: string) => tabs.value.find((one) => one.id === id)?.kind

  return { agent, workspace, tabs, close, getKind }
}
