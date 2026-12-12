import { describe, it, expect, beforeEach, afterEach } from 'vitest';
import { UI } from '../static/ui.js';
import { createStore } from '../static/store.js';
import { bus } from '../static/bus.js';
import { installSVGGeometry } from './svg-env.js';

function setupPanel({ nodes = [] } = {}) {
  document.body.innerHTML = `
    <div id="diagnostics-list"></div>
    <div id="diagnostics-panel" class="hidden"></div>
    <div id="diagnostics-badge" style="display:none"></div>
    <svg id="diagram-canvas"></svg>
  `;

  const store = createStore();
  store.dom.diagnosticsList = document.getElementById('diagnostics-list');
  store.dom.diagnosticsPanel = document.getElementById('diagnostics-panel');
  store.dom.diagnosticsBadge = document.getElementById('diagnostics-badge');
  store.dom.svg = document.getElementById('diagram-canvas');
  store.nodes = nodes;
  store.nodeById = new Map(nodes.map((n) => [n.id, n]));
  UI.initDiagnosticsDelegation(store);
  return store;
}

function showParseDiagnostics(store, diagnostics) {
  store.diagnostics = diagnostics;
  UI.updateDiagnosticsPanel(store, diagnostics);
}

function rowTexts(store) {
  return Array.from(store.dom.diagnosticsList.querySelectorAll('.diag-item')).map((row) => row.textContent);
}

function rows(store) {
  return store.dom.diagnosticsList.querySelectorAll('.diag-item');
}

function panelShows(store) {
  return !store.dom.diagnosticsPanel.classList.contains('hidden');
}

const parseError = { file: 'shop.emod', line: 5, column: 3, severity: 'error', message: 'Unknown keyword', rule_name: '' };
const addedWarning = {
  file: 'shop.emod', line: 10, column: 7, severity: 'warning', message: 'The event is never read',
  rule_name: 'unread-event', label: 'AI', detail: 'confidence 0.85',
};
const addedError = {
  file: 'shop.emod', line: 14, column: 5, severity: 'error', message: 'The command has no outcome',
  rule_name: 'missing-outcome', label: 'LINT', detail: 'confidence 0.62',
};

const cmdAtLine5 = { id: 'n1', type: 'command', label: 'PlaceOrder', position: { filename: 'shop.emod', line: 5, column: 3 } };
const evtAtLine10 = { id: 'n2', type: 'event', label: 'OrderPlaced', position: { filename: 'shop.emod', line: 10, column: 7 } };

beforeEach(() => {
  installSVGGeometry();
  document.body.innerHTML = '';
});

