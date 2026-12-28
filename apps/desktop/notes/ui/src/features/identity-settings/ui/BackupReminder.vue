<script setup lang="ts">
/**
 * The reminder at the top of the Identity card while the recovery words of the identity are kept on
 * this device and no backup is made: the two ways to make it, and a link to the page of the manual
 * about it. It cannot be closed; it goes once the backup is made.
 */
import { ExternalLink } from '@lucide/vue'
import { Button } from '@numen/ui'
import { t } from '@/shared/lib/t'
import { BACKUP_DOCS_URL } from '../lib/backupDocsUrl'

/* ----------------------------- Props & Emits ------------------------------ */
defineProps<{ problem: string; isBusy: boolean }>()

const emit = defineEmits<{
  (e: 'download'): void
  (e: 'check'): void
}>()
</script>

<template>
  <section class="backup-reminder" :aria-label="t('backup.title')">
    <h3 class="backup-reminder__title">{{ t('backup.title') }}</h3>
    <p class="backup-reminder__text">{{ t('backup.text') }}</p>
    <div class="backup-reminder__actions">
      <a class="backup-reminder__about" :href="BACKUP_DOCS_URL">
        {{ t('backup.about') }}
        <ExternalLink :size="12" aria-hidden="true" />
      </a>
      <Button type="button" variant="ghost" :disabled="isBusy" @click="emit('download')">
        {{ t('kit.download') }}
      </Button>
      <Button type="button" variant="solid" :disabled="isBusy" @click="emit('check')">
        {{ t('identity.checkWords') }}
      </Button>
    </div>
    <p v-if="problem !== ''" role="alert" class="backup-reminder__problem">{{ problem }}</p>
  </section>
</template>

<style scoped>
.backup-reminder {
  display: flex;
  flex-direction: column;
  gap: var(--numen-inset);
  margin-block-end: var(--numen-inset-wide);
  padding: var(--numen-card-pad);
  border-radius: var(--numen-radius);
  background: var(--numen-caution-bg);
  color: var(--numen-caution-fg);
}

.backup-reminder__title {
  margin: 0;
  font-size: var(--numen-font-size);
  font-weight: var(--numen-weight-semibold);
}

.backup-reminder__text {
  margin: 0;
  font-size: var(--numen-text-2);
  line-height: var(--numen-line-height-snug);
}

.backup-reminder__actions {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: var(--numen-inset);
}

.backup-reminder__about {
  display: inline-flex;
  align-items: center;
  gap: 0.25rem;
  margin-inline-end: auto;
  font-size: var(--numen-text-2);
  color: inherit;
}

.backup-reminder__problem {
  margin: 0;
  font-size: var(--numen-text-2);
  color: var(--numen-alarm);
}
</style>
