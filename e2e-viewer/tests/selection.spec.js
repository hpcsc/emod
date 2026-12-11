import { test, expect } from '@playwright/test';
import { readFileSync } from 'node:fs';
import { open, render, block, paintOf, opacityOf, grabPointFor, dropPointIn, dragBetween, emptyCanvasPoint } from './helpers.js';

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

test.describe('a click on a block', () => {
  const HIGHLIGHT = 'rgb(52, 152, 219)';
  const aroundRoomReserved = ['event-1', 'event_copy-1', 'event_copy-3', 'command-1', 'view-1', 'view-2', 'view-3', 'auto-1'];

  async function strokesOf(page, nodeIds) {
    return Promise.all(nodeIds.map(async (nodeId) => (await paintOf(block(page, nodeId))).stroke));
  }

  test('selects the node, keeps its arrows, highlights what they reach, and leaves the field editor shut', async ({ page }) => {
    await open(page);
    await render(page, allPatterns);

    await block(page, 'event-1').click();

    expect({
      strokes: await strokesOf(page, aroundRoomReserved),
      other: (await paintOf(block(page, 'command-2'))).opacity,
      produced: await opacityOf(page, 'command-1--event-1'),
      elsewhere: await opacityOf(page, 'command-2--event-2'),
    }).toEqual({
      strokes: aroundRoomReserved.map(() => HIGHLIGHT),
      other: '0.3',
      produced: '1',
      elsewhere: '0.15',
    });
    await expect(page.locator('#detail-panel')).toBeHidden();
  });

  test('moves the selection to the next block it lands on', async ({ page }) => {
    await open(page);
    await render(page, allPatterns);
    await block(page, 'event-1').click();

    await block(page, 'command-1').click();

    expect({
      strokes: await strokesOf(page, ['command-1', 'shows-1', 'event-1']),
      view: (await paintOf(block(page, 'view-3'))).opacity,
      issued: await opacityOf(page, 'shows-1--command-1'),
      read: await opacityOf(page, 'event-1--view-1'),
    }).toEqual({ strokes: [HIGHLIGHT, HIGHLIGHT, HIGHLIGHT], view: '0.3', issued: '1', read: '0.15' });
  });

  test('keeps the selection through a pan of the canvas', async ({ page }) => {
    await open(page);
    await render(page, allPatterns);
    await block(page, 'event-1').click();
    const from = await emptyCanvasPoint(page);

    await dragBetween(page, from, { x: from.x - 60, y: from.y - 40 });

    expect({
      stroke: (await paintOf(block(page, 'event-1'))).stroke,
      elsewhere: await opacityOf(page, 'command-2--event-2'),
    }).toEqual({ stroke: HIGHLIGHT, elsewhere: '0.15' });
  });

  test('leaves no block highlighted and no arrow dim once Escape clears the selection', async ({ page }) => {
    await open(page);
    await render(page, allPatterns);
    await block(page, 'command-1').click();
    const selected = (await paintOf(block(page, 'command-1'))).stroke;

    await page.keyboard.press('Escape');

    expect(selected).toBe(HIGHLIGHT);
    expect({
      stroke: (await paintOf(block(page, 'command-1'))).stroke,
      other: (await paintOf(block(page, 'command-2'))).opacity,
      elsewhere: await opacityOf(page, 'command-2--event-2'),
    }).toEqual({ stroke: expect.not.stringMatching(/^rgb\(52, 152, 219\)$/), other: '1', elsewhere: '1' });
  });

  test('that ends a drag of the block leaves no arrow dim after the drop', async ({ page }) => {
    await open(page);
    await render(page, allPatterns);
    const top = async () => (await block(page, 'command-2').locator('rect').first().boundingBox()).y;
    const before = await top();
    const from = await dropPointIn(block(page, 'command-2'));

    await dragBetween(page, from, { x: from.x, y: from.y + 30 });

    expect({
      moved: (await top()) > before,
      dims: await page.locator('#diagram-canvas').evaluate((svg) => svg.classList.contains('dims-arrows')),
      elsewhere: await opacityOf(page, 'command-1--event-1'),
    }).toEqual({ moved: true, dims: false, elsewhere: '1' });
  });
});

test.describe('a click on a copy', () => {
  test('selects the element it copies: the arrows of the original stay, and the original and what the copy reaches are highlighted', async ({ page }) => {
    await open(page);
    await render(page, allPatterns);

    await block(page, 'event_copy-3').click();

    expect({
      original: (await paintOf(block(page, 'event-1'))).stroke,
      reached: (await paintOf(block(page, 'view-3'))).stroke,
      produced: await opacityOf(page, 'command-1--event-1'),
      elsewhere: await opacityOf(page, 'command-2--event-2'),
    }).toEqual({ original: 'rgb(52, 152, 219)', reached: 'rgb(52, 152, 219)', produced: '1', elsewhere: '0.15' });
  });
});
