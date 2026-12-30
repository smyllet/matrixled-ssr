import { type SchemaRules } from '@adonisjs/lucid/types/schema_generator'

export default {
  tables: {
    devices: {
      columns: {
        /**
         * Same treatment as `renderers.token_hash` and `users.password`: a
         * fingerprint must not be able to leak through a stray serialization,
         * whatever the transformers expose.
         */
        token_hash: {
          tsType: 'string',
          decorators: [{ name: '@column', args: { serializeAs: null } }],
        },
        /**
         * The generator maps every enum to `string`; narrowing them here keeps
         * the unions the migration declares.
         */
        status: {
          tsType: "'online' | 'offline' | 'error'",
          decorators: [{ name: '@column' }],
        },
        panel_type: {
          tsType: "'hub75'",
          decorators: [{ name: '@column' }],
        },
        kind: {
          tsType: "'hardware' | 'simulator'",
          decorators: [{ name: '@column' }],
        },
      },
    },
    renderers: {
      columns: {
        /**
         * The transformers decide what an endpoint exposes, but a token
         * fingerprint must not be able to leak through a stray serialization
         * either. Same treatment as `users.password`.
         */
        token_hash: {
          tsType: 'string',
          decorators: [{ name: '@column', args: { serializeAs: null } }],
        },
        /**
         * The generator maps every enum to `string`; narrowing it here keeps
         * the union the migration declares.
         */
        status: {
          tsType: "'online' | 'offline'",
          decorators: [{ name: '@column' }],
        },
        /**
         * What the validator accepts in `renderer.hello`, rather than `any`.
         */
        capabilities: {
          tsType: 'RendererCapabilities',
          decorators: [{ name: '@column' }],
          imports: [{ source: '#validators/renderer', typeImports: ['RendererCapabilities'] }],
        },
        /**
         * A jsonb column the generator would otherwise type `any`; this ties
         * it to the bounded list the validator accepts.
         *
         * `prepare` because the value is an array: the pg driver sends a JS
         * array as a Postgres array literal, which jsonb refuses. An object —
         * `scenes.config` — is already sent as JSON and needs nothing. The
         * generator copies the function's source into database/schema.ts.
         */
        endpoints: {
          tsType: 'RendererEndpoints',
          decorators: [
            {
              name: '@column',
              args: {
                prepare: (value: unknown) => (value === null ? null : JSON.stringify(value)),
              },
            },
          ],
          imports: [{ source: '#validators/renderer', typeImports: ['RendererEndpoints'] }],
        },
      },
    },
    scenes: {
      columns: {
        /**
         * The generator can't infer the versioned envelope from a jsonb
         * column; this keeps `Scene.config` typed instead of `any`.
         */
        config: {
          tsType: 'SceneConfig',
          decorators: [{ name: '@column' }],
          imports: [{ source: '#validators/scene', typeImports: ['SceneConfig'] }],
        },
      },
    },
  },
} satisfies SchemaRules
