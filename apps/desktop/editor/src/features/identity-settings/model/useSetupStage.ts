/**
 * The two steps of an identity setup: the recovery words shown once, then the check of three of
 * them. Moving between the steps clears the problem of the step left.
 */
import { ref, type Ref } from 'vue'
import type { MessageWriter } from '@/shared/model/notices/messages'
import { useCopyText } from '@/shared/model/useCopyText'

type SetupStage = 'words' | 'check'

export function useSetupStage(problem: Ref<string>, writeMessage: MessageWriter) {
  const stage = ref<SetupStage>('words')
  const recoveryWords = ref<readonly string[]>([])
  const { isCopied, copy } = useCopyText(() => recoveryWords.value.join(' '), writeMessage)

  const showCheck = (): void => {
    problem.value = ''
    stage.value = 'check'
  }

  const showWords = (): void => {
    problem.value = ''
    stage.value = 'words'
  }

  const clear = (): void => {
    stage.value = 'words'
    recoveryWords.value = []
  }

  return { stage, recoveryWords, isCopied, copy, showCheck, showWords, clear }
}
