<script setup lang="ts">
/**
 * The code audit row of a version in its Version history: the day and the commit under the name,
 * the result at the right.
 */
import { formatAuditDate } from './audit'
import type { PluginAudit } from './plugins'
import { t } from './t'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  audit: PluginAudit
}>()
</script>

<template>
  <div class="plugin-release-audit">
    <span class="plugin-release-audit__label">
      <span class="plugin-release-audit__text">{{ t('release.audit') }}</span>
      <span class="plugin-release-audit__note">
        <time :datetime="props.audit.auditedAt">
          {{ formatAuditDate(props.audit.auditedAt) }}
        </time>
        ·
        <code class="plugin-release-audit__commit">{{ props.audit.commit.slice(0, 7) }}</code>
      </span>
    </span>
    <strong class="plugin-release-audit__result" :data-status="props.audit.status">
      {{
        t('release.auditResult', {
          status: t(`audit.status.${props.audit.status}`),
          count: props.audit.findings.length,
        })
      }}
    </strong>
  </div>
</template>

<style scoped>
.plugin-release-audit {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.25rem var(--numen-panel-gap);
  box-sizing: border-box;
  min-block-size: var(--settings-row-min);
  padding-block: var(--settings-row-pad);
  border-block-start: var(--numen-stroke) solid var(--numen-rule);
}

.plugin-release-audit__label {
  display: flex;
  flex: 1 1 12rem;
  flex-direction: column;
  min-inline-size: 0;
}

.plugin-release-audit__text {
  color: var(--numen-ink);
}

.plugin-release-audit__note {
  color: var(--numen-hushed);
  font-size: var(--numen-text-2);
}

.plugin-release-audit__commit {
  font-family: var(--numen-font-mono);
}

.plugin-release-audit__result {
  font-weight: 600;
}

.plugin-release-audit__result[data-status='pass'] {
  color: var(--numen-positive);
}

.plugin-release-audit__result[data-status='warn'] {
  color: var(--numen-caution-fg);
}

.plugin-release-audit__result[data-status='fail'] {
  color: var(--numen-alarm);
}
</style>
