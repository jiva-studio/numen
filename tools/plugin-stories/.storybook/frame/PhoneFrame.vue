<script setup lang="ts">
import { computed } from 'vue'
import { Prose } from '@numen/ui'
import type { Frame } from './frame'
import { DEFAULT_NOTE, getNoteTitle, NOTES, VAULT_NAME } from './vault'

const props = defineProps<{ frame: Frame }>()

const notePath = computed(() => props.frame.notePath ?? DEFAULT_NOTE)
const noteTitle = computed(() =>
  props.frame.isPhoneEditor ? props.frame.tab?.title : getNoteTitle(notePath.value),
)
const noteText = computed(() => NOTES[notePath.value])
</script>

<template>
  <div class="phone-frame" :class="{ 'phone-frame--editor': frame.isPhoneEditor }">
    <header class="phone-frame__bar">
      <strong>{{ frame.title ?? VAULT_NAME }}</strong>
      <div v-if="!frame.isPhoneEditor" class="phone-frame__status"><slot /></div>
    </header>
    <div class="phone-frame__title">{{ noteTitle }}</div>
    <div class="phone-frame__note">
      <slot v-if="frame.isPhoneEditor" />
      <Prose v-else :text="noteText" />
    </div>
  </div>
</template>

<style>
.phone-frame {
  display: flex;
  flex-direction: column;
  block-size: 100vh;
  overflow: hidden;
  background: var(--numen-surface);
  color: var(--numen-ink);
  font-family: var(--numen-font-sans);
  font-size: var(--numen-font-size);
}

.phone-frame__bar {
  display: flex;
  flex: none;
  align-items: center;
  justify-content: space-between;
  block-size: 3rem;
  padding-inline: 1rem;
  background: var(--numen-titlebar);
  border-block-end: 1px solid var(--numen-rule);
}

.phone-frame--editor {
  max-inline-size: 26rem;
  margin-inline: auto;
}

.phone-frame--editor .phone-frame__note {
  display: flex;
  flex-direction: column;
}

.phone-frame__status {
  display: flex;
  align-items: center;
}

.phone-frame__title {
  flex: none;
  padding: 0.9rem 1rem 0;
  font-size: var(--numen-text-1);
  color: var(--numen-hushed);
}

.phone-frame__note {
  flex: 1 1 0;
  min-block-size: 0;
  overflow: hidden;
  padding: 0.5rem 1rem 1rem;
}
</style>
