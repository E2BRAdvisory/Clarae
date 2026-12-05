import { crc32 } from 'node:zlib';
import type { Locator, Page } from '@playwright/test';
import { appOrigin, expect, openVault, readVaultFile, test, vaultBinaries } from './support';

// The four editors of the document suite (M36, ADR-0074): a spreadsheet (.xlsx, ADR-0075), a document (.docx,
// ADR-0076), a slide deck (.pptx, ADR-0077) and a technical drawing (.dxf, ADR-0078). For each kind a spec
// creates the file with its command, checks that the editor (not the placeholder) is mounted, makes a minimal
// edit, waits for the autosave, closes the tab, opens the file again and finds the edit; and the whole flow makes
// no request outside the app. The engines run for real on both targets: in clarae-office.wasm, in the worker of the
// web workbench, and, on the desktop target, in the same worker behind the Wails mock (the e2e build of the
// desktop frontend puts both next to the page, see packages/workbench/src/test/wails-mock/officeEngine.ts).
// The flags of the profile (sheets, documents, decks, cad) are on by default (M36-S12): the specs run with the
// default profile, and one of them turns the flags off through the profile of the vault (`features` of openVault,
// `-name` for off).

/** A LINE entity of the DXF text (the type on a line of its own; MLINESTYLE is not one). */
const LINE = /^LINE\r?$/m;

const SLIDE_TEXT = 'Quarterly review';

const FLAGS_OFF = ['-sheets', '-documents', '-decks', '-cad'];

/** Fails the test when the page asks for anything outside the app itself (offline gate, as the drawing's). */
function watchNetwork(page: Page): string[] {
  const external: string[] = [];
  const origin = appOrigin();
  page.on('request', (req) => {
    const url = new URL(req.url());
    if (url.protocol === 'data:' || url.protocol === 'blob:') return;
    if (url.origin !== origin) external.push(req.url());
  });
  return external;
}

async function palette(page: Page, command: string): Promise<void> {
  await page.keyboard.press('ControlOrMeta+p');
  await page.getByPlaceholder('Type a command…').fill(command);
  await page.keyboard.press('Enter');
}

/** Closes the active tab, then opens the file again from the explorer. */
async function reopen(page: Page, name: string): Promise<void> {
  await palette(page, 'Close tab');
  await expect(page.getByRole('tab', { name })).toHaveCount(0);
  await page.locator('.tree .node', { hasText: name }).click();
  await expect(page.getByRole('tab', { name })).toBeVisible();
}

/** The bytes of the file the app wrote, once they differ from `before` (the autosave ran). */
async function savedBytes(page: Page, path: string, before: string): Promise<string> {
  await expect
    .poll(async () => (await vaultBinaries(page))[path] ?? '', { timeout: 20_000 })
    .not.toBe(before);
  return (await vaultBinaries(page))[path] ?? '';
}

test('the editors are off when the profile turns them off', async ({ page }) => {
  await openVault(page, { 'Readme.md': '# Readme\n' }, {}, { features: FLAGS_OFF });
  await page.keyboard.press('ControlOrMeta+p');
  await page.getByPlaceholder('Type a command…').fill('New spreadsheet');
  await expect(page.getByText('No matching command')).toBeVisible();
});

test('a spreadsheet is created, edited with a formula, saved and found again', async ({ page }) => {
  const external = watchNetwork(page);
  await openVault(page, { 'Readme.md': '# Readme\n' });
  await palette(page, 'New spreadsheet');
  const view = page.getByTestId('sheet-view');
  await expect(view).toBeVisible({ timeout: 60_000 });
  await expect(page.getByRole('tab', { name: 'Untitled spreadsheet' })).toBeVisible();
  const before = (await vaultBinaries(page))['Untitled spreadsheet.xlsx'] ?? '';
  expect(before).not.toBe('');

  const reference = view.getByLabel('Cell reference');
  const bar = view.getByLabel('Formula bar');
  await bar.click(); // the cell A1 is selected: focusing the bar starts its edit
  await expect(view.getByLabel('Edit cell A1')).toBeVisible();
  await bar.fill('=1+2');
  await bar.press('Enter');
  // The commit moves the selection down: only then go back to the cell.
  await expect(reference).toHaveValue('A2');
  await reference.fill('A1');
  await reference.press('Enter');
  await expect(view.getByRole('status').filter({ hasText: /^A1: 3$/ })).toHaveCount(1);

  // office:undo and office:redo (Ctrl+Z, Ctrl+Y) on the grid: the formula goes away and comes back
  await view.getByRole('application').focus();
  await page.keyboard.press('ControlOrMeta+z');
  await expect(view.getByRole('status').filter({ hasText: /^A1: 3$/ })).toHaveCount(0);
  await page.keyboard.press('ControlOrMeta+y');
  await expect(view.getByRole('status').filter({ hasText: /^A1: 3$/ })).toHaveCount(1);

  await expect(view.getByText('Saved', { exact: true })).toBeVisible({ timeout: 20_000 });
  await savedBytes(page, 'Untitled spreadsheet.xlsx', before);

  await reopen(page, 'Untitled spreadsheet');
  const again = page.getByTestId('sheet-view');
  await expect(again.getByRole('status').filter({ hasText: /^A1: 3$/ })).toHaveCount(1, {
    timeout: 30_000,
  });
  await expect(again.getByLabel('Formula bar')).toHaveValue('=1+2');
  expect(external).toEqual([]);
});

/** The position of a cell of the default grid (64 x 20 px cells, headers of 52 x 24 px), in the grid. */
const cellAt = (r: number, c: number) => ({ x: 52 + c * 64 + 8, y: 24 + r * 20 + 5 });

test('a spreadsheet is formatted, found, filtered, resized and reordered, saved and found again', async ({
  page,
}) => {
  const external = watchNetwork(page);
  await openVault(page, { 'Readme.md': '# Readme\n' });
  await palette(page, 'New spreadsheet');
  const view = page.getByTestId('sheet-view');
  await expect(view).toBeVisible({ timeout: 60_000 });
  const before = (await vaultBinaries(page))['Untitled spreadsheet.xlsx'] ?? '';
  const grid = view.getByRole('application');
  const reference = view.getByLabel('Cell reference');
  const bar = view.getByLabel('Formula bar');
  const put = async (ref: string, value: string): Promise<void> => {
    await reference.fill(ref);
    await reference.press('Enter');
    await bar.click();
    await expect(view.getByLabel(/^Edit cell /)).toBeVisible();
    await bar.fill(value);
    await bar.press('Enter');
    // the commit moves the selection down: only then is the cell written
    await expect(view.getByLabel(/^Edit cell /)).toHaveCount(0);
  };
  const go = async (ref: string): Promise<void> => {
    await reference.fill(ref);
    await reference.press('Enter');
  };
  const click = async (r: number, c: number, opts: { button?: 'right' } = {}): Promise<void> =>
    grid.click({ position: cellAt(r, c), ...opts });

  await put('A1', 'City');
  await put('A2', 'Rome');
  await put('A3', 'Milan');
  await put('A4', 'Rome');
  await put('B2', '0.25');
  await go('A2');
  await expect(bar).toHaveValue('Rome');
  await go('A4');
  await expect(bar).toHaveValue('Rome');

  // formatting: bold and a number format, kept in the file
  await go('A1');
  await view.getByRole('button', { name: 'Bold' }).click();
  await expect(view.getByRole('button', { name: 'Bold' })).toHaveAttribute('aria-pressed', 'true');
  await go('B2');
  await view.getByLabel('Number format').selectOption('percent');
  await expect(view.getByLabel('Number format')).toHaveValue('percent');
  await view.getByLabel('Fill color').fill('#ffff00');

  // find and replace: every "Rome" becomes "Roma", one step
  await grid.focus();
  await page.keyboard.press('ControlOrMeta+Alt+f');
  const find = view.getByRole('search');
  await find.getByLabel('Find', { exact: true }).fill('Rome');
  await expect(find.getByText('2 matches')).toBeVisible();
  await find.getByLabel('Replace with').fill('Roma');
  await find.getByRole('button', { name: 'Replace all' }).click();
  await page.getByRole('dialog').getByRole('button', { name: 'OK' }).click();
  await find.getByLabel('Close find').click();
  await go('A2');
  await expect(bar).toHaveValue('Roma');

  // remove duplicates: the second "Roma" row goes (the first row is the header)
  await go('A1');
  await grid.focus();
  for (let i = 0; i < 3; i++) await page.keyboard.press('Shift+ArrowDown');
  await palette(page, 'Remove duplicates…');
  const dups = page.getByTestId('sheet-duplicates-dialog');
  await dups.getByLabel('The first row is a header').check();
  await dups.getByRole('button', { name: 'OK' }).click();
  await page.getByRole('dialog').getByRole('button', { name: 'OK' }).click();
  await go('A4');
  await expect(bar).toHaveValue('');

  // sort on two keys, the first row a header: Milan comes before Roma, and takes its row along
  await go('A1');
  await grid.focus();
  for (let i = 0; i < 3; i++) await page.keyboard.press('Shift+ArrowDown');
  await page.keyboard.press('Shift+ArrowRight');
  await palette(page, 'Sort…');
  const sort = page.getByTestId('sheet-sort-dialog');
  await sort.getByLabel('The first row is a header').check();
  await sort.getByRole('button', { name: 'Add a key' }).click();
  await sort.getByRole('button', { name: 'OK' }).click();
  await expect(sort).toHaveCount(0);
  await go('A2');
  await expect(bar).toHaveValue('Milan');
  await go('A3');
  await expect(bar).toHaveValue('Roma');

  // the auto filter: the list of the column, one value unchecked
  await go('A1');
  await grid.focus();
  for (let i = 0; i < 3; i++) await page.keyboard.press('Shift+ArrowDown');
  await view.getByRole('button', { name: /^Filter/ }).click();
  await expect(view.getByRole('button', { name: /^Filter/ })).toHaveAttribute(
    'aria-pressed',
    'true',
  );
  await grid.click({ position: { x: 52 + 64 - 9, y: 24 + 20 - 9 } });
  const menu = page.getByTestId('sheet-filter-menu');
  await expect(menu).toBeVisible();
  await menu.getByRole('checkbox', { name: /Milan/ }).uncheck();
  await menu.getByRole('button', { name: 'OK' }).click();
  await expect(menu).toHaveCount(0);
  // the row of Milan (A2) is hidden: row 2 of the screen is now the third row of the sheet
  await click(1, 0);
  await expect(reference).toHaveValue('A3');

  // the width of a column: its edge dragged 40 px to the right, then a cell that was in B is in A
  await page.mouse.move(0, 0);
  const box = await grid.boundingBox();
  if (!box) throw new Error('the grid has no box');
  await page.mouse.move(box.x + 52 + 64, box.y + 10);
  await page.mouse.down();
  await page.mouse.move(box.x + 52 + 64 + 40, box.y + 10, { steps: 4 });
  await page.mouse.up();
  await grid.click({ position: { x: 52 + 64 + 20, y: 24 + 5 } });
  await expect(reference).toHaveValue('A1');

  // hide a column and show it again, from the menu of its header
  await grid.click({ position: { x: 52 + 64 + 40 + 64 * 3 + 8, y: 10 } });
  await grid.click({ position: { x: 52 + 64 + 40 + 64 * 3 + 8, y: 10 }, button: 'right' });
  await page.getByRole('menuitem', { name: 'Hide columns' }).click();
  await grid.click({ position: { x: 52 + 64 + 40 + 64 * 3 + 8, y: 10 }, button: 'right' });
  await expect(page.getByRole('menuitem', { name: 'Show hidden columns' })).toBeEnabled();
  await page.keyboard.press('Escape');

  // hide a row from the menu of its header: the fifth visible row (A6) goes, A7 takes its place
  const rowHeader = { x: 10, y: 24 + 4 * 20 + 5 };
  await grid.click({ position: rowHeader });
  await grid.click({ position: rowHeader, button: 'right' });
  await page.getByRole('menuitem', { name: 'Hide rows' }).click();
  await click(4, 0);
  await expect(reference).toHaveValue('A7');

  // Insert Function from its dialog, and the zoom
  await go('C1');
  await view.getByRole('button', { name: 'Insert function…' }).click();
  const dialog = page.getByTestId('sheet-function-dialog');
  await dialog.getByLabel('Search a function').fill('SUM');
  await expect(dialog.getByRole('option', { name: 'SUM', exact: true })).toBeVisible();
  await dialog.getByLabel('Search a function').press('Enter');
  await expect(view.getByLabel('Edit cell C1')).toHaveValue('=SUM(');
  await view.getByLabel('Edit cell C1').press('Escape');
  await view.getByRole('button', { name: 'Zoom out the spreadsheet' }).click();
  await expect(view.getByTitle('Reset the zoom of the spreadsheet to 100%')).toHaveText('90%');
  await view.getByTitle('Reset the zoom of the spreadsheet to 100%').click();

  // the sheets: a new tab, then the first dragged after it
  await view.getByRole('button', { name: 'Add sheet' }).click();
  await expect(view.getByRole('tab', { name: 'Sheet 2' })).toBeVisible();
  await view
    .getByRole('tab', { name: 'Sheet1' })
    .dragTo(view.getByRole('tab', { name: 'Sheet 2' }));
  await expect(view.getByRole('tab')).toHaveText(['Sheet 2', 'Sheet1']);

  await expect(view.getByText('Saved', { exact: true })).toBeVisible({ timeout: 20_000 });
  await savedBytes(page, 'Untitled spreadsheet.xlsx', before);

  // reopened: the format, the replaced and sorted text, the filter, the hidden row, the width and the order of the sheets are there
  await reopen(page, 'Untitled spreadsheet');
  const again = page.getByTestId('sheet-view');
  await expect(again.getByRole('tab')).toHaveText(['Sheet 2', 'Sheet1'], { timeout: 30_000 });
  await again.getByRole('tab', { name: 'Sheet1' }).click();
  const grid2 = again.getByRole('application');
  const ref2 = again.getByLabel('Cell reference');
  await expect(grid2).toBeVisible();
  await ref2.fill('A1');
  await ref2.press('Enter');
  await expect(again.getByRole('button', { name: 'Bold' })).toHaveAttribute('aria-pressed', 'true');
  // the sort took the formatted cell of Roma from B2 to B3
  await ref2.fill('B3');
  await ref2.press('Enter');
  await expect(again.getByLabel('Number format')).toHaveValue('percent');
  await ref2.fill('A3');
  await ref2.press('Enter');
  await expect(again.getByLabel('Formula bar')).toHaveValue('Roma');
  await ref2.fill('A2');
  await ref2.press('Enter');
  await expect(again.getByLabel('Formula bar')).toHaveValue('Milan');
  // Milan is filtered out and the row 6 is hidden
  await grid2.click({ position: cellAt(1, 0) });
  await expect(ref2).toHaveValue('A3');
  await grid2.click({ position: cellAt(4, 0) });
  await expect(ref2).toHaveValue('A7');
  await grid2.click({ position: { x: 52 + 64 + 20, y: 24 + 5 } });
  await expect(ref2).toHaveValue('A1');
  expect(external).toEqual([]);
});

