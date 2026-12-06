import { onBeforeUnmount, onMounted, ref } from 'vue'

const count = ref(0)

/** Whether a modal of this window, a dialog or the palette, is open. */
export function isModalOpen(): boolean {
  return count.value > 0
}

/** Counts the component that calls it as an open modal for as long as it is mounted. */
export function trackOpenModal(): void {
  onMounted(() => {
    count.value += 1
  })
  onBeforeUnmount(() => {
    count.value -= 1
  })
}
