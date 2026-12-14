<script setup lang="ts">
/**
 * The Version history tab of a plugin page: one island for each release the registry lists, newest
 * first, each with the code audit of its version where it has one.
 */
import PluginRelease from './PluginRelease.vue'
import type { PluginAudit } from './plugins'
import type { PluginRelease as Release } from './report'

/* --------------------------------- Props ---------------------------------- */
const props = defineProps<{
  releases: readonly Release[]
  audits: readonly PluginAudit[]
  installedVersion: string | null
}>()

/* -------------------------------- Helpers --------------------------------- */
function findAudit(version: string): PluginAudit | null {
  return props.audits.find((one) => one.version === version) ?? null
}
</script>

<template>
  <PluginRelease
    v-for="release in props.releases"
    :key="release.version"
    :release="release"
    :audit="findAudit(release.version)"
    :is-installed="release.version === props.installedVersion"
  />
</template>
