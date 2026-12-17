import { onScopeDispose, readonly, ref, type Ref } from 'vue'
import type { Keyboard } from '@/shared/api/keyboard'

/** The height the keyboard covers now, kept current while the scope lives. */
export function useKeyboardInset(keyboard: Keyboard): Readonly<Ref<number>> {
  const inset = ref(keyboard.getInset())
  const stop = keyboard.watch(() => {
    inset.value = keyboard.getInset()
  })
  onScopeDispose(stop)
  return readonly(inset)
}
