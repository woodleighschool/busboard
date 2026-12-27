import { useEffect, useLayoutEffect, useRef, useState } from "react";

type Page = { top: number; height: number };

const signageQuery = "(min-width: 58rem) and (min-height: 32rem)";
const pageTime = 12_000;

export function useBoardPages(rowCount: number) {
  const slotRef = useRef<HTMLDivElement>(null);
  const frameRef = useRef<HTMLDivElement>(null);
  const tableRef = useRef<HTMLTableElement>(null);
  const [pages, setPages] = useState<Page[]>([]);
  const [pageIndex, setPageIndex] = useState(0);
  const index = pageIndex % Math.max(1, pages.length);
  const page = pages[index];

  useLayoutEffect(() => {
    const slot = slotRef.current;
    const table = tableRef.current;
    if (rowCount === 0 || !slot || !table) return;
    const media = window.matchMedia(signageQuery);
    const rows = Array.from(table.tBodies[0].rows);

    const measure = () => {
      const available = slot.getBoundingClientRect().height;
      const next =
        media.matches && table.getBoundingClientRect().height > available
          ? paginate(table, rows, available)
          : [];
      setPages((current) => (samePages(current, next) ? current : next));
    };

    const resize = new ResizeObserver(measure);
    resize.observe(slot);
    resize.observe(table);
    for (const row of rows) resize.observe(row);
    media.addEventListener("change", measure);
    measure();
    return () => {
      resize.disconnect();
      media.removeEventListener("change", measure);
    };
  }, [rowCount]);

  useLayoutEffect(() => {
    const frame = frameRef.current;
    if (frame) frame.scrollTop = page?.top ?? 0;
  }, [page]);

  useEffect(() => {
    if (pages.length <= 1) return;
    const timer = window.setInterval(
      () => setPageIndex((current) => (current + 1) % pages.length),
      pageTime,
    );
    return () => window.clearInterval(timer);
  }, [pages.length]);

  return { slotRef, frameRef, tableRef, page, index, total: pages.length };
}

function paginate(table: HTMLTableElement, rows: HTMLTableRowElement[], available: number) {
  if (rows.length === 0) return [];
  const firstTop = rows[0].getBoundingClientRect().top;
  const header = firstTop - table.getBoundingClientRect().top;
  const pages: Page[] = [];
  let top = 0;
  let height = header;
  for (const row of rows) {
    const bounds = row.getBoundingClientRect();
    if (height > header && height + bounds.height > available) {
      pages.push({ top, height });
      top = bounds.top - firstTop;
      height = header;
    }
    height += bounds.height;
  }
  pages.push({ top, height });
  return pages;
}

function samePages(current: Page[], next: Page[]) {
  return (
    current.length === next.length &&
    current.every((page, i) => page.top === next[i].top && page.height === next[i].height)
  );
}
