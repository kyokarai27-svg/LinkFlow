<template>
  <div class="weight-slider">
    <div class="weight-bar">
      <div
        v-for="(segment, idx) in segments"
        :key="idx"
        class="weight-segment"
        :style="{ width: segment.weight + '%', background: segment.color }"
      >
        <span v-if="segment.weight > 8" class="segment-label">{{ segment.weight }}%</span>
      </div>
    </div>
    <div class="weight-legend">
      <div v-for="(segment, idx) in segments" :key="idx" class="legend-item">
        <span class="legend-dot" :style="{ background: segment.color }"></span>
        <span class="legend-text">{{ segment.label }}</span>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { CHART_PALETTE } from '@/admin/composables/useChartTheme'

export interface WeightSegment {
  label: string
  weight: number
  color?: string
}

const props = defineProps<{
  segments: WeightSegment[]
}>()

// Assign colors if not provided
const segments = props.segments.map((s, i) => ({
  ...s,
  color: s.color || CHART_PALETTE[i % CHART_PALETTE.length],
}))
</script>

<style scoped lang="scss">
.weight-bar {
  display: flex;
  height: 28px;
  border-radius: var(--nc-radius-md);
  overflow: hidden;
  gap: 2px;
}

.weight-segment {
  display: flex;
  align-items: center;
  justify-content: center;
  transition: width 0.3s ease;
  min-width: 4px;
}

.segment-label {
  font-size: 12px;
  font-weight: 600;
  color: var(--nc-text-on-accent);
  text-shadow: 0 1px 2px rgba(0, 0, 0, 0.2);
}

.weight-legend {
  display: flex;
  gap: 16px;
  margin-top: 8px;
  flex-wrap: wrap;
}

.legend-item {
  display: flex;
  align-items: center;
  gap: 6px;
}

.legend-dot {
  width: 8px;
  height: 8px;
  border-radius: var(--nc-radius-full);
}

.legend-text {
  font-size: 12px;
  color: var(--nc-text-secondary);
}
</style>