test('a spreadsheet has a name used in a formula, a list validation, a conditional format and a note, saved and found again', async ({
  page,
}) => {
  const external = watchNetwork(page);
  await openVault(page, { 'Readme.md': '# Readme\n' });
  await palette(page, 'New spreadsheet');
  const view = page.getByTestId('sheet-view');
  await expect(view).toBeVisible({ timeout: 60_000 });
  const before = (await vaultBinaries(page))['Untitled spreadsheet.xlsx'] ?? '';
  const grid = view.getByRole('application');
  const reference = view.getByLabel('Cell reference');
  const bar = view.getByLabel('Formula bar');
  const go = async (ref: string): Promise<void> => {
    await reference.fill(ref);
    await reference.press('Enter');
  };
  const put = async (ref: string, value: string): Promise<void> => {
    await go(ref);
    await bar.click();
    await expect(view.getByLabel(/^Edit cell /)).toBeVisible();
    await bar.fill(value);
    await bar.press('Enter');
    await expect(view.getByLabel(/^Edit cell /)).toHaveCount(0);
  };
  /** The colour of a pixel of the grid's canvas (where a rule paints a cell), in CSS pixels of the grid. */
  const pixel = (x: number, y: number): Promise<number[]> =>
    grid.locator('canvas').evaluate(
      (c: HTMLCanvasElement, p) => {
        const dpr = window.devicePixelRatio || 1;
        const d = c
          .getContext('2d')
          ?.getImageData(Math.round(p.x * dpr), Math.round(p.y * dpr), 1, 1).data;
        return d ? [d[0] ?? 0, d[1] ?? 0, d[2] ?? 0] : [];
      },
      { x, y },
    );
  /** A cell of the rule's fill (#ffc7ce) at the left of the cell, where the right-aligned number is not. */
  const painted = async (r: number): Promise<boolean> => {
    const [red, green, blue] = await pixel(52 + 6, 24 + r * 20 + 14);
    return (
      Math.abs((red ?? 0) - 255) < 6 &&
      Math.abs((green ?? 0) - 199) < 6 &&
      Math.abs((blue ?? 0) - 206) < 6
    );
  };

  await put('A1', '5');
  await put('A2', '20');

  // a name from the selection, used in a formula; the box of the references shows it
  await go('A1');
  await palette(page, 'Define name from selection…');
  await page.getByRole('dialog').getByRole('textbox').fill('Five');
  await page.getByRole('dialog').getByRole('button', { name: 'OK' }).click();
  await expect(page.getByRole('dialog')).toHaveCount(0);
  await expect(reference).toHaveValue('Five');
  await put('C1', '=Five*2');
  await go('C1');
  await expect(view.getByRole('status').filter({ hasText: /^C1: 10$/ })).toHaveCount(1);
  // the name leads to its cell
  await go('Five');
  await expect(view.getByRole('status').filter({ hasText: /^A1: 5$/ })).toHaveCount(1);

  // a list validation: the arrow offers the items, and a value outside them is refused
  await go('D1');
  await palette(page, 'Data validation…');
  const rule = page.getByTestId('sheet-validation-dialog');
  await rule.getByLabel('Allow').selectOption('list');
  await rule.getByLabel('Source').fill('Yes, No');
  await rule.getByRole('button', { name: 'OK' }).click();
  await expect(rule).toHaveCount(0);
  await expect(view.getByTestId('sheet-cell-arrow')).toBeVisible();
  await view.getByTestId('sheet-cell-arrow').click();
  await view.getByRole('option', { name: 'No', exact: true }).click();
  await go('D1');
  await expect(bar).toHaveValue('No');
  await bar.click();
  await expect(view.getByLabel('Edit cell D1')).toBeVisible();
  await bar.fill('Maybe');
  await bar.press('Enter');
  const alert = page.getByRole('dialog');
  await expect(alert).toContainText('does not match the data validation rules');
  await alert.getByRole('button', { name: 'OK' }).click();
  await expect(view.getByLabel(/^Edit cell /)).toBeVisible();
  await page.keyboard.press('Escape');
  await go('D1');
  await expect(bar).toHaveValue('No');

  // a conditional format: the cells above 10 are filled, 20 and not 5
  await go('A1');
  await grid.focus();
  await page.keyboard.press('Shift+ArrowDown');
  await palette(page, 'Highlight cells greater than…');
  const quick = page.getByTestId('sheet-cf-quick-dialog');
  await quick.getByLabel('Value').fill('10');
  await quick.getByRole('button', { name: 'OK' }).click();
  await expect(quick).toHaveCount(0);
  await go('E8');
  await expect.poll(() => painted(1)).toBe(true);
  expect(await painted(0)).toBe(false);

  // a note: the tooltip shows it
  await go('B3');
  await grid.focus();
  await page.keyboard.press('Shift+F2');
  const note = page.getByTestId('sheet-note-dialog');
  await note.getByLabel('Note text').fill('Check this total');
  await note.getByRole('button', { name: 'OK' }).click();
  // nobody has signed in: the name that signs the note is asked once
  const who = page.getByRole('dialog', { name: 'Author name' });
  await who.getByRole('textbox').fill('Ann');
  await who.getByRole('button', { name: 'OK' }).click();
  await go('E8');
  await grid.hover({ position: cellAt(2, 1) });
  await expect(view.getByTestId('sheet-note-tooltip')).toContainText('Check this total');

  await expect(view.getByText('Saved', { exact: true })).toBeVisible({ timeout: 20_000 });
  await savedBytes(page, 'Untitled spreadsheet.xlsx', before);

  // reopened: the name, the formula, the rule of the list, the format and the note are in the file
  await reopen(page, 'Untitled spreadsheet');
  const again = page.getByTestId('sheet-view');
  const grid2 = again.getByRole('application');
  const ref2 = again.getByLabel('Cell reference');
  await expect(grid2).toBeVisible({ timeout: 30_000 });
  await ref2.fill('Five');
  await ref2.press('Enter');
  await expect(again.getByRole('status').filter({ hasText: /^A1: 5$/ })).toHaveCount(1, {
    timeout: 30_000,
  });
  await expect(ref2).toHaveValue('Five');
  await ref2.fill('C1');
  await ref2.press('Enter');
  await expect(again.getByLabel('Formula bar')).toHaveValue('=Five*2');
  await ref2.fill('D1');
  await ref2.press('Enter');
  await expect(again.getByTestId('sheet-cell-arrow')).toBeVisible();
  await ref2.fill('E8');
  await ref2.press('Enter');
  await expect
    .poll(async () =>
      grid2.locator('canvas').evaluate((c: HTMLCanvasElement) => {
        const dpr = window.devicePixelRatio || 1;
        const d = c
          .getContext('2d')
          ?.getImageData(Math.round(58 * dpr), Math.round(58 * dpr), 1, 1).data;
        return d ? [d[0], d[1], d[2]].join(',') : '';
      }),
    )
    .toBe('255,199,206');
  await grid2.hover({ position: cellAt(2, 1) });
  await expect(again.getByTestId('sheet-note-tooltip')).toContainText('Check this total');
  await expect(again.getByTestId('sheet-note-tooltip')).toContainText('Ann');
  // the rule is listed by the manager
  await palette(page, 'Manage conditional formatting rules…');
  const rules = page.getByTestId('sheet-cf-rules-dialog');
  await expect(rules.getByRole('option').filter({ hasText: 'Cell value > 10' })).toBeVisible();
  await rules.getByRole('button', { name: 'Close' }).click();
  expect(external).toEqual([]);
});

test('a spreadsheet gets a chart from its cells, moved and changed to another type, saved and found again (ADR-0081)', async ({
  page,
}) => {
  const external = watchNetwork(page);
  await openVault(page, { 'Readme.md': '# Readme\n' });
  await palette(page, 'New spreadsheet');
  const view = page.getByTestId('sheet-view');
  await expect(view).toBeVisible({ timeout: 60_000 });
  const before = (await vaultBinaries(page))['Untitled spreadsheet.xlsx'] ?? '';
  const reference = view.getByLabel('Cell reference');
  const bar = view.getByLabel('Formula bar');
  const go = async (ref: string): Promise<void> => {
    await reference.fill(ref);
    await reference.press('Enter');
  };
  const put = async (ref: string, value: string): Promise<void> => {
    await go(ref);
    await bar.click();
    await expect(view.getByLabel(/^Edit cell /)).toBeVisible();
    await bar.fill(value);
    await bar.press('Enter');
    await expect(view.getByLabel(/^Edit cell /)).toHaveCount(0);
  };
  await put('B1', 'Q1');
  await put('A2', 'North');
  await put('B2', '10');
  await put('A3', 'South');
  await put('B3', '20');

  // the gallery draws each type with the numbers of the selection; a bar chart is made with a title
  await go('A1:B3');
  await view.getByTestId('sheet-chart-insert').click();
  const dlg = page.getByTestId('sheet-chart-dialog');
  await expect(dlg.getByTestId('sheet-chart-preview').locator('svg')).toBeVisible();
  await dlg.getByTestId('sheet-chart-type-columnStacked').check();
  await dlg.getByTestId('sheet-chart-new-title').fill('Sales');
  await dlg.getByRole('button', { name: 'Insert' }).click();
  const chart = view.getByTestId('sheet-chart');
  await expect(chart).toHaveCount(1, { timeout: 20_000 });
  await expect(chart).toHaveAttribute('aria-label', /^Sales \(Stacked column\)/);
  // two bars (the swatch of the legend has no title)
  await expect(chart.locator('svg rect[fill="#4472c4"]:has(title)')).toHaveCount(2);
  const pane = view.getByTestId('sheet-chart-pane');
  await expect(pane).toBeVisible();

  // it moves with the mouse (a new anchor in the file), and the type changes from the pane
  const at = (await chart.boundingBox())!;
  await page.mouse.move(at.x + at.width / 2, at.y + at.height / 2);
  await page.mouse.down();
  await page.mouse.move(at.x + at.width / 2 + 64, at.y + at.height / 2 + 40, { steps: 4 });
  await page.mouse.up();
  await expect
    .poll(async () => Math.round(((await chart.boundingBox())?.x ?? 0) - at.x), { timeout: 20_000 })
    .toBeGreaterThanOrEqual(60);
  const moved = (await chart.boundingBox())!;
  await pane.getByTestId('sheet-chart-type').selectOption('line');
  await expect(chart).toHaveAttribute('aria-label', /^Sales \(Line\)/, { timeout: 20_000 });
  await expect(chart.locator('svg path[stroke="#4472c4"]')).toHaveCount(1);
  await expect(view.getByText('Saved', { exact: true })).toBeVisible({ timeout: 20_000 });
  const saved = await savedBytes(page, 'Untitled spreadsheet.xlsx', before);
  // the chart is a part of the package
  expect(Buffer.from(saved, 'base64').toString('latin1')).toContain('xl/charts/chart1.xml');

  await reopen(page, 'Untitled spreadsheet');
  const again = page.getByTestId('sheet-view').getByTestId('sheet-chart');
  await expect(again).toHaveCount(1, { timeout: 30_000 });
  await expect(again).toHaveAttribute('aria-label', /^Sales \(Line\)/);
  await expect
    .poll(async () => Math.round(((await again.boundingBox())?.x ?? 0) - moved.x), {
      timeout: 10_000,
    })
    .toBeLessThanOrEqual(2);
  expect(external).toEqual([]);
});

test('a spreadsheet gets a pivot table from its cells, changed, refreshed after its source changed, saved and found again (ADR-0082)', async ({
  page,
}) => {
  const external = watchNetwork(page);
  await openVault(page, { 'Readme.md': '# Readme\n' });
  await palette(page, 'New spreadsheet');
  const view = page.getByTestId('sheet-view');
  await expect(view).toBeVisible({ timeout: 60_000 });
  const before = (await vaultBinaries(page))['Untitled spreadsheet.xlsx'] ?? '';
  const reference = view.getByLabel('Cell reference');
  const bar = view.getByLabel('Formula bar');
  const go = async (ref: string): Promise<void> => {
    await reference.fill(ref);
    await reference.press('Enter');
  };
  const put = async (ref: string, value: string): Promise<void> => {
    await go(ref);
    await bar.click();
    await expect(view.getByLabel(/^Edit cell /)).toBeVisible();
    await bar.fill(value);
    await bar.press('Enter');
    await expect(view.getByLabel(/^Edit cell /)).toHaveCount(0);
  };
  // a sheet restores its own selection when it opens: go to the cell again until the cell is the one in front
  const is = async (ref: string, text: string): Promise<void> => {
    await expect(async () => {
      await go(ref);
      await expect(
        view.getByRole('status').filter({ hasText: new RegExp('^' + ref + ': ' + text + '$') }),
      ).toHaveCount(1, { timeout: 2_000 });
    }).toPass({ timeout: 20_000 });
  };
  await put('A1', 'Region');
  await put('B1', 'Amount');
  await put('A2', 'North');
  await put('B2', '10');
  await put('A3', 'South');
  await put('B3', '5');
  await put('A4', 'North');
  await put('B4', '7');

  // a pivot table into a new sheet: the regions in the rows, the amounts summed
  await go('A1:B4');
  await view.getByTestId('sheet-pivot-insert').click();
  const dlg = page.getByTestId('sheet-pivot-dialog');
  await expect(dlg.getByTestId('sheet-pivot-source')).toHaveValue('Sheet1!A1:B4');
  await expect(dlg.getByTestId('sheet-pivot-value')).toHaveValue('1');
  await dlg.getByRole('button', { name: 'Insert' }).click();
  await expect(view.getByRole('tab', { name: 'Pivot 1', selected: true })).toBeVisible({
    timeout: 20_000,
  });
  const pane = view.getByTestId('sheet-pivot-pane');
  await expect(pane).toBeVisible();
  await expect(pane.getByTestId('sheet-pivot-zone-rows').getByText('Region')).toBeVisible();
  await is('B2', '17');
  await is('B3', '5');

  // the cells of the table are its result: they are not typed into
  await go('B2');
  await view.getByRole('application').focus();
  await page.keyboard.press('x');
  await expect(view.getByText(/These cells belong to the pivot table/)).toBeVisible();
  await view.getByRole('alert').getByRole('button', { name: 'Close' }).click();

  // the function of the values changes from the pane, and the table follows
  await pane.getByTestId('sheet-pivot-fn').selectOption('count');
  await is('B2', '2');
  await pane.getByTestId('sheet-pivot-fn').selectOption('sum');
  await is('B2', '17');

  // the source changes: the table is flagged, and one press brings it up to date
  await view.getByRole('tab', { name: 'Sheet1' }).click();
  // the sheet restores its own selection when it opens: wait for it, then go to the cell
  await is('B2', '10');
  await put('B2', '100');
  await view.getByRole('tab', { name: 'Pivot 1' }).click();
  const badge = view.getByTestId('sheet-pivot-stale-badge');
  await expect(badge).toBeVisible({ timeout: 20_000 });
  await badge.click();
  await expect(badge).toHaveCount(0, { timeout: 20_000 });
  await is('B2', '107');
  await expect(view.getByText('Saved', { exact: true })).toBeVisible({ timeout: 20_000 });
  await savedBytes(page, 'Untitled spreadsheet.xlsx', before);

  await reopen(page, 'Untitled spreadsheet');
  const again = page.getByTestId('sheet-view');
  await expect(again.getByRole('tab', { name: 'Pivot 1' })).toBeVisible({ timeout: 30_000 });
  await again.getByRole('tab', { name: 'Pivot 1' }).click();
  await is('B2', '107');
  await again.getByTestId('sheet-pivot-fields').click();
  await expect(again.getByTestId('sheet-pivot-pane')).toBeVisible();
  await expect(again.getByTestId('sheet-pivot-zone-data').getByText('Sum of Amount')).toBeVisible();
  expect(external).toEqual([]);
});

/**
 * A minimal workbook (as base64) with one sparkline group: a column sparkline over A1:C1, in D1, in red. Parts are
 * stored, not compressed.
 */
function sparklineXlsx(): string {
  const xml = '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>';
  const files: [string, string][] = [
    [
      '[Content_Types].xml',
      xml +
        '<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/><Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/></Types>',
    ],
    [
      '_rels/.rels',
      xml +
        '<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>',
    ],
    [
      'xl/workbook.xml',
      xml +
        '<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="Sheet1" sheetId="1" r:id="rId1"/></sheets></workbook>',
    ],
    [
      'xl/_rels/workbook.xml.rels',
      xml +
        '<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/></Relationships>',
    ],
    [
      'xl/worksheets/sheet1.xml',
      xml +
        '<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData><row r="1"><c r="A1"><v>1</v></c><c r="B1"><v>5</v></c><c r="C1"><v>3</v></c></row></sheetData><extLst><ext uri="{05C60535-1F16-4fd2-B633-F4F36F0B64E0}" xmlns:x14="http://schemas.microsoft.com/office/spreadsheetml/2009/9/main"><x14:sparklineGroups xmlns:xm="http://schemas.microsoft.com/office/excel/2006/main"><x14:sparklineGroup type="column" displayEmptyCellsAs="gap"><x14:colorSeries rgb="FFFF0000"/><x14:sparklines><x14:sparkline><xm:f>Sheet1!A1:C1</xm:f><xm:sqref>D1</xm:sqref></x14:sparkline></x14:sparklines></x14:sparklineGroup></x14:sparklineGroups></ext></extLst></worksheet>',
    ],
  ];
  return zipStored(files);
}

test('a spreadsheet opened with a sparkline draws it in its cell (ADR-0081)', async ({ page }) => {
  const external = watchNetwork(page);
  await openVault(page, { 'Readme.md': '# Readme\n' }, { 'Spark.xlsx': sparklineXlsx() });
  await page.locator('.tree .node', { hasText: 'Spark' }).click();
  const view = page.getByTestId('sheet-view');
  await expect(view).toBeVisible({ timeout: 60_000 });
  const grid = view.getByRole('application');
  // the red bars of the column sparkline are in column D, row 1 (cells of 64 x 20 px, headers of 52 x 24)
  const red = (): Promise<number> =>
    grid.locator('canvas').evaluate((c: HTMLCanvasElement) => {
      const dpr = window.devicePixelRatio || 1;
      const ctx = c.getContext('2d');
      if (!ctx) return 0;
      const d = ctx.getImageData(
        Math.round((52 + 3 * 64) * dpr),
        Math.round(24 * dpr),
        Math.round(64 * dpr),
        Math.round(20 * dpr),
      ).data;
      let n = 0;
      for (let i = 0; i < d.length; i += 4)
        if ((d[i] ?? 0) > 200 && (d[i + 1] ?? 255) < 60 && (d[i + 2] ?? 255) < 60) n++;
      return n;
    });
  await expect.poll(red, { timeout: 30_000 }).toBeGreaterThan(20);
  expect(external).toEqual([]);
});

