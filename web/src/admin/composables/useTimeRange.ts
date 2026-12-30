import { ref } from 'vue'

export type TimeRange = '7d' | '30d' | '90d'

export function useTimeRange(defaultRange: TimeRange = '7d') {
  const timeRange = ref<TimeRange>(defaultRange)

  function setTimeRange(range: TimeRange) {
    timeRange.value = range
  }

  return { timeRange, setTimeRange }
}
