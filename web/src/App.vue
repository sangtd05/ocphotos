<template>
  <div class="ocphotos-app">
    <div class="ph-body">
      <aside class="ph-sidebar" :class="{ open: sidebarOpen }" aria-label="Photos navigation">
        <div class="ph-side-brand">
          <div class="brand-text"><strong>Photos</strong><span>{{ $gettext('Photo library') }}</span></div>
        </div>
        <div class="ph-side-scroll">
          <div class="ph-side-caption">{{ $gettext('Library') }}</div>
          <nav class="ph-side-nav">
            <button
              v-for="item in libraryItems"
              :key="item.key"
              class="ph-side-row"
              :class="{ active: current === item.key }"
              @click="open(item.key)"
            >
              <component :is="item.icon" :size="17" />
              <span class="ph-side-label" v-text="$gettext(item.label)" />
            </button>
          </nav>
          <div class="ph-side-caption">{{ $gettext('Collections') }}</div>
          <nav class="ph-side-nav">
            <button
              v-for="item in collectionItems"
              :key="item.key"
              class="ph-side-row"
              :class="{ active: current === item.key }"
              @click="open(item.key)"
            >
              <component :is="item.icon" :size="17" />
              <span class="ph-side-label" v-text="$gettext(item.label)" />
            </button>
          </nav>
        </div>
        <div class="ph-side-footer">
          <button class="ph-btn wide" :disabled="scanning" @click="rescan">
            <RefreshCw :size="16" :class="{ spin: scanning }" />
            <span v-text="$gettext('Rescan library')" />
          </button>
          <button class="ph-side-row" :class="{ active: current === 'settings' }" @click="open('settings')">
            <Settings :size="17" />
            <span class="ph-side-label" v-text="$gettext('Settings')" />
          </button>
        </div>
      </aside>
      <div v-if="sidebarOpen" class="ph-side-backdrop" @click="sidebarOpen = false" />

      <main class="ph-main">
        <button
          class="ph-sidebar-toggle ph-mobile-toggle"
          :aria-label="$gettext('Navigation')"
          @click="sidebarOpen = !sidebarOpen"
        >
          <PanelLeft :size="20" />
        </button>
        <component :is="viewComponent" />
      </main>
    </div>
  </div>
</template>

<script lang="ts">
import { computed, defineAsyncComponent, defineComponent, ref, watch } from 'vue'
import {
  Archive,
  CalendarHeart,
  Compass,
  Copy,
  Folder,
  Heart,
  Image,
  Images,
  Map,
  MapPin,
  PanelLeft,
  RefreshCw,
  Settings,
  Tags
} from 'lucide-vue-next'
import { usePhotoLibrary } from './composables/usePhotoLibrary'
import { currentView, openView, PhotoView } from './lib/navigation'

const loaders: Record<string, () => Promise<unknown>> = {
  timeline: () => import('./views/TimelineView.vue'),
  memories: () => import('./views/MemoriesView.vue'),
  explore: () => import('./views/ExploreView.vue'),
  albums: () => import('./views/AlbumsView.vue'),
  places: () => import('./views/PlacesView.vue'),
  tags: () => import('./views/TagsView.vue'),
  folders: () => import('./views/FoldersView.vue'),
  map: () => import('./views/MapView.vue'),
  favorites: () => import('./views/FavoritesView.vue'),
  duplicates: () => import('./views/DuplicatesView.vue'),
  archive: () => import('./views/ArchiveView.vue'),
  settings: () => import('./views/SettingsView.vue')
}

const components = Object.fromEntries(
  Object.entries(loaders).map(([key, loader]) => [key, defineAsyncComponent(loader as never)])
)

export default defineComponent({
  name: 'PhotosApp',
  components: { PanelLeft, RefreshCw, Settings },
  setup() {
    const sidebarOpen = ref(false)
    const scanning = ref(false)
    const { rescan: requestRescan } = usePhotoLibrary()

    const libraryItems = [
      { key: 'timeline', label: 'Timeline', icon: Image },
      { key: 'memories', label: 'On this day', icon: CalendarHeart },
      { key: 'explore', label: 'Explore', icon: Compass },
      { key: 'albums', label: 'Albums', icon: Images }
    ]
    const collectionItems = [
      { key: 'places', label: 'Places', icon: MapPin },
      { key: 'tags', label: 'Tags', icon: Tags },
      { key: 'folders', label: 'Folders', icon: Folder },
      { key: 'map', label: 'Map', icon: Map },
      { key: 'favorites', label: 'Favorites', icon: Heart },
      { key: 'duplicates', label: 'Duplicates', icon: Copy },
      { key: 'archive', label: 'Archive', icon: Archive }
    ]

    const current = computed(() => currentView.value)
    const viewComponent = computed(() => components[current.value])

    const open = (key: string) => {
      openView(key as PhotoView)
    }

    const rescan = async () => {
      scanning.value = true
      try {
        await requestRescan()
      } finally {
        scanning.value = false
      }
    }

    watch(current, () => {
      sidebarOpen.value = false
    })

    return {
      sidebarOpen,
      scanning,
      libraryItems,
      collectionItems,
      current,
      viewComponent,
      open,
      rescan
    }
  }
})
</script>