test('a document is created, typed into, saved and found again', async ({ page }) => {
  const external = watchNetwork(page);
  await openVault(page, { 'Readme.md': '# Readme\n' });
  await palette(page, 'New document');
  const paper = page.getByTestId('textdoc-paper');
  await expect(paper).toBeVisible({ timeout: 60_000 });
  const before = (await vaultBinaries(page))['Untitled document.docx'] ?? '';
  expect(before).not.toBe('');

  const editor = paper.locator('.ProseMirror');
  await editor.click();
  await page.keyboard.type('Hello Clarae');
  await expect(editor).toContainText('Hello Clarae');
  await savedBytes(page, 'Untitled document.docx', before);

  await reopen(page, 'Untitled document');
  await expect(page.getByTestId('textdoc-paper').locator('.ProseMirror')).toContainText(
    'Hello Clarae',
    { timeout: 30_000 },
  );
  expect(external).toEqual([]);
});

/** A new document, open in a tab, with the cursor in its text. */
async function newDocument(page: Page): Promise<Locator> {
  await openVault(page, { 'Readme.md': '# Readme\n' });
  await palette(page, 'New document');
  const paper = page.getByTestId('textdoc-paper');
  await expect(paper).toBeVisible({ timeout: 60_000 });
  const editor = paper.locator('.ProseMirror');
  await editor.click();
  return editor;
}

const DOCX = 'Untitled document.docx';

test('a document is formatted, searched and replaced, saved and found again (ADR-0080)', async ({
  page,
}) => {
  const external = watchNetwork(page);
  const editor = await newDocument(page);
  const before = (await vaultBinaries(page))[DOCX] ?? '';
  await page.keyboard.type('alpha beta alpha');
  await page.keyboard.press('ControlOrMeta+a');

  // character: font, size, and the paragraph quick menu (line spacing, keep with next)
  await page.getByRole('combobox', { name: 'Font', exact: true }).selectOption('Georgia');
  await page.getByRole('button', { name: 'Larger text' }).click();
  await page.getByTestId('textdoc-paragraph-menu').click();
  await page.getByRole('combobox', { name: 'Line spacing' }).selectOption('1.5');
  await page.getByRole('checkbox', { name: 'Keep with next' }).check();
  // the menu stays open while the user goes on; its button closes it
  await page.getByTestId('textdoc-paragraph-menu').click();
  await expect(page.getByRole('combobox', { name: 'Line spacing' })).toHaveCount(0);

  // find and replace: all at once, one undo step
  await editor.click();
  await page.keyboard.press('ControlOrMeta+Alt+f');
  await page.getByRole('textbox', { name: 'Find', exact: true }).fill('alpha');
  await expect(page.getByRole('status').filter({ hasText: 'of 2' })).toBeVisible();
  await page.getByRole('textbox', { name: 'Replace with' }).fill('gamma');
  await page.getByRole('button', { name: 'Replace all' }).click();
  await expect(editor).toContainText('gamma beta gamma');
  await page.getByRole('button', { name: 'Close find' }).click();
  await savedBytes(page, DOCX, before);

  await reopen(page, 'Untitled document');
  const reopened = page.getByTestId('textdoc-paper').locator('.ProseMirror');
  await expect(reopened).toContainText('gamma beta gamma', { timeout: 30_000 });
  // the attributes survive the engine: the toolbar reads them back from the paragraph
  await reopened.getByText('gamma beta gamma').click();
  await expect(page.getByRole('combobox', { name: 'Font', exact: true })).toHaveValue('Georgia');
  await expect(page.getByRole('combobox', { name: 'Font size', exact: true })).toHaveValue('12');
  await page.getByTestId('textdoc-paragraph-menu').click();
  await expect(page.getByRole('combobox', { name: 'Line spacing' })).toHaveValue('1.5');
  await expect(page.getByRole('checkbox', { name: 'Keep with next' })).toBeChecked();
  expect(external).toEqual([]);
});

test('a document gets a heading, a table of contents and a style, and keeps them (ADR-0080)', async ({
  page,
}) => {
  const editor = await newDocument(page);
  const before = (await vaultBinaries(page))[DOCX] ?? '';
  await page.keyboard.type('Chapter one');
  // the gallery offers the heading style of the file by its own name
  const gallery = page.getByRole('combobox', { name: 'Paragraph style' });
  let heading = '';
  for (const option of await gallery.locator('option').all()) {
    if (/^heading ?1$/i.test((await option.textContent()) ?? '')) {
      heading = (await option.getAttribute('value')) ?? '';
    }
  }
  expect(heading).not.toBe('');
  await gallery.selectOption(heading);
  await page.keyboard.press('End');
  await page.keyboard.press('Enter');
  await page.keyboard.type('Some text');

  // the outline lists the heading, the table of contents is made of it
  await page.getByRole('button', { name: 'Outline' }).click();
  await expect(page.getByTestId('textdoc-outline-pane')).toContainText('Chapter one');
  await page.getByRole('button', { name: 'Insert or update the table of contents' }).click();
  await expect(editor.locator('p[data-style="TOC1"]')).toContainText('Chapter one');

  // a style from the selection, named in the prompt
  await page.getByRole('button', { name: 'Styles', exact: true }).click();
  await page.getByRole('button', { name: 'New style from selection' }).click();
  await page.getByRole('textbox', { name: 'Style name' }).fill('Callout');
  await page.keyboard.press('Enter');
  await expect(page.getByTestId('textdoc-styles-pane')).toContainText('Callout');
  await savedBytes(page, DOCX, before);

  await reopen(page, 'Untitled document');
  const reopened = page.getByTestId('textdoc-paper').locator('.ProseMirror');
  await expect(reopened.locator('p[data-style="TOC1"]')).toContainText('Chapter one', {
    timeout: 30_000,
  });
  await page.getByRole('button', { name: 'Styles', exact: true }).click();
  await expect(page.getByTestId('textdoc-styles-pane')).toContainText('Callout');
  await expect(page.getByTestId('textdoc-styles-pane')).toContainText('toc 1');
});

test('a document gets a header with the page number and a table with merged cells (ADR-0080)', async ({
  page,
}) => {
  const editor = await newDocument(page);
  const before = (await vaultBinaries(page))[DOCX] ?? '';
  await page.keyboard.type('Body');

  // the header: double click to enter, a field for the page number, Escape to leave
  await page.getByTestId('textdoc-header').dblclick();
  await expect(page.getByRole('toolbar', { name: 'Header and footer' })).toBeVisible();
  await page.keyboard.type('Report - page ');
  await page
    .getByRole('toolbar', { name: 'Header and footer' })
    .getByRole('button', { name: 'Insert page number' })
    .click();
  await page.keyboard.press('Escape');
  await expect(page.getByRole('toolbar', { name: 'Header and footer' })).toHaveCount(0);
  await expect(page.getByTestId('textdoc-header')).toContainText('Report - page 1');

  // a table: two cells merged, the first row a header row
  await editor.click();
  await page.getByRole('button', { name: 'Insert table' }).click();
  const cells = editor.locator('td');
  await cells.nth(0).click();
  await cells.nth(1).click({ modifiers: ['Shift'] });
  await page.getByRole('button', { name: 'Merge selected cells' }).click();
  await expect(editor.locator('td[colspan="2"]')).toHaveCount(1);
  await page.getByRole('button', { name: 'Header row (repeated on each page)' }).click();
  await expect(editor.locator('tr.td-header-row')).toHaveCount(1);
  await savedBytes(page, DOCX, before);

  await reopen(page, 'Untitled document');
  const reopened = page.getByTestId('textdoc-paper').locator('.ProseMirror');
  await expect(reopened.locator('td[colspan="2"]')).toHaveCount(1, { timeout: 30_000 });
  await expect(reopened.locator('tr.td-header-row')).toHaveCount(1);
  await expect(page.getByTestId('textdoc-header')).toContainText('Report - page');
});

/**
 * A .docx (as base64) with a change of the section's properties that was tracked: the one kind of tracked change the
 * engine does not model (insertions, deletions, comments and notes are edited, wave 2), so it opens read-only. Parts
 * are stored, not compressed.
 */
function trackedChangesDocx(): string {
  const xml = '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>';
  const files: [string, string][] = [
    [
      '[Content_Types].xml',
      xml +
        '<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>',
    ],
    [
      '_rels/.rels',
      xml +
        '<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>',
    ],
    [
      'word/_rels/document.xml.rels',
      xml +
        '<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"></Relationships>',
    ],
    [
      'word/document.xml',
      xml +
        '<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t xml:space="preserve">Kept </w:t></w:r><w:ins w:id="1" w:author="Ada" w:date="2026-01-01T00:00:00Z"><w:r><w:t>added</w:t></w:r></w:ins><w:del w:id="2" w:author="Ada" w:date="2026-01-01T00:00:00Z"><w:r><w:delText>gone</w:delText></w:r></w:del></w:p><w:sectPr><w:sectPrChange w:id="3" w:author="Ada" w:date="2026-01-01T00:00:00Z"><w:sectPr/></w:sectPrChange></w:sectPr></w:body></w:document>',
    ],
  ];
  return zipStored(files);
}

/** The parts of a package as one stored (not compressed) zip, as base64. */
function zipStored(files: [string, string][]): string {
  const chunks: Buffer[] = [];
  const central: Buffer[] = [];
  let offset = 0;
  for (const [name, text] of files) {
    const n = Buffer.from(name);
    const data = Buffer.from(text);
    const crc = crc32(data);
    const local = Buffer.alloc(30);
    local.writeUInt32LE(0x04034b50, 0);
    local.writeUInt16LE(20, 4);
    local.writeUInt32LE(crc, 14);
    local.writeUInt32LE(data.length, 18);
    local.writeUInt32LE(data.length, 22);
    local.writeUInt16LE(n.length, 26);
    chunks.push(local, n, data);
    const c = Buffer.alloc(46);
    c.writeUInt32LE(0x02014b50, 0);
    c.writeUInt16LE(20, 4);
    c.writeUInt16LE(20, 6);
    c.writeUInt32LE(crc, 16);
    c.writeUInt32LE(data.length, 20);
    c.writeUInt32LE(data.length, 24);
    c.writeUInt16LE(n.length, 28);
    c.writeUInt32LE(offset, 42);
    central.push(c, n);
    offset += local.length + n.length + data.length;
  }
  const dir = Buffer.concat(central);
  const end = Buffer.alloc(22);
  end.writeUInt32LE(0x06054b50, 0);
  end.writeUInt16LE(files.length, 8);
  end.writeUInt16LE(files.length, 10);
  end.writeUInt32LE(dir.length, 12);
  end.writeUInt32LE(offset, 16);
  return Buffer.concat([...chunks, dir, end]).toString('base64');
}

/** A 1x1 red PNG. */
const PNG = Buffer.from(
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR4nGP4z8DwHwAFAAH/q842iQAAAABJRU5ErkJggg==',
  'base64',
);

test('a picture is resized and described, saved and found again (ADR-0080)', async ({ page }) => {
  const external = watchNetwork(page);
  await newDocument(page);
  const before = (await vaultBinaries(page))[DOCX] ?? '';
  await page
    .getByTestId('textdoc-image')
    .setInputFiles({ name: 'dot.png', mimeType: 'image/png', buffer: PNG });
  const paper = page.getByTestId('textdoc-paper');
  const picture = paper.locator('.td-image-wrap img');
  await expect(picture).toBeVisible();
  await picture.click();
  const width = page.getByRole('spinbutton', { name: 'Width (pt)' });
  await width.fill('60');
  await width.blur();
  await expect(picture).toHaveCSS('width', '80px');
  await page.getByRole('button', { name: 'Alternative text' }).click();
  await page.getByRole('textbox').last().fill('A red dot');
  await page.keyboard.press('Enter');
  await expect(picture).toHaveAttribute('alt', 'A red dot');
  await savedBytes(page, DOCX, before);

  await reopen(page, 'Untitled document');
  const again = page.getByTestId('textdoc-paper').locator('.td-image-wrap img');
  await expect(again).toHaveAttribute('alt', 'A red dot', { timeout: 30_000 });
  await expect(again).toHaveCSS('width', '80px');
  expect(external).toEqual([]);
});

test('a read-only document gets an editable copy next to it, which opens in a tab (ADR-0080)', async ({
  page,
}) => {
  await openVault(page, {}, { 'Review.docx': trackedChangesDocx() });
  await page.locator('.tree .node', { hasText: 'Review' }).click();
  await expect(page.getByTestId('textdoc-readonly')).toBeVisible({ timeout: 60_000 });
  await page.getByTestId('textdoc-editable-copy').click();
  // what the copy loses is listed, in the user's language, before anything is written
  await expect(page.getByRole('dialog')).toContainText('tracked changes are accepted');
  await page.getByRole('button', { name: 'Save the copy' }).click();
  await expect(page.getByRole('tab', { name: 'Review (editable)' })).toBeVisible({
    timeout: 30_000,
  });
  const copy = page.getByTestId('textdoc-paper').locator('.ProseMirror');
  await expect(copy).toContainText('Kept added');
  await expect(copy).not.toContainText('gone');
  await expect(page.getByTestId('textdoc-readonly')).toHaveCount(0);
  await expect(copy).toHaveAttribute('contenteditable', 'true');
  // the original is untouched, and still read-only
  await page.getByRole('tab', { name: 'Review', exact: true }).click();
  await expect(page.getByTestId('textdoc-readonly')).toBeVisible();
  expect(Object.keys(await vaultBinaries(page)).sort()).toEqual([
    'Review (editable).docx',
    'Review.docx',
  ]);
});

/** Waits until the document in front has been written: the state goes from unsaved to saved. */
async function settled(page: Page): Promise<void> {
  const state = page.locator('.textdoc-view .save-state');
  await expect(state).not.toHaveText('Saved');
  await expect(state).toHaveText('Saved', { timeout: 20_000 });
}

/** Answers the question for the author's name (asked once, the first time a comment or a change needs it). */
async function answerAuthor(page: Page, name: string): Promise<void> {
  const dialog = page.getByRole('dialog');
  await dialog.getByRole('textbox').fill(name);
  await dialog.getByRole('button', { name: 'OK' }).click();
}

/**
 * The caret to the end of the (short) text of the last paragraph: a click on its right side, in the empty part
 * of the line. (Home and End only scroll on macOS, select-all is not a caret, and arrows past the end can leave
 * the selection on the editor itself, after the last block.)
 */
async function caretToEnd(page: Page, editor: Locator): Promise<void> {
  await editor
    .locator('p')
    .last()
    .click({ position: { x: 400, y: 4 } });
  // the page settles its layout after a click (the cut guides): a key pressed at once can be lost
  await page.waitForTimeout(400);
}

const DOC_TOOLS = (page: Page): Locator => page.getByRole('toolbar', { name: 'Document tools' });

test('a document gets a comment with a reply, resolved, and keeps the thread (ADR-0080, wave 2)', async ({
  page,
}) => {
  const external = watchNetwork(page);
  const editor = await newDocument(page);
  await page.keyboard.type('Review this sentence');
  await page.keyboard.press('ControlOrMeta+a');
  await DOC_TOOLS(page).getByRole('button', { name: 'New comment' }).click();
  await answerAuthor(page, 'Ada Lovelace');
  const pane = page.getByTestId('textdoc-comments-pane');
  await pane.getByRole('textbox', { name: 'New comment' }).fill('Is this clear?');
  await pane.getByRole('button', { name: 'Comment', exact: true }).click();
  await expect(editor.locator('.td-comment').first()).toContainText('Review this sentence');
  await expect(pane.getByTestId('office-comment-thread')).toContainText('Is this clear?');

  await pane.getByRole('button', { name: 'Reply', exact: true }).click();
  await pane.getByRole('textbox', { name: 'Reply' }).fill('Yes, thanks');
  await pane.getByRole('button', { name: 'Reply', exact: true }).last().click();
  await expect(pane).toContainText('Yes, thanks');
  await pane.getByRole('button', { name: 'Resolve' }).click();
  await expect(pane).toContainText('Resolved');
  await settled(page);

  await reopen(page, 'Untitled document');
  const reopened = page.getByTestId('textdoc-paper').locator('.ProseMirror');
  // the reply is anchored with its thread: the engine marks the same text for both
  await expect(reopened.locator('.td-comment').first()).toContainText('Review this sentence', {
    timeout: 30_000,
  });
  await page.getByTestId('textdoc-comments-toggle').click();
  const thread = page.getByTestId('textdoc-comments-pane').getByTestId('office-comment-thread');
  await expect(thread).toContainText('Is this clear?');
  await expect(thread).toContainText('Ada Lovelace');
  await expect(thread).toContainText('Yes, thanks');
  await expect(thread).toContainText('Resolved');
  await expect(thread.getByRole('button', { name: 'Reopen' })).toBeVisible();
  expect(external).toEqual([]);
});

