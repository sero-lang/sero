import { h } from 'vue'
import type { Theme } from 'vitepress'
import DefaultTheme from 'vitepress/theme'
import QuickTaste from './QuickTaste.md'
import './custom.css'

export default {
  extends: DefaultTheme,
  Layout() {
    return h(DefaultTheme.Layout, null, {
      'home-hero-image': () =>
        h('div', { class: 'sero-hero-code vp-doc' }, [h(QuickTaste)])
    })
  }
} satisfies Theme
