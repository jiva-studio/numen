<script setup lang="ts">
/**
 * What went wrong, near the top of the screen and above every sheet: a title and a quieter text, each one line cut
 * with an ellipsis, so every toast has the same size. Touches go through it. Nothing is drawn without a title.
 */
import { CircleAlert } from '@lucide/vue'

defineOptions({ inheritAttrs: false })

/* --------------------------------- Props ---------------------------------- */
withDefaults(defineProps<{ title: string; text?: string }>(), { text: '' })
</script>

<template>
  <Teleport to="body">
    <div v-bind="$attrs" class="numen alert-toast" role="alert" aria-live="assertive">
      <div v-if="title" class="alert-toast__box rise-numen">
        <CircleAlert class="alert-toast__icon" :size="20" aria-hidden="true" />
        <p class="alert-toast__line alert-toast__title">{{ title }}</p>
        <p v-if="text" class="alert-toast__line alert-toast__text">{{ text }}</p>
      </div>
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

.alert-toast__box {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr);
  column-gap: 0.625rem;
  align-content: center;
  box-sizing: border-box;
  min-block-size: var(--numen-phone-toast);
  padding: 0.75rem 1rem;
  border-radius: var(--numen-radius-sheet);
  background: var(--numen-ink);
  box-shadow: var(--numen-shadow-card);
  color: var(--numen-raised);
  font-size: var(--numen-phone-text);
  line-height: var(--numen-line-height);
}

.alert-toast__icon {
  grid-row: 1 / span 2;
  align-self: center;
  color: var(--numen-phone-toast-alarm);
}

.alert-toast__line {
  overflow: hidden;
  margin: 0;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.alert-toast__title {
  font-weight: var(--numen-weight-semibold);
}

.alert-toast__text {
  font-size: var(--numen-text-2);
  opacity: 0.8;
}
</style>
