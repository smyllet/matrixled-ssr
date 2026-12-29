import type { TypedSchema } from 'vee-validate'
import type z from 'zod'

/**
 * vee-validate writes an array index as `items[0].name`, where Zod reports the
 * path `['items', 0, 'name']`.
 */
function toFieldPath(path: PropertyKey[]) {
  return path.reduce<string>((fieldPath, key) => {
    if (typeof key === 'number') {
      return `${fieldPath}[${key}]`
    }

    return fieldPath ? `${fieldPath}.${String(key)}` : String(key)
  }, '')
}

/**
 * Lets vee-validate validate a form against a Zod schema.
 *
 * Stands in for the function of the same name in `@vee-validate/zod`, whose
 * last stable release only accepts Zod 3. vee-validate 5 reads Zod schemas
 * natively: drop this file once it is stable and the project moves to it.
 */
export function toTypedSchema<TSchema extends z.ZodObject>(
  schema: TSchema
): TypedSchema<Partial<z.input<TSchema>>, z.output<TSchema>> {
  return {
    __type: 'VVTypedSchema',

    async parse(values) {
      const result = await schema.safeParseAsync(values)

      if (result.success) {
        return { value: result.data, errors: [] }
      }

      const messagesByPath = new Map<string, string[]>()

      for (const issue of result.error.issues) {
        const path = toFieldPath(issue.path)

        messagesByPath.set(path, [...(messagesByPath.get(path) ?? []), issue.message])
      }

      return {
        errors: [...messagesByPath].map(([path, errors]) => ({ path, errors })),
      }
    },

    /**
     * Applied to the initial values, which are allowed to be invalid: an empty
     * creation form is. They are then kept as they were given.
     */
    cast(values) {
      const result = schema.safeParse(values)

      return result.success ? (result.data as Partial<z.input<TSchema>>) : values
    },
  }
}
