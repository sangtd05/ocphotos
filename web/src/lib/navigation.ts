import { ref } from 'vue'

export type PhotoView =
  | 'timeline'
  | 'memories'
  | 'explore'
  | 'albums'
  | 'places'
  | 'tags'
  | 'folders'
  | 'map'
  | 'favorites'
  | 'duplicates'
  | 'archive'
  | 'settings'

export const currentView = ref<PhotoView>('timeline')

export const openView = (view: PhotoView) => {
  currentView.value = view
}
