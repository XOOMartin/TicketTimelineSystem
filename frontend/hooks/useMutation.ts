import { useCallback, useState } from 'react'

import { errorMessage } from 'lib/errors'

type MutateOptions = {
  // Resolve only once the page has reloaded: for a change whose next screen
  // shows the reloaded data (a new ticket's progress form, the next step)
  waitForReload?: boolean
}

// Changes saved to the server: each one says what it did (a notice, for a
// toast), then reloads so the page shows the result. It resolves once the
// change is saved, so the dialog it came from closes without waiting for the
// reload; the page keeps showing what it has until the reload arrives. A
// failed one sets the page's error and is re-thrown, so the dialog stays open
// with its input.
export default function useMutation(reload: () => Promise<void>, setError: (error: string | null) => void) {
  const [notice, setNotice] = useState<string | null>(null)
  // Stable, as the toast showing the notice needs
  const clearNotice = useCallback(() => setNotice(null), [])

  const mutate = async (action: () => Promise<unknown>, success: string, options: MutateOptions = {}) => {
    try {
      await action()
      setError(null)
    } catch (e) {
      setError(errorMessage(e))
      throw e
    }
    setNotice(success)
    // reload() never rejects: a failed reload shows as the page's error
    const reloading = reload()
    if (options.waitForReload) await reloading
  }

  return { mutate, notice, clearNotice }
}
