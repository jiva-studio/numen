<script setup lang="ts">
/** A seldom used action at the foot of a sheet: an icon and a label in a soft rounded button. */
import type { Component } from 'vue'

defineProps<{ label: string; icon: Component }>()
</script>

<template>
  <button type="button" class="numen sheet-button-numen">
    <component :is="icon" :size="18" aria-hidden="true" />
    {{ label }}
  </button>
</template>
