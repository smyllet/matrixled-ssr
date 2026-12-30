/* eslint-disable prettier/prettier */
/// <reference path="../manifest.d.ts" />

import type { ExtractBody, ExtractErrorResponse, ExtractQuery, ExtractQueryForGet, ExtractRawResponse, ExtractResponse, Method, PathWithRegistry, PatternsByMethod, RouteWithRegistry } from '@tuyau/core/types'
import type { InferInput, SimpleError } from '@vinejs/vine/types'
import type { routes } from './index.ts'

export type ParamValue = string | number | bigint | boolean

export interface Registry {
  'health.live': {
    methods: ["GET","HEAD"]
    pattern: '/health/live'
    types: {
      body: {}
      paramsTuple: []
      params: {}
      query: {}
      response: unknown
      errorResponse: unknown
      rawResponse: ExtractRawResponse<unknown>
    }
  }
  'auth.new_account.show': {
    methods: ["GET","HEAD"]
    pattern: '/api/v1/auth/signup'
    types: {
      body: {}
      paramsTuple: []
      params: {}
      query: {}
      response: ExtractResponse<Awaited<ReturnType<import('#controllers/new_account_controller').default['show']>>>
      errorResponse: ExtractErrorResponse<Awaited<ReturnType<import('#controllers/new_account_controller').default['show']>>>
      rawResponse: ExtractRawResponse<Awaited<ReturnType<import('#controllers/new_account_controller').default['show']>>>
    }
  }
  'auth.new_account.store': {
    methods: ["POST"]
    pattern: '/api/v1/auth/signup'
    types: {
      body: ExtractBody<InferInput<(typeof import('#validators/user').signupValidator)>>
      paramsTuple: []
      params: {}
      query: ExtractQuery<InferInput<(typeof import('#validators/user').signupValidator)>>
      response: ExtractResponse<Awaited<ReturnType<import('#controllers/new_account_controller').default['store']>>>
      errorResponse: ExtractErrorResponse<Awaited<ReturnType<import('#controllers/new_account_controller').default['store']>>> | { status: 422; response: { errors: SimpleError[] } }
      rawResponse: ExtractRawResponse<Awaited<ReturnType<import('#controllers/new_account_controller').default['store']>>> | { status: 422; response: { errors: SimpleError[] } }
    }
  }
  'auth.session.store': {
    methods: ["POST"]
    pattern: '/api/v1/auth/login'
    types: {
      body: ExtractBody<InferInput<(typeof import('#validators/user').loginValidator)>>
      paramsTuple: []
      params: {}
      query: ExtractQuery<InferInput<(typeof import('#validators/user').loginValidator)>>
      response: ExtractResponse<Awaited<ReturnType<import('#controllers/session_controller').default['store']>>>
      errorResponse: ExtractErrorResponse<Awaited<ReturnType<import('#controllers/session_controller').default['store']>>> | { status: 422; response: { errors: SimpleError[] } }
      rawResponse: ExtractRawResponse<Awaited<ReturnType<import('#controllers/session_controller').default['store']>>> | { status: 422; response: { errors: SimpleError[] } }
    }
  }
  'profile.profile.show': {
    methods: ["GET","HEAD"]
    pattern: '/api/v1/account/profile'
    types: {
      body: {}
      paramsTuple: []
      params: {}
      query: {}
      response: ExtractResponse<Awaited<ReturnType<import('#controllers/profile_controller').default['show']>>>
      errorResponse: ExtractErrorResponse<Awaited<ReturnType<import('#controllers/profile_controller').default['show']>>>
      rawResponse: ExtractRawResponse<Awaited<ReturnType<import('#controllers/profile_controller').default['show']>>>
    }
  }
  'profile.session.destroy': {
    methods: ["POST"]
    pattern: '/api/v1/account/logout'
    types: {
      body: {}
      paramsTuple: []
      params: {}
      query: {}
      response: ExtractResponse<Awaited<ReturnType<import('#controllers/session_controller').default['destroy']>>>
      errorResponse: ExtractErrorResponse<Awaited<ReturnType<import('#controllers/session_controller').default['destroy']>>>
      rawResponse: ExtractRawResponse<Awaited<ReturnType<import('#controllers/session_controller').default['destroy']>>>
    }
  }
  'devices.index': {
    methods: ["GET","HEAD"]
    pattern: '/api/v1/devices'
    types: {
      body: {}
      paramsTuple: []
      params: {}
      query: {}
      response: ExtractResponse<Awaited<ReturnType<import('#controllers/devices_controller').default['index']>>>
      errorResponse: ExtractErrorResponse<Awaited<ReturnType<import('#controllers/devices_controller').default['index']>>>
      rawResponse: ExtractRawResponse<Awaited<ReturnType<import('#controllers/devices_controller').default['index']>>>
    }
  }
  'devices.show': {
    methods: ["GET","HEAD"]
    pattern: '/api/v1/devices/:id'
    types: {
      body: {}
      paramsTuple: [ParamValue]
      params: { id: ParamValue }
      query: ExtractQueryForGet<InferInput<(typeof import('#validators/device').showDeviceValidator)>>
      response: ExtractResponse<Awaited<ReturnType<import('#controllers/devices_controller').default['show']>>>
      errorResponse: ExtractErrorResponse<Awaited<ReturnType<import('#controllers/devices_controller').default['show']>>> | { status: 422; response: { errors: SimpleError[] } }
      rawResponse: ExtractRawResponse<Awaited<ReturnType<import('#controllers/devices_controller').default['show']>>> | { status: 422; response: { errors: SimpleError[] } }
    }
  }
  'devices.store': {
    methods: ["POST"]
    pattern: '/api/v1/devices'
    types: {
      body: ExtractBody<InferInput<(typeof import('#validators/device').createDeviceValidator)>>
      paramsTuple: []
      params: {}
      query: ExtractQuery<InferInput<(typeof import('#validators/device').createDeviceValidator)>>
      response: ExtractResponse<Awaited<ReturnType<import('#controllers/devices_controller').default['store']>>>
      errorResponse: ExtractErrorResponse<Awaited<ReturnType<import('#controllers/devices_controller').default['store']>>> | { status: 422; response: { errors: SimpleError[] } }
      rawResponse: ExtractRawResponse<Awaited<ReturnType<import('#controllers/devices_controller').default['store']>>> | { status: 422; response: { errors: SimpleError[] } }
    }
  }
  'devices.patch': {
    methods: ["PATCH"]
    pattern: '/api/v1/devices/:id'
    types: {
      body: ExtractBody<InferInput<(typeof import('#validators/device').patchDeviceValidator)>>
      paramsTuple: [ParamValue]
      params: { id: ParamValue }
      query: ExtractQuery<InferInput<(typeof import('#validators/device').patchDeviceValidator)>>
      response: ExtractResponse<Awaited<ReturnType<import('#controllers/devices_controller').default['patch']>>>
      errorResponse: ExtractErrorResponse<Awaited<ReturnType<import('#controllers/devices_controller').default['patch']>>> | { status: 422; response: { errors: SimpleError[] } }
      rawResponse: ExtractRawResponse<Awaited<ReturnType<import('#controllers/devices_controller').default['patch']>>> | { status: 422; response: { errors: SimpleError[] } }
    }
  }
  'devices.delete': {
    methods: ["DELETE"]
    pattern: '/api/v1/devices/:id'
    types: {
      body: ExtractBody<InferInput<(typeof import('#validators/device').deleteDeviceValidator)>>
      paramsTuple: [ParamValue]
      params: { id: ParamValue }
      query: ExtractQuery<InferInput<(typeof import('#validators/device').deleteDeviceValidator)>>
      response: ExtractResponse<Awaited<ReturnType<import('#controllers/devices_controller').default['delete']>>>
      errorResponse: ExtractErrorResponse<Awaited<ReturnType<import('#controllers/devices_controller').default['delete']>>> | { status: 422; response: { errors: SimpleError[] } }
      rawResponse: ExtractRawResponse<Awaited<ReturnType<import('#controllers/devices_controller').default['delete']>>> | { status: 422; response: { errors: SimpleError[] } }
    }
  }
  'devices.credential': {
    methods: ["POST"]
    pattern: '/api/v1/devices/:id/credential'
    types: {
      body: ExtractBody<InferInput<(typeof import('#validators/device').rotateDeviceCredentialValidator)>>
      paramsTuple: [ParamValue]
      params: { id: ParamValue }
      query: ExtractQuery<InferInput<(typeof import('#validators/device').rotateDeviceCredentialValidator)>>
      response: ExtractResponse<Awaited<ReturnType<import('#controllers/devices_controller').default['rotateCredential']>>>
      errorResponse: ExtractErrorResponse<Awaited<ReturnType<import('#controllers/devices_controller').default['rotateCredential']>>> | { status: 422; response: { errors: SimpleError[] } }
      rawResponse: ExtractRawResponse<Awaited<ReturnType<import('#controllers/devices_controller').default['rotateCredential']>>> | { status: 422; response: { errors: SimpleError[] } }
    }
  }
  'renderers.index': {
    methods: ["GET","HEAD"]
    pattern: '/api/v1/renderers'
    types: {
      body: {}
      paramsTuple: []
      params: {}
      query: {}
      response: ExtractResponse<Awaited<ReturnType<import('#controllers/renderers_controller').default['index']>>>
      errorResponse: ExtractErrorResponse<Awaited<ReturnType<import('#controllers/renderers_controller').default['index']>>>
      rawResponse: ExtractRawResponse<Awaited<ReturnType<import('#controllers/renderers_controller').default['index']>>>
    }
  }
  'renderers.show': {
    methods: ["GET","HEAD"]
    pattern: '/api/v1/renderers/:id'
    types: {
      body: {}
      paramsTuple: [ParamValue]
      params: { id: ParamValue }
      query: ExtractQueryForGet<InferInput<(typeof import('#validators/renderer').showRendererValidator)>>
      response: ExtractResponse<Awaited<ReturnType<import('#controllers/renderers_controller').default['show']>>>
      errorResponse: ExtractErrorResponse<Awaited<ReturnType<import('#controllers/renderers_controller').default['show']>>> | { status: 422; response: { errors: SimpleError[] } }
      rawResponse: ExtractRawResponse<Awaited<ReturnType<import('#controllers/renderers_controller').default['show']>>> | { status: 422; response: { errors: SimpleError[] } }
    }
  }
  'renderers.store': {
    methods: ["POST"]
    pattern: '/api/v1/renderers'
    types: {
      body: ExtractBody<InferInput<(typeof import('#validators/renderer').createRendererValidator)>>
      paramsTuple: []
      params: {}
      query: ExtractQuery<InferInput<(typeof import('#validators/renderer').createRendererValidator)>>
      response: ExtractResponse<Awaited<ReturnType<import('#controllers/renderers_controller').default['store']>>>
      errorResponse: ExtractErrorResponse<Awaited<ReturnType<import('#controllers/renderers_controller').default['store']>>> | { status: 422; response: { errors: SimpleError[] } }
      rawResponse: ExtractRawResponse<Awaited<ReturnType<import('#controllers/renderers_controller').default['store']>>> | { status: 422; response: { errors: SimpleError[] } }
    }
  }
  'renderers.patch': {
    methods: ["PATCH"]
    pattern: '/api/v1/renderers/:id'
    types: {
      body: ExtractBody<InferInput<(typeof import('#validators/renderer').patchRendererValidator)>>
      paramsTuple: [ParamValue]
      params: { id: ParamValue }
      query: ExtractQuery<InferInput<(typeof import('#validators/renderer').patchRendererValidator)>>
      response: ExtractResponse<Awaited<ReturnType<import('#controllers/renderers_controller').default['patch']>>>
      errorResponse: ExtractErrorResponse<Awaited<ReturnType<import('#controllers/renderers_controller').default['patch']>>> | { status: 422; response: { errors: SimpleError[] } }
      rawResponse: ExtractRawResponse<Awaited<ReturnType<import('#controllers/renderers_controller').default['patch']>>> | { status: 422; response: { errors: SimpleError[] } }
    }
  }
  'renderers.delete': {
    methods: ["DELETE"]
    pattern: '/api/v1/renderers/:id'
    types: {
      body: ExtractBody<InferInput<(typeof import('#validators/renderer').deleteRendererValidator)>>
      paramsTuple: [ParamValue]
      params: { id: ParamValue }
      query: ExtractQuery<InferInput<(typeof import('#validators/renderer').deleteRendererValidator)>>
      response: ExtractResponse<Awaited<ReturnType<import('#controllers/renderers_controller').default['delete']>>>
      errorResponse: ExtractErrorResponse<Awaited<ReturnType<import('#controllers/renderers_controller').default['delete']>>> | { status: 422; response: { errors: SimpleError[] } }
      rawResponse: ExtractRawResponse<Awaited<ReturnType<import('#controllers/renderers_controller').default['delete']>>> | { status: 422; response: { errors: SimpleError[] } }
    }
  }
  'renderers.token': {
    methods: ["POST"]
    pattern: '/api/v1/renderers/:id/token'
    types: {
      body: ExtractBody<InferInput<(typeof import('#validators/renderer').rotateRendererTokenValidator)>>
      paramsTuple: [ParamValue]
      params: { id: ParamValue }
      query: ExtractQuery<InferInput<(typeof import('#validators/renderer').rotateRendererTokenValidator)>>
      response: ExtractResponse<Awaited<ReturnType<import('#controllers/renderers_controller').default['rotateToken']>>>
      errorResponse: ExtractErrorResponse<Awaited<ReturnType<import('#controllers/renderers_controller').default['rotateToken']>>> | { status: 422; response: { errors: SimpleError[] } }
      rawResponse: ExtractRawResponse<Awaited<ReturnType<import('#controllers/renderers_controller').default['rotateToken']>>> | { status: 422; response: { errors: SimpleError[] } }
    }
  }
  'scenes.index': {
    methods: ["GET","HEAD"]
    pattern: '/api/v1/scenes'
    types: {
      body: {}
      paramsTuple: []
      params: {}
      query: {}
      response: ExtractResponse<Awaited<ReturnType<import('#controllers/scenes_controller').default['index']>>>
      errorResponse: ExtractErrorResponse<Awaited<ReturnType<import('#controllers/scenes_controller').default['index']>>>
      rawResponse: ExtractRawResponse<Awaited<ReturnType<import('#controllers/scenes_controller').default['index']>>>
    }
  }
  'scenes.show': {
    methods: ["GET","HEAD"]
    pattern: '/api/v1/scenes/:id'
    types: {
      body: {}
      paramsTuple: [ParamValue]
      params: { id: ParamValue }
      query: ExtractQueryForGet<InferInput<(typeof import('#validators/scene').showSceneValidator)>>
      response: ExtractResponse<Awaited<ReturnType<import('#controllers/scenes_controller').default['show']>>>
      errorResponse: ExtractErrorResponse<Awaited<ReturnType<import('#controllers/scenes_controller').default['show']>>> | { status: 422; response: { errors: SimpleError[] } }
      rawResponse: ExtractRawResponse<Awaited<ReturnType<import('#controllers/scenes_controller').default['show']>>> | { status: 422; response: { errors: SimpleError[] } }
    }
  }
  'scenes.store': {
    methods: ["POST"]
    pattern: '/api/v1/scenes'
    types: {
      body: ExtractBody<InferInput<(typeof import('#validators/scene').createSceneValidator)>>
      paramsTuple: []
      params: {}
      query: ExtractQuery<InferInput<(typeof import('#validators/scene').createSceneValidator)>>
      response: ExtractResponse<Awaited<ReturnType<import('#controllers/scenes_controller').default['store']>>>
      errorResponse: ExtractErrorResponse<Awaited<ReturnType<import('#controllers/scenes_controller').default['store']>>> | { status: 422; response: { errors: SimpleError[] } }
      rawResponse: ExtractRawResponse<Awaited<ReturnType<import('#controllers/scenes_controller').default['store']>>> | { status: 422; response: { errors: SimpleError[] } }
    }
  }
  'scenes.patch': {
    methods: ["PATCH"]
    pattern: '/api/v1/scenes/:id'
    types: {
      body: ExtractBody<InferInput<(typeof import('#validators/scene').patchSceneValidator)>>
      paramsTuple: [ParamValue]
      params: { id: ParamValue }
      query: ExtractQuery<InferInput<(typeof import('#validators/scene').patchSceneValidator)>>
      response: ExtractResponse<Awaited<ReturnType<import('#controllers/scenes_controller').default['patch']>>>
      errorResponse: ExtractErrorResponse<Awaited<ReturnType<import('#controllers/scenes_controller').default['patch']>>> | { status: 422; response: { errors: SimpleError[] } }
      rawResponse: ExtractRawResponse<Awaited<ReturnType<import('#controllers/scenes_controller').default['patch']>>> | { status: 422; response: { errors: SimpleError[] } }
    }
  }
  'scenes.delete': {
    methods: ["DELETE"]
    pattern: '/api/v1/scenes/:id'
    types: {
      body: ExtractBody<InferInput<(typeof import('#validators/scene').deleteSceneValidator)>>
      paramsTuple: [ParamValue]
      params: { id: ParamValue }
      query: ExtractQuery<InferInput<(typeof import('#validators/scene').deleteSceneValidator)>>
      response: ExtractResponse<Awaited<ReturnType<import('#controllers/scenes_controller').default['delete']>>>
      errorResponse: ExtractErrorResponse<Awaited<ReturnType<import('#controllers/scenes_controller').default['delete']>>> | { status: 422; response: { errors: SimpleError[] } }
      rawResponse: ExtractRawResponse<Awaited<ReturnType<import('#controllers/scenes_controller').default['delete']>>> | { status: 422; response: { errors: SimpleError[] } }
    }
  }
  'device.bootstrap': {
    methods: ["GET","HEAD"]
    pattern: '/api/v1/device/bootstrap'
    types: {
      body: {}
      paramsTuple: []
      params: {}
      query: {}
      response: ExtractResponse<Awaited<ReturnType<import('#controllers/device_bootstrap_controller').default['show']>>>
      errorResponse: ExtractErrorResponse<Awaited<ReturnType<import('#controllers/device_bootstrap_controller').default['show']>>>
      rawResponse: ExtractRawResponse<Awaited<ReturnType<import('#controllers/device_bootstrap_controller').default['show']>>>
    }
  }
  'event_stream': {
    methods: ["GET","HEAD"]
    pattern: '/__transmit/events'
    types: {
      body: {}
      paramsTuple: []
      params: {}
      query: {}
      response: unknown
      errorResponse: unknown
      rawResponse: ExtractRawResponse<unknown>
    }
  }
  'subscribe': {
    methods: ["POST"]
    pattern: '/__transmit/subscribe'
    types: {
      body: {}
      paramsTuple: []
      params: {}
      query: {}
      response: unknown
      errorResponse: unknown
      rawResponse: ExtractRawResponse<unknown>
    }
  }
  'unsubscribe': {
    methods: ["POST"]
    pattern: '/__transmit/unsubscribe'
    types: {
      body: {}
      paramsTuple: []
      params: {}
      query: {}
      response: unknown
      errorResponse: unknown
      rawResponse: ExtractRawResponse<unknown>
    }
  }
}

