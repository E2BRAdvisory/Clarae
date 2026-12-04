// CSV text (SheetAPI.ExportCSV: RFC 4180, the cells as displayed) to a table for the print layer.

/** Parses CSV with quoted fields (doubled quotes, embedded delimiters and line breaks). */
export function parseCsv(text: string, delimiter = ','): string[][] {
  const rows: string[][] = [];
  let row: string[] = [];
  let field = '';
  let quoted = false;
  let any = false; // something was read on the current row
  for (let i = 0; i < text.length; i++) {
    const ch = text[i]!;
    if (quoted) {
      if (ch === '"') {
        if (text[i + 1] === '"') {
          field += '"';
          i++;
        } else quoted = false;
      } else field += ch;
      continue;
    }
    if (ch === '"') {
      quoted = true;
      any = true;
    } else if (ch === delimiter) {
      row.push(field);
      field = '';
      any = true;
    } else if (ch === '\n' || ch === '\r') {
      if (ch === '\r' && text[i + 1] === '\n') i++;
      if (any || field !== '') {
        row.push(field);
        rows.push(row);
      }
      row = [];
      field = '';
      any = false;
    } else {
      field += ch;
      any = true;
    }
  }
  if (any || field !== '') {
    row.push(field);
    rows.push(row);
  }
  return rows;
}

/**
 * The table of the sheet for printing: built with DOM calls, so cell text is never parsed as markup.
 * The first row is the header (it repeats on every printed page).
 */
export function csvToTable(text: string, doc: Document = document): HTMLTableElement {
  const rows = parseCsv(text);
  const width = rows.reduce((n, r) => Math.max(n, r.length), 0);
  const table = doc.createElement('table');
  table.className = 'sheet-print';
  rows.forEach((r, i) => {
    const tr = doc.createElement('tr');
    for (let c = 0; c < width; c++) {
      const cell = doc.createElement(i === 0 ? 'th' : 'td');
      cell.textContent = r[c] ?? '';
      tr.append(cell);
    }
    if (i === 0) {
      const head = doc.createElement('thead');
      head.append(tr);
      table.append(head);
    } else {
      let body = table.tBodies[0];
      if (!body) {
        body = doc.createElement('tbody');
        table.append(body);
      }
      body.append(tr);
    }
  });
  return table;
}
