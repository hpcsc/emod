import { describe, it, expect, beforeEach, afterEach } from 'vitest';
import { AIFindings } from '../desktop/ai-findings.js';
import { UI } from '../static/ui.js';
import { createStore } from '../static/store.js';
import { Layout } from '../static/layout.js';
import { Renderer } from '../static/renderer.js';
import { SourcePanel } from '../static/source-panel.js';
import { bus } from '../static/bus.js';
import { installSVGGeometry } from './svg-env.js';

const HOTEL_SOURCE = 'emod = 1\n\nmodel "Hotel" {\n}\n\ncontext "Rooms" {\n}\n';

function pageStore() {
  document.body.innerHTML =
    '<div id="source-gutter"></div><pre id="source-colours"></pre><textarea id="source-input"></textarea><div id="caret-line-diagnostics"></div>' +
    '<div id="diagnostics-badge" style="display:none"></div>' +
    '<div id="diagnostics-panel" class="hidden"><div id="diagnostics-list"></div></div>';
  const store = createStore();
  store.dom.sourceGutter = document.getElementById('source-gutter');
  store.dom.sourceColours = document.getElementById('source-colours');
  store.dom.sourceInput = document.getElementById('source-input');
  store.dom.caretLineDiagnostics = document.getElementById('caret-line-diagnostics');
  store.dom.sourceInput.value = HOTEL_SOURCE;
  SourcePanel.initSourcePanel(store);
  store.dom.diagnosticsBadge = document.getElementById('diagnostics-badge');
  store.dom.diagnosticsPanel = document.getElementById('diagnostics-panel');
  store.dom.diagnosticsList = document.getElementById('diagnostics-list');
  store.dom.svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
  document.body.appendChild(store.dom.svg);
  store.currentFile = { name: 'hotel.emod', path: '/models/hotel.emod', content: HOTEL_SOURCE };
  UI.initDiagnosticsDelegation(store);

  return store;
}

function reviewAnswers(findings, store, reviewReport) {
  findings.recordReview(store.dom.sourceInput.value);
  findings.show(reviewReport);
}

function findingOnTheModel() {
  return {
    file: 'hotel.emod', line: 3, column: 7, severity: 'info',
    message: 'model "Hotel" has no slice', rule_name: 'ai/missing-slice', confidence: 0.9,
    direction: 'add a slice for the holds of rooms', evidence: 'the model declares no slice',
    element: { kind: 'model', name: 'Hotel', scope: '' }, node_line: 3, node_column: 7,
  };
}

function findingOnTheContext() {
  return {
    file: 'hotel.emod', line: 6, column: 9, severity: 'warning',
    message: 'context "Rooms" names no aggregate', rule_name: 'ai/hollow-context', confidence: 0.856,
    direction: 'add the aggregate Room', evidence: 'the context is empty',
    element: { kind: 'context', name: 'Rooms', scope: '' }, node_line: 6, node_column: 9,
  };
}

function reviewReportOf(findings) {
  return { findings: findings, threshold: 0.7, below_threshold: 0, usage: { input_tokens: 6100, output_tokens: 820 } };
}

function rowTexts(store) {
  return [...store.dom.diagnosticsList.querySelectorAll('.diag-item')].map((row) => row.textContent);
}

function panelShows(store) {
  return !store.dom.diagnosticsPanel.classList.contains('hidden');
}

function flush() {
  return new Promise((resolve) => setTimeout(resolve, 0));
}

afterEach(() => {
  document.body.innerHTML = '';
});

