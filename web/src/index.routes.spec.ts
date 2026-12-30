import { beforeAll, describe, expect, it, vi } from 'vitest'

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
  component?: unknown
}

const isComponent = (value: unknown) => {
  if (typeof value === 'function') {
    return true
  }
  if (!value || typeof value !== 'object') {
    return false
  }
  const candidate = value as { render?: unknown; setup?: unknown }
  return Boolean(candidate.render || candidate.setup)
}

const loadRoutes = async () => {
  const app = (await import('./index')).default as unknown as {
    setup: () => { routes: Route[] }
  }
  return app.setup().routes
}

describe('route components', () => {
  let routes: Route[]

  beforeAll(async () => {
    routes = await loadRoutes()
  })

  it('resolves every lazy view to a component', async () => {
    const lazy = routes.filter((route) => typeof route.component === 'function')

    expect(lazy).toHaveLength(1)

    for (const route of lazy) {
      const module = await (route.component as () => Promise<{ default?: unknown }>)()
      expect(isComponent(module.default), `route ${route.name} does not export a component`).toBe(
        true
      )
    }
  })

  it('mounts a component on the root route', () => {
    const rootRoute = routes.find((route) => route.path === '/')

    expect(isComponent(rootRoute?.component)).toBe(true)
  })

  it('declares unique route names', () => {
    const names = routes.map((route) => route.name).filter(Boolean) as string[]

    expect(new Set(names).size).toBe(names.length)
  })

  it('rejects modules that are not components', () => {
    expect(isComponent({})).toBe(false)
    expect(isComponent(null)).toBe(false)
    expect(isComponent('PhotosView')).toBe(false)
    expect(isComponent({ setup: (): undefined => undefined })).toBe(true)
  })
})
