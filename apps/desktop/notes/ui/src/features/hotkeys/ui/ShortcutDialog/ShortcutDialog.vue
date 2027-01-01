<script setup lang="ts">
import { Button, Dialog } from '@numen/ui'
import { t } from '@/shared/lib/t'
import type { ShortcutRow } from '../../lib/shortcutChoices'
import type { ShortcutSettings } from '../../model/createShortcutSettings'
import { useShortcutDialog } from '../../model/useShortcutDialog'

/* ----------------------------- Props & Emits ------------------------------ */
const props = defineProps<{ entry: ShortcutRow; settings: ShortcutSettings }>()
const emit = defineEmits<{ (e: 'close'): void }>()

/* --------------------------------- State ---------------------------------- */
const { key, text, conflictNames, onCapture } = useShortcutDialog(props.settings, () => props.entry)

/* -------------------------------- Handlers -------------------------------- */
async function onSave(): Promise<void> {
  if (!key.value) return
  await props.settings.assign(props.entry, key.value)
  emit('close')
}

async function onReset(): Promise<void> {
  await props.settings.reset(props.entry)
  emit('close')
}
</script>

<template>
  <Dialog
    :label="t(props.entry.keys.length ? 'shortcuts.edit' : 'shortcuts.assign')"
    :close-label="t('common.close')"
    :hint="props.entry.title"
    @cancel="emit('close')"
  >
    <input
      class="settings-input"
      readonly
      :aria-label="t('shortcuts.key')"
      :placeholder="t('shortcuts.capture')"
      :value="text"
      @keydown="onCapture"
      @keydown.enter.exact="onSave"
    />
    <p v-if="conflictNames" class="shortcut-conflict">
      {{ t('shortcuts.conflict', { commands: conflictNames, name: props.entry.title }) }}
    </p>
    <template #actions>
      <Button variant="ghost" :disabled="!props.entry.isChanged" @click="onReset">
        {{ t('shortcuts.reset') }}
      </Button>
      <Button variant="ghost" @click="emit('close')">{{ t('common.cancel') }}</Button>
      <Button :disabled="!key" @click="onSave">
        {{ conflictNames ? t('shortcuts.reassign') : t('common.save') }}
      </Button>
    </template>
  </Dialog>
</template>

<style scoped src="@/shared/ui/settingInput.css"></style>

<style scoped>
.settings-input::placeholder {
  color: var(--numen-hushed);
}

.shortcut-conflict {
  margin-block: var(--numen-inset-wide) 0;
}
</style>
