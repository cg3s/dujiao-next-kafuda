<script setup lang="ts">
import { ChevronRight, CircleStar, Gift, UsersRound, Wallet } from 'lucide-vue-next'

const icons = { team: UsersRound, lottery: Gift, points: CircleStar, rebate: Wallet }
defineProps<{ kind: keyof typeof icons; title: string }>()
</script>

<template>
  <span class="activity-surface" :data-kind="kind">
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
.activity-surface {
  container-type: inline-size;
  display: grid;
  height: 100%;
  border-radius: 16px;
  border: 1px solid color-mix(in srgb, var(--tint) 17%, var(--ui-bg-elevated));
  background: linear-gradient(110deg,
    color-mix(in srgb, var(--tint) 7%, var(--ui-bg-elevated)),
    color-mix(in srgb, var(--tint) 4%, var(--ui-bg-elevated)));
  color: var(--ui-text-primary);
  text-align: left;
  transition: border-color .18s, box-shadow .18s;
}
.activity-surface[data-kind="team"] { --tint: #5b49ed; --light: #968aff; }
.activity-surface[data-kind="lottery"] { --tint: #ed690c; --light: #ffb449; }
.activity-surface[data-kind="points"] { --tint: #2772e9; --light: #71baff; }
.activity-surface[data-kind="rebate"] { --tint: #079669; --light: #65ce9a; }
.activity-surface:hover, :focus-visible > .activity-surface, [aria-expanded="true"] > .activity-surface {
  border-color: color-mix(in srgb, var(--tint) 48%, var(--ui-bg-elevated));
  box-shadow: 0 4px 14px color-mix(in srgb, var(--tint) 10%, transparent);
}
.activity-body {
  display: grid;
  grid-template-areas: "icon title arrow" "icon note arrow";
  grid-template-columns: auto minmax(0, 1fr) auto;
  align-content: center;
  align-items: center;
  gap: 3px 10px;
  min-height: 76px;
  padding: 12px 14px;
}
.activity-icon {
  grid-area: icon;
  display: grid;
  place-items: center;
  width: 42px;
  aspect-ratio: 1;
  border-radius: 13px;
  background: linear-gradient(145deg, var(--light), var(--tint) 90%);
  box-shadow: inset 0 1px 1px #fff5, 0 3px 7px color-mix(in srgb, var(--tint) 15%, transparent);
  color: white;
}
.activity-icon svg { width: 58%; height: 58%; }
.activity-title { grid-area: title; font-size: 16px; line-height: 1.35; font-weight: 650; }
.activity-note { grid-area: note; color: var(--ui-text-secondary); font-size: 13px; line-height: 1.45; }
.activity-title, .activity-note { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.activity-arrow { grid-area: arrow; width: 18px; color: var(--ui-text-secondary); }
@container (max-width: 258px) {
  .activity-body { padding: 10px; column-gap: 8px; }
  .activity-icon { width: 36px; border-radius: 11px; }
  .activity-note { font-size: 12px; }
  .activity-title { font-size: 15px; }
  .activity-arrow { width: 15px; }
}
@container (max-width: 245px) {
  .activity-body {
    grid-template-areas: "icon title arrow" "note note note";
    gap: 6px 7px;
    min-height: 72px;
  }
  .activity-icon { width: 28px; border-radius: 9px; }
  .activity-title { font-size: 14px; }
  .activity-title:lang(en) { font-size: 13px; white-space: normal; line-height: 1.18; overflow-wrap: anywhere; }
  .activity-note { font-size: 11.5px; }
}
@container (max-width: 180px) {
  .activity-arrow:lang(en) { display: none; }
}
@container (max-width: 157px) {
  .activity-body { padding-inline: 7px; column-gap: 5px; }
  .activity-arrow { display: none; }
  .activity-note { font-size: 11px; white-space: normal; }
}
</style>
