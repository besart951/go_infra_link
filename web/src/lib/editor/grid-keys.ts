/**
 * Spreadsheet keys for the editor tables. Every cell is a real input or select,
 * so editing is direct; these keys only move focus between cells:
 * arrows (left/right at the text edge), Enter / Shift+Enter, Page Up/Down,
 * Ctrl+Home / Ctrl+End. Alt keeps the native behaviour of selects.
 */
const cellSelector = "[data-editor-field]:not(:disabled)";

function rowsOf(table: HTMLTableElement) {
  return Array.from(table.tBodies[0]?.rows ?? []).filter((row) => row.dataset.rowId);
}
function cellsOf(row: HTMLTableRowElement) {
  return Array.from(row.querySelectorAll<HTMLElement>(cellSelector)).filter(
    (cell) => cell.closest("tr") === row && cell.getClientRects().length,
  );
}
function focusCell(cell: HTMLElement | undefined) {
  if (!cell) return false;
  cell.focus();
  cell.scrollIntoView({ block: "nearest", inline: "nearest" });
  // Like a spreadsheet, typing replaces the value of a cell reached by keyboard.
  if (cell instanceof HTMLInputElement && !cell.readOnly) cell.select();
  return true;
}
function sameField(row: HTMLTableRowElement | undefined, field: string, index: number) {
  if (!row) return undefined;
  const cells = cellsOf(row);
  return (
    cells.find((cell) => cell.dataset.editorField === field) ??
    cells[Math.min(index, cells.length - 1)]
  );
}

/** Moves focus for a navigation key; returns true when the key was used. */
export function gridKey(event: KeyboardEvent): boolean {
  const target = event.target;
  if (!(target instanceof HTMLElement) || event.isComposing || target.closest("dialog"))
    return false;
  const table = target.closest("table");
  const row = target.closest("tr");
  if (!table || !row || !row.dataset.rowId) return false;
  const rows = rowsOf(table);
  const cells = cellsOf(row);
  const rowIndex = rows.indexOf(row);
  const cellIndex = cells.indexOf(target);
  const field = target.dataset.editorField ?? "";
  const isSelect = target instanceof HTMLSelectElement;
  const atStart =
    !(target instanceof HTMLInputElement) ||
    (target.selectionStart === 0 && target.selectionEnd === 0);
  const atEnd =
    !(target instanceof HTMLInputElement) ||
    (target.selectionStart === target.value.length && target.selectionEnd === target.value.length);
  const vertical = (step: number) =>
    focusCell(
      sameField(rows[Math.max(0, Math.min(rows.length - 1, rowIndex + step))], field, cellIndex),
    );

  if ((event.ctrlKey || event.metaKey) && event.key === "Home")
    return focusCell(cellsOf(rows[0])[0]);
  if ((event.ctrlKey || event.metaKey) && event.key === "End") {
    const last = cellsOf(rows[rows.length - 1]);
    return focusCell(last[last.length - 1]);
  }
  if (event.altKey || event.ctrlKey || event.metaKey) return false;
  switch (event.key) {
    case "ArrowDown":
      return rowIndex < rows.length - 1 && vertical(1);
    case "ArrowUp":
      return rowIndex > 0 && vertical(-1);
    case "PageDown":
      return vertical(10);
    case "PageUp":
      return vertical(-10);
    case "Enter":
      if (isSelect) return false;
      return vertical(event.shiftKey ? -1 : 1);
    case "ArrowLeft":
      return atStart && cellIndex > 0 && focusCell(cells[cellIndex - 1]);
    case "ArrowRight":
      return atEnd && cellIndex < cells.length - 1 && focusCell(cells[cellIndex + 1]);
  }
  return false;
}
