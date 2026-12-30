/*
|--------------------------------------------------------------------------
| Routes file
|--------------------------------------------------------------------------
|
| The routes file is used for defining the HTTP routes.
|
*/

import { middleware } from '#start/kernel'
import router from '@adonisjs/core/services/router'
import { controllers } from '#generated/controllers'

/**
 * Tells Docker that the server answers. It deliberately leaves the database
 * out: restarting the webapp would not bring PostgreSQL back.
 *
 * `/` has no route: it belongs to the dashboard, see `config/static.ts`.
 */
router.get('/health/live', () => ({ status: 'ok' })).as('health.live')

router
  .group(() => {
    router
      .group(() => {
        router.get('signup', [controllers.NewAccount, 'show'])
        router.post('signup', [controllers.NewAccount, 'store'])
        router.post('login', [controllers.Session, 'store'])
      })
      .prefix('auth')
      .as('auth')

    router
      .group(() => {
        router.get('profile', [controllers.Profile, 'show'])
        router.post('logout', [controllers.Session, 'destroy'])
      })
      .prefix('account')
      .as('profile')
      .use(middleware.auth())

    router
      .group(() => {
        router.get('/', [controllers.Devices, 'index']).as('index')
        router.get('/:id', [controllers.Devices, 'show']).as('show')
        router.post('/', [controllers.Devices, 'store']).as('store')
        router.patch('/:id', [controllers.Devices, 'patch']).as('patch')
        router.delete('/:id', [controllers.Devices, 'delete']).as('delete')
        router.post('/:id/credential', [controllers.Devices, 'rotateCredential']).as('credential')
      })
      .prefix('devices')
      .as('devices')
      .use(middleware.auth())

    router
      .group(() => {
        router.get('/', [controllers.Renderers, 'index']).as('index')
        router.get('/:id', [controllers.Renderers, 'show']).as('show')
        router.post('/', [controllers.Renderers, 'store']).as('store')
        router.patch('/:id', [controllers.Renderers, 'patch']).as('patch')
        router.delete('/:id', [controllers.Renderers, 'delete']).as('delete')
        router.post('/:id/token', [controllers.Renderers, 'rotateToken']).as('token')
      })
      .prefix('renderers')
      .as('renderers')
      .use(middleware.auth())

    router
      .group(() => {
        router.get('/', [controllers.Scenes, 'index']).as('index')
        router.get('/:id', [controllers.Scenes, 'show']).as('show')
        router.post('/', [controllers.Scenes, 'store']).as('store')
        router.patch('/:id', [controllers.Scenes, 'patch']).as('patch')
        router.delete('/:id', [controllers.Scenes, 'delete']).as('delete')
      })
      .prefix('scenes')
      .as('scenes')
      .use(middleware.auth())

    /**
     * Called by a device rather than a browser, with its bearer token.
     */
    router
      .group(() => {
        router.get('bootstrap', [controllers.DeviceBootstrap, 'show']).as('bootstrap')
      })
      .prefix('device')
      .as('device')
      .use(middleware.auth({ guards: ['device'] }))
  })
  .prefix('/api/v1')