test('a document records tracked changes, accepts them, and keeps the ones left (ADR-0080, wave 2)', async ({
  page,
}) => {
  const external = watchNetwork(page);
  const editor = await newDocument(page);
  await page.keyboard.type('Base text');
  await DOC_TOOLS(page).getByRole('button', { name: 'Track changes' }).click();
  await answerAuthor(page, 'Ada Lovelace');
  await expect(DOC_TOOLS(page).getByRole('button', { name: 'Track changes' })).toHaveAttribute(
    'aria-pressed',
    'true',
  );
  // a deletion and an insertion at the end of the text: both are revisions, nothing is lost
  await caretToEnd(page, editor);
  await page.keyboard.press('Backspace');
  // the editor reads the browser's deletion after a moment: typing at once would be one fused edit
  await expect(editor.locator('del.td-del')).toHaveText('t');
  await page.keyboard.type(' new');
  await expect(editor.locator('ins.td-ins')).toHaveText(' new');
  // the typing goes where the cursor was left: before the deleted letter
  await expect(editor).toContainText('Base tex newt');

  await page.getByTestId('textdoc-revisions-toggle').click();
  const pane = page.getByTestId('textdoc-revisions-pane');
  await expect(pane).toContainText('Inserted');
  await expect(pane).toContainText('Deleted');
  await expect(pane).toContainText('Ada Lovelace');
  await page.getByTestId('textdoc-accept-all').click();
  await expect(editor.locator('ins, del')).toHaveCount(0);
  await expect(editor).toContainText('Base tex new');
  await expect(editor).not.toContainText('Base text');

  // a change left unresolved goes to the file as a revision of its author
  await caretToEnd(page, editor);
  await page.keyboard.type('!');
  await expect(editor.locator('ins.td-ins')).toHaveText('!');
  await settled(page);

  await reopen(page, 'Untitled document');
  const reopened = page.getByTestId('textdoc-paper').locator('.ProseMirror');
  await expect(reopened).toContainText('Base tex new!', { timeout: 30_000 });
  await expect(reopened.locator('ins.td-ins')).toHaveText('!');
  await expect(reopened.locator('ins.td-ins')).toHaveAttribute('title', /Ada Lovelace/);
  await expect(DOC_TOOLS(page).getByRole('button', { name: 'Track changes' })).toHaveAttribute(
    'aria-pressed',
    'true',
  );
  expect(external).toEqual([]);
});

test('a document gets a footnote with its text, and keeps it (ADR-0080, wave 2)', async ({
  page,
}) => {
  const external = watchNetwork(page);
  const editor = await newDocument(page);
  await page.keyboard.type('A claim');
  await DOC_TOOLS(page).getByRole('button', { name: 'Insert a footnote' }).click();
  await expect(editor.locator('.td-footnote-ref')).toHaveCount(1);
  const note = page.getByTestId('textdoc-notes-footnote').locator('.ProseMirror');
  await expect(note).toBeVisible();
  await note.click();
  await page.keyboard.type('Source: the survey');
  await expect(page.getByTestId('textdoc-notes-footnote')).toContainText('Source: the survey');
  await settled(page);

  await reopen(page, 'Untitled document');
  const reopened = page.getByTestId('textdoc-paper').locator('.ProseMirror');
  await expect(reopened.locator('.td-footnote-ref')).toHaveCount(1, { timeout: 30_000 });
  await expect(page.getByTestId('textdoc-notes-footnote')).toContainText('Source: the survey');
  expect(external).toEqual([]);
});

/**
 * A .docx with real pages (ADR-0083): a portrait section of long paragraphs with an explicit page break, whose footer says
 * "Page" and the page number, and a landscape section that takes the footer of the first one (it has none of its own). The
 * text is long enough for the first section to need several pages whatever the font the browser ends up with.
 */
function pagedDocx(paragraphs = 24, landscape = 6, words = 90): string {
  const xml = '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>';
  const w =
    'xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"';
  const para = (i: number, extra = ''): string =>
    '<w:p>' +
    extra +
    '<w:r><w:t xml:space="preserve">' +
    (`Paragraph ${i}: ` + 'lorem ipsum dolor sit amet '.repeat(Math.ceil(words / 5))).trim() +
    '</w:t></w:r></w:p>';
  const portrait = Array.from({ length: paragraphs }, (_, i) => para(i + 1)).join('');
  const body =
    portrait +
    '<w:p><w:r><w:br w:type="page"/></w:r></w:p>' +
    '<w:p><w:r><w:t>After the break</w:t></w:r></w:p>' +
    '<w:p><w:pPr><w:sectPr><w:footerReference w:type="default" r:id="rId1"/><w:pgSz w:w="11906" w:h="16838"/><w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440" w:header="708" w:footer="708" w:gutter="0"/></w:sectPr></w:pPr><w:r><w:t>End of the first section</w:t></w:r></w:p>' +
    Array.from({ length: landscape }, (_, i) => para(i + 100)).join('') +
    '<w:sectPr><w:pgSz w:w="16838" w:h="11906" w:orient="landscape"/><w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440" w:header="708" w:footer="708" w:gutter="0"/></w:sectPr>';
  return zipStored([
    [
      '[Content_Types].xml',
      xml +
        '<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/><Override PartName="/word/footer1.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.footer+xml"/></Types>',
    ],
    [
      '_rels/.rels',
      xml +
        '<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>',
    ],
    [
      'word/_rels/document.xml.rels',
      xml +
        '<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/footer" Target="footer1.xml"/></Relationships>',
    ],
    [
      'word/footer1.xml',
      xml +
        '<w:ftr ' +
        w +
        '><w:p><w:r><w:t xml:space="preserve">Page </w:t></w:r><w:fldSimple w:instr=" PAGE "><w:r><w:t>1</w:t></w:r></w:fldSimple></w:p></w:ftr>',
    ],
    ['word/document.xml', xml + '<w:document ' + w + '><w:body>' + body + '</w:body></w:document>'],
  ]);
}

/** The number of pages the toolbar says. */
async function pageCount(page: Page): Promise<number> {
  const label = page.locator('.textdoc-view .td-pages');
  await expect(label).toHaveText(/^\d+ pages?$/, { timeout: 60_000 });
  return Number((await label.textContent())!.split(' ')[0]);
}

/** What the layout of the editor left in the performance timeline (the cost of each run, ADR-0083 decision 8). */
async function layoutRuns(
  page: Page,
): Promise<{ ms: number; pages: number; blocks: number; firstRun: boolean }[]> {
  return page.evaluate(() =>
    performance.getEntriesByName('clarae-td-layout').map((e) => {
      const d = (e as PerformanceMeasure).detail as {
        pages: number;
        blocks: number;
        firstRun: boolean;
      };
      return { ms: e.duration, pages: d.pages, blocks: d.blocks, firstRun: d.firstRun };
    }),
  );
}

/** The paper size (width, height) of each page of the preview. */
async function previewSizes(page: Page): Promise<[number, number][]> {
  const sizes = await page
    .locator('[data-testid="textdoc-preview"] .td-pg')
    .evaluateAll((els) => els.map((e) => e.getAttribute('data-size') ?? ''));
  return sizes.map((s) => s.split('x').map(Number) as [number, number]);
}

test('a document of several sections opens with its real pages, preview and page numbers (ADR-0083)', async ({
  page,
}) => {
  const external = watchNetwork(page);
  await openVault(page, {}, { 'Paged.docx': pagedDocx() });
  await page.locator('.tree .node', { hasText: 'Paged' }).click();
  const paper = page.getByTestId('textdoc-paper');
  await expect(paper).toBeVisible({ timeout: 60_000 });
  // a section break is a mark at the end of the paragraph, and the cuts are where the pages end
  await expect(paper.locator('.td-sect-mark')).toHaveCount(1, { timeout: 60_000 });
  const pages = await pageCount(page);
  // the first section alone needs more than three pages and the break another one; the landscape one follows
  expect(pages).toBeGreaterThanOrEqual(5);
  // (a landscape section is laid out at the width of the first one in the editor: it may need a page more than the true layout)
  await expect.poll(() => paper.locator('.td-cut').count()).toBeGreaterThanOrEqual(pages - 1);
  // the editor is editable: the columns, the sections and the cuts do not make the file read-only
  await expect(page.getByTestId('textdoc-readonly')).toHaveCount(0);

  // the preview: one element per page at the size of the paper of its section, with the footer and its number
  await page.getByTestId('textdoc-preview-toggle').click();
  const view = page.getByTestId('textdoc-preview');
  await expect(view.locator('.td-pg')).toHaveCount(pages, { timeout: 30_000 });
  const sizes = await previewSizes(page);
  expect(sizes[0]![0]).toBeLessThan(sizes[0]![1]);
  const last = sizes.at(-1)!;
  expect(last[0]).toBeGreaterThan(last[1]);
  await expect(view.locator('.td-pg').first().locator('.td-pg-footer')).toHaveText('Page 1');
  await expect(view.locator('.td-pg').last().locator('.td-pg-footer')).toHaveText(`Page ${pages}`);
  // a paragraph is cut between two pages, with both parts drawn
  const firstWords = await view
    .locator('.td-pg')
    .evaluateAll((els) =>
      els.map((e) => (e.querySelector('.td-pg-body p')?.textContent ?? '').slice(0, 9)),
    );
  expect(firstWords.some((w) => !w.startsWith('Paragraph'))).toBe(true);
  await page.keyboard.press('Escape');
  await expect(page.getByTestId('textdoc-preview-view')).toHaveCount(0);

  // the PDF is the same pages on the print layer
  await page.evaluate(() => {
    (window as unknown as { __printLayer: number }).__printLayer = -1;
    window.print = () => {
      (window as unknown as { __printLayer: number }).__printLayer =
        document.querySelectorAll('#clarae-print .td-pg').length;
    };
  });
  await palette(page, 'Export the document to PDF');
  await expect
    .poll(
      () =>
        page.evaluate(
          () =>
            (window as unknown as { __printLayer: number }).__printLayer > 0 ||
            document.querySelectorAll('#clarae-print .td-pg').length > 0,
        ),
      { timeout: 30_000 },
    )
    .toBe(true);
  const printed = await page.evaluate(() =>
    Math.max(
      (window as unknown as { __printLayer: number }).__printLayer,
      document.querySelectorAll('#clarae-print .td-pg').length,
    ),
  );
  expect(printed).toBe(pages);

  // the file is not touched by looking at it, and closes and opens again with the same pages
  await page.evaluate(() => document.getElementById('clarae-print')?.remove());
  await reopen(page, 'Paged');
  expect(await pageCount(page)).toBe(pages);
  await expect(page.getByTestId('textdoc-paper').locator('.td-sect-mark')).toHaveCount(1, {
    timeout: 30_000,
  });
  expect(external).toEqual([]);
});

test('a section break and a landscape section are written and found again after reopening (ADR-0083)', async ({
  page,
}) => {
  const external = watchNetwork(page);
  const editor = await newDocument(page);
  const before = (await vaultBinaries(page))[DOCX] ?? '';
  await page.keyboard.type('Portrait part');
  await page.getByTestId('textdoc-section-menu').click();
  await page.getByTestId('textdoc-section-break-next').click();
  await expect(editor.locator('.td-sect-mark')).toHaveCount(1);
  await page.keyboard.type('Landscape part');

  // page setup of the section the cursor is in (the last one): landscape, with narrower margins
  await DOC_TOOLS(page).getByRole('button', { name: 'Page setup' }).click();
  const dlg = page.getByTestId('textdoc-page-setup');
  await dlg.getByRole('combobox', { name: 'Orientation' }).selectOption('landscape');
  await dlg.getByRole('spinbutton', { name: 'Left' }).fill('1.5');
  await dlg.getByRole('button', { name: 'OK' }).click();
  await expect(dlg).toHaveCount(0);
  await savedBytes(page, DOCX, before);
  await expect(page.locator('.textdoc-view .save-state')).toHaveText('Saved', { timeout: 20_000 });

  await page.getByTestId('textdoc-preview-toggle').click();
  await expect(page.getByTestId('textdoc-preview').locator('.td-pg')).toHaveCount(2, {
    timeout: 30_000,
  });
  let sizes = await previewSizes(page);
  expect(sizes[0]![0]).toBeLessThan(sizes[0]![1]);
  expect(sizes[1]![0]).toBeGreaterThan(sizes[1]![1]);
  await page.keyboard.press('Escape');

  await reopen(page, 'Untitled document');
  const reopened = page.getByTestId('textdoc-paper').locator('.ProseMirror');
  await expect(reopened.locator('.td-sect-mark')).toHaveCount(1, { timeout: 30_000 });
  await expect(reopened).toContainText('Landscape part');
  expect(await pageCount(page)).toBe(2);
  await page.getByTestId('textdoc-preview-toggle').click();
  await expect(page.getByTestId('textdoc-preview').locator('.td-pg')).toHaveCount(2, {
    timeout: 30_000,
  });
  sizes = await previewSizes(page);
  expect(sizes[1]![0]).toBeGreaterThan(sizes[1]![1]);
  await page.keyboard.press('Escape');
  // the page setup of the section reads back what was written
  await reopened.getByText('Landscape part').click();
  await DOC_TOOLS(page).getByRole('button', { name: 'Page setup' }).click();
  const again = page.getByTestId('textdoc-page-setup');
  await expect(again.getByRole('combobox', { name: 'Orientation' })).toHaveValue('landscape');
  await expect(again.getByRole('spinbutton', { name: 'Left' })).toHaveValue('1.5');
  await again.getByRole('button', { name: 'Cancel' }).click();
  expect(external).toEqual([]);
});

test('a document of 100 pages is laid out within the budget, and a keystroke costs little (ADR-0083, decision 8)', async ({
  page,
}) => {
  await openVault(page, {}, { 'Long.docx': pagedDocx(1500, 0, 45) });
  await page.locator('.tree .node', { hasText: 'Long' }).click();
  await expect(page.getByTestId('textdoc-paper')).toBeVisible({ timeout: 120_000 });
  const pages = await pageCount(page);
  expect(pages).toBeGreaterThanOrEqual(60);
  const runs = await layoutRuns(page);
  const first = runs.find((r) => r.firstRun)!;
  expect(first.pages).toBe(pages);
  // the whole document, measured on the DOM and paginated: the budget is 1.5 s for 100 pages on a machine of today
  const budget = 1500 * (pages / 100) + 2500;
  expect(first.ms).toBeLessThan(budget);
  test.info().annotations.push({
    type: 'layout',
    description: `${pages} pages, ${first.blocks} blocks, first layout ${Math.round(first.ms)} ms`,
  });

  // a keystroke measures the block that changed again, not the document
  const editor = page.getByTestId('textdoc-paper').locator('.ProseMirror');
  await editor.locator('p').first().click();
  const seen = (await layoutRuns(page)).length;
  await page.keyboard.type('x');
  await expect
    .poll(async () => (await layoutRuns(page)).length, { timeout: 20_000 })
    .toBeGreaterThan(seen);
  const next = (await layoutRuns(page)).at(-1)!;
  expect(next.firstRun).toBe(false);
  expect(next.ms).toBeLessThan(first.ms);
  test.info().annotations.push({
    type: 'layout-incremental',
    description: `${Math.round(next.ms)} ms after a keystroke`,
  });
});

