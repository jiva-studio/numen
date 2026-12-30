import { computed } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import type { AiPermissionApi } from '@/entities/ai-permission'
import { createFailureReporter, type ActionFailure } from '@/shared/lib/actionFailure'
import { t } from '@/shared/lib/t'

/** The switch of the AI services: on is the permission to send data to AI companies, off withdraws it. */
export function useAiServicesSwitch(
  api: AiPermissionApi,
  onFailure: (failure: ActionFailure) => void,
) {
  const report = createFailureReporter(onFailure)

  async function change(isOn: boolean): Promise<void> {
    const answer = await (isOn ? api.allow() : api.disable())
    if (!answer.ok) report(t('settings.aiServices'), answer.error)
  }

  return computed({
    get: () => api.state.value === 'allowed',
    set: (isOn) => runInBackground(change(isOn), reportFailure),
  })
}