export namespace Route {
  export type Request<Name extends keyof typeof routes> = RouteWithRegistry.Request<typeof routes, Name>
  export type Response<Name extends keyof typeof routes> = RouteWithRegistry.Response<typeof routes, Name>
  export type Params<Name extends keyof typeof routes> = RouteWithRegistry.Params<typeof routes, Name>
  export type Body<Name extends keyof typeof routes> = RouteWithRegistry.Body<typeof routes, Name>
  export type Query<Name extends keyof typeof routes> = RouteWithRegistry.Query<typeof routes, Name>
  export type Error<Name extends keyof typeof routes> = RouteWithRegistry.Error<typeof routes, Name>
}

export namespace Path {
  export type Request<M extends Method, P extends PatternsByMethod<typeof routes, M>> =
    PathWithRegistry.Request<typeof routes, M, P>
  export type Response<M extends Method, P extends PatternsByMethod<typeof routes, M>> =
    PathWithRegistry.Response<typeof routes, M, P>
  export type Params<M extends Method, P extends PatternsByMethod<typeof routes, M>> =
    PathWithRegistry.Params<typeof routes, M, P>
  export type Body<M extends Method, P extends PatternsByMethod<typeof routes, M>> =
    PathWithRegistry.Body<typeof routes, M, P>
  export type Query<M extends Method, P extends PatternsByMethod<typeof routes, M>> =
    PathWithRegistry.Query<typeof routes, M, P>
  export type Error<M extends Method, P extends PatternsByMethod<typeof routes, M>> =
    PathWithRegistry.Error<typeof routes, M, P>
}