test('a slide deck is created, gets a text box and a slide, saves and is found again', async ({
  page,
}) => {
  const external = watchNetwork(page);
  await openVault(page, { 'Readme.md': '# Readme\n' });
  await palette(page, 'New slide deck');
  const view = page.getByTestId('deck-view');
  await expect(view).toBeVisible({ timeout: 60_000 });
  const thumbs = view.getByTestId('deck-thumb');
  await expect(thumbs.first()).toBeVisible();
  const slides = await thumbs.count();
  const before = (await vaultBinaries(page))['Untitled slide deck.pptx'] ?? '';
  expect(before).not.toBe('');

  const stage = view.getByTestId('deck-stage');
  const boxes = stage.locator('.pp-textbox');
  const boxesBefore = await boxes.count();
  await view.getByRole('button', { name: 'Add a text box' }).click();
  await expect(view.getByTestId('deck-selection')).toHaveCount(1);
  await expect(boxes).toHaveCount(boxesBefore + 1);
  // A new text box opens in edit mode.
  await view.getByLabel('Edit the text of the shape').fill(SLIDE_TEXT);
  await page.keyboard.press('Escape');
  await expect(boxes.last()).toContainText(SLIDE_TEXT);
  await view.getByRole('button', { name: 'New slide after the current one' }).click();
  await expect(thumbs).toHaveCount(slides + 1);
  await savedBytes(page, 'Untitled slide deck.pptx', before);

  await reopen(page, 'Untitled slide deck');
  const again = page.getByTestId('deck-view');
  await expect(again.getByTestId('deck-thumb')).toHaveCount(slides + 1, { timeout: 30_000 });
  await again.getByTestId('deck-thumb').first().click();
  await expect(again.getByTestId('deck-stage')).toContainText(SLIDE_TEXT);
  expect(external).toEqual([]);
});

test('a slide deck is formatted, grouped, given a table and a background and a hidden slide, saves and is found again (ADR-0080)', async ({
  page,
}) => {
  const external = watchNetwork(page);
  await openVault(page, { 'Readme.md': '# Readme\n' });
  await palette(page, 'New slide deck');
  const view = page.getByTestId('deck-view');
  await expect(view).toBeVisible({ timeout: 60_000 });
  const thumbs = view.getByTestId('deck-thumb');
  await expect(thumbs.first()).toBeVisible();
  const slides = await thumbs.count();
  const before = (await vaultBinaries(page))['Untitled slide deck.pptx'] ?? '';
  const stage = view.getByTestId('deck-stage');

  // a text box with a format of its own: bold, underline and a bulleted list
  await view.getByRole('button', { name: 'Add a text box' }).click();
  await view.getByLabel('Edit the text of the shape').fill(SLIDE_TEXT);
  await page.keyboard.press('Escape');
  await expect(stage.locator('.pp-textbox').last()).toContainText(SLIDE_TEXT);
  await view.getByRole('button', { name: 'Bold' }).click();
  await view.getByRole('button', { name: 'Underline' }).click();
  await view.getByRole('button', { name: 'Bulleted list' }).click();
  await expect(view.getByRole('button', { name: 'Underline' })).toHaveAttribute(
    'aria-pressed',
    'true',
  );
  await expect(stage.locator('.pp-textbox').last().locator('.pp-bullet')).toHaveCount(1);
  // a text color and a double line spacing, from the toolbar
  await view.getByLabel('Text color', { exact: true }).fill('#ff0000');
  await view
    .getByRole('toolbar', { name: 'Slide deck tools' })
    .getByRole('combobox', { name: 'Line spacing' })
    .selectOption('2');

  // the format pane: a gradient fill, a dashed outline, a size typed in centimetres
  await view.getByRole('button', { name: 'Format pane' }).click();
  const pane = view.getByTestId('deck-format-pane');
  await pane.getByRole('combobox', { name: 'Fill: Kind' }).selectOption('linear');
  await pane.getByRole('combobox', { name: 'Outline', exact: true }).selectOption('solid');
  await pane.getByRole('combobox', { name: 'Dash' }).selectOption('dash');
  const width = pane.getByRole('spinbutton', { name: 'Width (pt)' });
  await width.fill('3');
  await width.press('Enter');
  // twelve points after the paragraph
  await pane.getByRole('combobox', { name: 'Space after the paragraph' }).selectOption('pts');
  const after = pane.getByRole('spinbutton', { name: 'Space after the paragraph (pt)' });
  await after.fill('12');
  await after.press('Enter');
  await pane.getByTestId('deck-frame-w').fill('9');
  await pane.getByTestId('deck-frame-w').press('Enter');
  await expect(stage.locator('.pp-textbox').last().locator('linearGradient')).toHaveCount(1);

  // a shape of the catalogue next to it, then both grouped from the selection pane
  await view.getByRole('button', { name: 'Add a shape' }).click();
  await view
    .getByTestId('deck-shape-gallery')
    .getByRole('button', { name: '5-point star' })
    .click();
  await expect(stage.locator('.pp-shape.pp-shape').last().locator('path')).not.toHaveCount(0);
  await view.getByRole('button', { name: 'Selection pane' }).click();
  const list = view.getByTestId('deck-selection-pane').getByRole('listitem');
  await list.nth(0).getByRole('button').first().click();
  await list
    .nth(1)
    .getByRole('button')
    .first()
    .click({ modifiers: ['Shift'] });
  await view.getByRole('button', { name: 'Arrange the selected shapes' }).click();
  await view
    .getByTestId('deck-arrange-panel')
    .getByRole('menuitem', { name: 'Group', exact: true })
    .click();
  await expect(stage.locator('.pp-shape.pp-group')).toHaveCount(1);
  // aligned to the left edge of the slide
  await view.getByRole('button', { name: 'Arrange the selected shapes' }).click();
  await view
    .getByTestId('deck-arrange-panel')
    .getByRole('menuitem', { name: 'Left', exact: true })
    .click();
  await expect(stage.locator('.pp-shape.pp-group')).toHaveCSS('left', '0px');

  // a table with two cells merged
  await view.getByRole('button', { name: 'Insert a table' }).click();
  const tools = view.getByRole('toolbar', { name: 'Table tools' });
  await tools.getByRole('button', { name: 'Merge cells' }).click();
  await expect(stage.locator('td[colspan]')).toHaveCount(1);

  // a second slide, hidden, and the sequence view
  await view.getByRole('button', { name: 'New slide after the current one' }).click();
  await expect(thumbs).toHaveCount(slides + 1);
  await view.getByRole('button', { name: 'Hide the slide in the presentation' }).click();
  await view.getByRole('button', { name: 'Sequence view' }).click();
  const sorter = view.getByTestId('deck-sorter-item');
  await expect(sorter).toHaveCount(slides + 1);
  await expect(sorter.last().locator('.pp-hidden-mark')).toBeVisible();
  await view.getByRole('button', { name: 'Sequence view' }).click();

  // the background of the first slide, and the reset of its placeholders (the blank deck has one layout)
  await view.getByRole('button', { name: 'Format pane' }).click();
  await thumbs.first().click();
  await view.locator('.pp-stage-area').focus();
  await page.keyboard.press('Escape');
  await pane.getByRole('combobox', { name: 'Background: Kind' }).selectOption('solid');
  await pane.getByRole('button', { name: 'Reset the slide' }).click();
  await savedBytes(page, 'Untitled slide deck.pptx', before);

  await reopen(page, 'Untitled slide deck');
  const again = page.getByTestId('deck-view');
  await expect(again.getByTestId('deck-thumb')).toHaveCount(slides + 1, { timeout: 30_000 });
  await expect(again.getByTestId('deck-thumb').last().locator('.pp-hidden-mark')).toBeVisible();
  const first = again.getByTestId('deck-stage');
  await expect(first.locator('.pp-slide')).toHaveCSS('background-color', 'rgb(68, 114, 196)');
  await expect(first.locator('.pp-shape.pp-group')).toHaveCount(1);
  await expect(first.locator('td[colspan]')).toHaveCount(1);
  await expect(first.locator('linearGradient')).toHaveCount(1);
  await expect(first).toContainText(SLIDE_TEXT);
  await expect(first.locator('.pp-bullet')).toHaveCount(1);
  await expect(first.locator('.pp-shape.pp-group')).toHaveCSS('left', '0px');
  await expect(first.locator('.pp-textbox span').first()).toHaveCSS('color', 'rgb(255, 0, 0)');
  const para = first.locator('.pp-textbox .pp-para').first();
  await expect(para).toHaveAttribute('style', /line-height: 2\.4/);
  await expect(para).toHaveCSS('margin-bottom', '16px');
  const dashed = first.locator('.pp-textbox path[stroke-dasharray]').first();
  await expect(dashed).toHaveAttribute('stroke-width', '4');
  expect(external).toEqual([]);
});

test('a drawing gets an ellipse, a polygon, a circle by three points, a measure and a layer, and keeps them (M44)', async ({
  page,
}) => {
  const external = watchNetwork(page);
  await openVault(page, { 'Readme.md': '# Readme\n' });
  await palette(page, 'New technical drawing');
  const view = page.getByTestId('cad-view');
  await expect(view).toBeVisible({ timeout: 60_000 });
  const command = view.getByLabel('Command line');
  await command.click();
  const send = async (...inputs: string[]): Promise<void> => {
    for (const input of inputs) {
      await command.fill(input);
      await command.press('Enter');
    }
  };
  await send('EL', '0,0', '40,0', '10');
  await send('POL', '6', '0,30', '', '10,30');
  // the option is typed by its name at the prompt of CIRCLE
  await send('C', '3P', '0,-30', '10,-40', '20,-30');
  await send('DI', '0,0', '3,4');
  await expect(view.getByRole('log')).toContainText('Distance = 5');
  await send('Z', 'W', '-10,-50', '50,50');
  await send('Z', 'P');

  await view.getByRole('button', { name: 'New layer' }).click();
  const name = view.getByLabel('Layer name');
  await name.fill('Doors');
  await name.press('Enter');
  await expect(view.getByTestId('cad-layers')).toContainText('Doors');

  await expect
    .poll(
      async () => {
        const dxf = await readVaultFile(page, 'Untitled drawing.dxf');
        return ['ELLIPSE', 'LWPOLYLINE', 'CIRCLE', 'Doors'].every((w) => dxf.includes(w));
      },
      { timeout: 20_000 },
    )
    .toBe(true);

  await reopen(page, 'Untitled drawing');
  const again = page.getByTestId('cad-view');
  await expect(again).toBeVisible();
  await expect(again.getByRole('alert')).toHaveCount(0);
  await expect(again.getByTestId('cad-layers')).toContainText('Doors');
  expect(external).toEqual([]);
});

/** Where a drawing point is on the screen: two readings of the cursor position calibrate the view. */
async function drawingPixels(
  page: Page,
  view: Locator,
): Promise<(x: number, y: number) => { x: number; y: number }> {
  const canvas = view.locator('canvas.cad-over');
  const box = await canvas.boundingBox();
  if (!box) throw new Error('the drawing canvas has no box');
  const readout = view.locator('.cad-coords span');
  const read = async (): Promise<[number, number]> => {
    const [x, y] = ((await readout.textContent()) ?? '').split(',').map(Number);
    return [x ?? NaN, y ?? NaN];
  };
  const p1 = { x: 60, y: 60 };
  const p2 = { x: box.width - 60, y: box.height - 60 };
  // the readout follows the pointer a frame later: wait until it has changed and then stopped changing
  const readAt = async (p: { x: number; y: number }, not: string): Promise<[number, number]> => {
    await page.mouse.move(box.x + p.x - 3, box.y + p.y - 3);
    await page.mouse.move(box.x + p.x, box.y + p.y, { steps: 3 });
    await expect.poll(async () => await readout.textContent()).not.toBe(not);
    let last = '';
    await expect
      .poll(async () => {
        const now = (await readout.textContent()) ?? '';
        const stable = now === last;
        last = now;
        return stable;
      })
      .toBe(true);
    return read();
  };
  const [x1, y1] = await readAt(p1, (await readout.textContent()) ?? '');
  const [x2, y2] = await readAt(p2, `${x1}, ${y1}`);
  const sx = (x2 - x1) / (p2.x - p1.x);
  const sy = (y2 - y1) / (p2.y - p1.y);
  const map = (x: number, y: number): { x: number; y: number } => ({
    x: box.x + p1.x + (x - x1) / sx,
    y: box.y + p1.y + (y - y1) / sy,
  });
  return map;
}

/** Clicks a drawing point; the view is calibrated each time, because the log under it grows and resizes the canvas. */
async function clickDrawing(
  page: Page,
  view: Locator,
  x: number,
  y: number,
  offset = { x: 0, y: 0 },
): Promise<void> {
  const p = (await drawingPixels(page, view))(x, y);
  await page.mouse.click(p.x + offset.x, p.y + offset.y);
}

const countOf = (dxf: string, type: string): number =>
  (dxf.match(new RegExp('^' + type + '\\r?$', 'gm')) ?? []).length;

/**
 * Waits until the view has stopped moving: the zoom readout is the same on several reads in a row. A zoom to the
 * extents is done in the frame, but the canvas is resized and fitted once more when the log under it grows, and a
 * click calibrated before that lands somewhere else. This replaces a fixed pause.
 */
async function viewSettled(view: Locator): Promise<void> {
  const readout = view.locator('.cad-zoom span');
  let last = '';
  let same = 0;
  await expect
    .poll(
      async () => {
        const now = (await readout.textContent()) ?? '';
        same = now === last ? same + 1 : 0;
        last = now;
        return same >= 3;
      },
      { timeout: 10_000, intervals: [100] },
    )
    .toBe(true);
}

test('a drawing is trimmed, filleted and mirrored from the command line, and keeps the result (M44)', async ({
  page,
}) => {
  const external = watchNetwork(page);
  await openVault(page, { 'Readme.md': '# Readme\n' });
  await palette(page, 'New technical drawing');
  const view = page.getByTestId('cad-view');
  await expect(view).toBeVisible({ timeout: 60_000 });
  const command = view.getByLabel('Command line');
  await command.click();
  const send = async (...inputs: string[]): Promise<void> => {
    for (const input of inputs) {
      await command.fill(input);
      await command.press('Enter');
    }
  };
  const file = 'Untitled drawing.dxf';
  await send('L', '0,0', '100,0', '');
  await send('L', '0,0', '0,100', '');
  await send('L', '50,-20', '50,20', '');
  // the extents the view fits to are those of the engine once it has answered every line
  await expect
    .poll(async () => countOf(await readVaultFile(page, file), 'LINE'), { timeout: 20_000 })
    .toBe(3);
  await send('ZE');
  await viewSettled(view);

  // A click is answered by the engine a moment later (the pick is asynchronous, in the worker on the web), so a
  // step waits for what it did to show, never for a fixed time: Enter typed before the pick came back would end
  // the tool first, and a command typed before the selection came back would start with nothing selected.
  const selected = async (): Promise<void> => {
    await expect(view.getByTestId('cad-properties')).toContainText('LINE');
  };

  // TRIM: every object is an edge; the part of the cross line below the first line goes
  await send('TR', '');
  await clickDrawing(page, view, 50, -10);
  // the end at y = -20 of the cross line is gone from the file once the trim is done
  await expect
    .poll(async () => /^-20(\.0+)?\r?$/m.test(await readVaultFile(page, file)), { timeout: 20_000 })
    .toBe(false);
  await send('');
  await clickDrawing(page, view, 50, 10);
  await selected();
  await send('LI');
  await expect(view.getByRole('log')).toContainText(/length = 20(\.0+)?[,\s]/);

  // FILLET with a radius from the option: an arc joins the two lines
  await send('F', 'R', '20');
  await clickDrawing(page, view, 80, 0);
  await expect(view.getByText('FILLET: second object')).toBeVisible();
  await clickDrawing(page, view, 0, 80);
  await expect
    .poll(async () => countOf(await readVaultFile(page, file), 'ARC'), { timeout: 20_000 })
    .toBe(1);

  // MIRROR the selected line across a horizontal axis, keeping the original
  const lines = countOf(await readVaultFile(page, file), 'LINE');
  await clickDrawing(page, view, 80, 0);
  await selected();
  await send('MI', '0,-10', '100,-10', '');
  await expect
    .poll(async () => countOf(await readVaultFile(page, file), 'LINE'), { timeout: 20_000 })
    .toBe(lines + 1);

  await reopen(page, 'Untitled drawing');
  const again = page.getByTestId('cad-view');
  await expect(again).toBeVisible();
  await expect(again.getByRole('alert')).toHaveCount(0);
  expect(countOf(await readVaultFile(page, file), 'ARC')).toBe(1);
  expect(external).toEqual([]);
});

