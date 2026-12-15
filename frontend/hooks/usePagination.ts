import { useEffect, useState } from 'react'

export const PAGE_SIZES = [5, 10, 15, 20]

// The page size this browser last chose for a table (storage can be blocked,
// e.g. in a private window, so the smallest size stands then)
function savedPageSize(storageKey: string): number {
  try {
    const n = Number(localStorage.getItem(storageKey))
    return PAGE_SIZES.includes(n) ? n : PAGE_SIZES[0]
  } catch {
    return PAGE_SIZES[0]
  }
}

// One page of a table's rows at a time, with the page size remembered per
// table (storageKey). The page stays in range when rows go away (a refresh,
// another week).
export default function usePagination<T>(rows: T[], storageKey: string) {
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(PAGE_SIZES[0])
  // Read after the first render, so the server's page and the browser's match
  useEffect(() => setPageSize(savedPageSize(storageKey)), [storageKey])

  const changePageSize = (value: string) => {
    const n = Number(value)
    if (!PAGE_SIZES.includes(n)) return
    setPageSize(n)
    setPage(1)
    try {
      localStorage.setItem(storageKey, String(n))
    } catch {
      // Still used for this visit, just not remembered
    }
  }

  const pageCount = Math.max(1, Math.ceil(rows.length / pageSize))
  const current = Math.min(page, pageCount)
  const first = (current - 1) * pageSize
  return {
    pageRows: rows.slice(first, first + pageSize),
    page: current,
    pageCount,
    pageSize,
    first,
    total: rows.length,
    setPage,
    changePageSize,
  }
}
