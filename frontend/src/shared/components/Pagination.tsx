interface PaginationProps {
  page:         number;
  pageSize:     number;
  hasNextPage:  boolean;
  onPageChange: (page: number) => void;
}

export function Pagination({ page, pageSize, hasNextPage, onPageChange }: PaginationProps) {
  const prevDisabled = page === 0;
  const nextDisabled = !hasNextPage;
  return (
    <nav className="flex items-center justify-between text-sm text-ink/70">
      <button
        type="button"
        disabled={prevDisabled}
        onClick={() => onPageChange(page - 1)}
        className="rounded px-3 py-1 hover:bg-ink/5 disabled:opacity-40 disabled:hover:bg-transparent"
      >
        ← Prev
      </button>
      <span>
        Page {page + 1} · {pageSize} per page
      </span>
      <button
        type="button"
        disabled={nextDisabled}
        onClick={() => onPageChange(page + 1)}
        className="rounded px-3 py-1 hover:bg-ink/5 disabled:opacity-40 disabled:hover:bg-transparent"
      >
        Next →
      </button>
    </nav>
  );
}
