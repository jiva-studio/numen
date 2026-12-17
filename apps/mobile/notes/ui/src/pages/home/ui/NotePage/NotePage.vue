<script setup lang="ts">
/**
 * A note opened over the views: its folder at the top and its prose below, where a link opens the note it names.
 * While it is edited the prose is its Markdown in a field.
 */
import { computed } from 'vue'
import type { VaultFile } from '@/entities/file'
import { readProse } from '../../lib/prose'
import { WORDS } from '../../words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  file: VaultFile
  vaultName: string
  files: readonly VaultFile[]
  isEditing: boolean
}>()

const prose = defineModel<string>('prose', { default: '' })

/* --------------------------------- Events --------------------------------- */
const emit = defineEmits<{ open: [path: string] }>()

/* --------------------------------- State ---------------------------------- */
const TAGS = { title: 'h1', heading: 'h2', item: 'p', text: 'p' } as const

const blocks = computed(() => readProse(prose.value, findPath))

/* -------------------------------- Handlers -------------------------------- */
function onOpen(path: string | undefined): void {
  if (path) emit('open', path)
}

/* -------------------------------- Helpers --------------------------------- */
function findPath(title: string): string | undefined {
  return props.files.find(
    (one) => one.title === title || one.path === title || one.path === `${title}.md`,
  )?.path
}
</script>

<template>
  <div class="note-page" data-testid="note-page" :data-path="file.path">
    <p class="note-page__folder">{{ file.folder || vaultName }}</p>
    <label v-if="isEditing" class="note-page__edit">
      <span class="note-page__label">{{ WORDS.markdown }}</span>
      <textarea v-model="prose" class="note-page__field" data-testid="editor" />
    </label>
    <article v-else class="note-page__prose">
      <component
        :is="TAGS[block.kind]"
        v-for="(block, index) in blocks"
        :key="index"
        :class="`note-page__${block.kind}`"
      >
        <component
          :is="segment.path ? 'button' : 'span'"
          v-for="(segment, at) in block.segments"
          :key="at"
          :type="segment.path ? 'button' : undefined"
          :class="{ 'note-page__link': segment.path }"
          @click="onOpen(segment.path)"
        >
          {{ segment.text }}
        </component>
      </component>
    </article>
  </div>
</template>

<style scoped>
.note-page {
  position: relative;
  block-size: 100%;
}

.note-page__folder {
  position: absolute;
  z-index: 1;
  inset-block-start: 0;
  inset-inline: 0;
  margin: 0;
  padding: 3.5rem 1.5rem 0.625rem;
  background: var(--numen-surface);
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
}

.note-page__prose {
  box-sizing: border-box;
  block-size: 100%;
  overflow-y: auto;
  padding: 7rem 1.5rem calc(var(--numen-float-above) + 2rem);
  font-size: var(--numen-phone-text);
  line-height: var(--numen-line-height-loose);
}

.note-page__title {
  margin: 0 0 1rem;
  font-size: var(--numen-phone-title);
  line-height: var(--numen-line-height-snug);
  letter-spacing: var(--numen-tracking-tighter);
}

.note-page__heading {
  margin: 1.75rem 0 0.5rem;
  font-size: var(--numen-text-4);
}

.note-page__text,
.note-page__item {
  margin: 0 0 0.625rem;
}

.note-page__item {
  padding-inline-start: 1rem;
}

.note-page__item::before {
  content: '•';
  display: inline-block;
  inline-size: 1rem;
  margin-inline-start: -1rem;
  color: var(--numen-hushed);
}

.note-page__link {
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--numen-accent);
  font: inherit;
  text-decoration: underline;
  text-decoration-color: var(--numen-edge);
  text-underline-offset: 0.1875rem;
  cursor: pointer;
}

.note-page__edit {
  display: block;
  box-sizing: border-box;
  block-size: 100%;
  padding: 7rem 1.25rem calc(var(--numen-float-above) + 1rem);
}

.note-page__label {
  position: absolute;
  overflow: hidden;
  inline-size: 0.0625rem;
  block-size: 0.0625rem;
  clip-path: inset(50%);
}

.note-page__field {
  box-sizing: border-box;
  inline-size: 100%;
  block-size: 100%;
  padding: 0.875rem;
  border: 1px solid var(--numen-field-border);
  border-radius: var(--numen-radius);
  background: var(--numen-field-bg);
  color: var(--numen-ink);
  font-family: var(--numen-font-mono);
  font-size: var(--numen-phone-text);
  line-height: var(--numen-line-height-loose);
  resize: none;
}
</style>
