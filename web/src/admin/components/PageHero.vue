<template>
  <header class="page-hero">
    <div class="hero-left">
      <div class="hero-title-row">
        <h2>{{ title }}</h2>
        <span v-if="badge" class="hero-badge tabular-nums">{{ badge }}</span>
        <slot name="badges" />
      </div>
      <p v-if="subtitle" class="hero-subtitle">{{ subtitle }}</p>
    </div>
    <div v-if="$slots.actions" class="hero-actions">
      <slot name="actions" />
    </div>
  </header>
</template>

<script setup lang="ts">
defineProps<{
  title: string
  subtitle?: string
  badge?: string
  icon?: any
  accent?: 'cobalt' | 'cyan' | 'violet' | 'rose' | 'emerald' | 'slate'
}>()
</script>

<style scoped lang="scss">
.page-hero {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 16px;
  flex-wrap: wrap;
  padding-bottom: 18px;
  margin-bottom: 24px;
  border-bottom: 1px solid var(--nc-border);
}

.hero-left {
  min-width: 0;
}

.hero-title-row {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;

  h2 {
    margin: 0;
    font-size: 22px;
    font-weight: 700;
    letter-spacing: -0.025em;
    color: var(--nc-text-strong);
    line-height: 1.25;
  }
}

.hero-badge {
  display: inline-flex;
  align-items: center;
  height: 22px;
  padding: 0 8px;
  border-radius: 6px;
  font-size: 12px;
  font-weight: 500;
  background: var(--nc-bg-card);
  color: var(--nc-text-secondary);
  border: 1px solid var(--nc-border);
}

.hero-subtitle {
  margin: 5px 0 0;
  font-size: 13px;
  color: var(--nc-text-secondary);
  line-height: 1.5;
}

.hero-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

@media (max-width: 640px) {
  .page-hero {
    flex-direction: column;
    align-items: stretch;
  }

  .hero-actions {
    width: 100%;
    justify-content: flex-start;
  }
}
</style>
