import { test, expect } from '@playwright/test';
import { readFileSync } from 'node:fs';
import { open, render, block, paintOf, opacityOf, grabPointFor } from './helpers.js';

// ReservationForm (shows-1) issues ReserveRoom (command-1), which produces
// RoomReserved (event-1). CheckOutGuest (command-2) produces GuestCheckedOut
// (event-2) in another slice, and ConfirmationEmailReactor (auto-1) wakes
// fifteen minutes after a copy of RoomReserved, so that arrow carries a label.
// The views AvailableRoomsView (view-1), PendingConfirmationsView (view-2) and
// UnconfirmedReservationsView (view-3) read RoomReserved, the last two through
// its copies event_copy-1 and event_copy-3.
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

test.describe('the nodes around a selected node', () => {
  test('take the paint of the highlight where an arrow that stays reaches them, and dim elsewhere', async ({ page }) => {
    await open(page);
    await render(page, allPatterns);

    await openFieldEditor(page, 'event-1');

    const highlighted = ['event-1', 'event_copy-1', 'event_copy-3', 'command-1', 'view-1', 'view-2', 'view-3', 'auto-1'];
    const paints = await Promise.all(highlighted.map(async (nodeId) => {
      const { stroke, opacity } = await paintOf(block(page, nodeId));
      return { nodeId, stroke, opacity };
    }));
    expect({ paints, other: (await paintOf(block(page, 'command-2'))).opacity }).toEqual({
      paints: highlighted.map((nodeId) => ({ nodeId, stroke: 'rgb(52, 152, 219)', opacity: '1' })),
      other: '0.3',
    });
  });
});
