<script setup lang="ts">
/** One line saying what a role makes: the words stay whole, and the titles of the notes are cut when they are long. */

/* --------------------------------- Props ---------------------------------- */
defineProps<{ pieces: readonly { text: string; isTitle: boolean }[] }>()
</script>

<template>
  <span class="role-detail">
    <span
      v-for="(piece, at) in pieces"
      :key="at"
      :class="piece.isTitle ? 'role-detail__title' : 'role-detail__words'"
      v-text="piece.text"
    />
  </span>
</template>

<style scoped>
.role-detail {
  display: flex;
}

.role-detail__words {
  flex: none;
  white-space: pre;
}

/* The titles share the room the words leave: a short one takes what it needs, a long one is cut. */
.role-detail__title {
  flex: 1 1 0;
  min-inline-size: 0;
  max-inline-size: max-content;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
