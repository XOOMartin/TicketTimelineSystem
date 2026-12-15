import Button from 'components/atoms/Button'
import Icon from 'components/atoms/Icon'
import Select from 'components/atoms/Select'
import { PAGE_SIZES } from 'hooks/usePagination'
import { plural } from 'lib/text'

import styles from 'styles/Pagination.module.css'

// The pages to offer: all of them when few, else the first, the last and
// those around the current one, with null for a gap ("…")
const pageList = (current: number, count: number): (number | null)[] => {
  if (count <= 7) return Array.from({ length: count }, (_, i) => i + 1)
  const near = [1, current - 1, current, current + 1, count].filter((p) => p >= 1 && p <= count)
  const pages = [...new Set(near)].sort((a, b) => a - b)
  return pages.flatMap((p, i) => (i > 0 && p - pages[i - 1] > 1 ? [null, p] : [p]))
}

type Props = {
  label: string // what the pages are of, for screen readers
  noun: string // what a row is, e.g. "member" (pluralised as needed)
  page: number
  pageCount: number
  pageSize: number
  first: number // the index of the page's first row
  shownCount: number // rows on this page
  total: number
  onPage: (page: number) => void
  onPageSize: (value: string) => void
}

// Under a table: "1–5 of 9 members", the pages, and how many rows to a page.
export default function Pagination(props: Props) {
  const { label, noun, page, pageCount, pageSize, first, shownCount, total, onPage, onPageSize } = props
  if (total === 0) return null

  return (
    <nav className={styles.pager} aria-label={label}>
      <span className={styles.pageInfo}>
        {shownCount > 1 ? `${first + 1}–${first + shownCount}` : first + 1} of {plural(total, noun)}
      </span>
      {pageCount > 1 && (
        <div className={styles.pages}>
          <Button
            variant="ghost"
            size="icon"
            onClick={() => onPage(page - 1)}
            disabled={page === 1}
            aria-label="Previous page"
          >
            <Icon name="chevronLeft" size={16} />
          </Button>
          {pageList(page, pageCount).map((p, i) =>
            p === null ? (
              <span key={`gap-${i}`} className={styles.gap}>
                …
              </span>
            ) : (
              <button
                key={p}
                type="button"
                className={p === page ? `${styles.pageButton} ${styles.currentPage}` : styles.pageButton}
                onClick={() => onPage(p)}
                aria-current={p === page ? 'page' : undefined}
                aria-label={`Page ${p}`}
              >
                {p}
              </button>
            ),
          )}
          <Button
            variant="ghost"
            size="icon"
            onClick={() => onPage(page + 1)}
            disabled={page === pageCount}
            aria-label="Next page"
          >
            <Icon name="chevronRight" size={16} />
          </Button>
        </div>
      )}
      <label className={styles.pageSize}>
        Rows per page
        <Select
          className={styles.pageSizeSelect}
          value={String(pageSize)}
          onChange={(e) => onPageSize(e.target.value)}
          options={PAGE_SIZES.map((n) => ({ value: String(n), label: String(n) }))}
        />
      </label>
    </nav>
  )
}
