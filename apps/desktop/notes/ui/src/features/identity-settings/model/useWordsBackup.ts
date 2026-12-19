/**
 * The backup of the recovery words this device keeps until then: the core shows the words after the
 * check of the system, and the person checks three of them in the two steps of the setup dialog. A
 * passed check makes the backup and the core deletes the words; closing the dialog or leaving the
 * page drops them from this state.
 */
import { onBeforeUnmount, ref } from 'vue'
import type { IdentityCalls } from './types'
import { WORDS as words } from '../words'
import { useIdentityCall } from './useIdentityCall'
import { useSetupStage } from './useSetupStage'
import { getWordAnswers, useWordsConfirmation } from './useWordsConfirmation'

export function useWordsBackup(getIdentity: () => IdentityCalls) {
  const call = useIdentityCall()
  const { problem, isBusy, run } = call
  const isOpen = ref(false)
  const isChecked = ref(false)
  const setup = useSetupStage(problem, (...args) => getIdentity().writeMessage(...args))
  const confirmation = useWordsConfirmation(setup.recoveryWords)

  onBeforeUnmount(close)

  function close(): void {
    isOpen.value = false
    setup.clear()
    confirmation.clear()
    problem.value = ''
  }

  const open = async (): Promise<void> => {
    if (isBusy.value) return
    isChecked.value = false
    const answer = await run(() => getIdentity().recovery.getWords())
    if (!answer.ok) return
    setup.recoveryWords.value = answer.value
    confirmation.pick()
    setup.stage.value = 'words'
    isOpen.value = true
  }

  const setEntered = (position: number, value: string): void => {
    confirmation.setEntered(position, value)
    problem.value = ''
  }

  const confirm = async (): Promise<void> => {
    if (isBusy.value) return
    if (!confirmation.check()) {
      problem.value = words.identityNotValid
      return
    }
    const answers = getWordAnswers(confirmation)
    const answer = await run(() => getIdentity().recovery.confirmWords(answers))
    if (!answer.ok) return
    close()
    isChecked.value = true
  }

  return {
    call,
    isOpen,
    isChecked,
    setup,
    confirmation,
    actions: { open, close, setEntered, confirm },
  }
}