describe('AIFindings', () => {
  describe('show', () => {
    let store;

    beforeEach(() => {
      store = pageStore();
    });

    it('shows each finding of a review in the diagnostics panel with the label AI, its severity, its location, its rule, its message and its confidence', () => {
      const findings = AIFindings.mount(store);

      reviewAnswers(findings, store, reviewReportOf([findingOnTheModel(), findingOnTheContext()]));

      expect(store.addedDiagnostics).toEqual([
        { file: 'hotel.emod', line: 3, column: 7, severity: 'info', message: 'model "Hotel" has no slice', rule_name: 'ai/missing-slice', label: 'AI', detail: 'confidence 0.90' },
        { file: 'hotel.emod', line: 6, column: 9, severity: 'warning', message: 'context "Rooms" names no aggregate', rule_name: 'ai/hollow-context', label: 'AI', detail: 'confidence 0.86' },
      ]);
      const texts = rowTexts(store);
      expect(texts).toHaveLength(2);
      ['info', 'hotel.emod:3:7', 'AI', '[ai/missing-slice]', 'model "Hotel" has no slice', 'confidence 0.90'].forEach((part) => expect(texts[0]).toContain(part));
      ['warning', 'hotel.emod:6:9', 'AI', '[ai/hollow-context]', 'context "Rooms" names no aggregate', 'confidence 0.86'].forEach((part) => expect(texts[1]).toContain(part));
    });

    it('shows no direction and no evidence of a finding', () => {
      const findings = AIFindings.mount(store);

      reviewAnswers(findings, store, reviewReportOf([findingOnTheModel()]));

      const text = rowTexts(store)[0];
      expect(text).toContain('model "Hotel" has no slice');
      expect(text).not.toContain('add a slice for the holds of rooms');
      expect(text).not.toContain('the model declares no slice');
    });

    it('opens a diagnostics panel that the user closed', () => {
      store.diagnostics = [{ file: 'hotel.emod', line: 1, severity: 'error', message: 'Unknown keyword' }];
      UI.updateDiagnosticsPanel(store, store.diagnostics);
      UI.toggleDiagnosticsPanel(store);
      const openBefore = panelShows(store);
      const findings = AIFindings.mount(store);

      reviewAnswers(findings, store, reviewReportOf([findingOnTheModel()]));

      expect({ openBefore: openBefore, open: panelShows(store) }).toEqual({ openBefore: false, open: true });
    });

    it('replaces the findings of the last review with the findings of a new review', () => {
      const findings = AIFindings.mount(store);
      reviewAnswers(findings, store, reviewReportOf([findingOnTheModel()]));

      reviewAnswers(findings, store, reviewReportOf([findingOnTheContext()]));

      const texts = rowTexts(store);
      expect(texts).toHaveLength(1);
      expect(texts[0]).toContain('context "Rooms" names no aggregate');
    });

    it('clears the findings for a review with no finding', () => {
      const findings = AIFindings.mount(store);
      reviewAnswers(findings, store, reviewReportOf([findingOnTheModel()]));

      reviewAnswers(findings, store, reviewReportOf([]));

      expect({ rows: rowTexts(store), open: panelShows(store) }).toEqual({ rows: [], open: false });
    });
  });

  describe('the move', () => {
    const TWO_LINES_ABOVE_ROOMS = HOTEL_SOURCE.replace('context "Rooms"', '# rooms\n# of the hotel\ncontext "Rooms"');
    const ROOMS_RENAMED = HOTEL_SOURCE.replace('context "Rooms"', 'context "Suites"');

    let store;

    beforeEach(() => {
      store = pageStore();
    });

    function heldMoves() {
      const moves = { requests: [], releases: [] };
      moves.moveFindings = function(request) {
        moves.requests.push(request);
        return new Promise((resolve, reject) => { moves.releases.push({ resolve: resolve, reject: reject }); });
      };
      moves.answer = function(index, moved) {
        moves.releases[index].resolve(moved);
        return flush();
      };
      moves.fail = function(index, err) {
        moves.releases[index].reject(err);
        return flush();
      };

      return moves;
    }

    function type(text) {
      store.dom.sourceInput.value = text;
      store.dom.sourceInput.dispatchEvent(new Event('input', { bubbles: true }));
    }

    function movedDown(finding, lines) {
      return Object.assign({}, finding, { line: finding.line + lines });
    }

    function reviewed(findings, moves) {
      const shown = AIFindings.mount(store, moves.moveFindings);
      reviewAnswers(shown, store, reviewReportOf(findings));

      return shown;
    }

    it('after a review, two lines typed above an element send the text, the file name and the findings, and show the finding two lines further down', async () => {
      const moves = heldMoves();
      reviewed([findingOnTheModel(), findingOnTheContext()], moves);

      type(TWO_LINES_ABOVE_ROOMS);
      await moves.answer(0, { findings: [findingOnTheModel(), movedDown(findingOnTheContext(), 2)] });

      expect(moves.requests).toEqual([{ source: TWO_LINES_ABOVE_ROOMS, filename: 'hotel.emod', findings: [findingOnTheModel(), findingOnTheContext()] }]);
      const texts = rowTexts(store);
      expect(texts).toHaveLength(2);
      expect(texts[0]).toContain('hotel.emod:3:7');
      expect(texts[1]).toContain('hotel.emod:8:9');
    });

    it('sends the findings at their moved places in the next move', async () => {
      const moves = heldMoves();
      reviewed([findingOnTheContext()], moves);
      type(TWO_LINES_ABOVE_ROOMS);
      await moves.answer(0, { findings: [movedDown(findingOnTheContext(), 2)] });

      type(TWO_LINES_ABOVE_ROOMS + '\n');

      expect(moves.requests[1].findings).toEqual([movedDown(findingOnTheContext(), 2)]);
    });

    it('takes out of the panel a finding that the answer leaves out, as for an element that was renamed', async () => {
      const moves = heldMoves();
      reviewed([findingOnTheModel(), findingOnTheContext()], moves);

      type(ROOMS_RENAMED);
      await moves.answer(0, { findings: [findingOnTheModel()] });

      const texts = rowTexts(store);
      expect(texts).toHaveLength(1);
      expect(texts[0]).toContain('model "Hotel" has no slice');
    });

    it('moves the findings after a text that a script writes, as an accepted change, an Undo or a reload writes it', async () => {
      const moves = heldMoves();
      reviewed([findingOnTheContext()], moves);

      store.dom.sourceInput.value = TWO_LINES_ABOVE_ROOMS;
      await moves.answer(0, { findings: [movedDown(findingOnTheContext(), 2)] });

      expect(moves.requests.map((request) => request.source)).toEqual([TWO_LINES_ABOVE_ROOMS]);
      expect(rowTexts(store)[0]).toContain('hotel.emod:8:9');
    });

    it('sends one move at a time, and after a change while a move is out, one more with the newest text when the first answers', async () => {
      const moves = heldMoves();
      reviewed([findingOnTheContext()], moves);
      type(TWO_LINES_ABOVE_ROOMS);
      type(TWO_LINES_ABOVE_ROOMS + '\n');
      type(TWO_LINES_ABOVE_ROOMS + '\n\n');
      const sentWhileOut = moves.requests.length;

      await moves.answer(0, { findings: [movedDown(findingOnTheContext(), 2)] });
      const rowsAfterTheFirstAnswer = rowTexts(store);
      await moves.answer(1, { findings: [movedDown(findingOnTheContext(), 2)] });

      expect({ sentWhileOut: sentWhileOut, sources: moves.requests.map((request) => request.source) }).toEqual({
        sentWhileOut: 1,
        sources: [TWO_LINES_ABOVE_ROOMS, TWO_LINES_ABOVE_ROOMS + '\n\n'],
      });
      expect(rowsAfterTheFirstAnswer[0]).toContain('hotel.emod:6:9');
      expect(rowTexts(store)[0]).toContain('hotel.emod:8:9');
    });

    it('leaves the findings where they were for an answer with an error, as for a text that does not parse, and sends it no second time', async () => {
      const moves = heldMoves();
      reviewed([findingOnTheContext()], moves);
      const halfTyped = HOTEL_SOURCE.replace('context "Rooms" {', 'context "Rooms" {\n  aggre');

      type(halfTyped);
      await moves.answer(0, { error: 'hotel.emod:7:3: error: Unexpected token' });

      expect({ requests: moves.requests.length, rows: rowTexts(store).length }).toEqual({ requests: 1, rows: 1 });
      expect(rowTexts(store)[0]).toContain('hotel.emod:6:9');
    });

    it('moves the findings after a later change when a move answered an error', async () => {
      const moves = heldMoves();
      reviewed([findingOnTheContext()], moves);
      type(HOTEL_SOURCE.replace('context "Rooms" {', 'context "Rooms" {\n  aggre'));
      await moves.answer(0, { error: 'hotel.emod:7:3: error: Unexpected token' });

      type(TWO_LINES_ABOVE_ROOMS);
      await moves.answer(1, { findings: [movedDown(findingOnTheContext(), 2)] });

      expect(rowTexts(store)[0]).toContain('hotel.emod:8:9');
    });

    it('leaves the findings where they were when the call of a move fails, and moves them after a later change', async () => {
      const moves = heldMoves();
      reviewed([findingOnTheContext()], moves);
      type(ROOMS_RENAMED);
      await moves.fail(0, new Error('the binding call failed'));
      const rowsAfterTheFailure = rowTexts(store);

      type(TWO_LINES_ABOVE_ROOMS);
      await moves.answer(1, { findings: [movedDown(findingOnTheContext(), 2)] });

      expect(rowsAfterTheFailure[0]).toContain('hotel.emod:6:9');
      expect(rowTexts(store)[0]).toContain('hotel.emod:8:9');
    });

    it('moves the findings of a review that answers for a text that changed while it ran to the current text at once', async () => {
      const moves = heldMoves();
      const findings = AIFindings.mount(store, moves.moveFindings);
      findings.recordReview(store.dom.sourceInput.value);
      type(TWO_LINES_ABOVE_ROOMS);

      findings.show(reviewReportOf([findingOnTheContext()]));
      await moves.answer(0, { findings: [movedDown(findingOnTheContext(), 2)] });

      expect(moves.requests).toEqual([{ source: TWO_LINES_ABOVE_ROOMS, filename: 'hotel.emod', findings: [findingOnTheContext()] }]);
      expect(rowTexts(store)[0]).toContain('hotel.emod:8:9');
    });

    it('sends no move for a review that answers for the text that the panel holds', () => {
      const moves = heldMoves();

      reviewed([findingOnTheContext()], moves);

      expect(moves.requests).toEqual([]);
    });

    it('a move that is out when a new review answers does not replace the findings of the new review', async () => {
      const moves = heldMoves();
      const findings = reviewed([findingOnTheContext()], moves);
      type(ROOMS_RENAMED);

      reviewAnswers(findings, store, reviewReportOf([findingOnTheModel()]));
      await moves.answer(0, { findings: [] });

      const texts = rowTexts(store);
      expect(texts).toHaveLength(1);
      expect(texts[0]).toContain('model "Hotel" has no slice');
      expect(moves.requests).toHaveLength(1);
    });

    it('moves the findings of a new review that answered for an older text while a move was out, once that move answers', async () => {
      const moves = heldMoves();
      const findings = reviewed([findingOnTheContext()], moves);
      findings.recordReview(store.dom.sourceInput.value);
      type(TWO_LINES_ABOVE_ROOMS);

      findings.show(reviewReportOf([findingOnTheModel(), findingOnTheContext()]));
      await moves.answer(0, { findings: [movedDown(findingOnTheContext(), 2)] });

      expect(moves.requests.map((request) => request.findings)).toEqual([
        [findingOnTheContext()],
        [findingOnTheModel(), findingOnTheContext()],
      ]);
    });

    it('sends no move for a change of the text with no findings', () => {
      const moves = heldMoves();
      AIFindings.mount(store, moves.moveFindings);
      type(TWO_LINES_ABOVE_ROOMS);
      reviewed([], moves);

      type(ROOMS_RENAMED);

      expect(moves.requests).toEqual([]);
    });

    it('leaves a closed diagnostics panel closed', async () => {
      const moves = heldMoves();
      reviewed([findingOnTheContext()], moves);
      UI.toggleDiagnosticsPanel(store);

      type(TWO_LINES_ABOVE_ROOMS);
      await moves.answer(0, { findings: [movedDown(findingOnTheContext(), 2)] });

      expect({ open: panelShows(store), moved: rowTexts(store)[0].includes('hotel.emod:8:9') }).toEqual({ open: false, moved: true });
    });

    it('leaves an open diagnostics panel open', async () => {
      const moves = heldMoves();
      reviewed([findingOnTheContext()], moves);

      type(TWO_LINES_ABOVE_ROOMS);
      await moves.answer(0, { findings: [movedDown(findingOnTheContext(), 2)] });

      expect(panelShows(store)).toBe(true);
    });
  });

  describe('another model', () => {
    const GRAND_HOTEL = 'emod = 1\n\nmodel "Grand Hotel" {\n}\n\ncontext "Rooms" {\n}\n';
    const TWO_LINES_ABOVE_ROOMS = HOTEL_SOURCE.replace('context "Rooms"', '# rooms\n# of the hotel\ncontext "Rooms"');

    let store;
    let moves;

    beforeEach(() => {
      store = pageStore();
      moves = { requests: [], releases: [] };
      moves.moveFindings = function(request) {
        moves.requests.push(request);
        return new Promise((resolve) => { moves.releases.push(resolve); });
      };
      reviewAnswers(AIFindings.mount(store, moves.moveFindings), store, reviewReportOf([findingOnTheModel(), findingOnTheContext()]));
    });

    function answerMove(index, moved) {
      moves.releases[index](moved);
      return flush();
    }

    function open(file) {
      store.dom.sourceInput.value = file ? file.content : GRAND_HOTEL;
      store.currentFile = file;
      bus.emit('model:updated', { store: store });
    }

    function saveAt(file) {
      const previousFile = store.currentFile;
      store.currentFile = file;
      bus.emit('model:saved', { store: store, previousFile: previousFile });
    }

    function type(text) {
      store.dom.sourceInput.value = text;
      store.dom.sourceInput.dispatchEvent(new Event('input', { bubbles: true }));
    }

    const grandHotelFile = { name: 'grand-hotel.emod', path: '/models/grand-hotel.emod', content: GRAND_HOTEL };

    it('takes every finding out of the panel when another file opens, as an Open, an Open Recent, a drop and an open from the system each open one', () => {
      open(grandHotelFile);

      expect(rowTexts(store)).toEqual([]);
    });

    it('takes every finding out of the panel when a model with no file replaces the reviewed file', () => {
      open(null);

      expect(rowTexts(store)).toEqual([]);
    });

    it('takes every finding out of the panel when a file with the same name opens from another folder', () => {
      open({ name: 'hotel.emod', path: '/archive/hotel.emod', content: HOTEL_SOURCE });

      expect(rowTexts(store)).toEqual([]);
    });

    it('keeps the findings of a model with no file for its redraw', () => {
      const pasted = pageStore();
      pasted.currentFile = null;
      reviewAnswers(AIFindings.mount(pasted, moves.moveFindings), pasted, reviewReportOf([findingOnTheModel()]));

      bus.emit('model:updated', { store: pasted });

      expect(rowTexts(pasted)).toHaveLength(1);
    });

    it('keeps the findings for a redraw of the reviewed file', () => {
      bus.emit('model:updated', { store: store });

      expect(rowTexts(store)).toHaveLength(2);
    });

    it('keeps the findings and moves them for a reload of the same file from disk', async () => {
      open({ name: 'hotel.emod', path: '/models/hotel.emod', content: TWO_LINES_ABOVE_ROOMS });
      await answerMove(0, { findings: [findingOnTheModel(), Object.assign({}, findingOnTheContext(), { line: 8 })] });

      const texts = rowTexts(store);
      expect(moves.requests.map((request) => request.source)).toEqual([TWO_LINES_ABOVE_ROOMS]);
      expect(texts).toHaveLength(2);
      expect(texts[1]).toContain('hotel.emod:8:9');
    });

    it('keeps the findings across a Save of the reviewed model', () => {
      saveAt({ name: 'hotel.emod', path: '/models/hotel.emod', content: HOTEL_SOURCE });
      open({ name: 'hotel.emod', path: '/models/hotel.emod', content: HOTEL_SOURCE });

      expect(rowTexts(store)).toHaveLength(2);
    });

    it('keeps the findings across a Save As of the reviewed model, and names the new file in the next move', () => {
      const savedAs = { name: 'hotel-v2.emod', path: '/models/hotel-v2.emod', content: HOTEL_SOURCE };
      saveAt(savedAs);
      bus.emit('model:updated', { store: store });

      type(TWO_LINES_ABOVE_ROOMS);

      expect(rowTexts(store)).toHaveLength(2);
      expect(moves.requests.map((request) => request.filename)).toEqual(['hotel-v2.emod']);
    });

    it('keeps the file name of each row after a Save As, as the nodes and the rows of the parse keep theirs, so a click on a row still highlights its node', () => {
      installSVGGeometry();
      store.dom.svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
      store.nodes = [{ id: 'ctx-rooms', type: 'context', label: 'Rooms', position: { filename: 'hotel.emod', line: 6, column: 9 } }];
      store.nodeById = new Map(store.nodes.map((node) => [node.id, node]));
      saveAt({ name: 'hotel-v2.emod', path: '/models/hotel-v2.emod', content: HOTEL_SOURCE });

      store.dom.diagnosticsList.querySelectorAll('.diag-item')[1].click();

      expect(rowTexts(store)[1]).toContain('hotel.emod:6:9');
      expect(store.interaction.highlighted).toEqual({ 'ctx-rooms': true });
    });

    it('moves the findings with the answer of a move that was out during a Save As', async () => {
      type(TWO_LINES_ABOVE_ROOMS);
      saveAt({ name: 'hotel-v2.emod', path: '/models/hotel-v2.emod', content: TWO_LINES_ABOVE_ROOMS });

      await answerMove(0, { findings: [findingOnTheModel(), Object.assign({}, findingOnTheContext(), { line: 8 })] });

      expect(moves.requests.map((request) => request.filename)).toEqual(['hotel.emod']);
      expect(rowTexts(store)[1]).toContain('hotel.emod:8:9');
    });

    it('takes every finding out of the panel when another file opens after a Save As', () => {
      saveAt({ name: 'hotel-v2.emod', path: '/models/hotel-v2.emod', content: HOTEL_SOURCE });

      open(grandHotelFile);

      expect(rowTexts(store)).toEqual([]);
    });

    it('a move that answers after another model opened changes nothing, and sends no other move', async () => {
      open(grandHotelFile);

      await answerMove(0, { findings: [findingOnTheModel()] });
      type(GRAND_HOTEL + '\n');

      expect({ rows: rowTexts(store), requests: moves.requests.length }).toEqual({ rows: [], requests: 1 });
    });

    it('leaves a closed diagnostics panel closed when it takes the findings out', () => {
      store.diagnostics = [{ file: 'grand-hotel.emod', line: 1, severity: 'error', message: 'Unknown keyword' }];
      UI.updateDiagnosticsPanel(store, store.diagnostics);
      UI.toggleDiagnosticsPanel(store);

      open(grandHotelFile);

      expect({ open: panelShows(store), rows: rowTexts(store).length }).toEqual({ open: false, rows: 1 });
    });
  });

  describe('a review that runs', () => {
    const GRAND_HOTEL = 'emod = 1\n\nmodel "Grand Hotel" {\n}\n';
    const grandHotelFile = { name: 'grand-hotel.emod', path: '/models/grand-hotel.emod', content: GRAND_HOTEL };

    let store;
    let moves;

    beforeEach(() => {
      store = pageStore();
      moves = { requests: [] };
      moves.moveFindings = function(request) {
        moves.requests.push(request);
        return new Promise(() => {});
      };
    });

    function open(file) {
      store.dom.sourceInput.value = file.content;
      store.currentFile = file;
      bus.emit('model:updated', { store: store });
    }

    function saveAt(file) {
      const previousFile = store.currentFile;
      store.currentFile = file;
      bus.emit('model:saved', { store: store, previousFile: previousFile });
    }

    it('shows nothing for a review that answers after another file opened, and sends no move', () => {
      const findings = AIFindings.mount(store, moves.moveFindings);
      findings.recordReview(HOTEL_SOURCE);
      open(grandHotelFile);

      findings.show(reviewReportOf([findingOnTheModel()]));

      expect({ rows: rowTexts(store), requests: moves.requests }).toEqual({ rows: [], requests: [] });
    });

    it('shows the findings of a review that answers after a Save As of the reviewed model, and keeps them across the next redraw', () => {
      const findings = AIFindings.mount(store, moves.moveFindings);
      findings.recordReview(HOTEL_SOURCE);
      saveAt({ name: 'hotel-v2.emod', path: '/models/hotel-v2.emod', content: HOTEL_SOURCE });

      findings.show(reviewReportOf([findingOnTheModel()]));
      bus.emit('model:updated', { store: store });

      expect(rowTexts(store)).toHaveLength(1);
    });

    it('a click on a row of a review that answers after a Save As and moves under the new name highlights its node', async () => {
      installSVGGeometry();
      store.nodes = [{ id: 'ctx-rooms', type: 'context', label: 'Rooms', position: { filename: 'hotel.emod', line: 8, column: 9 } }];
      store.nodeById = new Map(store.nodes.map((node) => [node.id, node]));
      const sentMoves = [];
      const findings = AIFindings.mount(store, function(request) {
        sentMoves.push(request);
        return Promise.resolve({ findings: request.findings.map((found) => Object.assign({}, found, { file: request.filename, line: 8 })) });
      });
      findings.recordReview(HOTEL_SOURCE);
      store.dom.sourceInput.value = HOTEL_SOURCE.replace('context "Rooms"', '# rooms\n# of the hotel\ncontext "Rooms"');
      saveAt({ name: 'hotel-v2.emod', path: '/models/hotel-v2.emod', content: HOTEL_SOURCE });

      findings.show(reviewReportOf([findingOnTheContext()]));
      await flush();
      store.dom.diagnosticsList.querySelectorAll('.diag-item')[0].click();

      expect(sentMoves.map((request) => request.filename)).toEqual(['hotel-v2.emod']);
      expect(store.interaction.highlighted).toEqual({ 'ctx-rooms': true });
    });

    it('shows nothing for a review that answers after another file opened and was saved under a new name', () => {
      const findings = AIFindings.mount(store, moves.moveFindings);
      findings.recordReview(HOTEL_SOURCE);
      open(grandHotelFile);
      saveAt({ name: 'grand-hotel-v2.emod', path: '/models/grand-hotel-v2.emod', content: GRAND_HOTEL });

      findings.show(reviewReportOf([findingOnTheModel()]));

      expect(rowTexts(store)).toEqual([]);
    });
  });
  describe('marks', () => {
    const CART_SOURCE = 'emod = 1\n\nmodel "Shop" {\n}\n\ncontext "Sales" {\n  aggregate "Cart" {\n    invariants {\n      OneOpenCart = "A customer holds one open cart"\n    }\n\n    slice "Add Item" {\n      command "AddItem" {\n      }\n\n      spec "adds an item" {\n        when = AddItem\n        then = rejected(OneOpenCart)\n      }\n    }\n  }\n}\n';
    const TWO_LINES_ABOVE_SALES = CART_SOURCE.replace('context "Sales"', '# sales\n# of the shop\ncontext "Sales"');
    const cartFile = { name: 'cart.emod', path: '/models/cart.emod', content: CART_SOURCE };

    let store;
    let moves;

    function at(line, column) {
      return { filename: 'cart.emod', line: line, column: column };
    }

    function finding(element, place, node, ruleName) {
      return {
        file: 'cart.emod', line: place[0], column: place[1], severity: 'info',
        message: element.kind + ' "' + element.name + '" needs a look', rule_name: ruleName || 'ai/weak-naming', confidence: 0.8,
        direction: 'rename it', evidence: 'the name is vague',
        element: element, node_line: node[0], node_column: node[1],
      };
    }

    const onTheCommand = () => finding({ kind: 'command', name: 'AddItem', scope: '' }, [13, 15], [13, 15]);
    const secondOnTheCommand = () => finding({ kind: 'command', name: 'AddItem', scope: '' }, [13, 15], [13, 15], 'ai/missing-event');
    const onTheSlice = () => finding({ kind: 'slice', name: 'Add Item', scope: '' }, [12, 11], [12, 11]);
    const onTheSpec = () => finding({ kind: 'spec', name: 'adds an item', scope: 'Add Item' }, [16, 12], [12, 11], 'ai/spec-history-gap');
    const onTheInvariant = () => finding({ kind: 'invariant', name: 'OneOpenCart', scope: 'Cart' }, [9, 7], [7, 13], 'ai/unstated-invariant');
    const onTheContext = () => finding({ kind: 'context', name: 'Sales', scope: '' }, [6, 9], [6, 9], 'ai/boundary-smell');

    function movedDown(found, lines) {
      return Object.assign({}, found, { line: found.line + lines, node_line: found.node_line + lines });
    }

    function mark(line, column) {
      return { line: line, column: column, text: 'AI' };
    }

    beforeEach(() => {
      store = pageStore();
      store.dom.sourceInput.value = CART_SOURCE;
      store.currentFile = cartFile;
      moves = { requests: [], releases: [] };
      moves.moveFindings = function(request) {
        moves.requests.push(request);
        return new Promise((resolve) => { moves.releases.push(resolve); });
      };
    });

    function answerMove(index, moved) {
      moves.releases[index](moved);
      return flush();
    }

    function reviewed(findings) {
      const shown = AIFindings.mount(store, moves.moveFindings);
      reviewAnswers(shown, store, reviewReportOf(findings));
      return shown;
    }

    function type(text) {
      store.dom.sourceInput.value = text;
      store.dom.sourceInput.dispatchEvent(new Event('input', { bubbles: true }));
    }

    function drawCart() {
      installSVGGeometry();
      store.nodes = [
        { id: 'ctx1', type: 'context', label: 'Sales', position: at(6, 9) },
        { id: 'agg1', type: 'aggregate', label: 'Cart', parentId: 'ctx1', position: at(7, 13) },
        { id: 'sl1', type: 'slice', label: 'Add Item', parentId: 'agg1', position: at(12, 11) },
        { id: 'cmd1', type: 'command', label: 'AddItem', parentId: 'sl1', position: at(13, 15) },
      ];
      store.nodeById = new Map(store.nodes.map((node) => [node.id, node]));
      store.layoutPositions = Layout.computeLayout(store).positions;
      Renderer.inject(store.dom.svg, Renderer.buildSVG(store));
    }

    function rectBox(selector) {
      const rect = store.dom.svg.querySelector(selector);
      return { x: Number(rect.getAttribute('x')), y: Number(rect.getAttribute('y')) };
    }

    function marksInCornerOf(box) {
      return [...store.dom.svg.querySelectorAll('text')].filter((el) => {
        const x = Number(el.getAttribute('x'));
        const y = Number(el.getAttribute('y'));
        return el.textContent === 'AI' && x > box.x && x < box.x + 24 && y > box.y && y < box.y + 16;
      });
    }

    it('after a review with findings on a command, on a spec and on an invariant of an aggregate, the command, the slice of the spec and the aggregate each carry the mark AI', () => {
      drawCart();

      reviewed([onTheCommand(), onTheSpec(), onTheInvariant()]);

      expect(marksInCornerOf(rectBox('.diagram-node[data-node-id="cmd1"] > rect'))).toHaveLength(1);
      expect(marksInCornerOf(rectBox('rect.slice-box[data-slice-id="sl1"]'))).toHaveLength(1);
      expect(marksInCornerOf(rectBox('rect.agg-row[data-agg-id="agg1"]'))).toHaveLength(1);
      expect(marksInCornerOf(rectBox('rect.ctx-header[data-ctx-id="ctx1"]'))).toEqual([]);
      expect([...store.dom.svg.querySelectorAll('text')].filter((el) => el.textContent === 'AI')).toHaveLength(3);
    });

    it('gives a node one mark for two findings on it', () => {
      reviewed([onTheCommand(), secondOnTheCommand(), onTheSlice(), onTheSpec()]);

      expect(store.addedMarks).toEqual([mark(13, 15), mark(12, 11)]);
    });

    it('moves the marks with their findings after a move of the text', async () => {
      reviewed([onTheCommand(), onTheInvariant()]);

      type(TWO_LINES_ABOVE_SALES);
      await answerMove(0, { findings: [movedDown(onTheInvariant(), 2), movedDown(onTheCommand(), 2)] });

      expect(store.addedMarks).toEqual([mark(9, 13), mark(15, 15)]);
    });

    it('keeps the mark of a node while another finding is on it, after a move leaves a finding out', async () => {
      reviewed([onTheCommand(), onTheSlice(), onTheSpec()]);

      type(TWO_LINES_ABOVE_SALES);
      await answerMove(0, { findings: [movedDown(onTheCommand(), 2), movedDown(onTheSlice(), 2)] });

      expect(store.addedMarks).toEqual([mark(15, 15), mark(14, 11)]);
    });

    it('takes the mark of a node away with the last finding on it that a move leaves out', async () => {
      reviewed([onTheCommand(), onTheSpec()]);

      type(CART_SOURCE + '\n');
      await answerMove(0, { findings: [onTheCommand()] });

      expect(store.addedMarks).toEqual([mark(13, 15)]);
    });

    it('leaves the marks where they were for a move that answers an error', async () => {
      reviewed([onTheCommand(), onTheSpec()]);

      type(TWO_LINES_ABOVE_SALES + '}');
      await answerMove(0, { error: 'cart.emod:24: unexpected }' });

      expect(store.addedMarks).toEqual([mark(13, 15), mark(12, 11)]);
    });

    it('replaces the marks of the last review with the marks of a new review', () => {
      const shown = reviewed([onTheCommand(), onTheSpec()]);

      reviewAnswers(shown, store, reviewReportOf([onTheContext()]));

      expect(store.addedMarks).toEqual([mark(6, 9)]);
    });

    it('removes the marks for a review with no finding', () => {
      const shown = reviewed([onTheCommand(), onTheSpec()]);

      reviewAnswers(shown, store, reviewReportOf([]));

      expect(store.addedMarks).toEqual([]);
    });

    it('removes the marks when another model opens', () => {
      drawCart();
      reviewed([onTheCommand(), onTheSpec()]);
      expect(store.addedMarks).toHaveLength(2);

      store.dom.sourceInput.value = HOTEL_SOURCE;
      store.currentFile = { name: 'hotel.emod', path: '/models/hotel.emod', content: HOTEL_SOURCE };
      bus.emit('model:updated', { store: store });

      expect(store.addedMarks).toEqual([]);
      expect([...store.dom.svg.querySelectorAll('text')].filter((el) => el.textContent === 'AI')).toEqual([]);
    });

    it('keeps the marks for a redraw of the reviewed file', () => {
      reviewed([onTheCommand(), onTheSpec()]);

      bus.emit('model:updated', { store: store });

      expect(store.addedMarks).toEqual([mark(13, 15), mark(12, 11)]);
    });
  });
});
