<script setup lang="ts">
/** What a card shows in place of its rows: an icon, one title, an optional sentence and an optional action below. */
import type { Component } from 'vue'

/* --------------------------------- Props ---------------------------------- */
defineProps<{ icon: Component; title: string; text?: string }>()
</script>

<template>
  <div class="empty-block">
    <component :is="icon" class="empty-block__icon" aria-hidden="true" />
    <h3 class="empty-block__title">{{ title }}</h3>
    <p v-if="text !== undefined && text !== ''" class="empty-block__text">{{ text }}</p>
    <div v-if="$slots.default" class="empty-block__action"><slot /></div>
  </div>
</template>
