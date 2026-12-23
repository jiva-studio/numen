/** A dictation that writes a frame into a message field only when a story says so. */
import type { Ref } from 'vue'

interface DictationTarget {
  readonly text: Ref<string>
  readonly recognition: Ref<{ draft: string; start: number } | undefined>
  readonly isFinishing: Ref<boolean>
}

export function createManualDictation() {
  let target: DictationTarget | undefined
  let before = ''

  const getTarget = (): DictationTarget => {
    if (!target) throw new Error('No message field is connected to the dictation')
    return target
  }

  return {
    /** Joins the dictation to a message field and returns what the field calls when a recording starts and stops. */
    connect(field: DictationTarget) {
      target = field
      return (step: 'start' | 'stop' | 'cancel') => {
        if (step === 'start') {
          before = field.text.value
          field.recognition.value = undefined
        }
        field.isFinishing.value = step === 'stop'
      }
    },
    /** Writes everything recognized since the recording started, after the text the field held. */
    writeFrame(words: string) {
      const { text, recognition } = getTarget()
      const draft = before === '' ? words : `${before} ${words}`
      recognition.value = { draft, start: before.length }
      text.value = draft
    },
    /** Ends the dictation once its final text is written. */
    end() {
      getTarget().isFinishing.value = false
    },
  }
}

export type ManualDictation = ReturnType<typeof createManualDictation>
