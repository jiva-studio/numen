<script setup lang="ts">
/**
 * How a card above the floating bar comes and goes: it rises from below and sinks back, and does neither when the
 * person asks for reduced motion. Its attributes reach the `<Transition>`, so `mode="out-in"` swaps one card for
 * another.
 */
</script>

<template>
  <Transition enter-active-class="rise-numen" leave-active-class="sink-numen"><slot /></Transition>
</template>
