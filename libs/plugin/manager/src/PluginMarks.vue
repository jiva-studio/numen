<script setup lang="ts">
/**
 * The Official, Verified build, and Security alert marks beside a plugin's title, with two-line
 * tooltips below.
 */
import { computed } from 'vue'
import { BadgeCheck, ShieldAlert, ShieldCheck } from '@lucide/vue'
import { Tooltip, useTooltip } from '@numen/ui'
import type { PluginAuditStatus, PluginProvenance } from './plugins'
import { PLUGIN_WORDS as words } from './words'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  isOfficial: boolean
  provenance: PluginProvenance | null
  auditStatus?: PluginAuditStatus | null
  revocationReason?: string | null
}>()

/* --------------------------------- State ---------------------------------- */
const officialTip = useTooltip()
const verifiedTip = useTooltip()
const alertTip = useTooltip()
const hasAlert = computed(() => Boolean(props.revocationReason) || props.auditStatus === 'fail')
const alertTitle = computed(() =>
  props.revocationReason
    ? words.pluginBadgeRevokedTitle(props.revocationReason)
    : words.pluginBadgeAuditAlertTitle,
)
</script>

<template>
  <span class="plugin-marks">
    <span
      v-if="props.isOfficial"
      class="plugin-marks__item plugin-marks__item--official"
      role="img"
      tabindex="0"
      :aria-label="words.pluginBadgeOfficial"
      :aria-describedby="officialTip.describedBy.value"
      @mouseenter="officialTip.open"
      @mouseleave="officialTip.close"
      @focus="officialTip.open"
      @blur="officialTip.close"
    >
      <BadgeCheck :size="16" :stroke-width="1.75" aria-hidden="true" />
    </span>
    <a
      v-if="props.provenance?.commitUrl"
      class="plugin-marks__item plugin-marks__item--verified"
      :href="props.provenance.commitUrl"
      target="_blank"
      rel="noopener"
      :aria-label="words.pluginBadgeVerified"
      :aria-describedby="verifiedTip.describedBy.value"
      @mouseenter="verifiedTip.open"
      @mouseleave="verifiedTip.close"
      @focus="verifiedTip.open"
      @blur="verifiedTip.close"
    >
      <ShieldCheck :size="16" :stroke-width="1.75" aria-hidden="true" />
    </a>
    <span
      v-if="hasAlert"
      class="plugin-marks__item plugin-marks__item--alert"
      role="img"
      tabindex="0"
      :aria-label="words.pluginBadgeAuditAlert"
      :aria-describedby="alertTip.describedBy.value"
      @mouseenter="alertTip.open"
      @mouseleave="alertTip.close"
      @focus="alertTip.open"
      @blur="alertTip.close"
    >
      <ShieldAlert :size="16" :stroke-width="1.75" aria-hidden="true" />
    </span>
  </span>
  <Teleport to="body">
    <Tooltip
      v-if="officialTip.at.value && props.isOfficial"
      :id="officialTip.id"
      :at="officialTip.at.value"
      side="below"
    >
      <span class="plugin-marks__tip">
        <strong>{{ words.pluginBadgeOfficial }}</strong>
        <span>{{ words.pluginBadgeOfficialTitle }}</span>
      </span>
    </Tooltip>
    <Tooltip
      v-if="verifiedTip.at.value && props.provenance?.commitUrl"
      :id="verifiedTip.id"
      :at="verifiedTip.at.value"
      side="below"
    >
      <span class="plugin-marks__tip">
        <strong>{{ words.pluginBadgeVerified }}</strong>
        <span>{{ words.pluginBadgeVerifiedTitle(props.provenance.commit) }}</span>
      </span>
    </Tooltip>
    <Tooltip
      v-if="alertTip.at.value && hasAlert"
      :id="alertTip.id"
      :at="alertTip.at.value"
      side="below"
    >
      <span class="plugin-marks__tip">
        <strong>{{ words.pluginBadgeAuditAlert }}</strong>
        <span>{{ alertTitle }}</span>
      </span>
    </Tooltip>
  </Teleport>
</template>

<style scoped>
.plugin-marks {
  display: inline-flex;
  align-items: center;
  align-self: baseline;
  gap: 0.25rem;
  transform: translateY(0.15em);
}

.plugin-marks__item {
  display: inline-flex;
  align-items: center;
  line-height: 1;
  text-decoration: none;
}

.plugin-marks__item--official {
  color: var(--numen-accent);
}

.plugin-marks__item--verified {
  color: var(--numen-tag-4);
}

.plugin-marks__item--alert {
  color: var(--numen-alarm);
}

a.plugin-marks__item--verified:hover {
  opacity: 0.8;
}

.plugin-marks__tip {
  display: flex;
  flex-direction: column;
  gap: 0.125rem;
}
</style>
