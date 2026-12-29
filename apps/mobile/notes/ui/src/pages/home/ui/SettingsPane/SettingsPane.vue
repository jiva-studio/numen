<script setup lang="ts">
/** The settings over the views. Once they are closed they stay drawn, out of reach, while their screen slides away. */

/* --------------------------------- Props ---------------------------------- */
defineProps<{ isOpen: boolean }>()
</script>

<template>
  <Transition name="settings-pane" @before-leave="$event.toggleAttribute('inert', true)">
    <div v-if="isOpen" class="settings-pane"><slot /></div>
  </Transition>
</template>

<style scoped>
.settings-pane {
  block-size: 100%;
}

/* `--screen-duration` is the time the screen of the switch slides. */
.settings-pane-leave-active {
  transition: visibility var(--screen-duration);
}

.settings-pane-leave-to {
  visibility: hidden;
}

@media (prefers-reduced-motion: reduce) {
  .settings-pane-leave-active {
    transition: none;
  }
}
</style>
