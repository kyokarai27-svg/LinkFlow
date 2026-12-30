<template>
  <svg
    :width="size"
    :height="size"
    viewBox="0 0 64 64"
    fill="none"
    xmlns="http://www.w3.org/2000/svg"
    class="logo-mark"
    aria-label="DemoSite"
    role="img"
  >
    <rect width="64" height="64" :rx="rx" fill="#334155" />
    <path d="M16 24h32M16 40h32" stroke="white" stroke-width="8" />
  </svg>
</template>

<script setup lang="ts">
import { computed } from 'vue'

const props = withDefaults(
  defineProps<{
    size?: number | string
    radius?: number
  }>(),
  { size: 32 },
)

const rx = computed(() => props.radius ?? 15)
</script>

<style scoped>
.logo-mark {
  display: block;
  flex-shrink: 0;
}
</style>
