import { describe, expect, it, vi } from 'vitest'

vi.mock('@opencloud-eu/web-pkg', () => ({
  defineWebApplication: (config: unknown) => config
}))

vi.mock('@opencloud-eu/web-client', () => ({
  urlJoin: (...parts: string[]) => parts.filter(Boolean).join('/')
}))

vi.mock('vue3-gettext', () => ({
  useGettext: () => ({ $gettext: (msg: string) => msg })
}))

type Route = {
  path: string
  name?: string
  meta?: Record<string, unknown>
  component?: unknown
}

const load = async () => {
  const app = (await import('./index')).default as unknown as {
    setup: () => {
      appInfo: {
        id: string
        name: string
        icon: string
        extensions: Array<{ mimeType: string; routeName: string }>
      }
      routes: Route[]
      translations: Record<string, unknown>
      extensions: { value: Array<Record<string, unknown>> }
    }
  }
  return app.setup()
}

describe('extension registration', () => {
  it('declares the app identity', async () => {
    const { appInfo } = await load()

    expect(appInfo.id).toBe('ocphotos')
    expect(appInfo.name).toBe('Photos')
    expect(appInfo.icon).toBe('image')
  })

  it('registers open-with for both images and videos against a real route', async () => {
    const { appInfo, routes } = await load()
    const routeNames = routes.map((r) => r.name)

    expect(appInfo.extensions.map((e) => e.mimeType)).toEqual(['image', 'video'])
    for (const ext of appInfo.extensions) {
      expect(ext.routeName).toBe(`${appInfo.id}-photos-viewer`)
      expect(routeNames).toContain(ext.routeName.slice(appInfo.id.length + 1))
    }
  })

  it('mounts the whole app on the root route', async () => {
    const { routes } = await load()
    const rootRoute = routes.find((r) => r.path === '/')

    expect(rootRoute?.name).toBe('photos-root')
    expect(rootRoute?.component).toBeTruthy()
  })

  it('keeps the open-with route as the catch-all', async () => {
    const { routes } = await load()
    const last = routes[routes.length - 1]

    expect(last.name).toBe('photos-viewer')
    expect(last.path).toBe('/:driveAliasAndItem(.*)?')
  })

  it('protects every route behind the user auth context', async () => {
    const { routes } = await load()

    expect(routes.length).toBeGreaterThan(0)
    for (const route of routes) {
      expect(route.meta?.authContext).toBe('user')
      expect(route.name).toMatch(/^photos-/)
    }
  })

  it('registers a single app menu item in the app switcher', async () => {
    const { extensions } = await load()

    expect(extensions.value).toHaveLength(1)
    expect(extensions.value[0]).toEqual(
      expect.objectContaining({
        id: 'app.ocphotos.menuItem',
        type: 'appMenuItem',
        path: 'ocphotos'
      })
    )
  })
})