test('a drawing snaps to a midpoint, moves a grip, changes a color and renames a layer (M44)', async ({
  page,
}) => {
  const external = watchNetwork(page);
  await openVault(page, { 'Readme.md': '# Readme\n' });
  await palette(page, 'New technical drawing');
  const view = page.getByTestId('cad-view');
  await expect(view).toBeVisible({ timeout: 60_000 });
  const command = view.getByLabel('Command line');
  await command.click();
  const send = async (...inputs: string[]): Promise<void> => {
    for (const input of inputs) {
      await command.fill(input);
      await command.press('Enter');
    }
  };
  const file = 'Untitled drawing.dxf';
  await send('L', '0,0', '100,0', '');
  await expect
    .poll(async () => countOf(await readVaultFile(page, file), 'LINE'), { timeout: 20_000 })
    .toBe(1);
  await send('ZE');
  await page.waitForTimeout(300);
  const log = view.getByRole('log');

  // snap: a click a few pixels from the midpoint lands on it exactly
  await send('DI');
  await clickDrawing(page, view, 50, 0, { x: 4, y: 3 });
  await send('0,0');
  await expect(log).toContainText('Distance = 50,');

  // grip: select the line, drag its end to (80, 30)
  await clickDrawing(page, view, 30, 0);
  await expect(view.getByTestId('cad-properties')).toContainText('LINE');
  await page.waitForTimeout(500);
  const at = await drawingPixels(page, view);
  await page.mouse.move(at(100, 0).x, at(100, 0).y);
  await page.mouse.down();
  await page.mouse.move(at(90, 15).x, at(90, 15).y, { steps: 4 });
  await page.mouse.move(at(80, 30).x, at(80, 30).y, { steps: 4 });
  await page.mouse.up();
  await send('LI');
  await expect(log).toContainText(/length = 85\.4/);

  // properties: select the moved line again; the color goes from ByLayer to ACI 1
  await clickDrawing(page, view, 40, 15);
  const props = view.getByTestId('cad-properties');
  await expect(props).toContainText('LINE');
  await props.getByRole('combobox', { name: /^Color/ }).selectOption('aci');
  const index = props.getByLabel('ACI index (1 to 255)');
  await index.fill('1');
  await index.press('Enter');
  await send('LI');
  await expect(log).toContainText(/color = 1,/);

  // layers: new, then renamed
  await view.getByRole('button', { name: 'New layer' }).click();
  const name = view.getByLabel('Layer name');
  await name.fill('Doors');
  await name.press('Enter');
  const layers = view.getByTestId('cad-layers');
  await layers.getByRole('button', { name: 'Doors', exact: true }).click();
  await layers.getByRole('button', { name: 'Rename' }).click();
  const renamed = layers.getByLabel('Layer name');
  await renamed.fill('Gates');
  await renamed.press('Enter');
  await expect(layers).toContainText('Gates');
  await expect(layers).not.toContainText('Doors');
  await expect
    .poll(async () => (await readVaultFile(page, file)).includes('Gates'), { timeout: 20_000 })
    .toBe(true);

  await reopen(page, 'Untitled drawing');
  const again = page.getByTestId('cad-view');
  await expect(again).toBeVisible();
  await expect(again.getByRole('alert')).toHaveCount(0);
  await expect(again.getByTestId('cad-layers')).toContainText('Gates');
  await again.getByLabel('Command line').click();
  await again.getByLabel('Command line').fill('ZE');
  await again.getByLabel('Command line').press('Enter');
  await clickDrawing(page, again, 40, 15);
  await expect(again.getByTestId('cad-properties')).toContainText('Index 1');
  expect(external).toEqual([]);
});

/** The text of a DXF from its (code, value) pairs: the seed of a vault that starts with a drawing of its own. */
const dxfOf = (pairs: [number, string | number][]): string =>
  pairs.map(([code, value]) => `${code}\n${value}`).join('\n') + '\n';

const line = (
  layer: string,
  x1: number,
  y1: number,
  x2: number,
  y2: number,
): [number, string | number][] => [
  [0, 'LINE'],
  [8, layer],
  [10, x1],
  [20, y1],
  [30, 0],
  [11, x2],
  [21, y2],
  [31, 0],
];

/**
 * A small drawing for the third wave (M45): a 100 by 60 rectangle of four lines on layer 0, a line on layer PARTI
 * (red) and one on layer 0 below it for the properties and the draw order, and a block TAG with a line and an
 * attribute definition (the editor reads those and never makes them).
 */
const planDxf = (): string =>
  dxfOf([
    [0, 'SECTION'],
    [2, 'HEADER'],
    [9, '$ACADVER'],
    [1, 'AC1015'],
    [9, '$INSUNITS'],
    [70, 4],
    [0, 'ENDSEC'],
    [0, 'SECTION'],
    [2, 'TABLES'],
    [0, 'TABLE'],
    [2, 'LTYPE'],
    [70, 1],
    [0, 'LTYPE'],
    [2, 'CONTINUOUS'],
    [70, 0],
    [3, 'Solid line'],
    [72, 65],
    [73, 0],
    [40, 0],
    [0, 'ENDTAB'],
    [0, 'TABLE'],
    [2, 'LAYER'],
    [70, 2],
    [0, 'LAYER'],
    [2, '0'],
    [70, 0],
    [62, 7],
    [6, 'CONTINUOUS'],
    [0, 'LAYER'],
    [2, 'PARTI'],
    [70, 0],
    [62, 1],
    [6, 'CONTINUOUS'],
    [0, 'ENDTAB'],
    [0, 'TABLE'],
    [2, 'BLOCK_RECORD'],
    [5, '1'],
    [100, 'AcDbSymbolTable'],
    [70, 2],
    [0, 'BLOCK_RECORD'],
    [5, 'A'],
    [100, 'AcDbSymbolTableRecord'],
    [100, 'AcDbBlockTableRecord'],
    [2, '*Model_Space'],
    [0, 'BLOCK_RECORD'],
    [5, 'B'],
    [100, 'AcDbSymbolTableRecord'],
    [100, 'AcDbBlockTableRecord'],
    [2, 'TAG'],
    [0, 'ENDTAB'],
    [0, 'ENDSEC'],
    [0, 'SECTION'],
    [2, 'BLOCKS'],
    [0, 'BLOCK'],
    [5, 'C'],
    [330, 'B'],
    [8, '0'],
    [2, 'TAG'],
    [70, 2],
    [10, 0],
    [20, 0],
    [30, 0],
    [3, 'TAG'],
    ...line('0', 0, 0, 5, 0),
    [0, 'ATTDEF'],
    [100, 'AcDbEntity'],
    [8, '0'],
    [100, 'AcDbText'],
    [10, 1],
    [20, 1],
    [30, 0],
    [40, 2],
    [1, 'DEFAULT'],
    [100, 'AcDbAttributeDefinition'],
    [3, 'Name?'],
    [2, 'NAME'],
    [70, 0],
    [0, 'ENDBLK'],
    [8, '0'],
    [0, 'ENDSEC'],
    [0, 'SECTION'],
    [2, 'ENTITIES'],
    ...line('PARTI', 0, -50, 100, -50),
    ...line('0', 0, 0, 100, 0),
    ...line('0', 100, 0, 100, 60),
    ...line('0', 100, 60, 0, 60),
    ...line('0', 0, 60, 0, 0),
    ...line('0', 0, -70, 100, -70),
    [0, 'ENDSEC'],
    [0, 'EOF'],
  ]);

/** The last entity of the ENTITIES section of a DXF, as text (its layer is in it). */
function lastEntity(dxf: string): string {
  const start = dxf.search(/^ENTITIES\r?$/m);
  const end = dxf.indexOf('ENDSEC', start);
  const parts = dxf.slice(start, end).split(/^\s*0\r?\n(?=[A-Z])/m);
  return parts[parts.length - 1] ?? '';
}

/** How many lines of the DXF are exactly this text: the layer of each entity, a name. */
const linesOf = (dxf: string, text: string): number =>
  dxf.split(/\r?\n/).filter((l) => l === text).length;

/** Opens a drawing seeded in the vault from the explorer, with its command line ready. */
async function openSeededDrawing(page: Page, name: string, content: string) {
  // the toolbar of the editor has several rows and the log grows under the canvas: a taller window keeps the
  // whole drawing in view, so the pixels the clicks are calibrated on stay on the canvas
  await page.setViewportSize({ width: 1440, height: 1000 });
  await openVault(page, { 'Readme.md': '# Readme\n', [name]: content });
  // the explorer shows a drawing without its extension (ADR-0063)
  await page.locator('.tree .node', { hasText: name.replace(/\.dxf$/, '') }).click();
  const view = page.getByTestId('cad-view');
  await expect(view).toBeVisible({ timeout: 60_000 });
  await expect(view.getByRole('alert')).toHaveCount(0);
  const command = view.getByLabel('Command line');
  await command.click();
  const send = async (...inputs: string[]): Promise<void> => {
    for (const input of inputs) {
      await command.fill(input);
      await command.press('Enter');
    }
  };
  return { view, command, send };
}

/** Drags a window (left to right: what it encloses) over a rectangle of the drawing, in drawing units. */
async function dragWindow(
  page: Page,
  view: Locator,
  a: { x: number; y: number },
  b: { x: number; y: number },
): Promise<void> {
  const map = await drawingPixels(page, view);
  const from = map(a.x, a.y);
  const to = map(b.x, b.y);
  await page.mouse.move(from.x, from.y);
  await page.mouse.down();
  await page.mouse.move(to.x, to.y, { steps: 6 });
  await page.mouse.up();
}

test('a drawing gets a hatch, a dimension, a copy of properties and a draw order, and keeps them (M45)', async ({
  page,
}) => {
  const external = watchNetwork(page);
  const file = 'Plan.dxf';
  const { view, send } = await openSeededDrawing(page, file, planDxf());
  const props = view.getByTestId('cad-properties');
  await send('ZE');
  await viewSettled(view);

  // DRAWORDER: the red line goes in front of everything (the last entity of the file is the one below it now)
  expect(lastEntity(await readVaultFile(page, file))).not.toContain('PARTI');
  await clickDrawing(page, view, 50, -50);
  await expect(props).toContainText('LINE');
  await send('DR', 'F');
  await expect
    .poll(async () => lastEntity(await readVaultFile(page, file)).includes('PARTI'), {
      timeout: 20_000,
    })
    .toBe(true);

  // HATCH from a point inside the rectangle: the engine finds the closed area
  await send('H');
  await expect(view.getByTestId('cad-hatch')).toBeVisible();
  await send('50,30', '');
  await expect
    .poll(async () => countOf(await readVaultFile(page, file), 'HATCH'), { timeout: 20_000 })
    .toBe(1);
  await expect(view.getByTestId('cad-hatch')).toHaveCount(0);

  // a linear dimension of the bottom side, with its line below it
  await send('DLI', '0,0', '100,0', '50,-20');
  await expect
    .poll(async () => countOf(await readVaultFile(page, file), 'DIMENSION'), { timeout: 20_000 })
    .toBe(1);

  // MATCHPROP: the line below takes the layer of the red one
  const onRed = linesOf(await readVaultFile(page, file), 'PARTI');
  await send('MA');
  await clickDrawing(page, view, 50, -50);
  await expect(
    view.getByText('MATCHPROP: select the object to change (Enter to finish)'),
  ).toBeVisible();
  await clickDrawing(page, view, 50, -70);
  await expect
    .poll(async () => linesOf(await readVaultFile(page, file), 'PARTI'), { timeout: 20_000 })
    .toBe(onRed + 1);
  await send('');

  await reopen(page, 'Plan');
  const again = page.getByTestId('cad-view');
  await expect(again).toBeVisible();
  await expect(again.getByRole('alert')).toHaveCount(0);
  const dxf = await readVaultFile(page, file);
  expect(countOf(dxf, 'HATCH')).toBe(1);
  expect(countOf(dxf, 'DIMENSION')).toBe(1);
  // the engine reads them back: the line that took the layer of the red one has it still
  await again.getByLabel('Command line').click();
  await again.getByLabel('Command line').fill('ZE');
  await again.getByLabel('Command line').press('Enter');
  await viewSettled(again);
  await clickDrawing(page, again, 50, -70);
  await expect(again.getByTestId('cad-properties')).toContainText('PARTI');
  expect(external).toEqual([]);
});

test('a drawing gets a block made and inserted, an attribute filled in and a polar array, and keeps them (M45)', async ({
  page,
}) => {
  const external = watchNetwork(page);
  const file = 'Plan.dxf';
  const { view, send } = await openSeededDrawing(page, file, planDxf());
  const props = view.getByTestId('cad-properties');

  // INSERT a block with an attribute: its value is asked at the command line
  await send('I', 'tag', '120,10');
  await expect(view.getByText('Attribute Name? <DEFAULT>')).toBeVisible();
  await send('Bob');
  await expect
    .poll(
      async () => {
        const dxf = await readVaultFile(page, file);
        return countOf(dxf, 'ATTRIB') === 1 && linesOf(dxf, 'Bob') === 1;
      },
      { timeout: 20_000 },
    )
    .toBe(true);

  // BLOCK from the rectangle: the four lines become one insert of the new block
  await send('ZE');
  await viewSettled(view);
  await dragWindow(page, view, { x: -5, y: -5 }, { x: 105, y: 65 });
  await expect(props).toContainText(/\d+ objects selected/);
  await send('B', '0,0', 'Frame');
  await expect
    .poll(
      async () => {
        const dxf = await readVaultFile(page, file);
        return linesOf(dxf, 'Frame') >= 2 && countOf(dxf, 'INSERT') === 2;
      },
      { timeout: 20_000 },
    )
    .toBe(true);

  // the palette lists both blocks; INSERT Frame again from the command line
  await view.getByRole('button', { name: 'Blocks' }).click();
  const palette = view.getByTestId('cad-blocks');
  await expect(palette).toContainText('Frame');
  await expect(palette).toContainText('TAG');
  await send('I', 'Frame', '200,0');
  await expect
    .poll(async () => countOf(await readVaultFile(page, file), 'INSERT'), { timeout: 20_000 })
    .toBe(3);

  // ARRAYPOLAR of the first Frame: four items around the middle of the rectangle
  await send('ZE');
  await viewSettled(view);
  await dragWindow(page, view, { x: -5, y: -5 }, { x: 105, y: 65 });
  await expect(props).toContainText('INSERT');
  await send('ARRAYPOLAR', '50,30', '4', '');
  await expect
    .poll(async () => countOf(await readVaultFile(page, file), 'INSERT'), { timeout: 20_000 })
    .toBe(6);

  await reopen(page, 'Plan');
  const again = page.getByTestId('cad-view');
  await expect(again).toBeVisible();
  await expect(again.getByRole('alert')).toHaveCount(0);
  await again.getByRole('button', { name: 'Blocks' }).click();
  await expect(again.getByTestId('cad-blocks')).toContainText('Frame');
  const dxf = await readVaultFile(page, file);
  expect(countOf(dxf, 'INSERT')).toBe(6);
  expect(linesOf(dxf, 'Bob')).toBe(1);
  expect(external).toEqual([]);
});

test('a slide deck is searched and replaced, and a shape copied and pasted (ADR-0080)', async ({
  page,
}) => {
  await openVault(page, { 'Readme.md': '# Readme\n' });
  await palette(page, 'New slide deck');
  const view = page.getByTestId('deck-view');
  await expect(view).toBeVisible({ timeout: 60_000 });
  const stage = view.getByTestId('deck-stage');
  const before = (await vaultBinaries(page))['Untitled slide deck.pptx'] ?? '';
  await view.getByRole('button', { name: 'Add a text box' }).click();
  await view.getByLabel('Edit the text of the shape').fill(SLIDE_TEXT);
  await page.keyboard.press('Escape');
  const boxes = stage.locator('.pp-textbox');
  await expect(boxes.last()).toContainText(SLIDE_TEXT);

  // copy and paste with the keys of the slide: the shape is there twice
  await stage.click({ position: { x: 2, y: 2 } });
  await boxes.last().click();
  const count = await boxes.count();
  await page.keyboard.press('ControlOrMeta+c');
  await page.keyboard.press('ControlOrMeta+v');
  await expect(boxes).toHaveCount(count + 1);

  // find and replace across the deck: every "Quarterly" becomes "Annual", one step
  await page.keyboard.press('ControlOrMeta+Alt+f');
  const find = view.getByRole('search');
  await find.getByLabel('Find', { exact: true }).fill('Quarterly');
  await expect(find.getByText('2 matches')).toBeVisible();
  await find.getByLabel('Replace with').fill('Annual');
  await find.getByRole('button', { name: 'Replace all' }).click();
  await find.getByLabel('Close find').click();
  await expect(stage.locator('.pp-textbox').first()).toContainText('Annual review');
  await savedBytes(page, 'Untitled slide deck.pptx', before);

  await reopen(page, 'Untitled slide deck');
  await expect(page.getByTestId('deck-view').getByTestId('deck-stage')).toContainText(
    'Annual review',
    {
      timeout: 30_000,
    },
  );
});

