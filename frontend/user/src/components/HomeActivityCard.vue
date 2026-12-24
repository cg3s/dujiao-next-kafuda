<script setup lang="ts">
import { ChevronRight, CircleStar, Gift, UsersRound, Wallet } from 'lucide-vue-next'

const icons = { team: UsersRound, lottery: Gift, points: CircleStar, rebate: Wallet }
withDefaults(defineProps<{ kind: keyof typeof icons; title: string; badge?: string; variant?: 'cards' | 'pills' | 'menu' }>(), {
  variant: 'cards',
})
</script>

<template>
  <span v-if="variant === 'menu'" class="activity-menu-label" :data-kind="kind">
    <component :is="icons[kind]" aria-hidden="true" :stroke-width="1.8" />
    <span>{{ title }}</span>
    <span v-if="badge" class="activity-menu-badge">{{ badge }}</span>
  </span>
  <span v-else-if="variant === 'pills'" class="activity-pill" :data-kind="kind">
    <span class="activity-dot" aria-hidden="true" />
    <strong class="activity-pill-title" :title="title">{{ title }}</strong>
    <span class="activity-pill-note"><slot /></span>
  </span>
  <span v-else class="activity-surface" :data-kind="kind">
    <span class="activity-body">
      <span class="activity-icon">
        <component :is="icons[kind]" aria-hidden="true" :stroke-width="1.8" />
      </span>
      <strong class="activity-title" :title="title">{{ title }}</strong>
      <span class="activity-note"><slot /></span>
      <ChevronRight class="activity-arrow" aria-hidden="true" :stroke-width="1.7" />
    </span>
  </span>
</template>

<style scoped>
.activity-pill,
.activity-surface {
  color: var(--ui-text-primary);
  transition: border-color .18s, box-shadow .18s, transform .18s;
}
.activity-menu-label[data-kind="team"],
.activity-pill[data-kind="team"],
.activity-surface[data-kind="team"] { --tint: #5b49ed; --light: #968aff; }
.activity-menu-label[data-kind="lottery"],
.activity-pill[data-kind="lottery"],
.activity-surface[data-kind="lottery"] { --tint: #ed690c; --light: #ffb449; }
.activity-menu-label[data-kind="points"],
.activity-pill[data-kind="points"],
.activity-surface[data-kind="points"] { --tint: #0ea5e9; --light: #71baff; }
.activity-menu-label[data-kind="rebate"],
.activity-pill[data-kind="rebate"],
.activity-surface[data-kind="rebate"] { --tint: #079669; --light: #65ce9a; }

.activity-menu-label { display: inline-flex; align-items: center; gap: 6px; white-space: nowrap; font-size: 13px; font-weight: 500; }
.activity-menu-badge { border-radius: 9999px; background: var(--tint); color: white; padding: 0 5px; font-size: 10px; font-weight: 600; }
.activity-menu-label > svg { width: 16px; height: 16px; flex-shrink: 0; color: var(--tint); }

.activity-pill {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  max-width: 100%;
  border-radius: 9999px;
  border: 1px solid color-mix(in srgb, var(--ui-border-primary) 92%, transparent);
  background: color-mix(in srgb, var(--ui-bg-elevated) 92%, transparent);
  backdrop-filter: blur(10px);
  padding: 8px 16px;
  box-shadow: 0 1px 2px rgba(15, 23, 42, 0.04);
  line-height: 1.3;
  white-space: nowrap;
}
.activity-pill:hover,
:focus-visible > .activity-pill,
[aria-expanded="true"] > .activity-pill {
  border-color: color-mix(in srgb, var(--tint) 65%, var(--ui-bg-elevated));
  box-shadow: 0 6px 16px -10px color-mix(in srgb, var(--tint) 45%, transparent);
  transform: translateY(-1px);
}
.activity-dot {
  width: 8px;
  height: 8px;
  flex-shrink: 0;
  border-radius: 9999px;
  background: var(--tint);
}
.activity-pill-title {
  font-size: 13px;
  font-weight: 600;
  color: var(--ui-text-primary);
}
.activity-pill-note {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  font-size: 12.5px;
  font-weight: 400;
  color: var(--ui-text-secondary);
}
@media (max-width: 639px) {
  .activity-pill {
    gap: 6px;
    padding: 6px 12px;
  }
  .activity-dot {
    width: 7px;
    height: 7px;
  }
  .activity-pill-title {
    font-size: 12.5px;
  }
  .activity-pill-note {
    font-size: 11.5px;
  }
}

.activity-surface {
  container-type: inline-size;
  display: grid;
  height: 100%;
  border-radius: 18px;
  border: 1px solid color-mix(in srgb, var(--tint) 16%, var(--ui-border-primary));
  background: color-mix(in srgb, var(--ui-bg-elevated) 92%, transparent);
  backdrop-filter: blur(10px);
  text-align: left;
}
.activity-surface:hover, :focus-visible > .activity-surface, [aria-expanded="true"] > .activity-surface {
  border-color: color-mix(in srgb, var(--tint) 52%, var(--ui-bg-elevated));
  box-shadow: 0 8px 20px -12px color-mix(in srgb, var(--tint) 38%, transparent);
  transform: translateY(-1px);
}
.activity-body {
  display: grid;
  grid-template-areas: "icon title arrow" "icon note arrow";
  grid-template-columns: auto minmax(0, 1fr) auto;
  align-content: center;
  align-items: center;
  gap: 2px 10px;
  min-height: 60px;
  padding: 10px 14px;
}
.activity-icon {
  grid-area: icon;
  display: grid;
  place-items: center;
  width: 34px;
  aspect-ratio: 1;
  border-radius: 11px;
  background: linear-gradient(145deg, var(--light), var(--tint) 90%);
  box-shadow: inset 0 1px 1px #fff5, 0 3px 8px -2px color-mix(in srgb, var(--tint) 30%, transparent);
  color: white;
}
.activity-icon svg { width: 56%; height: 56%; }
.activity-title { grid-area: title; font-size: 14.5px; line-height: 1.3; font-weight: 650; }
.activity-note { grid-area: note; color: var(--ui-text-secondary); font-size: 12px; line-height: 1.4; }
.activity-title, .activity-note { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.activity-arrow { grid-area: arrow; width: 16px; color: var(--ui-text-secondary); }
@container (max-width: 258px) {
  .activity-body { padding: 9px 10px; column-gap: 8px; }
  .activity-icon { width: 32px; border-radius: 10px; }
  .activity-note { font-size: 11.5px; }
  .activity-title { font-size: 14px; }
  .activity-arrow { width: 14px; }
}
@container (max-width: 245px) {
  .activity-body {
    grid-template-areas: "icon title arrow" "note note note";
    gap: 5px 7px;
    min-height: 60px;
  }
  .activity-icon { width: 26px; border-radius: 8px; }
  .activity-title { font-size: 13.5px; }
  .activity-title:lang(en) { font-size: 12.5px; white-space: normal; line-height: 1.18; overflow-wrap: anywhere; }
  .activity-note { font-size: 11px; }
}
@container (max-width: 180px) {
  .activity-arrow:lang(en) { display: none; }
}
@container (max-width: 157px) {
  .activity-body { padding-inline: 7px; column-gap: 5px; }
  .activity-arrow { display: none; }
  .activity-note { font-size: 10.5px; white-space: normal; }
}
@media (prefers-reduced-motion: reduce) {
  .activity-pill,
  .activity-surface { transition: none; }
  .activity-pill:hover,
  .activity-surface:hover { transform: none; }
}
</style>
