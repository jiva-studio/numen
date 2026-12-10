<script setup lang="ts">
/** The title bar of the window: the lights, the commands, the name of the vault and the state of Numen Sync. */
import { FilePlus, FolderTree, Waypoints } from '@lucide/vue'

defineProps<{ title: string; sync: string }>()
</script>

<template>
  <header class="title-bar">
    <span class="title-bar__lights" aria-hidden="true">
      <i />
      <i />
      <i />
    </span>
    <span class="title-bar__commands" aria-hidden="true">
      <FolderTree :size="15" />
      <Waypoints :size="15" />
      <FilePlus :size="15" />
    </span>
    <span class="title-bar__title">{{ title }}</span>
    <span class="title-bar__status">
      <span class="title-bar__sync" role="status">
        <i />
        {{ sync }}
      </span>
    </span>
  </header>
</template>

<style scoped>
.title-bar {
  display: grid;
  grid-template-columns: auto auto 1fr 7rem;
  align-items: center;
  flex: none;
  block-size: calc(2 * var(--numen-chrome-unit));
  background: var(--numen-titlebar);
  border-block-end: 1px solid var(--numen-rule);
  color: var(--numen-ink);
  font-size: var(--numen-chrome-text-2);
}

.title-bar__lights {
  display: flex;
  gap: calc(0.5 * var(--numen-chrome-unit));
  padding-inline: calc(0.75 * var(--numen-chrome-unit));
}

.title-bar__lights i {
  inline-size: calc(0.75 * var(--numen-chrome-unit));
  block-size: calc(0.75 * var(--numen-chrome-unit));
  border-radius: 50%;
}

.title-bar__lights i:nth-child(1) {
  background: var(--numen-alarm);
}

.title-bar__lights i:nth-child(2) {
  background: var(--numen-caution-fg);
}

.title-bar__lights i:nth-child(3) {
  background: var(--numen-positive);
}

.title-bar__commands {
  display: flex;
  align-items: center;
  gap: var(--numen-chrome-unit);
  padding-inline: calc(0.5 * var(--numen-chrome-unit));
}

.title-bar__title {
  text-align: center;
  white-space: nowrap;
}

.title-bar__status {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  padding-inline-end: calc(0.5 * var(--numen-chrome-unit));
}

.title-bar__sync {
  display: inline-flex;
  align-items: center;
  gap: calc(0.5 * var(--numen-chrome-unit));
  box-sizing: border-box;
  block-size: calc(1.25 * var(--numen-chrome-unit));
  padding-inline: calc(0.5 * var(--numen-chrome-unit));
  background: var(--numen-surface);
  border-radius: var(--numen-chrome-radius);
  line-height: var(--numen-line-height-none);
}

.title-bar__sync i {
  inline-size: calc(0.4375 * var(--numen-chrome-unit));
  block-size: calc(0.4375 * var(--numen-chrome-unit));
  border-radius: var(--numen-radius-pill);
  background: var(--numen-positive);
}
</style>