test('a slide is cut and pasted back in its own deck, and keeps its id and its content (ADR-0080)', async ({
  page,
}) => {
  await openVault(page, { 'Readme.md': '# Readme\n' });
  await palette(page, 'New slide deck');
  const view = page.getByTestId('deck-view');
  await expect(view).toBeVisible({ timeout: 60_000 });
  const thumbs = view.getByTestId('deck-thumb');
  await expect(thumbs.first()).toBeVisible();
  const slides = await thumbs.count();
  const path = 'Untitled slide deck.pptx';
  const before = (await vaultBinaries(page))[path] ?? '';
  await view.getByRole('button', { name: 'New slide after the current one' }).click();
  await expect(thumbs).toHaveCount(slides + 1);
  await view.getByRole('button', { name: 'Add a text box' }).click();
  await view.getByLabel('Edit the text of the shape').fill('Moved slide');
  await page.keyboard.press('Escape');
  const saved = await savedBytes(page, path, before);

  // cut: the slide is gone from the file once the autosave has run
  await thumbs.last().click();
  await page.keyboard.press('ControlOrMeta+x');
  await expect(thumbs).toHaveCount(slides);
  const cut = await savedBytes(page, path, saved);

  // paste it back from the first slide: the core restores it, text included
  await thumbs.first().click();
  await page.keyboard.press('ControlOrMeta+v');
  await expect(thumbs).toHaveCount(slides + 1);
  await expect(view.getByTestId('deck-stage')).toContainText('Moved slide');
  await savedBytes(page, path, cut);

  await reopen(page, 'Untitled slide deck');
  const again = page.getByTestId('deck-view');
  await expect(again.getByTestId('deck-thumb')).toHaveCount(slides + 1, { timeout: 30_000 });
  await again.getByTestId('deck-thumb').nth(1).click();
  await expect(again.getByTestId('deck-stage')).toContainText('Moved slide');
});

test('a drawing is created, gets a line from the command line, saves and is found again', async ({
  page,
}) => {
  const external = watchNetwork(page);
  await openVault(page, { 'Readme.md': '# Readme\n' });
  await palette(page, 'New technical drawing');
  const view = page.getByTestId('cad-view');
  await expect(view).toBeVisible({ timeout: 60_000 });
  expect(await readVaultFile(page, 'Untitled drawing.dxf')).not.toMatch(LINE);

  const command = view.getByLabel('Command line');
  await command.click();
  for (const input of ['L', '0,0', '100,50', '']) {
    await command.fill(input);
    await command.press('Enter');
  }
  await expect
    .poll(() => readVaultFile(page, 'Untitled drawing.dxf'), { timeout: 20_000 })
    .toMatch(LINE);

  await reopen(page, 'Untitled drawing');
  await expect(page.getByTestId('cad-view')).toBeVisible();
  const again = page.getByTestId('cad-view');
  await expect(again.getByRole('alert')).toHaveCount(0);
  // The editor shows the entity: a window around the whole drawing selects it and the properties name it.
  const canvas = again.locator('canvas.cad-over');
  await expect(canvas).toBeVisible();
  const box = await canvas.boundingBox();
  if (!box) throw new Error('the drawing canvas has no box');
  // Right to left is a crossing window: it takes what it touches.
  await page.mouse.move(box.x + box.width - 4, box.y + box.height - 4);
  await page.mouse.down();
  await page.mouse.move(box.x + 4, box.y + 4, { steps: 5 });
  await page.mouse.up();
  await expect(again.getByTestId('cad-properties')).toContainText('LINE');
  // Opening again does not lose the line.
  expect(await readVaultFile(page, 'Untitled drawing.dxf')).toMatch(LINE);
  expect(external).toEqual([]);
});

/** A new slide deck in a tab, with its view and the bytes of the file as created. */
async function newDeck(page: Page): Promise<{ view: Locator; before: string }> {
  await openVault(page, { 'Readme.md': '# Readme\n' });
  await palette(page, 'New slide deck');
  const view = page.getByTestId('deck-view');
  await expect(view).toBeVisible({ timeout: 60_000 });
  await expect(view.getByTestId('deck-thumb').first()).toBeVisible();
  return { view, before: (await vaultBinaries(page))['Untitled slide deck.pptx'] ?? '' };
}

test('a slide deck gets a comment on a shape with a reply, resolved, and keeps the thread (M45)', async ({
  page,
}) => {
  const external = watchNetwork(page);
  const { view, before } = await newDeck(page);
  const stage = view.getByTestId('deck-stage');

  await view.getByRole('button', { name: 'Add a text box' }).click();
  await view.getByLabel('Edit the text of the shape').fill(SLIDE_TEXT);
  await page.keyboard.press('Escape');
  await expect(stage.locator('.pp-textbox').last()).toContainText(SLIDE_TEXT);

  await view.getByRole('button', { name: 'Show or hide the comments' }).click();
  const pane = view.getByTestId('deck-comments-pane');
  await pane.getByRole('button', { name: 'New comment' }).click();
  await pane.getByRole('textbox', { name: 'New comment' }).fill('Is this the right title?');
  await pane.getByRole('button', { name: 'Comment', exact: true }).click();
  await answerAuthor(page, 'Ada Lovelace');
  await expect(pane.getByTestId('office-comment-thread')).toContainText('Is this the right title?');
  await expect(view.getByTestId('deck-comment-pin')).toHaveCount(1);

  await pane.getByRole('button', { name: 'Reply', exact: true }).click();
  await pane.getByRole('textbox', { name: 'Reply' }).fill('Yes, it is');
  await pane.getByRole('button', { name: 'Reply', exact: true }).last().click();
  await expect(pane).toContainText('Yes, it is');
  await pane.getByRole('button', { name: 'Resolve' }).click();
  await expect(pane).toContainText('Resolved');
  await savedBytes(page, 'Untitled slide deck.pptx', before);
  await expect(view.getByText('Saved', { exact: true })).toBeVisible({ timeout: 20_000 });

  await reopen(page, 'Untitled slide deck');
  const again = page.getByTestId('deck-view');
  await expect(again.getByTestId('deck-thumb').first()).toBeVisible({ timeout: 30_000 });
  await again.getByRole('button', { name: 'Show or hide the comments' }).click();
  const thread = again.getByTestId('deck-comments-pane').getByTestId('office-comment-thread');
  await expect(thread).toContainText('Is this the right title?', { timeout: 30_000 });
  await expect(thread).toContainText('Ada Lovelace');
  await expect(thread).toContainText('Yes, it is');
  await expect(thread).toContainText('Resolved');
  await expect(again.getByTestId('deck-comment-pin')).toHaveCount(1);
  expect(external).toEqual([]);
});

test('a slide deck gets a theme applied, with its colors and fonts, and keeps it (M45)', async ({
  page,
}) => {
  const external = watchNetwork(page);
  const { view, before } = await newDeck(page);
  await view.getByRole('button', { name: 'Design' }).click();
  const pane = view.getByTestId('deck-design-pane');
  const aurora = pane.getByRole('button', { name: 'Apply the theme Aurora' });
  await expect(aurora).toBeVisible({ timeout: 30_000 });
  await expect(pane.getByText('Georgia / Verdana')).toBeVisible();
  await aurora.click();
  await expect(aurora).toHaveAttribute('aria-pressed', 'true', { timeout: 30_000 });
  await expect(pane.getByRole('combobox', { name: 'Heading font' })).toHaveValue('Georgia');
  await expect(pane.getByRole('combobox', { name: 'Body font' })).toHaveValue('Verdana');
  await savedBytes(page, 'Untitled slide deck.pptx', before);

  // a color of the scheme of its own on top of the theme
  await pane.getByRole('combobox', { name: 'Body font' }).selectOption('Trebuchet MS');
  await expect(pane.getByRole('combobox', { name: 'Body font' })).toHaveValue('Trebuchet MS');
  await expect(view.getByText('Saved', { exact: true })).toBeVisible({ timeout: 20_000 });

  await reopen(page, 'Untitled slide deck');
  const again = page.getByTestId('deck-view');
  await expect(again.getByTestId('deck-thumb').first()).toBeVisible({ timeout: 30_000 });
  await again.getByRole('button', { name: 'Design' }).click();
  const reopened = again.getByTestId('deck-design-pane');
  await expect(reopened.getByRole('combobox', { name: 'Heading font' })).toHaveValue('Georgia', {
    timeout: 30_000,
  });
  await expect(reopened.getByRole('combobox', { name: 'Body font' })).toHaveValue('Trebuchet MS');
  expect(external).toEqual([]);
});

test('a slide deck gets text typed in the cells of a table, and keeps it (M45)', async ({
  page,
}) => {
  const external = watchNetwork(page);
  const { view, before } = await newDeck(page);
  const stage = view.getByTestId('deck-stage');
  await view.getByRole('button', { name: 'Insert a table' }).click();
  await expect(stage.locator('td[data-r]')).not.toHaveCount(0);
  await stage.locator('td[data-r="0"][data-c="0"]').dblclick();
  const box = view.getByLabel('Edit the text of the shape');
  await box.fill('Revenue');
  await view.getByRole('button', { name: 'Bold' }).click();
  await page.keyboard.press('Tab');
  await view.getByLabel('Edit the text of the shape').fill('Q1');
  await page.keyboard.press('Escape');
  await expect(stage.locator('td[data-r="0"][data-c="1"]')).toContainText('Q1');
  await savedBytes(page, 'Untitled slide deck.pptx', before);
  await expect(view.getByText('Saved', { exact: true })).toBeVisible({ timeout: 20_000 });

  await reopen(page, 'Untitled slide deck');
  const again = page.getByTestId('deck-stage');
  await expect(again.locator('td[data-r="0"][data-c="0"]')).toContainText('Revenue', {
    timeout: 30_000,
  });
  await expect(again.locator('td[data-r="0"][data-c="0"] span').first()).toHaveCSS(
    'font-weight',
    '700',
  );
  await expect(again.locator('td[data-r="0"][data-c="1"]')).toContainText('Q1');
  expect(external).toEqual([]);
});

/** A silent WAV of a tenth of a second: what a browser plays without any codec of its own. */
function wav(): Buffer {
  const n = 800;
  const b = Buffer.alloc(44 + n, 0x80);
  b.write('RIFF', 0);
  b.writeUInt32LE(36 + n, 4);
  b.write('WAVEfmt ', 8);
  b.writeUInt32LE(16, 16);
  b.writeUInt16LE(1, 20); // PCM
  b.writeUInt16LE(1, 22); // mono
  b.writeUInt32LE(8000, 24);
  b.writeUInt32LE(8000, 28);
  b.writeUInt16LE(1, 32);
  b.writeUInt16LE(8, 34);
  b.write('data', 36);
  b.writeUInt32LE(n, 40);
  return b;
}

/** The first bytes of an MP4 file: what the core checks; the browser of the test may not decode H.264 at all. */
const MP4 = Buffer.concat([
  Buffer.from([0, 0, 0, 24]),
  Buffer.from('ftypmp42', 'latin1'),
  Buffer.alloc(16),
]);

test('a sound is inserted in a slide, tried, given its options, saved and found again (ADR-0086)', async ({
  page,
}) => {
  const external = watchNetwork(page);
  const { view, before } = await newDeck(page);
  await view
    .getByTestId('deck-audio-input')
    .setInputFiles({ name: 'beep.wav', mimeType: 'audio/wav', buffer: wav() });
  const stage = view.getByTestId('deck-stage');
  await expect(stage.getByRole('img', { name: 'beep.wav' })).toBeVisible();

  // the pane of the format has the playback: the sound can be tried there, and its options set
  await view.getByRole('button', { name: 'Format pane' }).click();
  const pane = view.getByTestId('deck-format-pane');
  await expect(pane.getByTestId('deck-media-audio')).toBeAttached({ timeout: 30_000 });
  await pane.getByRole('combobox', { name: 'Start' }).selectOption('auto');
  await pane.getByRole('checkbox', { name: 'Repeat until stopped' }).check();
  await pane.getByRole('slider', { name: 'Volume (%)' }).fill('30');
  const bytes = await savedBytes(page, 'Untitled slide deck.pptx', before);
  // the file of the sound is in the package
  expect(Buffer.from(bytes, 'base64').includes('.wav')).toBe(true);
  await expect(view.getByText('Saved', { exact: true })).toBeVisible({ timeout: 20_000 });

  await reopen(page, 'Untitled slide deck');
  const again = page.getByTestId('deck-view');
  await expect(again.getByTestId('deck-thumb').first()).toBeVisible({ timeout: 30_000 });
  const media = again.getByTestId('deck-stage').getByRole('img', { name: 'beep.wav' });
  await expect(media).toBeVisible({ timeout: 30_000 });
  await media.click({ force: true });
  await again.getByRole('button', { name: 'Format pane' }).click();
  const reopened = again.getByTestId('deck-format-pane');
  await expect(reopened.getByRole('combobox', { name: 'Start' })).toHaveValue('auto');
  await expect(reopened.getByRole('checkbox', { name: 'Repeat until stopped' })).toBeChecked();
  await expect(reopened.getByRole('slider', { name: 'Volume (%)' })).toHaveValue('30');
  // read back through the core, the sound is played by an <audio> element
  await expect(reopened.getByTestId('deck-media-audio')).toBeAttached({ timeout: 30_000 });

  // in the presentation the slide has the player of the sound (the start follows the file)
  await palette(page, 'Present from the first slide');
  const show = page.getByTestId('deck-show');
  await expect(show.getByTestId('deck-media-audio')).toBeAttached({ timeout: 30_000 });
  await expect(show.getByRole('button', { name: /^(Play|Pause)$/ })).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(show).toHaveCount(0);
  expect(external).toEqual([]);
});

test('a video is inserted in a slide and kept in the file with its options, and a format the browser cannot play is said (ADR-0086)', async ({
  page,
}) => {
  const external = watchNetwork(page);
  const { view, before } = await newDeck(page);
  await view
    .getByTestId('deck-video-input')
    .setInputFiles({ name: 'clip.mp4', mimeType: 'video/mp4', buffer: MP4 });
  const stage = view.getByTestId('deck-stage');
  await expect(stage.getByRole('img', { name: 'clip.mp4' })).toBeVisible();
  const bytes = await savedBytes(page, 'Untitled slide deck.pptx', before);
  expect(Buffer.from(bytes, 'base64').includes('.mp4')).toBe(true);
  await expect(view.getByText('Saved', { exact: true })).toBeVisible({ timeout: 20_000 });

  await reopen(page, 'Untitled slide deck');
  const again = page.getByTestId('deck-view');
  const media = again.getByTestId('deck-stage').getByRole('img', { name: 'clip.mp4' });
  await expect(media).toBeVisible({ timeout: 30_000 });
  await media.click({ force: true });
  await again.getByRole('button', { name: 'Format pane' }).click();
  const pane = again.getByTestId('deck-format-pane');
  await expect(pane.getByRole('combobox', { name: 'Start' })).toHaveValue('click');
  // not a real video: whatever the browser does with it, it says so instead of playing it
  await expect(pane.getByTestId('deck-media')).toBeVisible({ timeout: 30_000 });
  await expect(pane.getByRole('status')).toContainText(/not playable|cannot be read/, {
    timeout: 30_000,
  });
  expect(external).toEqual([]);
});

test('a layout is duplicated, renamed and given a new placeholder in the master view, assigned to a slide, and kept (ADR-0087)', async ({
  page,
}) => {
  const external = watchNetwork(page);
  const { view, before } = await newDeck(page);
  await view.getByTestId('deck-master-button').click();
  const master = view.getByTestId('deck-master-view');
  await expect(master).toBeVisible();
  const items = master.getByTestId('deck-master-item');
  const count = await items.count();
  expect(count).toBeGreaterThanOrEqual(2);

  await master.getByTestId('deck-layout-duplicate').click();
  await expect(items).toHaveCount(count + 1);
  const name = master.getByTestId('deck-layout-name');
  await name.fill('Wide agenda');
  await name.press('Enter');
  await expect(items.filter({ hasText: 'Wide agenda' })).toHaveCount(1);
  await master
    .getByRole('combobox', { name: 'Insert a placeholder' })
    .selectOption({ label: 'Content' });
  await expect(master.getByTestId('deck-stage')).toContainText('Click to add content');
  await savedBytes(page, 'Untitled slide deck.pptx', before);
  await expect(view.getByText('Saved', { exact: true })).toBeVisible({ timeout: 20_000 });

  // back to the slides: the first slide takes the new layout, which gives it the new empty placeholder
  await master.getByTestId('deck-master-close').click();
  await expect(master).toHaveCount(0);
  await view.getByRole('button', { name: 'Format pane' }).click();
  const pane = view.getByTestId('deck-format-pane');
  await pane.getByRole('button', { name: 'Wide agenda' }).click();
  await expect(pane.getByRole('button', { name: 'Wide agenda' })).toHaveAttribute(
    'aria-pressed',
    'true',
  );
  await expect(view.getByText('Saved', { exact: true })).toBeVisible({ timeout: 20_000 });

  await reopen(page, 'Untitled slide deck');
  const again = page.getByTestId('deck-view');
  await expect(again.getByTestId('deck-thumb').first()).toBeVisible({ timeout: 30_000 });
  await again.getByRole('button', { name: 'Format pane' }).click();
  const reopened = again.getByTestId('deck-format-pane');
  // the slide uses the layout the core made, under its name
  await expect(reopened.getByRole('button', { name: 'Wide agenda' })).toHaveAttribute(
    'aria-pressed',
    'true',
    { timeout: 30_000 },
  );
  // and the layout has its placeholder
  await again.getByTestId('deck-master-button').click();
  const view2 = again.getByTestId('deck-master-view');
  await view2.getByTestId('deck-master-item').filter({ hasText: 'Wide agenda' }).click();
  await expect(view2.getByTestId('deck-stage')).toContainText('Click to add content');
  expect(external).toEqual([]);
});

