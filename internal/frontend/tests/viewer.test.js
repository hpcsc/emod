import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { readFileSync, readdirSync } from 'fs';
import { resolve } from 'path';
import { installSVGGeometry } from './svg-env.js';

// Only the platform seam is stubbed — it is the module boundary the viewer talks
// to instead of a network, a filesystem or a Go core. Every other module is the
// real one, so these tests assert what a user would see rather than which ran.
let platformReady = Promise.resolve();
let platformIsReady = true;
let parseResult = { diagnostics: [], diagram: { nodes: [], edges: [] } };
let dropReadFails = false;
let savedFile = null;
let exportFails = false;
let initialStateFails = false;
let parseQueue = [];
let windowTitle = '';
let deliverFile = null;
let deliverDroppedFiles = null;
let saveAnswer = null;
let saveFails = null;
let saveHangs = null;
let savedContents = [];
let requestSave = null;
let modifiedReports = [];
let unsavedEditsAnswer = 'discard';
let unsavedEditsAsked = 0;
let requestLeave = null;
// Set by a test that has to answer several dialogs out of order.
let unsavedEditsAnswerer = null;
let remembered = [];
let rememberFails = null;
// Set by a test that has to hold a recording's answer open.
let rememberAnswerer = null;
// Set by a test that has to hold a watch request's answer open.
let watchAnswerer = null;
let applyQueue = [];
let tokenizeQueue = [];
let watchRequests = [];
let watchFails = null;
let reportChangeOnDisk = null;
// How many reads the reports of a change on disk were asked for, so a test can
// tell a report that read nothing from one whose read found nothing new.
let reads = 0;
let externalChangeAsked = [];
let externalChangeAnswer = 'keep';
// Set by a test that has to hold the keep-or-reload question open.
let externalChangeAnswerer = null;

vi.mock('../static/platform.js', () => ({
  get ready() { return platformReady; },
  get isReady() { return platformIsReady; },
  parseEmod: vi.fn(() => parseQueue.length ? parseQueue.shift() : Promise.resolve(parseResult)),
  exportEmod: vi.fn((diagram) => exportFails
    ? Promise.reject(new Error('nothing to export'))
    : Promise.resolve('emod = 1\n\nmodel "' + (diagram.model_name || '') + '" {\n}\n')),
  applyDiagram: vi.fn((source, filename, diagram) => applyQueue.length
    ? applyQueue.shift()
    : Promise.resolve(appliedAnswer(withoutUnnamedFields(JSON.parse(JSON.stringify(diagram)))))),
  tokenizeEmod: vi.fn(() => tokenizeQueue.length ? tokenizeQueue.shift() : Promise.resolve({ tokens: [] })),
  initialState: vi.fn(() => initialStateFails
    ? Promise.reject(new Error('host could not answer'))
    : Promise.resolve(typeof globalThis.INITIAL_DATA === 'undefined' ? null : globalThis.INITIAL_DATA)),
  saveFile: vi.fn((name, content, path) => {
    savedFile = { name, content, path };
    savedContents.push(content);
    const settle = () => (saveFails ? Promise.reject(new Error(saveFails)) : Promise.resolve(saveAnswer));
    return saveHangs ? saveHangs.then(settle) : settle();
  }),
  onSaveRequested: vi.fn((handler) => { requestSave = handler; }),
  onLeaveRequested: vi.fn((handler) => { requestLeave = handler; }),
  setWindowTitle: vi.fn((title) => { windowTitle = title; }),
  setWindowModified: vi.fn((modified) => { modifiedReports.push(modified); }),
  rememberOpenedFile: vi.fn((path) => {
    remembered.push(path);
    if (rememberAnswerer) {
      return rememberAnswerer(path);
    }
    return rememberFails ? Promise.reject(new Error(rememberFails)) : Promise.resolve();
  }),
  resolveUnsavedEdits: vi.fn(() => {
    unsavedEditsAsked++;
    return unsavedEditsAnswerer
      ? unsavedEditsAnswerer()
      : Promise.resolve(unsavedEditsAnswer);
  }),
  watchOpenFile: vi.fn((path) => {
    watchRequests.push(path);
    if (watchAnswerer) {
      return watchAnswerer(path);
    }
    return watchFails ? Promise.reject(new Error(watchFails)) : Promise.resolve();
  }),
  onOpenFileChanged: vi.fn((handler) => { reportChangeOnDisk = handler; }),
  resolveExternalChange: vi.fn((name) => {
    externalChangeAsked.push(name);
    return externalChangeAnswerer ? externalChangeAnswerer() : Promise.resolve(externalChangeAnswer);
  }),
  mountAIPanel: vi.fn(),
  onFileOpened: vi.fn((handler) => { deliverFile = handler; }),
  onFilesDropped: vi.fn((handler) => { deliverDroppedFiles = handler; }),
  droppedFiles: vi.fn((dataTransfer) => Array.from(dataTransfer.files).map((file) => ({
    name: file.name,
    read: () => Promise.resolve(dropReadFails
      ? { error: 'Failed to read file' }
      : { name: file.name, path: '', content: file._content || '' }),
  }))),
}));

function createRequiredElements() {
  const container = document.createElement('div');
  container.innerHTML = `
    <svg id="diagram-canvas"></svg>
    <div id="model-name-display"></div>
    <div id="source-gutter"></div>
    <div aria-hidden="true"><pre id="source-colours"></pre></div>
    <textarea id="source-input"></textarea>
    <div id="caret-line-diagnostics"></div>
    <button id="render-btn"></button>
    <span id="render-status"></span>
    <span id="stat-nodes"></span>
    <span id="stat-edges"></span>
    <span id="stat-canvas"></span>
    <span id="stat-file">File: <span class="stat-value" id="stat-file-path"></span></span>
    <span id="save-status" class="hidden"></span>
    <div id="data-panel" class="collapsed"></div>
    <div id="data-panel-header"></div>
    <div id="data-panel-body"></div>
    <div id="minimap"></div>
    <svg id="minimap-svg"></svg>
    <button id="minimap-toggle"></button>
    <div id="visibility-panel" class="hidden"></div>
    <button id="visibility-toggle"></button>
    <div id="visibility-tree"></div>
    <div id="legend-panel" class="hidden"></div>
    <button id="legend-toggle"></button>
    <div id="legend-content"></div>
    <button id="legend-close"></button>
    <div id="tooltip"></div>
    <div id="detail-panel"></div>
    <div id="dp-content"></div>
    <div id="ctx-menu"></div>
    <button id="reset-layout"></button>
    <button id="fit-view"></button>
    <button id="export-emod"></button>
    <div id="minimap-handle"></div>
    <button id="minimap-close"></button>
    <div id="dp-close"></div>
    <div id="landing-instructions" style="display: none;"></div>
    <button id="diagnostics-badge" style="display:none"></button>
    <div id="diagnostics-panel" class="hidden"></div>
    <button id="diagnostics-close"></button>
    <div id="diagnostics-list"></div>
    <div id="conflict-notice" class="hidden">
      <span id="conflict-message"></span>
      <button id="keep-diagram-edits"></button>
      <button id="keep-source-edits"></button>
    </div>
    <div id="stale-notice" class="hidden"></div>
  `;
  document.body.appendChild(container);
  return container;
}

function fireDrop(element, ...files) {
  const evt = new Event('drop', { bubbles: true, cancelable: true });
  Object.defineProperty(evt, 'dataTransfer', { value: { files } });
  element.dispatchEvent(evt);
  return evt;
}

function fireMouse(element, type) {
  element.dispatchEvent(new MouseEvent(type, { bubbles: true, cancelable: true }));
}

function fireMouseAt(element, type, x, y) {
  element.dispatchEvent(new MouseEvent(type, {
    bubbles: true, cancelable: true, button: 0, clientX: x, clientY: y,
  }));
}

// The first move only crosses the threshold that tells a drag from a click; the
// gesture's own distance is the second, so a caller's dx and dy are what lands.
function dragBy(element, dx, dy) {
  fireMouseAt(element, 'mousedown', 100, 100);
  fireMouseAt(document, 'mousemove', 100 + DRAG_THRESHOLD + 1, 100);
  fireMouseAt(document, 'mousemove', 100 + dx, 100 + dy);
  fireMouseAt(document, 'mouseup', 100 + dx, 100 + dy);
}

// A browser changes the text it is typed into without running the value setter
// that a script calls, and announces the change with an input event.
function typeIntoPanel(text) {
  const panel = document.getElementById('source-input');
  Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, 'value').set.call(panel, text);
  panel.dispatchEvent(new Event('input', { bubbles: true }));
}

const marked = () => modifiedReports[modifiedReports.length - 1];
const markedStale = () => !document.getElementById('stale-notice').classList.contains('hidden');

function hideFromVisibilityTree(nodeId) {
  const box = document.querySelector(
    '#visibility-tree [data-node-id="' + nodeId + '"] input[type="checkbox"]');
  box.checked = false;
  box.dispatchEvent(new Event('change'));
}

function blockFor(nodeId) {
  return document.querySelector('.diagram-node[data-node-id="' + nodeId + '"]');
}

function menuItemFor(action) {
  return document.querySelector('#ctx-menu .ctx-menu-item[data-action="' + action + '"]');
}

function openFieldEditorFor(nodeId) {
  fireMouse(blockFor(nodeId), 'contextmenu');
  menuItemFor('open-field-editor').click();
}

function fieldEditor() {
  return {
    open: document.getElementById('detail-panel').style.display === 'block',
    text: document.getElementById('dp-content').textContent,
  };
}

function edgesAtFullStrength(selector) {
  const canvas = document.getElementById('diagram-canvas');
  return [...canvas.querySelectorAll(selector)]
    .filter((el) => !canvas.classList.contains('dims-arrows') || el.classList.contains('full-strength'))
    .map((el) => el.getAttribute('data-edge-id'))
    .sort();
}

const arrowsAtFullStrength = () => edgesAtFullStrength('path.arrow');

const highlightedBlocks = () =>
  [...document.querySelectorAll('.diagram-node.hl')].map((el) => el.dataset.nodeId).sort();

const selectionShown = () => ({ arrows: arrowsAtFullStrength(), highlighted: highlightedBlocks() });
const dimsArrows = () => document.getElementById('diagram-canvas').classList.contains('dims-arrows');
const viewportTransform = () => document.querySelector('#viewport-group').getAttribute('transform');
const pressEscape = () => document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));

function sentFieldNames(nodeId) {
  const calls = platform.applyDiagram.mock.calls;
  return calls[calls.length - 1][2].nodes.find((n) => n.id === nodeId).fields.map((f) => f.name);
}

// Every viewer adds its listeners to the one document, so without this a key
// pressed in one test also reaches the viewers that earlier tests started.
const documentListeners = [];

async function startViewer() {
  createRequiredElements();
  const { init } = await import('../static/viewer.js');
  const add = document.addEventListener;
  document.addEventListener = function(type, listener, options) {
    documentListeners.push([type, listener, options]);
    return add.call(this, type, listener, options);
  };
  try {
    await init();
  } finally {
    document.addEventListener = add;
  }
}

afterEach(() => {
  documentListeners.splice(0).forEach(([type, listener, options]) => document.removeEventListener(type, listener, options));
});

const { sourceToSave } = await import('../static/viewer.js');
const platform = await import('../static/platform.js');
const { bus } = await import('../static/bus.js');
const { createStore } = await import('../static/store.js');
const { CtxActions } = await import('../static/ctx-actions.js');
const { DRAG_THRESHOLD, REVALIDATE_PAUSE_MS } = await import('../static/config.js');

const billingSource = 'emod = 1\n\nmodel "Billing" {\n}\n';
const appliedSource = 'emod = 1\n\nmodel "Billing" {\n}\n\ncontext "Payments" {\n}\n';

// The Go apply writes no field that has no name, so a parse of what it wrote
// draws none.
function withoutUnnamedFields(diagram) {
  diagram.nodes.forEach((n) => {
    if (n.fields) n.fields = n.fields.filter((f) => f.name);
  });
  return diagram;
}

// What the pipeline answers for an applied diagram edit: the source it wrote,
// and what a parse of that source answers.
function appliedAnswer(diagram, overrides) {
  return Object.assign({
    emod: appliedSource, diagnostics: [], diagram: diagram, parsed: true, reformatted: false, dropped_comments: 0,
  }, overrides);
}
const crlfSource = 'emod = 1\r\n\r\nmodel "Billing" {\r\n}\r\n';

async function openBilling(content) {
  globalThis.INITIAL_DATA = null;
  parseResult = { diagnostics: [], diagram: billingDiagram() };
  await startViewer();
  deliverFile({
    name: 'billing.emod',
    path: '/models/billing.emod',
    content: content === undefined ? billingSource : content,
  });
  await flush();
}

async function startEmpty() {
  globalThis.INITIAL_DATA = null;
  parseResult = { diagnostics: [], diagram: billingDiagram() };
  await startViewer();
}

function save(options) {
  return Promise.resolve(requestSave(options || { chooseLocation: false })).then(flush);
}


// billingDiagram is the node shape the exporter produces: a context holding a
// slice, which holds the elements.
function billingDiagram() {
  return {
    model_name: 'Billing',
    nodes: [
      { id: 'context-1', type: 'context', label: 'Payments', parentId: null },
      { id: 'slice-1', type: 'slice', label: 'Take Payment', parentId: 'context-1' },
      { id: 'command-1', type: 'command', label: 'TakePayment', parentId: 'slice-1' },
    ],
    edges: [],
  };
}

function billingWith(label) {
  const diagram = billingDiagram();
  diagram.nodes.push({ id: 'command-2', type: 'command', label: label, parentId: 'slice-1' });
  return diagram;
}

// One node of each kind that a selection takes, joined the way a model joins
// them. ChasePayment wakes an hour after PaymentTaken, so its
// trigger arrow carries a label.
function everyKindDiagram() {
  return {
    model_name: 'Billing',
    nodes: [
      { id: 'context-1', type: 'context', label: 'Payments', parentId: null },
      { id: 'aggregate-1', type: 'aggregate', label: 'Payment', parentId: 'context-1' },
      { id: 'slice-1', type: 'slice', label: 'Take Payment', parentId: 'aggregate-1' },
      { id: 'shows-1', type: 'shows', label: 'CheckoutForm', parentId: 'slice-1' },
      { id: 'command-1', type: 'command', label: 'TakePayment', parentId: 'slice-1' },
      { id: 'event-1', type: 'event', label: 'PaymentTaken', parentId: 'slice-1' },
      { id: 'slice-2', type: 'slice', label: 'Review Payments', parentId: 'aggregate-1' },
      { id: 'view-1', type: 'view', label: 'PaymentsView', parentId: 'slice-2' },
      { id: 'slice-3', type: 'slice', label: 'Chase Payments', parentId: 'aggregate-1' },
      { id: 'automation-1', type: 'automation', label: 'ChasePayment', parentId: 'slice-3', after: '1h' },
      { id: 'command-2', type: 'command', label: 'RemindPayer', parentId: 'slice-3' },
      { id: 'slice-4', type: 'slice', label: 'Import Payments', parentId: 'aggregate-1' },
      { id: 'translation-1', type: 'translation', label: 'PaymentImport', parentId: 'slice-4' },
      { id: 'command-3', type: 'command', label: 'ImportPayment', parentId: 'slice-4' },
    ],
    edges: [
      { source: 'shows-1', target: 'command-1', type: 'shows_command' },
      { source: 'command-1', target: 'event-1', type: 'flow' },
      { source: 'event-1', target: 'view-1', type: 'subscription' },
      { source: 'view-1', target: 'shows-1', type: 'reads' },
      { source: 'event-1', target: 'automation-1', type: 'automation_trigger' },
      { source: 'automation-1', target: 'command-2', type: 'automation_command' },
      { source: 'view-1', target: 'translation-1', type: 'reads' },
      { source: 'translation-1', target: 'command-3', type: 'translation_command' },
    ],
  };
}

const canvasMarkup = () => document.getElementById('diagram-canvas').innerHTML;
const lastParse = () => platform.parseEmod.mock.calls[platform.parseEmod.mock.calls.length - 1];
const parses = () => platform.parseEmod.mock.calls.length;

// flush lets queued microtasks — the file read and the parse promise — settle.
function flush() {
  return new Promise(function(resolve) { setTimeout(resolve, 0); });
}

// A test that types into the panel ends with a revalidation still waiting on its
// pause, and left alone it runs in the next test against the same platform mock,
// asking it to parse and taking answers that test queued. Every timer a test
// starts is cleared when it ends.
const realSetTimeout = globalThis.setTimeout;
const timersStarted = new Set();
globalThis.setTimeout = function(callback, delay, ...args) {
  const handle = realSetTimeout(function() {
    timersStarted.delete(handle);
    callback(...args);
  }, delay);
  timersStarted.add(handle);
  return handle;
};

afterEach(() => {
  timersStarted.forEach(clearTimeout);
  timersStarted.clear();
});

beforeEach(() => {
  installSVGGeometry();
  document.body.innerHTML = '';
  platformReady = Promise.resolve();
  platformIsReady = true;
  parseResult = { diagnostics: [], diagram: { nodes: [], edges: [] } };
  dropReadFails = false;
  savedFile = null;
  exportFails = false;
  initialStateFails = false;
  parseQueue = [];
  windowTitle = '';
  deliverFile = null;
  deliverDroppedFiles = null;
  saveAnswer = null;
  saveFails = null;
  saveHangs = null;
  savedContents = [];
  requestSave = null;
  modifiedReports = [];
  unsavedEditsAnswer = 'discard';
  unsavedEditsAsked = 0;
  requestLeave = null;
  unsavedEditsAnswerer = null;
  remembered = [];
  rememberFails = null;
  rememberAnswerer = null;
  watchAnswerer = null;
  applyQueue = [];
  tokenizeQueue = [];
  watchRequests = [];
  watchFails = null;
  reportChangeOnDisk = null;
  reads = 0;
  externalChangeAsked = [];
  externalChangeAnswer = 'keep';
  externalChangeAnswerer = null;
});

describe('the window is named through the host, not by assigning document.title', () => {
  it('names the window after the model that rendered', async () => {
    globalThis.INITIAL_DATA = { diagram: billingDiagram() };

    await startViewer();

    expect(windowTitle).toBe('Billing — Emod Diagram Viewer');
  });

  it('falls back to the viewer name when the model has none', async () => {
    globalThis.INITIAL_DATA = { diagram: { ...billingDiagram(), model_name: '' } };

    await startViewer();

    expect(windowTitle).toBe('Emod Diagram Viewer');
  });
});

describe('viewer initial state', () => {
  it('opens the data panel and shows the landing page when there is no initial data', async () => {
    globalThis.INITIAL_DATA = null;

    await startViewer();

    expect(document.getElementById('data-panel').classList.contains('collapsed')).toBe(false);
    expect(document.getElementById('model-name-display').textContent).toBe('(no model)');
    expect(document.getElementById('source-input').placeholder)
      .toBe('Paste .emod source or diagram JSON here');
    expect(document.getElementById('landing-instructions').style.display).toBe('block');
  });

  it('renders the supplied diagram and hides the landing page', async () => {
    globalThis.INITIAL_DATA = { diagram: billingDiagram() };

    await startViewer();

    expect(document.getElementById('landing-instructions').style.display).toBe('none');
    expect(document.getElementById('data-panel').classList.contains('collapsed')).toBe(true);
    expect(document.getElementById('diagram-canvas').innerHTML).toContain('TakePayment');
    expect(document.getElementById('stat-nodes').textContent).toBe('3');
  });
});

describe('viewer initial load failure', () => {
  it('reports a host that cannot say what to open, rather than opening blank', async () => {
    initialStateFails = true;

    await startViewer();

    const statusEl = document.getElementById('render-status');
    expect(statusEl.textContent).toContain('host could not answer');
    expect(statusEl.className).toContain('error');
    expect(document.getElementById('data-panel').classList.contains('collapsed')).toBe(false);
    expect(document.getElementById('source-input').placeholder)
      .toBe('Paste .emod source or diagram JSON here');
  });
});

describe('viewer parser loading indicator', () => {
  it('shows a loading indicator while the parser is still loading', async () => {
    platformReady = new Promise(function() {}); // never resolves
    platformIsReady = false;
    globalThis.INITIAL_DATA = null;

    await startViewer();

    expect(document.getElementById('render-status').textContent).toBe('⏳ Loading parser...');
  });

  it('clears the loading indicator once the parser is ready', async () => {
    let resolveReady;
    platformReady = new Promise(function(resolve) { resolveReady = resolve; });
    platformIsReady = false;
    globalThis.INITIAL_DATA = null;

    await startViewer();
    expect(document.getElementById('render-status').textContent).toBe('⏳ Loading parser...');

    resolveReady();
    await platformReady;
    await flush();

    expect(document.getElementById('render-status').textContent).toBe('✓ Ready');
  });
});

function diagramNamed(name) {
  return {
    model_name: name,
    nodes: [
      { id: 'context-1', type: 'context', label: 'Payments', parentId: null },
      { id: 'slice-1', type: 'slice', label: 'Take Payment', parentId: 'context-1' },
      { id: 'command-1', type: 'command', label: name + 'Cmd', parentId: 'slice-1' },
    ],
    edges: [],
  };
}

describe('viewer overlapping renders', () => {
  it('keeps the newest render when an older parse fails after it', async () => {
    globalThis.INITIAL_DATA = null;
    await startViewer();

    let rejectOlder;
    parseQueue = [
      new Promise(function(_, reject) { rejectOlder = reject; }),
      Promise.resolve({ diagnostics: [], diagram: diagramNamed('Newer') }),
    ];

    document.getElementById('source-input').value = 'context Older {}';
    document.getElementById('render-btn').click();
    await flush();

    document.getElementById('source-input').value = 'context Newer {}';
    document.getElementById('render-btn').click();
    await flush();

    rejectOlder(new Error('older source is unparseable'));
    await flush();

    // The older parse failing must not report over the render that replaced it:
    // the canvas holds Newer, so the status has to agree.
    expect(document.getElementById('render-status').textContent).toBe('✓ Rendered');
    expect(document.getElementById('render-status').className).not.toContain('error');
    expect(document.getElementById('diagram-canvas').innerHTML).toContain('NewerCmd');
  });

  it('keeps the newest render when an older parse answers after it', async () => {
    globalThis.INITIAL_DATA = null;
    await startViewer();

    let answerOlder;
    parseQueue = [
      new Promise(function(resolve) { answerOlder = resolve; }),
      Promise.resolve({ diagnostics: [], diagram: diagramNamed('Newer') }),
    ];

    document.getElementById('source-input').value = 'context Older {}';
    document.getElementById('render-btn').click();
    // Let the first render reach the platform before starting the second: both
    // go through a dynamic import, and two racing at once resolve separately.
    await flush();

    document.getElementById('source-input').value = 'context Newer {}';
    document.getElementById('render-btn').click();
    await flush();

    expect(document.getElementById('diagram-canvas').innerHTML).toContain('NewerCmd');

    answerOlder({ diagnostics: [], diagram: diagramNamed('Older') });
    await flush();

    expect(document.getElementById('diagram-canvas').innerHTML).toContain('NewerCmd');
    expect(document.getElementById('diagram-canvas').innerHTML).not.toContain('OlderCmd');
    expect(document.getElementById('model-name-display').textContent).toBe('Newer');
  });
});

describe('viewer export', () => {
  it('hands the platform the model name and the exported content', async () => {
    globalThis.INITIAL_DATA = { diagram: billingDiagram() };
    await startViewer();

    document.getElementById('export-emod').click();
    await flush();

    expect(savedFile.name).toBe('Billing.emod');
    expect(savedFile.content).toBe('emod = 1\n\nmodel "Billing" {\n}\n');
  });

  // Export writes the model re-serialised from the diagram, which has dropped
  // the author's comments. Handing it a path would overwrite the open file with
  // that, which is the one thing Save exists not to do.
  it('asks for a location rather than writing over the open file', async () => {
    globalThis.INITIAL_DATA = null;
    parseResult = { diagnostics: [], diagram: billingDiagram() };
    await startViewer();
    deliverFile({ name: 'billing.emod', path: '/models/billing.emod', content: 'emod = 1\n\nmodel "Billing" {\n}\n' });
    await flush();

    document.getElementById('export-emod').click();
    await flush();

    expect(savedFile.path).toBeFalsy();
  });

  it('falls back to diagram.emod when the model has no name', async () => {
    const unnamed = billingDiagram();
    unnamed.model_name = '';
    globalThis.INITIAL_DATA = { diagram: unnamed };
    await startViewer();

    document.getElementById('export-emod').click();
    await flush();

    expect(savedFile.name).toBe('diagram.emod');
  });

  it('reports a failed export in the status area', async () => {
    globalThis.INITIAL_DATA = { diagram: billingDiagram() };
    exportFails = true;
    await startViewer();

    document.getElementById('export-emod').click();
    await flush();

    const statusEl = document.getElementById('render-status');
    expect(statusEl.textContent).toContain('nothing to export');
    expect(statusEl.className).toContain('error');
    expect(savedFile).toBeNull();
  });

  it('reveals the panel so the reason a save failed can be read', async () => {
    globalThis.INITIAL_DATA = { diagram: billingDiagram() };
    exportFails = true;
    await startViewer();
    expect(document.getElementById('data-panel').classList.contains('collapsed')).toBe(true);

    document.getElementById('export-emod').click();
    await flush();

    expect(document.getElementById('data-panel').classList.contains('collapsed')).toBe(false);
  });
});

describe('viewer drag-and-drop', () => {
  it('rejects unsupported file types with an error the user can read', async () => {
    globalThis.INITIAL_DATA = null;
    await startViewer();

    const file = new File(['text'], 'notes.txt', { type: 'text/plain' });
    file._content = 'plain text';
    fireDrop(document.getElementById('data-panel-body'), file);

    const statusEl = document.getElementById('render-status');
    expect(statusEl.textContent).toContain('Only .emod and .json files are supported');
    expect(statusEl.className).toContain('error');
  });

  it('loads a dropped .emod file into the editor and renders it', async () => {
    globalThis.INITIAL_DATA = null;
    parseResult = { diagnostics: [], diagram: billingDiagram() };
    await startViewer();

    const file = new File(['context Test {}'], 'test.emod', { type: 'text/plain' });
    file._content = 'context Test {}';
    fireDrop(document.getElementById('data-panel-body'), file);
    await flush();

    expect(document.getElementById('source-input').value).toBe('context Test {}');
    expect(document.getElementById('diagram-canvas').innerHTML).toContain('TakePayment');
  });

  it('reports a read that fails and leaves the current diagram on screen', async () => {
    globalThis.INITIAL_DATA = { diagram: billingDiagram() };
    await startViewer();
    dropReadFails = true;

    const file = new File(['context Test {}'], 'test.emod', { type: 'text/plain' });
    fireDrop(document.getElementById('data-panel-body'), file);
    await flush();

    const statusEl = document.getElementById('render-status');
    expect(statusEl.textContent).toContain('Failed to read file');
    expect(statusEl.className).toContain('error');
    expect(document.getElementById('source-input').value).toBe('');
    expect(document.getElementById('diagram-canvas').innerHTML).toContain('TakePayment');
  });

  it('loads a dropped diagram .json file into the editor and renders it', async () => {
    globalThis.INITIAL_DATA = null;
    await startViewer();

    const jsonContent = JSON.stringify(billingDiagram());
    const file = new File([jsonContent], 'diagram.json', { type: 'application/json' });
    file._content = jsonContent;
    fireDrop(document.getElementById('data-panel-body'), file);
    await flush();

    expect(document.getElementById('source-input').value).toBe(jsonContent);
    expect(document.getElementById('diagram-canvas').innerHTML).toContain('TakePayment');
  });

  // A drop is one gesture and opens one model, so several files are a choice
  // rather than an error — and the ones ahead of the chosen file are skipped
  // rather than refusing the whole drop.
  it('opens the first model file the drop carried, past the ones it cannot open', async () => {
    globalThis.INITIAL_DATA = null;
    parseResult = { diagnostics: [], diagram: { ...billingDiagram(), model_name: 'Hotel' } };
    await startViewer();

    const notes = new File([''], 'notes.txt');
    notes._content = 'plain text';
    const hotel = new File([''], 'hotel.emod');
    hotel._content = 'emod = 1\n\nmodel "Hotel" {\n}\n';
    const other = new File([''], 'other.emod');
    other._content = 'emod = 1\nmodel "Other"\n';
    fireDrop(document.getElementById('data-panel-body'), notes, hotel, other);
    await flush();
    await flush();

    expect(document.getElementById('source-input').value).toBe('emod = 1\n\nmodel "Hotel" {\n}\n');
    expect(windowTitle).toBe('hotel.emod — Emod Diagram Viewer');
  });

  // The status area lives in the panel a successful render collapses, and a drop
  // comes from outside the page — so a refusal written there without revealing it
  // is a drop that appears to do nothing at all.
  it('reveals the panel holding the reason a dropped file was refused', async () => {
    globalThis.INITIAL_DATA = { diagram: billingDiagram() };
    await startViewer();
    expect(document.getElementById('data-panel').classList.contains('collapsed')).toBe(true);

    const notes = new File([''], 'notes.txt');
    notes._content = 'plain text';
    fireDrop(document.getElementById('data-panel-body'), notes);

    expect(document.getElementById('render-status').textContent)
      .toBe('✗ Only .emod and .json files are supported');
    expect(document.getElementById('data-panel').classList.contains('collapsed')).toBe(false);
    expect(document.getElementById('diagram-canvas').innerHTML).toContain('TakePayment');
  });

  // A drag carrying no file at all — selected text, a link — is not a model the
  // page refused, so refusing it would put an error on screen for a gesture that
  // was never aimed at opening anything. It is also what a drop looks like on a
  // host whose shell resolves the files itself.
  it('says nothing when the drop carried no file at all', async () => {
    globalThis.INITIAL_DATA = { diagram: billingDiagram() };
    await startViewer();

    fireDrop(document.getElementById('data-panel-body'));
    await flush();

    expect(document.getElementById('render-status').textContent).toBe('');
    expect(document.getElementById('data-panel').classList.contains('collapsed')).toBe(true);
    expect(document.getElementById('diagram-canvas').innerHTML).toContain('TakePayment');
  });

  // A host whose shell resolves drops listens above this element and reads the
  // paths it was given, not the files the page can see — so the page's own
  // listener must let an event it took nothing from carry on up. Stopping it
  // silently discards every file released over the panel on the one platform
  // that still delivers a DOM drop and resolves its paths from it.
  it('lets a drop it took no file from reach a listener above it', async () => {
    globalThis.INITIAL_DATA = { diagram: billingDiagram() };
    await startViewer();
    const reachedAbove = [];
    document.documentElement.addEventListener('drop', () => reachedAbove.push('drop'));

    fireDrop(document.getElementById('data-panel-body'));
    await flush();

    expect(reachedAbove).toEqual(['drop']);
  });

  // ...and must stop one it did open, or a host listening above would open the
  // same model a second time from its own copy of the drop.
  it('stops a drop it opened a model from', async () => {
    globalThis.INITIAL_DATA = null;
    parseResult = { diagnostics: [], diagram: billingDiagram() };
    await startViewer();
    const reachedAbove = [];
    document.documentElement.addEventListener('drop', () => reachedAbove.push('drop'));

    const file = new File([''], 'hotel.emod');
    file._content = 'emod = 1\n\nmodel "Hotel" {\n}\n';
    fireDrop(document.getElementById('data-panel-body'), file);
    await flush();

    expect(reachedAbove).toEqual([]);
  });

  // The parser's own empty-source rejection is written for someone who pressed
  // Render on an empty panel, which is not what happened here.
  it('reports a dropped file with nothing in it by name, as the dialog route does', async () => {
    globalThis.INITIAL_DATA = { diagram: billingDiagram() };
    await startViewer();

    const empty = new File([''], 'empty.emod');
    empty._content = '   ';
    fireDrop(document.getElementById('data-panel-body'), empty);
    await flush();

    expect(document.getElementById('render-status').textContent).toBe('✗ empty.emod is empty');
    expect(document.getElementById('diagram-canvas').innerHTML).toContain('TakePayment');
  });
});

// A host that resolves a drop itself pushes the files at the page, the way it
// pushes a file its own dialog opened. Nothing pushes in the browser, so this
// drives the handler the viewer registered — which is the same routine the
// page's own drop listener feeds.
describe('files a host drops on the window', () => {
  const hotelOnDisk = {
    name: 'hotel.emod',
    path: '/models/hotel.emod',
    content: 'emod = 1\n\nmodel "Hotel" {\n}\n',
  };

  const handleFor = (name, opened) => ({ name, read: () => Promise.resolve(opened) });

  async function startHotel() {
    globalThis.INITIAL_DATA = null;
    parseResult = { diagnostics: [], diagram: { ...billingDiagram(), model_name: 'Hotel' } };
    await startViewer();
  }

  it('renders the dropped model and names the file it opened', async () => {
    await startHotel();

    await deliverDroppedFiles([handleFor('hotel.emod', hotelOnDisk)]);
    await flush();

    expect(document.getElementById('source-input').value).toBe(hotelOnDisk.content);
    expect(windowTitle).toBe('hotel.emod — Emod Diagram Viewer');
    expect(document.getElementById('stat-file-path').textContent).toBe('/models/hotel.emod');
  });

  it('writes a following save back to the dropped file with no location dialog', async () => {
    await startHotel();
    await deliverDroppedFiles([handleFor('hotel.emod', hotelOnDisk)]);
    await flush();
    saveAnswer = { name: 'hotel.emod', path: '/models/hotel.emod' };

    await save();

    expect(savedFile).toEqual({
      name: 'hotel.emod',
      content: hotelOnDisk.content,
      path: '/models/hotel.emod',
    });
  });

  // The rest of what a pushed drop does — which of several files it opens, what
  // it says when none is a model, how it reports a read that failed, and the
  // unsaved-edits question — is the page's own drop routine, reached through the
  // same call, and is asserted where that routine is driven through the DOM.
});

// Both a drop and a file the host opened are read before anything is replaced,
// and nothing stops a second one arriving while the first read is outstanding.
describe('a second model asked for while the first is still being read', () => {
  const held = (name, path, content) => {
    let release;
    const handle = {
      name,
      read: () => new Promise(function(resolve) {
        release = () => resolve({ name, path, content });
      }),
    };

    return [handle, () => release()];
  };

  const settled = (name, path, content) => ({
    name,
    read: () => Promise.resolve({ name, path, content }),
  });

  it('opens the file dropped last, not the one whose read happened to settle last', async () => {
    await startEmpty();
    const [alpha, releaseAlpha] = held('alpha.emod', '/m/alpha.emod', 'emod = 1\nmodel "Alpha"\n');

    deliverDroppedFiles([alpha]);
    await flush();
    deliverDroppedFiles([settled('bravo.emod', '/m/bravo.emod', 'emod = 1\nmodel "Bravo"\n')]);
    await flush();
    await flush();
    releaseAlpha();
    await flush();
    await flush();

    expect(windowTitle).toBe('bravo.emod — Emod Diagram Viewer');
    expect(document.getElementById('stat-file-path').textContent).toBe('/m/bravo.emod');
    expect(document.getElementById('source-input').value).toBe('emod = 1\nmodel "Bravo"\n');
  });

  it('lets a file the host opened supersede a drop whose read is still held', async () => {
    await startEmpty();
    const [alpha, releaseAlpha] = held('alpha.emod', '/m/alpha.emod', 'emod = 1\nmodel "Alpha"\n');

    deliverDroppedFiles([alpha]);
    await flush();
    deliverFile({ name: 'chosen.emod', path: '/m/chosen.emod', content: 'emod = 1\nmodel "Chosen"\n' });
    await flush();
    await flush();
    releaseAlpha();
    await flush();
    await flush();

    expect(windowTitle).toBe('chosen.emod — Emod Diagram Viewer');
    expect(document.getElementById('stat-file-path').textContent).toBe('/m/chosen.emod');
  });

  // Only this direction is reachable here: a file the host opened arrives already
  // read, so a drop cannot overlap one from the other side within the viewer. That
  // overlap belongs to the host, which reads before it delivers, and is guarded in
  // platform.desktop.test.js by 'drops an Open whose read outlives a drop made
  // after it'.

  // A drop the user can see was refused is still a gesture that moved on from
  // whatever was being read, so the refusal has to survive that read landing.
  it('keeps a refusal the user just caused, over an older read still outstanding', async () => {
    await startEmpty();
    const [alpha, releaseAlpha] = held('alpha.emod', '/m/alpha.emod', 'emod = 1\nmodel "Alpha"\n');

    deliverDroppedFiles([alpha]);
    await flush();
    deliverDroppedFiles([{ name: 'notes.txt', read: () => Promise.resolve({}) }]);
    await flush();
    releaseAlpha();
    await flush();
    await flush();

    expect(document.getElementById('render-status').textContent)
      .toBe('✗ Only .emod and .json files are supported');
    expect(document.getElementById('source-input').value).toBe('');
    expect(windowTitle).not.toContain('alpha.emod');
  });

  // A superseded file's reason would otherwise land on top of the model that
  // replaced it, blaming a file the user has already moved past.
  it('says nothing about a superseded file the host could not read', async () => {
    await startEmpty();
    let refuseAlpha;
    const alpha = {
      name: 'alpha.emod',
      read: () => new Promise(function(resolve) {
        refuseAlpha = () => resolve({ error: 'reading /m/alpha.emod: permission denied' });
      }),
    };

    deliverDroppedFiles([alpha]);
    await flush();
    deliverDroppedFiles([settled('bravo.emod', '/m/bravo.emod', 'emod = 1\nmodel "Bravo"\n')]);
    await flush();
    await flush();
    refuseAlpha();
    await flush();
    await flush();

    expect(document.getElementById('render-status').textContent).not.toContain('permission denied');
    expect(windowTitle).toBe('bravo.emod — Emod Diagram Viewer');
  });
});

describe('viewer field editor', () => {
  async function showBillingDiagram() {
    globalThis.INITIAL_DATA = { diagram: billingDiagram() };
    await startViewer();
  }

  it('stays shut when a block is left-clicked', async () => {
    await showBillingDiagram();

    fireMouse(blockFor('command-1'), 'click');

    expect(fieldEditor()).toEqual({ open: false, text: '' });
  });

  it('opens on the block the context menu was raised over', async () => {
    await showBillingDiagram();

    fireMouse(blockFor('command-1'), 'contextmenu');
    expect(menuItemFor('open-field-editor').textContent).toBe('Open field editor');

    menuItemFor('open-field-editor').click();

    expect(fieldEditor().open).toBe(true);
    expect(fieldEditor().text).toContain('TakePayment');
    expect(document.getElementById('ctx-menu').style.display).toBe('none');
  });

  it('survives a left click on the block it is editing', async () => {
    await showBillingDiagram();
    openFieldEditorFor('command-1');

    fireMouse(blockFor('command-1'), 'click');

    expect(fieldEditor().open).toBe(true);
  });

  it('closes when the click lands on the canvas instead of a block', async () => {
    await showBillingDiagram();
    openFieldEditorFor('command-1');

    fireMouse(document.getElementById('diagram-canvas'), 'click');

    expect(fieldEditor().open).toBe(false);
  });
});

describe('the appearances of a screen', () => {
  // CheckoutPage is shown in two slices and CartDrawer in one, and a command
  // shares the name CartDrawer.
  function checkoutDiagram() {
    return {
      model_name: 'Shop',
      nodes: [
        { id: 'context-1', type: 'context', label: 'Shop', parentId: null },
        { id: 'slice-1', type: 'slice', label: 'Apply Discount', parentId: 'context-1' },
        { id: 'shows-1', type: 'shows', label: 'CheckoutPage', parentId: 'slice-1', command: ['ApplyDiscount'], position: { filename: 'shop.emod', line: 12 } },
        { id: 'command-1', type: 'command', label: 'ApplyDiscount', parentId: 'slice-1' },
        { id: 'slice-2', type: 'slice', label: 'Open Cart', parentId: 'context-1' },
        { id: 'shows-2', type: 'shows', label: 'CartDrawer', parentId: 'slice-2' },
        { id: 'command-2', type: 'command', label: 'CartDrawer', parentId: 'slice-2' },
        { id: 'slice-3', type: 'slice', label: 'Reapply Discount', parentId: 'context-1' },
        { id: 'shows-3', type: 'shows', label: 'CheckoutPage', parentId: 'slice-3', command: ['RemoveDiscount'], position: { filename: 'shop.emod', line: 30 } },
      ],
      edges: [{ source: 'shows-1', target: 'command-1', type: 'shows_command' }],
    };
  }

  async function showCheckoutDiagram(diagram = checkoutDiagram()) {
    globalThis.INITIAL_DATA = { diagram };
    await startViewer();
  }

  describe('selecting one', () => {
    it('highlights each appearance of its screen, the selected one included, and no other box', async () => {
      await showCheckoutDiagram();

      openFieldEditorFor('shows-3');

      expect(highlightedBlocks()).toEqual(['shows-1', 'shows-3']);
    });

    it('highlights no other box when one slice shows the screen', async () => {
      await showCheckoutDiagram();

      openFieldEditorFor('shows-2');

      expect(highlightedBlocks()).toEqual(['shows-2']);
    });

    it('moves the highlight to the appearances of the screen that the next selection shows', async () => {
      await showCheckoutDiagram();
      openFieldEditorFor('shows-1');

      openFieldEditorFor('shows-2');

      expect(highlightedBlocks()).toEqual(['shows-2']);
    });

    it('highlights the node at the other end of each arrow of the selected appearance beside each appearance of its screen', async () => {
      await showCheckoutDiagram();

      openFieldEditorFor('shows-1');

      expect(highlightedBlocks()).toEqual(['command-1', 'shows-1', 'shows-3']);
    });

    it('highlights the selection alone, and no appearance, when it is a node of another type that shares the name of a screen', async () => {
      await showCheckoutDiagram();

      openFieldEditorFor('command-2');

      expect(highlightedBlocks()).toEqual(['command-2']);
    });

    it('highlights the next selection and the ends of its arrows, and no other appearance, when it is not an appearance', async () => {
      await showCheckoutDiagram();
      openFieldEditorFor('shows-3');

      openFieldEditorFor('command-1');

      expect(highlightedBlocks()).toEqual(['command-1', 'shows-1']);
    });
  });

  describe('the slices listed in the detail panel', () => {
    const entries = () => [...document.querySelectorAll('#dp-content li button')];
    const entryFor = (slice) => entries().find((entry) => entry.textContent === slice);
    const applies = () => platform.applyDiagram.mock.calls.length;
    const panelText = () => document.getElementById('source-input').value;

    it('selects the appearance in the slice that a click names, and keeps the appearances highlighted', async () => {
      await showCheckoutDiagram();
      openFieldEditorFor('shows-1');

      entryFor('Reapply Discount').click();

      expect({
        commands: fieldEditor().text.includes('RemoveDiscount'),
        source: fieldEditor().text.includes('shop.emod:30'),
        highlighted: highlightedBlocks(),
      }).toEqual({ commands: true, source: true, highlighted: ['shows-1', 'shows-3'] });
    });

    it('moves the canvas until the appearance it selects sits in the middle of it', async () => {
      await showCheckoutDiagram();
      openFieldEditorFor('shows-1');
      const canvas = document.getElementById('diagram-canvas');

      entryFor('Reapply Discount').click();

      const [, offsetX, offsetY, scale] = /translate\(([-\d.]+), ([-\d.]+)\) scale\(([-\d.]+)\)/
        .exec(canvas.querySelector('#viewport-group').getAttribute('transform')).map(Number);
      const box = blockFor('shows-3').querySelector('rect');
      const [vx, vy, vw, vh] = canvas.getAttribute('viewBox').split(' ').map(Number);
      const centreX = (Number(box.getAttribute('x')) + Number(box.getAttribute('width')) / 2) * scale + offsetX;
      const centreY = (Number(box.getAttribute('y')) + Number(box.getAttribute('height')) / 2) * scale + offsetY;
      expect(centreX).toBeCloseTo(vx + vw / 2);
      expect(centreY).toBeCloseTo(vy + vh / 2);
    });

    it('selects the appearance in its own slice from each entry when two slices have the same name', async () => {
      const diagram = checkoutDiagram();
      diagram.nodes.find((n) => n.id === 'slice-3').label = 'Apply Discount';
      await showCheckoutDiagram(diagram);
      openFieldEditorFor('shows-1');

      entries()[1].click();
      const second = fieldEditor().text.includes('shop.emod:30');
      entries()[0].click();
      const first = fieldEditor().text.includes('shop.emod:12');

      expect({ entries: entries().map((entry) => entry.textContent), first, second })
        .toEqual({ entries: ['Apply Discount', 'Apply Discount'], first: true, second: true });
    });

    it('sends no edit and leaves the source panel as it is', async () => {
      globalThis.INITIAL_DATA = null;
      parseResult = { diagnostics: [], diagram: checkoutDiagram() };
      await startViewer();
      deliverFile({ name: 'shop.emod', path: '/models/shop.emod', content: billingSource });
      await flush();
      openFieldEditorFor('shows-1');
      const before = applies();

      entryFor('Reapply Discount').click();
      await flush();

      expect({ applies: applies(), source: panelText() }).toEqual({ applies: before, source: billingSource });
    });
  });

  describe('clearing the selection', () => {
    const clears = [
      ['Escape', () => document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))],
      ['the close button of the panel', () => document.getElementById('dp-close').click()],
      ['a click on the canvas', () => fireMouse(document.getElementById('diagram-canvas'), 'click')],
    ];

    it.each(clears)('removes the highlight of the appearances on %s', async (_, clear) => {
      await showCheckoutDiagram();
      openFieldEditorFor('shows-1');

      clear();

      expect({ open: fieldEditor().open, highlighted: highlightedBlocks() }).toEqual({ open: false, highlighted: [] });
    });
  });
});

describe('the arrows around a node', () => {
  // PaymentsView reads PaymentTaken and RefundsView reads PaymentRefunded. The
  // flow arrow touches neither view.
  function twoViewsDiagram() {
    return {
      model_name: 'Billing',
      nodes: [
        { id: 'context-1', type: 'context', label: 'Payments', parentId: null },
        { id: 'aggregate-1', type: 'aggregate', label: 'Payment', parentId: 'context-1' },
        { id: 'slice-1', type: 'slice', label: 'Take Payment', parentId: 'aggregate-1' },
        { id: 'command-1', type: 'command', label: 'TakePayment', parentId: 'slice-1' },
        { id: 'event-1', type: 'event', label: 'PaymentTaken', parentId: 'slice-1' },
        { id: 'event-2', type: 'event', label: 'PaymentRefunded', parentId: 'slice-1' },
        { id: 'slice-2', type: 'slice', label: 'Review Payments', parentId: 'aggregate-1' },
        { id: 'view-1', type: 'view', label: 'PaymentsView', parentId: 'slice-2' },
        { id: 'view-2', type: 'view', label: 'RefundsView', parentId: 'slice-2' },
      ],
      edges: [
        { source: 'command-1', target: 'event-1', type: 'flow' },
        { source: 'event-1', target: 'view-1', type: 'subscription' },
        { source: 'event-2', target: 'view-2', type: 'subscription' },
      ],
    };
  }

  function twoViewsWithCopiesDiagram() {
    const diagram = twoViewsDiagram();
    diagram.nodes.push(
      { id: 'slice-3', type: 'slice', label: 'Chase Payments', parentId: 'aggregate-1' },
      { id: 'automation-1', type: 'automation', label: 'ChasePayment', parentId: 'slice-3' },
      { id: 'view_copy-1', type: 'view_copy', label: 'PaymentsView', parentId: 'slice-3', copy_of: 'view-1' },
      { id: 'view_copy-2', type: 'view_copy', label: 'RefundsView', parentId: 'slice-3', copy_of: 'view-2' },
      { id: 'event_copy-1', type: 'event_copy', label: 'PaymentTaken', parentId: 'slice-3', copy_of: 'event-1' },
    );
    diagram.edges.push(
      { source: 'view_copy-1', target: 'automation-1', type: 'reads' },
      { source: 'view_copy-2', target: 'automation-1', type: 'reads' },
      { source: 'event_copy-1', target: 'automation-1', type: 'automation_trigger' },
    );
    return diagram;
  }

  const everyArrow = ['command-1--event-1', 'event-1--view-1', 'event-2--view-2'];

  async function show(diagram) {
    globalThis.INITIAL_DATA = { diagram };
    await startViewer();
  }

  it('draws every arrow at full strength while no view is hovered or selected', async () => {
    await show(twoViewsDiagram());

    expect(arrowsAtFullStrength()).toEqual(everyArrow);
  });

  it('keeps only the arrows into a view at full strength while the pointer is over it', async () => {
    await show(twoViewsDiagram());

    fireMouse(blockFor('view-1'), 'pointerover');

    expect(arrowsAtFullStrength()).toEqual(['event-1--view-1']);
  });

  it('keeps the arrows of a copy of a view at full strength while the pointer is over the view', async () => {
    await show(twoViewsWithCopiesDiagram());

    fireMouse(blockFor('view-1'), 'pointerover');

    expect(arrowsAtFullStrength()).toEqual(['event-1--view-1', 'view_copy-1--automation-1']);
  });

  it('draws every arrow at full strength again once the pointer moves to a block that is no view', async () => {
    await show(twoViewsDiagram());
    fireMouse(blockFor('view-1'), 'pointerover');

    fireMouse(blockFor('command-1'), 'pointerover');

    expect(arrowsAtFullStrength()).toEqual(everyArrow);
  });

  it('keeps only the arrows into a view at full strength while its field editor is open', async () => {
    await show(twoViewsDiagram());

    openFieldEditorFor('view-1');

    expect(arrowsAtFullStrength()).toEqual(['event-1--view-1']);
  });

  it('keeps the arrows of each copy of a view at full strength while the field editor of the view is open', async () => {
    await show(twoViewsWithCopiesDiagram());

    openFieldEditorFor('view-1');

    expect(arrowsAtFullStrength()).toEqual(['event-1--view-1', 'view_copy-1--automation-1']);
  });

  it('keeps the arrows of each copy of an event at full strength while the field editor of the event is open', async () => {
    await show(twoViewsWithCopiesDiagram());

    openFieldEditorFor('event-1');

    expect(arrowsAtFullStrength()).toEqual(['command-1--event-1', 'event-1--view-1', 'event_copy-1--automation-1']);
  });

  it('keeps only the arrows of a block that is no view at full strength while its field editor is open', async () => {
    await show(twoViewsDiagram());

    openFieldEditorFor('command-1');

    expect(arrowsAtFullStrength()).toEqual(['command-1--event-1']);
  });

  it('dims every arrow while the field editor of a node that no arrow touches is open', async () => {
    const diagram = twoViewsDiagram();
    diagram.nodes.push({ id: 'command-2', type: 'command', label: 'RefundPayment', parentId: 'slice-1' });
    await show(diagram);

    openFieldEditorFor('command-2');

    expect(arrowsAtFullStrength()).toEqual([]);
  });

  it('goes back to the view whose field editor is open once the pointer leaves another view', async () => {
    await show(twoViewsDiagram());
    openFieldEditorFor('view-1');
    fireMouse(blockFor('view-2'), 'pointerover');

    fireMouse(document.getElementById('diagram-canvas'), 'pointerleave');

    expect(arrowsAtFullStrength()).toEqual(['event-1--view-1']);
  });

  it('goes back to the arrows of the block whose field editor is open once the pointer moves from a view to a block that is no view', async () => {
    await show(twoViewsDiagram());
    openFieldEditorFor('command-1');
    fireMouse(blockFor('view-2'), 'pointerover');
    const overView = arrowsAtFullStrength();

    fireMouse(blockFor('event-1'), 'pointerover');

    expect({ overView, overEvent: arrowsAtFullStrength() })
      .toEqual({ overView: ['event-2--view-2'], overEvent: ['command-1--event-1'] });
  });

  it('draws every arrow at full strength once the field editor closes', async () => {
    await show(twoViewsDiagram());
    openFieldEditorFor('view-1');

    fireMouse(document.getElementById('diagram-canvas'), 'click');

    expect(arrowsAtFullStrength()).toEqual(everyArrow);
  });

  describe('with the field editor of each kind of node open', () => {
    it.each([
      ['a shows box', 'shows-1', ['shows-1--command-1', 'view-1--shows-1'], []],
      ['a command', 'command-1', ['command-1--event-1', 'shows-1--command-1'], []],
      ['an event', 'event-1', ['command-1--event-1', 'event-1--automation-1', 'event-1--view-1'], ['event-1--automation-1']],
      ['a view', 'view-1', ['event-1--view-1', 'view-1--shows-1', 'view-1--translation-1'], []],
      ['an automation', 'automation-1', ['automation-1--command-2', 'event-1--automation-1'], ['event-1--automation-1']],
      ['a translation', 'translation-1', ['translation-1--command-3', 'view-1--translation-1'], []],
    ])('keeps only the arrows that touch %s, with their labels, at full strength', async (_, nodeId, arrows, labels) => {
      await show(everyKindDiagram());

      openFieldEditorFor(nodeId);

      expect({ arrows: arrowsAtFullStrength(), labels: edgesAtFullStrength('.edge-label') })
        .toEqual({ arrows, labels });
    });
  });

  it('paints an arrow it dims faint', () => {
    const css = readFileSync(resolve(__dirname, '../static/viewer.html'), 'utf-8');

    expect(css).toMatch(/#diagram-canvas\.dims-arrows \.arrow:not\(\.full-strength\)[^{]*\{\s*opacity: 0\.15;/);
  });
});

describe('the nodes around a selection', () => {
  // Shaped like examples/all_patterns.emod around RoomReserved. The exporter
  // draws a copy of RoomReserved in Send Confirmation Email and one in View
  // Unconfirmed Reservations, and the arrows to PendingConfirmationsView,
  // ConfirmationEmailReactor and UnconfirmedReservationsView start at a copy.
  // ArchivedStaysView and its copy touch no arrow.
  function reservationsDiagram() {
    return {
      model_name: 'Hotel Reservation',
      nodes: [
        { id: 'context-1', type: 'context', label: 'Reservations', parentId: null },
        { id: 'aggregate-1', type: 'aggregate', label: 'Reservation', parentId: 'context-1' },
        { id: 'slice-1', type: 'slice', label: 'Reserve a Room', parentId: 'aggregate-1' },
        { id: 'shows-1', type: 'shows', label: 'ReservationForm', parentId: 'slice-1' },
        { id: 'command-1', type: 'command', label: 'ReserveRoom', parentId: 'slice-1' },
        { id: 'event-1', type: 'event', label: 'RoomReserved', parentId: 'slice-1' },
        { id: 'slice-2', type: 'slice', label: 'View Available Rooms', parentId: 'aggregate-1' },
        { id: 'view-1', type: 'view', label: 'AvailableRoomsView', parentId: 'slice-2' },
        { id: 'slice-3', type: 'slice', label: 'Check Out Guest', parentId: 'aggregate-1' },
        { id: 'command-2', type: 'command', label: 'CheckOutGuest', parentId: 'slice-3' },
        { id: 'event-2', type: 'event', label: 'GuestCheckedOut', parentId: 'slice-3' },
        { id: 'slice-4', type: 'slice', label: 'Send Confirmation Email', parentId: 'aggregate-1' },
        { id: 'view-2', type: 'view', label: 'PendingConfirmationsView', parentId: 'slice-4' },
        { id: 'auto-1', type: 'automation', label: 'ConfirmationEmailReactor', parentId: 'slice-4' },
        { id: 'event_copy-1', type: 'event_copy', label: 'RoomReserved', parentId: 'slice-4', copy_of: 'event-1' },
        { id: 'slice-5', type: 'slice', label: 'View Unconfirmed Reservations', parentId: 'aggregate-1' },
        { id: 'view-3', type: 'view', label: 'UnconfirmedReservationsView', parentId: 'slice-5' },
        { id: 'event_copy-3', type: 'event_copy', label: 'RoomReserved', parentId: 'slice-5', copy_of: 'event-1' },
        { id: 'event_copy-4', type: 'event_copy', label: 'GuestCheckedOut', parentId: 'slice-5', copy_of: 'event-2' },
        { id: 'view_copy-4', type: 'view_copy', label: 'ArchivedStaysView', parentId: 'slice-5', copy_of: 'view-4' },
        { id: 'slice-6', type: 'slice', label: 'View Archived Stays', parentId: 'aggregate-1' },
        { id: 'view-4', type: 'view', label: 'ArchivedStaysView', parentId: 'slice-6' },
      ],
      edges: [
        { source: 'command-1', target: 'event-1', type: 'flow' },
        { source: 'view-1', target: 'shows-1', type: 'reads' },
        { source: 'shows-1', target: 'command-1', type: 'shows_command' },
        { source: 'event-1', target: 'view-1', type: 'subscription' },
        { source: 'event-2', target: 'view-1', type: 'subscription' },
        { source: 'command-2', target: 'event-2', type: 'flow' },
        { source: 'event_copy-1', target: 'view-2', type: 'subscription' },
        { source: 'event_copy-1', target: 'auto-1', type: 'automation_trigger' },
        { source: 'view-2', target: 'auto-1', type: 'reads' },
        { source: 'event_copy-3', target: 'view-3', type: 'subscription' },
        { source: 'event_copy-4', target: 'view-3', type: 'subscription' },
      ],
    };
  }

  async function showReservations() {
    globalThis.INITIAL_DATA = { diagram: reservationsDiagram() };
    await startViewer();
  }

  it('highlights the event, each copy of it and the node at the other end of each of their arrows, and no other node', async () => {
    await showReservations();

    openFieldEditorFor('event-1');

    expect(highlightedBlocks())
      .toEqual(['auto-1', 'command-1', 'event-1', 'event_copy-1', 'event_copy-3', 'view-1', 'view-2', 'view-3']);
  });

  it.each([
    ['command-1', ['command-1']],
    ['event-1', ['event-1', 'event_copy-1', 'event_copy-3']],
    ['event-2', ['event-2', 'event_copy-4']],
    ['view-1', ['view-1']],
    ['view-3', ['view-3']],
    ['auto-1', ['auto-1']],
  ])('highlights besides %s exactly the ends of the arrows it keeps at full strength', async (nodeId, element) => {
    await showReservations();

    openFieldEditorFor(nodeId);

    const ends = arrowsAtFullStrength().flatMap((edgeId) => edgeId.split('--'));
    expect(highlightedBlocks()).toEqual([...new Set([...element, ...ends])].sort());
  });

  it('highlights a copy at the other end where the diagram draws it, and not the element it copies', async () => {
    await showReservations();

    openFieldEditorFor('view-3');

    expect(highlightedBlocks()).toEqual(['event_copy-3', 'event_copy-4', 'view-3']);
  });

  it('highlights the node and each copy of it alone when no arrow touches them', async () => {
    await showReservations();

    openFieldEditorFor('view-4');

    expect(highlightedBlocks()).toEqual(['view-4', 'view_copy-4']);
  });

  it('moves the highlight and the dim to the node whose field editor opens next', async () => {
    await showReservations();
    openFieldEditorFor('event-1');

    openFieldEditorFor('command-2');

    expect({ highlighted: highlightedBlocks(), arrows: arrowsAtFullStrength() })
      .toEqual({ highlighted: ['command-2', 'event-2'], arrows: ['command-2--event-2'] });
  });

  it.each([
    ['Escape', pressEscape],
    ['the close button of the field editor', () => document.getElementById('dp-close').click()],
    ['a click on the canvas', () => fireMouse(document.getElementById('diagram-canvas'), 'click')],
  ])('leaves no node highlighted and no arrow dim after %s', async (_, clear) => {
    await showReservations();
    openFieldEditorFor('event-1');

    clear();

    expect({ highlighted: highlightedBlocks(), dimsArrows: dimsArrows() }).toEqual({ highlighted: [], dimsArrows: false });
  });

  it('sends no edit and leaves the source panel as it is', async () => {
    globalThis.INITIAL_DATA = null;
    parseResult = { diagnostics: [], diagram: reservationsDiagram() };
    await startViewer();
    deliverFile({ name: 'hotel.emod', path: '/models/hotel.emod', content: billingSource });
    await flush();
    const before = platform.applyDiagram.mock.calls.length;

    openFieldEditorFor('event-1');
    await flush();

    expect({
      highlighted: highlightedBlocks().length,
      applies: platform.applyDiagram.mock.calls.length,
      source: document.getElementById('source-input').value,
    }).toEqual({ highlighted: 8, applies: before, source: billingSource });
  });
});

describe('selecting a node with a click', () => {
  async function showEveryKind() {
    globalThis.INITIAL_DATA = { diagram: everyKindDiagram() };
    await startViewer();
  }

  async function openEveryKindWithFields() {
    const diagram = everyKindDiagram();
    diagram.nodes.find((n) => n.id === 'command-1').fields = [{ name: 'amount', type: 'int', modifier: 'required' }];
    diagram.nodes.find((n) => n.id === 'event-1').fields = [{ name: 'amount', type: 'int', modifier: 'required' }];
    globalThis.INITIAL_DATA = null;
    parseResult = { diagnostics: [], diagram };
    await startViewer();
    deliverFile({ name: 'billing.emod', path: '/models/billing.emod', content: billingSource });
    await flush();
  }

  const applies = () => platform.applyDiagram.mock.calls.length;

  it.each([
    ['a shows box', 'shows-1'],
    ['a command', 'command-1'],
    ['an event', 'event-1'],
    ['a view', 'view-1'],
    ['an automation', 'automation-1'],
    ['a translation', 'translation-1'],
  ])('gives %s the arrows at full strength and the highlight of its field editor, and leaves the field editor shut', async (_, nodeId) => {
    await showEveryKind();
    openFieldEditorFor(nodeId);
    const byFieldEditor = selectionShown();
    pressEscape();

    fireMouse(blockFor(nodeId), 'click');

    expect({ ...selectionShown(), open: fieldEditor().open }).toEqual({ ...byFieldEditor, open: false });
  });

  it('moves the dim and the highlight to a second block it clicks', async () => {
    await showEveryKind();
    fireMouse(blockFor('command-1'), 'click');

    fireMouse(blockFor('translation-1'), 'click');

    expect(selectionShown()).toEqual({
      arrows: ['translation-1--command-3', 'view-1--translation-1'],
      highlighted: ['command-3', 'translation-1', 'view-1'],
    });
  });

  it('closes the field editor of another block and selects the block it clicks', async () => {
    await showEveryKind();
    openFieldEditorFor('command-1');

    fireMouse(blockFor('automation-1'), 'click');

    expect({ open: fieldEditor().open, ...selectionShown() }).toEqual({
      open: false,
      arrows: ['automation-1--command-2', 'event-1--automation-1'],
      highlighted: ['automation-1', 'command-2', 'event-1'],
    });
  });

  it('keeps the field editor open and its selection when the click lands on the block it edits', async () => {
    await showEveryKind();
    openFieldEditorFor('command-1');
    const byFieldEditor = selectionShown();

    fireMouse(blockFor('command-1'), 'click');

    expect({ open: fieldEditor().open, ...selectionShown() }).toEqual({ open: true, ...byFieldEditor });
  });

  it.each([
    ['Escape', pressEscape],
    ['a click on the empty canvas', () => fireMouse(document.getElementById('diagram-canvas'), 'click')],
  ])('leaves no arrow dim and no node highlighted after %s', async (_, clear) => {
    await showEveryKind();
    fireMouse(blockFor('event-1'), 'click');
    const selected = { highlighted: highlightedBlocks().length > 0, dimsArrows: dimsArrows() };

    clear();

    expect({ selected, highlighted: highlightedBlocks(), dimsArrows: dimsArrows() })
      .toEqual({ selected: { highlighted: true, dimsArrows: true }, highlighted: [], dimsArrows: false });
  });

  // jsdom sends no click after a mouseup, and a browser does.
  function pressAndRelease(from, to) {
    const canvas = document.getElementById('diagram-canvas');
    fireMouseAt(canvas, 'mousedown', from.x, from.y);
    fireMouseAt(document, 'mousemove', to.x, to.y);
    fireMouseAt(document, 'mouseup', to.x, to.y);
    fireMouseAt(canvas, 'click', to.x, to.y);
  }

  it('keeps the selection through a pan of the canvas as short as a drag, and clears it on a press and a release closer together', async () => {
    await showEveryKind();
    fireMouse(blockFor('event-1'), 'click');
    const selected = selectionShown();

    pressAndRelease({ x: 100, y: 100 }, { x: 100 + DRAG_THRESHOLD, y: 100 });
    const afterPan = selectionShown();
    pressAndRelease({ x: 100, y: 100 }, { x: 100 + DRAG_THRESHOLD - 1, y: 100 });

    expect({ afterPan, afterClick: { highlighted: highlightedBlocks(), dimsArrows: dimsArrows() } })
      .toEqual({ afterPan: selected, afterClick: { highlighted: [], dimsArrows: false } });
  });

  it.each([
    ['a click on another block', () => fireMouse(blockFor('event-1'), 'click')],
    ['a click on the empty canvas', () => fireMouse(document.getElementById('diagram-canvas'), 'click')],
    ['Escape', pressEscape],
  ])('changes nothing on %s while a field of the open field editor holds the focus, and writes the typed value to that node only', async (_, gesture) => {
    await openEveryKindWithFields();
    openFieldEditorFor('command-1');
    const byFieldEditor = selectionShown();
    const field = document.querySelector('#dp-content .dp-field-name-input[data-idx="0"]');
    field.focus();
    field.value = 'total';

    gesture();
    const afterClick = { open: fieldEditor().open, header: document.querySelector('#dp-content .dp-header').textContent, ...selectionShown() };
    field.blur();
    await flush();

    expect({ afterClick, command: sentFieldNames('command-1'), event: sentFieldNames('event-1') }).toEqual({
      afterClick: { open: true, header: 'TakePayment (command)', ...byFieldEditor },
      command: ['total'],
      event: ['amount'],
    });
  });

  it('sends no edit and leaves the source panel as it is', async () => {
    await openEveryKindWithFields();
    const before = applies();

    fireMouse(blockFor('event-1'), 'click');
    await flush();

    expect({
      highlighted: highlightedBlocks().length > 0,
      applies: applies(),
      source: document.getElementById('source-input').value,
    }).toEqual({ highlighted: true, applies: before, source: billingSource });
  });
});

describe('selecting a node from outside the canvas', () => {
  function diagramWithCopyAndSecondAppearance() {
    const diagram = everyKindDiagram();
    const original = diagram.nodes.findIndex((n) => n.id === 'event-1');
    diagram.nodes.splice(original, 0,
      { id: 'event_copy-1', type: 'event_copy', label: 'PaymentTaken', parentId: 'slice-4', copy_of: 'event-1' });
    diagram.nodes.push(
      { id: 'slice-5', type: 'slice', label: 'Reorder', parentId: 'aggregate-1' },
      { id: 'shows-2', type: 'shows', label: 'CheckoutForm', parentId: 'slice-5' },
    );
    return diagram;
  }

  async function showWithPageStore() {
    let pageStore = null;
    platform.mountAIPanel.mockImplementationOnce((s) => { pageStore = s; });
    globalThis.INITIAL_DATA = { diagram: diagramWithCopyAndSecondAppearance() };
    await startViewer();
    return pageStore;
  }

  function centredOn(nodeId) {
    const canvas = document.getElementById('diagram-canvas');
    const [, offsetX, offsetY, scale] = /translate\(([-\d.]+), ([-\d.]+)\) scale\(([-\d.]+)\)/
      .exec(viewportTransform()).map(Number);
    const box = blockFor(nodeId).querySelector('rect');
    const [vx, vy, vw, vh] = canvas.getAttribute('viewBox').split(' ').map(Number);
    const centreX = (Number(box.getAttribute('x')) + Number(box.getAttribute('width')) / 2) * scale + offsetX;
    const centreY = (Number(box.getAttribute('y')) + Number(box.getAttribute('height')) / 2) * scale + offsetY;
    return Math.abs(centreX - (vx + vw / 2)) < 0.01 && Math.abs(centreY - (vy + vh / 2)) < 0.01;
  }

  it('gives an event the arrows at full strength and the highlight of a click on it, leaves the field editor shut, and moves the canvas to it', async () => {
    const store = await showWithPageStore();
    fireMouse(blockFor('event-1'), 'click');
    const byClick = selectionShown();
    pressEscape();
    const centredBefore = centredOn('event-1');

    bus.emit('node:select', { store, kind: 'event', name: 'PaymentTaken' });

    expect({ ...selectionShown(), open: fieldEditor().open, centredBefore, centred: centredOn('event-1') })
      .toEqual({ ...byClick, open: false, centredBefore: false, centred: true });
  });

  it('selects the element, never a copy of it, when a copy comes first in the document', async () => {
    const store = await showWithPageStore();

    bus.emit('node:select', { store, kind: 'event', name: 'PaymentTaken' });

    expect({ selected: store.interaction.selectedNodeId, centred: centredOn('event-1'), copyHighlighted: highlightedBlocks().includes('event_copy-1') })
      .toEqual({ selected: 'event-1', centred: true, copyHighlighted: true });
  });

  it('selects the first appearance of a screen in the order of the slices, and highlights each appearance', async () => {
    const store = await showWithPageStore();

    bus.emit('node:select', { store, kind: 'screen', name: 'CheckoutForm' });

    expect({ selected: store.interaction.selectedNodeId, highlighted: highlightedBlocks() })
      .toEqual({ selected: 'shows-1', highlighted: ['command-1', 'shows-1', 'shows-2', 'view-1'] });
  });

  it.each([
    ['invariant', 'PaymentTakenOnce'],
    ['external_system', 'Card Gateway'],
    ['context', 'Payments'],
    ['shows', 'CheckoutForm'],
    ['event', 'PaymentVoided'],
  ])('changes nothing for the kind %s and the name %s, and keeps the selection that was there', async (kind, name) => {
    const store = await showWithPageStore();
    fireMouse(blockFor('command-1'), 'click');
    const before = { ...selectionShown(), selected: store.interaction.selectedNodeId, transform: viewportTransform() };

    bus.emit('node:select', { store, kind, name });

    expect({ ...selectionShown(), selected: store.interaction.selectedNodeId, transform: viewportTransform() })
      .toEqual({ ...before, selected: 'command-1' });
  });

  it('changes nothing for an element in a slice that the visibility tree hides, and keeps the selection that was there', async () => {
    const store = await showWithPageStore();
    document.getElementById('visibility-toggle').click();
    hideFromVisibilityTree('slice-4');
    fireMouse(blockFor('command-1'), 'click');
    const before = { ...selectionShown(), selected: store.interaction.selectedNodeId, transform: viewportTransform() };

    bus.emit('node:select', { store, kind: 'translation', name: 'PaymentImport' });

    expect({ hidden: blockFor('translation-1'), ...selectionShown(), selected: store.interaction.selectedNodeId, transform: viewportTransform() })
      .toEqual({ hidden: null, ...before, selected: 'command-1' });
  });

  it('selects an element whose original a hidden slice holds as a click on its drawn copy does, and moves the canvas to the copy', async () => {
    const store = await showWithPageStore();
    document.getElementById('visibility-toggle').click();
    hideFromVisibilityTree('slice-1');
    fireMouse(blockFor('event_copy-1'), 'click');
    const byClick = { ...selectionShown(), selected: store.interaction.selectedNodeId };
    pressEscape();

    bus.emit('node:select', { store, kind: 'event', name: 'PaymentTaken' });

    expect({ ...selectionShown(), selected: store.interaction.selectedNodeId, centred: centredOn('event_copy-1') })
      .toEqual({ ...byClick, selected: 'event-1', centred: true });
  });

  it('changes nothing while a field of the open field editor holds the focus, and writes the typed value to that node only', async () => {
    let store = null;
    platform.mountAIPanel.mockImplementationOnce((s) => { store = s; });
    const diagram = diagramWithCopyAndSecondAppearance();
    diagram.nodes.find((n) => n.id === 'command-1').fields = [{ name: 'amount', type: 'int', modifier: 'required' }];
    diagram.nodes.find((n) => n.id === 'event-1').fields = [{ name: 'amount', type: 'int', modifier: 'required' }];
    globalThis.INITIAL_DATA = null;
    parseResult = { diagnostics: [], diagram };
    await startViewer();
    deliverFile({ name: 'billing.emod', path: '/models/billing.emod', content: billingSource });
    await flush();
    openFieldEditorFor('command-1');
    const before = { ...selectionShown(), transform: viewportTransform() };
    const field = document.querySelector('#dp-content .dp-field-name-input[data-idx="0"]');
    field.focus();
    field.value = 'total';

    bus.emit('node:select', { store, kind: 'event', name: 'PaymentTaken' });
    const after = { open: fieldEditor().open, header: document.querySelector('#dp-content .dp-header').textContent, ...selectionShown(), transform: viewportTransform() };
    field.blur();
    await flush();

    expect({ after, command: sentFieldNames('command-1'), event: sentFieldNames('event-1') }).toEqual({
      after: { open: true, header: 'TakePayment (command)', ...before },
      command: ['total'],
      event: ['amount'],
    });
  });

  it('sends no edit and leaves the source panel as it is', async () => {
    let store = null;
    platform.mountAIPanel.mockImplementationOnce((s) => { store = s; });
    globalThis.INITIAL_DATA = null;
    parseResult = { diagnostics: [], diagram: diagramWithCopyAndSecondAppearance() };
    await startViewer();
    deliverFile({ name: 'billing.emod', path: '/models/billing.emod', content: billingSource });
    await flush();
    const before = platform.applyDiagram.mock.calls.length;

    bus.emit('node:select', { store, kind: 'event', name: 'PaymentTaken' });
    await flush();

    expect({
      selected: store.interaction.selectedNodeId,
      applies: platform.applyDiagram.mock.calls.length,
      source: document.getElementById('source-input').value,
    }).toEqual({ selected: 'event-1', applies: before, source: billingSource });
  });
});

describe('the page above the diagram', () => {
  it('shows nothing of an actor node that an older document still carries, and still draws the rest', async () => {
    globalThis.INITIAL_DATA = null;
    const diagram = billingDiagram();
    diagram.nodes.unshift({ id: 'actor-1', type: 'actor', label: 'Guest', parentId: null });
    parseResult = { diagnostics: [], diagram: diagram };
    await startViewer();
    deliverFile({ name: 'billing.emod', path: '/models/billing.emod', content: billingSource });
    await flush();

    expect(canvasMarkup()).toContain('TakePayment');
    expect(document.body.textContent).not.toContain('Guest');
    expect(document.body.textContent).not.toContain('Actors');
  });

  it('draws no box for a trigger node that an older document still carries, and still draws the rest', async () => {
    globalThis.INITIAL_DATA = null;
    const diagram = billingDiagram();
    const slice = diagram.nodes.find((n) => n.type === 'slice');
    diagram.nodes.push({ id: 'trigger-1', type: 'trigger', label: 'Checkout Form', parentId: slice.id, reads: ['PaymentsView'] });
    parseResult = { diagnostics: [], diagram: diagram };
    await startViewer();
    deliverFile({ name: 'billing.emod', path: '/models/billing.emod', content: billingSource });
    await flush();

    expect(canvasMarkup()).toContain('TakePayment');
    expect(document.querySelector('[data-node-id="trigger-1"]')).toBeNull();
    expect(canvasMarkup()).not.toContain('Checkout Form');
  });

  it('holds the diagram canvas and no bar of actors', () => {
    const page = readFileSync(resolve(__dirname, '../static/viewer.html'), 'utf-8');

    expect(page).toContain('<svg id="diagram-canvas"');
    expect(page).not.toMatch(/actor-annotations|actor-badge/);
  });
});

describe('a file the host opens', () => {
  const billingSource = 'emod = 1\n\nmodel "Billing" {\n}\n';

  async function openFile(file) {
    await startViewer();
    deliverFile(file);
    await flush();
  }

  it('renders it with no further click, exactly as the same text pasted and rendered does', async () => {
    globalThis.INITIAL_DATA = null;
    parseResult = { diagnostics: [], diagram: billingDiagram() };

    await openFile({ name: 'billing.emod', path: '/models/billing.emod', content: billingSource });
    const opened = {
      canvas: document.getElementById('diagram-canvas').innerHTML,
      modelName: document.getElementById('model-name-display').textContent,
      nodes: document.getElementById('stat-nodes').textContent,
    };

    document.body.innerHTML = '';
    await startViewer();
    document.getElementById('source-input').value = billingSource;
    document.getElementById('render-btn').click();
    await flush();

    expect(opened.canvas).toBe(document.getElementById('diagram-canvas').innerHTML);
    expect(opened.modelName).toBe(document.getElementById('model-name-display').textContent);
    expect(opened.nodes).toBe(document.getElementById('stat-nodes').textContent);
    expect(opened.canvas).toContain('TakePayment');
  });

  it('puts its source in the panel, so the panel and the canvas show one model', async () => {
    globalThis.INITIAL_DATA = null;
    parseResult = { diagnostics: [], diagram: billingDiagram() };

    await openFile({ name: 'billing.emod', path: '/models/billing.emod', content: billingSource });

    expect(document.getElementById('source-input').value).toBe(billingSource);
  });

  it('opens a file with validation errors, listing them as pasted source with the same errors does', async () => {
    globalThis.INITIAL_DATA = null;
    parseResult = {
      diagnostics: [{ file: 'billing.emod', line: 3, message: 'unrecognized keyword', severity: 'error' }],
      diagram: billingDiagram(),
    };

    await openFile({ name: 'billing.emod', path: '/models/billing.emod', content: billingSource });

    expect(document.getElementById('diagram-canvas').innerHTML).toContain('TakePayment');
    expect(document.getElementById('diagnostics-badge').textContent).toBe('1 error');
    expect(document.getElementById('diagnostics-list').textContent).toContain('unrecognized keyword');
    expect(document.getElementById('diagnostics-panel').classList.contains('hidden')).toBe(false);
  });

  it('names the window after the file rather than the model inside it', async () => {
    globalThis.INITIAL_DATA = null;
    parseResult = { diagnostics: [], diagram: billingDiagram() };

    await openFile({ name: 'billing.emod', path: '/models/billing.emod', content: billingSource });

    expect(windowTitle).toBe('billing.emod — Emod Diagram Viewer');
  });

  it('shows the full path in the bar that is always on screen', async () => {
    globalThis.INITIAL_DATA = null;
    parseResult = { diagnostics: [], diagram: billingDiagram() };

    await openFile({ name: 'billing.emod', path: '/Users/me/models/billing.emod', content: billingSource });

    const bar = document.getElementById('stat-file');
    expect(bar.textContent).toContain('/Users/me/models/billing.emod');
    // The bar truncates a path wider than the space left in it, so the tooltip
    // is the only place the whole path stays readable.
    expect(bar.title).toBe('/Users/me/models/billing.emod');
    // jsdom has no layout, so being on screen can only be checked through the
    // class viewer.html styles as display:none. Asserting the text alone passes
    // with the bar hidden.
    expect(bar.classList.contains('hidden')).toBe(false);
  });

  it('keeps the bar hidden until a file is open, so the browser viewer shows no empty stat', async () => {
    globalThis.INITIAL_DATA = { diagram: billingDiagram() };

    await startViewer();

    expect(document.getElementById('stat-file').classList.contains('hidden')).toBe(true);
  });

});

describe('what the window names', () => {
  const billingSource = 'emod = 1\n\nmodel "Billing" {\n}\n';

  it('keeps naming the model on screen when a delivered file will not render', async () => {
    globalThis.INITIAL_DATA = null;
    parseResult = { diagnostics: [], diagram: billingDiagram() };
    await startViewer();
    deliverFile({ name: 'billing.emod', path: '/models/billing.emod', content: billingSource });
    await flush();

    deliverFile({ name: 'empty.emod', path: '/models/empty.emod', content: '   ' });
    await flush();

    expect(windowTitle).toBe('billing.emod — Emod Diagram Viewer');
    expect(document.getElementById('stat-file').textContent).toContain('/models/billing.emod');
    expect(document.getElementById('diagram-canvas').innerHTML).toContain('TakePayment');
  });

  // A dropped file is a file the model came from, so the window takes its name.
  // A drop the page reads itself yields contents and no location, which is what
  // the browser build gets — so there is no path to show and none to save back
  // to. A host that resolves the drop supplies one, and the leaves above cover
  // that.
  it('names a file the page read from a drop, and hides the path such a drop lacks', async () => {
    globalThis.INITIAL_DATA = null;
    parseResult = { diagnostics: [], diagram: billingDiagram() };
    await startViewer();
    deliverFile({ name: 'billing.emod', path: '/models/billing.emod', content: billingSource });
    await flush();

    const dropped = new File([''], 'hotel.emod');
    dropped._content = 'emod = 1\n\nmodel "Hotel" {\n}\n';
    parseResult = { diagnostics: [], diagram: { ...billingDiagram(), model_name: 'Hotel' } };
    fireDrop(document.getElementById('data-panel-body'), dropped);
    await flush();
    await flush();

    expect(windowTitle).toBe('hotel.emod — Emod Diagram Viewer');
    expect(document.getElementById('stat-file').classList.contains('hidden')).toBe(true);
  });

  // A file stays open across edits, the way it does in a text editor: the panel
  // is that file's text, whatever has been typed into it, and Save writes back
  // there. Only another file arriving replaces it.
  it('keeps naming the opened file after its source is edited and re-rendered', async () => {
    globalThis.INITIAL_DATA = null;
    parseResult = { diagnostics: [], diagram: billingDiagram() };
    await startViewer();
    deliverFile({ name: 'billing.emod', path: '/models/billing.emod', content: billingSource });
    await flush();

    parseResult = { diagnostics: [], diagram: { ...billingDiagram(), model_name: 'Hotel' } };
    document.getElementById('source-input').value = 'emod = 1\n\nmodel "Hotel" {\n}\n';
    document.getElementById('render-btn').click();
    await flush();

    expect(windowTitle).toBe('billing.emod — Emod Diagram Viewer');
    expect(document.getElementById('stat-file').textContent).toContain('/models/billing.emod');
  });

  it('keeps naming a file whose line endings the panel rewrote', async () => {
    globalThis.INITIAL_DATA = null;
    parseResult = { diagnostics: [], diagram: billingDiagram() };
    await startViewer();
    const delivered = 'emod = 1\r\n\r\nmodel "Billing" {\r\n}\r\n';
    deliverFile({ name: 'crlf.emod', path: '/models/crlf.emod', content: delivered });
    await flush();

    // The panel normalises CR/CRLF to LF on the way in, so its text is no longer
    // what the file delivered — which is exactly what an identity rule built on
    // comparing the two would trip over.
    expect(document.getElementById('source-input').value).not.toBe(delivered);
    expect(document.getElementById('source-input').value).toBe('emod = 1\n\nmodel "Billing" {\n}\n');

    document.getElementById('render-btn').click();
    await flush();

    expect(windowTitle).toBe('crlf.emod — Emod Diagram Viewer');
    expect(document.getElementById('stat-file').textContent).toContain('/models/crlf.emod');
  });

  it('stops naming a file whose failed open would otherwise have claimed the panel', async () => {
    globalThis.INITIAL_DATA = null;
    parseResult = { diagnostics: [], diagram: billingDiagram() };
    await startViewer();
    deliverFile({ name: 'billing.emod', path: '/models/billing.emod', content: billingSource });
    await flush();

    parseQueue = [Promise.reject(new Error('unparseable'))];
    deliverFile({ name: 'broken.emod', path: '/models/broken.emod', content: 'emod = 1\nnot a model\n' });
    await flush();

    parseResult = { diagnostics: [], diagram: { ...billingDiagram(), model_name: 'Hotel' } };
    document.getElementById('render-btn').click();
    await flush();

    // broken.emod never rendered, so it never became the open file — the render
    // that follows must not inherit its name.
    expect(windowTitle).toBe('billing.emod — Emod Diagram Viewer');
    expect(document.getElementById('stat-file').textContent).toContain('/models/billing.emod');
  });
});

describe('a file the host read but the pipeline will not render', () => {
  async function openThenDeliver(second, beforeSecond) {
    globalThis.INITIAL_DATA = null;
    parseResult = { diagnostics: [], diagram: billingDiagram() };
    await startViewer();
    deliverFile({ name: 'billing.emod', path: '/models/billing.emod', content: 'emod = 1\n\nmodel "Billing" {\n}\n' });
    await flush();
    expect(document.getElementById('data-panel').classList.contains('collapsed')).toBe(true);
    if (beforeSecond) beforeSecond();
    deliverFile(second);
    await flush();
  }

  it('opens the panel holding the reason, so choosing a file never looks like nothing happened', async () => {
    await openThenDeliver({ name: 'empty.emod', path: '/models/empty.emod', content: '   ' });

    expect(document.getElementById('data-panel').classList.contains('collapsed')).toBe(false);
    expect(document.getElementById('render-status').className).toContain('error');
  });

  it('names the file rather than repeating a message written for someone who pressed Render', async () => {
    await openThenDeliver({ name: 'empty.emod', path: '/models/empty.emod', content: '   ' });

    expect(document.getElementById('render-status').textContent).toContain('empty.emod is empty');
    expect(document.getElementById('render-status').textContent).not.toContain('no source');
  });

  it('holds its reason against a render still in flight when the failure arrives', async () => {
    globalThis.INITIAL_DATA = null;
    parseResult = { diagnostics: [], diagram: billingDiagram() };
    await startViewer();

    let answerSlow;
    parseQueue = [new Promise(function(resolve) { answerSlow = resolve; })];
    document.getElementById('source-input').value = 'context Slow {}';
    document.getElementById('render-btn').click();
    await flush();

    deliverFile({ error: 'reading /models/gone.emod: no such file or directory' });
    await flush();

    answerSlow({ diagnostics: [], diagram: billingDiagram() });
    await flush();

    // The slow render resolving last must not paint over the failure, nor
    // re-collapse the panel that is the only place it can be read.
    expect(document.getElementById('render-status').textContent).toContain('no such file or directory');
    expect(document.getElementById('data-panel').classList.contains('collapsed')).toBe(false);
  });

  it('leaves the panel holding the model on screen, which the title and the path still name', async () => {
    await openThenDeliver({ name: 'broken.emod', path: '/models/broken.emod', content: 'emod = 1\nnot a model\n' }, () => {
      parseQueue = [Promise.reject(new Error('unparseable'))];
    });

    expect(document.getElementById('source-input').value).toBe('emod = 1\n\nmodel "Billing" {\n}\n');
    expect(windowTitle).toBe('billing.emod — Emod Diagram Viewer');
    expect(document.getElementById('stat-file').textContent).toContain('/models/billing.emod');
  });
});

describe('a file the host could not read', () => {
  async function openThenFail() {
    globalThis.INITIAL_DATA = null;
    parseResult = { diagnostics: [], diagram: billingDiagram() };
    await startViewer();
    deliverFile({ name: 'billing.emod', path: '/models/billing.emod', content: 'emod = 1\n' });
    await flush();
    deliverFile({ error: 'reading /models/gone.emod: no such file or directory' });
    await flush();
  }

  it('reports the reason it was given, rather than a failure of its own wording', async () => {
    await openThenFail();

    expect(document.getElementById('render-status').textContent)
      .toContain('reading /models/gone.emod: no such file or directory');
    expect(document.getElementById('render-status').className).toContain('error');
  });

  it('opens the panel holding that reason, which a render had collapsed', async () => {
    await openThenFail();

    expect(document.getElementById('data-panel').classList.contains('collapsed')).toBe(false);
  });

  it('leaves the diagram, the model name and the path showing the model already open', async () => {
    await openThenFail();

    expect(document.getElementById('diagram-canvas').innerHTML).toContain('TakePayment');
    expect(document.getElementById('model-name-display').textContent).toBe('Billing');
    expect(document.getElementById('stat-file').textContent).toContain('/models/billing.emod');
    expect(windowTitle).toBe('billing.emod — Emod Diagram Viewer');
  });

  it('leaves the source panel holding the model already open, not the file it could not read', async () => {
    await openThenFail();

    expect(document.getElementById('source-input').value).toBe('emod = 1\n');
  });
});

describe('saving the model', () => {
  it('writes to the open file itself, asking the host for no location', async () => {
    await openBilling();

    await save();

    expect(savedFile.path).toBe('/models/billing.emod');
    expect(savedFile.content).toBe('emod = 1\n\nmodel "Billing" {\n}\n');
  });

  it('hands over the panel source rather than the model re-serialised from the diagram', async () => {
    await openBilling('emod = 1\n// how a payment is taken\nmodel "Billing"\n');

    await save();

    expect(savedFile.content).toContain('// how a payment is taken');
  });

  // The panel is a textarea, whose value normalises every CRLF to a bare LF, so
  // handing over what it holds would rewrite every line ending in the file.
  it('gives back exactly the bytes a CRLF file arrived with when nothing was edited', async () => {
    await openBilling(crlfSource);
    expect(document.getElementById('source-input').value).not.toBe(crlfSource);

    await save();

    expect(savedFile.content).toBe(crlfSource);
  });

  it('asks the host for a location when no file is open, and suggests a name from the model', async () => {
    await startEmpty();
    document.getElementById('source-input').value = 'emod = 1\n\nmodel "Billing" {\n}\n';
    document.getElementById('render-btn').click();
    await flush();
    saveAnswer = { name: 'hotel.emod', path: '/models/hotel.emod' };

    await save();

    expect(savedFile.path).toBe('');
    expect(savedFile.name).toBe('Billing.emod');
  });

  it('adopts the location the host chose as the open file, naming the window and the bar', async () => {
    await startEmpty();
    document.getElementById('source-input').value = 'emod = 1\n\nmodel "Billing" {\n}\n';
    saveAnswer = { name: 'hotel.emod', path: '/models/hotel.emod' };

    await save();

    expect(windowTitle).toBe('hotel.emod — Emod Diagram Viewer');
    expect(document.getElementById('stat-file').textContent).toContain('/models/hotel.emod');
    expect(document.getElementById('stat-file').classList.contains('hidden')).toBe(false);
  });

  it('writes to the adopted location without asking again', async () => {
    await startEmpty();
    document.getElementById('source-input').value = 'emod = 1\n\nmodel "Billing" {\n}\n';
    saveAnswer = { name: 'hotel.emod', path: '/models/hotel.emod' };
    await save();

    saveAnswer = null;
    await save();

    expect(savedFile.path).toBe('/models/hotel.emod');
  });

  it('asks for a location on a save-to-a-new-location even with a file open', async () => {
    await openBilling();
    saveAnswer = { name: 'copy.emod', path: '/models/copy.emod' };

    await save({ chooseLocation: true });

    expect(savedFile.path).toBe('');
  });

  it('retargets every later save to what a save-to-a-new-location chose', async () => {
    await openBilling();
    saveAnswer = { name: 'copy.emod', path: '/models/copy.emod' };
    await save({ chooseLocation: true });

    saveAnswer = null;
    await save();

    expect(savedFile.path).toBe('/models/copy.emod');
    expect(windowTitle).toBe('copy.emod — Emod Diagram Viewer');
  });

  it('changes nothing when the host answers no location', async () => {
    await openBilling();
    saveAnswer = null;

    await save({ chooseLocation: true });

    expect(windowTitle).toBe('billing.emod — Emod Diagram Viewer');
    expect(document.getElementById('stat-file').textContent).toContain('/models/billing.emod');
    expect(document.getElementById('save-status').classList.contains('hidden')).toBe(true);
  });

  it('still writes to the file itself after a cancelled save-to-a-new-location', async () => {
    await openBilling();
    saveAnswer = null;
    await save({ chooseLocation: true });

    await save();

    expect(savedFile.path).toBe('/models/billing.emod');
  });

  // The status area inside the source panel is off screen whenever a successful
  // render has collapsed it, and collapsing or revealing the panel on the app's
  // most frequent keystroke would rearrange the window under the user.
  it('confirms in the bar that stays on screen, leaving the source panel as it was', async () => {
    await openBilling();
    saveAnswer = { name: 'billing.emod', path: '/models/billing.emod' };
    expect(document.getElementById('data-panel').classList.contains('collapsed')).toBe(true);

    await save();

    const status = document.getElementById('save-status');
    expect(status.textContent).toContain('Saved');
    expect(status.classList.contains('hidden')).toBe(false);
    expect(document.getElementById('data-panel').classList.contains('collapsed')).toBe(true);
  });

  it('stops claiming the model is saved once it has been rendered again', async () => {
    await openBilling();
    saveAnswer = { name: 'billing.emod', path: '/models/billing.emod' };
    await save();
    expect(document.getElementById('save-status').classList.contains('hidden')).toBe(false);

    document.getElementById('source-input').value = 'emod = 1\n\nmodel "Hotel" {\n}\n';
    document.getElementById('render-btn').click();
    await flush();

    expect(document.getElementById('save-status').classList.contains('hidden')).toBe(true);
  });

  it('reveals the panel holding the reason a save was refused', async () => {
    await openBilling();
    saveFails = 'writing /models/billing.emod: permission denied';

    await save();

    expect(document.getElementById('data-panel').classList.contains('collapsed')).toBe(false);
    const statusEl = document.getElementById('render-status');
    expect(statusEl.textContent).toContain('permission denied');
    expect(statusEl.className).toContain('error');
  });

  // The bar is the one place a save outcome can be read without expanding
  // anything, so leaving a stale confirmation there would have the window
  // confirming a save it is simultaneously reporting as refused.
  it('refuses to write an empty panel over the open file, rather than emptying it', async () => {
    await openBilling();
    document.getElementById('source-input').value = '   ';

    await save();

    expect(savedFile).toBeNull();
    expect(document.getElementById('save-status').classList.contains('failed')).toBe(true);
    expect(document.getElementById('render-status').textContent).toContain('nothing to save');
  });

  it('refuses to ask for a location for an empty panel, so no chosen file is truncated', async () => {
    globalThis.INITIAL_DATA = null;
    parseResult = { diagnostics: [], diagram: billingDiagram() };
    await startViewer();
    saveAnswer = { name: 'chosen.emod', path: '/models/chosen.emod' };

    await save();

    expect(savedFile).toBeNull();
  });

  // The file adopted after a save has to remember the bytes that were written,
  // or the save after it treats an unedited panel as edited and rewrites every
  // line ending in a file the user never touched.
  it('remembers the bytes it wrote, so the next unedited save reproduces them', async () => {
    const crlf = 'emod = 1\r\n\r\nmodel "Billing" {\r\n}\r\n';
    globalThis.INITIAL_DATA = null;
    parseResult = { diagnostics: [], diagram: billingDiagram() };
    await startViewer();
    deliverFile({ name: 'crlf.emod', path: '/models/crlf.emod', content: crlf });
    await flush();
    saveAnswer = { name: 'copy.emod', path: '/models/copy.emod' };
    await save({ chooseLocation: true });

    saveAnswer = { name: 'copy.emod', path: '/models/copy.emod' };
    await save();

    expect(savedFile.path).toBe('/models/copy.emod');
    expect(savedFile.content).toBe(crlf);
  });

  it('replaces the confirmation in the bar with the refusal, rather than leaving both', async () => {
    await openBilling();
    saveAnswer = { name: 'billing.emod', path: '/models/billing.emod' };
    await save();
    expect(document.getElementById('save-status').textContent).toContain('Saved');

    saveFails = 'writing /models/billing.emod: permission denied';
    await save();

    const bar = document.getElementById('save-status');
    expect(bar.textContent).not.toContain('Saved');
    expect(bar.textContent).toContain('permission denied');
    expect(bar.classList.contains('failed')).toBe(true);
    expect(bar.classList.contains('hidden')).toBe(false);
  });

  it('leaves the model, its name and the save target alone when a save is refused', async () => {
    await openBilling();
    saveFails = 'writing /models/billing.emod: permission denied';
    await save();

    saveFails = null;
    await save();

    expect(windowTitle).toBe('billing.emod — Emod Diagram Viewer');
    expect(document.getElementById('source-input').value).toBe('emod = 1\n\nmodel "Billing" {\n}\n');
    expect(savedFile.path).toBe('/models/billing.emod');
  });
});

describe('a save that overlaps something else', () => {
  it('never writes the arriving file\'s source to the departing file\'s path', async () => {
    await openBilling();
    saveAnswer = { name: 'hotel.emod', path: '/models/hotel.emod' };

    let releaseParse;
    parseQueue = [new Promise((resolve) => { releaseParse = () => resolve({ diagnostics: [], diagram: billingDiagram() }); })];
    deliverFile({ name: 'hotel.emod', path: '/models/hotel.emod', content: 'emod = 1\n\nmodel "Hotel" {\n}\n' });
    await flush();

    const saving = save();
    await flush();
    releaseParse();
    await saving;

    expect(savedFile.content).toBe('emod = 1\n\nmodel "Hotel" {\n}\n');
    expect(savedFile.path).toBe('/models/hotel.emod');
  });

  it('does not let a save still in flight rename the window back to the file it was writing', async () => {
    await openBilling();
    let releaseWrite;
    saveAnswer = { name: 'billing.emod', path: '/models/billing.emod' };
    saveHangs = new Promise((resolve) => { releaseWrite = resolve; });

    const saving = save();
    await flush();
    saveHangs = null;
    deliverFile({ name: 'hotel.emod', path: '/models/hotel.emod', content: 'emod = 1\n\nmodel "Hotel" {\n}\n' });
    await flush();
    releaseWrite();
    await saving;
    await flush();

    expect(windowTitle).toBe('hotel.emod — Emod Diagram Viewer');
    expect(document.getElementById('stat-file').textContent).toContain('/models/hotel.emod');
  });

  it('writes the newer of two overlapping saves last, so the older cannot land on top', async () => {
    await openBilling();
    saveAnswer = { name: 'billing.emod', path: '/models/billing.emod' };
    let releaseFirst;
    saveHangs = new Promise((resolve) => { releaseFirst = resolve; });

    const first = save();
    await flush();
    saveHangs = null;
    document.getElementById('source-input').value = 'emod = 1\nmodel "Newer"\n';
    const second = save();
    await flush();

    // The second write must not have been issued at all yet: two writes in
    // flight together land in whichever order the host finishes them, so
    // asserting only the order they were asked for would pass either way.
    expect(savedContents).toEqual([billingSource]);

    releaseFirst();
    await Promise.all([first, second]);
    await flush();

    expect(savedContents).toEqual([billingSource, 'emod = 1\nmodel "Newer"\n']);
  });

  // Waiting on a single render is not enough: the file that arrives while that
  // render is in flight starts another, and resuming between the two reads the
  // arriving text beside the departing file's path.
  it('waits for a render that only started while it was already waiting', async () => {
    await openBilling();
    saveAnswer = { name: 'hotel.emod', path: '/models/hotel.emod' };

    let releaseFirst;
    parseQueue = [new Promise((resolve) => { releaseFirst = () => resolve({ diagnostics: [], diagram: billingDiagram() }); })];
    document.getElementById('source-input').value = 'emod = 1\nmodel "Edited"\n';
    document.getElementById('render-btn').click();
    await flush();

    const saving = save();
    await flush();

    let releaseSecond;
    parseQueue = [new Promise((resolve) => { releaseSecond = () => resolve({ diagnostics: [], diagram: billingDiagram() }); })];
    deliverFile({ name: 'hotel.emod', path: '/models/hotel.emod', content: 'emod = 1\n\nmodel "Hotel" {\n}\n' });
    await flush();
    releaseFirst();
    await flush();
    releaseSecond();
    await saving;

    expect(savedFile.path).toBe('/models/hotel.emod');
    expect(savedFile.content).toBe('emod = 1\n\nmodel "Hotel" {\n}\n');
  });

  it('does not reopen the panel for a save belonging to a file that is no longer on screen', async () => {
    await openBilling();
    let releaseWrite;
    saveHangs = new Promise((resolve) => { releaseWrite = resolve; });
    saveFails = 'writing /models/billing.emod: permission denied';

    const saving = save();
    await flush();
    saveHangs = null;
    saveFails = null;
    deliverFile({ name: 'hotel.emod', path: '/models/hotel.emod', content: 'emod = 1\n\nmodel "Hotel" {\n}\n' });
    await flush();
    expect(document.getElementById('data-panel').classList.contains('collapsed')).toBe(true);

    saveFails = 'writing /models/billing.emod: permission denied';
    releaseWrite();
    await saving;
    await flush();

    // The bar still says the bytes did not land, naming the file they were for.
    expect(document.getElementById('save-status').textContent).toContain('billing.emod');
    expect(document.getElementById('save-status').classList.contains('failed')).toBe(true);
    expect(document.getElementById('data-panel').classList.contains('collapsed')).toBe(true);
  });

  it('takes the refusal out of the panel once a later save succeeds', async () => {
    await openBilling();
    saveFails = 'writing /models/billing.emod: permission denied';
    await save();
    expect(document.getElementById('render-status').textContent).toContain('permission denied');

    saveFails = null;
    saveAnswer = { name: 'billing.emod', path: '/models/billing.emod' };
    await save();

    expect(document.getElementById('render-status').textContent).not.toContain('permission denied');
    expect(document.getElementById('save-status').textContent).toContain('Saved');
  });

  // The save waits for renders before it starts, so the render it can still
  // collide with is one the user asks for while the write is in flight.
  it('leaves a render the user asked for running when a save is refused', async () => {
    await openBilling();
    let releaseWrite;
    saveHangs = new Promise((resolve) => { releaseWrite = resolve; });

    const saving = save();
    await flush();
    saveHangs = null;
    saveFails = 'writing /models/billing.emod: permission denied';

    let releaseRender;
    parseQueue = [new Promise((resolve) => {
      releaseRender = () => resolve({ diagnostics: [], diagram: { ...billingDiagram(), model_name: 'Rendered' } });
    })];
    document.getElementById('source-input').value = 'emod = 1\nmodel "Rendered"\n';
    document.getElementById('render-btn').click();
    await flush();

    releaseWrite();
    await saving;
    await flush();
    releaseRender();
    await flush();

    // A save that claimed a render number would have discarded this render, and
    // the canvas would still be naming Billing while the panel showed Rendered.
    expect(document.getElementById('model-name-display').textContent).toBe('Rendered');
  });
});

describe('what a save writes', () => {
  const panel = (value, arrived) => ({
    dom: { sourceInput: { value: value } },
    currentFile: arrived === undefined ? null : { name: 'm.emod', path: '/m.emod', content: arrived },
  });

  it('hands back the bytes an unedited file arrived with, whatever the panel did to them', () => {
    const arrived = 'emod = 1\r\n\r\nmodel "Billing" {\r\n}\r\n';

    expect(sourceToSave(panel('emod = 1\n\nmodel "Billing" {\n}\n', arrived))).toBe(arrived);
  });

  it('keeps a CRLF file in its own convention once it has been edited', () => {
    expect(sourceToSave(panel('emod = 1\n\nmodel "Hotel" {\n}\n', 'emod = 1\r\n\r\nmodel "Billing" {\r\n}\r\n')))
      .toBe('emod = 1\r\n\r\nmodel "Hotel" {\r\n}\r\n');
  });

  it('leaves an LF file alone once it has been edited', () => {
    expect(sourceToSave(panel('emod = 1\n\nmodel "Hotel" {\n}\n', 'emod = 1\n\nmodel "Billing" {\n}\n')))
      .toBe('emod = 1\n\nmodel "Hotel" {\n}\n');
  });

  // A textarea normalises a lone CR to LF just as it does a CRLF, so an unedited
  // classic-Mac file still round-trips exactly; only editing one converts it.
  it('gives back a lone-CR file untouched when nothing was edited', () => {
    const arrived = 'emod = 1\r\rmodel "Billing" {\r}\r';

    expect(sourceToSave(panel('emod = 1\n\nmodel "Billing" {\n}\n', arrived))).toBe(arrived);
  });

  it('writes a lone-CR file with LF once it has been edited, having no CRLF to copy', () => {
    expect(sourceToSave(panel('emod = 1\n\nmodel "Hotel" {\n}\n', 'emod = 1\r\rmodel "Billing" {\r}\r')))
      .toBe('emod = 1\n\nmodel "Hotel" {\n}\n');
  });

  it('settles a file of mixed endings on the CRLF it holds, once it has been edited', () => {
    expect(sourceToSave(panel('a\nb\nedited\n', 'a\r\nb\nc\n'))).toBe('a\r\nb\r\nedited\r\n');
  });

  it('gives back a mixed file exactly as it arrived when nothing was edited', () => {
    const arrived = 'a\r\nb\nc\n';

    expect(sourceToSave(panel('a\nb\nc\n', arrived))).toBe(arrived);
  });

  it('hands over the panel as it stands when no file was ever opened', () => {
    expect(sourceToSave(panel('emod = 1\nmodel "Pasted"\n'))).toBe('emod = 1\nmodel "Pasted"\n');
  });

  it('hands over what was typed into a file that arrived empty', () => {
    expect(sourceToSave(panel('emod = 1\n\nmodel "Billing" {\n}\n', ''))).toBe('emod = 1\n\nmodel "Billing" {\n}\n');
  });
});

// The marker answers one question: would what Save writes differ from what the
// open file holds. Save writes the source panel, so these drive the panel and
// the save, and the leaf below them drives everything that is not either.
describe('the window says whether there are unsaved edits', () => {
  it('leaves an opened file unmarked, because nothing typed is nothing to save', async () => {
    await openBilling();

    expect(modifiedReports).toEqual([false]);
  });

  // The panel is a textarea, so it holds LF for a file that arrived with CRLF.
  // Comparing what it holds against the file's own bytes would mark every such
  // file the instant it opened.
  it('leaves a CRLF file unmarked, though the panel rewrote every line ending it arrived with', async () => {
    await openBilling(crlfSource);
    expect(document.getElementById('source-input').value).not.toBe(crlfSource);

    expect(modifiedReports).toEqual([false]);
  });

  // A dropped file is on disk exactly as it arrived, so nothing about it is
  // unsaved — and when the page read it itself there is no location to write it
  // back to either.
  it('leaves a freshly dropped model unmarked, having changed nothing about it', async () => {
    globalThis.INITIAL_DATA = null;
    parseResult = { diagnostics: [], diagram: billingDiagram() };
    await startViewer();

    const dropped = new File([''], 'hotel.emod');
    dropped._content = 'emod = 1\n\nmodel "Hotel" {\n}\n';
    fireDrop(document.getElementById('data-panel-body'), dropped);
    await flush();
    await flush();

    expect(modifiedReports).toEqual([false]);
  });

  it('marks the window as the panel is typed into, with no render asked for', async () => {
    await openBilling();
    const rendersBefore = platform.parseEmod.mock.calls.length;

    typeIntoPanel('emod = 1\n\nmodel "Billing Edited" {\n}\n');

    expect(marked()).toBe(true);
    expect(platform.parseEmod.mock.calls.length).toBe(rendersBefore);
  });

  it('unmarks the window when the panel is edited back to what the file held', async () => {
    await openBilling();
    typeIntoPanel('emod = 1\n\nmodel "Billing Edited" {\n}\n');
    expect(marked()).toBe(true);

    typeIntoPanel(billingSource);

    expect(marked()).toBe(false);
  });

  // A textarea hands back LF for the CRLF the file arrived with, so typing that
  // text is typing the file back exactly, and the window has to say so.
  it('unmarks a CRLF file edited back to the text the panel showed when it opened', async () => {
    await openBilling(crlfSource);
    typeIntoPanel('emod = 1\n\nmodel "Billing Edited" {\n}\n');
    expect(marked()).toBe(true);

    typeIntoPanel(document.getElementById('source-input').value.replace('Billing Edited', 'Billing'));

    expect(marked()).toBe(false);
  });

  it('unmarks the window when a save lands', async () => {
    await openBilling();
    typeIntoPanel('emod = 1\n\nmodel "Billing Edited" {\n}\n');
    saveAnswer = { name: 'billing.emod', path: '/models/billing.emod' };

    await save();

    expect(marked()).toBe(false);
  });

  it('leaves the window marked when the host refuses the save', async () => {
    await openBilling();
    typeIntoPanel('emod = 1\n\nmodel "Billing Edited" {\n}\n');
    saveFails = 'permission denied';
    modifiedReports.length = 0;

    await save();

    expect(savedFile.content).toBe('emod = 1\n\nmodel "Billing Edited" {\n}\n');
    expect(document.getElementById('save-status').textContent).toContain('permission denied');
    expect(modifiedReports).toEqual([true]);
  });

  it('leaves the window marked when the location dialog is cancelled', async () => {
    await startEmpty();
    typeIntoPanel('emod = 1\nmodel "Pasted"\n');
    saveAnswer = null;
    modifiedReports.length = 0;

    await save();

    expect(savedFile.content).toBe('emod = 1\nmodel "Pasted"\n');
    expect(modifiedReports).toEqual([true]);
  });

  it('marks pasted source that has never been saved anywhere', async () => {
    await startEmpty();

    typeIntoPanel('emod = 1\nmodel "Pasted"\n');

    expect(marked()).toBe(true);
  });

  it('unmarks pasted source once it is saved to the location the host chose', async () => {
    await startEmpty();
    typeIntoPanel('emod = 1\nmodel "Pasted"\n');
    saveAnswer = { name: 'pasted.emod', path: '/models/pasted.emod' };

    await save();

    expect(marked()).toBe(false);
  });

  // The panel's text and the open file's identity are committed at different
  // moments, so a marker taken while a file is arriving would describe the
  // arriving model against the departing model's bytes.
  it('keeps describing the model on screen when a delivered file will not render', async () => {
    await openBilling();
    typeIntoPanel('emod = 1\n\nmodel "Billing Edited" {\n}\n');
    parseQueue = [Promise.reject(new Error('parse failed'))];

    deliverFile({ name: 'other.emod', path: '/models/other.emod', content: 'emod = 1\nmodel "Other"\n' });
    await flush();

    expect(marked()).toBe(true);
    expect(document.getElementById('source-input').value).toBe('emod = 1\n\nmodel "Billing Edited" {\n}\n');
  });

  // Each of these is a change the user can make that Save would not write, so
  // none of them may mark the window — and each ends by editing the panel,
  // which must, so a leaf cannot pass with reporting broken altogether.
  describe('a change Save would not write', () => {
    async function silentThenAudible(gesture) {
      await openBilling();
      modifiedReports.length = 0;

      await gesture(document.getElementById('diagram-canvas'));
      expect(modifiedReports).toEqual([]);

      typeIntoPanel('emod = 1\n\nmodel "Billing Edited" {\n}\n');
      expect(modifiedReports).toEqual([true]);
    }

    // The story's own criterion: moving a node for layout alone.
    it('says nothing when a node is dragged to a new position', async () => {
      await silentThenAudible(async (canvas) => {
        dragBy(blockFor('command-1'), 40, 25);
        expect(document.getElementById('reset-layout').disabled).toBe(false);
      });
    });

    it('says nothing when the canvas is panned', async () => {
      await silentThenAudible(async (canvas) => {
        dragBy(canvas, 60, 60);
        expect(canvas.querySelector('#viewport-group').getAttribute('transform'))
          .not.toBe('translate(0, 0) scale(1)');
      });
    });

    it('says nothing when a slice is hidden from the visibility tree', async () => {
      await silentThenAudible(async () => {
        document.getElementById('visibility-toggle').click();
        hideFromVisibilityTree('slice-1');
        expect(blockFor('command-1')).toBeNull();
      });
    });

    it('says nothing when the data panel is collapsed or reopened', async () => {
      await silentThenAudible(async () => {
        document.getElementById('data-panel-header').click();
        expect(document.getElementById('data-panel').classList.contains('collapsed')).toBe(false);
      });
    });
  });
});

describe('a diagram edit reaching the source panel', () => {
  function editableDiagram() {
    return {
      model_name: 'Billing',
      nodes: [
        { id: 'context-1', type: 'context', label: 'Payments', parentId: null },
        { id: 'aggregate-1', type: 'aggregate', label: 'Payment', parentId: 'context-1' },
        { id: 'slice-1', type: 'slice', label: 'Take Payment', parentId: 'aggregate-1' },
        { id: 'command-1', type: 'command', label: 'TakePayment', parentId: 'slice-1' },
        { id: 'event-1', type: 'event', label: 'PaymentTaken', parentId: 'slice-1' },
        { id: 'slice-2', type: 'slice', label: 'Review Payments', parentId: 'aggregate-1' },
        { id: 'event-2', type: 'event', label: 'PaymentRefunded', parentId: 'slice-2' },
        { id: 'view-1', type: 'view', label: 'PaymentsView', parentId: 'slice-2' },
        { id: 'auto-1', type: 'automation', label: 'RefundReminder', parentId: 'slice-2' },
      ],
      edges: [
        { source: 'command-1', target: 'event-1', type: 'flow' },
        { source: 'event-1', target: 'view-1', type: 'subscription' },
      ],
    };
  }

  async function openEditable(content) {
    globalThis.INITIAL_DATA = null;
    parseResult = { diagnostics: [], diagram: editableDiagram() };
    await startViewer();
    deliverFile({ name: 'billing.emod', path: '/models/billing.emod', content: content === undefined ? billingSource : content });
    await flush();
  }

  afterEach(() => {
    delete document.elementsFromPoint;
  });

  const panelText = () => document.getElementById('source-input').value;
  const applies = () => platform.applyDiagram.mock.calls.length;
  const lastApply = () => platform.applyDiagram.mock.calls[applies() - 1];
  const sentNodes = () => lastApply()[2].nodes;
  const labelsUnder = (parentId, type) => sentNodes()
    .filter((n) => n.parentId === parentId && n.type === type)
    .map((n) => n.label);
  const sentEdge = (source, target, type) => lastApply()[2].edges
    .some((e) => e.source === source && e.target === target && (!type || e.type === type));
  const nodeIdLabelled = (label) => sentNodes().find((n) => n.label === label).id;

  const sliceHeader = (id) => document.querySelector('.slice-header[data-slice-id="' + id + '"]');
  const arrowHit = (source, target) => document.querySelector('.arrow-hit[data-source="' + source + '"][data-target="' + target + '"]');
  const arrowHandle = (edgeId, end) => document.querySelector('.arrow-handle[data-edge-id="' + edgeId + '"][data-arrow-handle="' + end + '"]');
  const portOf = (nodeId) => blockFor(nodeId).querySelector('[data-port]');
  const conflictShown = () => !document.getElementById('conflict-notice').classList.contains('hidden');

  function fromMenu(target, action) {
    fireMouse(target, 'contextmenu');
    menuItemFor(action).click();
  }

  function pressKey(key) {
    document.body.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }));
  }

  function rename(target, label, commit) {
    fireMouse(target, 'dblclick');
    const box = document.querySelector('body > input[type="text"]');
    box.value = label;
    if (commit === 'blur') {
      box.dispatchEvent(new Event('blur'));
    } else {
      box.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }));
    }
  }

  // jsdom does no hit-testing, and a connection or a repoint is resolved by what
  // lies under the point it is released at.
  function releaseOver(nodeId) {
    document.elementsFromPoint = () => (nodeId ? [blockFor(nodeId)] : []);
  }

  function dragFrom(element) {
    fireMouseAt(element, 'mousedown', 100, 100);
    finishDrag();
  }

  function finishDrag() {
    fireMouseAt(document, 'mousemove', 100 + DRAG_THRESHOLD + 1, 100);
    fireMouseAt(document, 'mousemove', 160, 140);
    fireMouseAt(document, 'mouseup', 160, 140);
  }

  function heldApply() {
    const held = {};
    applyQueue.push(new Promise((resolve, reject) => { held.answer = resolve; held.refuse = reject; }));
    return held;
  }

  async function settle() {
    await flush();
    await flush();
  }

  describe('whether the diagram holds an edit that the source panel does not hold', () => {
    const typed = billingSource + '# mine\n';
    let pageStore;
    let changes;
    const recordChange = ({ store: s }) => {
      if (s === pageStore) changes.push({ unapplied: s.unappliedDiagramEdit, conflict: s.conflict });
    };
    const shownState = () => ({ unapplied: pageStore.unappliedDiagramEdit, conflict: pageStore.conflict });

    beforeEach(() => {
      pageStore = null;
      changes = [];
      platform.mountAIPanel.mockImplementationOnce((s) => { pageStore = s; });
      bus.on('diagram-edit:changed', recordChange);
    });

    afterEach(() => {
      bus.off('diagram-edit:changed', recordChange);
    });

    async function refusedEdit() {
      await openEditable();
      applyQueue.push(Promise.reject(new Error('the pipeline refused the edit')));
      fromMenu(sliceHeader('slice-1'), 'add-command');
      await settle();
    }

    it('is true from an edit on the canvas until the applied source reaches the source panel', async () => {
      await openEditable();
      const apply = heldApply();

      fromMenu(sliceHeader('slice-1'), 'add-command');
      const whileApplying = shownState();
      apply.answer(appliedAnswer(editableDiagram()));
      await settle();

      expect({ whileApplying, after: shownState(), panel: panelText() }).toEqual({
        whileApplying: { unapplied: true, conflict: false },
        after: { unapplied: false, conflict: false },
        panel: appliedSource,
      });
    });

    it('is false after Keep Source Edits, which takes the conflict down too', async () => {
      await openEditable();
      const apply = heldApply();
      fromMenu(sliceHeader('slice-1'), 'add-command');
      typeIntoPanel(typed);
      apply.answer(appliedAnswer(editableDiagram()));
      await settle();
      const inConflict = shownState();

      document.getElementById('keep-source-edits').click();
      await settle();

      expect({ inConflict, after: shownState(), panel: panelText() }).toEqual({
        inConflict: { unapplied: true, conflict: true },
        after: { unapplied: false, conflict: false },
        panel: typed,
      });
    });

    it('is false after a reload of the file from disk', async () => {
      await refusedEdit();
      const refused = shownState();
      externalChangeAnswer = 'reload';

      await changeOnDisk('/models/billing.emod', changedBilling(billingOnDisk));
      await settle();

      expect({ refused, after: shownState(), panel: panelText() }).toEqual({
        refused: { unapplied: true, conflict: false },
        after: { unapplied: false, conflict: false },
        panel: billingOnDisk,
      });
    });

    it('is false after an open of another file', async () => {
      await refusedEdit();
      const refused = shownState();
      const hotel = 'emod = 1\n\nmodel "Hotel" {\n}\n';
      unsavedEditsAnswer = 'discard';

      deliverFile({ name: 'hotel.emod', path: '/models/hotel.emod', content: hotel });
      await settle();

      expect({ refused, after: shownState(), panel: panelText() }).toEqual({
        refused: { unapplied: true, conflict: false },
        after: { unapplied: false, conflict: false },
        panel: hotel,
      });
    });

    it('emits one event with the store for each change of it or of the conflict, and none for a pan', async () => {
      await openEditable();
      dragBy(document.getElementById('diagram-canvas'), 60, 60);
      const afterPan = changes.length;
      const apply = heldApply();

      fromMenu(sliceHeader('slice-1'), 'add-command');
      typeIntoPanel(typed);
      apply.answer(appliedAnswer(editableDiagram()));
      await settle();
      typeIntoPanel(typed + '# more\n');
      document.getElementById('keep-source-edits').click();
      await settle();

      expect({ afterPan, changes }).toEqual({
        afterPan: 0,
        changes: [
          { unapplied: true, conflict: false },
          { unapplied: true, conflict: true },
          { unapplied: false, conflict: false },
        ],
      });
    });
  });

  describe('each canvas edit', () => {
    it.each([
      ['adding a command from a slice menu', () => fromMenu(sliceHeader('slice-1'), 'add-command'),
        () => expect(labelsUnder('slice-1', 'command')).toEqual(['TakePayment', 'new-command-2'])],
      ['adding an event from a slice menu', () => fromMenu(sliceHeader('slice-1'), 'add-event'),
        () => expect(labelsUnder('slice-1', 'event')).toEqual(['PaymentTaken', 'new-event-2'])],
      ['adding a flow from a slice menu', () => fromMenu(sliceHeader('slice-1'), 'add-flow'), () => {
        expect(labelsUnder('slice-1', 'event')).toEqual(['PaymentTaken', 'new-event-2']);
        expect(sentEdge('command-1', nodeIdLabelled('new-event-2'), 'flow')).toBe(true);
      }],
      ['adding a slice from an aggregate menu', () => fromMenu(document.querySelector('.agg-label[data-agg-id="aggregate-1"]'), 'add-slice'),
        () => expect(labelsUnder('aggregate-1', 'slice')).toEqual(['Take Payment', 'Review Payments', 'new-slice-3'])],
      ['deleting an arrow from its menu', () => fromMenu(arrowHit('command-1', 'event-1'), 'delete-arrow'),
        () => expect(sentEdge('command-1', 'event-1')).toBe(false)],
      ['moving a slice right from its menu', () => fromMenu(sliceHeader('slice-1'), 'move-slice-right'),
        () => expect(labelsUnder('aggregate-1', 'slice')).toEqual(['Review Payments', 'Take Payment'])],
      ['moving a slice left from its menu', () => fromMenu(sliceHeader('slice-2'), 'move-slice-left'),
        () => expect(labelsUnder('aggregate-1', 'slice')).toEqual(['Review Payments', 'Take Payment'])],
      ['deleting a block from the detail panel', () => {
        fromMenu(blockFor('command-1'), 'open-field-editor');
        document.querySelector('.dp-delete-btn').click();
      }, () => {
        expect(labelsUnder('slice-1', 'command')).toEqual([]);
        expect(sentEdge('command-1', 'event-1')).toBe(false);
      }],
      ['deleting a block with Delete', () => {
        fromMenu(blockFor('command-1'), 'open-field-editor');
        pressKey('Delete');
      }, () => expect(labelsUnder('slice-1', 'command')).toEqual([])],
      ['deleting an arrow from the detail panel', () => {
        fireMouse(arrowHit('event-1', 'view-1'), 'click');
        document.getElementById('dp-delete-edge').click();
      }, () => expect(sentEdge('event-1', 'view-1')).toBe(false)],
      ['deleting an arrow with Backspace', () => {
        fireMouse(arrowHit('event-1', 'view-1'), 'click');
        pressKey('Backspace');
      }, () => expect(sentEdge('event-1', 'view-1')).toBe(false)],
      ['renaming a block with Enter', () => rename(blockFor('command-1'), 'ChargePayment'),
        () => expect(labelsUnder('slice-1', 'command')).toEqual(['ChargePayment'])],
      ['renaming a block by leaving the box', () => rename(blockFor('command-1'), 'ChargePayment', 'blur'),
        () => expect(labelsUnder('slice-1', 'command')).toEqual(['ChargePayment'])],
      ['renaming a context', () => rename(document.querySelector('.ctx-label[data-ctx-id="context-1"]'), 'Billing'),
        () => expect(sentNodes().find((n) => n.id === 'context-1').label).toBe('Billing')],
      ['renaming an aggregate', () => rename(document.querySelector('.agg-label[data-agg-id="aggregate-1"]'), 'Charge'),
        () => expect(sentNodes().find((n) => n.id === 'aggregate-1').label).toBe('Charge')],
      ['renaming a slice', () => rename(sliceHeader('slice-1'), 'Charge Payment'),
        () => expect(labelsUnder('aggregate-1', 'slice')).toEqual(['Charge Payment', 'Review Payments'])],
      ['drawing an arrow from a port', () => {
        releaseOver('auto-1');
        dragFrom(portOf('event-1'));
      }, () => expect(sentEdge('event-1', 'auto-1', 'automation_trigger')).toBe(true)],
      ['repointing an arrow', () => {
        releaseOver('event-2');
        dragFrom(arrowHandle('command-1--event-1', 'target'));
      }, () => {
        expect(sentEdge('command-1', 'event-2', 'flow')).toBe(true);
        expect(sentEdge('command-1', 'event-1')).toBe(false);
      }],
      ['dragging a slice past its sibling', () => dragBy(sliceHeader('slice-1'), 3000, 0),
        () => expect(labelsUnder('aggregate-1', 'slice')).toEqual(['Review Payments', 'Take Payment'])],
    ])('%s writes the applied source into the panel', async (_, gesture, expectSent) => {
      await openEditable();
      const before = applies();

      gesture();
      await settle();

      expect(applies()).toBe(before + 1);
      expect(lastApply()[0]).toBe(billingSource);
      expect(lastApply()[1]).toBe('billing.emod');
      expectSent();
      expect(panelText()).toBe(appliedSource);
    });

    it.each([
      ['a rename to the label it already has', () => rename(blockFor('command-1'), 'TakePayment')],
      ['a connection released over no block', () => {
        releaseOver(null);
        dragFrom(portOf('event-1'));
      }],
      ['a repoint released over no block', () => {
        releaseOver(null);
        dragFrom(arrowHandle('command-1--event-1', 'target'));
      }],
      ['a repoint released back over the block the arrow already points to', () => {
        releaseOver('event-1');
        dragFrom(arrowHandle('command-1--event-1', 'target'));
      }],
      ['a repoint released back over the block the arrow already comes from', () => {
        releaseOver('command-1');
        dragFrom(arrowHandle('command-1--event-1', 'source'));
      }],
      ['an arrow drawn where one already is', () => {
        releaseOver('view-1');
        dragFrom(portOf('event-1'));
      }],
      ['a slice dropped back where it was', () => dragBy(sliceHeader('slice-1'), DRAG_THRESHOLD + 4, 0)],
      ['moving the first slice left', () => fromMenu(sliceHeader('slice-1'), 'move-slice-left')],
    ])('%s asks the pipeline nothing and leaves the panel and the marker alone', async (_, gesture) => {
      await openEditable();
      const before = applies();
      modifiedReports.length = 0;

      gesture();
      await settle();

      expect(applies()).toBe(before);
      expect(panelText()).toBe(billingSource);
      expect(modifiedReports).toEqual([]);
    });
  });

  describe('an item that a module outside the viewer adds to the menu of a context', () => {
    let pageStore;
    let edits;
    const recordEdit = ({ store: s }) => {
      if (s === pageStore) edits += 1;
    };
    const menuLabels = () => [...document.querySelectorAll('#ctx-menu .ctx-menu-item')].map((el) => el.textContent);
    const menuShown = () => document.getElementById('ctx-menu').style.display === 'block';
    const contextBand = () => document.querySelector('rect.ctx-header[data-ctx-id="context-1"]');
    const aggregateRow = () => document.querySelector('rect.agg-row[data-agg-id="aggregate-1"]');

    beforeEach(() => {
      pageStore = null;
      edits = 0;
      platform.mountAIPanel.mockImplementationOnce((s) => { pageStore = s; });
      bus.on('diagram:edited', recordEdit);
    });

    afterEach(() => {
      bus.off('diagram:edited', recordEdit);
    });

    function addConvertItem(offeredFor) {
      const runs = [];
      CtxActions.addItemForContexts(pageStore, {
        action: 'convert-payments',
        label: 'Convert Payments',
        offeredFor: offeredFor || ((node) => node.label === 'Payments'),
        run: (node) => runs.push(node.id),
      });
      return runs;
    }

    it.each([
      ['the band of the context', contextBand],
      ['the label of the context', () => document.querySelector('.ctx-label[data-ctx-id="context-1"]')],
      ['the row of its aggregate', aggregateRow],
      ['the label of its aggregate', () => document.querySelector('.agg-label[data-agg-id="aggregate-1"]')],
    ])('shows Add Slice and then the added item when the right-click lands on %s', async (_, target) => {
      await openEditable();
      addConvertItem();

      fireMouse(target(), 'contextmenu');

      expect(menuLabels()).toEqual(['Add Slice', 'Convert Payments']);
    });

    it('shows no added item that is not offered for the context', async () => {
      await openEditable();
      addConvertItem((node) => node.label === 'Billing');

      fireMouse(contextBand(), 'contextmenu');

      expect(menuLabels()).toEqual(['Add Slice']);
    });

    it('runs the clicked item once with the context, closes the menu and sends no edit', async () => {
      await openEditable();
      const runs = addConvertItem();
      const nodesBefore = JSON.parse(JSON.stringify(pageStore.nodes));
      const before = applies();

      fromMenu(aggregateRow(), 'convert-payments');
      await settle();

      expect(runs).toEqual(['context-1']);
      expect(menuShown()).toBe(false);
      expect(edits).toBe(0);
      expect(applies()).toBe(before);
      expect(pageStore.nodes).toEqual(nodesBefore);
      expect(panelText()).toBe(billingSource);

      fromMenu(aggregateRow(), 'add-slice');
      await settle();

      expect(edits).toBe(1);
    });

    it('shows exactly Add Slice on the menu of a context when no item is added', async () => {
      await openEditable();

      fireMouse(contextBand(), 'contextmenu');

      expect(menuLabels()).toEqual(['Add Slice']);
    });

    it.each([
      ['a slice header', () => sliceHeader('slice-1'), ['Add Command', 'Add Event', 'Add Flow', 'Move Left', 'Move Right']],
      ['a block', () => blockFor('command-1'), ['Open field editor']],
    ])('shows no item added for a context on the menu of %s', async (_, target, builtIn) => {
      await openEditable();
      addConvertItem(() => true);

      fireMouse(target(), 'contextmenu');

      expect(menuLabels()).toEqual(builtIn);
    });
  });

  describe('a copy', () => {
    it('paints the element it stands for in the stroke a highlighted block is painted in', () => {
      const css = readFileSync(resolve(__dirname, '../static/viewer.html'), 'utf-8');

      expect(css).toMatch(/#diagram-canvas \.hl rect,\s*#diagram-canvas \.copy-original rect\s*\{[^}]*stroke: #3498db/);
    });
  });

  const fixtureByCopiedType = {
    event: {
      copy: { id: 'event_copy-1', type: 'event_copy', label: 'PaymentTaken', parentId: 'slice-2', copy_of: 'event-1' },
      joined: [],
      arrow: { source: 'event_copy-1', target: 'view-1', type: 'subscription' },
      tooltip: 'A copy of the event in Take Payment. Click to show that event.',
      tooltipWithoutOriginal: 'A copy of an event the diagram no longer holds',
    },
    view: {
      copy: { id: 'view_copy-1', type: 'view_copy', label: 'PaymentsView', parentId: 'slice-1', copy_of: 'view-1' },
      joined: [{ id: 'shows-1', type: 'shows', label: 'Till', parentId: 'slice-1' }],
      arrow: { source: 'view_copy-1', target: 'shows-1', type: 'reads' },
      tooltip: 'A copy of the view in Review Payments. Click to show that view.',
      tooltipWithoutOriginal: 'A copy of a view the diagram no longer holds',
    },
    command: {
      copy: { id: 'command_copy-1', type: 'command_copy', label: 'TakePayment', parentId: 'slice-2', copy_of: 'command-1' },
      joined: [],
      arrow: { source: 'auto-1', target: 'command_copy-1', type: 'automation_command' },
      tooltip: 'A copy of the command in Take Payment. Click to show that command.',
      tooltipWithoutOriginal: 'A copy of a command the diagram no longer holds',
    },
  };

  describe.each([['an event', 'event'], ['a view', 'view'], ['a command', 'command']])('on a copy of %s', (_, copiedType) => {
    const { copy, joined, arrow, tooltip, tooltipWithoutOriginal } = fixtureByCopiedType[copiedType];
    const original = copy.copy_of;

    function diagramWithCopy() {
      const diagram = editableDiagram();
      diagram.nodes.push(...joined, copy);
      diagram.edges.push(arrow);
      return diagram;
    }

    async function openWithCopy(diagram = diagramWithCopy()) {
      globalThis.INITIAL_DATA = null;
      parseResult = { diagnostics: [], diagram };
      await startViewer();
      deliverFile({ name: 'billing.emod', path: '/models/billing.emod', content: billingSource });
      await flush();
    }

    it.each([
      ['a double click', () => fireMouse(blockFor(copy.id), 'dblclick')],
      ['a connection released over it', () => {
        releaseOver(copy.id);
        dragFrom(portOf('command-1'));
      }],
      ['a repoint released over it', () => {
        releaseOver(copy.id);
        dragFrom(arrowHandle('command-1--event-1', 'target'));
      }],
    ])('%s asks the pipeline nothing', async (_, gesture) => {
      await openWithCopy();
      const before = applies();

      gesture();
      await settle();

      expect(applies()).toBe(before);
      expect(panelText()).toBe(billingSource);
    });

    it('opens no rename box on a double click', async () => {
      await openWithCopy();

      fireMouse(blockFor(copy.id), 'dblclick');

      expect(document.querySelector('body > input[type="text"]')).toBeNull();
    });

    it('opens no menu when right-clicked', async () => {
      await openWithCopy();

      fireMouse(blockFor(copy.id), 'contextmenu');

      expect(document.getElementById('ctx-menu').style.display).not.toBe('block');
      expect(menuItemFor('open-field-editor')).toBeNull();
    });

    const markedAsOriginal = (nodeId) => blockFor(nodeId).classList.contains('copy-original');

    it(`marks the ${copiedType} it copies while the pointer is over it`, async () => {
      await openWithCopy();

      fireMouse(blockFor(copy.id), 'pointerover');

      expect(markedAsOriginal(original)).toBe(true);
      expect(markedAsOriginal('event-2')).toBe(false);
    });

    it(`takes the mark off the ${copiedType} once the pointer moves to another block`, async () => {
      await openWithCopy();
      fireMouse(blockFor(copy.id), 'pointerover');

      fireMouse(blockFor('event-2'), 'pointerover');

      expect(markedAsOriginal(original)).toBe(false);
    });

    it(`names the slice that declares the ${copiedType} in its tooltip`, async () => {
      await openWithCopy();

      fireMouse(blockFor(copy.id), 'pointerover');

      expect(document.getElementById('tooltip').textContent).toContain(tooltip);
    });

    it(`says in its tooltip that the diagram no longer holds the ${copiedType} it copies once it is gone`, async () => {
      const diagram = diagramWithCopy();
      diagram.nodes = diagram.nodes.filter((n) => n.id !== original);
      diagram.edges = diagram.edges.filter((e) => e.source !== original && e.target !== original);
      await openWithCopy(diagram);

      fireMouse(blockFor(copy.id), 'pointerover');

      expect(document.getElementById('tooltip').textContent).toContain(tooltipWithoutOriginal);
    });

    it(`gives the arrows at full strength and the highlight of a click on the ${copiedType} it copies, the copy highlighted too, when clicked`, async () => {
      await openWithCopy();
      fireMouse(blockFor(original), 'click');
      const byOriginal = selectionShown();
      pressEscape();

      fireMouse(blockFor(copy.id), 'click');

      expect({ byCopy: selectionShown(), both: [original, copy.id].every((id) => byOriginal.highlighted.includes(id)) })
        .toEqual({ byCopy: byOriginal, both: true });
    });

    it(`names the ${copiedType} it copies as the selection in the page store that the AI panel reads, when clicked`, async () => {
      let pageStore = null;
      platform.mountAIPanel.mockImplementationOnce((s) => { pageStore = s; });
      await openWithCopy();

      fireMouse(blockFor(copy.id), 'click');

      expect(pageStore.interaction.selectedNodeId).toBe(original);
    });

    it('changes nothing when clicked while a field of the open field editor holds the focus', async () => {
      const diagram = diagramWithCopy();
      diagram.nodes.find((n) => n.id === 'event-2').fields = [{ name: 'amount', type: 'int', modifier: 'required' }];
      await openWithCopy(diagram);
      openFieldEditorFor('event-2');
      const before = { ...selectionShown(), transform: viewportTransform() };
      document.querySelector('#dp-content .dp-field-name-input').focus();

      fireMouse(blockFor(copy.id), 'click');

      expect({ open: fieldEditor().open, header: document.querySelector('#dp-content .dp-header').textContent, ...selectionShown(), transform: viewportTransform() })
        .toEqual({ open: true, header: 'PaymentRefunded (event)', ...before });
    });

    it(`changes nothing when clicked once the diagram no longer holds the ${copiedType} it copies`, async () => {
      const diagram = diagramWithCopy();
      diagram.nodes = diagram.nodes.filter((n) => n.id !== original);
      diagram.edges = diagram.edges.filter((e) => e.source !== original && e.target !== original);
      await openWithCopy(diagram);
      fireMouse(blockFor('event-2'), 'click');
      const before = { ...selectionShown(), transform: viewportTransform() };

      fireMouse(blockFor(copy.id), 'click');

      expect({ selected: before.highlighted.includes('event-2'), ...selectionShown(), transform: viewportTransform() })
        .toEqual({ selected: true, ...before });
    });

    it(`moves the canvas until the ${copiedType} it copies sits in the middle of it when clicked`, async () => {
      await openWithCopy();
      const canvas = document.getElementById('diagram-canvas');

      fireMouse(blockFor(copy.id), 'click');

      const [, offsetX, offsetY, scale] = /translate\(([-\d.]+), ([-\d.]+)\) scale\(([-\d.]+)\)/
        .exec(canvas.querySelector('#viewport-group').getAttribute('transform')).map(Number);
      const box = blockFor(original).querySelector('rect');
      const [vx, vy, vw, vh] = canvas.getAttribute('viewBox').split(' ').map(Number);
      const centreX = (Number(box.getAttribute('x')) + Number(box.getAttribute('width')) / 2) * scale + offsetX;
      const centreY = (Number(box.getAttribute('y')) + Number(box.getAttribute('height')) / 2) * scale + offsetY;
      expect(centreX).toBeCloseTo(vx + vw / 2);
      expect(centreY).toBeCloseTo(vy + vh / 2);
    });

    it('asks the pipeline nothing when clicked', async () => {
      await openWithCopy();
      const before = applies();

      fireMouse(blockFor(copy.id), 'click');
      await settle();

      expect(applies()).toBe(before);
    });
  });

  describe('what the window shows once an edit is applied', () => {
    it("draws the applied source in the source panel's colours, and asks for its tokens", async () => {
      await openEditable();
      platform.tokenizeEmod.mockClear();

      fromMenu(sliceHeader('slice-1'), 'add-command');
      await settle();

      expect(panelText()).toBe(appliedSource);
      expect(document.getElementById('source-colours').textContent).toBe(appliedSource);
      expect(platform.tokenizeEmod.mock.calls.map(([source]) => source)).toEqual([appliedSource]);
    });

    it('redraws the diagram from the applied answer, keeping dragged offsets, hidden nodes and the viewport', async () => {
      await openEditable();
      dragBy(blockFor('command-1'), 40, 25);
      document.getElementById('visibility-toggle').click();
      hideFromVisibilityTree('slice-2');
      const canvas = document.getElementById('diagram-canvas');
      dragBy(canvas, 60, 60);
      const viewport = canvas.querySelector('#viewport-group').getAttribute('transform');
      const held = heldApply();

      fromMenu(sliceHeader('slice-1'), 'add-command');
      await settle();
      const added = nodeIdLabelled('new-command-2');
      held.answer(appliedAnswer(JSON.parse(JSON.stringify(lastApply()[2]).split(added).join('command-2'))));
      await settle();

      expect(panelText()).toBe(appliedSource);
      expect(blockFor(added)).toBeNull();
      expect(blockFor('command-2').textContent).toContain('new-command-2');
      expect(document.getElementById('reset-layout').disabled).toBe(false);
      expect(blockFor('view-1')).toBeNull();
      expect(canvas.querySelector('#viewport-group').getAttribute('transform')).toBe(viewport);
    });

    it("lists the applied source's diagnostics in the panel and the gutter", async () => {
      await openEditable();
      const warning = { file: 'billing.emod', line: 4, message: 'command "new-command-2" is not exercised by any spec', severity: 'warning' };
      applyQueue = [Promise.resolve(appliedAnswer(editableDiagram(), { diagnostics: [warning] }))];

      fromMenu(sliceHeader('slice-1'), 'add-command');
      await settle();

      expect(document.getElementById('diagnostics-list').textContent).toContain('command "new-command-2" is not exercised by any spec');
      expect(document.querySelectorAll('#source-gutter .gutter-entry')).toHaveLength(1);
    });

    it('leaves the data panel collapsed or open as it was', async () => {
      await openEditable();
      const dataPanel = document.getElementById('data-panel');
      expect(dataPanel.classList.contains('collapsed')).toBe(true);

      fromMenu(sliceHeader('slice-1'), 'add-command');
      await settle();
      expect(dataPanel.classList.contains('collapsed')).toBe(true);

      document.getElementById('data-panel-header').click();
      fromMenu(sliceHeader('slice-1'), 'add-event');
      await settle();
      expect(dataPanel.classList.contains('collapsed')).toBe(false);
    });

    it('marks the window modified once the edit reaches the panel, and not before', async () => {
      await openEditable();
      modifiedReports.length = 0;
      const held = heldApply();

      fromMenu(sliceHeader('slice-1'), 'add-command');
      await settle();
      expect(modifiedReports).toEqual([]);

      held.answer(appliedAnswer(editableDiagram()));
      await settle();
      expect(marked()).toBe(true);
    });

    it.each([
      [0, 'Source rewritten in the emod fmt layout'],
      [1, 'Source rewritten in the emod fmt layout · 1 comment dropped'],
      [2, 'Source rewritten in the emod fmt layout · 2 comments dropped'],
    ])('says in the bar that the source was reformatted, with %i comments dropped, until a save confirms', async (dropped, said) => {
      await openEditable();
      applyQueue = [Promise.resolve(appliedAnswer(editableDiagram(), { reformatted: true, dropped_comments: dropped }))];
      const bar = document.getElementById('save-status');

      fromMenu(sliceHeader('slice-1'), 'add-command');
      await settle();

      expect(bar.classList.contains('hidden')).toBe(false);
      expect(bar.textContent).toBe(said);
      expect(bar.title).toBe(said);

      saveAnswer = { name: 'billing.emod', path: '/models/billing.emod' };
      await save();
      expect(bar.textContent).toBe('✓ Saved billing.emod');
    });

    it('says nothing in the bar for a source already in the emod fmt layout', async () => {
      await openEditable();

      fromMenu(sliceHeader('slice-1'), 'add-command');
      await settle();

      expect(panelText()).toBe(appliedSource);
      expect(document.getElementById('save-status').classList.contains('hidden')).toBe(true);
      expect(document.getElementById('save-status').textContent).toBe('');
    });

    it('writes the applied source when its result does not parse, lists why and marks the diagram out of date', async () => {
      await openEditable();
      const broken = appliedSource + 'context "Refunds" {\n';
      const syntaxError = { file: 'billing.emod', line: 9, message: 'expected "}" to close context', severity: 'error' };
      applyQueue = [Promise.resolve(appliedAnswer(editableDiagram(), { emod: broken, parsed: false, diagnostics: [syntaxError] }))];

      fromMenu(sliceHeader('slice-1'), 'add-command');
      await settle();

      expect(panelText()).toBe(broken);
      expect(document.getElementById('diagnostics-list').textContent).toContain('expected "}" to close context');
      expect(markedStale()).toBe(true);
      expect(canvasMarkup()).toContain('new-command-2');
    });

    it('leaves the panel alone and keeps the edit on a diagram marked out of date with the reason, when the edit cannot be applied', async () => {
      await openEditable();
      const held = heldApply();

      fromMenu(sliceHeader('slice-1'), 'add-command');
      await settle();
      held.refuse(new Error('the diagram edit cannot be applied: billing.emod does not parse'));
      await settle();

      expect(panelText()).toBe(billingSource);
      expect(markedStale()).toBe(true);
      expect(document.getElementById('stale-notice').textContent).toContain('the diagram edit cannot be applied: billing.emod does not parse');
      expect(canvasMarkup()).toContain('new-command-2');
    });

    it('redraws from the panel as typing pauses once the edit has reached it, with no conflict', async () => {
      await openEditable();
      fromMenu(sliceHeader('slice-1'), 'add-command');
      await settle();
      const typedDiagram = editableDiagram();
      typedDiagram.nodes[3].label = 'ChargePayment';
      parseQueue = [Promise.resolve({ parsed: true, diagnostics: [], diagram: typedDiagram })];

      typeIntoPanel(appliedSource + '# typed\n');
      await new Promise((resolve) => setTimeout(resolve, REVALIDATE_PAUSE_MS + 40));

      expect(lastParse()[0]).toBe(appliedSource + '# typed\n');
      expect(conflictShown()).toBe(false);
      expect(canvasMarkup()).toContain('ChargePayment');
    });

    it('leaves the window unmarked once a save writes an applied edit', async () => {
      await openEditable();
      saveAnswer = { name: 'billing.emod', path: '/models/billing.emod' };
      fromMenu(sliceHeader('slice-1'), 'add-command');
      await settle();
      expect(marked()).toBe(true);

      await save();

      expect(marked()).toBe(false);
    });

    it('discards an edit that cannot be applied on a Render click, which leaves the window unmarked and the panel free to type into', async () => {
      await openEditable();
      applyQueue = [Promise.reject(new Error('the diagram edit cannot be applied: billing.emod does not parse'))];
      fromMenu(sliceHeader('slice-1'), 'add-command');
      await settle();
      expect(marked()).toBe(true);
      parseQueue = [Promise.resolve({ parsed: true, diagnostics: [], diagram: editableDiagram() })];

      document.getElementById('render-btn').click();
      await settle();
      expect(marked()).toBe(false);
      typeIntoPanel(billingSource + '# typed\n');

      expect(canvasMarkup()).not.toContain('new-command-2');
      expect(conflictShown()).toBe(false);
    });

    it('marks the window modified when the edit cannot be applied, because Save would not write it', async () => {
      await openEditable();
      modifiedReports.length = 0;
      const held = heldApply();

      fromMenu(sliceHeader('slice-1'), 'add-command');
      await settle();
      held.refuse(new Error('the diagram edit cannot be applied: billing.emod does not parse'));
      await settle();

      expect(panelText()).toBe(billingSource);
      expect(marked()).toBe(true);
    });
  });

  describe('what Save writes after a diagram edit', () => {
    it('writes the text the edit put in the panel', async () => {
      await openEditable();
      saveAnswer = { name: 'billing.emod', path: '/models/billing.emod' };

      fromMenu(sliceHeader('slice-1'), 'add-command');
      await settle();
      await save();

      expect(savedFile).toEqual({ name: 'billing.emod', content: appliedSource, path: '/models/billing.emod' });
    });

    it('writes a file that arrived with CRLF line endings back with CRLF', async () => {
      await openEditable(crlfSource);
      saveAnswer = { name: 'billing.emod', path: '/models/billing.emod' };

      fromMenu(sliceHeader('slice-1'), 'add-command');
      await settle();
      await save();

      expect(lastApply()[0]).toBe(billingSource);
      expect(savedFile.content).toBe(appliedSource.replace(/\n/g, '\r\n'));
    });

    it('waits for an edit still being applied, and writes the text with it', async () => {
      await openEditable();
      saveAnswer = { name: 'billing.emod', path: '/models/billing.emod' };
      const held = heldApply();

      fromMenu(sliceHeader('slice-1'), 'add-command');
      await settle();
      const saving = save();
      await settle();
      expect(savedContents).toEqual([]);

      held.answer(appliedAnswer(editableDiagram()));
      await saving;
      await settle();

      expect(savedContents).toEqual([appliedSource]);
    });
  });

  describe('a diagram with no source behind it', () => {
    it('takes edits on a diagram the host handed the page without writing the panel', async () => {
      globalThis.INITIAL_DATA = { diagram: editableDiagram() };
      await startViewer();
      const before = applies();

      modifiedReports.length = 0;

      fromMenu(sliceHeader('slice-1'), 'add-command');
      await settle();

      expect(canvasMarkup()).toContain('new-command-2');
      expect(applies()).toBe(before);
      expect(panelText()).toBe('');
      expect(conflictShown()).toBe(false);
      expect(modifiedReports).toEqual([]);
    });

    it('takes edits on a diagram drawn from diagram JSON in the panel without writing the panel', async () => {
      await startEmpty();
      const pasted = JSON.stringify(editableDiagram());
      typeIntoPanel(pasted);
      document.getElementById('render-btn').click();
      await settle();
      const before = applies();
      modifiedReports.length = 0;

      fromMenu(sliceHeader('slice-1'), 'add-command');
      await settle();

      expect(canvasMarkup()).toContain('new-command-2');
      expect(applies()).toBe(before);
      expect(panelText()).toBe(pasted);
      expect(conflictShown()).toBe(false);
      expect(modifiedReports).toEqual([]);

      document.getElementById('render-btn').click();
      await settle();
      expect(canvasMarkup()).not.toContain('new-command-2');
    });
  });

  describe('a panel with an edit the diagram does not show', () => {
    const typed = billingSource + '# typed\n';

    it.each([
      ['while typing pauses', async () => typeIntoPanel(typed)],
      ['while its parse is in flight', async () => {
        parseQueue = [new Promise(() => {})];
        typeIntoPanel(typed);
        document.getElementById('render-btn').click();
        await flush();
      }],
      ['when its text does not parse', async () => {
        parseQueue = [Promise.resolve({ parsed: false, diagnostics: [{ file: 'billing.emod', line: 5, message: 'unexpected', severity: 'error' }], diagram: editableDiagram() })];
        typeIntoPanel(typed);
        document.getElementById('render-btn').click();
        await flush();
      }],
      ['when it is empty', async () => typeIntoPanel('')],
    ])('puts the window in conflict, keeping its text and the edited diagram and asking the pipeline nothing, %s', async (_, unappliedEdit) => {
      await openEditable();
      await unappliedEdit();
      const holding = panelText();
      const before = applies();
      expect(conflictShown()).toBe(false);

      fromMenu(sliceHeader('slice-1'), 'add-command');
      await settle();

      expect(conflictShown()).toBe(true);
      expect(canvasMarkup()).toContain('new-command-2');
      expect(applies()).toBe(before);
      expect(panelText()).toBe(holding);
    });
  });

  describe('an edit being applied when something else happens', () => {
    it('puts the window in conflict when the panel is typed into while an edit is applied, and never writes its answer over the typing', async () => {
      await openEditable();
      const held = heldApply();
      const typed = billingSource + '# typed\n';

      fromMenu(sliceHeader('slice-1'), 'add-command');
      await settle();
      typeIntoPanel(typed);
      expect(conflictShown()).toBe(true);
      held.answer(appliedAnswer(editableDiagram()));
      await settle();

      expect(panelText()).toBe(typed);
      expect(conflictShown()).toBe(true);
      expect(canvasMarkup()).toContain('new-command-2');
    });

    it('applies the diagram holding both edits when a second is made, and never writes the older answer', async () => {
      await openEditable();
      const before = applies();
      const held = heldApply();

      fromMenu(sliceHeader('slice-1'), 'add-command');
      await settle();
      fromMenu(sliceHeader('slice-1'), 'add-event');
      await settle();
      expect(applies()).toBe(before + 1);

      held.answer(appliedAnswer(editableDiagram(), { emod: 'emod = 1\n\nmodel "Older" {\n}\n' }));
      await settle();

      expect(applies()).toBe(before + 2);
      expect(labelsUnder('slice-1', 'command')).toEqual(['TakePayment', 'new-command-2']);
      expect(labelsUnder('slice-1', 'event')).toEqual(['PaymentTaken', 'new-event-2']);
      expect(lastApply()[0]).toBe(billingSource);
      expect(panelText()).toBe(appliedSource);
    });

    it('waits for the edit before a Render click draws the panel, which then holds the edit', async () => {
      await openEditable();
      const held = heldApply();

      fromMenu(sliceHeader('slice-1'), 'add-command');
      await settle();
      const sent = JSON.parse(JSON.stringify(lastApply()[2]));
      const before = parses();
      document.getElementById('render-btn').click();
      await settle();

      expect(parses()).toBe(before);
      expect(canvasMarkup()).toContain('new-command-2');

      parseQueue = [Promise.resolve({ parsed: true, diagnostics: [], diagram: sent })];
      held.answer(appliedAnswer(sent));
      await settle();

      expect(lastParse()[0]).toBe(appliedSource);
      expect(panelText()).toBe(appliedSource);
      expect(canvasMarkup()).toContain('new-command-2');
    });

    it('applies both edits when a second is made while a Render click waits for the first', async () => {
      await openEditable();
      const held = heldApply();

      fromMenu(sliceHeader('slice-1'), 'add-command');
      await settle();
      parseQueue = [Promise.resolve({ parsed: true, diagnostics: [], diagram: editableDiagram() })];
      document.getElementById('render-btn').click();
      await settle();
      fromMenu(sliceHeader('slice-1'), 'add-event');
      await settle();
      held.answer(appliedAnswer(editableDiagram(), { emod: 'emod = 1\n\nmodel "Older" {\n}\n' }));
      await settle();

      expect(labelsUnder('slice-1', 'command')).toEqual(['TakePayment', 'new-command-2']);
      expect(labelsUnder('slice-1', 'event')).toEqual(['PaymentTaken', 'new-event-2']);
      expect(panelText()).toBe(appliedSource);
    });

    it('keeps an edit made while the parse of a Render click is in flight, and applies it with the next edit', async () => {
      await openEditable();
      let answerParse;
      parseQueue = [new Promise((resolve) => { answerParse = resolve; })];
      document.getElementById('render-btn').click();
      await settle();
      const held = heldApply();

      fromMenu(sliceHeader('slice-1'), 'add-command');
      await settle();
      answerParse({ parsed: true, diagnostics: [], diagram: editableDiagram() });
      await settle();

      expect(canvasMarkup()).toContain('new-command-2');

      fromMenu(sliceHeader('slice-1'), 'add-event');
      await settle();
      held.answer(appliedAnswer(editableDiagram(), { emod: 'emod = 1\n\nmodel "Older" {\n}\n' }));
      await settle();

      expect(labelsUnder('slice-1', 'command')).toEqual(['TakePayment', 'new-command-2']);
      expect(labelsUnder('slice-1', 'event')).toEqual(['PaymentTaken', 'new-event-2']);
      expect(panelText()).toBe(appliedSource);
    });

    it('leaves a conflict that typing raises while a Render click waits for the edit', async () => {
      await openEditable();
      const held = heldApply();
      const typed = billingSource + '# typed\n';

      fromMenu(sliceHeader('slice-1'), 'add-command');
      await settle();
      document.getElementById('render-btn').click();
      await settle();
      typeIntoPanel(typed);
      held.answer(appliedAnswer(editableDiagram()));
      await settle();

      expect(conflictShown()).toBe(true);
      expect(panelText()).toBe(typed);
      expect(canvasMarkup()).toContain('new-command-2');
    });

    it.each([
      ['is written', () => {}, '✓ Rendered'],
      ['cannot be applied', () => { applyQueue = [Promise.reject(new Error('the diagram edit cannot be applied: billing.emod does not parse'))]; },
        '✗ the diagram edit cannot be applied: billing.emod does not parse'],
    ])('says in the status, and not that a parse runs, that an edit made during the parse of a Render click %s', async (_, answerEdit, status) => {
      await openEditable();
      let answerParse;
      parseQueue = [new Promise((resolve) => { answerParse = resolve; })];
      document.getElementById('render-btn').click();
      await settle();
      answerEdit();

      fromMenu(sliceHeader('slice-1'), 'add-command');
      await settle();
      answerParse({ parsed: true, diagnostics: [], diagram: editableDiagram() });
      await settle();

      expect(document.getElementById('render-status').textContent).toBe(status);
    });

    it('keeps a rename ended by leaving the box when an earlier edit is answered before the rename is counted', async () => {
      await openEditable();
      const held = heldApply();
      fromMenu(sliceHeader('slice-1'), 'add-command');
      await settle();
      const sent = JSON.parse(JSON.stringify(lastApply()[2]));

      rename(blockFor('command-1'), 'ChargePayment', 'blur');
      held.answer(appliedAnswer(sent));
      for (let i = 0; i < 50; i++) await Promise.resolve();
      await settle();
      await settle();

      expect(sentNodes().find((n) => n.id === 'command-1').label).toBe('ChargePayment');
      expect(blockFor('command-1').textContent).toContain('ChargePayment');
    });

    it('keeps the edit through a host failure, and leaves the reason on screen', async () => {
      await openEditable();
      const held = heldApply();

      fromMenu(sliceHeader('slice-1'), 'add-command');
      await settle();
      const sent = JSON.parse(JSON.stringify(lastApply()[2]));
      fireDrop(document.getElementById('data-panel-body'), { name: 'notes.txt', _content: 'hello' });
      await settle();
      held.answer(appliedAnswer(sent));
      await settle();

      expect(panelText()).toBe(appliedSource);
      expect(canvasMarkup()).toContain('new-command-2');
      expect(document.getElementById('render-status').textContent).toContain('Only .emod and .json files are supported');
    });

    it.each([
      ['a file the host delivers', () => deliverFile({ name: 'other.emod', path: '/models/other.emod', content: 'emod = 1\n\nmodel "Other" {\n}\n' })],
      ['a file dropped on the panel', () => fireDrop(document.getElementById('data-panel-body'), { name: 'other.emod', _content: 'emod = 1\n\nmodel "Other" {\n}\n' })],
    ])('asks about unsaved edits for %s as if the edit had reached the panel', async (_, open) => {
      await openEditable();
      const held = heldApply();
      unsavedEditsAnswer = 'cancel';

      fromMenu(sliceHeader('slice-1'), 'add-command');
      await settle();
      open();
      await settle();
      expect(unsavedEditsAsked).toBe(0);

      held.answer(appliedAnswer(editableDiagram()));
      await settle();

      expect(unsavedEditsAsked).toBe(1);
      expect(panelText()).toBe(appliedSource);
    });
  });

  describe('a conflict between the diagram and the source panel', () => {
    const typed = billingSource + '# typed\n';

    async function openInConflict() {
      await openEditable();
      typeIntoPanel(typed);
      fromMenu(sliceHeader('slice-1'), 'add-command');
      await settle();
      expect(conflictShown()).toBe(true);
    }

    const pause = () => new Promise((resolve) => setTimeout(resolve, REVALIDATE_PAUSE_MS + 40));

    it('says the two disagree and offers to keep either side', async () => {
      await openInConflict();

      expect(document.getElementById('conflict-message').textContent)
        .toBe('The diagram and the source panel disagree — each has edits the other does not show');
      const page = new DOMParser().parseFromString(readFileSync(resolve(__dirname, '../static/viewer.html'), 'utf-8'), 'text/html');
      expect(page.getElementById('keep-diagram-edits').textContent).toBe('Keep diagram edits');
      expect(page.getElementById('keep-source-edits').textContent).toBe('Keep source edits');
      expect(page.getElementById('conflict-notice').contains(page.getElementById('keep-source-edits'))).toBe(true);
    });

    it('lists the panel diagnostics and its gutter as typing pauses, and leaves the diagram as edited', async () => {
      await openInConflict();
      const warning = { file: 'billing.emod', line: 5, message: 'a warning about the typed text', severity: 'warning' };
      parseQueue = [Promise.resolve({ parsed: true, diagnostics: [warning], diagram: editableDiagram() })];
      typeIntoPanel(typed + '# more\n');

      await pause();

      expect(lastParse()[0]).toBe(typed + '# more\n');
      expect(document.getElementById('diagnostics-list').textContent).toContain('a warning about the typed text');
      expect(document.querySelectorAll('#source-gutter .gutter-entry')).toHaveLength(1);
      expect(canvasMarkup()).toContain('new-command-2');
      expect(conflictShown()).toBe(true);
    });

    it.each([
      ['is emptied', () => typeIntoPanel(''), () => {}],
      ['holds text the pipeline refuses to draw', () => typeIntoPanel(typed + '# more\n'), () => {
        parseQueue = [{ then: (resolve, reject) => reject(new Error('pipeline panic')) }];
      }],
    ])('leaves the diagram as edited, and not marked out of date, when the panel %s', async (_, type, answer) => {
      await openInConflict();
      answer();
      type();

      await pause();

      expect(canvasMarkup()).toContain('new-command-2');
      expect(markedStale()).toBe(false);
      expect(conflictShown()).toBe(true);
    });

    it.each([
      ['a parse that a diagram edit overtook into the conflict', async () => {
        typeIntoPanel(typed);
        let answerParse;
        parseQueue = [new Promise((resolve) => { answerParse = resolve; })];
        document.getElementById('render-btn').click();
        await settle();
        fromMenu(sliceHeader('slice-1'), 'add-command');
        await settle();
        parseQueue = [Promise.resolve({ parsed: true, diagnostics: [], diagram: editableDiagram() })];
        answerParse({ parsed: true, diagnostics: [], diagram: editableDiagram() });
        await settle();
      }],
      ['text that did not parse, then typed into a fix', async () => {
        typeIntoPanel(typed + 'context "Refunds" {\n');
        parseQueue = [Promise.resolve({ parsed: false, diagnostics: [{ file: 'billing.emod', line: 7, message: 'unexpected', severity: 'error' }], diagram: { nodes: [], edges: [] } })];
        document.getElementById('render-btn').click();
        await settle();
        fromMenu(sliceHeader('slice-1'), 'add-command');
        await settle();
        parseQueue = [Promise.resolve({ parsed: true, diagnostics: [], diagram: editableDiagram() })];
        typeIntoPanel(typed);
        await pause();
        await settle();
      }],
    ])('says in the status that the diagram is not redrawn after %s', async (_, steps) => {
      await openEditable();

      await steps();

      expect(conflictShown()).toBe(true);
      expect(document.getElementById('render-status').textContent).toBe('✗ Not redrawn: the diagram and the panel disagree');
    });

    it('says in the status that the panel is empty, in place of a parse that an edit overtook, when the panel is emptied during a conflict', async () => {
      await openEditable();
      typeIntoPanel(typed);
      let answerParse;
      parseQueue = [new Promise((resolve) => { answerParse = resolve; })];
      document.getElementById('render-btn').click();
      await settle();
      fromMenu(sliceHeader('slice-1'), 'add-command');
      await settle();
      expect(conflictShown()).toBe(true);

      typeIntoPanel('');
      answerParse({ parsed: true, diagnostics: [], diagram: editableDiagram() });
      await pause();
      await settle();

      expect(document.getElementById('render-status').textContent).toBe('✗ The source panel is empty');
    });

    it('keeps further diagram edits without changing the panel', async () => {
      await openInConflict();
      const before = applies();

      fromMenu(sliceHeader('slice-1'), 'add-event');
      await settle();

      expect(applies()).toBe(before);
      expect(panelText()).toBe(typed);
      expect(canvasMarkup()).toContain('new-command-2');
      expect(canvasMarkup()).toContain('new-event-2');
    });

    it('marks the window modified even when the panel is typed back to what the file holds', async () => {
      await openInConflict();

      typeIntoPanel(billingSource);

      expect(panelText()).toBe(billingSource);
      expect(marked()).toBe(true);
    });

    describe('keeping the diagram edits', () => {
      it('applies every edit since the drawing onto the drawn source and replaces the panel text with it', async () => {
        await openInConflict();
        fromMenu(sliceHeader('slice-1'), 'add-event');
        await settle();
        const before = applies();

        document.getElementById('keep-diagram-edits').click();
        await settle();

        expect(applies()).toBe(before + 1);
        expect(lastApply()[0]).toBe(billingSource);
        expect(labelsUnder('slice-1', 'command')).toEqual(['TakePayment', 'new-command-2']);
        expect(labelsUnder('slice-1', 'event')).toEqual(['PaymentTaken', 'new-event-2']);
        expect(panelText()).toBe(appliedSource);
        expect(conflictShown()).toBe(false);
      });

      it('keeps the applied diagram when the parse of a pause in typing that began before the click lands after the answer', async () => {
        await openInConflict();
        let answerParse;
        parseQueue = [new Promise((resolve) => { answerParse = resolve; })];
        typeIntoPanel(typed + '# more\n');
        await pause();

        document.getElementById('keep-diagram-edits').click();
        await settle();
        const typedDiagram = editableDiagram();
        typedDiagram.nodes[3].label = 'ChargePayment';
        answerParse({ parsed: true, diagnostics: [], diagram: typedDiagram });
        await settle();

        expect(panelText()).toBe(appliedSource);
        expect(canvasMarkup()).toContain('new-command-2');
        expect(canvasMarkup()).not.toContain('ChargePayment');
      });

      it('takes away the out-of-date notice that a Render of text that does not parse put up', async () => {
        await openEditable();
        typeIntoPanel(typed);
        parseQueue = [Promise.resolve({ parsed: false, diagnostics: [{ file: 'billing.emod', line: 5, message: 'unexpected', severity: 'error' }], diagram: { nodes: [], edges: [] } })];
        document.getElementById('render-btn').click();
        await settle();
        expect(markedStale()).toBe(true);
        fromMenu(sliceHeader('slice-1'), 'add-command');
        await settle();

        document.getElementById('keep-diagram-edits').click();
        await settle();

        expect(panelText()).toBe(appliedSource);
        expect(markedStale()).toBe(false);
        expect(conflictShown()).toBe(false);
      });

      it('says in the bar when the kept edits reformatted the source', async () => {
        await openInConflict();
        applyQueue = [Promise.resolve(appliedAnswer(editableDiagram(), { reformatted: true, dropped_comments: 1 }))];

        document.getElementById('keep-diagram-edits').click();
        await settle();

        expect(document.getElementById('save-status').textContent).toBe('Source rewritten in the emod fmt layout · 1 comment dropped');
      });

      it('leaves the conflict standing with the reason when the edits cannot be applied', async () => {
        await openInConflict();
        const held = heldApply();

        document.getElementById('keep-diagram-edits').click();
        await settle();
        held.refuse(new Error('the diagram edit cannot be applied: billing.emod does not parse'));
        await settle();

        expect(conflictShown()).toBe(true);
        expect(document.getElementById('conflict-message').textContent)
          .toBe('The diagram edits could not be applied — the diagram edit cannot be applied: billing.emod does not parse');
        expect(document.getElementById('conflict-message').title)
          .toBe(document.getElementById('conflict-message').textContent);
        expect(panelText()).toBe(typed);
      });

      it('applies them once an apply already in flight settles, over what the panel holds then', async () => {
        await openEditable();
        const held = heldApply();
        fromMenu(sliceHeader('slice-1'), 'add-command');
        await settle();
        typeIntoPanel(typed);
        const before = applies();

        document.getElementById('keep-diagram-edits').click();
        await settle();
        expect(applies()).toBe(before);
        held.answer(appliedAnswer(editableDiagram(), { emod: 'emod = 1\n\nmodel "Older" {\n}\n' }));
        await settle();

        expect(applies()).toBe(before + 1);
        expect(panelText()).toBe(appliedSource);
        expect(conflictShown()).toBe(false);
      });
    });

    describe('keeping the source edits', () => {
      it('redraws the diagram from the panel when it parses, and leaves the panel text alone', async () => {
        await openInConflict();
        parseQueue = [Promise.resolve({ parsed: true, diagnostics: [], diagram: editableDiagram() })];

        document.getElementById('keep-source-edits').click();
        await settle();

        expect(lastParse()[0]).toBe(typed);
        expect(panelText()).toBe(typed);
        expect(canvasMarkup()).not.toContain('new-command-2');
        expect(canvasMarkup()).toContain('TakePayment');
        expect(conflictShown()).toBe(false);
        expect(markedStale()).toBe(false);
      });

      it.each([
        ['does not parse', typed, [Promise.resolve({ parsed: false, diagnostics: [{ file: 'billing.emod', line: 5, message: 'unexpected', severity: 'error' }], diagram: { nodes: [], edges: [] } })]],
        ['is empty', '', []],
      ])('redraws the diagram from the drawn source and keeps it marked out of date when the panel %s', async (_, panel, answers) => {
        await openEditable();
        typeIntoPanel(panel);
        fromMenu(sliceHeader('slice-1'), 'add-command');
        await settle();
        expect(conflictShown()).toBe(true);
        parseQueue = answers;

        document.getElementById('keep-source-edits').click();
        await settle();

        expect(panelText()).toBe(panel);
        expect(canvasMarkup()).not.toContain('new-command-2');
        expect(canvasMarkup()).toContain('TakePayment');
        expect(markedStale()).toBe(true);
        expect(conflictShown()).toBe(false);
      });

      it.each([
        ['Keep source edits', 'keep-source-edits'],
        ['a Render click', 'render-btn'],
      ])('%s puts back the diagram the last applied edit drew when the panel does not parse', async (_, button) => {
        await openEditable();
        fromMenu(sliceHeader('slice-1'), 'add-command');
        await settle();
        expect(panelText()).toBe(appliedSource);
        typeIntoPanel(appliedSource + 'context "Refunds" {\n');
        fromMenu(sliceHeader('slice-1'), 'add-event');
        await settle();
        expect(conflictShown()).toBe(true);
        parseQueue = [Promise.resolve({ parsed: false, diagnostics: [{ file: 'billing.emod', line: 9, message: 'unexpected', severity: 'error' }], diagram: { nodes: [], edges: [] } })];

        document.getElementById(button).click();
        await settle();

        expect(canvasMarkup()).toContain('new-command-2');
        expect(canvasMarkup()).not.toContain('new-event');
        expect(markedStale()).toBe(true);
        expect(conflictShown()).toBe(false);
      });

      it('is what a Render click during the conflict does', async () => {
        await openInConflict();
        parseQueue = [Promise.resolve({ parsed: true, diagnostics: [], diagram: editableDiagram() })];

        document.getElementById('render-btn').click();
        await settle();

        expect(lastParse()[0]).toBe(typed);
        expect(panelText()).toBe(typed);
        expect(canvasMarkup()).not.toContain('new-command-2');
        expect(conflictShown()).toBe(false);
      });

      it('never writes the answer of kept diagram edits that a Render click discarded while they were applied', async () => {
        await openInConflict();
        const held = heldApply();
        document.getElementById('keep-diagram-edits').click();
        await settle();
        parseQueue = [Promise.resolve({ parsed: false, diagnostics: [{ file: 'billing.emod', line: 5, message: 'unexpected', severity: 'error' }], diagram: { nodes: [], edges: [] } })];

        document.getElementById('render-btn').click();
        await settle();
        held.answer(appliedAnswer(editableDiagram()));
        await settle();

        expect(panelText()).toBe(typed);
        expect(canvasMarkup()).not.toContain('new-command-2');
        expect(markedStale()).toBe(true);
        expect(conflictShown()).toBe(false);
      });

      it('takes the diagram edits out of what counts as unsaved', async () => {
        await openInConflict();
        typeIntoPanel(billingSource);
        expect(marked()).toBe(true);

        document.getElementById('keep-source-edits').click();
        await settle();

        expect(marked()).toBe(false);
      });
    });

    describe('saving and leaving during a conflict', () => {
      it('saves exactly the panel text, and leaves the window marked with the notice shown', async () => {
        await openInConflict();
        saveAnswer = { name: 'billing.emod', path: '/models/billing.emod' };

        await save();

        expect(savedFile.content).toBe(typed);
        expect(marked()).toBe(true);
        expect(conflictShown()).toBe(true);
      });

      it.each([
        ['save', 'writes the panel and keeps the window open', false, 1],
        ['discard', 'lets the window close without saving', true, 0],
        ['cancel', 'keeps the window open with nothing saved', false, 0],
      ])('answering %s to the close question %s, with the conflict still standing', async (answer, _, leaves, saves) => {
        await openInConflict();
        typeIntoPanel(billingSource);
        saveAnswer = { name: 'billing.emod', path: '/models/billing.emod' };
        unsavedEditsAnswer = answer;
        const savedBefore = savedContents.length;

        const left = await requestLeave();
        await settle();

        expect(unsavedEditsAsked).toBe(1);
        expect(left).toBe(leaves);
        expect(savedContents.length - savedBefore).toBe(saves);
        expect(conflictShown()).toBe(true);
      });

      it('has no conflict once another model is open', async () => {
        await openInConflict();
        unsavedEditsAnswer = 'discard';

        deliverFile({ name: 'other.emod', path: '/models/other.emod', content: 'emod = 1\n\nmodel "Other" {\n}\n' });
        await settle();

        expect(unsavedEditsAsked).toBe(1);
        expect(panelText()).toBe('emod = 1\n\nmodel "Other" {\n}\n');
        expect(conflictShown()).toBe(false);
        expect(marked()).toBe(false);
      });

      it('waits for the kept diagram edits being applied before it saves', async () => {
        await openInConflict();
        saveAnswer = { name: 'billing.emod', path: '/models/billing.emod' };
        const held = heldApply();

        document.getElementById('keep-diagram-edits').click();
        await settle();
        const saving = save();
        await settle();
        expect(savedContents).toEqual([]);
        held.answer(appliedAnswer(editableDiagram()));
        await saving;
        await settle();

        expect(savedContents).toEqual([appliedSource]);
      });

      it('asks about another model only once the kept diagram edits being applied have landed', async () => {
        await openInConflict();
        const held = heldApply();
        unsavedEditsAnswer = 'cancel';

        document.getElementById('keep-diagram-edits').click();
        await settle();
        deliverFile({ name: 'other.emod', path: '/models/other.emod', content: 'emod = 1\n\nmodel "Other" {\n}\n' });
        await settle();
        expect(unsavedEditsAsked).toBe(0);
        held.answer(appliedAnswer(editableDiagram()));
        await settle();

        expect(unsavedEditsAsked).toBe(1);
        expect(panelText()).toBe(appliedSource);
      });
    });
  });

  describe('the field editor', () => {
    function diagramWithFields() {
      const diagram = editableDiagram();
      diagram.nodes[3].fields = [
        { name: 'amount', type: 'int', modifier: 'required' },
        { name: 'currency', type: 'string' },
      ];
      return diagram;
    }

    async function openFieldEditorOnTakePayment() {
      globalThis.INITIAL_DATA = null;
      parseResult = { diagnostics: [], diagram: diagramWithFields() };
      await startViewer();
      deliverFile({ name: 'billing.emod', path: '/models/billing.emod', content: billingSource });
      await flush();
      fromMenu(blockFor('command-1'), 'open-field-editor');
    }

    const fieldInput = (idx, field) =>
      document.querySelector('#dp-content .dp-field-input[data-idx="' + idx + '"][data-field="' + field + '"]');
    const sentFields = () => sentNodes().find((n) => n.id === 'command-1').fields;

    function leave(input, value) {
      input.focus();
      input.value = value;
      input.blur();
    }

    it.each([
      ['renaming a field', 0, 'name', 'total', [{ name: 'total', type: 'int', modifier: 'required' }, { name: 'currency', type: 'string' }]],
      ['retyping a field', 0, 'type', 'float', [{ name: 'amount', type: 'float', modifier: 'required' }, { name: 'currency', type: 'string' }]],
      ['setting a modifier', 1, 'modifier', 'optional', [{ name: 'amount', type: 'int', modifier: 'required' }, { name: 'currency', type: 'string', modifier: 'optional' }]],
    ])('%s and leaving the input writes the change into the panel', async (_, idx, field, value, fields) => {
      await openFieldEditorOnTakePayment();
      const before = applies();

      leave(fieldInput(idx, field), value);
      await settle();

      expect(applies()).toBe(before + 1);
      expect(sentFields()).toEqual(fields);
      expect(panelText()).toBe(appliedSource);
    });

    it('stays open with the text typed into it when the open file is reloaded from disk', async () => {
      await openFieldEditorOnTakePayment();
      document.querySelector('#dp-content .dp-add-field').click();
      const input = fieldInput(2, 'name');
      input.focus();
      input.value = 'note';
      parseQueue.push(Promise.resolve({ diagnostics: [], diagram: diagramWithFields() }));
      const reloaded = billingSource + '\n# other program\n';

      await changeOnDisk('/models/billing.emod', changedBilling(reloaded));

      expect(externalChangeAsked).toEqual([]);
      expect(panelText()).toBe(reloaded);
      expect(fieldEditor().open).toBe(true);
      expect(fieldInput(2, 'name').value).toBe('note');
      expect(document.activeElement).toBe(fieldInput(2, 'name'));
    });

    it('clearing the name of a field and leaving the input writes the change into the panel, and keeps the row open', async () => {
      await openFieldEditorOnTakePayment();
      const before = applies();

      leave(fieldInput(0, 'name'), '');
      await settle();

      expect(applies()).toBe(before + 1);
      expect(sentFields()).toEqual([{ name: '', type: 'int', modifier: 'required' }, { name: 'currency', type: 'string' }]);
      expect(panelText()).toBe(appliedSource);
      expect(fieldInput(1, 'name').value).toBe('');
      expect(fieldInput(1, 'type').value).toBe('int');
    });

    it('leaving an input whose value did not change asks the pipeline nothing', async () => {
      await openFieldEditorOnTakePayment();
      const before = applies();

      leave(fieldInput(0, 'name'), 'amount');
      leave(fieldInput(1, 'modifier'), '');
      await settle();

      expect(applies()).toBe(before);
      expect(panelText()).toBe(billingSource);
    });

    it('deleting a field with its button writes the change into the panel and keeps the editor open on the rest', async () => {
      await openFieldEditorOnTakePayment();
      const held = heldApply();

      document.querySelector('#dp-content .dp-field-delete[data-idx="0"]').click();
      await settle();
      expect(fieldEditor().open).toBe(true);
      expect(fieldInput(0, 'name').value).toBe('currency');
      expect(fieldInput(1, 'name')).toBeNull();
      held.answer(appliedAnswer(JSON.parse(JSON.stringify(lastApply()[2]))));
      await settle();

      expect(sentFields()).toEqual([{ name: 'currency', type: 'string' }]);
      expect(panelText()).toBe(appliedSource);
      expect(fieldEditor().open).toBe(true);
      expect(fieldInput(0, 'name').value).toBe('currency');
    });

    it('adding a row changes nothing in the panel until the row has a name, and then writes the field', async () => {
      await openFieldEditorOnTakePayment();
      const before = applies();

      document.querySelector('#dp-content .dp-add-field').click();
      await settle();

      expect(applies()).toBe(before);
      expect(panelText()).toBe(billingSource);
      expect(document.activeElement).toBe(fieldInput(2, 'name'));

      leave(fieldInput(2, 'name'), 'note');
      await settle();

      expect(applies()).toBe(before + 1);
      expect(sentFields()).toEqual([
        { name: 'amount', type: 'int', modifier: 'required' },
        { name: 'currency', type: 'string' },
        { name: 'note', type: 'string', modifier: '' },
      ]);
      expect(panelText()).toBe(appliedSource);
    });

    it('editing the type of a row with no name, or deleting it, asks the pipeline nothing', async () => {
      await openFieldEditorOnTakePayment();
      const before = applies();
      document.querySelector('#dp-content .dp-add-field').click();

      leave(fieldInput(2, 'type'), 'int');
      leave(fieldInput(2, 'modifier'), 'optional');
      await settle();
      expect(applies()).toBe(before);
      expect(fieldInput(2, 'type').value).toBe('int');

      document.querySelector('#dp-content .dp-field-delete[data-idx="2"]').click();
      await settle();

      expect(applies()).toBe(before);
      expect(fieldInput(2, 'name')).toBeNull();
      expect(panelText()).toBe(billingSource);
    });

    it('keeps a row with no name, the focus in it and what is typed there when another edit reaches the panel', async () => {
      await openFieldEditorOnTakePayment();
      const held = heldApply();
      document.querySelector('#dp-content .dp-add-field').click();
      leave(fieldInput(0, 'type'), 'float');
      await settle();
      const sent = JSON.parse(JSON.stringify(lastApply()[2]));
      fieldInput(2, 'type').focus();
      fieldInput(2, 'type').value = 'bool';

      held.answer(appliedAnswer(withoutUnnamedFields(sent)));
      await settle();

      expect(panelText()).toBe(appliedSource);
      expect(fieldInput(0, 'type').value).toBe('float');
      expect(fieldInput(2, 'name').value).toBe('');
      expect(document.activeElement).toBe(fieldInput(2, 'type'));
      expect(fieldInput(2, 'type').value).toBe('bool');
    });

    it('puts the window in conflict when the panel holds text the diagram does not show', async () => {
      await openFieldEditorOnTakePayment();
      typeIntoPanel(billingSource + '# typed\n');
      const before = applies();

      leave(fieldInput(0, 'type'), 'float');
      await settle();

      expect(applies()).toBe(before);
      expect(conflictShown()).toBe(true);
      expect(panelText()).toBe(billingSource + '# typed\n');
    });

    it('keeps the editor, the focus and what is typed in the next input when the first edit reaches the panel', async () => {
      await openFieldEditorOnTakePayment();
      const held = heldApply();

      fieldInput(0, 'type').focus();
      fieldInput(0, 'type').value = 'float';
      fieldInput(0, 'modifier').focus();
      await settle();
      const sent = JSON.parse(JSON.stringify(lastApply()[2]));
      fieldInput(0, 'modifier').value = 'opt';
      fieldInput(0, 'modifier').setSelectionRange(1, 1);
      held.answer(appliedAnswer(sent));
      await settle();

      expect(panelText()).toBe(appliedSource);
      expect(fieldEditor().open).toBe(true);
      expect(fieldEditor().text).toContain('TakePayment');
      expect(document.activeElement).toBe(fieldInput(0, 'modifier'));
      expect(fieldInput(0, 'modifier').value).toBe('opt');
      expect(fieldInput(0, 'modifier').selectionStart).toBe(1);
      expect(fieldInput(0, 'type').value).toBe('float');

      fieldInput(0, 'modifier').value = 'optional';
      fieldInput(0, 'modifier').blur();
      await settle();

      expect(sentFields()[0]).toEqual({ name: 'amount', type: 'float', modifier: 'optional' });
    });
  });

  describe('on a node a redraw numbers anew', () => {
    // A command added to the first slice comes before the second slice's in
    // the document, so the parse gives it the id the second slice's had.
    function diagramWithRefund() {
      const diagram = editableDiagram();
      diagram.nodes.push(
        { id: 'command-2', type: 'command', label: 'RefundPayment', parentId: 'slice-2', fields: [{ name: 'reason', type: 'string' }] },
        { id: 'event-3', type: 'event', label: 'RefundIssued', parentId: 'slice-2' },
      );
      diagram.edges.push({ source: 'command-2', target: 'event-2', type: 'flow' });
      return diagram;
    }

    async function addCommandHeldThen(gesture) {
      globalThis.INITIAL_DATA = null;
      parseResult = { diagnostics: [], diagram: diagramWithRefund() };
      await startViewer();
      deliverFile({ name: 'billing.emod', path: '/models/billing.emod', content: billingSource });
      await flush();
      const held = heldApply();
      fromMenu(sliceHeader('slice-1'), 'add-command');
      await settle();
      const added = nodeIdLabelled('new-command-2');
      const renumbered = JSON.parse(JSON.stringify(lastApply()[2]).split('"command-2"').join('"command-3"').split(added).join('command-2'));
      gesture();
      held.answer(appliedAnswer(renumbered));
      await settle();
    }

    it('reopens the field editor on the node it was open on, not on the one that took its id', async () => {
      await addCommandHeldThen(() => fromMenu(blockFor('command-2'), 'open-field-editor'));

      expect(fieldEditor().open).toBe(true);
      expect(fieldEditor().text).toContain('RefundPayment');
      expect(fieldEditor().text).not.toContain('new-command-2');
    });

    it('renames the node a rename box was opened on', async () => {
      await addCommandHeldThen(() => {
        fireMouse(blockFor('command-2'), 'dblclick');
        document.querySelector('body > input[type="text"]').value = 'IssueRefund';
      });

      document.querySelector('body > input[type="text"]').dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }));
      await settle();

      expect(sentNodes().find((n) => n.id === 'command-3').label).toBe('IssueRefund');
      expect(sentNodes().find((n) => n.id === 'command-2').label).toBe('new-command-2');
    });

    it('opens the field editor from a context menu raised before the redraw on the node it was raised over', async () => {
      await addCommandHeldThen(() => fireMouse(blockFor('command-2'), 'contextmenu'));

      menuItemFor('open-field-editor').click();

      expect(fieldEditor().text).toContain('RefundPayment');
    });
    it('keeps the guide line of an arrow begun from a port before an earlier edit is answered, and draws the arrow from that node', async () => {
      await addCommandHeldThen(() => fireMouseAt(portOf('command-2'), 'mousedown', 100, 100));
      const before = applies();

      expect(document.querySelector('.connect-preview')).not.toBeNull();

      releaseOver('event-3');
      finishDrag();
      await vi.waitFor(() => expect(applies()).toBe(before + 1));
      await settle();

      expect(sentEdge(nodeIdLabelled('RefundPayment'), 'event-3', 'flow')).toBe(true);
      expect(sentEdge(nodeIdLabelled('new-command-2'), 'event-3')).toBe(false);
    });

    it('repoints the arrow whose handle was pressed before an earlier edit is answered', async () => {
      await addCommandHeldThen(() => fireMouseAt(arrowHandle('command-2--event-2', 'target'), 'mousedown', 100, 100));
      const before = applies();

      releaseOver('event-3');
      finishDrag();
      await vi.waitFor(() => expect(applies()).toBe(before + 1));
      await settle();

      expect(sentEdge(nodeIdLabelled('RefundPayment'), 'event-3', 'flow')).toBe(true);
      expect(sentEdge(nodeIdLabelled('RefundPayment'), 'event-2')).toBe(false);
    });

    it('adds a command to the slice whose menu was raised before the redraw that numbers the slices anew', async () => {
      await openEditable();
      const held = heldApply();
      fromMenu(sliceHeader('slice-1'), 'move-slice-right');
      await settle();
      const swapped = JSON.parse(JSON.stringify(lastApply()[2])
        .split('"slice-1"').join('"slice-x"').split('"slice-2"').join('"slice-1"').split('"slice-x"').join('"slice-2"'));
      fireMouse(sliceHeader('slice-2'), 'contextmenu');
      held.answer(appliedAnswer(swapped));
      await settle();

      menuItemFor('add-command').click();
      await settle();

      const added = sentNodes().find((n) => n.type === 'command' && n.label.startsWith('new-command'));
      expect(sentNodes().find((n) => n.id === added.parentId).label).toBe('Review Payments');
    });

    it('deletes the arrow selected before the redraw', async () => {
      await addCommandHeldThen(() => fireMouse(arrowHit('command-2', 'event-2'), 'click'));
      const before = applies();

      pressKey('Backspace');
      await settle();

      expect(applies()).toBe(before + 1);
      expect(sentEdge('command-3', 'event-2')).toBe(false);
      expect(sentEdge('command-1', 'event-1', 'flow')).toBe(true);
    });

    it('deletes the arrow a context menu raised before the redraw was raised over', async () => {
      await addCommandHeldThen(() => fireMouse(arrowHit('command-2', 'event-2'), 'contextmenu'));
      const before = applies();

      menuItemFor('delete-arrow').click();
      await settle();

      expect(applies()).toBe(before + 1);
      expect(sentEdge('command-3', 'event-2')).toBe(false);
      expect(sentEdge('command-1', 'event-1', 'flow')).toBe(true);
    });

    it('draws an arrow begun before a pause in typing redraws the diagram from the node it was begun on', async () => {
      globalThis.INITIAL_DATA = null;
      parseResult = { diagnostics: [], diagram: diagramWithRefund() };
      await startViewer();
      deliverFile({ name: 'billing.emod', path: '/models/billing.emod', content: billingSource });
      await flush();
      const typedDiagram = JSON.parse(JSON.stringify(diagramWithRefund()).split('"command-2"').join('"command-3"'));
      typedDiagram.nodes.push({ id: 'command-2', type: 'command', label: 'VoidPayment', parentId: 'slice-1' });
      parseQueue = [Promise.resolve({ parsed: true, diagnostics: [], diagram: typedDiagram })];

      typeIntoPanel(billingSource + '# typed\n');
      fireMouseAt(portOf('command-2'), 'mousedown', 100, 100);
      await new Promise((resolve) => setTimeout(resolve, REVALIDATE_PAUSE_MS + 40));
      releaseOver('event-3');
      finishDrag();
      await settle();

      expect(lastApply()[0]).toBe(billingSource + '# typed\n');
      expect(sentEdge('command-3', 'event-3', 'flow')).toBe(true);
      expect(sentEdge('command-2', 'event-3')).toBe(false);
    });

    it('stays open on a node the canvas added once the parse of the applied source gives that node its own id', async () => {
      await openEditable();
      const held = heldApply();
      fromMenu(sliceHeader('slice-1'), 'add-command');
      await settle();
      const added = nodeIdLabelled('new-command-2');
      fromMenu(blockFor(added), 'open-field-editor');
      expect(fieldEditor().text).toContain('new-command-2');

      const renumbered = JSON.parse(JSON.stringify(lastApply()[2]).split(added).join('command-2'));
      held.answer(appliedAnswer(renumbered));
      await settle();

      expect(blockFor('command-2')).not.toBeNull();
      expect(fieldEditor().open).toBe(true);
      expect(fieldEditor().text).toContain('new-command-2');
    });

    it('repoints the arrow whose handle was pressed before a pause in typing redraws the diagram', async () => {
      globalThis.INITIAL_DATA = null;
      parseResult = { diagnostics: [], diagram: diagramWithRefund() };
      await startViewer();
      deliverFile({ name: 'billing.emod', path: '/models/billing.emod', content: billingSource });
      await flush();
      const typedDiagram = JSON.parse(JSON.stringify(diagramWithRefund()).split('"command-2"').join('"command-3"'));
      typedDiagram.nodes.push({ id: 'command-2', type: 'command', label: 'VoidPayment', parentId: 'slice-1' });
      parseQueue = [Promise.resolve({ parsed: true, diagnostics: [], diagram: typedDiagram })];
      const before = applies();

      typeIntoPanel(billingSource + '# typed\n');
      fireMouseAt(arrowHandle('command-2--event-2', 'target'), 'mousedown', 100, 100);
      await new Promise((resolve) => setTimeout(resolve, REVALIDATE_PAUSE_MS + 40));
      releaseOver('event-3');
      finishDrag();
      await settle();

      expect(applies()).toBe(before + 1);
      expect(sentEdge('command-3', 'event-3', 'flow')).toBe(true);
      expect(sentEdge('command-3', 'event-2')).toBe(false);
    });

    it('drops an arrow begun from a node that a pause in typing takes out of the diagram, and draws nothing from the node that took its id', async () => {
      globalThis.INITIAL_DATA = null;
      parseResult = { diagnostics: [], diagram: diagramWithRefund() };
      await startViewer();
      deliverFile({ name: 'billing.emod', path: '/models/billing.emod', content: billingSource });
      await flush();
      const typedDiagram = editableDiagram();
      typedDiagram.nodes.push({ id: 'command-2', type: 'command', label: 'VoidPayment', parentId: 'slice-1' });
      parseQueue = [Promise.resolve({ parsed: true, diagnostics: [], diagram: typedDiagram })];
      const before = applies();

      typeIntoPanel(billingSource + '# typed\n');
      fireMouseAt(portOf('command-2'), 'mousedown', 100, 100);
      await new Promise((resolve) => setTimeout(resolve, REVALIDATE_PAUSE_MS + 40));
      releaseOver('event-1');
      finishDrag();
      await settle();

      expect(applies()).toBe(before);
    });
  });

  describe('moving a block to another slice', () => {
    function towards(nodeId, sliceId) {
      const rect = blockFor(nodeId).querySelector('rect');
      const slice = document.querySelector('.slice-box[data-slice-id="' + sliceId + '"]');
      const centre = (el) => ({
        x: Number(el.getAttribute('x')) + Number(el.getAttribute('width')) / 2,
        y: Number(el.getAttribute('y')) + Number(el.getAttribute('height')) / 2,
      });
      return { dx: centre(slice).x - centre(rect).x, dy: centre(slice).y - centre(rect).y };
    }

    function dragOnto(nodeId, sliceId) {
      const { dx, dy } = towards(nodeId, sliceId);
      dragBy(blockFor(nodeId), dx, dy);
    }

    it('writes a block dragged onto another slice into the panel, declared in that slice', async () => {
      await openEditable();
      const before = applies();

      dragOnto('command-1', 'slice-2');
      await settle();

      expect(applies()).toBe(before + 1);
      expect(sentNodes().find((n) => n.id === 'command-1').parentId).toBe('slice-2');
      expect(panelText()).toBe(appliedSource);
    });

    it('moves a block whose drag is open when an earlier edit is answered, and applies both edits', async () => {
      await openEditable();
      const held = heldApply();
      rename(blockFor('event-2'), 'PaymentReversed');
      await settle();
      const sent = JSON.parse(JSON.stringify(lastApply()[2]));
      const before = applies();
      const { dx, dy } = towards('command-1', 'slice-2');

      fireMouseAt(blockFor('command-1'), 'mousedown', 100, 100);
      fireMouseAt(document, 'mousemove', 100 + DRAG_THRESHOLD + 1, 100);
      fireMouseAt(document, 'mousemove', 100 + dx, 100 + dy);
      held.answer(appliedAnswer(sent));
      await settle();
      fireMouseAt(document, 'mouseup', 100 + dx, 100 + dy);
      await vi.waitFor(() => expect(applies()).toBe(before + 1));
      await settle();

      expect(sentNodes().find((n) => n.id === 'command-1').parentId).toBe('slice-2');
      expect(sentNodes().find((n) => n.id === 'event-2').label).toBe('PaymentReversed');
      expect(panelText()).toBe(appliedSource);
    });

    it('moves a block on a diagram with no source behind it, and Export writes the move', async () => {
      globalThis.INITIAL_DATA = { diagram: editableDiagram() };
      await startViewer();
      const before = applies();
      modifiedReports.length = 0;

      dragOnto('command-1', 'slice-2');
      await settle();
      document.getElementById('export-emod').click();
      await settle();

      expect(applies()).toBe(before);
      expect(conflictShown()).toBe(false);
      expect(modifiedReports).toEqual([]);
      const exported = platform.exportEmod.mock.calls[platform.exportEmod.mock.calls.length - 1][0];
      expect(exported.nodes.find((n) => n.id === 'command-1').parentId).toBe('slice-2');
    });
  });

  describe('visual state', () => {
    const visualGestures = [
      ['dragging a block inside its slice', () => dragBy(blockFor('command-1'), 0, 20)],
      ['panning', () => dragBy(document.getElementById('diagram-canvas'), 60, 60)],
      ['zooming', () => document.getElementById('diagram-canvas').dispatchEvent(new WheelEvent('wheel', { deltaY: -120, bubbles: true, cancelable: true }))],
      ['fitting the diagram to the view', () => document.getElementById('fit-view').click()],
      ['resetting the layout', () => {
        dragBy(blockFor('command-1'), 0, 20);
        document.getElementById('reset-layout').click();
      }],
      ['hiding a slice from the visibility tree', () => {
        document.getElementById('visibility-toggle').click();
        hideFromVisibilityTree('slice-2');
      }],
      ['collapsing and expanding the data panel', () => document.getElementById('data-panel-header').click()],
      ['opening the minimap, the legend and the diagnostics panel', () => {
        document.getElementById('minimap-toggle').click();
        document.getElementById('legend-toggle').click();
        document.getElementById('diagnostics-badge').click();
      }],
      ['selecting a block and highlighting an aggregate', () => {
        fireMouse(blockFor('command-1'), 'click');
        fireMouse(document.querySelector('.agg-label[data-agg-id="aggregate-1"]'), 'click');
      }],
    ];

    it.each(visualGestures)('%s asks the pipeline nothing and leaves the panel alone', async (_, gesture) => {
      await openEditable();
      const before = applies();

      gesture();
      await settle();

      expect(applies()).toBe(before);
      expect(panelText()).toBe(billingSource);
    });

    // A node the viewer adds carries an id made from the clock, so two runs of
    // the same gesture are compared with that id taken out.
    function sentWithoutNewIds() {
      const diagram = JSON.parse(JSON.stringify(lastApply()[2]));
      const renamed = new Map();
      diagram.nodes.forEach((n) => {
        if (n.id.startsWith('_')) {
          renamed.set(n.id, 'new:' + n.label);
          n.id = 'new:' + n.label;
        }
      });
      diagram.edges.forEach((e) => {
        e.source = renamed.get(e.source) || e.source;
        e.target = renamed.get(e.target) || e.target;
      });
      return diagram;
    }

    it('sends a diagram edit made after all of them exactly as it sends the same edit made without them', async () => {
      await openEditable();
      fromMenu(sliceHeader('slice-1'), 'add-flow');
      await settle();
      const withoutVisualState = sentWithoutNewIds();

      document.body.innerHTML = '';
      await openEditable();
      visualGestures.forEach(([, gesture]) => gesture());
      await settle();
      fromMenu(sliceHeader('slice-1'), 'add-flow');
      await settle();

      expect(sentWithoutNewIds()).toEqual(withoutVisualState);
    });
  });
});

// Every way a different file's model reaches the screen runs one guard, so a
// new way of opening one cannot arrive unguarded.
describe('a model arriving over unsaved edits', () => {
  const otherFile = { name: 'other.emod', path: '/models/other.emod', content: 'emod = 1\nmodel "Other"\n' };
  const editedSource = 'emod = 1\n\nmodel "Billing Edited" {\n}\n';

  async function openBillingThenEdit() {
    await openBilling();
    typeIntoPanel(editedSource);
  }

  function dropOther() {
    const file = new File([''], 'other.emod');
    file._content = otherFile.content;
    fireDrop(document.getElementById('data-panel-body'), file);
    return flush();
  }

  function onScreen() {
    return {
      source: document.getElementById('source-input').value,
      title: windowTitle,
      path: document.getElementById('stat-file').textContent,
      name: document.getElementById('model-name-display').textContent,
    };
  }

  it('asks before a delivered model replaces anything on screen', async () => {
    await openBillingThenEdit();
    const before = onScreen();
    unsavedEditsAnswer = 'cancel';

    deliverFile(otherFile);
    await flush();

    expect(unsavedEditsAsked).toBe(1);
    expect(onScreen()).toEqual(before);
  });

  it('asks before a dropped model replaces anything on screen', async () => {
    await openBillingThenEdit();
    const before = onScreen();
    unsavedEditsAnswer = 'cancel';

    await dropOther();

    expect(unsavedEditsAsked).toBe(1);
    expect(onScreen()).toEqual(before);
  });

  it('leaves the window still marked and writes nothing when the answer is cancel', async () => {
    await openBillingThenEdit();
    unsavedEditsAnswer = 'cancel';

    deliverFile(otherFile);
    await flush();

    expect(savedFile).toBeNull();
    expect(modifiedReports[modifiedReports.length - 1]).toBe(true);
  });

  it('replaces the model and writes nothing when the answer is discard', async () => {
    await openBillingThenEdit();
    unsavedEditsAnswer = 'discard';

    deliverFile(otherFile);
    await flush();

    expect(savedFile).toBeNull();
    expect(onScreen().source).toBe(otherFile.content);
    expect(windowTitle).toBe('other.emod — Emod Diagram Viewer');
  });

  it('writes the edits to the file they belong to, then opens the arriving model', async () => {
    await openBillingThenEdit();
    unsavedEditsAnswer = 'save';
    saveAnswer = { name: 'billing.emod', path: '/models/billing.emod' };

    deliverFile(otherFile);
    await flush();

    expect(savedFile).toEqual({ name: 'billing.emod', content: editedSource, path: '/models/billing.emod' });
    expect(onScreen().source).toBe(otherFile.content);
  });

  it('keeps the model on screen when the save it was asked for is refused', async () => {
    await openBillingThenEdit();
    unsavedEditsAnswer = 'save';
    saveFails = 'permission denied';

    deliverFile(otherFile);
    await flush();

    expect(onScreen().source).toBe(editedSource);
    expect(windowTitle).toBe('billing.emod — Emod Diagram Viewer');
  });

  it('keeps the model on screen when the location dialog for that save is cancelled', async () => {
    await startEmpty();
    typeIntoPanel('emod = 1\nmodel "Pasted"\n');
    unsavedEditsAnswer = 'save';
    saveAnswer = null;

    deliverFile(otherFile);
    await flush();

    expect(onScreen().source).toBe('emod = 1\nmodel "Pasted"\n');
  });

  it('asks nothing when there is nothing unsaved to lose', async () => {
    await openBilling();

    deliverFile(otherFile);
    await flush();

    expect(unsavedEditsAsked).toBe(0);
    expect(onScreen().source).toBe(otherFile.content);
  });

  it('asks nothing when a dropped model replaces one with nothing unsaved', async () => {
    await openBilling();

    await dropOther();

    expect(unsavedEditsAsked).toBe(0);
    expect(onScreen().source).toBe(otherFile.content);
  });

  // Both are refused before anything would be replaced, so there is nothing to
  // ask about — and asking would make an unreadable file interrupt twice.
  it('reports a file it could not read without asking anything', async () => {
    await openBillingThenEdit();

    deliverFile({ error: 'reading /models/other.emod: permission denied' });
    await flush();

    expect(unsavedEditsAsked).toBe(0);
    expect(document.getElementById('render-status').textContent).toContain('permission denied');
    expect(onScreen().source).toBe(editedSource);
  });

  it('reports an empty file without asking anything', async () => {
    await openBillingThenEdit();

    deliverFile({ name: 'empty.emod', path: '/models/empty.emod', content: '   \n' });
    await flush();

    expect(unsavedEditsAsked).toBe(0);
    expect(document.getElementById('render-status').textContent).toContain('empty.emod is empty');
    expect(onScreen().source).toBe(editedSource);
  });
});

// The question and the act it authorises are separated by however long the user
// takes to answer, so two of them in flight at once is the shape that loses
// work: the save the first answer asks for reads the panel and the open file
// when it runs, not when the question was put.
describe('two models arriving at once', () => {
  const editedSource = 'emod = 1\n\nmodel "Billing Edited" {\n}\n';

  // Each call gets its own deferred, so the dialogs can be answered in any
  // order — which is what a user with two of them on screen can do.
  function deferredDialogs() {
    const pending = [];
    unsavedEditsAnswerer = () => new Promise((resolve) => pending.push(resolve));
    return pending;
  }

  it('never saves an arriving model under the answer given for the departing one', async () => {
    await openBilling();
    typeIntoPanel(editedSource);
    const dialogs = deferredDialogs();
    saveAnswer = { name: 'billing.emod', path: '/models/billing.emod' };

    deliverFile({ name: 'b.emod', path: '/models/b.emod', content: 'emod = 1\nmodel "B"\n' });
    await flush();
    deliverFile({ name: 'c.emod', path: '/models/c.emod', content: 'emod = 1\nmodel "C"\n' });
    await flush();

    // Only the first ask may be on screen; the second waits its turn.
    expect(dialogs).toHaveLength(1);

    dialogs[0]('save');
    await flush();
    await flush();

    expect(savedFile.content).toBe(editedSource);
    expect(savedFile.path).toBe('/models/billing.emod');
  });

  // A rejected turn left on the queue would wedge every later open, drop, close
  // and quit behind it, which is the whole app's file handling.
  it('reports a question that could not be answered and keeps the model, then keeps answering', async () => {
    await openBilling();
    typeIntoPanel(editedSource);
    unsavedEditsAnswerer = () => Promise.reject(new Error('the host dialog exploded'));

    deliverFile({ name: 'b.emod', path: '/models/b.emod', content: 'emod = 1\nmodel "B"\n' });
    await flush();
    await flush();

    expect(document.getElementById('render-status').textContent).toContain('the host dialog exploded');
    expect(document.getElementById('source-input').value).toBe(editedSource);

    unsavedEditsAnswerer = null;
    unsavedEditsAnswer = 'discard';
    deliverFile({ name: 'c.emod', path: '/models/c.emod', content: 'emod = 1\nmodel "C"\n' });
    await flush();
    await flush();

    expect(document.getElementById('source-input').value).toBe('emod = 1\nmodel "C"\n');
  });

  it('asks the second time against the model the first answer left on screen', async () => {
    await openBilling();
    typeIntoPanel(editedSource);
    const dialogs = deferredDialogs();

    deliverFile({ name: 'b.emod', path: '/models/b.emod', content: 'emod = 1\nmodel "B"\n' });
    await flush();
    deliverFile({ name: 'c.emod', path: '/models/c.emod', content: 'emod = 1\nmodel "C"\n' });
    await flush();

    dialogs[0]('discard');
    await flush();
    await flush();

    // b replaced the edited model and is itself unedited, so the second open
    // has nothing to lose and asks nothing further.
    expect(dialogs).toHaveLength(1);
    expect(document.getElementById('source-input').value).toBe('emod = 1\nmodel "C"\n');
    expect(savedFile).toBeNull();
  });
});

// The host keeps the list of what has been opened, and the viewer is the only
// side that knows the moment a file becomes the model on screen — so it says so
// through the seam, from the one branch every entry point already passes.
describe('what the viewer says it has opened', () => {
  it('remembers a file the host opened, by its path, once', async () => {
    await openBilling();

    expect(remembered).toEqual(['/models/billing.emod']);
  });

  it('remembers a file the host dropped, by the real path the host resolved', async () => {
    await startEmpty();

    await deliverDroppedFiles([{
      name: 'hotel.emod',
      read: () => Promise.resolve({ name: 'hotel.emod', path: '/models/hotel.emod', content: 'emod = 1\n\nmodel "Hotel" {\n}\n' }),
    }]);
    await flush();

    expect(remembered).toEqual(['/models/hotel.emod']);
  });

  it('remembers a file again when it is opened again, because the host decides what it already holds', async () => {
    await openBilling();

    deliverFile({ name: 'billing.emod', path: '/models/billing.emod', content: billingSource });
    await flush();

    expect(remembered).toEqual(['/models/billing.emod', '/models/billing.emod']);
  });

  it('remembers nothing for pasted source, which has no location behind it', async () => {
    await startEmpty();

    document.getElementById('source-input').value = billingSource;
    document.getElementById('render-btn').click();
    await flush();

    expect(remembered).toEqual([]);
    expect(document.getElementById('render-status').textContent).toBe('✓ Rendered');
  });

  it('remembers nothing for a drop the page read itself, which carries no location', async () => {
    await startEmpty();

    const file = new File([''], 'hotel.emod');
    file._content = 'emod = 1\n\nmodel "Hotel" {\n}\n';
    fireDrop(document.getElementById('data-panel-body'), file);
    await flush();

    expect(document.getElementById('source-input').value).toContain('Hotel');
    expect(remembered).toEqual([]);
  });

  it('remembers nothing for a file whose render the parser rejects, because it never became the model on screen', async () => {
    globalThis.INITIAL_DATA = null;
    await startViewer();
    parseQueue.push(Promise.reject(new Error('nothing to render')));

    deliverFile({ name: 'broken.emod', path: '/models/broken.emod', content: 'emod = 1\n' });
    await flush();

    expect(document.getElementById('render-status').textContent).toContain('nothing to render');
    expect(remembered).toEqual([]);
  });

  it('remembers the location a save to a new location chose, and the model is that file now', async () => {
    await openBilling();
    saveAnswer = { name: 'copy.emod', path: '/models/copy.emod' };

    await save({ chooseLocation: true });

    expect(remembered).toEqual(['/models/billing.emod', '/models/copy.emod']);
  });

  it('remembers where pasted source was first saved', async () => {
    await startEmpty();
    document.getElementById('source-input').value = billingSource;
    saveAnswer = { name: 'hotel.emod', path: '/models/hotel.emod' };

    await save();

    expect(remembered).toEqual(['/models/hotel.emod']);
  });

  it('remembers nothing for a save back to the file already open', async () => {
    await openBilling();
    saveAnswer = { name: 'billing.emod', path: '/models/billing.emod' };

    await save();

    expect(remembered).toEqual(['/models/billing.emod']);
  });

  it('remembers nothing for a save whose location dialog was cancelled', async () => {
    await openBilling();
    saveAnswer = null;

    await save({ chooseLocation: true });

    expect(remembered).toEqual(['/models/billing.emod']);
  });

  it('keeps a save confirmation first when the recording the save prompted is refused', async () => {
    await startEmpty();
    document.getElementById('source-input').value = billingSource;
    saveAnswer = { name: 'hotel.emod', path: '/models/hotel.emod' };
    rememberFails = 'writing /Users/me/Library/Application Support/emod/recent-files.json: permission denied';

    await save();

    const bar = document.getElementById('save-status');
    expect(bar.textContent.startsWith('✓ Saved hotel.emod')).toBe(true);
    expect(bar.textContent).toContain('recent files not saved');
    expect(bar.title).toContain('permission denied');
    expect(bar.classList.contains('failed')).toBe(false);
    expect(remembered).toEqual(['/models/hotel.emod']);
  });

  it('leaves a newer confirmation alone when an older recording is refused late', async () => {
    await startEmpty();
    document.getElementById('source-input').value = billingSource;
    const refusals = [];
    rememberAnswerer = () => new Promise((resolve, reject) => { refusals.push(reject); });

    saveAnswer = { name: 'hotel.emod', path: '/models/hotel.emod' };
    await save();
    saveAnswer = { name: 'copy.emod', path: '/models/copy.emod' };
    await save({ chooseLocation: true });
    // The older recording's refusal lands last, which is the order a queue
    // that answers in turn cannot produce but a slow write can.
    refusals[1](new Error('writing recent-files.json: permission denied'));
    await flush();
    refusals[0](new Error('writing recent-files.json: permission denied'));
    await flush();

    const bar = document.getElementById('save-status');
    expect(bar.textContent.startsWith('✓ Saved copy.emod')).toBe(true);
    expect(bar.textContent).not.toContain('hotel.emod');
    expect(bar.classList.contains('failed')).toBe(false);
  });

  it('leaves a save confirmation alone when the recording an earlier open prompted is refused late', async () => {
    const refusals = [];
    rememberAnswerer = () => new Promise((resolve, reject) => { refusals.push(reject); });
    await openBilling();
    saveAnswer = { name: 'billing.emod', path: '/models/billing.emod' };
    await save();

    refusals[0](new Error('writing recent-files.json: permission denied'));
    await flush();

    const bar = document.getElementById('save-status');
    expect(bar.textContent).toBe('✓ Saved billing.emod');
    expect(bar.classList.contains('failed')).toBe(false);
  });

  it('reports a recording the host refused in the bar, with the model open and the panel as it was', async () => {
    rememberFails = 'writing /Users/me/Library/Application Support/emod/recent-files.json: permission denied';

    await openBilling();

    const bar = document.getElementById('save-status');
    expect(bar.textContent).toContain('Recent files');
    expect(bar.textContent).toContain('permission denied');
    expect(bar.title).toContain('recent-files.json');
    expect(bar.classList.contains('hidden')).toBe(false);
    expect(bar.classList.contains('failed')).toBe(true);
    expect(document.getElementById('diagram-canvas').innerHTML).toContain('TakePayment');
    expect(document.getElementById('render-status').textContent).toBe('✓ Rendered');
    expect(document.getElementById('data-panel').classList.contains('collapsed')).toBe(true);
    expect(windowTitle).toBe('billing.emod — Emod Diagram Viewer');
  });
});

describe('the AI panel', () => {
  it('asks the host one time to mount the AI panel as the page starts, with the store that holds the page', async () => {
    platform.mountAIPanel.mockClear();
    let svgAtMount = null;
    platform.mountAIPanel.mockImplementationOnce((store) => { svgAtMount = store.dom.svg; });

    await startEmpty();

    expect({ calls: platform.mountAIPanel.mock.calls.length, svg: svgAtMount })
      .toEqual({ calls: 1, svg: document.getElementById('diagram-canvas') });
  });
});

describe('an AI proposal the user accepted', () => {
  const accepted = billingSource + '\ncontext "Refunds" {\n  slice "Refund Payment" {\n  }\n}\n';

  function billingWithRefundSlice() {
    const diagram = billingDiagram();
    diagram.nodes.push({ id: 'context-2', type: 'context', label: 'Refunds', parentId: null });
    diagram.nodes.push({ id: 'slice-2', type: 'slice', label: 'Refund Payment', parentId: 'context-2' });
    return diagram;
  }

  async function openBillingForThePanel() {
    let pageStore = null;
    platform.mountAIPanel.mockImplementationOnce((s) => { pageStore = s; });
    await openBilling();
    return pageStore;
  }

  async function accept(store, source) {
    parseResult = { diagnostics: [], diagram: billingWithRefundSlice() };
    bus.emit('ai:apply', { store, source });
    await flush();
  }

  it('puts the source in the panel, draws its slice and marks the window as unsaved', async () => {
    const store = await openBillingForThePanel();
    expect(canvasMarkup()).not.toContain('Refund Payment');

    await accept(store, accepted);

    expect(document.getElementById('source-input').value).toBe(accepted);
    expect(lastParse()[0]).toBe(accepted);
    expect(canvasMarkup()).toContain('Refund Payment');
    expect(marked()).toBe(true);
  });

  it('writes the accepted source to the open file on the next save', async () => {
    const store = await openBillingForThePanel();
    await accept(store, accepted);
    saveAnswer = { name: 'billing.emod', path: '/models/billing.emod' };

    await save();

    expect(savedFile).toEqual({ name: 'billing.emod', content: accepted, path: '/models/billing.emod' });
    expect(marked()).toBe(false);
  });

  it('asks about the unsaved edits before the window closes', async () => {
    const store = await openBillingForThePanel();
    await accept(store, accepted);
    unsavedEditsAnswer = 'cancel';

    await expect(requestLeave()).resolves.toBe(false);
    expect(unsavedEditsAsked).toBe(1);
  });

  it('asks which version to keep when the file changes on disk', async () => {
    const store = await openBillingForThePanel();
    await accept(store, accepted);

    await changeOnDisk('/models/billing.emod', changedBilling(billingOnDisk));

    expect(externalChangeAsked).toEqual(['billing.emod']);
    expect(document.getElementById('source-input').value).toBe(accepted);
  });

  it('writes no file by itself', async () => {
    const store = await openBillingForThePanel();

    await accept(store, accepted);

    expect(savedFile).toBeNull();
    expect(savedContents).toEqual([]);
    expect(document.getElementById('source-input').value).toBe(accepted);
  });

  it('keeps the accepted source in the panel when the host refuses its parse and no diagram is on screen, as Render does', async () => {
    let store = null;
    platform.mountAIPanel.mockImplementationOnce((s) => { store = s; });
    globalThis.INITIAL_DATA = null;
    parseResult = { diagnostics: [], diagram: { model_name: 'Billing', nodes: [], edges: [] } };
    await startViewer();
    deliverFile({ name: 'billing.emod', path: '/models/billing.emod', content: billingSource });
    await flush();
    parseQueue = [Promise.reject(new Error('pipeline panic: index out of range'))];

    bus.emit('ai:apply', { store, source: accepted });
    await flush();

    expect({
      panel: document.getElementById('source-input').value,
      status: document.getElementById('render-status').textContent,
      marked: marked(),
    }).toEqual({ panel: accepted, status: '✗ pipeline panic: index out of range', marked: true });
  });

  it('keeps the diagram on screen marked out of date when the source does not parse', async () => {
    const store = await openBillingForThePanel();
    const broken = billingSource + '\ncontext "Refunds" {\n';
    parseQueue = [Promise.resolve({
      parsed: false,
      diagnostics: [{ line: 6, message: 'unclosed block', severity: 'error' }],
      diagram: { nodes: [], edges: [] },
    })];

    bus.emit('ai:apply', { store, source: broken });
    await flush();

    expect(document.getElementById('source-input').value).toBe(broken);
    expect(markedStale()).toBe(true);
    expect(canvasMarkup()).toContain('TakePayment');
    expect(marked()).toBe(true);
  });

  it('names the new open file in the store when an open emits model:updated, which the chat reads to mark a proposal out of date', async () => {
    const store = await openBillingForThePanel();
    const filesAtUpdate = [];
    const recordFile = ({ store: s }) => { if (s === store) filesAtUpdate.push(s.currentFile && s.currentFile.path); };
    bus.on('model:updated', recordFile);
    try {
      deliverFile({ name: 'hotel.emod', path: '/models/hotel.emod', content: billingSource });
      await flush();
    } finally {
      bus.off('model:updated', recordFile);
    }

    expect(filesAtUpdate).toEqual(['/models/hotel.emod']);
  });

  it('emits model:saved with the file that a save replaced, which the chat reads to keep a proposal current', async () => {
    const store = await openBillingForThePanel();
    const saves = [];
    const recordSave = ({ store: s, previousFile }) => {
      if (s === store) saves.push({ from: previousFile && previousFile.path, to: s.currentFile.path });
    };
    bus.on('model:saved', recordSave);
    try {
      saveAnswer = { name: 'billing-copy.emod', path: '/archive/billing-copy.emod' };
      await save({ chooseLocation: true });
    } finally {
      bus.off('model:saved', recordSave);
    }

    expect(saves).toEqual([{ from: '/models/billing.emod', to: '/archive/billing-copy.emod' }]);
  });

  it('emits no model:saved for a save that lands after another file opened', async () => {
    const store = await openBillingForThePanel();
    const saves = [];
    const recordSave = ({ store: s }) => { if (s === store) saves.push(s.currentFile.path); };
    let releaseWrite;
    saveAnswer = { name: 'billing.emod', path: '/models/billing.emod' };
    saveHangs = new Promise((resolve) => { releaseWrite = resolve; });
    bus.on('model:saved', recordSave);
    try {
      const saving = save();
      await flush();
      saveHangs = null;
      deliverFile({ name: 'hotel.emod', path: '/models/hotel.emod', content: 'emod = 1\n\nmodel "Hotel" {\n}\n' });
      await flush();
      releaseWrite();
      await saving;
      await flush();
    } finally {
      bus.off('model:saved', recordSave);
    }

    expect({ saves, open: store.currentFile.path }).toEqual({ saves: [], open: '/models/hotel.emod' });
  });

  it('changes nothing when the proposal names the store of another page', async () => {
    await openBillingForThePanel();
    const parsesBefore = parses();
    modifiedReports.length = 0;

    await accept(createStore(), accepted);

    expect(document.getElementById('source-input').value).toBe(billingSource);
    expect(parses()).toBe(parsesBefore);
    expect(canvasMarkup()).not.toContain('Refund Payment');
    expect(modifiedReports).toEqual([]);
  });
});

// The host watches one file for other programs' writes, and only the viewer
// knows which file is open: it says so every time it commits one.
describe('what the viewer asks the host to watch', () => {
  it('asks the host to watch nothing as the page starts, before it asks for the initial state', async () => {
    await startEmpty();

    expect(watchRequests).toEqual(['']);
    expect(platform.watchOpenFile.mock.invocationCallOrder[0])
      .toBeLessThan(platform.initialState.mock.invocationCallOrder[0]);
  });

  it('watches a file the host opened once its render has committed it', async () => {
    await openBilling();

    expect(watchRequests).toEqual(['', '/models/billing.emod']);
  });

  it('watches nothing new while a file the host opened is still being parsed', async () => {
    globalThis.INITIAL_DATA = null;
    await startViewer();
    let releaseParse;
    parseQueue.push(new Promise((resolve) => { releaseParse = resolve; }));

    deliverFile({ name: 'billing.emod', path: '/models/billing.emod', content: billingSource });
    await flush();
    expect(watchRequests).toEqual(['']);

    releaseParse({ diagnostics: [], diagram: billingDiagram() });
    await flush();
    expect(watchRequests).toEqual(['', '/models/billing.emod']);
  });

  it('watches a file the host dropped, by the real path the host resolved', async () => {
    await startEmpty();

    await deliverDroppedFiles([{
      name: 'hotel.emod',
      read: () => Promise.resolve({ name: 'hotel.emod', path: '/models/hotel.emod', content: 'emod = 1\n\nmodel "Hotel" {\n}\n' }),
    }]);
    await flush();

    expect(watchRequests).toEqual(['', '/models/hotel.emod']);
  });

  it('keeps watching the file open before one whose render the parser rejects', async () => {
    await openBilling();
    parseQueue.push(Promise.reject(new Error('nothing to render')));

    deliverFile({ name: 'broken.emod', path: '/models/broken.emod', content: 'emod = 1\n' });
    await flush();

    expect(document.getElementById('render-status').textContent).toContain('nothing to render');
    expect(watchRequests).toEqual(['', '/models/billing.emod']);
  });

  it('watches nothing once a model with no location is opened, so the file open before it is no longer watched', async () => {
    await openBilling();

    const file = new File([''], 'hotel.emod');
    file._content = 'emod = 1\n\nmodel "Hotel" {\n}\n';
    fireDrop(document.getElementById('data-panel-body'), file);
    await flush();

    expect(document.getElementById('source-input').value).toContain('Hotel');
    expect(watchRequests).toEqual(['', '/models/billing.emod', '']);
  });

  it('watches the location a save to a new location chose', async () => {
    await openBilling();
    saveAnswer = { name: 'copy.emod', path: '/models/copy.emod' };

    await save({ chooseLocation: true });

    expect(watchRequests).toEqual(['', '/models/billing.emod', '/models/copy.emod']);
  });

  it('watches where pasted source was first saved', async () => {
    await startEmpty();
    document.getElementById('source-input').value = billingSource;
    saveAnswer = { name: 'hotel.emod', path: '/models/hotel.emod' };

    await save();

    expect(watchRequests).toEqual(['', '/models/hotel.emod']);
  });

  it('asks nothing new for a save back to the file already open', async () => {
    await openBilling();
    saveAnswer = { name: 'billing.emod', path: '/models/billing.emod' };

    await save();

    expect(watchRequests).toEqual(['', '/models/billing.emod']);
  });

  it('asks nothing new for a save whose location dialog was cancelled', async () => {
    await openBilling();
    saveAnswer = null;

    await save({ chooseLocation: true });

    expect(watchRequests).toEqual(['', '/models/billing.emod']);
  });

  it('asks nothing new for a save whose file another open replaced while it was written', async () => {
    await openBilling();
    let releaseSave;
    saveHangs = new Promise((resolve) => { releaseSave = resolve; });
    saveAnswer = { name: 'copy.emod', path: '/models/copy.emod' };
    const saving = save({ chooseLocation: true });

    deliverFile({ name: 'hotel.emod', path: '/models/hotel.emod', content: 'emod = 1\n\nmodel "Hotel" {\n}\n' });
    await flush();
    releaseSave();
    await saving;

    expect(watchRequests).toEqual(['', '/models/billing.emod', '/models/hotel.emod']);
  });

  it('reports a watch the host refused in the bar, with the model open', async () => {
    watchFails = 'the shell is not running';

    await openBilling();

    const bar = document.getElementById('save-status');
    expect(bar.textContent).toContain('the shell is not running');
    expect(bar.textContent).toContain('Changes on disk not watched');
    expect(bar.classList.contains('failed')).toBe(true);
    expect(document.getElementById('diagram-canvas').innerHTML).toContain('TakePayment');
    expect(windowTitle).toBe('billing.emod — Emod Diagram Viewer');
  });

  it('reports nothing when the page start\'s request to watch nothing is refused', async () => {
    watchFails = 'the shell is not running';

    await startEmpty();

    expect(document.getElementById('save-status').classList.contains('hidden')).toBe(true);
  });

  it('adds a watch the host refused after a save to the save\'s confirmation', async () => {
    await startEmpty();
    document.getElementById('source-input').value = billingSource;
    saveAnswer = { name: 'hotel.emod', path: '/models/hotel.emod' };
    watchFails = 'the shell is not running';

    await save();

    const bar = document.getElementById('save-status');
    expect(bar.textContent.startsWith('✓ Saved hotel.emod')).toBe(true);
    expect(bar.textContent).toContain('changes on disk not watched');
    expect(bar.title).toContain('the shell is not running');
    expect(bar.classList.contains('failed')).toBe(false);
  });

  it('leaves a save confirmation alone when the watch an earlier open asked for is refused late', async () => {
    const refusals = [];
    watchAnswerer = (path) => (path ? new Promise((resolve, reject) => { refusals.push(reject); }) : Promise.resolve());
    await openBilling();
    saveAnswer = { name: 'billing.emod', path: '/models/billing.emod' };
    await save();

    refusals[0](new Error('the shell is not running'));
    await flush();

    const bar = document.getElementById('save-status');
    expect(bar.textContent).toBe('✓ Saved billing.emod');
    expect(bar.classList.contains('failed')).toBe(false);
  });
});


function readAnswering(answer) {
  return () => {
    reads++;
    return answer instanceof Promise ? answer : Promise.resolve(answer);
  };
}

function changeOnDisk(path, answer) {
  return Promise.resolve(reportChangeOnDisk({ path, missing: false, read: readAnswering(answer) })).then(flush);
}

function changedBilling(content) {
  return { name: 'billing.emod', path: '/models/billing.emod', content };
}

const billingOnDisk = 'emod = 1\n\nmodel "Billing" {\n}\n\ncontext "Payments" {\n}\n';

describe('a change on disk to the open file with nothing unsaved', () => {
  it('puts the file\'s new text in the panel and draws it, with the window still naming the file', async () => {
    await openBilling();
    parseResult = { diagnostics: [], diagram: billingWith('IssueRefund') };

    await changeOnDisk('/models/billing.emod', changedBilling(billingOnDisk));

    expect(document.getElementById('source-input').value).toBe(billingOnDisk);
    expect(lastParse()[0]).toBe(billingOnDisk);
    expect(canvasMarkup()).toContain('IssueRefund');
    expect(windowTitle).toBe('billing.emod — Emod Diagram Viewer');
    expect(document.getElementById('stat-file-path').textContent).toBe('/models/billing.emod');
  });

  it('says in the bar that the file was reloaded, leading with its name', async () => {
    await openBilling();

    await changeOnDisk('/models/billing.emod', changedBilling(billingOnDisk));

    const bar = document.getElementById('save-status');
    expect(bar.textContent.startsWith('↻ billing.emod reloaded')).toBe(true);
    expect(bar.classList.contains('hidden')).toBe(false);
    expect(bar.classList.contains('failed')).toBe(false);
  });

  it('leaves the data panel collapsed, as it was', async () => {
    await openBilling();
    expect(document.getElementById('data-panel').classList.contains('collapsed')).toBe(true);

    await changeOnDisk('/models/billing.emod', changedBilling(billingOnDisk));

    expect(document.getElementById('data-panel').classList.contains('collapsed')).toBe(true);
  });

  it('leaves the data panel open, as it was', async () => {
    await openBilling();
    document.getElementById('data-panel').classList.remove('collapsed');

    await changeOnDisk('/models/billing.emod', changedBilling(billingOnDisk));

    expect(document.getElementById('data-panel').classList.contains('collapsed')).toBe(false);
  });

  it('keeps the source panel\'s scroll position', async () => {
    await openBilling();
    const panel = document.getElementById('source-input');
    panel.scrollTop = 120;
    // jsdom keeps the scroll position when the text is replaced, and a browser
    // does not.
    const replaceText = Object.getOwnPropertyDescriptor(panel, 'value').set;
    Object.defineProperty(panel, 'value', {
      configurable: true,
      get: Object.getOwnPropertyDescriptor(panel, 'value').get,
      set(text) { replaceText.call(this, text); this.scrollTop = 0; },
    });

    await changeOnDisk('/models/billing.emod', changedBilling(billingOnDisk));

    expect(panel.value).toBe(billingOnDisk);
    expect(panel.scrollTop).toBe(120);
  });

  it('shows nothing unsaved afterwards, and a Save writes the other program\'s bytes back untouched', async () => {
    await openBilling(crlfSource);
    const otherProgram = billingOnDisk.replace(/\n/g, '\r\n');
    saveAnswer = { name: 'billing.emod', path: '/models/billing.emod' };

    await changeOnDisk('/models/billing.emod', changedBilling(otherProgram));
    expect(marked()).toBe(false);
    await save();

    expect(savedFile).toEqual({ name: 'billing.emod', content: otherProgram, path: '/models/billing.emod' });
  });

  it('keeps pan and zoom, and the offset of a dragged node the file still has', async () => {
    await openBilling();
    const canvas = document.getElementById('diagram-canvas');
    dragBy(canvas, 60, 60);
    canvas.dispatchEvent(new WheelEvent('wheel', { deltaY: -300, clientX: 50, clientY: 50, bubbles: true, cancelable: true }));
    const viewport = canvas.querySelector('#viewport-group').getAttribute('transform');
    const box = () => {
      const rect = blockFor('command-1').querySelector('rect');
      return rect.getAttribute('x') + ',' + rect.getAttribute('y');
    };
    const unmovedBox = box();
    dragBy(blockFor('command-1'), 40, 25);
    const draggedBox = box();
    expect(draggedBox).not.toBe(unmovedBox);
    parseResult = { diagnostics: [], diagram: billingWith('IssueRefund') };

    await changeOnDisk('/models/billing.emod', changedBilling(billingOnDisk));

    expect(canvasMarkup()).toContain('IssueRefund');
    expect(canvas.querySelector('#viewport-group').getAttribute('transform')).toBe(viewport);
    expect(box()).toBe(draggedBox);
  });

  it('keeps the last diagram marked out of date when the file no longer parses, and it is still the open file', async () => {
    await openBilling();
    const broken = 'emod = 1\n\nmodel "Billing" {\n';
    parseQueue.push(Promise.resolve({
      parsed: false,
      diagnostics: [{ severity: 'error', message: 'expected "}" to close model', line: 3, column: 1 }],
      diagram: { nodes: [], edges: [] },
    }));
    saveAnswer = { name: 'billing.emod', path: '/models/billing.emod' };

    await changeOnDisk('/models/billing.emod', changedBilling(broken));

    expect(document.getElementById('source-input').value).toBe(broken);
    expect(markedStale()).toBe(true);
    expect(canvasMarkup()).toContain('TakePayment');
    expect(document.getElementById('diagnostics-list').textContent).toContain('expected "}" to close model');
    expect(marked()).toBe(false);
    await save();
    expect(savedFile).toEqual({ name: 'billing.emod', content: broken, path: '/models/billing.emod' });
  });

  it('changes nothing when the file holds the bytes the viewer last read from it', async () => {
    await openBilling();
    const parsesBefore = parses();

    await changeOnDisk('/models/billing.emod', changedBilling(billingSource));

    expect(reads).toBe(1);
    expect(parses()).toBe(parsesBefore);
    expect(document.getElementById('save-status').classList.contains('hidden')).toBe(true);
  });

  it('reads nothing for a path that is not the open file\'s', async () => {
    await openBilling();

    await changeOnDisk('/models/invoicing.emod', { name: 'invoicing.emod', path: '/models/invoicing.emod', content: billingOnDisk });

    expect(reads).toBe(0);
    expect(document.getElementById('source-input').value).toBe(billingSource);
  });

  it('reads nothing when no file is open', async () => {
    await startEmpty();
    document.getElementById('source-input').value = billingSource;
    const status = document.getElementById('render-status').textContent;

    await changeOnDisk('/models/billing.emod', changedBilling(billingOnDisk));

    expect(reads).toBe(0);
    expect(document.getElementById('source-input').value).toBe(billingSource);
    expect(document.getElementById('render-status').textContent).toBe(status);
    expect(document.getElementById('save-status').classList.contains('hidden')).toBe(true);
  });

  it('says in the bar why a file that cannot be read was not reloaded, and leaves the model as it was', async () => {
    await openBilling();

    await changeOnDisk('/models/billing.emod', { error: 'reading /models/billing.emod: not valid UTF-8' });

    const bar = document.getElementById('save-status');
    expect(bar.textContent.startsWith('✗ billing.emod')).toBe(true);
    expect(bar.title).toContain('not valid UTF-8');
    expect(bar.classList.contains('failed')).toBe(true);
    expect(document.getElementById('source-input').value).toBe(billingSource);
    expect(document.getElementById('data-panel').classList.contains('collapsed')).toBe(true);
  });

  it('still compares a later change against what it last held after a read that failed', async () => {
    await openBilling();
    await changeOnDisk('/models/billing.emod', { error: 'reading /models/billing.emod: permission denied' });

    await changeOnDisk('/models/billing.emod', changedBilling(billingOnDisk));

    expect(document.getElementById('source-input').value).toBe(billingOnDisk);
  });

  it('says in the bar that a file now empty was not reloaded, and leaves the model as it was', async () => {
    await openBilling();

    await changeOnDisk('/models/billing.emod', changedBilling('  \n'));

    const bar = document.getElementById('save-status');
    expect(bar.textContent.startsWith('✗ billing.emod')).toBe(true);
    expect(bar.title).toContain('empty');
    expect(document.getElementById('source-input').value).toBe(billingSource);
  });

  it('reloads nothing for the write a Save just made, even when the change arrives before the save\'s answer', async () => {
    await openBilling();
    typeIntoPanel(billingOnDisk);
    let releaseSave;
    saveHangs = new Promise((resolve) => { releaseSave = resolve; });
    saveAnswer = { name: 'billing.emod', path: '/models/billing.emod' };
    const saving = save();
    await flush();
    const parsesBefore = parses();

    const change = changeOnDisk('/models/billing.emod', changedBilling(billingOnDisk));
    await flush();
    releaseSave();
    await saving;
    await change;

    expect(document.getElementById('save-status').textContent).toBe('✓ Saved billing.emod');
    expect(marked()).toBe(false);
    expect(parses()).toBe(parsesBefore);
    expect(externalChangeAsked).toEqual([]);
  });

  it('reloads nothing for the write a Save As back onto the open file just made', async () => {
    await openBilling();
    typeIntoPanel(billingOnDisk);
    saveAnswer = { name: 'billing.emod', path: '/models/billing.emod' };
    await save({ chooseLocation: true });

    await changeOnDisk('/models/billing.emod', changedBilling(billingOnDisk));

    expect(document.getElementById('save-status').textContent).toBe('✓ Saved billing.emod');
    expect(marked()).toBe(false);
  });

  it('reloads nothing for the write the Save answered in the unsaved-changes question made', async () => {
    await openBilling();
    typeIntoPanel(billingOnDisk);
    let answer;
    unsavedEditsAnswerer = () => new Promise((resolve) => { answer = resolve; });
    saveAnswer = { name: 'billing.emod', path: '/models/billing.emod' };
    const leaving = requestLeave();
    await flush();

    const change = changeOnDisk('/models/billing.emod', changedBilling(billingOnDisk));
    answer('save');
    await leaving;
    await change;

    expect(savedContents).toEqual([billingOnDisk]);
    expect(document.getElementById('save-status').textContent).toBe('✓ Saved billing.emod');
    expect(marked()).toBe(false);
    expect(externalChangeAsked).toEqual([]);
  });

  it('is never applied over a model opened after the change arrived', async () => {
    await openBilling();
    let releaseRead;
    const reading = changeOnDisk('/models/billing.emod', new Promise((resolve) => { releaseRead = resolve; }));
    const hotel = 'emod = 1\n\nmodel "Hotel" {\n}\n';

    deliverFile({ name: 'hotel.emod', path: '/models/hotel.emod', content: hotel });
    await flush();
    releaseRead(changedBilling(billingOnDisk));
    await reading;
    await flush();

    expect(document.getElementById('source-input').value).toBe(hotel);
    expect(windowTitle).toBe('hotel.emod — Emod Diagram Viewer');
  });

  it('is never applied over a file a save adopted while the change was being read', async () => {
    await openBilling();
    let releaseRead;
    const reading = changeOnDisk('/models/billing.emod', new Promise((resolve) => { releaseRead = resolve; }));
    await flush();
    saveAnswer = { name: 'copy.emod', path: '/models/copy.emod' };

    await save({ chooseLocation: true });
    releaseRead(changedBilling(billingOnDisk));
    await reading;

    expect(document.getElementById('source-input').value).toBe(billingSource);
    expect(windowTitle).toBe('copy.emod — Emod Diagram Viewer');
    expect(document.getElementById('save-status').textContent).toBe('✓ Saved copy.emod');
  });

  it('keeps text typed while the reload is drawn, and measures it against the reloaded file', async () => {
    await openBilling();
    let releaseParse;
    parseQueue.push(new Promise((resolve) => { releaseParse = resolve; }));

    const change = changeOnDisk('/models/billing.emod', changedBilling(billingOnDisk));
    await flush();
    expect(document.getElementById('source-input').value).toBe(billingOnDisk);
    typeIntoPanel(billingOnDisk + '# mine\n');
    releaseParse({ diagnostics: [], diagram: billingDiagram() });
    await change;

    expect(document.getElementById('source-input').value).toBe(billingOnDisk + '# mine\n');
    expect(marked()).toBe(true);
    typeIntoPanel(billingOnDisk);
    expect(marked()).toBe(false);
  });

});

describe('a change on disk to the open file over unsaved edits', () => {
  const mine = billingSource + '# mine\n';

  // A change whose read answers what is on disk now, which a later read can
  // differ from.
  function changeOnDiskReading(...answers) {
    return Promise.resolve(reportChangeOnDisk({
      path: '/models/billing.emod',
      missing: false,
      read: () => { reads++; return Promise.resolve(answers.length > 1 ? answers.shift() : answers[0]); },
    })).then(flush);
  }

  function holdQuestion() {
    const held = {};
    externalChangeAnswerer = () => new Promise((resolve) => { held.answer = resolve; });
    return held;
  }

  it('asks which version to keep, naming the file, and changes nothing before the answer', async () => {
    await openBilling();
    typeIntoPanel(mine);
    const question = holdQuestion();
    const parsesBefore = parses();

    const change = changeOnDisk('/models/billing.emod', changedBilling(billingOnDisk));
    await flush();

    expect(externalChangeAsked).toEqual(['billing.emod']);
    expect(document.getElementById('source-input').value).toBe(mine);
    expect(parses()).toBe(parsesBefore);
    expect(marked()).toBe(true);
    question.answer('keep');
    await change;
  });

  it('reloads the file as it is when Reload is chosen, clearing the marker and writing nothing', async () => {
    await openBilling();
    typeIntoPanel(mine);
    externalChangeAnswer = 'reload';
    const later = billingOnDisk + '\ncontext "Refunds" {\n}\n';

    await changeOnDiskReading(changedBilling(billingOnDisk), changedBilling(later));

    expect(reads).toBe(2);
    expect(document.getElementById('source-input').value).toBe(later);
    expect(lastParse()[0]).toBe(later);
    expect(marked()).toBe(false);
    expect(savedContents).toEqual([]);
    expect(document.getElementById('save-status').textContent.startsWith('↻ billing.emod reloaded')).toBe(true);
  });

  it('takes down the disagreement between the diagram and the panel when Reload is chosen', async () => {
    await openBilling();
    let releaseApply;
    applyQueue.push(new Promise((resolve) => { releaseApply = resolve; }));
    fireMouse(document.querySelector('.slice-header[data-slice-id="slice-1"]'), 'contextmenu');
    menuItemFor('add-command').click();
    typeIntoPanel(mine);
    expect(document.getElementById('conflict-notice').classList.contains('hidden')).toBe(false);
    releaseApply(appliedAnswer(billingDiagram()));
    await flush();
    externalChangeAnswer = 'reload';

    await changeOnDisk('/models/billing.emod', changedBilling(billingOnDisk));

    expect(document.getElementById('conflict-notice').classList.contains('hidden')).toBe(true);
    expect(document.getElementById('source-input').value).toBe(billingOnDisk);
    expect(marked()).toBe(false);
  });

  it('leaves the model and the marker as they were when the file cannot be read by the time Reload is chosen', async () => {
    await openBilling();
    typeIntoPanel(mine);
    externalChangeAnswer = 'reload';

    await changeOnDiskReading(changedBilling(billingOnDisk), { error: 'reading /models/billing.emod: permission denied' });

    expect(document.getElementById('source-input').value).toBe(mine);
    expect(marked()).toBe(true);
    const bar = document.getElementById('save-status');
    expect(bar.textContent.startsWith('✗ billing.emod')).toBe(true);
    expect(bar.title).toContain('permission denied');
  });

  it('leaves the model and the marker as they were when the file is empty by the time Reload is chosen', async () => {
    await openBilling();
    typeIntoPanel(mine);
    externalChangeAnswer = 'reload';

    await changeOnDiskReading(changedBilling(billingOnDisk), changedBilling(''));

    expect(document.getElementById('source-input').value).toBe(mine);
    expect(marked()).toBe(true);
    expect(document.getElementById('save-status').title).toContain('empty');
  });

  it('keeps the window\'s version when Keep is chosen, writing nothing and saying the file differs', async () => {
    await openBilling();
    typeIntoPanel(mine);
    const parsesBefore = parses();

    await changeOnDisk('/models/billing.emod', changedBilling(billingOnDisk));

    expect(document.getElementById('source-input').value).toBe(mine);
    expect(parses()).toBe(parsesBefore);
    expect(marked()).toBe(true);
    expect(savedContents).toEqual([]);
    const bar = document.getElementById('save-status');
    expect(bar.textContent.startsWith('⚠ billing.emod')).toBe(true);
    expect(bar.title).toContain('kept');
    expect(bar.classList.contains('failed')).toBe(false);
  });

  it.each(['keep', 'reload'])('leaves a file a save adopted while it was on screen alone when %s is chosen', async (outcome) => {
    await openBilling();
    typeIntoPanel(mine);
    const question = holdQuestion();
    let releaseRead;
    const change = changeOnDisk('/models/billing.emod', new Promise((resolve) => { releaseRead = resolve; }));
    await flush();
    let releaseSave;
    saveHangs = new Promise((resolve) => { releaseSave = resolve; });
    saveAnswer = { name: 'copy.emod', path: '/models/copy.emod' };
    const saving = save({ chooseLocation: true });
    await flush();
    releaseRead(changedBilling(billingOnDisk));
    await flush();
    expect(externalChangeAsked).toEqual(['billing.emod']);
    releaseSave();
    await saving;

    question.answer(outcome);
    await change;

    expect(windowTitle).toBe('copy.emod — Emod Diagram Viewer');
    expect(document.getElementById('source-input').value).toBe(mine);
    expect(marked()).toBe(false);
    saveHangs = null;
    await save();
    expect(savedFile.path).toBe('/models/copy.emod');
  });

  it('leaves a file a save adopted during the second read alone when Reload is chosen', async () => {
    await openBilling();
    typeIntoPanel(mine);
    let releaseFirstRead;
    let releaseSecondRead;
    const reading = [
      new Promise((resolve) => { releaseFirstRead = resolve; }),
      new Promise((resolve) => { releaseSecondRead = resolve; }),
    ];
    const question = holdQuestion();
    const change = changeOnDiskReading(...reading);
    await flush();
    let releaseSave;
    saveHangs = new Promise((resolve) => { releaseSave = resolve; });
    saveAnswer = { name: 'copy.emod', path: '/models/copy.emod' };
    const saving = save({ chooseLocation: true });
    await flush();
    releaseFirstRead(changedBilling(billingOnDisk));
    await flush();

    question.answer('reload');
    await flush();
    releaseSave();
    await saving;
    releaseSecondRead(changedBilling(billingOnDisk));
    await change;
    await flush();

    expect(windowTitle).toBe('copy.emod — Emod Diagram Viewer');
    expect(document.getElementById('source-input').value).toBe(mine);
  });

  it('leaves later saves working after the question fails', async () => {
    await openBilling();
    typeIntoPanel(mine);
    externalChangeAnswerer = () => Promise.reject(new Error('no window to attach the dialog to'));
    saveAnswer = { name: 'billing.emod', path: '/models/billing.emod' };

    await changeOnDisk('/models/billing.emod', changedBilling(billingOnDisk));
    await save();

    expect(savedContents).toEqual([mine]);
  });

  it('takes a discarded diagram edit off the canvas when Reload is chosen and the file does not parse', async () => {
    await openBilling();
    const blocksBefore = document.querySelectorAll('#diagram-canvas .diagram-node').length;
    applyQueue.push(Promise.reject(new Error('billing.emod does not parse')));
    fireMouse(document.querySelector('.slice-header[data-slice-id="slice-1"]'), 'contextmenu');
    menuItemFor('add-command').click();
    await flush();
    expect(document.querySelectorAll('#diagram-canvas .diagram-node').length).toBe(blocksBefore + 1);
    externalChangeAnswer = 'reload';
    const broken = 'emod = 1\n\nmodel "Billing" {\n';
    parseQueue.push(Promise.resolve({ parsed: false, diagnostics: [], diagram: { nodes: [], edges: [] } }));

    await changeOnDisk('/models/billing.emod', changedBilling(broken));

    expect(externalChangeAsked).toEqual(['billing.emod']);
    expect(document.getElementById('source-input').value).toBe(broken);
    expect(markedStale()).toBe(true);
    expect(document.querySelectorAll('#diagram-canvas .diagram-node').length).toBe(blocksBefore);
  });

  it('clears the marker after Keep when the window already holds the text on disk', async () => {
    await openBilling();
    typeIntoPanel(billingOnDisk);
    expect(marked()).toBe(true);

    await changeOnDisk('/models/billing.emod', changedBilling(billingOnDisk));

    expect(externalChangeAsked).toEqual(['billing.emod']);
    expect(marked()).toBe(false);
  });

  it('keeps the window\'s version for an answer that is neither choice', async () => {
    await openBilling();
    typeIntoPanel(mine);
    externalChangeAnswer = undefined;

    await changeOnDisk('/models/billing.emod', changedBilling(billingOnDisk));

    expect(document.getElementById('source-input').value).toBe(mine);
    expect(marked()).toBe(true);
    const bar = document.getElementById('save-status');
    expect(bar.textContent.startsWith('⚠ billing.emod')).toBe(true);
    expect(bar.title).toContain('kept');
  });

  it('asks nothing after Keep for a report of the same bytes, and asks again for other bytes', async () => {
    await openBilling();
    typeIntoPanel(mine);
    await changeOnDisk('/models/billing.emod', changedBilling(billingOnDisk));

    await changeOnDisk('/models/billing.emod', changedBilling(billingOnDisk));
    expect(externalChangeAsked).toEqual(['billing.emod']);

    await changeOnDisk('/models/billing.emod', changedBilling(billingOnDisk + '# again\n'));
    expect(externalChangeAsked).toEqual(['billing.emod', 'billing.emod']);
  });

  it('writes the window\'s version on a Save after Keep', async () => {
    await openBilling();
    typeIntoPanel(mine);
    await changeOnDisk('/models/billing.emod', changedBilling(billingOnDisk));
    saveAnswer = { name: 'billing.emod', path: '/models/billing.emod' };

    await save();

    expect(savedFile).toEqual({ name: 'billing.emod', content: mine, path: '/models/billing.emod' });
    expect(marked()).toBe(false);
  });

  it('shows the marker after Keep once the panel is typed back to the text the file had', async () => {
    await openBilling();
    typeIntoPanel(mine);
    await changeOnDisk('/models/billing.emod', changedBilling(billingOnDisk));

    typeIntoPanel(billingSource);

    expect(marked()).toBe(true);
  });

  it('asks once an unsaved-changes question on screen is answered and its file is still open', async () => {
    await openBilling();
    typeIntoPanel(mine);
    let answer;
    unsavedEditsAnswerer = () => new Promise((resolve) => { answer = resolve; });
    deliverFile({ name: 'hotel.emod', path: '/models/hotel.emod', content: 'emod = 1\n\nmodel "Hotel" {\n}\n' });
    await flush();

    const change = changeOnDisk('/models/billing.emod', changedBilling(billingOnDisk));
    await flush();
    answer('cancel');
    await change;
    await flush();

    expect(externalChangeAsked).toEqual(['billing.emod']);
  });

  it('puts the question of a model opened while it is on screen after it', async () => {
    await openBilling();
    typeIntoPanel(mine);
    const question = holdQuestion();
    const change = changeOnDisk('/models/billing.emod', changedBilling(billingOnDisk));
    await flush();

    deliverFile({ name: 'hotel.emod', path: '/models/hotel.emod', content: 'emod = 1\n\nmodel "Hotel" {\n}\n' });
    await flush();
    expect(unsavedEditsAsked).toBe(0);
    question.answer('keep');
    await change;
    await flush();

    expect(unsavedEditsAsked).toBe(1);
  });

  it('writes a Save asked for while it is on screen only after it is answered', async () => {
    await openBilling();
    typeIntoPanel(mine);
    const question = holdQuestion();
    const change = changeOnDisk('/models/billing.emod', changedBilling(billingOnDisk));
    await flush();
    saveAnswer = { name: 'billing.emod', path: '/models/billing.emod' };

    const saving = save();
    await flush();
    expect(savedContents).toEqual([]);
    question.answer('keep');
    await change;
    await saving;
    await flush();

    expect(savedContents).toEqual([mine]);
  });

  it('writes the reloaded file for a Save asked for while it is on screen when Reload is chosen', async () => {
    await openBilling();
    typeIntoPanel(mine);
    const question = holdQuestion();
    const change = changeOnDisk('/models/billing.emod', changedBilling(billingOnDisk));
    await flush();
    saveAnswer = { name: 'billing.emod', path: '/models/billing.emod' };

    const saving = save();
    await flush();
    question.answer('reload');
    await change;
    await saving;
    await flush();

    expect(savedContents).toEqual([billingOnDisk]);
    expect(document.getElementById('source-input').value).toBe(billingOnDisk);
  });

  it('asks nothing when the edits are gone by the time its turn comes, and reloads as with nothing unsaved', async () => {
    await openBilling();
    typeIntoPanel(mine);
    let answer;
    unsavedEditsAnswerer = () => new Promise((resolve) => { answer = resolve; });
    deliverFile({ name: 'hotel.emod', path: '/models/hotel.emod', content: 'emod = 1\n\nmodel "Hotel" {\n}\n' });
    await flush();
    const change = changeOnDisk('/models/billing.emod', changedBilling(billingOnDisk));
    await flush();

    typeIntoPanel(billingSource);
    answer('cancel');
    await change;
    await flush();

    expect(externalChangeAsked).toEqual([]);
    expect(document.getElementById('source-input').value).toBe(billingOnDisk);
  });

  it('replaces nothing while the diagram holds an edit the panel does not', async () => {
    await openBilling();
    applyQueue.push(Promise.reject(new Error('billing.emod does not parse')));
    fireMouse(document.querySelector('.slice-header[data-slice-id="slice-1"]'), 'contextmenu');
    menuItemFor('add-command').click();
    await flush();
    expect(document.getElementById('source-input').value).toBe(billingSource);
    expect(marked()).toBe(true);
    const parsesBefore = parses();

    await changeOnDisk('/models/billing.emod', changedBilling(billingOnDisk));

    expect(document.getElementById('source-input').value).toBe(billingSource);
    expect(parses()).toBe(parsesBefore);
    expect(marked()).toBe(true);
  });

  it('waits for an unsaved-changes question on screen, and then follows whatever is open', async () => {
    await openBilling();
    typeIntoPanel(billingSource + '# mine\n');
    let answer;
    unsavedEditsAnswerer = () => new Promise((resolve) => { answer = resolve; });
    const hotel = 'emod = 1\n\nmodel "Hotel" {\n}\n';
    deliverFile({ name: 'hotel.emod', path: '/models/hotel.emod', content: hotel });
    await flush();

    const change = changeOnDisk('/models/billing.emod', changedBilling(billingOnDisk));
    await flush();
    expect(reads).toBe(0);
    answer('discard');
    await change;
    await flush();

    expect(reads).toBe(0);
    expect(document.getElementById('source-input').value).toBe(hotel);
  });

  it('waits for a diagram edit being applied, which then counts as unsaved', async () => {
    await openBilling();
    let releaseApply;
    applyQueue.push(new Promise((resolve) => { releaseApply = resolve; }));
    fireMouse(document.querySelector('.slice-header[data-slice-id="slice-1"]'), 'contextmenu');
    menuItemFor('add-command').click();
    await flush();
    expect(platform.applyDiagram).toHaveBeenCalled();

    const change = changeOnDisk('/models/billing.emod', changedBilling(billingSource + '# from another program\n'));
    await flush();
    expect(reads).toBe(0);
    releaseApply(appliedAnswer(billingDiagram()));
    await change;
    await flush();

    expect(document.getElementById('source-input').value).toBe(appliedSource);
    expect(externalChangeAsked).toEqual(['billing.emod']);
    expect(marked()).toBe(true);
  });
});

describe('the open file missing from disk', () => {
  function missingFromDisk(path) {
    return Promise.resolve(reportChangeOnDisk({ path, missing: true })).then(flush);
  }

  it('says in the bar that the file was moved or deleted, and leaves the model, the name and the path as they were', async () => {
    await openBilling();
    const canvasBefore = canvasMarkup();

    await missingFromDisk('/models/billing.emod');

    const bar = document.getElementById('save-status');
    expect(bar.textContent.startsWith('✗ billing.emod')).toBe(true);
    expect(bar.title).toContain('moved or deleted');
    expect(bar.classList.contains('failed')).toBe(true);
    expect(document.getElementById('source-input').value).toBe(billingSource);
    expect(canvasMarkup()).toBe(canvasBefore);
    expect(windowTitle).toBe('billing.emod — Emod Diagram Viewer');
    expect(document.getElementById('stat-file-path').textContent).toBe('/models/billing.emod');
  });

  it('counts as unsaved work with nothing typed', async () => {
    await openBilling();
    expect(marked()).toBe(false);

    await missingFromDisk('/models/billing.emod');

    expect(marked()).toBe(true);
  });

  it('asks before the window closes', async () => {
    await openBilling();
    await missingFromDisk('/models/billing.emod');
    unsavedEditsAnswer = 'cancel';

    const cleared = await requestLeave();

    expect(unsavedEditsAsked).toBe(1);
    expect(cleared).toBe(false);
  });

  it('asks before another model replaces it', async () => {
    await openBilling();
    await missingFromDisk('/models/billing.emod');
    unsavedEditsAnswer = 'cancel';

    deliverFile({ name: 'hotel.emod', path: '/models/hotel.emod', content: 'emod = 1\n\nmodel "Hotel" {\n}\n' });
    await flush();

    expect(unsavedEditsAsked).toBe(1);
    expect(document.getElementById('source-input').value).toBe(billingSource);
  });

  it('says no to a close when Save was answered and its location dialog was cancelled', async () => {
    await openBilling();
    await missingFromDisk('/models/billing.emod');
    unsavedEditsAnswer = 'save';
    saveAnswer = null;

    const cleared = await requestLeave();

    expect(cleared).toBe(false);
    expect(savedFile.path).toBe('');
    expect(windowTitle).toBe('billing.emod — Emod Diagram Viewer');
  });

  it('lets Discard in that question go ahead, writing nothing', async () => {
    await openBilling();
    await missingFromDisk('/models/billing.emod');
    unsavedEditsAnswer = 'discard';
    const hotel = 'emod = 1\n\nmodel "Hotel" {\n}\n';

    deliverFile({ name: 'hotel.emod', path: '/models/hotel.emod', content: hotel });
    await flush();

    expect(unsavedEditsAsked).toBe(1);
    expect(savedContents).toEqual([]);
    expect(document.getElementById('source-input').value).toBe(hotel);
  });

  it('asks where to save rather than writing where the file was, offering its own name', async () => {
    await openBilling();
    await missingFromDisk('/models/billing.emod');
    saveAnswer = { name: 'billing.emod', path: '/archive/billing.emod' };

    await save();

    expect(savedFile).toEqual({ name: 'billing.emod', content: billingSource, path: '' });
  });

  it('makes the location Save chose the open file, watched, named and with nothing unsaved', async () => {
    await openBilling();
    await missingFromDisk('/models/billing.emod');
    saveAnswer = { name: 'kept.emod', path: '/archive/kept.emod' };

    await save();

    expect(windowTitle).toBe('kept.emod — Emod Diagram Viewer');
    expect(document.getElementById('stat-file-path').textContent).toBe('/archive/kept.emod');
    expect(marked()).toBe(false);
    expect(watchRequests[watchRequests.length - 1]).toBe('/archive/kept.emod');
    saveAnswer = { name: 'kept.emod', path: '/archive/kept.emod' };
    await save();
    expect(savedFile.path).toBe('/archive/kept.emod');
  });

  it('leaves everything as it was when the Save dialog is cancelled, the file still missing', async () => {
    await openBilling();
    await missingFromDisk('/models/billing.emod');
    saveAnswer = null;

    await save();

    expect(marked()).toBe(true);
    expect(windowTitle).toBe('billing.emod — Emod Diagram Viewer');
    saveAnswer = { name: 'billing.emod', path: '/archive/billing.emod' };
    await save();
    expect(savedFile.path).toBe('');
  });

  it('ends when the file comes back with the bytes the window last read, and Save writes there again', async () => {
    await openBilling();
    await missingFromDisk('/models/billing.emod');

    await changeOnDisk('/models/billing.emod', changedBilling(billingSource));

    expect(marked()).toBe(false);
    expect(document.getElementById('save-status').classList.contains('failed')).toBe(false);
    saveAnswer = { name: 'billing.emod', path: '/models/billing.emod' };
    await save();
    expect(savedFile.path).toBe('/models/billing.emod');
  });

  it('reloads a file that comes back with other bytes when the panel holds no edits of its own', async () => {
    await openBilling();
    await missingFromDisk('/models/billing.emod');

    await changeOnDisk('/models/billing.emod', changedBilling(billingOnDisk));

    expect(externalChangeAsked).toEqual([]);
    expect(document.getElementById('source-input').value).toBe(billingOnDisk);
    expect(marked()).toBe(false);
  });

  it('asks about a file that comes back with other bytes when the panel holds edits of its own', async () => {
    await openBilling();
    typeIntoPanel(billingSource + '# mine\n');
    await missingFromDisk('/models/billing.emod');

    await changeOnDisk('/models/billing.emod', changedBilling(billingOnDisk));

    expect(externalChangeAsked).toEqual(['billing.emod']);
  });

  it('changes nothing for a path that is not the open file\'s', async () => {
    await openBilling();

    await missingFromDisk('/models/invoicing.emod');

    expect(marked()).toBe(false);
    expect(document.getElementById('save-status').classList.contains('hidden')).toBe(true);
  });

  it('changes nothing on screen for a report that the open file is missing', async () => {
    await openBilling();
    const parsesBefore = parses();

    await missingFromDisk('/models/billing.emod');

    expect(document.getElementById('source-input').value).toBe(billingSource);
    expect(parses()).toBe(parsesBefore);
    expect(document.getElementById('render-status').textContent).toBe('✓ Rendered');
    expect(document.getElementById('data-panel').classList.contains('collapsed')).toBe(true);
  });
});

// The host cannot raise this question and wait for it, so it asks the viewer,
// which answers with the same policy an arriving model goes through.
describe('the host asking whether it may close', () => {
  const editedSource = 'emod = 1\n\nmodel "Billing Edited" {\n}\n';

  it('says yes straight away when there is nothing unsaved to lose', async () => {
    await openBilling();

    await expect(requestLeave()).resolves.toBe(true);
    expect(unsavedEditsAsked).toBe(0);
  });

  // The answer a failed question gives is only observable here, and answering
  // yes would let a broken dialog authorise the close it could not ask about.
  it('says no when the question could not be put at all', async () => {
    await openBilling();
    typeIntoPanel(editedSource);
    unsavedEditsAnswerer = () => Promise.reject(new Error('the host dialog exploded'));

    await expect(requestLeave()).resolves.toBe(false);
    expect(savedFile).toBeNull();
  });

  it('says no when the answer is cancel, and writes nothing', async () => {
    await openBilling();
    typeIntoPanel(editedSource);
    unsavedEditsAnswer = 'cancel';

    await expect(requestLeave()).resolves.toBe(false);
    expect(savedFile).toBeNull();
  });

  it('says yes without writing when the answer is discard', async () => {
    await openBilling();
    typeIntoPanel(editedSource);
    unsavedEditsAnswer = 'discard';

    await expect(requestLeave()).resolves.toBe(true);
    expect(savedFile).toBeNull();
  });

  it('writes the open file and then says yes when the answer is save', async () => {
    await openBilling();
    typeIntoPanel(editedSource);
    unsavedEditsAnswer = 'save';
    saveAnswer = { name: 'billing.emod', path: '/models/billing.emod' };

    await expect(requestLeave()).resolves.toBe(true);
    expect(savedFile).toEqual({ name: 'billing.emod', content: editedSource, path: '/models/billing.emod' });
  });

  it('says no when the save it was asked for is refused', async () => {
    await openBilling();
    typeIntoPanel(editedSource);
    unsavedEditsAnswer = 'save';
    saveFails = 'permission denied';

    await expect(requestLeave()).resolves.toBe(false);
  });

  // A close arriving mid-open must answer about the model that open settles on,
  // not the one it is replacing.
  it('waits for a model already arriving before it answers', async () => {
    await openBilling();
    typeIntoPanel(editedSource);
    unsavedEditsAnswer = 'discard';

    deliverFile({ name: 'b.emod', path: '/models/b.emod', content: 'emod = 1\nmodel "B"\n' });
    const leaving = requestLeave();
    await flush();
    await flush();

    await expect(leaving).resolves.toBe(true);
    expect(document.getElementById('source-input').value).toBe('emod = 1\nmodel "B"\n');
    // b is unedited, so answering about it needed no second question.
    expect(unsavedEditsAsked).toBe(1);
  });
});

// The guard above is only unskippable while one function is the only way a
// different file's model reaches renderPanelSource. This reads viewer.js's own
// source, in the style of the module scan already in this suite.
describe('one function replaces the open model', () => {
  const source = readFileSync(resolve(__dirname, '../static/viewer.js'), 'utf-8');
  // The lookbehind drops the declaration, which takes the same two parameters
  // every call that opens a model passes.
  const calls = (text) => text.match(/(?<!function )renderPanelSource\(/g) || [];
  // A call opens a model when it passes a file, its second argument. The
  // arguments are split at the commas outside any bracket, so a first argument
  // holding a call or a literal of its own cannot hide the second.
  const argumentsOf = (text, open) => {
    const args = [];
    let depth = 0;
    let current = '';
    for (let i = open + 1; i < text.length; i++) {
      const c = text[i];
      if (depth === 0 && c === ')') break;
      if (depth === 0 && c === ',') { args.push(current.trim()); current = ''; continue; }
      if ('([{'.includes(c)) depth++;
      if (')]}'.includes(c)) depth--;
      current += c;
    }
    if (current.trim() !== '') args.push(current.trim());
    return args;
  };
  const opens = (text) => [...text.matchAll(/(?<!function )renderPanelSource\(/g)]
    .map((m) => argumentsOf(text, m.index + m[0].length - 1))
    .filter((args) => args.length > 1 && args[1] !== 'undefined');

  // Each entry is one of init's own functions, so a call can be attributed to
  // the one that makes it without slicing the file by hand. The guard's own
  // function is found by what it does rather than by its name, so renaming it
  // is a rename and not a failure.
  // The split strips the `function ` keyword, so a declaration would match the
  // lookbehind above as a call; each chunk is read from its second line on. It
  // is also cut at its own closing brace — init's functions are at this indent,
  // so a chunk otherwise runs to the *next* declaration and carries whatever
  // top-level code sits between them, which would be attributed to it.
  const declarations = source.split(/\n  function /).slice(1);
  const bodyOf = (declaration) => {
    const body = declaration.slice(declaration.indexOf('\n'));
    const close = body.indexOf('\n  }');

    return close === -1 ? body : body.slice(0, close);
  };
  const opensAModel = declarations.filter((d) => opens(bodyOf(d)).length > 0);

  it('splits into init\'s functions, so the attribution below is not reading one blob', () => {
    expect(declarations.length).toBeGreaterThan(5);
  });

  it('re-renders the panel without a model too, so the count below means something', () => {
    expect(calls(source).length).toBeGreaterThan(opens(source).length);
  });

  it('hands renderPanelSource a model to open from exactly one call', () => {
    expect(opens(source)).toHaveLength(1);
  });

  it('makes that call from exactly one of init\'s own functions', () => {
    expect(opensAModel).toHaveLength(1);
  });

  it('makes it from a function that consults the unsaved-edits guard', () => {
    expect(bodyOf(opensAModel[0])).toContain('clearedToReplace');
  });
});

describe('viewer diagnostics panel', () => {
  it('stays hidden while the model has no diagnostics', async () => {
    globalThis.INITIAL_DATA = null;
    await startViewer();

    expect(document.getElementById('diagnostics-badge').style.display).toBe('none');
    expect(document.getElementById('diagnostics-panel').classList.contains('hidden')).toBe(true);
  });

  it('shows a badge listing the diagnostics a render produced', async () => {
    globalThis.INITIAL_DATA = null;
    parseResult = {
      diagnostics: [{ file: 'test.emod', line: 3, message: 'unrecognized keyword', severity: 'error' }],
      diagram: { nodes: [], edges: [] },
    };
    await startViewer();

    document.getElementById('source-input').value = 'foobar {}';
    document.getElementById('render-btn').click();
    await flush();

    const badge = document.getElementById('diagnostics-badge');
    expect(badge.style.display).toBe('inline-block');
    expect(badge.textContent).toBe('1 error');
    expect(document.getElementById('diagnostics-list').textContent)
      .toContain('unrecognized keyword');
  });

  it('shows the panel on a render that reports, and toggles it from the badge', async () => {
    globalThis.INITIAL_DATA = null;
    parseResult = {
      diagnostics: [{ file: 'test.emod', line: 3, message: 'unrecognized keyword', severity: 'error' }],
      diagram: { nodes: [], edges: [] },
    };
    await startViewer();

    document.getElementById('source-input').value = 'foobar {}';
    document.getElementById('render-btn').click();
    await flush();

    const panel = document.getElementById('diagnostics-panel');
    // A render that reports opens the panel itself, so the badge toggles from
    // open. Without source the render rejects and none of this is reached.
    expect(document.getElementById('diagnostics-badge').textContent).toBe('1 error');
    expect(panel.classList.contains('hidden')).toBe(false);

    document.getElementById('diagnostics-badge').click();
    expect(panel.classList.contains('hidden')).toBe(true);

    document.getElementById('diagnostics-badge').click();
    expect(panel.classList.contains('hidden')).toBe(false);

    document.getElementById('diagnostics-close').click();
    expect(panel.classList.contains('hidden')).toBe(true);
  });
});

describe('what the diagnostics panel reports', () => {
  async function renderReporting(diagnostics) {
    globalThis.INITIAL_DATA = null;
    parseResult = { diagnostics, diagram: { nodes: [], edges: [] } };
    await startViewer();
    document.getElementById('source-input').value = 'emod = 1\nmodel "Orders"\n';
    document.getElementById('render-btn').click();
    await flush();
  }

  it.each([
    ['2 warnings, 1 info', ['warning', 'info', 'warning']],
    ['2 errors, 1 warning', ['warning', 'error', 'error']],
    ['1 info', ['info']],
  ])('badges the model as "%s", counting each severity apart', async (badge, severities) => {
    await renderReporting(severities.map((severity, i) => ({
      file: 'orders.emod', line: i + 1, message: 'finding ' + i, severity, rule_name: 'some-rule',
    })));

    expect(document.getElementById('diagnostics-badge').textContent).toBe(badge);
  });

  it('shows each rule name ahead of its message, as emod validate prints it, and none where there is no rule', async () => {
    await renderReporting([
      { file: 'orders.emod', line: 4, message: 'command "Ship" is never used', severity: 'warning', rule_name: 'orphan-command' },
      { file: 'orders.emod', line: 9, message: 'unexpected "}"', severity: 'error' },
    ]);

    const items = document.querySelectorAll('#diagnostics-list .diag-item');
    expect(items[0].textContent).toContain('[orphan-command] command "Ship" is never used');
    expect(items[1].textContent).toContain('unexpected "}"');
    expect(items[1].textContent).not.toContain('[');
  });

  it('shows each diagnostic at its file, line and column, and at its file and line where the column is not known', async () => {
    await renderReporting([
      { file: 'orders.emod', line: 12, column: 5, message: 'unexpected "}"', severity: 'error' },
      { file: 'orders.emod', line: 9, column: 0, message: 'command "Ship" is never used', severity: 'warning' },
    ]);

    const items = document.querySelectorAll('#diagnostics-list .diag-item');
    expect(items[0].textContent).toContain('orders.emod:12:5');
    expect(items[1].textContent).toContain('orders.emod:9');
    expect(items[1].textContent).not.toContain('orders.emod:9:');
  });

  it('says a diagnostic with no line applies to the whole file, showing no line number', async () => {
    await renderReporting([
      { file: 'orders.emod', line: 0, column: 0, message: 'the model declares no context', severity: 'warning' },
    ]);

    const item = document.querySelector('#diagnostics-list .diag-item');
    expect(item.textContent).toContain('orders.emod (whole file)');
    expect(item.textContent).not.toContain(':0');
    expect(item.textContent).not.toContain('?');
  });

  it('says a diagnostic with neither a file nor a line applies to the whole file', async () => {
    await renderReporting([
      { file: '', line: 0, column: 0, message: 'the model declares no context', severity: 'warning' },
    ]);

    const item = document.querySelector('#diagnostics-list .diag-item');
    expect(item.textContent).toContain('whole file');
    expect(item.textContent).not.toContain('?');
  });
});

describe('clicking a diagnostic', () => {
  const atModel = { file: 'billing.emod', line: 3, column: 7, message: 'model "Billing" declares no context', severity: 'warning' };
  const wholeFile = { file: 'billing.emod', line: 0, column: 0, message: 'the file declares no version', severity: 'error' };

  async function openBillingReporting(diagnostics, diagram) {
    globalThis.INITIAL_DATA = null;
    parseResult = { parsed: true, diagnostics, diagram: diagram || billingDiagram() };
    await startViewer();
    deliverFile({ name: 'billing.emod', path: '/models/billing.emod', content: billingSource });
    await flush();
  }

  const itemFor = (diagnostic) => Array.from(document.querySelectorAll('#diagnostics-list .diag-item'))
    .find((item) => item.textContent.includes(diagnostic.message));

  function caret() {
    const panel = document.getElementById('source-input');
    return { start: panel.selectionStart, end: panel.selectionEnd, focused: document.activeElement === panel };
  }

  const dataPanelOpen = () => !document.getElementById('data-panel').classList.contains('collapsed');

  it("opens the collapsed data panel and puts the source panel's caret at the diagnostic, with focus", async () => {
    await openBillingReporting([atModel]);
    expect(dataPanelOpen()).toBe(false);

    itemFor(atModel).click();

    const quoted = billingSource.indexOf('"Billing"');
    expect(dataPanelOpen()).toBe(true);
    expect(caret()).toEqual({ start: quoted, end: quoted, focused: true });
  });

  it('still highlights the diagram element declared at that line', async () => {
    const positioned = billingDiagram();
    positioned.nodes[2].position = { filename: 'billing.emod', line: 3, column: 7 };
    await openBillingReporting([atModel], positioned);

    itemFor(atModel).click();

    expect(blockFor('command-1').classList.contains('hl')).toBe(true);
    expect(caret().start).toBe(billingSource.indexOf('"Billing"'));
  });

  it('moves the caret while the diagram is out of date, though it highlights nothing', async () => {
    const brokenSource = billingSource + 'context "Refunds" {\n';
    const syntaxError = { file: 'billing.emod', line: 5, column: 19, message: 'expected "}" to close context', severity: 'error' };
    const positioned = billingDiagram();
    positioned.nodes[2].position = { filename: 'billing.emod', line: 5, column: 1 };
    await openBillingReporting([], positioned);
    parseQueue = [Promise.resolve({ parsed: false, diagnostics: [syntaxError], diagram: { model_name: 'Billing', nodes: [], edges: [] } })];
    typeIntoPanel(brokenSource);
    document.getElementById('render-btn').click();
    await flush();

    itemFor(syntaxError).click();

    expect(caret().start).toBe(brokenSource.indexOf('{\n', brokenSource.indexOf('Refunds')));
    expect(document.querySelectorAll('#diagram-canvas .hl')).toHaveLength(0);
  });

  it('leaves the caret and the data panel as they were for a diagnostic that applies to the whole file', async () => {
    await openBillingReporting([wholeFile, atModel]);
    const panel = document.getElementById('source-input');
    panel.setSelectionRange(4, 4);

    itemFor(wholeFile).click();

    expect(dataPanelOpen()).toBe(false);
    expect({ start: panel.selectionStart, end: panel.selectionEnd }).toEqual({ start: 4, end: 4 });
  });

  describe('beside a selection', () => {
    function billingWithEvent() {
      const diagram = billingDiagram();
      diagram.nodes.push({ id: 'event-1', type: 'event', label: 'PaymentTaken', parentId: 'slice-1' });
      diagram.edges.push({ source: 'command-1', target: 'event-1', type: 'flow' });
      return diagram;
    }

    const selectionPainted = () => ({
      highlighted: highlightedBlocks(),
      dimsBlocks: document.getElementById('diagram-canvas').classList.contains('has-highlights'),
      dimsArrows: dimsArrows(),
    });

    const selected = { highlighted: ['command-1', 'event-1'], dimsBlocks: true, dimsArrows: true };

    it('leaves the highlight and the dim of the selection when the close button hides the panel', async () => {
      await openBillingReporting([atModel], billingWithEvent());
      openFieldEditorFor('command-1');
      const before = selectionPainted();

      document.getElementById('diagnostics-close').click();

      expect({ before, after: selectionPainted() }).toEqual({ before: selected, after: selected });
    });

    it('leaves the highlight and the dim of the selection when a diagnostic is clicked while the diagram is out of date', async () => {
      const syntaxError = { file: 'billing.emod', line: 5, column: 19, message: 'expected "}" to close context', severity: 'error' };
      await openBillingReporting([], billingWithEvent());
      openFieldEditorFor('command-1');
      parseQueue = [Promise.resolve({ parsed: false, diagnostics: [syntaxError], diagram: { model_name: 'Billing', nodes: [], edges: [] } })];
      typeIntoPanel(billingSource + 'context "Refunds" {\n');
      document.getElementById('render-btn').click();
      await flush();
      const before = selectionPainted();

      itemFor(syntaxError).click();

      expect({ before, after: selectionPainted() }).toEqual({ before: selected, after: selected });
    });
  });
});

describe("the diagnostics of the caret's line", () => {
  const atModel = { file: 'billing.emod', line: 3, column: 7, message: 'model "Billing" declares no context', severity: 'warning' };
  const modelLineStart = billingSource.indexOf('model');

  async function openBillingWithDataPanelOpen(diagnostics) {
    globalThis.INITIAL_DATA = null;
    parseResult = { parsed: true, diagnostics, diagram: billingDiagram() };
    await startViewer();
    deliverFile({ name: 'billing.emod', path: '/models/billing.emod', content: billingSource });
    await flush();
    document.getElementById('data-panel-header').click();
  }

  const shown = () => document.getElementById('caret-line-diagnostics').textContent;
  const panel = () => document.getElementById('source-input');

  it.each([
    ['the keyboard', 'keyup'],
    ['a click in the text', 'mouseup'],
    ['an edit', 'input'],
    ['a selection change', 'selectionchange'],
  ])('shows them when the caret is moved onto the line by %s, and clears them when it moves off', async (_, eventType) => {
    await openBillingWithDataPanelOpen([atModel]);

    panel().setSelectionRange(modelLineStart + 2, modelLineStart + 2);
    panel().dispatchEvent(new Event(eventType, { bubbles: true }));
    expect(shown()).toContain('model "Billing" declares no context');

    panel().setSelectionRange(0, 0);
    panel().dispatchEvent(new Event(eventType, { bubbles: true }));
    expect(shown()).toBe('');
  });

  it('shows them when the diagnostic is clicked in the diagnostics panel', async () => {
    await openBillingWithDataPanelOpen([atModel]);
    panel().setSelectionRange(0, 0);

    document.querySelector('#diagnostics-list .diag-item').click();

    expect(shown()).toContain('model "Billing" declares no context');
  });

  it("follows a revalidation that changes what the caret's line carries, leaving the caret where it is", async () => {
    await openBillingWithDataPanelOpen([]);
    const edited = billingSource + 'context "Clerk"\n';

    parseQueue = [Promise.resolve({ parsed: true, diagnostics: [atModel], diagram: billingDiagram() })];
    typeIntoPanel(edited);
    panel().setSelectionRange(modelLineStart + 2, modelLineStart + 2);
    await new Promise((resolve) => setTimeout(resolve, REVALIDATE_PAUSE_MS + 40));
    expect(shown()).toContain('model "Billing" declares no context');

    parseQueue = [Promise.resolve({ parsed: true, diagnostics: [], diagram: billingDiagram() })];
    typeIntoPanel(edited + '\n');
    panel().setSelectionRange(modelLineStart + 2, modelLineStart + 2);
    await new Promise((resolve) => setTimeout(resolve, REVALIDATE_PAUSE_MS + 40));
    expect(shown()).toBe('');
    expect(panel().selectionStart).toBe(modelLineStart + 2);
  });
});

describe('Delete and Backspace with a diagram element selected', () => {
  async function openBillingWithCommandSelected() {
    const withField = billingDiagram();
    withField.nodes[2].fields = [{ name: 'amount', type: 'int', modifier: 'required' }];
    globalThis.INITIAL_DATA = null;
    parseResult = { diagnostics: [], diagram: withField };
    await startViewer();
    deliverFile({ name: 'billing.emod', path: '/models/billing.emod', content: billingSource });
    await flush();
    fireMouse(blockFor('command-1'), 'contextmenu');
    menuItemFor('open-field-editor').click();
  }

  function press(target, key) {
    const evt = new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true });
    target.dispatchEvent(evt);
    return evt;
  }

  it.each(['Backspace', 'Delete'])('edit the source panel rather than delete the element when %s is typed into it', async (key) => {
    await openBillingWithCommandSelected();
    const panel = document.getElementById('source-input');
    panel.focus();

    const evt = press(panel, key);

    expect(evt.defaultPrevented).toBe(false);
    expect(blockFor('command-1')).not.toBeNull();
  });

  it('edit a field of the element in the field editor rather than delete the element', async () => {
    await openBillingWithCommandSelected();
    const field = document.querySelector('#dp-content input');
    field.focus();

    const evt = press(field, 'Backspace');

    expect(evt.defaultPrevented).toBe(false);
    expect(blockFor('command-1')).not.toBeNull();
  });

  it.each(['Backspace', 'Delete'])('delete the element when %s is pressed with focus outside any text field', async (key) => {
    await openBillingWithCommandSelected();

    press(document.body, key);

    expect(blockFor('command-1')).toBeNull();
  });

  it.each(['Backspace', 'Delete'])('delete nothing when %s is pressed after a click selected the element and left its field editor shut', async (key) => {
    globalThis.INITIAL_DATA = null;
    parseResult = { diagnostics: [], diagram: billingDiagram() };
    await startViewer();
    deliverFile({ name: 'billing.emod', path: '/models/billing.emod', content: billingSource });
    await flush();
    fireMouse(blockFor('command-1'), 'click');

    const evt = press(document.body, key);

    expect({ prevented: evt.defaultPrevented, block: blockFor('command-1') !== null, selected: blockFor('command-1').classList.contains('hl') })
      .toEqual({ prevented: false, block: true, selected: true });
  });
});

describe('rendering the panel again when its source does not parse', () => {
  const brokenSource = billingSource + 'context "Refunds" {\n';
  const syntaxError = { file: 'billing.emod', line: 3, message: 'expected "}" to close context', severity: 'error' };

  function recoveredFragment(name) {
    return {
      model_name: name,
      nodes: [{ id: 'context-1', type: 'context', label: name + 'Context', parentId: null }],
      edges: [],
    };
  }

  async function renderPanel(text, answer) {
    parseQueue = answer === undefined ? [] : [answer];
    typeIntoPanel(text);
    document.getElementById('render-btn').click();
    await flush();
  }


  it('leaves the diagram that was on screen, node for node', async () => {
    await openBilling();

    await renderPanel(brokenSource, Promise.resolve({ parsed: false, diagnostics: [syntaxError], diagram: recoveredFragment('Billing') }));

    expect(canvasMarkup()).toContain('TakePayment');
    expect(canvasMarkup()).not.toContain('BillingContext');
    expect(document.getElementById('stat-nodes').textContent).toBe('3');
  });

  it("lists the new source's diagnostics in the badge and the panel", async () => {
    await openBilling();

    await renderPanel(brokenSource, Promise.resolve({ parsed: false, diagnostics: [syntaxError], diagram: recoveredFragment('Billing') }));

    expect(document.getElementById('diagnostics-badge').textContent).toBe('1 error');
    expect(document.getElementById('diagnostics-list').textContent).toContain('expected "}" to close context');
  });

  it('highlights no node when a diagnostic is clicked on an out-of-date diagram, and does again once it is redrawn', async () => {
    const positioned = billingDiagram();
    positioned.nodes[2].position = { filename: 'billing.emod', line: 3, column: 5 };
    const atCommand = { file: 'billing.emod', line: 3, message: 'command "TakePayment" is orphaned', severity: 'error' };
    globalThis.INITIAL_DATA = null;
    parseResult = { parsed: true, diagnostics: [atCommand], diagram: positioned };
    await startViewer();
    deliverFile({ name: 'billing.emod', path: '/models/billing.emod', content: billingSource });
    await flush();
    document.querySelector('#diagnostics-list .diag-item').click();
    expect(blockFor('command-1').classList.contains('hl')).toBe(true);

    await renderPanel(brokenSource, Promise.resolve({ parsed: false, diagnostics: [atCommand], diagram: recoveredFragment('Billing') }));
    document.querySelector('#diagnostics-list .diag-item').click();
    expect(blockFor('command-1').classList.contains('hl')).toBe(false);

    await renderPanel(billingSource, Promise.resolve({ parsed: true, diagnostics: [atCommand], diagram: positioned }));
    document.querySelector('#diagnostics-list .diag-item').click();
    expect(blockFor('command-1').classList.contains('hl')).toBe(true);
  });

  it('marks the diagram as out of date, saying why', async () => {
    await openBilling();
    expect(markedStale()).toBe(false);

    await renderPanel(brokenSource, Promise.resolve({ parsed: false, diagnostics: [syntaxError], diagram: recoveredFragment('Billing') }));

    expect(markedStale()).toBe(true);
    expect(document.getElementById('stale-notice').textContent).toContain('the source does not parse');
  });

  it.each([
    ['the panel emptied', '   \n', () => undefined],
    ['the pipeline answering an error', brokenSource, () => Promise.resolve({ error: 'pipeline panic: index out of range' })],
    ['an answer carrying no diagram', brokenSource, () => Promise.resolve({ diagnostics: [], diagram: {} })],
    ['the host refusing the parse', brokenSource, () => Promise.reject(new Error('binding call failed'))],
  ])('keeps the diagram and marks it out of date on %s', async (_, text, answer) => {
    await openBilling();

    await renderPanel(text, answer());

    expect(canvasMarkup()).toContain('TakePayment');
    expect(markedStale()).toBe(true);
  });

  it('lists nothing and says the panel is empty when Render is clicked on an emptied panel', async () => {
    await openBilling();
    await renderPanel(brokenSource, Promise.resolve({ parsed: false, diagnostics: [syntaxError], diagram: recoveredFragment('Billing') }));
    expect(document.getElementById('diagnostics-badge').textContent).toBe('1 error');
    const before = parses();

    await renderPanel('', undefined);

    expect(parses()).toBe(before);
    expect(document.getElementById('diagnostics-badge').style.display).toBe('none');
    expect(document.getElementById('stale-notice').textContent).toContain('the source panel is empty');
    expect(document.getElementById('render-status').textContent).toBe('✗ The source panel is empty');
  });

  it('redraws source that parses again and takes the mark down', async () => {
    await openBilling();
    await renderPanel(brokenSource, Promise.resolve({ parsed: false, diagnostics: [syntaxError], diagram: recoveredFragment('Billing') }));

    await renderPanel(billingSource + '// fixed\n', Promise.resolve({ parsed: true, diagnostics: [], diagram: billingWith('RefundPayment') }));

    expect(canvasMarkup()).toContain('RefundPayment');
    expect(markedStale()).toBe(false);
  });

  it('redraws source that parses but fails validation, rather than keeping the old diagram', async () => {
    await openBilling();

    await renderPanel(billingSource + '// refunds\n', Promise.resolve({
      parsed: true,
      diagnostics: [{ file: 'billing.emod', line: 9, message: 'event "PaymentRefunded" does not exist', severity: 'error' }],
      diagram: billingWith('RefundPayment'),
    }));

    expect(canvasMarkup()).toContain('RefundPayment');
    expect(markedStale()).toBe(false);
    expect(document.getElementById('diagnostics-badge').textContent).toBe('1 error');
  });

  it('draws what the pipeline recovered when no diagram is on screen yet, unmarked', async () => {
    await startEmpty();

    await renderPanel(brokenSource, Promise.resolve({ parsed: false, diagnostics: [syntaxError], diagram: recoveredFragment('Billing') }));

    expect(canvasMarkup()).toContain('BillingContext');
    expect(markedStale()).toBe(false);
  });

  it('draws a model opened over an out-of-date diagram from what the pipeline recovered, and takes the mark down', async () => {
    await openBilling();
    await renderPanel(brokenSource, Promise.resolve({ parsed: false, diagnostics: [syntaxError], diagram: recoveredFragment('Billing') }));

    parseQueue = [Promise.resolve({ parsed: false, diagnostics: [syntaxError], diagram: recoveredFragment('Orders') })];
    deliverFile({ name: 'orders.emod', path: '/models/orders.emod', content: 'emod = 1\nmodel "Orders"\ncontext "Orders" {\n' });
    await flush();

    expect(canvasMarkup()).toContain('OrdersContext');
    expect(canvasMarkup()).not.toContain('TakePayment');
    expect(markedStale()).toBe(false);
  });

  it('names the window after a model opened that does not parse, and saves back to its file', async () => {
    await openBilling();
    await renderPanel(brokenSource, Promise.resolve({ parsed: false, diagnostics: [syntaxError], diagram: recoveredFragment('Billing') }));

    parseQueue = [Promise.resolve({ parsed: false, diagnostics: [syntaxError], diagram: recoveredFragment('Orders') })];
    deliverFile({ name: 'orders.emod', path: '/models/orders.emod', content: 'emod = 1\nmodel "Orders"\ncontext "Orders" {\n' });
    await flush();
    saveAnswer = { name: 'orders.emod', path: '/models/orders.emod' };
    await save();

    expect(windowTitle).toBe('orders.emod — Emod Diagram Viewer');
    expect(savedFile.path).toBe('/models/orders.emod');
  });
});

describe('rendering the panel again in place', () => {
  // Ids number each kind of node in document order, as the exporter does, so an
  // edit ahead of a node renumbers it exactly as the real pipeline would.
  function paymentsDiagram(slices) {
    const nodes = [{ id: 'context-1', type: 'context', label: 'Payments', parentId: null }];
    let commands = 0;
    slices.forEach(([label, ...commandLabels], i) => {
      const sliceId = 'slice-' + (i + 1);
      nodes.push({ id: sliceId, type: 'slice', label, parentId: 'context-1' });
      commandLabels.forEach((commandLabel) => {
        commands++;
        nodes.push({ id: 'command-' + commands, type: 'command', label: commandLabel, parentId: sliceId });
      });
    });
    return { model_name: 'Payments', nodes, edges: [] };
  }

  const paymentsSource = 'emod = 1\nmodel "Payments"\n';

  async function openPayments(slices) {
    globalThis.INITIAL_DATA = null;
    parseResult = { diagnostics: [], diagram: paymentsDiagram(slices) };
    await startViewer();
    deliverFile({ name: 'payments.emod', path: '/models/payments.emod', content: paymentsSource });
    await flush();
  }

  async function renderAgain(slices, parsed = true) {
    parseQueue = [Promise.resolve({ parsed, diagnostics: [], diagram: paymentsDiagram(slices) })];
    typeIntoPanel(paymentsSource + '// edited\n');
    document.getElementById('render-btn').click();
    await flush();
  }

  function blockLabelled(label) {
    return Array.from(document.querySelectorAll('#diagram-canvas .diagram-node'))
      .find((block) => block.textContent.trim() === label);
  }

  function boxOf(label) {
    const rect = blockLabelled(label).querySelector('rect');
    return { x: Number(rect.getAttribute('x')), y: Number(rect.getAttribute('y')) };
  }

  function dragLabelled(label, dx, dy) {
    const before = boxOf(label);
    dragBy(blockLabelled(label), dx, dy);
    const after = boxOf(label);
    return { dx: after.x - before.x, dy: after.y - before.y };
  }

  function offsetsFromLayout(labels) {
    const kept = Object.fromEntries(labels.map((label) => [label, boxOf(label)]));
    document.getElementById('reset-layout').click();
    return Object.fromEntries(labels.map((label) => {
      const fresh = boxOf(label);
      return [label, { dx: kept[label].x - fresh.x, dy: kept[label].y - fresh.y }];
    }));
  }

  const unmoved = { dx: 0, dy: 0 };

  it('leaves pan and zoom as they were', async () => {
    await openPayments([['Take Payment', 'TakePayment']]);
    const canvas = document.getElementById('diagram-canvas');
    dragBy(canvas, 60, 60);
    canvas.dispatchEvent(new WheelEvent('wheel', { deltaY: -300, clientX: 50, clientY: 50, bubbles: true, cancelable: true }));
    const viewport = canvas.querySelector('#viewport-group').getAttribute('transform');
    expect(viewport).not.toMatch(/scale\(1\)$/);
    expect(viewport).not.toMatch(/^translate\(0, 0\)/);

    await renderAgain([['Take Payment', 'IssueRefund', 'TakePayment']]);

    expect(canvas.querySelector('#viewport-group').getAttribute('transform')).toBe(viewport);
  });

  it.each([
    ['adds a command ahead of it', [['Take Payment', 'TakePayment']], [['Take Payment', 'IssueRefund', 'TakePayment']]],
    ['removes a command ahead of it', [['Take Payment', 'IssueRefund', 'TakePayment']], [['Take Payment', 'TakePayment']]],
    ['reorders the commands around it', [['Take Payment', 'IssueRefund', 'TakePayment']], [['Take Payment', 'TakePayment', 'IssueRefund']]],
  ])('keeps the offset of a dragged node when the edit %s', async (_, opened, edited) => {
    await openPayments(opened);
    const dragged = dragLabelled('TakePayment', 40, 25);
    expect(dragged).not.toEqual(unmoved);

    await renderAgain(edited);

    const labels = edited[0].slice(1);
    expect(offsetsFromLayout(labels)).toEqual(Object.fromEntries(labels.map((label) =>
      [label, label === 'TakePayment' ? dragged : unmoved])));
  });

  function movedByReset(ids) {
    const at = (id) => { const rect = blockFor(id).querySelector('rect'); return rect.getAttribute('x') + ',' + rect.getAttribute('y'); };
    const kept = Object.fromEntries(ids.map((id) => [id, at(id)]));
    document.getElementById('reset-layout').click();
    return Object.fromEntries(ids.map((id) => [id, at(id) !== kept[id]]));
  }

  it('follows a dragged node by the slice it sits in when another slice gains a node of the same name ahead of it', async () => {
    await openPayments([['Take Payment', 'Notify'], ['Refunds', 'Notify']]);
    dragBy(blockFor('command-2'), 40, 25);

    await renderAgain([['Take Payment', 'Notify', 'Notify'], ['Refunds', 'Notify']]);

    expect(movedByReset(['command-1', 'command-2', 'command-3']))
      .toEqual({ 'command-1': false, 'command-2': false, 'command-3': true });
  });

  it('tells two nodes of one name in one slice apart by their order, moving only the one dragged', async () => {
    await openPayments([['Take Payment', 'Notify', 'Notify']]);
    dragBy(blockFor('command-2'), 40, 25);

    await renderAgain([['Take Payment', 'Notify', 'Notify']]);

    expect(movedByReset(['command-1', 'command-2'])).toEqual({ 'command-1': false, 'command-2': true });
  });

  it('lets a removed node take its offset with it, rather than pass it to the node now first in document order', async () => {
    await openPayments([['Take Payment', 'TakePayment', 'IssueRefund']]);
    expect(dragLabelled('TakePayment', 40, 25)).not.toEqual(unmoved);

    await renderAgain([['Take Payment', 'IssueRefund']]);

    expect(document.getElementById('reset-layout').disabled).toBe(true);
    expect(offsetsFromLayout(['IssueRefund'])).toEqual({ IssueRefund: unmoved });
  });

  it('keeps a slice hidden from the visibility tree hidden when the edit adds a slice ahead of it, and the tree shows it hidden', async () => {
    await openPayments([['Take Payment', 'TakePayment'], ['Refunds', 'IssueRefund']]);
    document.getElementById('visibility-toggle').click();
    hideFromVisibilityTree('slice-2');
    expect(blockLabelled('IssueRefund')).toBeUndefined();

    await renderAgain([['Disputes', 'RaiseDispute'], ['Take Payment', 'TakePayment'], ['Refunds', 'IssueRefund']]);

    expect(blockLabelled('IssueRefund')).toBeUndefined();
    expect(blockLabelled('RaiseDispute')).toBeDefined();
    const shown = (id) => document.querySelector('#visibility-tree [data-node-id="' + id + '"] input[type="checkbox"]').checked;
    expect({ disputes: shown('slice-1'), takePayment: shown('slice-2'), refunds: shown('slice-3') })
      .toEqual({ disputes: true, takePayment: true, refunds: false });
  });

  it('lets a removed slice take its hidden state with it, rather than hide the slice now first in document order', async () => {
    await openPayments([['Take Payment', 'TakePayment'], ['Refunds', 'IssueRefund']]);
    document.getElementById('visibility-toggle').click();
    hideFromVisibilityTree('slice-1');
    expect(blockLabelled('TakePayment')).toBeUndefined();

    await renderAgain([['Refunds', 'IssueRefund']]);

    expect(blockLabelled('IssueRefund')).toBeDefined();
  });

  it('keeps Reset layout enabled while an offset it carried across exists', async () => {
    await openPayments([['Take Payment', 'TakePayment']]);
    dragLabelled('TakePayment', 40, 25);

    await renderAgain([['Take Payment', 'IssueRefund', 'TakePayment']]);

    expect(document.getElementById('reset-layout').disabled).toBe(false);
  });

  it('applies an offset kept through a render that did not parse once the source next parses', async () => {
    await openPayments([['Take Payment', 'TakePayment']]);
    const dragged = dragLabelled('TakePayment', 40, 25);

    await renderAgain([['Take Payment']], false);
    await renderAgain([['Take Payment', 'IssueRefund', 'TakePayment']]);

    expect(offsetsFromLayout(['IssueRefund', 'TakePayment'])).toEqual({ IssueRefund: unmoved, TakePayment: dragged });
  });

  it('starts a model opened over an arrangement with no offsets and nothing hidden, even one naming the same nodes', async () => {
    await openPayments([['Take Payment', 'TakePayment'], ['Refunds', 'IssueRefund']]);
    dragLabelled('TakePayment', 40, 25);
    document.getElementById('visibility-toggle').click();
    hideFromVisibilityTree('slice-2');

    parseQueue = [Promise.resolve({ parsed: true, diagnostics: [], diagram: paymentsDiagram([['Take Payment', 'TakePayment'], ['Refunds', 'IssueRefund']]) })];
    deliverFile({ name: 'copy.emod', path: '/models/copy.emod', content: paymentsSource });
    await flush();

    expect(document.getElementById('reset-layout').disabled).toBe(true);
    expect(blockLabelled('IssueRefund')).toBeDefined();
  });
});

describe('revalidating the source panel as it is edited', () => {
  // Real time rather than fake timers: flush() and the platform import both lean
  // on the real event loop, and faking timers stalls them.
  function pastPause(ms = REVALIDATE_PAUSE_MS + 40) {
    return new Promise((resolve) => setTimeout(resolve, ms));
  }

  const status = () => document.getElementById('render-status').textContent;
  const editedSource = billingSource + 'context "Clerk"\n';

  function answerNext(answer) {
    parseQueue.push(Promise.resolve(Object.assign({ parsed: true, diagnostics: [] }, answer)));
  }

  function deferredParse() {
    let answer;
    parseQueue.push(new Promise((resolve) => { answer = resolve; }));
    return (value) => answer(Object.assign({ parsed: true, diagnostics: [] }, value));
  }

  const orderingFinding = { file: 'billing.emod', line: 3, message: 'command "RefundPayment" is orphaned', severity: 'error', rule_name: 'orphan-command' };

  describe('when it runs', () => {
    it('draws what was typed once typing pauses, with no Render click', async () => {
      await startEmpty();
      answerNext({ diagram: billingDiagram() });

      typeIntoPanel(billingSource);
      await pastPause();

      expect(canvasMarkup()).toContain('TakePayment');
      expect(lastParse()[0]).toBe(billingSource);
    });

    it('starts nothing before the pause has passed', async () => {
      await openBilling();
      const before = parses();

      typeIntoPanel(editedSource);
      await pastPause(REVALIDATE_PAUSE_MS / 2);
      expect(parses()).toBe(before);

      await pastPause(REVALIDATE_PAUSE_MS / 2 + 40);
      expect(parses()).toBe(before + 1);
    });

    it('starts the pause again on every edit, revalidating once and only after the last', async () => {
      await openBilling();
      const before = parses();

      typeIntoPanel(billingSource + 'a');
      await pastPause(REVALIDATE_PAUSE_MS * 2 / 3);
      typeIntoPanel(billingSource + 'ac');
      await pastPause(REVALIDATE_PAUSE_MS * 2 / 3);
      typeIntoPanel(editedSource);
      expect(parses()).toBe(before);

      await pastPause();

      expect(parses()).toBe(before + 1);
      expect(lastParse()[0]).toBe(editedSource);
    });

    it('renders at once when Render is clicked mid-pause, and the pause then starts nothing more', async () => {
      await openBilling();
      const before = parses();

      typeIntoPanel(editedSource);
      document.getElementById('render-btn').click();
      await flush();
      expect(parses()).toBe(before + 1);

      await pastPause();
      expect(parses()).toBe(before + 1);
    });

    it('redraws in place, keeping a dragged node where the user left it', async () => {
      await openBilling();
      dragBy(blockFor('command-1'), 40, 25);
      answerNext({ diagram: billingWith('RefundPayment') });

      typeIntoPanel(editedSource);
      await pastPause();

      expect(canvasMarkup()).toContain('RefundPayment');
      expect(document.getElementById('reset-layout').disabled).toBe(false);
    });

    it('keeps the diagram and marks it out of date when what was typed does not parse', async () => {
      await openBilling();
      answerNext({ parsed: false, diagnostics: [orderingFinding], diagram: { model_name: 'Billing', nodes: [], edges: [] } });

      typeIntoPanel(billingSource + 'context "Refunds" {\n');
      await pastPause();

      expect(canvasMarkup()).toContain('TakePayment');
      expect(document.getElementById('stale-notice').classList.contains('hidden')).toBe(false);
    });

    it('marks the diagram out of date and lists nothing when the panel is emptied, asking the pipeline nothing', async () => {
      await openBilling();
      answerNext({ diagnostics: [orderingFinding], diagram: billingDiagram() });
      typeIntoPanel(editedSource);
      await pastPause();
      expect(document.getElementById('diagnostics-badge').textContent).toBe('1 error');
      const before = parses();

      typeIntoPanel('  \n');
      await pastPause();

      expect(parses()).toBe(before);
      expect(canvasMarkup()).toContain('TakePayment');
      expect(document.getElementById('stale-notice').textContent).toContain('the source panel is empty');
      expect(document.getElementById('diagnostics-badge').style.display).toBe('none');
    });
  });

  describe('what it reports', () => {
    it('updates the badge and the diagnostics list on each revalidation', async () => {
      await openBilling();

      answerNext({ diagnostics: [orderingFinding], diagram: billingWith('RefundPayment') });
      typeIntoPanel(editedSource + 'a');
      await pastPause();
      expect(document.getElementById('diagnostics-badge').textContent).toBe('1 error');
      expect(document.getElementById('diagnostics-list').textContent).toContain('command "RefundPayment" is orphaned');

      answerNext({ diagram: billingDiagram() });
      typeIntoPanel(editedSource);
      await pastPause();
      expect(document.getElementById('diagnostics-badge').style.display).toBe('none');
    });

    it('marks the lines each revalidation reports, keeping them while typing until the next one replaces them', async () => {
      const gutter = () => Array.from(document.querySelectorAll('#source-gutter [title]')).map((entry) => entry.title);
      await openBilling();

      answerNext({ diagnostics: [orderingFinding], diagram: billingWith('RefundPayment') });
      typeIntoPanel(editedSource + 'a');
      await pastPause();
      expect(gutter()).toEqual(['Line 3: 1 error']);

      answerNext({ diagnostics: [{ ...orderingFinding, line: 4, severity: 'warning' }], diagram: billingWith('RefundPayment') });
      typeIntoPanel('\n' + editedSource + 'a');
      expect(gutter()).toEqual(['Line 3: 1 error']);
      await pastPause();
      expect(gutter()).toEqual(['Line 4: 1 warning']);

      answerNext({ diagram: billingDiagram() });
      typeIntoPanel(editedSource);
      await pastPause();
      expect(gutter()).toEqual([]);
    });

    it('marks the lines a revalidation reports when the source does not parse', async () => {
      await openBilling();
      answerNext({ parsed: false, diagnostics: [orderingFinding], diagram: { model_name: 'Billing', nodes: [], edges: [] } });

      typeIntoPanel(billingSource + 'context "Refunds" {\n');
      await pastPause();

      expect(Array.from(document.querySelectorAll('#source-gutter [title]')).map((entry) => entry.title))
        .toEqual(['Line 3: 1 error']);
    });

    it('says in the status area whether each revalidation redrew the diagram', async () => {
      await openBilling();
      expect(status()).toBe('✓ Rendered');

      answerNext({ parsed: false, diagnostics: [orderingFinding], diagram: { model_name: 'Billing', nodes: [], edges: [] } });
      typeIntoPanel(billingSource + 'context "Refunds" {\n');
      await pastPause();
      expect(status()).toBe('✗ Not redrawn: the source does not parse');

      answerNext({ diagram: billingWith('RefundPayment') });
      typeIntoPanel(editedSource);
      await pastPause();
      expect(status()).toBe('✓ Rendered');
    });

    it('opens the diagnostics panel on a revalidation that reports, while the user has not closed it', async () => {
      await openBilling();
      answerNext({ diagnostics: [orderingFinding], diagram: billingDiagram() });

      typeIntoPanel(editedSource);
      await pastPause();

      expect(document.getElementById('diagnostics-panel').classList.contains('hidden')).toBe(false);
    });

    it('leaves a diagnostics panel the user closed closed, while the badge keeps counting', async () => {
      await openBilling();
      answerNext({ diagnostics: [orderingFinding], diagram: billingDiagram() });
      typeIntoPanel(editedSource + 'a');
      await pastPause();
      document.getElementById('diagnostics-close').click();

      answerNext({ diagnostics: [orderingFinding, { ...orderingFinding, line: 4 }], diagram: billingDiagram() });
      typeIntoPanel(editedSource);
      await pastPause();

      expect(document.getElementById('diagnostics-panel').classList.contains('hidden')).toBe(true);
      expect(document.getElementById('diagnostics-badge').textContent).toBe('2 errors');
    });

    it('leaves a diagnostics panel the user closed from the badge closed', async () => {
      await openBilling();
      answerNext({ diagnostics: [orderingFinding], diagram: billingDiagram() });
      typeIntoPanel(editedSource + 'a');
      await pastPause();
      document.getElementById('diagnostics-badge').click();
      expect(document.getElementById('diagnostics-panel').classList.contains('hidden')).toBe(true);

      answerNext({ diagnostics: [orderingFinding], diagram: billingDiagram() });
      typeIntoPanel(editedSource);
      await pastPause();

      expect(document.getElementById('diagnostics-panel').classList.contains('hidden')).toBe(true);
    });

    it('opens a diagnostics panel the user closed again when they click Render on source that reports', async () => {
      await openBilling();
      answerNext({ diagnostics: [orderingFinding], diagram: billingDiagram() });
      typeIntoPanel(editedSource);
      await pastPause();
      document.getElementById('diagnostics-close').click();
      expect(document.getElementById('diagnostics-panel').classList.contains('hidden')).toBe(true);

      answerNext({ diagnostics: [orderingFinding], diagram: billingDiagram() });
      document.getElementById('render-btn').click();
      await flush();

      expect(document.getElementById('diagnostics-panel').classList.contains('hidden')).toBe(false);
    });

    it('forgets that the user closed the diagnostics panel once another model opens', async () => {
      await openBilling();
      answerNext({ diagnostics: [orderingFinding], diagram: billingDiagram() });
      typeIntoPanel(editedSource);
      await pastPause();
      document.getElementById('diagnostics-close').click();
      answerNext({ diagram: diagramNamed('Orders') });
      unsavedEditsAnswer = 'discard';
      deliverFile({ name: 'orders.emod', path: '/models/orders.emod', content: 'emod = 1\nmodel "Orders"\n' });
      await flush();
      await flush();

      answerNext({ diagnostics: [orderingFinding], diagram: diagramNamed('Orders') });
      typeIntoPanel('emod = 1\nmodel "Orders"\ncontext "Clerk"\n');
      await pastPause();

      expect(document.getElementById('diagnostics-panel').classList.contains('hidden')).toBe(false);
    });

    it('leaves the data panel open, and the text, caret and focus where the user left them', async () => {
      await openBilling();
      document.getElementById('data-panel-header').click();
      const panel = document.getElementById('source-input');
      panel.focus();
      answerNext({ diagram: billingWith('RefundPayment') });

      typeIntoPanel(editedSource);
      panel.setSelectionRange(7, 7);
      await pastPause();

      expect(canvasMarkup()).toContain('RefundPayment');
      expect(document.getElementById('data-panel').classList.contains('collapsed')).toBe(false);
      expect({ text: panel.value, caret: panel.selectionStart, focused: document.activeElement === panel })
        .toEqual({ text: editedSource, caret: 7, focused: true });
    });

    it('neither raises nor clears the unsaved-changes marker, and records nothing in recent files', async () => {
      await openBilling();
      typeIntoPanel(editedSource);
      const reports = modifiedReports.length;
      const recorded = remembered.length;
      const before = parses();

      await pastPause();

      expect(parses()).toBe(before + 1);
      expect({ reports: modifiedReports.length, recorded: remembered.length }).toEqual({ reports, recorded });
    });
  });

  describe('against an open', () => {
    const ordersFile = { name: 'orders.emod', path: '/models/orders.emod', content: 'emod = 1\nmodel "Orders"\n' };

    async function expectOrdersOpen() {
      expect(canvasMarkup()).toContain('OrdersCmd');
      expect(windowTitle).toBe('orders.emod — Emod Diagram Viewer');
      saveAnswer = { name: 'orders.emod', path: '/models/orders.emod' };
      await save();
      expect(savedFile.path).toBe('/models/orders.emod');
    }

    it('never wins over an open waiting on the unsaved-edits question', async () => {
      await openBilling();
      const answers = [];
      unsavedEditsAnswerer = () => new Promise((resolve) => answers.push(resolve));
      answerNext({ diagram: billingWith('RefundPayment') });
      typeIntoPanel(editedSource);

      deliverFile(ordersFile);
      await pastPause();
      expect(answers).toHaveLength(1);

      answerNext({ diagram: diagramNamed('Orders') });
      answers[0]('discard');
      await flush();
      await flush();

      await expectOrdersOpen();
    });

    it('never wins over an open queued behind another', async () => {
      await openBilling();
      const answers = [];
      unsavedEditsAnswerer = () => new Promise((resolve) => answers.push(resolve));
      typeIntoPanel(editedSource);

      deliverFile({ name: 'b.emod', path: '/models/b.emod', content: 'emod = 1\nmodel "B"\n' });
      await flush();
      deliverFile(ordersFile);
      await flush();
      answerNext({ diagram: billingWith('RefundPayment') });
      await pastPause();

      answerNext({ diagram: diagramNamed('B') });
      answerNext({ diagram: diagramNamed('Orders') });
      answers[0]('discard');
      await flush();
      await flush();
      await flush();

      await expectOrdersOpen();
    });

    it('never wins over an open whose parse is still in flight', async () => {
      await openBilling();
      typeIntoPanel(editedSource);
      const answerOrders = deferredParse();

      deliverFile(ordersFile);
      await flush();
      await pastPause();

      answerOrders({ diagram: diagramNamed('Orders') });
      await flush();

      await expectOrdersOpen();
    });

    it('waits out an open in flight before revalidating what was typed into its source, under its name', async () => {
      await openBilling();
      const answerOrders = deferredParse();
      answerNext({ diagram: diagramNamed('Orders') });
      deliverFile(ordersFile);
      await flush();

      typeIntoPanel(ordersFile.content + 'context "Clerk"\n');
      await pastPause();
      answerOrders({ diagram: diagramNamed('Orders') });
      await flush();
      await flush();

      expect(lastParse())
        .toEqual([ordersFile.content + 'context "Clerk"\n', 'orders.emod']);
      await expectOrdersOpen();
    });
  });

  describe('against a save and a reported failure', () => {
    it("leaves a save's confirmation in the bar", async () => {
      await openBilling();
      saveAnswer = { name: 'billing.emod', path: '/models/billing.emod' };
      typeIntoPanel(editedSource);
      await save();
      expect(document.getElementById('save-status').textContent).toBe('✓ Saved billing.emod');
      const before = parses();

      await pastPause();

      expect(parses()).toBe(before + 1);
      expect(document.getElementById('save-status').textContent).toBe('✓ Saved billing.emod');
      expect(document.getElementById('save-status').classList.contains('hidden')).toBe(false);
    });

    it.each([
      ['a drop is refused', () => fireDrop(document.getElementById('data-panel-body'), new File(['text'], 'notes.txt', { type: 'text/plain' })),
        '✗ Only .emod and .json files are supported'],
      ['a file cannot be read', () => deliverFile({ error: 'reading /models/gone.emod: no such file or directory' }),
        '✗ reading /models/gone.emod: no such file or directory'],
      ['a file is empty', () => deliverFile({ name: 'empty.emod', path: '/models/empty.emod', content: '   ' }),
        '✗ empty.emod is empty'],
      ['a file will not open', () => {
        parseQueue.unshift(Promise.reject(new Error('the host could not parse orders.emod')));
        deliverFile({ name: 'orders.emod', path: '/models/orders.emod', content: 'emod = 1\nmodel "Orders"\n' });
      }, '✗ the host could not parse orders.emod'],
    ])('still revalidates what was typed when %s during the pause, and leaves the reason in the status area', async (_, fail, reason) => {
      await openBilling();
      answerNext({ parsed: false, diagnostics: [orderingFinding], diagram: { model_name: 'Billing', nodes: [], edges: [] } });
      typeIntoPanel(billingSource + 'context "Refunds" {\n');
      fail();
      await flush();
      await flush();
      expect(status()).toBe(reason);

      await pastPause();

      expect(document.getElementById('stale-notice').classList.contains('hidden')).toBe(false);
      expect(status()).toBe(reason);
    });

    it.each([
      ['a drop is refused', () => fireDrop(document.getElementById('data-panel-body'), new File(['text'], 'notes.txt', { type: 'text/plain' }))],
      ['a file cannot be read', () => deliverFile({ error: 'reading /models/gone.emod: no such file or directory' })],
      ['a file is empty', () => deliverFile({ name: 'empty.emod', path: '/models/empty.emod', content: '   ' })],
    ])('revalidates what was typed again when %s while its parse is in flight', async (_, fail) => {
      await openBilling();
      const unparsed = { parsed: false, diagnostics: [orderingFinding], diagram: { model_name: 'Billing', nodes: [], edges: [] } };
      const answerOvertaken = deferredParse();
      answerNext(unparsed);
      typeIntoPanel(billingSource + 'context "Refunds" {\n');
      await pastPause();
      const sent = parses();

      fail();
      await flush();
      answerOvertaken(unparsed);
      await flush();
      await flush();

      expect(parses()).toBe(sent + 1);
      expect(document.getElementById('stale-notice').classList.contains('hidden')).toBe(false);
    });

    it('revalidates what was typed when a failure overtakes the parse of a Render click', async () => {
      await openBilling();
      const unparsed = { parsed: false, diagnostics: [orderingFinding], diagram: { model_name: 'Billing', nodes: [], edges: [] } };
      typeIntoPanel(billingSource + 'context "Refunds" {\n');
      const answerRender = deferredParse();
      answerNext(unparsed);
      document.getElementById('render-btn').click();
      await flush();
      const sent = parses();

      fireDrop(document.getElementById('data-panel-body'), new File(['text'], 'notes.txt', { type: 'text/plain' }));
      answerRender(unparsed);
      await flush();
      await flush();

      expect(parses()).toBe(sent + 1);
      expect(document.getElementById('stale-notice').classList.contains('hidden')).toBe(false);
      expect(status()).toBe('✗ Only .emod and .json files are supported');
    });

    it('leaves the reason a save was refused in the status area, while still revalidating', async () => {
      await openBilling();
      typeIntoPanel(editedSource);
      saveFails = 'writing /models/billing.emod: permission denied';
      await save();
      const before = parses();

      await pastPause();

      expect(parses()).toBe(before + 1);
      expect(status()).toBe('✗ writing /models/billing.emod: permission denied');
    });

    it('leaves the reason an export failed in the status area, while still revalidating', async () => {
      await openBilling();
      typeIntoPanel(editedSource);
      exportFails = true;
      document.getElementById('export-emod').click();
      await flush();
      const reason = status();
      expect(reason).toContain('✗');
      const before = parses();

      await pastPause();

      expect(parses()).toBe(before + 1);
      expect(status()).toBe(reason);
    });
  });
});

describe('what a render hands the pipeline', () => {

  it("names the arriving file, not the file it replaces", async () => {
    await openBilling();

    deliverFile({ name: 'orders.emod', path: '/models/orders.emod', content: 'emod = 1\nmodel "Orders"\n' });
    await flush();

    expect(lastParse()).toEqual(['emod = 1\nmodel "Orders"\n', 'orders.emod']);
  });

  it("names the open file when its edited source is rendered again", async () => {
    await openBilling();

    typeIntoPanel(billingSource + 'context "Clerk"\n');
    document.getElementById('render-btn').click();
    await flush();

    expect(lastParse()).toEqual([billingSource + 'context "Clerk"\n', 'billing.emod']);
  });

  it('names no file for pasted source, which has no file behind it', async () => {
    await startEmpty();

    typeIntoPanel(billingSource);
    document.getElementById('render-btn').click();
    await flush();

    expect(lastParse()).toEqual([billingSource, undefined]);
  });

  it("passes the panel's text with its leading lines, so a diagnostic keeps the line emod validate gives it", async () => {
    await startEmpty();

    typeIntoPanel('\n\n\n' + billingSource);
    document.getElementById('render-btn').click();
    await flush();

    expect(lastParse()[0]).toBe('\n\n\n' + billingSource);
  });
});

describe('the documentation of the source panel', () => {
  const read = (path) => readFileSync(resolve(__dirname, '../../..', path), 'utf-8').replace(/\s+/g, ' ');

  it('says in docs/desktop.md that the panel revalidates once typing pauses, marks a stale diagram, and lists what emod validate reports', () => {
    const paragraph = read('docs/desktop.md').split('**The source panel**')[1].split('**')[0];

    expect(paragraph).toContain('Once typing pauses');
    expect(paragraph).toContain('`emod validate`');
    expect(paragraph).toContain('marked out of date');
  });

  it('says in docs/desktop.md that a gutter marks each line carrying a diagnostic by its severity', () => {
    const paragraph = read('docs/desktop.md').split('**The source panel**')[1].split('**')[0];

    expect(paragraph).toContain('marks each line that carries a diagnostic, coloured for the most severe one there');
  });

  it('says in docs/desktop.md that clicking a diagnostic puts the caret at its line and column', () => {
    const paragraph = read('docs/desktop.md').split('**The source panel**')[1].split('**')[0];

    expect(paragraph).toContain("puts the source panel's caret at the line and column the diagnostic names");
    expect(paragraph).toContain('applies to the whole file');
  });

  it('says in docs/desktop.md that the panel colours its text as an editor running emod lsp does, and edits as a text field', () => {
    const paragraph = read('docs/desktop.md').split('**The source panel**')[1].split('**')[0];

    expect(paragraph).toContain('The text is coloured as an editor running `emod lsp` colours it');
    expect(paragraph).toContain('Selecting, copying, pasting and undo work as in any text field');
  });

  it("says in docs/desktop.md that the caret's line shows its diagnostics under the text", () => {
    const paragraph = read('docs/desktop.md').split('**The source panel**')[1].split('**')[0];

    expect(paragraph).toContain('With the caret on a line that carries diagnostics, a line under the text shows each of them');
  });

  it('says in docs/desktop.md that a diagram edit is written into the panel, that Save writes it, and that the first one lays out a file in the emod fmt layout', () => {
    const paragraph = read('docs/desktop.md').split('**The source panel**')[1].split('**')[0];

    expect(paragraph).toContain('is written into the source panel, and Save writes it');
    expect(paragraph).toContain('Dragging a block onto another slice moves it there, in the diagram and in the source');
    expect(paragraph).toContain('takes that layout on its first diagram edit, and the bar along the bottom says so');
  });

  it('says in docs/desktop.md that Save writes the diagram edits and Export the diagram alone, and not that the two are still to be reconciled', () => {
    const doc = read('docs/desktop.md');
    const paragraph = doc.split('Save and Export answer different questions.')[1].split('**')[0];

    expect(paragraph).toContain('where every diagram edit has already been written');
    expect(paragraph).not.toContain('still to come');
    expect(doc.split('What it does not do yet:')[1].split('.')[0]).not.toContain('diagram edit');
  });

  it('says in docs/desktop.md that a conflict between the diagram and the panel offers either side, and not that typing replaces a diagram edit', () => {
    const doc = read('docs/desktop.md');
    const afterRender = doc.split('**Render** stays below the panel')[1].split('**')[0];

    expect(afterRender).toContain('says that the two disagree and offers Keep diagram edits and Keep source edits');
    expect(afterRender).toContain('counts the diagram edits as unsaved');
    expect(doc).not.toContain('typing replaces any change made on the diagram');
  });

  it("says in the architecture page that GetTokens is the source panel's, and that the panel's colours come from it through tokenizeEmod", () => {
    const page = read('docs/architecture.md');
    const lsp = page.split('The **LSP**')[1].split('##')[0];
    const viewer = page.split("The source panel's colours come from the Go core")[1].split('```')[0];

    expect(lsp).toContain("`GetTokens` is for the viewer's source panel");
    expect(viewer).toContain('`lsp.GetTokens`');
    expect(viewer).toContain('`tokenizeEmod`');
    expect(viewer).toContain('one request open at a time');
  });

  it('says in the flow summary that a pause in typing, not a Render click alone, reaches the pipeline', () => {
    const step = read('docs/wasm-architecture.md').split('3. **Browser**')[1].split('4. **Embedding**')[0];

    expect(step).toContain('Once typing in the source panel pauses');
    expect(step).not.toContain('clicks Render');
  });
});

describe("the source panel's text drawn in its colours", () => {
  const coloursText = () => document.getElementById('source-colours').textContent;
  const tokenized = () => platform.tokenizeEmod.mock.calls.map(([source]) => source);
  const painted = () => Array.from(document.getElementById('source-colours').childNodes)
    .map((node) => [node.textContent, node.dataset ? node.dataset.category : null]);

  function heldTokens() {
    const held = {};
    tokenizeQueue.push(new Promise((resolve, reject) => { held.answer = resolve; held.refuse = reject; }));
    return held;
  }

  beforeEach(() => {
    platform.tokenizeEmod.mockClear();
  });

  it('asks for the tokens of a model the host opens, and of the text put back when the pipeline refuses the next one', async () => {
    await openBilling();
    let refuse;
    parseQueue = [new Promise((_, reject) => { refuse = reject; })];

    deliverFile({ name: 'broken.emod', path: '/models/broken.emod', content: 'emod = 1\nnot a model\n' });
    await flush();
    refuse(new Error('unparseable'));
    await flush();

    expect(tokenized()).toEqual([billingSource, 'emod = 1\nnot a model\n', billingSource]);
  });

  it('waits for the Go core, then asks for the text the panel holds', async () => {
    let coreReady;
    platformReady = new Promise((resolve) => { coreReady = resolve; });
    platformIsReady = false;
    await startEmpty();

    typeIntoPanel('emod = 1\n');
    await flush();
    expect(tokenized()).toEqual([]);

    coreReady();
    await flush();

    expect(tokenized()).toEqual(['emod = 1\n']);
  });

  it('keeps one request open at a time, and asks for the newest text when it settles', async () => {
    await startEmpty();
    const first = heldTokens();

    typeIntoPanel('emod = 1\n');
    typeIntoPanel('emod = 1\n#\n');
    typeIntoPanel('emod = 1\n# a\n');
    await flush();
    expect(tokenized()).toEqual(['emod = 1\n']);

    first.answer({ tokens: [] });
    await flush();

    expect(tokenized()).toEqual(['emod = 1\n', 'emod = 1\n# a\n']);
  });

  it('asks for no more once the text the open request was for is still the text in the panel', async () => {
    await startEmpty();
    const first = heldTokens();

    typeIntoPanel('emod = 1\n');
    typeIntoPanel('emod = 1\n#\n');
    typeIntoPanel('emod = 1\n');
    first.answer({ tokens: [{ start: 7, end: 8, category: 'number' }] });
    await flush();

    expect(tokenized()).toEqual(['emod = 1\n']);
    expect(painted()).toEqual([['emod = ', null], ['1', 'number'], ['\n', null]]);
  });

  it('colours a model that arrives while a request is open from its own answer', async () => {
    await startEmpty();
    const typed = heldTokens();
    typeIntoPanel('emod = 1\n');
    await flush();

    parseResult = { diagnostics: [], diagram: billingDiagram() };
    deliverFile({ name: 'billing.emod', path: '/models/billing.emod', content: billingSource });
    await flush();
    tokenizeQueue.push(Promise.resolve({ tokens: [{ start: 10, end: 15, category: 'keyword' }, { start: 16, end: 25, category: 'string' }] }));
    typed.answer({ tokens: [{ start: 0, end: 4, category: 'variable.member' }] });
    await flush();

    expect(tokenized()).toEqual(['emod = 1\n', billingSource]);
    expect(painted()).toEqual([
      ['emod = 1\n\n', null], ['model', 'keyword'], [' ', null], ['"Billing"', 'string'], [' {\n}\n', null],
    ]);
  });

  it('sends no request for an empty panel', async () => {
    await startEmpty();

    typeIntoPanel('x');
    typeIntoPanel('');
    await flush();

    expect(tokenized()).toEqual(['x']);
    expect(coloursText()).toBe('');
  });

  it('paints each token in the category its answer names, also where the text reads as another, and leaves the rest plain', async () => {
    await startEmpty();
    tokenizeQueue = [Promise.resolve({ tokens: [
      { start: 0, end: 4, category: 'string' },
      { start: 7, end: 8, category: 'comment' },
    ] })];

    typeIntoPanel('emod = 1\n');
    await flush();

    expect(painted()).toEqual([['emod', 'string'], [' = ', null], ['1', 'comment'], ['\n', null]]);
  });

  it('paints an answer for text that changed since only on the characters it read, until the newest answer arrives', async () => {
    await startEmpty();
    const first = heldTokens();
    const second = heldTokens();

    typeIntoPanel('emod = 1\n');
    typeIntoPanel('emod = 2\n');
    await flush();
    first.answer({ tokens: [{ start: 0, end: 4, category: 'variable.member' }, { start: 7, end: 8, category: 'number' }] });
    await flush();
    expect(painted()).toEqual([['emod', 'variable.member'], [' = 2\n', null]]);

    second.answer({ tokens: [{ start: 7, end: 8, category: 'number' }] });
    await flush();

    expect(painted()).toEqual([['emod = ', null], ['2', 'number'], ['\n', null]]);
  });

  it('draws again only the runs that an edit reaches, and keeps the drawn node of each other token', async () => {
    const drawn = () => Array.from(document.getElementById('source-colours').childNodes);
    await startEmpty();
    tokenizeQueue = [Promise.resolve({ tokens: [
      { start: 0, end: 4, category: 'variable.member' },
      { start: 7, end: 8, category: 'number' },
      { start: 9, end: 17, category: 'comment' },
    ] })];
    typeIntoPanel('emod = 1\n# a note\n');
    await flush();
    const [member, , number, , comment] = drawn();
    heldTokens();

    typeIntoPanel('emod = 12\n# a note\n');
    await flush();

    expect(painted()).toEqual([
      ['emod', 'variable.member'], [' = ', null], ['1', 'number'], ['2\n', null], ['# a note', 'comment'], ['\n', null],
    ]);
    expect(drawn()[0]).toBe(member);
    expect(drawn()[2]).toBe(number);
    expect(drawn()[4]).toBe(comment);
  });

  it('shows plain text, and still edits, when the Go core refuses to tokenize', async () => {
    await startEmpty();
    tokenizeQueue = [Promise.reject(new Error('tokenize panic: index out of range'))];

    typeIntoPanel('emod = 1\n');
    await flush();
    expect(painted()).toEqual([['emod = 1\n', null]]);

    tokenizeQueue = [Promise.resolve({ tokens: [{ start: 7, end: 8, category: 'number' }] })];
    typeIntoPanel('emod = 2\n');
    await flush();

    expect(painted()).toEqual([['emod = ', null], ['2', 'number'], ['\n', null]]);
  });

  it('shows plain text, not the colours of an earlier answer, when the Go core refuses the newest text', async () => {
    await startEmpty();
    tokenizeQueue = [
      Promise.resolve({ tokens: [{ start: 0, end: 4, category: 'variable.member' }, { start: 7, end: 8, category: 'number' }] }),
    ];
    typeIntoPanel('emod = 1\n');
    await flush();
    expect(painted()).toEqual([['emod', 'variable.member'], [' = ', null], ['1', 'number'], ['\n', null]]);
    const refused = heldTokens();

    typeIntoPanel('emod = 1\n\n');
    await flush();
    refused.refuse(new Error('tokenize panic: index out of range'));
    await flush();

    expect(painted()).toEqual([['emod = 1\n\n', null]]);
  });

  it('shows plain text when the Go core never loads, and asks for no tokens', async () => {
    platformReady = Promise.reject(new Error('WASM initialization failed: the worker did not load'));
    platformReady.catch(() => {});
    platformIsReady = false;
    await startEmpty();

    typeIntoPanel('emod = 1\n');
    await flush();

    expect(tokenized()).toEqual([]);
    expect(painted()).toEqual([['emod = 1\n', null]]);
  });

  it('hides the drawn text from assistive technology, which reads the textarea alone', () => {
    const page = new DOMParser().parseFromString(readFileSync(resolve(__dirname, '../static/viewer.html'), 'utf-8'), 'text/html');

    expect(page.getElementById('source-colours').closest('[aria-hidden="true"]')).not.toBeNull();
    expect(page.getElementById('source-input').closest('[aria-hidden="true"]')).toBeNull();
  });
});

// The fixture above is hand-written, so it cannot notice viewer.html losing an
// element init() reaches for. `init` looks each one up unguarded and throws on
// the first miss, killing every listener wired after it — on the shipped page
// only, with the suite green. This pins the page against the code that reads it.
describe('viewer.html satisfies what init reads from it', () => {
  // init() also calls Minimap.initMinimap, which looks up two more ids and
  // dereferences both, so scanning viewer.js alone leaves the page free to lose
  // them and kill the app with the suite green.
  const sources = ['../static/viewer.js', '../static/minimap.js']
    .map((f) => readFileSync(resolve(__dirname, f), 'utf-8'))
    .join('\n');
  const viewerHtml = readFileSync(resolve(__dirname, '../static/viewer.html'), 'utf-8');
  const required = [...sources.matchAll(/getElementById\((['"])([^'"]+)\1\)/g)].map((m) => m[2]);

  it('reads more than a handful of ids, so the scan below is not matching nothing', () => {
    expect(required.length).toBeGreaterThan(10);
    expect(required).toContain('legend-close');
    // single-quoted, and the reason the pattern takes both quote styles
    expect(required).toContain('landing-instructions');
    // reached through initMinimap, and the reason more than viewer.js is scanned
    expect(required).toContain('minimap-handle');
  });

  it.each([...new Set(required)])('declares id="%s"', (id) => {
    expect(viewerHtml).toContain(`id="${id}"`);
  });
});

// The web bundle and the CLI binary ship static/ wholesale. A shared module
// reaching the Wails runtime or the generated bindings compiles and tests fine
// here, and gives the browser viewer a page that dies on a module it cannot
// fetch — with every suite green, because the desktop stubs answer for both.
describe('only the desktop implementation reaches the host', () => {
  const shared = readdirSync(resolve(__dirname, '../static'))
    .filter((f) => f.endsWith('.js'));

  it('scans every shared module, so the check below is not scanning nothing', () => {
    expect(shared).toContain('viewer.js');
    expect(shared).toContain('model.js');
    expect(shared.length).toBeGreaterThan(10);
  });

  it.each(shared)('%s imports neither the Wails runtime nor the generated bindings', (file) => {
    const src = readFileSync(resolve(__dirname, '../static', file), 'utf-8');

    expect(src).not.toContain('/wails/runtime.js');
    expect(src).not.toContain('/bindings/');
  });

  it('is checking for text the desktop implementation actually contains', () => {
    const src = readFileSync(resolve(__dirname, '../desktop/platform.desktop.js'), 'utf-8');

    expect(src).toContain('/wails/runtime.js');
    expect(src).toContain('/bindings/');
  });
});

// The web bundle and the CLI's server ship static/ wholesale, so a shared file
// that names a desktop AI module or the AI service puts AI code in the web viewer.
describe('only the desktop app holds AI code', () => {
  const files = readdirSync(resolve(__dirname, '../static'));
  const aiNames = ['ai-panel.js', 'ai-settings.js', 'AIService'];
  const desktopImport = /['"][^'"\n]*\/desktop\/[^'"\n]*['"]/;

  it('scans the page and every shared module, so the check below is not scanning nothing', () => {
    expect(files).toEqual(expect.arrayContaining(['viewer.html', 'viewer.js', 'platform.js', 'platform.browser.js']));
  });

  it('holds no copy of a desktop module', () => {
    const desktopModules = readdirSync(resolve(__dirname, '../desktop'));

    expect(desktopModules).toEqual(expect.arrayContaining(['ai-panel.js', 'ai-settings.js', 'platform.desktop.js']));
    expect(files.filter((file) => desktopModules.includes(file))).toEqual([]);
  });

  it.each(files)('%s names no AI module of the desktop app, and imports no desktop module', (file) => {
    const src = readFileSync(resolve(__dirname, '../static', file), 'utf-8');

    aiNames.forEach((name) => expect(src).not.toContain(name));
    expect(src).not.toMatch(desktopImport);
  });

  it('is checking for names and imports that the desktop modules and their tests hold', () => {
    const desktop = readFileSync(resolve(__dirname, '../desktop/platform.desktop.js'), 'utf-8');
    const panelTest = readFileSync(resolve(__dirname, 'ai-panel.test.js'), 'utf-8');

    aiNames.forEach((name) => expect(desktop).toContain(name));
    expect(panelTest).toMatch(desktopImport);
  });
});

// The seam is written three times — the contract and its two implementations —
// and the shared modules import names from it by hand. A name added to one copy
// and used by a shared module gives the distribution built from the other copy a
// blank window, with every Go and JS suite green. This reads no window, so it
// does not drive the desktop shell.
describe('the platform seam has one contract', () => {
  const exportsOf = (path) => {
    const src = readFileSync(resolve(__dirname, path), 'utf-8');
    const m = src.match(/export \{([^}]*)\}/);
    expect(m, `${path} must declare a single export block`).not.toBeNull();
    return m[1]
      .split(',')
      .map((t) => t.trim().split(/\s+/)[0])
      .filter(Boolean)
      .sort();
  };

  const contract = exportsOf('../static/platform.js');
  const browser = exportsOf('../static/platform.browser.js');
  const desktop = exportsOf('../desktop/platform.desktop.js');

  it('names every host operation the shared modules reach for', () => {
    expect(contract).toEqual(
      ['applyDiagram', 'droppedFiles', 'exportEmod', 'initialState', 'isReady', 'mountAIPanel', 'onFileOpened', 'onFilesDropped',
       'onLeaveRequested', 'onOpenFileChanged', 'onSaveRequested', 'parseEmod', 'ready', 'rememberOpenedFile',
       'resolveExternalChange', 'resolveUnsavedEdits', 'saveFile', 'setWindowModified', 'setWindowTitle', 'tokenizeEmod', 'watchOpenFile'],
    );
  });

  it('is satisfied by the browser implementation', () => {
    expect(browser).toEqual(contract);
  });

  it('is satisfied by the desktop implementation', () => {
    expect(desktop).toEqual(contract);
  });
});

// A shell that resolves drops natively finds its drop target by walking up from
// whatever sits under the cursor, and discards the drop in silence when it finds
// none — so the page has to say where one may be released, and the answer is
// anywhere in the window. The panel body the browser listens on cannot be it: a
// successful render collapses the panel, which takes its body off screen. The
// attribute is inert in the builds no such shell serves.
describe('the page says where a file may be dropped', () => {
  const markup = readFileSync(resolve(__dirname, '../static/viewer.html'), 'utf-8');

  it('marks the element every other one sits inside', () => {
    expect(markup).toMatch(/<body[^>]*\sdata-file-drop-target[\s>]/);
  });

  it('marks nothing narrower, which would leave the rest of the window dead', () => {
    expect(markup.match(/data-file-drop-target/g)).toHaveLength(1);
  });
});

// A shell that resolves drops natively marks its own drop target with a class of
// its own while a file is over it, and the page's dragover listeners never run —
// so the affordance a user sees over the window is painted off that class rather
// than off the one the browser viewer sets. Both are painted by one rule, so the
// two cannot drift into two different-looking overlays.
describe('the drop affordance', () => {
  const markup = readFileSync(resolve(__dirname, '../static/viewer.html'), 'utf-8');

  // The stylesheet as a list of {selectors, declarations}, so a rule is found by
  // the whole of what it selects rather than by the first place a selector's
  // text happens to appear — which for these two is each other's selector list.
  // Comments go first: one ahead of a rule would otherwise read as part of its
  // selector list.
  const rules = [...markup.replace(/\/\*[\s\S]*?\*\//g, '').matchAll(/([^{}]+)\{([^{}]*)\}/g)].map((m) => ({
    selectors: m[1].trim(),
    declarations: m[2],
  }));
  const ruleSelecting = (...required) => rules.filter(
    (rule) => required.every((selector) => rule.selectors.includes(selector)),
  );

  const shared = ruleSelecting('#data-panel-body.drag-over::after', 'body.file-drop-target-active::after');
  const windowWide = ruleSelecting('body.file-drop-target-active::after')
    .filter((rule) => !rule.selectors.includes('#data-panel-body'));

  it('splits the stylesheet into rules, so the lookups below are not reading one blob', () => {
    expect(rules.length).toBeGreaterThan(50);
  });

  it('paints the window-wide overlay and the panel\'s from one rule', () => {
    expect(shared).toHaveLength(1);
  });

  it('says what may be dropped, in the wording the browser viewer has always used', () => {
    expect(shared[0].declarations).toContain('content: "Drop .emod or .json file here"');
  });

  it('lets the drop through rather than intercepting the one it announces', () => {
    expect(shared[0].declarations).toContain('pointer-events: none');
  });

  // A static flex container is not a containing block, so absolute would hand
  // the overlay the initial one and leave it behind on a resize.
  it('covers the window rather than a block inside it', () => {
    expect(windowWide).toHaveLength(1);
    expect(windowWide[0].declarations).toContain('position: fixed');
  });

  // Named rather than compared against every z-index in the file: an unrelated
  // rule in another stacking context gaining a higher value says nothing about
  // whether a drop is still announced over the chrome it can be released on top
  // of, and a leaf that failed for that would be blaming the wrong rule.
  it('sits above the chrome a file can be released on top of', () => {
    const depthOf = (declarations) => Number((declarations.match(/z-index:\s*(\d+)/) || [])[1]);
    const overlayDepth = depthOf(windowWide[0].declarations);
    const covered = ['#ctx-menu', '#detail-panel', '#tooltip', '#bottom-dock'];

    covered.forEach((selector) => {
      const owning = rules.filter(
        (rule) => rule.selectors.split(',').some((one) => one.trim() === selector),
      );
      expect(owning, `${selector} must have a rule of its own`).toHaveLength(1);
      expect(depthOf(owning[0].declarations), `${selector} must state a depth`).not.toBeNaN();
      expect(overlayDepth).toBeGreaterThan(depthOf(owning[0].declarations));
    });
  });

  // The browser viewer keeps its own drop region: the panel body is where its
  // listeners are and where its highlight has always been.
  it('leaves the panel body painting the browser viewer\'s own drop region', () => {
    const panelOnly = ruleSelecting('#data-panel-body.drag-over::after')
      .filter((rule) => !rule.selectors.includes('file-drop-target-active'));

    expect(panelOnly).toHaveLength(1);
    expect(panelOnly[0].declarations).toContain('position: absolute');
    expect(shared[0].declarations).toContain('inset: 0');
  });
});

describe('viewer legend', () => {
  it('opens and closes the legend from the toolbar, and closes it from the panel', async () => {
    await startViewer();

    const panel = document.getElementById('legend-panel');
    expect(panel.classList.contains('hidden')).toBe(true);

    document.getElementById('legend-toggle').click();
    expect(panel.classList.contains('hidden')).toBe(false);
    expect(document.querySelectorAll('#legend-content .lg-row').length).toBeGreaterThan(0);

    document.getElementById('legend-close').click();
    expect(panel.classList.contains('hidden')).toBe(true);
  });
});

describe('the viewer guide', () => {
  it('says what a selection keeps, dims and highlights, what a click on a copy selects, and what clears it', () => {
    const guide = readFileSync(resolve(__dirname, '../../../site/content/docs/viewer.md'), 'utf-8');
    const paragraph = guide.split('\n\n').find((part) => part.startsWith('Click a node to see what it touches.')) || '';
    const text = paragraph.replace(/\s+/g, ' ');

    expect(['full strength', 'dims', 'highlighted', 'a copy', 'Escape', 'empty canvas', 'field editor', 'context menu']
      .filter((token) => !text.includes(token))).toEqual([]);
  });
});

describe('the marks that a module outside the viewer adds', () => {
  const markedCommand = { filename: 'billing.emod', line: 7, column: 15 };

  async function openWithStore() {
    let store = null;
    platform.mountAIPanel.mockImplementationOnce((s) => { store = s; });
    const diagram = billingDiagram();
    diagram.nodes.find((n) => n.id === 'command-1').position = markedCommand;
    globalThis.INITIAL_DATA = null;
    parseResult = { diagnostics: [], diagram };
    await startViewer();
    deliverFile({ name: 'billing.emod', path: '/models/billing.emod', content: billingSource });
    await flush();
    return store;
  }

  const drawnMarks = () => [...document.querySelectorAll('#diagram-canvas text')].filter((el) => el.textContent === 'AI');

  it('draws the marks again after a render replaces the canvas', async () => {
    const { UI } = await import('../static/ui.js');
    const store = await openWithStore();
    UI.setAddedMarks(store, [{ line: markedCommand.line, column: markedCommand.column, text: 'AI' }]);
    const [before] = drawnMarks();

    bus.emit('data:changed', { store });

    expect(before.isConnected).toBe(false);
    expect(drawnMarks()).toHaveLength(1);
  });

  it('moves the marks with a pan and a zoom of the canvas', async () => {
    const { UI } = await import('../static/ui.js');
    const { Interaction } = await import('../static/interaction.js');
    const store = await openWithStore();
    UI.setAddedMarks(store, [{ line: markedCommand.line, column: markedCommand.column, text: 'AI' }]);

    store.viewport = { offsetX: 70, offsetY: -35, zoomScale: 1.25 };
    Interaction.applyViewport(store);

    expect(viewportTransform()).toBe('translate(70, -35) scale(1.25)');
    expect(drawnMarks()[0].closest('g[transform]').getAttribute('transform')).toBe(viewportTransform());
  });
});
