/* eslint-disable prettier/prettier */
import type { AdonisEndpoint } from '@tuyau/core/types'
import type { Registry } from './schema.d.ts'
import type { ApiDefinition } from './tree.d.ts'

export type { Route, Path } from './schema.d.ts'

const placeholder: any = {}

const routes = {
  'health.live': {
    methods: ["GET","HEAD"],
    pattern: '/health/live',
    tokens: [[0,"health"],[0,"live"]],
    types: placeholder as Registry['health.live']['types'],
  },
  'auth.new_account.show': {
    methods: ["GET","HEAD"],
    pattern: '/api/v1/auth/signup',
    tokens: [[0,"api"],[0,"v1"],[0,"auth"],[0,"signup"]],
    types: placeholder as Registry['auth.new_account.show']['types'],
  },
  'auth.new_account.store': {
    methods: ["POST"],
    pattern: '/api/v1/auth/signup',
    tokens: [[0,"api"],[0,"v1"],[0,"auth"],[0,"signup"]],
    types: placeholder as Registry['auth.new_account.store']['types'],
  },
  'auth.session.store': {
    methods: ["POST"],
    pattern: '/api/v1/auth/login',
    tokens: [[0,"api"],[0,"v1"],[0,"auth"],[0,"login"]],
    types: placeholder as Registry['auth.session.store']['types'],
  },
  'profile.profile.show': {
    methods: ["GET","HEAD"],
    pattern: '/api/v1/account/profile',
    tokens: [[0,"api"],[0,"v1"],[0,"account"],[0,"profile"]],
    types: placeholder as Registry['profile.profile.show']['types'],
  },
  'profile.session.destroy': {
    methods: ["POST"],
    pattern: '/api/v1/account/logout',
    tokens: [[0,"api"],[0,"v1"],[0,"account"],[0,"logout"]],
    types: placeholder as Registry['profile.session.destroy']['types'],
  },
  'devices.index': {
    methods: ["GET","HEAD"],
    pattern: '/api/v1/devices',
    tokens: [[0,"api"],[0,"v1"],[0,"devices"]],
    types: placeholder as Registry['devices.index']['types'],
  },
  'devices.show': {
    methods: ["GET","HEAD"],
    pattern: '/api/v1/devices/:id',
    tokens: [[0,"api"],[0,"v1"],[0,"devices"],[1,"id"]],
    types: placeholder as Registry['devices.show']['types'],
  },
  'devices.store': {
    methods: ["POST"],
    pattern: '/api/v1/devices',
    tokens: [[0,"api"],[0,"v1"],[0,"devices"]],
    types: placeholder as Registry['devices.store']['types'],
  },
  'devices.patch': {
    methods: ["PATCH"],
    pattern: '/api/v1/devices/:id',
    tokens: [[0,"api"],[0,"v1"],[0,"devices"],[1,"id"]],
    types: placeholder as Registry['devices.patch']['types'],
  },
  'devices.delete': {
    methods: ["DELETE"],
    pattern: '/api/v1/devices/:id',
    tokens: [[0,"api"],[0,"v1"],[0,"devices"],[1,"id"]],
    types: placeholder as Registry['devices.delete']['types'],
  },
  'devices.credential': {
    methods: ["POST"],
    pattern: '/api/v1/devices/:id/credential',
    tokens: [[0,"api"],[0,"v1"],[0,"devices"],[1,"id"],[0,"credential"]],
    types: placeholder as Registry['devices.credential']['types'],
  },
  'renderers.index': {
    methods: ["GET","HEAD"],
    pattern: '/api/v1/renderers',
    tokens: [[0,"api"],[0,"v1"],[0,"renderers"]],
    types: placeholder as Registry['renderers.index']['types'],
  },
  'renderers.show': {
    methods: ["GET","HEAD"],
    pattern: '/api/v1/renderers/:id',
    tokens: [[0,"api"],[0,"v1"],[0,"renderers"],[1,"id"]],
    types: placeholder as Registry['renderers.show']['types'],
  },
  'renderers.store': {
    methods: ["POST"],
    pattern: '/api/v1/renderers',
    tokens: [[0,"api"],[0,"v1"],[0,"renderers"]],
    types: placeholder as Registry['renderers.store']['types'],
  },
  'renderers.patch': {
    methods: ["PATCH"],
    pattern: '/api/v1/renderers/:id',
    tokens: [[0,"api"],[0,"v1"],[0,"renderers"],[1,"id"]],
    types: placeholder as Registry['renderers.patch']['types'],
  },
  'renderers.delete': {
    methods: ["DELETE"],
    pattern: '/api/v1/renderers/:id',
    tokens: [[0,"api"],[0,"v1"],[0,"renderers"],[1,"id"]],
    types: placeholder as Registry['renderers.delete']['types'],
  },
  'renderers.token': {
    methods: ["POST"],
    pattern: '/api/v1/renderers/:id/token',
    tokens: [[0,"api"],[0,"v1"],[0,"renderers"],[1,"id"],[0,"token"]],
    types: placeholder as Registry['renderers.token']['types'],
  },
  'scenes.index': {
    methods: ["GET","HEAD"],
    pattern: '/api/v1/scenes',
    tokens: [[0,"api"],[0,"v1"],[0,"scenes"]],
    types: placeholder as Registry['scenes.index']['types'],
  },
  'scenes.show': {
    methods: ["GET","HEAD"],
    pattern: '/api/v1/scenes/:id',
    tokens: [[0,"api"],[0,"v1"],[0,"scenes"],[1,"id"]],
    types: placeholder as Registry['scenes.show']['types'],
  },
  'scenes.store': {
    methods: ["POST"],
    pattern: '/api/v1/scenes',
    tokens: [[0,"api"],[0,"v1"],[0,"scenes"]],
    types: placeholder as Registry['scenes.store']['types'],
  },
  'scenes.patch': {
    methods: ["PATCH"],
    pattern: '/api/v1/scenes/:id',
    tokens: [[0,"api"],[0,"v1"],[0,"scenes"],[1,"id"]],
    types: placeholder as Registry['scenes.patch']['types'],
  },
  'scenes.delete': {
    methods: ["DELETE"],
    pattern: '/api/v1/scenes/:id',
    tokens: [[0,"api"],[0,"v1"],[0,"scenes"],[1,"id"]],
    types: placeholder as Registry['scenes.delete']['types'],
  },
  'device.bootstrap': {
    methods: ["GET","HEAD"],
    pattern: '/api/v1/device/bootstrap',
    tokens: [[0,"api"],[0,"v1"],[0,"device"],[0,"bootstrap"]],
    types: placeholder as Registry['device.bootstrap']['types'],
  },
  'event_stream': {
    methods: ["GET","HEAD"],
    pattern: '/__transmit/events',
    tokens: [[0,"__transmit"],[0,"events"]],
    types: placeholder as Registry['event_stream']['types'],
  },
  'subscribe': {
    methods: ["POST"],
    pattern: '/__transmit/subscribe',
    tokens: [[0,"__transmit"],[0,"subscribe"]],
    types: placeholder as Registry['subscribe']['types'],
  },
  'unsubscribe': {
    methods: ["POST"],
    pattern: '/__transmit/unsubscribe',
    tokens: [[0,"__transmit"],[0,"unsubscribe"]],
    types: placeholder as Registry['unsubscribe']['types'],
  },
} as const satisfies Record<string, AdonisEndpoint>

export { routes }

export const registry = {
  routes,
  $tree: {} as ApiDefinition,
}

declare module '@tuyau/core/types' {
  export interface UserRegistry {
    routes: typeof routes
    $tree: ApiDefinition
  }
}
