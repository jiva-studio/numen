<script setup lang="ts">
/* --------------------------------- Props ---------------------------------- */
defineProps<{ excerpt: { before: string; match: string; after: string } }>()
</script>

<template>
  <span>
    {{ excerpt.before }}
    <strong v-if="excerpt.match" class="text-ink">{{ excerpt.match }}</strong>
    {{ excerpt.after }}
  </span>
</template>
