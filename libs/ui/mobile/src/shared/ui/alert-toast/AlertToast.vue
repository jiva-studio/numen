<script setup lang="ts">
/**
 * What went wrong, near the top of the screen and above every sheet: a title and a quieter text, each one line cut
 * with an ellipsis, so every toast has the same size. A swipe up or sideways dismisses it. Nothing is drawn without a
 * title.
 */
import { ref } from 'vue'
import AlertToastCard from './AlertToastCard.vue'

defineOptions({ inheritAttrs: false })

/* --------------------------------- Props ---------------------------------- */
withDefaults(defineProps<{ title: string; text?: string }>(), { text: '' })

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ dismiss: [] }>()

/* --------------------------------- State ---------------------------------- */
const isSwiped = ref(false)

/* -------------------------------- Handlers -------------------------------- */
function onDismiss(): void {
  isSwiped.value = true
  emit('dismiss')
}
</script>

<template>
  <Teleport to="body">
    <div v-bind="$attrs" class="numen alert-toast" role="alert" aria-live="assertive">
      <Transition name="alert-toast-away" :css="isSwiped" @before-enter="isSwiped = false">
        <AlertToastCard v-if="title" :title="title" :text="text" @dismiss="onDismiss" />
      </Transition>
    </div>
  </Teleport>
</template>

<style scoped>
.alert-toast {
  position: fixed;
  z-index: var(--numen-lift-tooltip);
  inset-inline: 0.75rem;
  inset-block-start: var(--numen-phone-toast-top);
  font-family: var(--numen-font-sans);
  pointer-events: none;
}
</style>
