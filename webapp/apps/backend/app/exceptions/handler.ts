import {
  DASHBOARD_PAGE_CACHE,
  DASHBOARD_SECURITY_HEADERS,
  NON_DASHBOARD_PATHS,
} from '#constants/dashboard'
import app from '@adonisjs/core/services/app'
import { type HttpContext, ExceptionHandler, errors } from '@adonisjs/core/http'
import { existsSync } from 'node:fs'

export default class HttpExceptionHandler extends ExceptionHandler {
  /**
   * In debug mode, the exception handler will display verbose errors
   * with pretty printed stack traces.
   */
  protected override debug = !app.inProduction

  /**
   * The method is used for handling errors and returning
   * response to the client
   */
  override async handle(error: unknown, ctx: HttpContext) {
    if (error instanceof errors.E_ROUTE_NOT_FOUND && this.#isDashboardPage(ctx)) {
      for (const [name, value] of Object.entries(DASHBOARD_SECURITY_HEADERS)) {
        ctx.response.header(name, value)
      }
      ctx.response.header('Cache-Control', DASHBOARD_PAGE_CACHE)

      return ctx.response.download(app.publicPath('index.html'))
    }

    return super.handle(error, ctx)
  }

  /**
   * The pages of the dashboard exist in the browser only: reloading one asks
   * the server for a path it does not know. Handled here and not by a wildcard
   * route, which would enter the Tuyau registry and answer in development,
   * where no dashboard is built.
   */
  #isDashboardPage({ request }: HttpContext) {
    const path = request.url()

    return (
      ['GET', 'HEAD'].includes(request.method()) &&
      !NON_DASHBOARD_PATHS.some((prefix) => path === prefix || path.startsWith(`${prefix}/`)) &&
      // A missing file, not a page.
      !/\.[^/]*$/.test(path) &&
      existsSync(app.publicPath('index.html'))
    )
  }

  /**
   * The method is used to report error to the logging service or
   * the a third party error monitoring service.
   *
   * @note You should not attempt to send a response from this method.
   */
  override async report(error: unknown, ctx: HttpContext) {
    return super.report(error, ctx)
  }
}
