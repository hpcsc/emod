import { describe, it, expect, beforeEach, afterEach } from 'vitest';
import { AIFindings } from '../desktop/ai-findings.js';
import { UI } from '../static/ui.js';
import { createStore } from '../static/store.js';
import { SourcePanel } from '../static/source-panel.js';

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
  store.currentFile = { name: 'hotel.emod', path: '/models/hotel.emod', content: HOTEL_SOURCE };
  UI.initDiagnosticsDelegation(store);

  return store;
}

function reviewedIn(store) {
  return { source: store.dom.sourceInput.value, file: store.currentFile };
}

function findingOnTheModel() {
  return {
    file: 'hotel.emod', line: 3, column: 7, severity: 'info',
    message: 'model "Hotel" has no slice', rule_name: 'ai/missing-slice', confidence: 0.9,
    direction: 'add a slice for the holds of rooms', evidence: 'the model declares no slice',
    element: { kind: 'model', name: 'Hotel', scope: '' },
  };
}

function findingOnTheContext() {
  return {
    file: 'hotel.emod', line: 6, column: 9, severity: 'warning',
    message: 'context "Rooms" names no aggregate', rule_name: 'ai/hollow-context', confidence: 0.856,
    direction: 'add the aggregate Room', evidence: 'the context is empty',
    element: { kind: 'context', name: 'Rooms', scope: '' },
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

      findings.show(reviewReportOf([findingOnTheModel(), findingOnTheContext()]), reviewedIn(store));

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

      findings.show(reviewReportOf([findingOnTheModel()]), reviewedIn(store));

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

      findings.show(reviewReportOf([findingOnTheModel()]), reviewedIn(store));

      expect({ openBefore: openBefore, open: panelShows(store) }).toEqual({ openBefore: false, open: true });
    });

    it('replaces the findings of the last review with the findings of a new review', () => {
      const findings = AIFindings.mount(store);
      findings.show(reviewReportOf([findingOnTheModel()]), reviewedIn(store));

      findings.show(reviewReportOf([findingOnTheContext()]), reviewedIn(store));

      const texts = rowTexts(store);
      expect(texts).toHaveLength(1);
      expect(texts[0]).toContain('context "Rooms" names no aggregate');
    });

    it('clears the findings for a review with no finding', () => {
      const findings = AIFindings.mount(store);
      findings.show(reviewReportOf([findingOnTheModel()]), reviewedIn(store));

      findings.show(reviewReportOf([]), reviewedIn(store));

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
      shown.show(reviewReportOf(findings), reviewedIn(store));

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
      const sentForReview = reviewedIn(store);
      const findings = AIFindings.mount(store, moves.moveFindings);
      type(TWO_LINES_ABOVE_ROOMS);

      findings.show(reviewReportOf([findingOnTheContext()]), sentForReview);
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

      findings.show(reviewReportOf([findingOnTheModel()]), reviewedIn(store));
      await moves.answer(0, { findings: [] });

      const texts = rowTexts(store);
      expect(texts).toHaveLength(1);
      expect(texts[0]).toContain('model "Hotel" has no slice');
      expect(moves.requests).toHaveLength(1);
    });

    it('moves the findings of a new review that answered for an older text while a move was out, once that move answers', async () => {
      const moves = heldMoves();
      const sentForReview = reviewedIn(store);
      const findings = reviewed([findingOnTheContext()], moves);
      type(TWO_LINES_ABOVE_ROOMS);

      findings.show(reviewReportOf([findingOnTheModel(), findingOnTheContext()]), sentForReview);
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
});