describe('added diagnostics', () => {
  describe('the list', () => {
    it('lists the added diagnostics after the diagnostics of the parse, each with its label, its rule, its message and its detail', () => {
      const store = setupPanel();
      showParseDiagnostics(store, [parseError]);

      UI.setAddedDiagnostics(store, [addedWarning, addedError]);

      const texts = rowTexts(store);
      expect(texts).toHaveLength(3);
      expect(texts[0]).toContain('Unknown keyword');
      expect(texts[1]).toContain('warning');
      expect(texts[1]).toContain('shop.emod:10:7');
      expect(texts[1]).toContain('AI');
      expect(texts[1]).toContain('[unread-event]');
      expect(texts[1]).toContain('The event is never read');
      expect(texts[1]).toContain('confidence 0.85');
      expect(texts[2]).toContain('error');
      expect(texts[2]).toContain('shop.emod:14:5');
      expect(texts[2]).toContain('LINT');
      expect(texts[2]).toContain('[missing-outcome]');
      expect(texts[2]).toContain('The command has no outcome');
      expect(texts[2]).toContain('confidence 0.62');
    });

    it('shows the label before the rule, and the detail after the message', () => {
      const store = setupPanel();

      UI.setAddedDiagnostics(store, [addedWarning]);

      const text = rowTexts(store)[0];
      expect(text.indexOf('AI')).toBeLessThan(text.indexOf('[unread-event]'));
      expect(text.indexOf('The event is never read')).toBeLessThan(text.indexOf('confidence 0.85'));
    });

    it('a diagnostic of the parse shows no label and no detail', () => {
      const store = setupPanel();
      showParseDiagnostics(store, [parseError]);

      UI.setAddedDiagnostics(store, [addedWarning]);

      const texts = rowTexts(store);
      expect(texts[1]).toContain('AI');
      expect(texts[0]).not.toContain('AI');
      expect(texts[0]).not.toContain('confidence');
      expect(texts[0]).not.toContain('undefined');
    });

    it('shows the markup of a label, a detail and a message as text', () => {
      const store = setupPanel();

      UI.setAddedDiagnostics(store, [
        { ...addedWarning, label: '<b>AI</b>', detail: '<i>sure</i>', message: '<img src=x>' },
      ]);

      const row = rows(store)[0];
      expect(row.textContent).toContain('<b>AI</b>');
      expect(row.textContent).toContain('<i>sure</i>');
      expect(row.textContent).toContain('<img src=x>');
      expect(row.querySelector('b, i, img')).toBeNull();
    });

    it('a redraw of the panel after a parse keeps the added diagnostics', () => {
      const store = setupPanel();
      UI.setAddedDiagnostics(store, [addedWarning]);

      showParseDiagnostics(store, [parseError, { ...parseError, line: 6, message: 'Missing brace' }]);

      const texts = rowTexts(store);
      expect(texts).toHaveLength(3);
      expect(texts[0]).toContain('Unknown keyword');
      expect(texts[1]).toContain('Missing brace');
      expect(texts[2]).toContain('The event is never read');
    });

    it('a new list replaces the list set before', () => {
      const store = setupPanel();
      UI.setAddedDiagnostics(store, [addedWarning]);

      UI.setAddedDiagnostics(store, [addedError]);

      const texts = rowTexts(store);
      expect(texts).toHaveLength(1);
      expect(texts[0]).toContain('The command has no outcome');
      expect(store.addedDiagnostics).toEqual([addedError]);
    });
  });

  describe('the badge', () => {
    it('counts the diagnostics of the parse and the added ones by severity', () => {
      const store = setupPanel();
      showParseDiagnostics(store, [parseError]);

      UI.setAddedDiagnostics(store, [addedWarning, addedError]);

      const badge = store.dom.diagnosticsBadge;
      expect(badge.textContent).toBe('2 errors, 1 warning');
      expect(badge.style.display).toBe('inline-block');
      expect(badge.dataset.severity).toBe('error');
    });

    it('shows the badge and the panel while only the added list has an entry', () => {
      const store = setupPanel();

      UI.setAddedDiagnostics(store, [addedWarning]);

      expect(store.dom.diagnosticsBadge.textContent).toBe('1 warning');
      expect(store.dom.diagnosticsBadge.dataset.severity).toBe('warning');
      expect(panelShows(store)).toBe(true);
    });

    it('keeps the badge and the panel while only the parse list has an entry', () => {
      const store = setupPanel();
      showParseDiagnostics(store, [parseError]);
      UI.setAddedDiagnostics(store, [addedWarning]);

      UI.setAddedDiagnostics(store, []);

      expect(store.dom.diagnosticsBadge.textContent).toBe('1 error');
      expect(panelShows(store)).toBe(true);
      expect(rowTexts(store)).toHaveLength(1);
    });

    it('hides the badge and the panel with both lists empty', () => {
      const store = setupPanel();
      UI.setAddedDiagnostics(store, [addedWarning]);
      expect(panelShows(store)).toBe(true);

      UI.setAddedDiagnostics(store, []);

      expect(store.dom.diagnosticsBadge.style.display).toBe('none');
      expect(store.dom.diagnosticsBadge.textContent).toBe('');
      expect(panelShows(store)).toBe(false);
      expect(rowTexts(store)).toHaveLength(0);
    });
  });

  describe('the panel', () => {
    it('setting a list opens a panel that the user closed', () => {
      const store = setupPanel();
      showParseDiagnostics(store, [parseError]);
      UI.toggleDiagnosticsPanel(store);
      expect(panelShows(store)).toBe(false);

      UI.setAddedDiagnostics(store, [addedWarning]);

      expect(panelShows(store)).toBe(true);
    });

    it('with reopen false, setting a list leaves a closed panel closed', () => {
      const store = setupPanel();
      showParseDiagnostics(store, [parseError]);
      UI.toggleDiagnosticsPanel(store);

      UI.setAddedDiagnostics(store, [addedWarning], { reopen: false });

      expect(panelShows(store)).toBe(false);
      expect(rowTexts(store)).toHaveLength(2);
    });
  });

  describe('a click on an added diagnostic', () => {
    let clicked;
    const listen = ({ diagnostic }) => clicked.push(diagnostic);

    beforeEach(() => {
      clicked = [];
      bus.on('diagnostic:clicked', listen);
    });

    afterEach(() => {
      bus.off('diagnostic:clicked', listen);
    });

    it('emits diagnostic:clicked with it and highlights the node declared at its file and its line', () => {
      const store = setupPanel({ nodes: [cmdAtLine5, evtAtLine10] });
      showParseDiagnostics(store, [parseError]);
      UI.setAddedDiagnostics(store, [addedWarning]);

      rows(store)[1].click();

      expect(clicked).toEqual([addedWarning]);
      expect(store.interaction.highlighted).toEqual({ n2: true });
      expect(rows(store)[1].classList.contains('not-rendered')).toBe(false);
    });

    it('a click on a diagnostic of the parse still reads the parse list', () => {
      const store = setupPanel({ nodes: [cmdAtLine5, evtAtLine10] });
      showParseDiagnostics(store, [parseError]);
      UI.setAddedDiagnostics(store, [addedWarning]);

      rows(store)[0].click();

      expect(clicked).toEqual([parseError]);
      expect(store.interaction.highlighted).toEqual({ n1: true });
    });

    it('highlights the node declared at its line when the nodes still name the file from before a save, because a save does not parse again', () => {
      const store = setupPanel({ nodes: [cmdAtLine5, evtAtLine10] });
      showParseDiagnostics(store, [parseError]);
      const afterSaveAs = { ...addedWarning, file: 'shop-v2.emod' };
      UI.setAddedDiagnostics(store, [afterSaveAs]);

      rows(store)[1].click();

      expect(clicked).toEqual([afterSaveAs]);
      expect(store.interaction.highlighted).toEqual({ n2: true });
    });

    it('a click on a diagnostic of the parse still needs its file to match the nodes', () => {
      const store = setupPanel({ nodes: [cmdAtLine5] });
      showParseDiagnostics(store, [{ ...parseError, file: 'shop-v2.emod' }]);

      rows(store)[0].click();

      expect(rows(store)[0].classList.contains('not-rendered')).toBe(true);
      expect(store.interaction.highlighted).toEqual({});
    });

    it('marks the row as not rendered when no node is declared at its line', () => {
      const store = setupPanel({ nodes: [cmdAtLine5] });
      UI.setAddedDiagnostics(store, [addedWarning]);

      rows(store)[0].click();

      expect(clicked).toEqual([addedWarning]);
      expect(rows(store)[0].classList.contains('not-rendered')).toBe(true);
      expect(store.interaction.highlighted).toEqual({});
    });
  });
});
