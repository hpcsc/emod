import { describe, it, expect, beforeEach } from 'vitest';
import { readFileSync, readdirSync } from 'fs';
import { resolve } from 'path';
import { installSVGGeometry, installIdentityMapping } from './svg-env.js';

installSVGGeometry();

const { createStore } = await import('../static/store.js');
const { Layout } = await import('../static/layout.js');
const { Renderer } = await import('../static/renderer.js');
const { UI } = await import('../static/ui.js');
const { Interaction } = await import('../static/interaction.js');
const { DRAG_THRESHOLD } = await import('../static/config.js');
const { bus } = await import('../static/bus.js');

function at(line, column) {
  return { filename: 'shop.emod', line, column };
}

function shop() {
  return [
    { id: 'ctx1', type: 'context', label: 'Shop', position: at(6, 9) },
    { id: 'agg1', type: 'aggregate', label: 'Cart', parentId: 'ctx1', position: at(7, 13) },
    { id: 'sl1', type: 'slice', label: 'Add Item', parentId: 'agg1', position: at(8, 11) },
    { id: 'cmd1', type: 'command', label: 'AddItem', parentId: 'sl1', position: at(9, 15), description: 'Puts one item in the cart' },
    { id: 'evt1', type: 'event', label: 'ItemAdded', parentId: 'sl1', position: at(15, 13) },
    { id: 'agg2', type: 'aggregate', label: 'Order', parentId: 'ctx1', position: at(25, 13) },
    { id: 'sl2', type: 'slice', label: 'Place Order', parentId: 'agg2', position: at(26, 11) },
    { id: 'cmd2', type: 'command', label: 'PlaceOrder', parentId: 'sl2', position: at(27, 15), fields: [{ name: 'orderId', type: 'UUID' }] },
    { id: 'evt2', type: 'event', label: 'OrderPlaced', parentId: 'sl2', position: at(33, 13) },
    { id: 'copy1', type: 'event_copy', label: 'ItemAdded', parentId: 'sl2', copy_of: 'evt1' },
  ];
}

let store;

function render() {
  store.nodeById = new Map(store.nodes.map((n) => [n.id, n]));
  store.layoutPositions = Layout.computeLayout(store).positions;
  Renderer.inject(store.dom.svg, Renderer.buildSVG(store));
  Interaction.applyViewport(store);
  UI.drawAddedMarks(store);
}

function fire(target, type, opts) {
  target.dispatchEvent(new MouseEvent(type, Object.assign({ bubbles: true, cancelable: true, button: 0 }, opts)));
}

function rectBox(selector) {
  const rect = store.dom.svg.querySelector(selector);
  return {
    x: Number(rect.getAttribute('x')),
    y: Number(rect.getAttribute('y')),
    w: Number(rect.getAttribute('width')),
    h: Number(rect.getAttribute('height')),
  };
}

const drawnBox = {
  context: (id) => rectBox(`rect.ctx-header[data-ctx-id="${id}"]`),
  aggregate: (id) => rectBox(`rect.agg-row[data-agg-id="${id}"]`),
  slice: (id) => rectBox(`rect.slice-box[data-slice-id="${id}"]`),
  block: (id) => rectBox(`.diagram-node[data-node-id="${id}"] > rect`),
};

function marksReading(text) {
  return [...store.dom.svg.querySelectorAll('text')].filter((el) => el.textContent === text);
}

function inTopLeftCorner(box) {
  return function (mark) {
    const x = Number(mark.getAttribute('x'));
    const y = Number(mark.getAttribute('y'));
    return x > box.x && x < box.x + 24 && y > box.y && y < box.y + 16;
  };
}

beforeEach(() => {
  document.body.innerHTML = `
    <svg id="diagram-canvas"></svg>
    <div id="tooltip" style="display:none"></div>
    <div id="detail-panel" style="display:none"><div id="dp-content"></div></div>
  `;
  store = createStore();
  store.dom.svg = document.getElementById('diagram-canvas');
  store.dom.tooltip = document.getElementById('tooltip');
  store.dom.detailPanel = document.getElementById('detail-panel');
  store.dom.dpContent = document.getElementById('dp-content');
  store.nodes = shop();
  UI.initDelegation(store);
});

