<script setup lang="ts">
import { useAppStore } from '@/stores/app'
import { SKINS } from './skins'

const app = useAppStore()
</script>

<template>
  <aside class="control-sidebar control-sidebar-dark">
    <button type="button" class="modra-control__close" title="关闭" @click="app.toggleControlSidebar()">
      <i class="fa fa-times" />
    </button>
    <div class="modra-control">
      <h4 class="modra-control__title">布局选项</h4>
      <div class="checkbox">
        <label>
          <input
            type="checkbox"
            :checked="app.multipleTab"
            @change="app.setOption('multipleTab', ($event.target as HTMLInputElement).checked)"
          > 多标签
        </label>
      </div>
      <div class="checkbox">
        <label>
          <input
            type="checkbox"
            :checked="app.multipleNav"
            @change="app.setOption('multipleNav', ($event.target as HTMLInputElement).checked)"
          > 多级导航
        </label>
      </div>
      <div class="checkbox">
        <label>
          <input
            type="checkbox"
            :checked="app.showSubmenu"
            @change="app.setOption('showSubmenu', ($event.target as HTMLInputElement).checked)"
          > 默认展开全部子菜单
        </label>
      </div>
      <div class="checkbox">
        <label>
          <input
            type="checkbox"
            :checked="app.breadcrumb"
            @change="app.setOption('breadcrumb', ($event.target as HTMLInputElement).checked)"
          > 面包屑导航
        </label>
      </div>
      <div class="checkbox">
        <label>
          <input
            type="checkbox"
            :checked="app.sidebarCollapsed"
            @change="app.setOption('sidebarCollapsed', ($event.target as HTMLInputElement).checked)"
          > 折叠侧栏
        </label>
      </div>

      <h4 class="modra-control__title">主题皮肤</h4>
      <div class="modra-skins">
        <a
          v-for="skin in SKINS"
          :key="skin.name"
          href="#"
          class="modra-skin"
          :class="{ active: app.skin === skin.name }"
          :title="skin.label"
          @click.prevent="app.setSkin(skin.name)"
        >
          <span class="modra-skin__swatch" :style="{ background: skin.color }" />
          <span class="modra-skin__label">{{ skin.label }}</span>
        </a>
      </div>
    </div>
  </aside>
</template>
