/** A dictation that writes a frame into a message field only when a story says so. */
import { computed, shallowRef, type Ref } from 'vue'
import type { DictationStatus } from '../ui/message-field'

type Stage = 'idle' | 'recording' | 'finishing'

export function createManualDictation() {
  const stage = shallowRef<Stage>('idle')
  const recognition = shallowRef<{ draft: string; start: number }>()
  let message: Ref<string> | undefined
  let before = ''

  const status = computed<DictationStatus>(() => ({
    error: null,
    isRecording: stage.value === 'recording',
    isFinishing: stage.value === 'finishing',
    ...(recognition.value && { recognition: recognition.value }),
  }))

  const record = (step: 'start' | 'stop' | 'cancel') => {
    if (step === 'start') {
      before = message?.value ?? ''
      recognition.value = undefined
    }
    stage.value = step === 'start' ? 'recording' : 'finishing'
  }

  return {
    /** Joins the dictation to a message field that has just been drawn, and returns what the field is given. */
    connect(text: Ref<string>) {
      message = text
      stage.value = 'idle'
      recognition.value = undefined
      return { status, record }
    },
    /** Writes everything recognized since the recording started, after the text the field held. */
    writeFrame(words: string) {
      if (!message) throw new Error('No message field is connected to the dictation')
      const draft = before === '' ? words : `${before} ${words}`
      recognition.value = { draft, start: before.length }
      message.value = draft
    },
    /** Ends the dictation once its final text is written. */
    end() {
      stage.value = 'idle'
    },
  }
}

export type ManualDictation = ReturnType<typeof createManualDictation>

/**
 * The frames of a sentence spoken at a usual pace: the milliseconds since the frame before, and the whole text heard
 * so far. Most bring one word, some two, and some correct the last word or an earlier one.
 */
export const SPOKEN_FRAMES: readonly (readonly [wait: number, text: string])[] = [
  [0, 'We'],
  [420, 'We meet'],
  [380, 'We meet to rows'],
  [540, 'We meet two rows of'],
  [420, 'We need two rows of peas'],
  [310, 'We need two rows of peas a'],
  [250, 'We need two rows of peas along'],
  [620, 'We need two rows of peas along the fence'],
  [1000, 'We need two rows of peas along the fence, carrots'],
  [420, 'We need two rows of peas along the fence, carrots by'],
  [460, 'We need ten rows of peas along the fence, carrots by the gate'],
  [540, 'We need ten rows of peas along the fence, carrots by the gate and'],
  [400, 'We need ten rows of peas along the fence, carrots by the gate, and tomatoes.'],
]
