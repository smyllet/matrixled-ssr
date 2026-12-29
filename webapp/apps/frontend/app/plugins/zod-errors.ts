import z from 'zod'

export default defineNuxtPlugin(() => {
  const { $i18n } = useNuxtApp()

  z.config({
    /**
     * Only consulted for an issue whose schema carries no message of its own;
     * returning nothing falls back on Zod's default message.
     */
    customError: (issue) => {
      if (issue.code === 'invalid_type' || issue.code === 'invalid_value') {
        if (issue.input === undefined) {
          return $i18n.t('validation.required')
        }
      }

      if (issue.code === 'invalid_type') {
        /**
         * What a field that holds no number produces: `z.coerce.number()` turns
         * it into `NaN`, which never reports as missing, and an oversized one into
         * `Infinity`.
         */
        if (typeof issue.input === 'number' && !Number.isFinite(issue.input)) {
          return $i18n.t('validation.number')
        }

        if (issue.expected === 'int') {
          return $i18n.t('validation.integer')
        }
      }

      /**
       * The bounds read differently on a length and on a value: "at least 1
       * characters" under a width field is simply wrong.
       */
      if (issue.code === 'too_small') {
        const key = issue.origin === 'string' ? 'validation.min' : 'validation.minNumber'

        return $i18n.t(key, { min: String(issue.minimum) })
      }

      if (issue.code === 'too_big') {
        const key = issue.origin === 'string' ? 'validation.max' : 'validation.maxNumber'

        return $i18n.t(key, { max: String(issue.maximum) })
      }

      if (issue.code === 'invalid_format' && issue.format === 'email') {
        return $i18n.t('validation.email')
      }
    },
  })
})