describe('added marks', () => {
  describe('draw', () => {
    it('shows the text at the top-left corner of the box of a command, an event, a slice, an aggregate and a context', () => {
      render();

      UI.setAddedMarks(store, [
        { line: 9, column: 15, text: 'AI' },
        { line: 33, column: 13, text: 'AI' },
        { line: 8, column: 11, text: 'AI' },
        { line: 25, column: 13, text: 'AI' },
        { line: 6, column: 9, text: 'AI' },
      ]);

      const marks = marksReading('AI');
      expect(marks).toHaveLength(5);
      expect(marks.filter(inTopLeftCorner(drawnBox.block('cmd1')))).toHaveLength(1);
      expect(marks.filter(inTopLeftCorner(drawnBox.block('evt2')))).toHaveLength(1);
      expect(marks.filter(inTopLeftCorner(drawnBox.slice('sl1')))).toHaveLength(1);
      expect(marks.filter(inTopLeftCorner(drawnBox.aggregate('agg2')))).toHaveLength(1);
      expect(marks.filter(inTopLeftCorner(drawnBox.context('ctx1')))).toHaveLength(1);
    });

    it('shows the mark of the second aggregate of a context on its own row, not on the row of the first', () => {
      render();
      const firstRow = drawnBox.aggregate('agg1');
      const secondRow = drawnBox.aggregate('agg2');
      expect(secondRow.x).toBeGreaterThanOrEqual(firstRow.x + firstRow.w);

      UI.setAddedMarks(store, [{ line: 25, column: 13, text: 'AI' }]);

      expect(marksReading('AI').filter(inTopLeftCorner(secondRow))).toHaveLength(1);
      expect(marksReading('AI').filter(inTopLeftCorner(firstRow))).toEqual([]);
    });

    it('shows the mark on the drawn node and on each drawn copy of an element with a copy in another slice', () => {
      render();

      UI.setAddedMarks(store, [{ line: 15, column: 13, text: 'AI' }]);

      const marks = marksReading('AI');
      expect(marks).toHaveLength(2);
      expect(marks.filter(inTopLeftCorner(drawnBox.block('evt1')))).toHaveLength(1);
      expect(marks.filter(inTopLeftCorner(drawnBox.block('copy1')))).toHaveLength(1);
    });

    it('draws the text that the module gives', () => {
      render();

      UI.setAddedMarks(store, [{ line: 9, column: 15, text: 'Q3' }]);

      expect(marksReading('Q3').filter(inTopLeftCorner(drawnBox.block('cmd1')))).toHaveLength(1);
      expect(marksReading('AI')).toEqual([]);
    });

    it('draws nothing for a line and a column that no drawn node has, or for a node that the visibility tree hides', () => {
      store.hiddenNodes = { sl2: true };
      render();

      UI.setAddedMarks(store, [
        { line: 99, column: 1, text: 'AI' },
        { line: 9, column: 1, text: 'AI' },
        { line: 26, column: 11, text: 'AI' },
        { line: 27, column: 15, text: 'AI' },
        { line: 9, column: 15, text: 'AI' },
      ]);

      const marks = marksReading('AI');
      expect(marks).toHaveLength(1);
      expect(marks.filter(inTopLeftCorner(drawnBox.block('cmd1')))).toHaveLength(1);
    });

    it('draws the marks of a list set before the first render when the diagram renders', () => {
      UI.setAddedMarks(store, [{ line: 9, column: 15, text: 'AI' }]);

      render();

      expect(marksReading('AI').filter(inTopLeftCorner(drawnBox.block('cmd1')))).toHaveLength(1);
    });

  });

  describe('render', () => {
    it('draws the marks again at the new boxes of a new render', () => {
      render();
      UI.setAddedMarks(store, [
        { line: 25, column: 13, text: 'AI' },
        { line: 27, column: 15, text: 'AI' },
      ]);
      const rowBefore = drawnBox.aggregate('agg2');
      const blockBefore = drawnBox.block('cmd2');

      store.hiddenNodes = { agg1: true };
      store.nodeOffsets = { cmd2: { dx: 60, dy: 40 } };
      render();

      const rowAfter = drawnBox.aggregate('agg2');
      const blockAfter = drawnBox.block('cmd2');
      expect(rowAfter.x).not.toBe(rowBefore.x);
      expect(blockAfter.y).not.toBe(blockBefore.y);
      const marks = marksReading('AI');
      expect(marks).toHaveLength(2);
      expect(marks.filter(inTopLeftCorner(rowAfter))).toHaveLength(1);
      expect(marks.filter(inTopLeftCorner(blockAfter))).toHaveLength(1);
    });
  });

  describe('replace', () => {
    it('a new list removes the marks of the last list and draws its own', () => {
      render();
      UI.setAddedMarks(store, [{ line: 9, column: 15, text: 'AI' }]);

      UI.setAddedMarks(store, [{ line: 27, column: 15, text: 'AI' }]);

      const marks = marksReading('AI');
      expect(marks).toHaveLength(1);
      expect(marks.filter(inTopLeftCorner(drawnBox.block('cmd2')))).toHaveLength(1);
    });

    it('a new list draws with no render, so the selection, the highlight and the open field editor stay', () => {
      render();
      UI.setAddedMarks(store, [{ line: 9, column: 15, text: 'AI' }]);
      UI.showDetailPanel(store, store.nodeById.get('cmd2'));
      const fieldInput = store.dom.dpContent.querySelector('input');
      fieldInput.value = 'orderRef';
      const highlighted = { ...store.interaction.highlighted };
      expect(highlighted).toHaveProperty('cmd2', true);
      let renders = 0;
      const countRender = () => { renders += 1; };
      const renderEvents = ['data:changed', 'diagram:edited', 'diagram:before-render', 'diagram:rendered'];
      renderEvents.forEach((event) => bus.on(event, countRender));

      UI.setAddedMarks(store, [{ line: 27, column: 15, text: 'AI' }]);

      renderEvents.forEach((event) => bus.off(event, countRender));
      expect(renders).toBe(0);
      expect(store.interaction.selectedNodeId).toBe('cmd2');
      expect(store.interaction.highlighted).toEqual(highlighted);
      expect(store.dom.svg.querySelector('.diagram-node[data-node-id="cmd2"]').classList.contains('hl')).toBe(true);
      expect(store.dom.detailPanel.style.display).toBe('block');
      expect(store.dom.dpContent.querySelector('input')).toBe(fieldInput);
      expect(fieldInput.value).toBe('orderRef');
      expect(marksReading('AI').filter(inTopLeftCorner(drawnBox.block('cmd2')))).toHaveLength(1);
    });

    it('with an empty list, the diagram holds no mark, also after the next render', () => {
      render();
      UI.setAddedMarks(store, [{ line: 9, column: 15, text: 'AI' }]);
      expect(marksReading('AI')).toHaveLength(1);

      UI.setAddedMarks(store, []);
      expect(marksReading('AI')).toEqual([]);

      render();
      expect(marksReading('AI')).toEqual([]);
    });
  });

  describe('canvas', () => {
    function viewportTransform() {
      return store.dom.svg.querySelector('#viewport-group').getAttribute('transform');
    }

    it('draws the marks of a render where the canvas is panned and zoomed', () => {
      store.viewport = { offsetX: 40, offsetY: -25, zoomScale: 1.5 };
      UI.setAddedMarks(store, [{ line: 9, column: 15, text: 'AI' }]);

      render();

      const [mark] = marksReading('AI');
      expect(viewportTransform()).toBe('translate(40, -25) scale(1.5)');
      expect(mark.closest('g[transform]').getAttribute('transform')).toBe(viewportTransform());
    });

    it('moves the marks with a pan and a zoom of the canvas', () => {
      render();
      UI.setAddedMarks(store, [{ line: 9, column: 15, text: 'AI' }]);

      store.viewport = { offsetX: -60, offsetY: 30, zoomScale: 0.75 };
      Interaction.applyViewport(store);
      UI.applyViewportToAddedMarks(store);

      const [mark] = marksReading('AI');
      expect(viewportTransform()).toBe('translate(-60, 30) scale(0.75)');
      expect(mark.closest('g[transform]').getAttribute('transform')).toBe(viewportTransform());
    });

    it('dims the marks with the diagram while the diagram is out of date', () => {
      const viewerHtml = readFileSync(resolve(import.meta.dirname, '../static/viewer.html'), 'utf8');
      const styles = document.createElement('style');
      styles.textContent = [...viewerHtml.matchAll(/<style[^>]*>([\s\S]*?)<\/style>/g)].map((found) => found[1]).join('\n');
      document.head.appendChild(styles);
      const shownOpacity = (el) => {
        let opacity = 1;
        for (let at = el; at && at.nodeType === Node.ELEMENT_NODE; at = at.parentElement) {
          opacity *= Number(getComputedStyle(at).opacity || 1);
        }
        return opacity;
      };
      render();
      UI.setAddedMarks(store, [{ line: 9, column: 15, text: 'AI' }]);
      const block = store.dom.svg.querySelector('.diagram-node[data-node-id="cmd1"] > rect');
      const [mark] = marksReading('AI');
      const before = { block: shownOpacity(block), mark: shownOpacity(mark) };

      UI.showDiagramStale(store, 'the source does not parse');

      const stale = { block: shownOpacity(block), mark: shownOpacity(mark) };
      styles.remove();
      expect(before).toEqual({ block: 1, mark: 1 });
      expect(stale.block).toBeLessThan(1);
      expect(stale.mark).toBe(stale.block);
    });

    it('keeps the marks over the blocks of a slice after a drag of the slice that ends with no reorder and no render', () => {
      installIdentityMapping(store.dom.svg);
      Interaction.initEventListeners(store);
      render();
      UI.setAddedMarks(store, [{ line: 9, column: 15, text: 'AI' }]);
      const viewport = store.dom.svg.querySelector('#viewport-group');
      const block = store.dom.svg.querySelector('.diagram-node[data-node-id="cmd1"]');
      const placeBefore = [...viewport.children].indexOf(block);
      let renders = 0;
      const countRender = () => { renders += 1; };
      bus.on('data:changed', countRender);
      bus.on('diagram:edited', countRender);

      fire(store.dom.svg.querySelector('text.slice-header[data-slice-id="sl1"]'), 'mousedown', { clientX: 500, clientY: 500 });
      fire(document, 'mousemove', { clientX: 500 + DRAG_THRESHOLD + 1, clientY: 500 });
      fire(document, 'mouseup', { clientX: 500 + DRAG_THRESHOLD + 1, clientY: 500 });

      bus.off('data:changed', countRender);
      bus.off('diagram:edited', countRender);
      expect(renders).toBe(0);
      expect([...viewport.children].indexOf(block)).toBeGreaterThan(placeBefore);
      const [mark] = marksReading('AI');
      const blocksOverMark = [...store.dom.svg.querySelectorAll('.diagram-node')]
        .filter((el) => el.compareDocumentPosition(mark) & Node.DOCUMENT_POSITION_PRECEDING);
      expect(blocksOverMark).toEqual([]);
    });
  });

  describe('pointer', () => {
    it('a mark takes no pointer, so a hover, a click, a drag and a right-click reach the node under it', () => {
      render();

      UI.setAddedMarks(store, [{ line: 9, column: 15, text: 'AI' }]);

      const [mark] = marksReading('AI');
      expect(mark.closest('[pointer-events="none"]')).not.toBeNull();
      expect(mark.closest('[data-node-id], [data-marker]')).toBeNull();
    });

    it('no tooltip opens when the pointer comes onto a mark', () => {
      render();
      UI.setAddedMarks(store, [{ line: 9, column: 15, text: 'AI' }]);
      const block = store.dom.svg.querySelector('.diagram-node[data-node-id="cmd1"] > rect');
      block.dispatchEvent(new MouseEvent('pointerover', { bubbles: true }));
      expect(store.dom.tooltip.style.display).toBe('block');
      expect(store.dom.tooltip.textContent).toContain('Puts one item in the cart');
      block.dispatchEvent(new MouseEvent('pointerout', { bubbles: true }));
      expect(store.dom.tooltip.style.display).toBe('none');

      const [mark] = marksReading('AI');
      mark.dispatchEvent(new MouseEvent('pointerover', { bubbles: true }));

      expect(store.dom.tooltip.style.display).toBe('none');
    });
  });

  describe('scope', () => {
    it('no file of the viewer names AI, a review or a finding, apart from the ai:apply hook in viewer.js that renders an accepted AI proposal', () => {
      const staticDir = resolve(import.meta.dirname, '../static');
      const named = {};
      for (const file of readdirSync(staticDir)) {
        const words = readFileSync(resolve(staticDir, file), 'utf8').match(/\b(ai|review\w*|finding\w*)\b/gi);
        if (words) named[file] = words;
      }

      expect(named).toEqual({ 'viewer.js': ['AI', 'ai'] });
    });
  });
});
