import { useCallback, useEffect, useState } from 'react'

export function useAsyncData<T>(load: () => Promise<T>) {
  const [data, setData] = useState<T>()
  const [error, setError] = useState<string>()
  const [loading, setLoading] = useState(true)

  const reload = useCallback(async () => {
    setLoading(true)
    try {
      setData(await load())
      setError(undefined)
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : 'Unable to load data')
    } finally {
      setLoading(false)
    }
  }, [load])

  useEffect(() => { void reload() }, [reload])
  return { data, error, loading, reload }
}
