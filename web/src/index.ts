import '@fontsource/fira-sans/400.css'
import '@fontsource/fira-sans/400-italic.css'
import '@fontsource/fira-sans/600.css'
import '@fontsource/fira-sans/800.css'
import '@fontsource/alfa-slab-one/400.css'
import { defineWebApplication, Extension, AppMenuItemExtension } from '@opencloud-eu/web-pkg'
import { urlJoin } from '@opencloud-eu/web-client'
import type { RouteRecordRaw } from 'vue-router'
import { computed } from 'vue'
import { useGettext } from 'vue3-gettext'
import App from './App.vue'
import './calino.css'
import translations from '../l10n/translations.json'

const appId = 'ocphotos'

export default defineWebApplication({
  setup() {
    const { $gettext } = useGettext()

    const appInfo = {
      id: appId,
      name: $gettext('Photos'),
      icon: 'image',
      color: '#6D28D9',
      extensions: [
        {
          mimeType: 'image',
          routeName: 'ocphotos-photos-viewer',
          label: $gettext('Photos')
        },
        {
          mimeType: 'video',
          routeName: 'ocphotos-photos-viewer',
          label: $gettext('Photos')
        }
      ]
    }

    const routes: RouteRecordRaw[] = [
      {
        path: '/',
        name: 'photos-root',
        component: App,
        meta: { authContext: 'user', title: $gettext('Photos') }
      },
      {
        path: '/:driveAliasAndItem(.*)?',
        name: 'photos-viewer',
        component: () => import('./views/FileOpenView.vue'),
        meta: { authContext: 'user', title: $gettext('Photos') }
      }
    ]

    const extensions = computed<Extension[]>(() => {
      const menuItems: AppMenuItemExtension[] = [
        {
          id: `app.${appInfo.id}.menuItem`,
          type: 'appMenuItem',
          label: () => appInfo.name,
          color: appInfo.color,
          icon: appInfo.icon,
          path: urlJoin(appInfo.id),
          priority: 10.4
        }
      ]
      return [...menuItems]
    })

    return {
      appInfo,
      routes,
      translations,
      extensions
    }
  }
})