/** The groups of the first LINE of a DXF: x1 y1 x2 y2 (codes 10, 20, 11, 21). */
function lineEnds(dxf: string): { x1: number; y1: number; x2: number; y2: number } {
  const t = dxf.split(/\r?\n/);
  const at = t.findIndex((v, i) => v === 'LINE' && t[i - 1]?.trim() === '0');
  if (at < 0) throw new Error('no LINE in the drawing');
  const g: Record<string, number> = {};
  for (let i = at + 1; i + 1 < t.length && t[i]?.trim() !== '0'; i += 2)
    g[t[i]!.trim()] = Number(t[i + 1]);
  return { x1: g['10'] ?? NaN, y1: g['20'] ?? NaN, x2: g['11'] ?? NaN, y2: g['21'] ?? NaN };
}

/** Where a point of the sheet is on the screen, for the fit of a 420 x 297 sheet in the canvas of the layout. */
async function sheetPixel(view: Locator, x: number, y: number): Promise<{ x: number; y: number }> {
  const box = await view.getByTestId('cad-layout-stage').locator('canvas').boundingBox();
  if (!box) throw new Error('the layout canvas has no box');
  const ppu = Math.min((box.width * 0.9) / 420, (box.height * 0.9) / 297);
  return {
    x: box.x + box.width / 2 + (x - 210) * ppu,
    y: box.y + box.height / 2 - (y - 148.5) * ppu,
  };
}

/**
 * Keeps the print layer on the page (the dialog of the system is not there: print does nothing) and answers the
 * size of the sheet in the layer and the pages it prints, from the PDF of Chromium with the page size of the CSS.
 */
async function keepPrintLayer(page: Page): Promise<void> {
  await page.evaluate(() => {
    window.print = () => undefined;
  });
}

async function pdfPageMM(page: Page): Promise<{ w: number; h: number } | null> {
  try {
    const pdf = (await page.pdf({ preferCSSPageSize: true })).toString('latin1');
    const m = /\/MediaBox\s*\[\s*0\s+0\s+([\d.]+)\s+([\d.]+)\s*\]/.exec(pdf);
    if (!m) return null;
    const mm = (pt: string): number => (Number(pt) * 25.4) / 72;
    return { w: mm(m[1]!), h: mm(m[2]!) };
  } catch {
    // a browser that cannot print to PDF (not headless Chromium): the layer's own size is still checked
    return null;
  }
}

test('a drawing gets a layout with a viewport at 1:50 and a layer frozen in it, plots it, and keeps them (ADR-0084)', async ({
  page,
}) => {
  const external = watchNetwork(page);
  await openVault(page, { 'Readme.md': '# Readme\n' });
  await palette(page, 'New technical drawing');
  const view = page.getByTestId('cad-view');
  await expect(view).toBeVisible({ timeout: 60_000 });
  const command = view.getByLabel('Command line');
  await command.click();
  const send = async (...inputs: string[]): Promise<void> => {
    for (const input of inputs) {
      await command.fill(input);
      await command.press('Enter');
    }
  };
  const file = 'Untitled drawing.dxf';
  // a room of 4 by 3 metres, and a layer of furniture with a circle on it
  await send('REC', '0,0', '4000,3000');
  await view.getByRole('button', { name: 'New layer' }).click();
  const name = view.getByLabel('Layer name');
  await name.fill('Furniture');
  await name.press('Enter');
  const layers = view.getByTestId('cad-layers');
  await layers.getByRole('button', { name: 'Furniture', exact: true }).dblclick();
  await send('C', '2000,1500', '500');

  // a new drawing has a layout (Layout1): the new one is Layout2, A3. A viewport of 250 by 170 millimetres of paper at 1:50
  await view.getByRole('button', { name: 'New layout' }).click();
  await expect(view.getByRole('tab', { name: 'Layout2' })).toHaveAttribute('aria-selected', 'true');
  await expect(view.getByTestId('cad-layout-stage')).toBeVisible();
  await send('MV', '20,20', '270,190');
  const panel = view.getByTestId('cad-viewport');
  await expect(panel).toBeVisible();
  const scale = panel.getByRole('combobox', { name: 'Scale' });
  await scale.selectOption('1:50');
  await expect(scale).toHaveValue('1:50');
  // the furniture is frozen in this viewport alone
  // a controlled box: it follows the answer of the engine, a moment after the click
  await layers.getByRole('checkbox', { name: 'Show layer Furniture in this viewport' }).click();
  await expect(
    layers.getByRole('checkbox', { name: 'Show layer Furniture in this viewport' }),
  ).not.toBeChecked();
  await expect
    .poll(
      async () => {
        const dxf = await readVaultFile(page, file);
        return ['VIEWPORT', 'Layout1', 'Layout2', 'Furniture'].every((w) => dxf.includes(w));
      },
      { timeout: 20_000 },
    )
    .toBe(true);

  // the page setup and the plot from the layout: the print layer holds a page of the sheet, A3 in millimetres
  await keepPrintLayer(page);
  await view.getByRole('button', { name: 'Page setup and plot…' }).click();
  const dialog = page.getByTestId('cad-plot');
  await expect(dialog.getByRole('combobox', { name: 'Paper', exact: true })).toHaveValue('A3');
  await dialog.getByRole('button', { name: 'Plot…' }).click();
  const svg = page.locator('#clarae-print .cad-print svg');
  await expect(svg).toHaveAttribute('width', '420mm', { timeout: 20_000 });
  await expect(svg).toHaveAttribute('height', '297mm');
  await expect
    .poll(() =>
      page.evaluate(() => document.getElementById('clarae-print-style')?.textContent ?? ''),
    )
    .toContain('@page { size: 420mm 297mm; margin: 0; }');
  const sheet = await pdfPageMM(page);
  if (sheet) {
    expect(sheet.w).toBeCloseTo(420, 0);
    expect(sheet.h).toBeCloseTo(297, 0);
  }
  await page.evaluate(() => document.getElementById('clarae-print')?.remove());

  await reopen(page, 'Untitled drawing');
  const again = page.getByTestId('cad-view');
  await expect(again).toBeVisible();
  await expect(again.getByRole('alert')).toHaveCount(0);
  await again.getByRole('tab', { name: 'Layout2' }).click();
  await expect(again.getByTestId('cad-layout-stage')).toBeVisible();
  // a click inside the viewport selects it: its scale and its frozen layer are those that were saved
  await page.waitForTimeout(500);
  const at = await sheetPixel(again, 145, 105);
  await page.mouse.click(at.x, at.y);
  const saved = again.getByTestId('cad-viewport');
  await expect(saved).toBeVisible();
  await expect(saved.getByRole('combobox', { name: 'Scale' })).toHaveValue('1:50');
  await expect(
    again
      .getByTestId('cad-layers')
      .getByRole('checkbox', { name: 'Show layer Furniture in this viewport' }),
  ).not.toBeChecked();
  expect(external).toEqual([]);
});

test('a drawing plotted at scale 1:1 has a square of 100 millimetres that is 100 millimetres on the page (ADR-0084)', async ({
  page,
}) => {
  const external = watchNetwork(page);
  await openVault(page, { 'Readme.md': '# Readme\n' });
  await palette(page, 'New technical drawing');
  const view = page.getByTestId('cad-view');
  await expect(view).toBeVisible({ timeout: 60_000 });
  const command = view.getByLabel('Command line');
  await command.click();
  for (const input of ['REC', '0,0', '100,100']) {
    await command.fill(input);
    await command.press('Enter');
  }
  await keepPrintLayer(page);
  await page.keyboard.press('ControlOrMeta+Alt+p');
  const dialog = page.getByTestId('cad-plot');
  await expect(dialog).toBeVisible();
  await expect(dialog.getByRole('combobox', { name: 'Paper', exact: true })).toHaveValue('A4');
  await dialog.getByRole('checkbox', { name: 'Fit to paper' }).uncheck();
  await dialog.getByRole('combobox', { name: 'Scale' }).selectOption('1:1');
  await dialog.getByRole('button', { name: 'Plot…' }).click();
  const svg = page.locator('#clarae-print .cad-print svg');
  await expect(svg).toHaveAttribute('width', '297mm', { timeout: 20_000 });
  await expect(svg).toHaveAttribute('height', '210mm');
  // on the printed page (print media) the strokes of the square span 100 mm of CSS: 377.95 px
  await page.emulateMedia({ media: 'print' });
  const spans = (
    await page
      .locator('#clarae-print svg [stroke]')
      .evaluateAll((els: { getBoundingClientRect(): { width: number } }[]) =>
        els.map((el) => el.getBoundingClientRect().width),
      )
  ).filter((w) => w > 0);
  await page.emulateMedia({ media: null });
  expect(spans.length).toBeGreaterThan(0);
  expect(Math.max(...spans.filter((w) => w < 1000))).toBeCloseTo((100 * 96) / 25.4, 0);
  const sheet = await pdfPageMM(page);
  if (sheet) {
    expect(sheet.w).toBeCloseTo(297, 0);
    expect(sheet.h).toBeCloseTo(210, 0);
  }
  test.info().annotations.push({
    type: 'plot',
    description: sheet
      ? `PDF page ${sheet.w.toFixed(1)} x ${sheet.h.toFixed(1)} mm; the square spans ${Math.max(...spans.filter((w) => w < 1000)).toFixed(1)} px`
      : 'no PDF in this browser: the layer was measured',
  });
  await page.evaluate(() => document.getElementById('clarae-print')?.remove());
  expect(external).toEqual([]);
});

test('a line made horizontal and 50 long keeps both when an end is dragged, and keeps them after reopening (ADR-0085)', async ({
  page,
}) => {
  const external = watchNetwork(page);
  await openVault(page, { 'Readme.md': '# Readme\n' });
  await palette(page, 'New technical drawing');
  const view = page.getByTestId('cad-view');
  await expect(view).toBeVisible({ timeout: 60_000 });
  const command = view.getByLabel('Command line');
  await command.click();
  const send = async (...inputs: string[]): Promise<void> => {
    for (const input of inputs) {
      await command.fill(input);
      await command.press('Enter');
    }
  };
  const file = 'Untitled drawing.dxf';
  await send('L', '0,0', '30,4', '');
  await expect
    .poll(async () => countOf(await readVaultFile(page, file), 'LINE'), { timeout: 20_000 })
    .toBe(1);
  await send('ZE');

  // horizontal, then a distance of 50 (Enter after the line takes its length, then the value)
  await view.getByRole('button', { name: 'Constraints' }).click();
  const panel = view.getByTestId('cad-constraints');
  await expect(panel).toBeVisible();
  await send('GCHORIZONTAL', '15,2');
  await expect(panel.getByRole('listitem')).toHaveCount(1);
  await send('DCLINEAR', '15,2', '', '50');
  await expect(panel.getByRole('listitem')).toHaveCount(2);
  await expect(
    panel.getByRole('spinbutton', { name: 'Value of the Distance constraint' }),
  ).toHaveValue('50');
  await expect(panel.getByTestId('cad-constraints-summary')).toContainText('2 constraints');
  await expect
    .poll(
      async () => {
        const l = lineEnds(await readVaultFile(page, file));
        return (
          Math.abs(l.y1 - l.y2) < 1e-6 && Math.abs(Math.hypot(l.x2 - l.x1, l.y2 - l.y1) - 50) < 1e-6
        );
      },
      { timeout: 20_000 },
    )
    .toBe(true);
  expect(await readVaultFile(page, file)).toContain('CLARAE_CONSTRAINTS');

  // the right end is dragged away and up: the solver holds it where the constraints allow it
  const before = lineEnds(await readVaultFile(page, file));
  const right =
    before.x2 > before.x1 ? { x: before.x2, y: before.y2 } : { x: before.x1, y: before.y1 };
  await send('ZE');
  await page.waitForTimeout(300);
  await clickDrawing(page, view, (before.x1 + before.x2) / 2, before.y1);
  await expect(view.getByTestId('cad-properties')).toContainText('LINE');
  await page.waitForTimeout(500);
  const at = await drawingPixels(page, view);
  const from = at(right.x, right.y);
  const to = at(right.x + 15, right.y + 12);
  await page.mouse.move(from.x, from.y);
  await page.mouse.down();
  await page.mouse.move((from.x + to.x) / 2, (from.y + to.y) / 2, { steps: 4 });
  await page.mouse.move(to.x, to.y, { steps: 4 });
  await page.mouse.up();
  await expect
    .poll(
      async () => {
        const l = lineEnds(await readVaultFile(page, file));
        return (
          Math.abs(l.y1 - l.y2) < 1e-6 &&
          Math.abs(Math.hypot(l.x2 - l.x1, l.y2 - l.y1) - 50) < 1e-6 &&
          Math.abs(l.y1 - before.y1) > 5
        );
      },
      { timeout: 20_000 },
    )
    .toBe(true);

  await reopen(page, 'Untitled drawing');
  const again = page.getByTestId('cad-view');
  await expect(again).toBeVisible();
  await expect(again.getByRole('alert')).toHaveCount(0);
  await again.getByRole('button', { name: 'Constraints' }).click();
  const list = again.getByTestId('cad-constraints');
  await expect(list.getByRole('listitem')).toHaveCount(2, { timeout: 30_000 });
  await expect(
    list.getByRole('spinbutton', { name: 'Value of the Distance constraint' }),
  ).toHaveValue('50');
  expect(external).toEqual([]);
});

test('a chart is inserted in a slide, given other data and another type, saved and found again (ADR-0081)', async ({
  page,
}) => {
  const external = watchNetwork(page);
  const { view, before } = await newDeck(page);
  await view.getByTestId('deck-chart-button').click();
  await page.getByTestId('deck-chart-kind-column').click();
  const stage = view.getByTestId('deck-stage');
  await expect(stage.locator('svg.chart-svg')).toBeVisible({ timeout: 30_000 });

  await view.getByRole('button', { name: 'Format pane' }).click();
  const section = view.getByTestId('deck-chart-section');
  await expect(section).toBeVisible({ timeout: 30_000 });
  const cell = section.getByLabel('Series 1, row 1');
  await cell.fill('9');
  await cell.blur();
  await section.getByRole('button', { name: 'Add a row' }).click();
  await section.getByLabel('Category of row 5').fill('Extra');
  await section.getByLabel('Category of row 5').blur();
  await section.getByRole('combobox', { name: 'Chart type' }).selectOption('line');
  await section.getByRole('textbox', { name: 'Title', exact: true }).fill('Sales');
  await section.getByRole('textbox', { name: 'Title', exact: true }).blur();
  const bytes = await savedBytes(page, 'Untitled slide deck.pptx', before);
  expect(Buffer.from(bytes, 'base64').includes('ppt/charts/')).toBe(true);
  await expect(view.getByText('Saved', { exact: true })).toBeVisible({ timeout: 20_000 });

  await reopen(page, 'Untitled slide deck');
  const again = page.getByTestId('deck-view');
  const chart = again.getByTestId('deck-stage').locator('svg.chart-svg');
  await expect(chart).toBeVisible({ timeout: 30_000 });
  await again.getByTestId('deck-stage').locator('.pp-chart').click({ force: true });
  await again.getByRole('button', { name: 'Format pane' }).click();
  const reopened = again.getByTestId('deck-chart-section');
  await expect(reopened.getByRole('combobox', { name: 'Chart type' })).toHaveValue('line', {
    timeout: 30_000,
  });
  await expect(reopened.getByRole('textbox', { name: 'Title', exact: true })).toHaveValue('Sales');
  await expect(reopened.getByLabel('Series 1, row 1')).toHaveValue('9');
  await expect(reopened.getByLabel('Category of row 5')).toHaveValue('Extra');
  expect(external).toEqual([]);
});
