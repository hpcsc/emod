import { describe, it, expect, beforeEach, afterEach } from 'vitest';
import { AIFindings } from '../desktop/ai-findings.js';
import { UI } from '../static/ui.js';
import { createStore } from '../static/store.js';

const HOTEL_SOURCE = 'emod = 1\n\nmodel "Hotel" {\n}\n\ncontext "Rooms" {\n}\n';

function pageStore() {
  document.body.innerHTML =
    '<textarea id="source-input"></textarea>' +
    '<div id="diagnostics-badge" style="display:none"></div>' +
    '<div id="diagnostics-panel" class="hidden"><div id="diagnostics-list"></div></div>';
  const store = createStore();
  store.dom.sourceInput = document.getElementById('source-input');
  store.dom.sourceInput.value = HOTEL_SOURCE;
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
});
