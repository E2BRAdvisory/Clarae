import { expect, test, openVault, readVaultFile } from './support';

const note = (fm: string) => `---\n${fm}\n---\nbody\n`;

test('"New kanban" in the ribbon creates the kanban in the folder chosen in the explorer', async ({
  page,
}) => {
  await openVault(page, {
    'Notes/Open.md': note('status: Todo'),
    'Projects/Tasks/One.md': note('status: Doing'),
  });
  const tree = page.getByRole('tree');
  // Without a chosen folder: the folder of the active document.
  await tree.getByRole('treeitem', { name: /Notes/ }).click();
  await tree.getByRole('treeitem', { name: /Open/ }).click();
  await page.getByRole('button', { name: 'New kanban' }).click();
  await expect.poll(async () => readVaultFile(page, 'Notes/Kanban.base')).toContain('type: kanban');

  // A folder clicked in the explorer wins over the active document.
  await tree.getByRole('treeitem', { name: /Projects/ }).click();
  await tree.getByRole('treeitem', { name: /Tasks/ }).click();
  await expect(tree.getByRole('treeitem', { name: /Tasks/ })).toHaveClass(/selected/);
  await page.getByRole('button', { name: 'New kanban' }).click();
  await expect
    .poll(async () => readVaultFile(page, 'Projects/Tasks/Kanban.base'))
    .toContain('type: kanban');
});

test('add a kanban from the context menu, move a card, cycle its priority and open it', async ({
  page,
}) => {
  await openVault(page, {
    'Work/Write spec.md': note('status: Todo\npriority: high\norder: 1'),
    'Work/Ship.md': note('status: Doing'),
  });
  const tree = page.getByRole('tree');
  await tree.getByRole('treeitem', { name: /Work/ }).click({ button: 'right' });
  await page.getByRole('menuitem', { name: 'Add kanban' }).click();
  await expect.poll(async () => readVaultFile(page, 'Work/Kanban.base')).toContain('type: kanban');

  const lane = (name: string) => page.getByRole('region', { name, exact: true });
  const card = (name: string) => page.getByRole('listitem', { name, exact: true });
  // The index is asynchronous: the cards come once the notes are indexed.
  await expect(lane('Doing').getByRole('listitem', { name: 'Ship' })).toBeVisible({
    timeout: 20_000,
  });
  await expect(lane('Todo').getByRole('listitem', { name: 'Write spec' })).toBeVisible();

  // Drag "Ship" to Done: status and date of the change in the note.
  const target = lane('Done').getByRole('list');
  const box = await target.boundingBox();
  const dataTransfer = await page.evaluateHandle(() => new DataTransfer());
  const src = await card('Ship').elementHandle();
  await src.dispatchEvent('dragstart', { dataTransfer });
  const point = { clientX: box!.x + 20, clientY: box!.y + 10 };
  for (const type of ['dragenter', 'dragover', 'drop'] as const)
    await target.dispatchEvent(type, { dataTransfer, ...point });
  await src.dispatchEvent('dragend', { dataTransfer });
  await expect
    .poll(async () => readVaultFile(page, 'Work/Ship.md'))
    .toMatch(
      /status: Done[\s\S]*status_changed: \d{4}-\d{2}-\d{2}|status_changed: \d{4}-\d{2}-\d{2}[\s\S]*status: Done/,
    );
  await expect(lane('Done').getByRole('listitem', { name: 'Ship' })).toBeVisible({
    timeout: 20_000,
  });

  // The chevron cycles the priority and does not open the note.
  await card('Write spec')
    .getByRole('button', { name: /Priority: High/ })
    .click();
  await expect
    .poll(async () => readVaultFile(page, 'Work/Write spec.md'))
    .toContain('priority: medium');
  await expect(page.getByRole('tab', { name: /Write spec/ })).toHaveCount(0);

  // A click on the card opens the note in a new tab.
  await expect(card('Write spec').getByRole('button', { name: /Priority: Medium/ })).toBeVisible({
    timeout: 20_000,
  });
  await card('Write spec').click({ position: { x: 120, y: 30 } });
  await expect(page.getByRole('tab', { name: /Write spec/ })).toBeVisible();
});

test('a card is titled by the H1 of its note and its slider writes the progress', async ({
  page,
}) => {
  await openVault(page, {
    'Work/spec.md': `---\nstatus: Todo\nprogress: 10\n---\n# Write the spec\nsecret body text\n`,
  });
  const tree = page.getByRole('tree');
  await tree.getByRole('treeitem', { name: /Work/ }).click({ button: 'right' });
  await page.getByRole('menuitem', { name: 'Add kanban' }).click();
  await expect.poll(async () => readVaultFile(page, 'Work/Kanban.base')).toContain('type: kanban');

  const card = page.getByRole('listitem', { name: 'Write the spec', exact: true });
  // The index is asynchronous: the card comes once the note is indexed.
  await expect(card).toBeVisible({ timeout: 20_000 });
  await expect(card.getByText('secret body text')).toHaveCount(0);

  // The keys move the slider by 5; the write follows a quiet moment, and the note keeps its body.
  const slider = card.getByRole('slider');
  await expect(slider).toHaveAttribute('aria-valuetext', '10%');
  await slider.focus();
  await slider.press('ArrowRight');
  await expect.poll(async () => readVaultFile(page, 'Work/spec.md')).toMatch(/progress: 15\b/);
  expect(await readVaultFile(page, 'Work/spec.md')).toContain('secret body text');
  await expect(page.getByRole('tab', { name: /spec/ })).toHaveCount(0);
});
