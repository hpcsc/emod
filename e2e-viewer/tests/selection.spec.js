import { test, expect } from '@playwright/test';
import { readFileSync } from 'node:fs';
import { open, render, block, opacityOf, grabPointFor } from './helpers.js';

// ReservationForm (shows-1) issues ReserveRoom (command-1), which produces
// RoomReserved (event-1). CheckOutGuest (command-2) produces GuestCheckedOut
// (event-2) in another slice, and ConfirmationEmailReactor (auto-1) wakes
// fifteen minutes after a copy of RoomReserved, so that arrow carries a label.
const allPatterns = readFileSync(new URL('../../examples/all_patterns.emod', import.meta.url), 'utf-8');

async function openFieldEditor(page, nodeId) {
  await block(page, nodeId).click({ button: 'right' });
  await page.locator('.ctx-menu-item[data-action="open-field-editor"]').click();
}

function labelOpacityOf(page, edgeId) {
  return page.locator('text.edge-label[data-edge-id="' + edgeId + '"]').evaluate((label) => getComputedStyle(label).opacity);
}

test.describe('the arrows around a selected node', () => {
  test('stay at full strength where they touch the node, and dim with their labels elsewhere', async ({ page }) => {
    await open(page);
    await render(page, allPatterns);

    await openFieldEditor(page, 'command-1');

    expect({
      issued: await opacityOf(page, 'shows-1--command-1'),
      produced: await opacityOf(page, 'command-1--event-1'),
      other: await opacityOf(page, 'command-2--event-2'),
      otherLabel: await labelOpacityOf(page, 'event_copy-1--auto-1'),
    }).toEqual({ issued: '1', produced: '1', other: '0.15', otherLabel: '0.15' });
  });

  test('keep the arrow under the pointer at full strength', async ({ page }) => {
    await open(page);
    await render(page, allPatterns);
    await openFieldEditor(page, 'command-1');

    await grabPointFor(page, 'command-2', 'event-2', 'source');

    expect(await opacityOf(page, 'command-2--event-2')).toBe('1');
  });
});
