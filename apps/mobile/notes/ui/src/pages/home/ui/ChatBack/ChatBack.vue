<script setup lang="ts">
/** Back of a chat, drawn inside the message field: a mark with no frame of its own. */
import { ChevronLeft } from '@lucide/vue'
import { t } from '@/shared/lib/t'
</script>

<template>
  <button
    type="button"
    class="chat-back field-back-numen"
    :aria-label="t('common.back')"
    data-testid="back"
  >
    <ChevronLeft :size="22" aria-hidden="true" />
  </button>
</template>

<style scoped>
.chat-back {
  display: grid;
  place-items: center;
  inline-size: 2.75rem;
  block-size: 2.75rem;
  padding: 0;
  border-radius: var(--numen-radius-pill);
  cursor: pointer;
}

.chat-back:active {
  background: var(--numen-selection-match);
}
</style>
