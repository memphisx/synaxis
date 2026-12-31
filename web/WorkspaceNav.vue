<script>
export const links = [
  ['Overview', 'tiles', '#1589da'],
  ['Clients', 'monitor', '#1789ba'],
  ['Sessions', 'terminal', '#627988'],
  ['Inbox', 'mail', '#e57921'],
  ['Projects', 'package', '#178b91'],
  ['Approvals', 'security', '#b17821'],
  ['Delegations', 'sharing', '#009e9f'],
  ['Factory', 'package', '#7358d3'],
  ['Supervision', 'security', '#7153c8'],
  ['Profiles', 'security', '#4981bb'],
  ['Settings', 'tiles', '#718798'],
  ['Analytics', 'tiles', '#287fc2'],
  ['History', 'clock', '#5583be'],
]
</script>
<script setup>
import { HdAppIcon } from '@etesian-design/vue'
import { ref, watch, nextTick } from 'vue'
const menu = ref(false)
const more = ref()
const rail = ref()
async function toggleMenu() {
  menu.value = !menu.value
  await nextTick()
  if (menu.value) rail.value.querySelector('.extra a')?.focus()
  else more.value.focus()
}
const props = defineProps({ page: String, connected: Boolean, pending: Number })
watch(
  () => props.page,
  () => (menu.value = false),
)
</script>
<template>
  <div v-if="menu" class="veil" @click="menu = false"></div>
  <nav
    ref="rail"
    aria-label="Workspace"
    :class="{ expanded: menu }"
    @keydown.esc="menu && toggleMenu()"
  >
    <div class="brand">
      <svg width="38" height="38" viewBox="0 0 40 40">
        <path
          d="M9 12 20 6 31 12 31 26 20 33 9 26 9 12 31 26M31 12 9 26"
          stroke="#70cbff"
          stroke-width="2"
          fill="none"
        />
        <circle
          v-for="pt in [
            [9, 12],
            [20, 6],
            [31, 12],
            [31, 26],
            [20, 33],
            [9, 26],
          ]"
          :cx="pt[0]"
          :cy="pt[1]"
          r="4"
          fill="#fff"
        /></svg
      >Synaxis
    </div>
    <div class="caption">Workspace</div>
    <div
      v-for="([label, art, color], index) in links"
      :key="label"
      class="item"
      :class="{ selected: page === label, extra: index >= 4 }"
    >
      <span inert
        ><HdAppIcon label="" :art="art" :color="color" :size="30"
      /></span>
      <a
        @click="menu = false"
        :href="'#' + label.toLowerCase()"
        :aria-current="page === label ? 'page' : undefined"
        ><span :class="{ wide: label === 'Delegations' }">{{ label }}</span
        ><span v-if="label === 'Delegations'" class="compact">Tasks</span></a
      >
      <b v-if="label === 'Inbox' && pending">{{ pending }}</b>
    </div>
    <button class="more" ref="more" :aria-expanded="menu" @click="toggleMenu">
      <span>•••</span>{{ menu ? 'Close' : 'More' }}
    </button>
    <div class="connection">
      <i :class="{ up: connected }"></i
      >{{ connected ? 'Connected' : 'Reconnecting…' }}
    </div>
  </nav>
</template>
<style scoped>
nav {
  position: fixed;
  inset: 0 auto 0 0;
  width: var(--rail);
  background: linear-gradient(155deg, #232d38, #10161c 87%);
  display: flex;
  flex-direction: column;
  gap: 5px;
  padding: 20px 12px;
  overflow: auto;
  z-index: 10;
  color: white;
}
.brand,
.item {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 12px;
}
.brand {
  font-size: 26px;
  letter-spacing: -0.9px;
  font-weight: 600;
  margin-bottom: 18px;
}
.caption {
  font-size: 11px;
  letter-spacing: 1.6px;
  text-transform: uppercase;
  color: #bbcad9;
  padding: 8px 12px;
}
.item {
  position: relative;
  border-radius: 10px;
  font-weight: 500;
}
.item:hover {
  background: #ffffff14;
}
.item.selected {
  background: linear-gradient(#248ad5, #0a65a9);
}
.item :deep(.hd-app-icon) {
  width: auto !important;
  display: flex !important;
  gap: 0 !important;
}
.item :deep(.hd-app-icon__label) {
  display: none !important;
}
a {
  color: inherit;
  text-decoration: none;
  font-size: 15px;
}
.compact {
  display: none;
}
a:after {
  content: '';
  position: absolute;
  inset: 0;
}
.item:focus-within {
  outline: 2px solid #85cffb;
}
.connection {
  margin-top: auto;
  padding: 18px 12px 0;
  border-top: 1px solid #ffffff23;
  font-size: 13px;
}
b {
  pointer-events: none;
  margin-left: auto;
  background: #b54706;
  border-radius: 20px;
  padding: 2px 6px;
  font-size: 11px;
}
.more,
.veil {
  display: none;
}
@media (max-width: 960px) {
  .veil {
    display: block;
    position: fixed;
    inset: 0;
    background: #11233760;
    z-index: 9;
  }
  nav {
    flex-wrap: wrap;
    max-height: 92dvh;
  }
  .item.extra {
    display: none;
  }
  nav.expanded .extra {
    display: flex;
    order: -1;
    flex: 0 0 33.33%;
    margin-bottom: 8px;
  }
  .more {
    display: flex;
    flex: 1;
    flex-direction: column;
    justify-content: center;
    align-items: center;
    gap: 3px;
    border: 0;
    background: none;
    color: white;
    font-size: 12px;
    cursor: pointer;
  }
  .more span {
    font-size: 18px;
    line-height: 30px;
  }
  .compact {
    display: inline;
  }
  .wide {
    display: none;
  }
  nav {
    inset: auto 0 0;
    width: auto;
    flex-direction: row;
    gap: 0;
    padding: 5px 2px calc(5px + env(safe-area-inset-bottom));
  }
  .brand,
  .caption,
  .connection {
    display: none;
  }
  .item {
    flex: 1;
    min-width: 0;
    flex-direction: column;
    gap: 3px;
    padding: 5px 0;
  }
  a {
    font-size: clamp(9px, 2.7vw, 12px);
  }
  b {
    position: absolute;
    top: 0;
    right: 8%;
    pointer-events: none;
  }
}
</style>
