import { describe, it, expect, vi, beforeAll, beforeEach, afterEach } from 'vitest';

// Drives the real desktop implementation against a stand-in for the bindings
// the desktop build generates. Without this only droppedFiles ran, so nothing
// would notice saveFile resolving silently, exportEmod losing its error check,
// or parseEmod sending an envelope shape the Go service does not accept.
let desktop;
let stub;
let runtime;
beforeAll(async () => {
  stub = await import('./bindings-stub.js');
  runtime = await import('./wails-runtime-stub.js');
  desktop = await import('../desktop/platform.desktop.js');
});

beforeEach(async () => {
  // The module is imported once and holds the window's name and its record of
  // the shell between tests, so both go back to what a freshly loaded page
  // holds — after the answer bag is clean, or the reset is answered by whatever
  // the previous test left in it, and where the record starts then depends on
  // the order the tests ran.
  stub.answers.SetModified = undefined;
  stub.answers.Record = undefined;
  stub.answers.Watch = undefined;
  stub.answers.Stop = undefined;
  stub.answers.Open = '{"name":"billing.emod","path":"/models/billing.emod","content":"emod = 1\\n"}';
  desktop.setWindowTitle('');
  await desktop.setWindowModified(false);
  stub.answers.Take = '';
  stub.calls.length = 0;
  stub.landed.length = 0;
  stub.recorded.length = 0;
  stub.watched.length = 0;
  runtime.calls.length = 0;
  stub.answers.ParseEmod = '{"diagnostics":[],"diagram":{"nodes":[],"edges":[]}}';
  stub.answers.ExportEmod = '{"emod":"emod = 1\\n\\nmodel \\"Billing\\" {\\n}\\n"}';
  stub.answers.Read = '{"name":"billing.emod","path":"/models/billing.emod","content":"emod = 1\\n"}';
  stub.answers.Write = '{"name":"billing.emod","path":"/models/billing.emod"}';
  runtime.answers.OpenFile = '';
  runtime.answers.SaveFile = '';
  runtime.answers.Question = '';
  runtime.answers.IsMac = false;
  desktop.onFileOpened(null);
  desktop.onFilesDropped(null);
  desktop.onSaveRequested(null);
  desktop.onLeaveRequested(null);
  desktop.onOpenFileChanged(null);
});

// The shell's menu is the only thing that asks for a file, and it asks by
// emitting this event — so a test that called an exported picker directly would
// not exercise the path the app takes.
function requestOpen() {
  return Promise.resolve(runtime.listeners['file:open-requested']()).then(flush);
}

// A recent entry is chosen from the shell's native menu, which asks for it by
// emitting this event with the path — so a test fires the subscription rather
// than calling anything exported.
function requestRecent(path) {
  return Promise.resolve(runtime.listeners['file:open-recent-requested']({ data: path })).then(flush);
}

function requestSave() {
  return Promise.resolve(runtime.listeners['file:save-requested']()).then(flush);
}

function requestSaveAs() {
  return Promise.resolve(runtime.listeners['file:save-as-requested']()).then(flush);
}

function flush() {
  return new Promise((resolve) => setTimeout(resolve, 0));
}

function aiPanelPage() {
  document.body.innerHTML = '<header></header><div id="canvas-container"></div><div id="stats"></div>';
}

function configuredStatus() {
  return { configured: true, provider: 'openai', model: 'llama3.1', host: 'localhost:11434', tested_tier: false, api_key_sources: { anthropic: '', openai: '' } };
}

function notConfiguredStatus() {
  return { configured: false, provider: '', model: '', host: '', tested_tier: false, api_key_sources: { anthropic: '', openai: '' } };
}

const HOTEL_SOURCE = 'emod = 1\n\nmodel "Hotel" {\n}\n';

function hotelStore() {
  const sourceInput = document.createElement('textarea');
  sourceInput.value = HOTEL_SOURCE;

  return {
    dom: { sourceInput: sourceInput, svg: document.createElementNS('http://www.w3.org/2000/svg', 'svg') },
    currentFile: { name: 'hotel.emod', path: '/models/hotel.emod', content: HOTEL_SOURCE },
    interaction: { selectedNodeId: null },
    nodeById: new Map(),
    addedItemsForContexts: [],
    addedDiagnostics: [],
    addedMarks: [],
  };
}

async function mountWithStatus(status, store) {
  aiPanelPage();
  stub.answers.Status = JSON.stringify(status);
  await desktop.mountAIPanel(store || hotelStore());
}

function sendInstruction(text) {
  const field = document.querySelector('aside textarea');
  field.value = text;
  field.dispatchEvent(new Event('input', { bubbles: true }));
  [...document.querySelectorAll('aside button')].find((button) => button.textContent === 'Send').click();
}

function requestPanel() {
  return runtime.listeners['ai:panel-requested']();
}

function panelLines() {
  return [...document.querySelectorAll('aside h2, aside p')]
    .filter((line) => getComputedStyle(line).display !== 'none' && line.textContent !== '' && !line.closest('.ai-chat'))
    .map((line) => line.textContent);
}

function chatLines() {
  return [...document.querySelectorAll('aside .ai-chat p')].map((line) => line.textContent);
}

function isPanelOpen() {
  const shown = [...document.querySelectorAll('aside')].filter((panel) => getComputedStyle(panel).display !== 'none');

  return shown.length === 1;
}

function collectDeliveries() {
  const delivered = [];
  desktop.onFileOpened((opened) => delivered.push(opened));
  return delivered;
}

describe('readiness', () => {
  it('is ready immediately, because the core is linked in rather than fetched', async () => {
    expect(desktop.isReady).toBe(true);
    await expect(desktop.ready).resolves.toBeUndefined();
  });
});

describe('parse', () => {
  it('sends the source envelope the Go service expects', async () => {
    await desktop.parseEmod('emod = 1\n\nmodel "Billing" {\n}\n');

    expect(stub.calls).toEqual([['ParseEmod', JSON.stringify({ source: 'emod = 1\n\nmodel "Billing" {\n}\n' })]]);
  });

  it('sends the name of the file the source came from beside it', async () => {
    await desktop.parseEmod('emod = 1\n\nmodel "Billing" {\n}\n', 'billing.emod');

    expect(stub.calls.map(([name, request]) => [name, JSON.parse(request)]))
      .toEqual([['ParseEmod', { source: 'emod = 1\n\nmodel "Billing" {\n}\n', filename: 'billing.emod' }]]);
  });

  it('answers the decoded document rather than the raw string', async () => {
    stub.answers.ParseEmod = '{"diagnostics":[{"message":"x"}],"diagram":{"nodes":[1],"edges":[]}}';

    await expect(desktop.parseEmod('src')).resolves.toEqual({
      diagnostics: [{ message: 'x' }],
      diagram: { nodes: [1], edges: [] },
    });
  });
});

describe('export', () => {
  it('sends the diagram document itself, not a source envelope', async () => {
    await desktop.exportEmod({ model_name: 'Billing', nodes: [], edges: [] });

    expect(stub.calls[0][0]).toBe('ExportEmod');
    expect(JSON.parse(stub.calls[0][1])).toEqual({ model_name: 'Billing', nodes: [], edges: [] });
  });

  it('unwraps the emod text', async () => {
    await expect(desktop.exportEmod({})).resolves.toBe('emod = 1\n\nmodel "Billing" {\n}\n');
  });

  it('raises the error envelope rather than resolving with it', async () => {
    stub.answers.ExportEmod = '{"error":"importer: invalid diagram JSON"}';

    await expect(desktop.exportEmod({})).rejects.toThrow('importer: invalid diagram JSON');
  });
});

describe('applying a diagram edit', () => {
  it('sends the source, its file name and the diagram in the envelope the Go service expects', async () => {
    stub.answers.ApplyDiagram = '{"emod":"emod = 1\\n"}';
    const diagram = { model_name: 'Billing', nodes: [], edges: [] };

    await desktop.applyDiagram('emod = 1\n', 'billing.emod', diagram);

    expect(stub.calls.map(([name, request]) => [name, JSON.parse(request)]))
      .toEqual([['ApplyDiagram', { source: 'emod = 1\n', filename: 'billing.emod', diagram: diagram }]]);
  });

  it('answers the decoded document rather than the raw string', async () => {
    stub.answers.ApplyDiagram = '{"emod":"emod = 1\\n","diagnostics":[],"diagram":{"nodes":[],"edges":[]},"parsed":true,"reformatted":true,"dropped_comments":2}';

    await expect(desktop.applyDiagram('src', 'billing.emod', {})).resolves.toEqual({
      emod: 'emod = 1\n', diagnostics: [], diagram: { nodes: [], edges: [] }, parsed: true, reformatted: true, dropped_comments: 2,
    });
  });

  it('raises the error envelope rather than resolving with it', async () => {
    stub.answers.ApplyDiagram = '{"error":"the diagram edit cannot be applied: billing.emod does not parse"}';

    await expect(desktop.applyDiagram('src', 'billing.emod', {})).rejects.toThrow('the diagram edit cannot be applied: billing.emod does not parse');
  });
});

describe('tokenizing', () => {
  it('sends the source in the envelope the Go service expects', async () => {
    stub.answers.TokenizeEmod = '{"tokens":[]}';

    await desktop.tokenizeEmod('emod = 1\n');

    expect(stub.calls.map(([name, request]) => [name, JSON.parse(request)]))
      .toEqual([['TokenizeEmod', { source: 'emod = 1\n' }]]);
  });

  it('answers the decoded document rather than the raw string', async () => {
    stub.answers.TokenizeEmod = '{"tokens":[{"start":0,"end":4,"category":"variable.member"},{"start":7,"end":8,"category":"number"}]}';

    await expect(desktop.tokenizeEmod('emod = 1\n')).resolves.toEqual({
      tokens: [{ start: 0, end: 4, category: 'variable.member' }, { start: 7, end: 8, category: 'number' }],
    });
  });

  it('raises the error envelope rather than resolving with it', async () => {
    stub.answers.TokenizeEmod = '{"error":"missing source field"}';

    await expect(desktop.tokenizeEmod('')).rejects.toThrow('missing source field');
  });
});

describe('window title', () => {
  it('names the native window, which is the only title a desktop user can see', () => {
    desktop.setWindowTitle('hotel.emod — Emod Diagram Viewer');

    expect(runtime.calls).toEqual([['Window.SetTitle', 'hotel.emod — Emod Diagram Viewer']]);
  });
});

// The window carries one title and two facts reach it separately, so the name
// and the marker are held here and the title is composed from both — on the
// platforms whose only convention for unsaved work is the title.
describe('the unsaved-edits marker', () => {
  const titles = () => runtime.calls
    .filter((call) => call[0] === 'Window.SetTitle')
    .map((call) => call[1]);

  const told = () => stub.calls
    .filter((call) => call[0] === 'SetModified')
    .map((call) => call[1]);

  it('tells the shell every answer, so it knows whether closing would discard work', async () => {
    desktop.setWindowModified(true);
    await desktop.setWindowModified(false);

    expect(told()).toEqual([true, false]);
  });

  it('asks the shell nothing for an answer that has not moved', async () => {
    await desktop.setWindowModified(true);

    await desktop.setWindowModified(true);
    await desktop.setWindowModified(true);

    expect(told()).toEqual([true]);
  });

  it('puts a star ahead of the name while there are unsaved edits, and takes it away again', () => {
    desktop.setWindowTitle('hotel.emod — Emod Diagram Viewer');

    desktop.setWindowModified(true);
    desktop.setWindowModified(false);

    expect(titles()).toEqual([
      'hotel.emod — Emod Diagram Viewer',
      '* hotel.emod — Emod Diagram Viewer',
      'hotel.emod — Emod Diagram Viewer',
    ]);
  });

  it('keeps the star when the window is renamed while it is marked', () => {
    desktop.setWindowTitle('hotel.emod — Emod Diagram Viewer');
    desktop.setWindowModified(true);

    desktop.setWindowTitle('billing.emod — Emod Diagram Viewer');

    expect(titles().pop()).toBe('* billing.emod — Emod Diagram Viewer');
  });

  // A window this module has never named still carries whatever the shell
  // called it, and a lone marker in place of that is the only name destroyed.
  it('leaves the shell\'s own title alone until the window has a name', async () => {
    await desktop.setWindowModified(true);

    expect(titles()).toEqual([]);
    expect(told()).toEqual([true]);
  });

  // Two calls in flight at once are served a goroutine each and land in
  // whichever order they finish, and the loser is permanent: the check that
  // skips an unchanged answer then reads the shell as already holding what it
  // does not, so every later repair is swallowed and the close guard goes quiet.
  it('never lets an older answer land on the shell after a newer one', async () => {
    let releaseFirst;
    stub.answers.SetModified = new Promise((resolve) => { releaseFirst = resolve; });

    const first = desktop.setWindowModified(true);
    // The dispatch is a turn away, so the gate has to still be in the bag when
    // it happens or the call it was meant to hold open sails straight through.
    await flush();
    stub.answers.SetModified = undefined;
    const second = desktop.setWindowModified(false);
    // A second call the queue does not hold back lands right here, ahead of the
    // first; one it does hold back cannot be sent until the first has landed.
    await flush();
    releaseFirst();
    await Promise.all([first, second]);

    // Sent in this order either way; the question is which one the shell is
    // left holding, and that is the order they arrive in.
    expect(stub.landed).toEqual([true, false]);
  });

  // A fresh page has told the shell nothing, and the shell may still be holding
  // what the page before it said — so the first answer always goes.
  it('sends the first answer a freshly loaded page gives, unchanged though it looks', async () => {
    // A reload is a fresh module registry, so the bindings it reaches are fresh
    // too and have to be imported alongside it to be observed. Sequentially:
    // two dynamic imports in flight at once resolve against different copies.
    vi.resetModules();
    const reloadedStub = await import('./bindings-stub.js');
    const reloadedPage = await import('../desktop/platform.desktop.js');

    await reloadedPage.setWindowModified(false);

    expect(reloadedStub.calls.filter((call) => call[0] === 'SetModified'))
      .toEqual([['SetModified', false]]);
  });

  // Three audit rounds each found a way for this record and the shell's to
  // diverge, so the invariant is asserted over sequences rather than over the
  // one interleaving a hand-written case happens to pick: whatever the page
  // says and however long each call takes, the last thing the shell is left
  // holding is the last thing the page said.
  it('leaves the shell holding the page\'s last answer, whatever order the calls take', async () => {
    // What the shell holds after the reset above, so a run whose answers are
    // all the value it already holds — which correctly sends nothing — still
    // has something to be judged against.
    stub.landed.length = 0;
    stub.landed.push(false);

    for (let run = 0; run < 40; run++) {
      const answers = [];
      for (let i = 0; i < 5; i++) {
        answers.push(Math.random() < 0.5);
      }

      const sent = answers.map((answer) => {
        // Each call is held open for its own length, so a later one can finish
        // its transport before an earlier one.
        stub.answers.SetModified = new Promise((resolve) => {
          setTimeout(resolve, Math.floor(Math.random() * 3));
        });

        return desktop.setWindowModified(answer);
      });
      await Promise.all(sent);

      expect(stub.landed[stub.landed.length - 1]).toBe(answers[answers.length - 1]);
    }
    stub.answers.SetModified = undefined;
  });

  // The shell reads its own copy to decide whether closing would discard work,
  // so a call it never heard must be retried — including when the answer has
  // not moved since, which is the case the de-duplication above would swallow.
  it('tells the shell the same answer again after a call it did not hear', async () => {
    stub.answers.SetModified = new Error('the shell did not answer');
    await desktop.setWindowModified(true);

    stub.answers.SetModified = undefined;
    await desktop.setWindowModified(true);

    expect(told()).toEqual([true, true]);
  });

  // The viewer states the answer on every keystroke, so a window renamed once
  // per character is what leaving this out costs.
  it('leaves the window alone for an answer that has not moved', () => {
    desktop.setWindowTitle('hotel.emod — Emod Diagram Viewer');
    desktop.setWindowModified(true);
    const settled = titles().length;

    desktop.setWindowModified(true);
    desktop.setWindowModified(true);

    expect(titles().length).toBe(settled);
  });

  // macOS marks an edited document with a dot in the close button, which the
  // shell puts there itself, so a star in the title would say it twice.
  describe('on macOS', () => {
    beforeEach(() => { runtime.answers.IsMac = true; });

    it('leaves the title to the name alone, and still tells the shell', async () => {
      desktop.setWindowTitle('hotel.emod — Emod Diagram Viewer');

      await desktop.setWindowModified(true);

      expect(titles()).toEqual(['hotel.emod — Emod Diagram Viewer']);
      expect(told()).toEqual([true]);
    });

    it('names a window renamed while it holds unsaved work without a star', () => {
      desktop.setWindowTitle('hotel.emod — Emod Diagram Viewer');
      desktop.setWindowModified(true);

      desktop.setWindowTitle('billing.emod — Emod Diagram Viewer');

      expect(titles().pop()).toBe('billing.emod — Emod Diagram Viewer');
    });
  });
});

describe('opening a file', () => {
  it('shows the picker filtered to the two extensions a model comes in', async () => {
    await requestOpen();

    expect(runtime.calls).toEqual([['Dialogs.OpenFile', {
      Title: 'Open model',
      CanChooseFiles: true,
      CanChooseDirectories: false,
      Filters: [{ DisplayName: 'emod models', Pattern: '*.emod;*.json' }],
    }]]);
  });

  it('reads what was chosen and delivers its name, path and contents', async () => {
    const delivered = collectDeliveries();
    runtime.answers.OpenFile = '/models/billing.emod';
    stub.answers.Read = '{"name":"billing.emod","path":"/models/billing.emod","content":"emod = 1\\n\\nmodel \\"Billing\\" {\\n}\\n"}';

    await requestOpen();

    expect(stub.calls).toEqual([['Read', '/models/billing.emod']]);
    expect(delivered).toEqual([{
      name: 'billing.emod',
      path: '/models/billing.emod',
      content: 'emod = 1\n\nmodel "Billing" {\n}\n',
    }]);
  });

  it('delivers nothing at all when the picker is cancelled', async () => {
    const delivered = collectDeliveries();
    runtime.answers.OpenFile = '';

    await requestOpen();

    expect(delivered).toEqual([]);
    expect(stub.calls).toEqual([]);
  });

  it('delivers the reason when the service could not read the chosen file', async () => {
    const delivered = collectDeliveries();
    runtime.answers.OpenFile = '/models/gone.emod';
    stub.answers.Read = '{"error":"reading /models/gone.emod: no such file or directory"}';

    await requestOpen();

    expect(delivered).toEqual([{ error: 'reading /models/gone.emod: no such file or directory' }]);
  });

  it('delivers the reason when the picker itself fails', async () => {
    const delivered = collectDeliveries();
    runtime.answers.OpenFile = new Error('Dialog.OpenFile failed, error getting selection');

    await requestOpen();

    expect(delivered).toEqual([{ error: 'Dialog.OpenFile failed, error getting selection' }]);
  });

  it('delivers only what the newest request chose, whichever read resolves last', async () => {
    const delivered = collectDeliveries();
    const answers = {
      '/models/first.emod': '{"name":"first.emod","path":"/models/first.emod","content":"first"}',
      '/models/second.emod': '{"name":"second.emod","path":"/models/second.emod","content":"second"}',
    };
    const pending = [];
    stub.answers.Read = null;
    const realRead = stub.FileService.Read;
    stub.FileService.Read = (path) => new Promise((resolve) => pending.push(() => resolve(answers[path])));

    runtime.answers.OpenFile = '/models/first.emod';
    const first = runtime.listeners['file:open-requested']();
    await flush();
    runtime.answers.OpenFile = '/models/second.emod';
    const second = runtime.listeners['file:open-requested']();
    await flush();

    // The first read finishes last, which is the ordering the counter exists for.
    pending[1]();
    pending[0]();
    await Promise.all([first, second]);
    await flush();
    stub.FileService.Read = realRead;

    expect(delivered.map((d) => d.name)).toEqual(['second.emod']);
  });

  it('never re-enters the viewer with the viewer\'s own error dressed up as a file failure', async () => {
    const thrown = [];
    desktop.onFileOpened((opened) => {
      thrown.push(opened);
      throw new Error('a bug inside the viewer');
    });
    runtime.answers.OpenFile = '/models/billing.emod';

    await expect(requestOpen()).rejects.toThrow('a bug inside the viewer');

    expect(thrown).toHaveLength(1);
    expect(thrown[0].error).toBeUndefined();
  });

  it('discards a request that arrives before the viewer has registered, rather than throwing', async () => {
    runtime.answers.OpenFile = '/models/billing.emod';

    // The listener's own answer, not the helper's: a helper ending in flush
    // resolves undefined whatever the listener returned.
    await expect(Promise.resolve(runtime.listeners['file:open-requested']())).resolves.toBeUndefined();
    await flush();
  });
});

// A drop is resolved by the shell, not by the page: the platform's own drag
// destination consumes the drag, and what comes back is the real location of
// each file — which is the whole reason a dropped model can be saved back to
// where it came from. The shell emits them, so a test fires the subscription
// the shell fires rather than calling anything exported.
describe('files dropped on the window', () => {
  function collectDrops() {
    const dropped = [];
    desktop.onFilesDropped((files) => { dropped.push(files); return Promise.resolve(); });
    return dropped;
  }

  function dropPaths(...paths) {
    return Promise.resolve(
      runtime.listeners['file:dropped']({ name: 'file:dropped', data: paths }),
    ).then(flush);
  }

  it('names each dropped file by the last part of its path, in the order they arrived', async () => {
    const dropped = collectDrops();

    await dropPaths('/models/hotel.emod', '/notes/shopping.txt', 'C:\\models\\diagram.json');

    expect(dropped).toHaveLength(1);
    expect(dropped[0].map((file) => file.name))
      .toEqual(['hotel.emod', 'shopping.txt', 'diagram.json']);
  });

  // Naming a file and reading it are separate so the viewer can refuse a drop by
  // name without the shell going to disk for a file it will not open.
  it('reads nothing until a dropped file is asked for its contents', async () => {
    collectDrops();

    await dropPaths('/models/hotel.emod');

    expect(stub.calls).toEqual([]);
  });

  it('answers the name, path and contents the service read back', async () => {
    const dropped = collectDrops();
    stub.answers.Read = '{"name":"hotel.emod","path":"/models/hotel.emod","content":"emod = 1\\n\\nmodel \\"Hotel\\" {\\n}\\n"}';

    await dropPaths('/models/hotel.emod');

    await expect(dropped[0][0].read()).resolves.toEqual({
      name: 'hotel.emod',
      path: '/models/hotel.emod',
      content: 'emod = 1\n\nmodel "Hotel" {\n}\n',
    });
    expect(stub.calls).toEqual([['Read', '/models/hotel.emod']]);
  });

  it('answers the reason the service gave for a file it could not read', async () => {
    const dropped = collectDrops();
    stub.answers.Read = '{"error":"reading /models/hotel.emod: permission denied"}';

    await dropPaths('/models/hotel.emod');

    await expect(dropped[0][0].read())
      .resolves.toEqual({ error: 'reading /models/hotel.emod: permission denied' });
  });

  // The viewer opens whatever a read answers without catching, because a reason
  // is one of the answers — so a binding that fails has to arrive as one too.
  it('answers a reason rather than rejecting when the read itself fails', async () => {
    const dropped = collectDrops();
    const realRead = stub.FileService.Read;
    stub.FileService.Read = () => Promise.reject(new Error('binding call failed'));

    try {
      await dropPaths('/models/hotel.emod');

      await expect(dropped[0][0].read()).resolves.toEqual({ error: 'binding call failed' });
    } finally {
      stub.FileService.Read = realRead;
    }
  });

  it('delivers nothing when the drop resolved to no path at all', async () => {
    const dropped = collectDrops();

    await dropPaths();

    expect(dropped).toEqual([]);
  });

  // The shell answers nil when it resolved no file, which reaches the page as
  // null rather than as an empty list.
  it('delivers nothing when the shell answers no paths at all', async () => {
    const dropped = collectDrops();

    await Promise.resolve(
      runtime.listeners['file:dropped']({ name: 'file:dropped', data: null }),
    ).then(flush);

    expect(dropped).toEqual([]);
  });

  // An Open resolves a picker and a read before it can deliver; a drop delivers the
  // moment the shell names the paths. Numbered apart, the Open requested first lands
  // on top of the drop made after it — the model on screen, and the path a following
  // Save writes to, decided by which read finished rather than what the user did last.
  it('drops an Open whose read outlives a drop made after it', async () => {
    const opened = [];
    const dropped = [];
    desktop.onFileOpened((file) => opened.push(file));
    desktop.onFilesDropped((files) => { dropped.push(files); return Promise.resolve(); });

    let releaseRead;
    const realRead = stub.FileService.Read;
    stub.FileService.Read = () => new Promise((resolve) => {
      releaseRead = () => resolve('{"name":"chosen.emod","path":"/models/chosen.emod","content":"emod = 1\\n"}');
    });
    runtime.answers.OpenFile = '/models/chosen.emod';

    try {
      const open = runtime.listeners['file:open-requested']();
      await flush();
      await dropPaths('/models/hotel.emod');
      releaseRead();
      await open;
      await flush();
    } finally {
      stub.FileService.Read = realRead;
    }

    expect(dropped).toHaveLength(1);
    expect(opened).toEqual([]);
  });

  // The listener's own answer, not the helper's: dropPaths ends in `.then(flush)`, which
  // resolves undefined whatever the listener returned, so asserting on it proves nothing.
  it('discards a drop that arrives before the viewer has registered, rather than throwing', () => {
    expect(runtime.listeners['file:dropped'](
      { name: 'file:dropped', data: ['/models/hotel.emod'] },
    )).toBeUndefined();
  });
});

describe('saving a file', () => {
  it('writes straight to the path it was given, showing no dialog', async () => {
    const saved = await desktop.saveFile('billing.emod', 'emod = 1\n', '/models/billing.emod');

    expect(stub.calls).toEqual([['Write', '/models/billing.emod', 'emod = 1\n']]);
    expect(runtime.calls).toEqual([]);
    expect(saved).toEqual({ name: 'billing.emod', path: '/models/billing.emod' });
  });

  it('answers the path the service resolved, not the one it was handed', async () => {
    stub.answers.Write = '{"name":"billing.emod","path":"/models/billing.emod"}';

    const saved = await desktop.saveFile('billing.emod', 'emod = 1\n', 'billing.emod');

    expect(saved.path).toBe('/models/billing.emod');
  });

  it('shows the save dialog when it is given no path, offering the suggested name', async () => {
    runtime.answers.SaveFile = '/models/hotel.emod';
    stub.answers.Write = '{"name":"hotel.emod","path":"/models/hotel.emod"}';

    await desktop.saveFile('hotel.emod', 'emod = 1\n', '');

    expect(runtime.calls).toEqual([['Dialogs.SaveFile', {
      Title: 'Save model',
      Filename: 'hotel.emod',
      CanCreateDirectories: true,
      Filters: [{ DisplayName: 'emod models', Pattern: '*.emod;*.json' }],
    }]]);
  });

  it('writes to what the dialog chose, and answers that file', async () => {
    runtime.answers.SaveFile = '/models/hotel.emod';
    stub.answers.Write = '{"name":"hotel.emod","path":"/models/hotel.emod"}';

    const saved = await desktop.saveFile('hotel.emod', 'emod = 1\n', '');

    expect(stub.calls).toEqual([['Write', '/models/hotel.emod', 'emod = 1\n']]);
    expect(saved).toEqual({ name: 'hotel.emod', path: '/models/hotel.emod' });
  });

  it('writes nothing and answers no file when the dialog is cancelled', async () => {
    runtime.answers.SaveFile = '';

    const saved = await desktop.saveFile('hotel.emod', 'emod = 1\n', '');

    expect(stub.calls).toEqual([]);
    expect(saved).toBeNull();
  });

  it('raises the reason the service gave, rather than a wording of its own', async () => {
    stub.answers.Write = '{"error":"writing /models/billing.emod: permission denied"}';

    await expect(desktop.saveFile('billing.emod', 'emod = 1\n', '/models/billing.emod'))
      .rejects.toThrow('writing /models/billing.emod: permission denied');
  });

  it('raises the reason the dialog itself failed with', async () => {
    runtime.answers.SaveFile = new Error('Dialog.SaveFile failed, error getting selection');

    await expect(desktop.saveFile('hotel.emod', 'emod = 1\n', ''))
      .rejects.toThrow('Dialog.SaveFile failed, error getting selection');
  });
});

describe('the shell asking for a save', () => {
  function collectRequests() {
    const asked = [];
    desktop.onSaveRequested((options) => { asked.push(options); });
    return asked;
  }

  it('passes on a Save as a request to reuse the open file', async () => {
    const asked = collectRequests();

    await requestSave();

    expect(asked).toEqual([{ chooseLocation: false }]);
  });

  it('passes on a Save As as a request to choose a location', async () => {
    const asked = collectRequests();

    await requestSaveAs();

    expect(asked).toEqual([{ chooseLocation: true }]);
  });

  // The listener's own return value, not the helper's tail: requestSave ends in
  // .then(flush), which resolves undefined whatever the listener did.
  it('discards a request that arrives before the viewer has registered, rather than throwing', async () => {
    expect(runtime.listeners['file:save-requested']()).toBeUndefined();
    expect(runtime.listeners['file:save-as-requested']()).toBeUndefined();
  });

  it('hands back what the viewer\'s save produced rather than swallowing it', async () => {
    desktop.onSaveRequested(() => Promise.reject(new Error('a bug inside the viewer')));

    await expect(Promise.resolve(runtime.listeners['file:save-requested']()))
      .rejects.toThrow('a bug inside the viewer');
  });
});

// Anything but the three the viewer knows has to answer cancel: an outcome the
// user did not choose either writes their file or throws their edits away, and
// both are past undoing from inside the app.
describe('asking what to do about unsaved edits', () => {
  const question = () => runtime.calls.find((call) => call[0] === 'Dialogs.Question')[1];

  // Which button the Return key presses is the whole of what a default means,
  // so a default on Discard would throw the edits away on a keystroke meant to
  // keep them.
  it('offers the three choices, with save the default and cancel the way out', async () => {
    await desktop.resolveUnsavedEdits();

    expect(question().Buttons).toEqual([
      { Label: 'Save', IsDefault: true },
      { Label: 'Discard' },
      { Label: 'Cancel', IsCancel: true },
    ]);
  });

  it('answers save when Save was pressed', async () => {
    runtime.answers.Question = 'Save';

    await expect(desktop.resolveUnsavedEdits()).resolves.toBe('save');
  });

  it('answers discard when Discard was pressed', async () => {
    runtime.answers.Question = 'Discard';

    await expect(desktop.resolveUnsavedEdits()).resolves.toBe('discard');
  });

  it('answers cancel when Cancel was pressed', async () => {
    runtime.answers.Question = 'Cancel';

    await expect(desktop.resolveUnsavedEdits()).resolves.toBe('cancel');
  });

  it('answers cancel for a dialog dismissed without a choice', async () => {
    runtime.answers.Question = '';

    await expect(desktop.resolveUnsavedEdits()).resolves.toBe('cancel');
  });

  it('answers cancel for a label it does not recognise', async () => {
    runtime.answers.Question = "Don't Save";

    await expect(desktop.resolveUnsavedEdits()).resolves.toBe('cancel');
  });

  it('answers cancel when the dialog itself fails', async () => {
    runtime.answers.Question = new Error('no window to attach to');

    await expect(desktop.resolveUnsavedEdits()).resolves.toBe('cancel');
  });
});

describe('asking which version to keep after a change on disk', () => {
  it('names the file and offers the two choices, with keeping this version the default and the way out', async () => {
    runtime.answers.Question = 'Keep My Version';

    await desktop.resolveExternalChange('billing.emod');

    expect(runtime.calls).toEqual([['Dialogs.Question', {
      Title: 'billing.emod changed on disk',
      Message: 'Another program changed billing.emod while this window holds edits that are not saved.',
      Buttons: [
        { Label: 'Keep My Version', IsDefault: true, IsCancel: true },
        { Label: 'Reload from Disk' },
      ],
    }]]);
  });

  it('answers keep when Keep My Version was pressed', async () => {
    runtime.answers.Question = 'Keep My Version';

    await expect(desktop.resolveExternalChange('billing.emod')).resolves.toBe('keep');
  });

  it('answers reload when Reload from Disk was pressed', async () => {
    runtime.answers.Question = 'Reload from Disk';

    await expect(desktop.resolveExternalChange('billing.emod')).resolves.toBe('reload');
  });

  it('answers keep for a dialog dismissed without a choice', async () => {
    runtime.answers.Question = '';

    await expect(desktop.resolveExternalChange('billing.emod')).resolves.toBe('keep');
  });

  it('answers keep for a label it does not recognise', async () => {
    runtime.answers.Question = 'OK';

    await expect(desktop.resolveExternalChange('billing.emod')).resolves.toBe('keep');
  });

  it('answers keep when the dialog itself fails', async () => {
    runtime.answers.Question = new Error('no window to attach the dialog to');

    await expect(desktop.resolveExternalChange('billing.emod')).resolves.toBe('keep');
  });
});

// The shell refuses a close or a quit while it holds unsaved work and asks
// here instead. What to do about the edits is the viewer's decision, so this
// module only carries the request over and acts on the answer.
describe('the shell asking to close or quit', () => {
  const leaving = () => runtime.calls
    .filter((call) => call[0] === 'Window.Close' || call[0] === 'Application.Quit')
    .map((call) => call[0]);

  const cleared = () => stub.calls.filter((call) => call[0] === 'SetModified' && call[1] === false);

  function requestClose() {
    return Promise.resolve(runtime.listeners['window:close-requested']()).then(flush);
  }

  function requestQuit() {
    return Promise.resolve(runtime.listeners['app:quit-requested']()).then(flush);
  }

  function viewerAnswers(answer) {
    const asked = [];
    desktop.onLeaveRequested(() => { asked.push(true); return Promise.resolve(answer); });
    return asked;
  }

  beforeEach(async () => {
    await desktop.setWindowModified(true);
    stub.calls.length = 0;
    runtime.calls.length = 0;
  });

  it('asks the viewer rather than deciding what to do about the edits itself', async () => {
    const asked = viewerAnswers(false);

    await requestClose();

    expect(asked).toEqual([true]);
    expect(runtime.calls.filter((call) => call[0] === 'Dialogs.Question')).toEqual([]);
  });

  it('leaves the window open and tells the shell nothing when the viewer says no', async () => {
    viewerAnswers(false);

    await requestClose();

    expect(leaving()).toEqual([]);
    expect(stub.calls).toEqual([]);
  });

  it('closes when the viewer says it may', async () => {
    viewerAnswers(true);

    await requestClose();

    expect(leaving()).toEqual(['Window.Close']);
    expect(cleared()).toHaveLength(1);
  });

  it('quits when the viewer says it may', async () => {
    viewerAnswers(true);

    await requestQuit();

    expect(leaving()).toEqual(['Application.Quit']);
    expect(cleared()).toHaveLength(1);
  });

  // The shell refused on the state it holds, so a close asked for before that
  // state has actually reached it is refused again and the window never goes.
  // Asking in the right order is not enough — the answer has to have landed.
  it('waits for the shell to have heard there is nothing unsaved before asking it to close', async () => {
    viewerAnswers(true);
    let hearIt;
    stub.answers.SetModified = new Promise((resolve) => { hearIt = resolve; });

    const closing = requestClose();
    await flush();
    expect(cleared()).toHaveLength(1);
    expect(leaving()).toEqual([]);

    hearIt();
    await closing;

    expect(leaving()).toEqual(['Window.Close']);
  });

  // A shell that never heard it still refuses, so asking would achieve nothing.
  it('leaves the window open when the shell could not be told', async () => {
    viewerAnswers(true);
    stub.answers.SetModified = new Error('the shell did not answer');

    await requestClose();

    expect(leaving()).toEqual([]);
  });

  // The window still holds the work, so it must still say so — clearing the
  // marker for a leave that never happened leaves the title lying about it.
  it('keeps saying there is unsaved work when the leave it cleared for did not happen', async () => {
    desktop.setWindowTitle('hotel.emod — Emod Diagram Viewer');
    await desktop.setWindowModified(true);
    runtime.calls.length = 0;
    viewerAnswers(true);
    stub.answers.SetModified = new Error('the shell did not answer');

    await requestClose();

    expect(runtime.calls.filter((call) => call[0] === 'Window.SetTitle')).toEqual([]);
  });

  // This module's record of what the shell holds is the page's and is reloaded
  // with it; the shell's is the process's and is not. After a reload the two
  // disagree, and a leave that trusts the record never tells the shell at all —
  // so the veto fires, is answered, and fires again with nothing able to move.
  it('tells the shell even when its own record says it already knows', async () => {
    // What a page holds once it has told the shell there is nothing unsaved —
    // which after a reload is not what the shell itself is holding.
    await desktop.setWindowModified(false);
    stub.calls.length = 0;
    viewerAnswers(true);

    await requestClose();

    expect(cleared()).toHaveLength(1);
    expect(leaving()).toEqual(['Window.Close']);
  });

  // Nobody can answer, and going anyway would discard the work the shell
  // refused to leave over.
  it('leaves the window open when no viewer has registered to answer', async () => {
    desktop.onLeaveRequested(null);

    await requestClose();

    expect(leaving()).toEqual([]);
  });
});

// An entry chosen from File ▸ Open Recent has to open exactly as one chosen in
// the dialog does — the same document, the same delivery, the same gesture
// numbering — with the read going through the list's own service, which is the
// only side that knows to forget a file that has gone.
describe('opening a recent entry', () => {
  it('reads the entry through the list\'s service and delivers its name, path and contents', async () => {
    const delivered = collectDeliveries();
    stub.answers.Open = '{"name":"billing.emod","path":"/models/billing.emod","content":"emod = 1\\n\\nmodel \\"Billing\\" {\\n}\\n"}';

    await requestRecent('/models/billing.emod');

    expect(stub.calls).toEqual([['Open', '/models/billing.emod']]);
    expect(runtime.calls).toEqual([]);
    expect(delivered).toEqual([{
      name: 'billing.emod',
      path: '/models/billing.emod',
      content: 'emod = 1\n\nmodel "Billing" {\n}\n',
    }]);
  });

  it('delivers the reason the service gave for an entry whose file has gone', async () => {
    const delivered = collectDeliveries();
    stub.answers.Open = '{"error":"gone.emod is no longer at /models/gone.emod; it has been removed from the recent files"}';

    await requestRecent('/models/gone.emod');

    expect(delivered).toEqual([{ error: 'gone.emod is no longer at /models/gone.emod; it has been removed from the recent files' }]);
  });

  it('delivers the reason when the service call itself fails', async () => {
    const delivered = collectDeliveries();
    stub.answers.Open = new Error('the shell did not answer');

    await requestRecent('/models/billing.emod');

    expect(delivered).toEqual([{ error: 'the shell did not answer' }]);
  });

  it('drops an Open whose read outlives a recent entry chosen after it', async () => {
    const delivered = collectDeliveries();
    const pending = [];
    const realRead = stub.FileService.Read;
    stub.FileService.Read = () => new Promise((resolve) => {
      pending.push(() => resolve('{"name":"chosen.emod","path":"/models/chosen.emod","content":"chosen"}'));
    });
    stub.answers.Open = '{"name":"recent.emod","path":"/models/recent.emod","content":"recent"}';

    try {
      runtime.answers.OpenFile = '/models/chosen.emod';
      const open = runtime.listeners['file:open-requested']();
      await flush();
      await requestRecent('/models/recent.emod');

      // The dialog's read finishes last, which is the ordering the counter exists for.
      pending[0]();
      await open;
      await flush();
    } finally {
      stub.FileService.Read = realRead;
    }

    expect(delivered.map((d) => d.name)).toEqual(['recent.emod']);
  });

  it('drops a recent entry whose read outlives an Open made after it', async () => {
    const delivered = collectDeliveries();
    let releaseRecent;
    stub.answers.Open = new Promise((resolve) => { releaseRecent = resolve; });
    runtime.answers.OpenFile = '/models/chosen.emod';
    stub.answers.Read = '{"name":"chosen.emod","path":"/models/chosen.emod","content":"chosen"}';

    const recent = runtime.listeners['file:open-recent-requested']({ data: '/models/recent.emod' });
    await flush();
    await requestOpen();

    releaseRecent('{"name":"recent.emod","path":"/models/recent.emod","content":"recent"}');
    await recent;
    await flush();

    expect(delivered.map((d) => d.name)).toEqual(['chosen.emod']);
  });

  it('never re-enters the viewer with the viewer\'s own error dressed up as a file failure', async () => {
    const thrown = [];
    desktop.onFileOpened((opened) => {
      thrown.push(opened);
      throw new Error('a bug inside the viewer');
    });

    await expect(requestRecent('/models/billing.emod')).rejects.toThrow('a bug inside the viewer');

    expect(thrown).toHaveLength(1);
    expect(thrown[0].error).toBeUndefined();
  });

  it('discards a request that arrives before the viewer has registered, rather than throwing', async () => {
    // The listener's own answer, not the helper's: a helper ending in flush
    // resolves undefined whatever the listener returned.
    await expect(Promise.resolve(runtime.listeners['file:open-recent-requested']({ data: '/models/billing.emod' })))
      .resolves.toBeUndefined();
    await flush();
  });
});

// The shell keeps the list of what has been opened, and the page keeps no
// record of what it has told the shell — so every file the viewer says it
// opened is sent, in the order the viewer said so.
describe('remembering an opened file', () => {
  it('sends the file\'s path to the shell\'s list', async () => {
    await desktop.rememberOpenedFile('/models/billing.emod');

    expect(stub.calls).toEqual([['Record', '/models/billing.emod']]);
  });

  it('sends the same file again when told again, keeping no record of its own', async () => {
    await desktop.rememberOpenedFile('/models/billing.emod');
    await desktop.rememberOpenedFile('/models/billing.emod');

    expect(stub.recorded).toEqual(['/models/billing.emod', '/models/billing.emod']);
  });

  it('never lets a file remembered earlier land on the shell after one remembered later', async () => {
    let releaseFirst;
    stub.answers.Record = new Promise((resolve) => { releaseFirst = resolve; });

    const first = desktop.rememberOpenedFile('/models/first.emod');
    // The dispatch is a turn away, so the gate has to still be in the bag when
    // it happens or the call it was meant to hold open sails straight through.
    await flush();
    stub.answers.Record = undefined;
    const second = desktop.rememberOpenedFile('/models/second.emod');
    // A second call the queue does not hold back lands right here, ahead of the
    // first; one it does hold back cannot be sent until the first has landed.
    await flush();
    releaseFirst();
    await Promise.all([first, second]);

    expect(stub.recorded).toEqual(['/models/first.emod', '/models/second.emod']);
  });

  it('raises the shell\'s refusal to the caller, and still sends the file after it', async () => {
    stub.answers.Record = new Error('writing recent-files.json: permission denied');

    await expect(desktop.rememberOpenedFile('/models/first.emod'))
      .rejects.toThrow('writing recent-files.json: permission denied');

    stub.answers.Record = undefined;
    await desktop.rememberOpenedFile('/models/second.emod');

    expect(stub.recorded).toEqual(['/models/second.emod']);
  });
});

// The shell's watch outlives the page, and the page keeps no record of what it
// has asked the shell to watch — so every request is sent, in the order the
// viewer made them.
describe('watching the open file', () => {
  it('asks the shell to watch the path it is given', async () => {
    await desktop.watchOpenFile('/models/billing.emod');

    expect(stub.calls).toEqual([['Watch', '/models/billing.emod']]);
  });

  it('asks the shell to stop watching when it is given no path', async () => {
    await desktop.watchOpenFile('');

    expect(stub.calls).toEqual([['Stop']]);
  });

  it('sends the same request again when asked again, keeping no record of its own', async () => {
    await desktop.watchOpenFile('/models/billing.emod');
    await desktop.watchOpenFile('/models/billing.emod');

    expect(stub.watched).toEqual(['/models/billing.emod', '/models/billing.emod']);
  });

  it('never lets an earlier request land on the shell after a later one', async () => {
    let releaseFirst;
    stub.answers.Watch = new Promise((resolve) => { releaseFirst = resolve; });

    const first = desktop.watchOpenFile('/models/first.emod');
    await flush();
    stub.answers.Watch = undefined;
    const second = desktop.watchOpenFile('');
    await flush();
    releaseFirst();
    await Promise.all([first, second]);

    expect(stub.watched).toEqual(['/models/first.emod', '']);
  });

  it('raises the shell\'s refusal to the caller, and still sends the request after it', async () => {
    stub.answers.Watch = new Error('the shell is not running');

    await expect(desktop.watchOpenFile('/models/first.emod')).rejects.toThrow('the shell is not running');

    stub.answers.Watch = undefined;
    await desktop.watchOpenFile('/models/second.emod');

    expect(stub.watched).toEqual(['/models/second.emod']);
  });
});

// The shell's watch reports what it found at the open file's path by emitting
// one of two events, so a test fires the subscription the way the shell does.
describe('a change on disk to the open file', () => {
  function reportFromShell(event, path) {
    return Promise.resolve(runtime.listeners[event]({ data: path })).then(flush);
  }

  function collectChanges() {
    const changes = [];
    desktop.onOpenFileChanged((change) => changes.push(change));
    return changes;
  }

  it('hands the viewer a change with the path the shell named, reading nothing yet', async () => {
    const changes = collectChanges();

    await reportFromShell('file:changed-on-disk', '/models/billing.emod');

    expect(changes.map(({ path, missing }) => ({ path, missing }))).toEqual([{ path: '/models/billing.emod', missing: false }]);
    expect(stub.calls).toEqual([]);
  });

  it('reads the file through the service every open uses, when the viewer asks', async () => {
    const changes = collectChanges();
    stub.answers.Read = '{"name":"billing.emod","path":"/models/billing.emod","content":"emod = 2\\n"}';
    await reportFromShell('file:changed-on-disk', '/models/billing.emod');

    const opened = await changes[0].read();

    expect(stub.calls).toEqual([['Read', '/models/billing.emod']]);
    expect(opened).toEqual({ name: 'billing.emod', path: '/models/billing.emod', content: 'emod = 2\n' });
  });

  it('answers the reason the service gave for a file it could not read', async () => {
    const changes = collectChanges();
    stub.answers.Read = '{"error":"reading /models/billing.emod: not valid UTF-8"}';
    await reportFromShell('file:changed-on-disk', '/models/billing.emod');

    await expect(changes[0].read()).resolves.toEqual({ error: 'reading /models/billing.emod: not valid UTF-8' });
  });

  it('answers a reason rather than rejecting when the read itself fails', async () => {
    const changes = collectChanges();
    const realRead = stub.FileService.Read;
    stub.FileService.Read = () => Promise.reject(new Error('the binding is gone'));
    try {
      await reportFromShell('file:changed-on-disk', '/models/billing.emod');

      await expect(changes[0].read()).resolves.toEqual({ error: 'the binding is gone' });
    } finally {
      stub.FileService.Read = realRead;
    }
  });

  it('hands the viewer a missing file with the path the shell named, and nothing to read', async () => {
    const changes = collectChanges();

    await reportFromShell('file:missing-from-disk', '/models/billing.emod');

    expect(changes).toEqual([{ path: '/models/billing.emod', missing: true }]);
  });

  it('discards a report that arrives before the viewer has registered, rather than throwing', async () => {
    await expect(Promise.resolve(runtime.listeners['file:changed-on-disk']({ data: '/models/billing.emod' })))
      .resolves.toBeUndefined();
    await expect(Promise.resolve(runtime.listeners['file:missing-from-disk']({ data: '/models/billing.emod' })))
      .resolves.toBeUndefined();
    await flush();

    expect(stub.calls).toEqual([]);
  });

  it('claims no gesture number, so an Open still being read is still delivered', async () => {
    const delivered = collectDeliveries();
    desktop.onOpenFileChanged(() => {});
    runtime.answers.OpenFile = '/models/billing.emod';
    let releaseRead;
    stub.answers.Read = new Promise((resolve) => { releaseRead = resolve; });

    const opening = requestOpen();
    await flush();
    await reportFromShell('file:changed-on-disk', '/models/billing.emod');
    await reportFromShell('file:missing-from-disk', '/models/billing.emod');
    releaseRead('{"name":"billing.emod","path":"/models/billing.emod","content":"emod = 1\\n"}');
    await opening;
    await flush();

    expect(delivered).toEqual([{ name: 'billing.emod', path: '/models/billing.emod', content: 'emod = 1\n' }]);
  });
});

// The system itself asks the app to open a model when a file is double-clicked
// in the file manager or chosen through Open With. The shell holds the path and
// the page takes it, so a test drives the take the way the app does — through
// the subscription on a page that is already running, and through initialState
// on one that has just started.
describe('a model the operating system asked to open', () => {
  function requestFromOS() {
    return Promise.resolve(runtime.listeners['file:open-from-os-requested']()).then(flush);
  }

  it('opens what the shell held, through the handler the viewer registered', async () => {
    const delivered = collectDeliveries();
    stub.answers.Take = '/models/billing.emod';

    await requestFromOS();

    expect(stub.calls).toEqual([['Read', '/models/billing.emod']]);
    expect(delivered).toEqual([
      { name: 'billing.emod', path: '/models/billing.emod', content: 'emod = 1\n' },
    ]);
  });

  it('reads nothing and delivers nothing when no request is waiting', async () => {
    const delivered = collectDeliveries();
    stub.answers.Take = '';

    await requestFromOS();

    expect(stub.calls).toEqual([]);
    expect(delivered).toEqual([]);
  });

  it('takes again on a later request, so a second file opens over the first', async () => {
    const delivered = collectDeliveries();
    stub.answers.Take = '/models/first.emod';
    stub.answers.Read = '{"name":"first.emod","path":"/models/first.emod","content":"first"}';
    await requestFromOS();

    stub.answers.Take = '/models/second.emod';
    stub.answers.Read = '{"name":"second.emod","path":"/models/second.emod","content":"second"}';
    await requestFromOS();

    expect(delivered.map((d) => d.name)).toEqual(['first.emod', 'second.emod']);
  });

  // The page takes as it starts while the event tells it to take again. The
  // shell gives the file to one of them and nothing to the other, and which is
  // which is not decided here — so the one that found nothing must not claim a
  // gesture number, or it supersedes the one holding the file.
  it('does not let a take that found nothing supersede the one that got the file', async () => {
    const delivered = collectDeliveries();
    stub.answers.Take = '/models/billing.emod';
    const pending = [];
    const realRead = stub.FileService.Read;
    stub.FileService.Read = (path) => {
      stub.calls.push(['Read', path]);
      return new Promise((resolve) => pending.push(() => resolve(stub.answers.Read)));
    };

    try {
      const holdingTheFile = requestFromOS();
      await flush();
      stub.answers.Take = '';
      const foundNothing = requestFromOS();
      await flush();

      // The take that found nothing must have read nothing. A read it issued
      // would mean it claimed a gesture number first, and the number is what
      // discards the delivery still in flight behind it.
      expect(stub.calls.filter((call) => call[0] === 'Read'))
        .toEqual([['Read', '/models/billing.emod']]);

      pending.forEach((release) => release());
      await Promise.all([holdingTheFile, foundNothing]);
    } finally {
      stub.FileService.Read = realRead;
    }

    expect(delivered.map((d) => d.name)).toEqual(['billing.emod']);
  });

  // Nothing else in this block fails if the delivery stops going through
  // openNamedBy: every other case makes one request at a time, and one request
  // lands the same way numbered or not. Two in flight is what tells them apart.
  it('delivers only the newest request, whichever read resolves last', async () => {
    const delivered = collectDeliveries();
    const answers = {
      '/models/first.emod': '{"name":"first.emod","path":"/models/first.emod","content":"first"}',
      '/models/second.emod': '{"name":"second.emod","path":"/models/second.emod","content":"second"}',
    };
    const pending = [];
    const realRead = stub.FileService.Read;
    stub.FileService.Read = (path) => new Promise((resolve) => pending.push(() => resolve(answers[path])));

    try {
      stub.answers.Take = '/models/first.emod';
      const first = requestFromOS();
      await flush();
      stub.answers.Take = '/models/second.emod';
      const second = requestFromOS();
      await flush();

      // The first read finishes last, which is the ordering the counter exists for.
      pending[1]();
      pending[0]();
      await Promise.all([first, second]);
      await flush();
    } finally {
      stub.FileService.Read = realRead;
    }

    expect(delivered.map((d) => d.name)).toEqual(['second.emod']);
  });

  it('delivers a later request after one that found nothing waiting', async () => {
    const delivered = collectDeliveries();
    stub.answers.Take = '';
    await requestFromOS();

    stub.answers.Take = '/models/billing.emod';
    await requestFromOS();

    expect(delivered.map((d) => d.name)).toEqual(['billing.emod']);
  });

  it('reports a held file it cannot read, where a failed Open reports it', async () => {
    const delivered = collectDeliveries();
    stub.answers.Take = '/models/gone.emod';
    stub.answers.Read = '{"error":"open /models/gone.emod: no such file or directory"}';

    await requestFromOS();

    expect(delivered).toEqual([{ error: 'open /models/gone.emod: no such file or directory' }]);
  });

  // The shell has just said a request is waiting, so a take that fails here has
  // lost a file the user asked for. Answering "nothing was waiting" would drop
  // a double-clicked model with nothing said anywhere.
  it('reports a request the shell announced and then could not hand over', async () => {
    const delivered = collectDeliveries();
    stub.answers.Take = new Error('no such method');

    await requestFromOS();

    expect(delivered).toEqual([{ error: 'no such method' }]);
  });
});

describe('starting up', () => {
  it('opens with no model, because nothing hands this window one as state', async () => {
    await expect(desktop.initialState()).resolves.toBeNull();
  });

  it('takes the model the shell was launched to open', async () => {
    const delivered = collectDeliveries();
    stub.answers.Take = '/models/billing.emod';

    await desktop.initialState();
    await flush();

    expect(delivered).toEqual([
      { name: 'billing.emod', path: '/models/billing.emod', content: 'emod = 1\n' },
    ]);
  });

  // Nothing was announced to a page that is merely starting, so a take that
  // fails has no file to have lost and says nothing — the opposite of the
  // event path above.
  it('says nothing when the take fails and no request was announced', async () => {
    const delivered = collectDeliveries();
    stub.answers.Take = new Error('no such method');

    await desktop.initialState();
    await flush();

    expect(delivered).toEqual([]);
  });
});

describe('mounting the AI panel', () => {
  afterEach(() => {
    document.body.innerHTML = '';
  });

  it('adds the AI panel beside the diagram, closed', () => {
    aiPanelPage();

    desktop.mountAIPanel(hotelStore());

    const panels = [...document.querySelectorAll('aside')];
    expect(panels.map((panel) => ({
      title: panel.querySelector('h2').textContent,
      open: getComputedStyle(panel).display !== 'none',
      besideDiagram: panel.parentElement === document.getElementById('canvas-container').parentElement,
    }))).toEqual([{ title: 'AI', open: false, besideDiagram: true }]);
  });
});

describe('the shell asking for the AI panel', () => {
  beforeEach(async () => {
    await mountWithStatus(notConfiguredStatus());
  });

  afterEach(() => {
    document.body.innerHTML = '';
  });

  it('opens the closed panel when the status says AI is configured, and the next request closes it', async () => {
    stub.answers.Status = JSON.stringify(configuredStatus());

    await requestPanel();
    const afterFirst = isPanelOpen();
    await requestPanel();

    expect({ afterFirst: afterFirst, afterSecond: isPanelOpen() }).toEqual({ afterFirst: true, afterSecond: false });
  });

  it('opens no panel when the status says AI is not configured', async () => {
    stub.answers.Status = JSON.stringify(notConfiguredStatus());

    await requestPanel();

    expect(isPanelOpen()).toBe(false);
  });

  it('opens no panel when the service answers the error envelope', async () => {
    stub.answers.Status = JSON.stringify({ error: 'effort "extreme" is not one of low, medium, high, xhigh' });

    await requestPanel();

    expect(isPanelOpen()).toBe(false);
  });

  it('opens no panel when the call to Status fails', async () => {
    stub.answers.Status = new Error('the binding call failed');

    await requestPanel();

    expect(isPanelOpen()).toBe(false);
  });

  it('names the provider, the model and the host of the status that the service answers at the request, after a change of the config file', async () => {
    stub.answers.Status = JSON.stringify(configuredStatus());
    await requestPanel();
    await requestPanel();

    stub.answers.Status = JSON.stringify(Object.assign(configuredStatus(), { model: 'qwen2.5', host: 'openrouter.ai' }));
    await requestPanel();

    expect({ open: isPanelOpen(), lines: panelLines() }).toEqual({ open: true, lines: expect.arrayContaining(['openai · qwen2.5 · openrouter.ai']) });
  });

  it('asks the service for the status again at each request, so a request after AI is configured opens the panel', async () => {
    stub.answers.Status = JSON.stringify(notConfiguredStatus());
    await requestPanel();
    const afterFirst = isPanelOpen();

    stub.answers.Status = JSON.stringify(configuredStatus());
    await requestPanel();

    expect({ afterFirst: afterFirst, afterSecond: isPanelOpen() }).toEqual({ afterFirst: false, afterSecond: true });
  });
});

describe('a Send in the AI panel', () => {
  function sentToEdit() {
    return stub.calls.filter((call) => call[0] === 'Edit').map((call) => JSON.parse(call[1]));
  }

  function heldAnswer() {
    let release;
    const promise = new Promise((resolve) => { release = resolve; });

    return { promise: promise, release: release };
  }

  function cancelsOf(binding) {
    return stub.calls.filter((call) => call[0] === 'CancelCall' && call[1] === binding).length;
  }

  function clickInPanel(name) {
    [...document.querySelectorAll('aside button')].find((button) => button.textContent === name).click();
  }

  beforeEach(async () => {
    stub.answers.Edit = JSON.stringify({ source: HOTEL_SOURCE, diff: '', changes: [], added: [], removed: [], converged: true, attempts: 1, notes: '', usage: { input_tokens: 14210, output_tokens: 5120 } });
    await mountWithStatus(configuredStatus());
    await requestPanel();
  });

  afterEach(() => {
    document.body.innerHTML = '';
  });

  it('sends the instruction, the text of the source panel and the name of the open file to AIService.Edit', async () => {
    sendInstruction('A guest can extend a hold once, by one more day');
    await flush();

    expect(sentToEdit()).toEqual([
      { call_number: 1, instruction: 'A guest can extend a hold once, by one more day', source: HOTEL_SOURCE, filename: 'hotel.emod' },
    ]);
  });

  it('sends the type and the label of the selected node as the focus to AIService.Edit', async () => {
    const store = hotelStore();
    store.nodeById.set('node-event-room-held', { id: 'node-event-room-held', type: 'event', label: 'RoomHeld' });
    store.interaction.selectedNodeId = 'node-event-room-held';
    await mountWithStatus(configuredStatus(), store);
    await requestPanel();

    sendInstruction('A guest can extend a hold once, by one more day');
    await flush();

    expect(sentToEdit()).toEqual([
      { call_number: 1, instruction: 'A guest can extend a hold once, by one more day', source: HOTEL_SOURCE, filename: 'hotel.emod', focus: { kind: 'event', name: 'RoomHeld' } },
    ]);
  });

  it('sends no file name for a model with no open file', async () => {
    const store = hotelStore();
    store.currentFile = null;
    await mountWithStatus(configuredStatus(), store);
    await requestPanel();

    sendInstruction('Add a context for billing');
    await flush();

    expect(sentToEdit().map((request) => ({ instruction: request.instruction, source: request.source, namesAFile: Boolean(request.filename) }))).toEqual([
      { instruction: 'Add a context for billing', source: HOTEL_SOURCE, namesAFile: false },
    ]);
  });

  it('shows the notes and the diff of a proposal, and writes no file, reports no unsaved work and keeps the window title', async () => {
    stub.answers.Edit = JSON.stringify({
      source: 'emod = 1\n\nmodel "Hotel Group" {\n}\n',
      diff: '@@ -3,1 +3,1 @@\n-model "Hotel" {\n+model "Hotel Group" {\n',
      changes: [],
      added: [],
      removed: [],
      converged: true,
      attempts: 1,
      notes: 'The model keeps every context of the hotel.',
      usage: { input_tokens: 14210, output_tokens: 5120 },
    });
    stub.calls.length = 0;
    runtime.calls.length = 0;
    const store = hotelStore();
    await mountWithStatus(configuredStatus(), store);
    await requestPanel();

    sendInstruction('Rename the model to Hotel Group');
    await flush();

    const shown = document.querySelector('aside').textContent;
    expect([shown.includes('The model keeps every context of the hotel.'), shown.includes('+model "Hotel Group" {'), shown.includes('-model "Hotel" {')]).toEqual([true, true, true]);
    expect(store.dom.sourceInput.value).toBe(HOTEL_SOURCE);
    expect(stub.calls.map((call) => call[0]).filter((name) => name !== 'Status')).toEqual(['Edit']);
    expect(runtime.calls).toEqual([]);
  });

  it('Reject removes the proposal, sends no request, writes no file, reports no unsaved work and keeps the window title', async () => {
    stub.answers.Edit = JSON.stringify({
      source: 'emod = 1\n\nmodel "Hotel Group" {\n}\n',
      diff: '@@ -3,1 +3,1 @@\n-model "Hotel" {\n+model "Hotel Group" {\n',
      changes: [],
      added: [],
      removed: [],
      converged: true,
      attempts: 1,
      notes: 'The model keeps every context of the hotel.',
      usage: { input_tokens: 14210, output_tokens: 5120 },
    });
    const store = hotelStore();
    await mountWithStatus(configuredStatus(), store);
    await requestPanel();
    sendInstruction('Rename the model to Hotel Group');
    await flush();
    stub.calls.length = 0;
    runtime.calls.length = 0;

    [...document.querySelectorAll('aside button')].find((button) => button.textContent === 'Reject').click();
    await flush();

    expect(document.querySelector('aside').textContent).not.toContain('+model "Hotel Group" {');
    expect(store.dom.sourceInput.value).toBe(HOTEL_SOURCE);
    expect(stub.calls).toEqual([]);
    expect(runtime.calls).toEqual([]);
  });

  it('shows the error of an envelope that refuses the edit', async () => {
    stub.answers.Edit = JSON.stringify({ error: 'an API key is required: set EMOD_AI_API_KEY or ANTHROPIC_API_KEY in the environment', usage: { input_tokens: 0, output_tokens: 0 } });

    sendInstruction('Add a context for billing');
    await flush();

    expect(chatLines()).toEqual(['an API key is required: set EMOD_AI_API_KEY or ANTHROPIC_API_KEY in the environment']);
  });

  it('shows the reason when the call to Edit fails', async () => {
    stub.answers.Edit = new Error('the shell did not answer the edit');

    sendInstruction('Add a context for billing');
    await flush();

    expect(chatLines()).toEqual(['the shell did not answer the edit']);
  });

  describe('cancel', () => {
    function proposalWithNotes(notes) {
      return JSON.stringify({ source: HOTEL_SOURCE, diff: '', changes: [], added: [], removed: [], converged: true, attempts: 1, notes: notes, usage: { input_tokens: 14210, output_tokens: 5120 } });
    }

    it('a Cancel cancels the held AIService.Edit once, and its answer released after it shows nothing and adds no tokens to the session', async () => {
      const edit = heldAnswer();
      stub.answers.Edit = edit.promise;
      sendInstruction('Add a context for billing');
      await flush();

      clickInPanel('Cancel');
      await flush();
      edit.release(proposalWithNotes('The stopped call answered.'));
      await flush();

      expect({
        cancels: cancelsOf('Edit'),
        chat: chatLines(),
        tokens: panelLines().filter((line) => line.startsWith('This session')),
        answerShown: document.querySelector('aside').textContent.includes('The stopped call answered.'),
      }).toEqual({ cancels: 1, chat: [expect.stringMatching(/stopped/i)], tokens: [], answerShown: false });
    });

    it('a Cancel while the panel waits on AIService.Status sends no AIService.Edit, and the panel keeps the statement about the host for the next call', async () => {
      const status = heldAnswer();
      stub.answers.Status = status.promise;
      sendInstruction('Add a context for billing');
      await flush();

      clickInPanel('Cancel');
      status.release(JSON.stringify(configuredStatus()));
      await flush();
      await requestPanel();
      await requestPanel();

      expect({ edits: sentToEdit(), cancels: cancelsOf('Edit'), statement: panelLines().includes('Each AI call sends the model source to localhost:11434.') }).toEqual({
        edits: [],
        cancels: 0,
        statement: true,
      });
    });

    it('a Send after a Cancel sends a new AIService.Edit while the cancelled call is still held, and its answer shows', async () => {
      const first = heldAnswer();
      stub.answers.Edit = first.promise;
      sendInstruction('Add a context for billing');
      await flush();
      clickInPanel('Cancel');

      stub.answers.Edit = proposalWithNotes('The second call answered.');
      clickInPanel('Send');
      await flush();
      first.release(proposalWithNotes('The stopped call answered.'));
      await flush();

      const shown = document.querySelector('aside').textContent;
      expect({ edits: sentToEdit().map((request) => request.call_number), second: shown.includes('The second call answered.'), stopped: shown.includes('The stopped call answered.') }).toEqual({
        edits: [1, 2],
        second: true,
        stopped: false,
      });
    });

    it('a call that ends with its answer is not cancelled, also by an Escape in the panel after it', async () => {
      sendInstruction('Add a context for billing');
      await flush();

      document.querySelector('aside textarea').dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
      await flush();

      expect({ edits: sentToEdit().length, cancels: cancelsOf('Edit') }).toEqual({ edits: 1, cancels: 0 });
    });
  });

  describe('the status before the call', () => {
    it('after the config file changes to another host, asks for the status before AIService.Edit, and the header names the new host when the request leaves', async () => {
      const edit = stub.AIService.Edit;
      const linesAtEdit = [];
      stub.AIService.Edit = (arg) => {
        linesAtEdit.push(panelLines());

        return edit(arg);
      };
      stub.calls.length = 0;
      stub.answers.Status = JSON.stringify(Object.assign(configuredStatus(), { model: 'qwen2.5', host: 'openrouter.ai' }));

      try {
        sendInstruction('Add a context for billing');
        await flush();
      } finally {
        stub.AIService.Edit = edit;
      }

      expect(stub.calls.map((call) => call[0])).toEqual(['Status', 'Edit']);
      expect(linesAtEdit.map((lines) => lines.filter((line) => line.includes(' · ')))).toEqual([['openai · qwen2.5 · openrouter.ai']]);
    });

    it('sends no request when the status says AI is not configured, and closes the panel', async () => {
      stub.answers.Status = JSON.stringify(notConfiguredStatus());

      sendInstruction('Add a context for billing');
      await flush();

      expect({ edits: sentToEdit(), open: isPanelOpen() }).toEqual({ edits: [], open: false });
    });

    it('sends no request when the service answers the error envelope for the status', async () => {
      stub.answers.Status = JSON.stringify({ error: 'effort "extreme" is not one of low, medium, high, xhigh' });

      sendInstruction('Add a context for billing');
      await flush();

      expect({ edits: sentToEdit(), open: isPanelOpen() }).toEqual({ edits: [], open: false });
    });

    it('sends no request when the call to Status fails, and shows its reason', async () => {
      stub.answers.Status = new Error('the shell did not answer the status');

      sendInstruction('Add a context for billing');
      await flush();

      expect({ edits: sentToEdit(), lines: chatLines() }).toEqual({ edits: [], lines: ['the shell did not answer the status'] });
    });

    it('after the first call, a Show AI Panel does not bring the statement back', async () => {
      sendInstruction('Add a context for billing');
      await flush();

      await requestPanel();
      await requestPanel();

      expect({ open: isPanelOpen(), lines: panelLines() }).toEqual({ open: true, lines: ['AI', 'openai · llama3.1 · localhost:11434', 'This session: 14210 input tokens, 5120 output tokens'] });
    });
  });

  describe('a question', () => {
    const WHAT_RECORDS_A_HOLD = 'What records the hold of a room?';

    const CLEANED_ANSWER = {
      parts: [
        { text: 'A hold ends with ', kind: '', name: '', in_model: false },
        { text: 'RoomHeld', kind: 'event', name: 'RoomHeld', in_model: true },
        { text: ', and housekeeping records ', kind: '', name: '', in_model: false },
        { text: 'RoomCleaned', kind: 'event', name: 'RoomCleaned', in_model: false },
        { text: '.', kind: '', name: '', in_model: false },
      ],
      usage: { input_tokens: 3120, output_tokens: 240 },
    };

    function sentToAsk() {
      return stub.calls.filter((call) => call[0] === 'Ask').map((call) => JSON.parse(call[1]));
    }

    function askQuestion(text) {
      [...document.querySelectorAll('aside label')].find((label) => label.textContent === 'Ask').querySelector('input').click();
      sendInstruction(text);
    }

    function shownAnswer() {
      return {
        lines: chatLines(),
        links: [...document.querySelectorAll('aside p button')].map((link) => link.textContent),
      };
    }

    beforeEach(() => {
      stub.answers.Ask = JSON.stringify(CLEANED_ANSWER);
    });

    it('sends the question, the text of the source panel and the name of the open file to AIService.Ask after AIService.Status, and no edit', async () => {
      stub.calls.length = 0;

      askQuestion(WHAT_RECORDS_A_HOLD);
      await flush();

      expect({ calls: stub.calls.map((call) => call[0]), asks: sentToAsk() }).toEqual({
        calls: ['Status', 'Ask'],
        asks: [{ question: WHAT_RECORDS_A_HOLD, source: HOTEL_SOURCE, filename: 'hotel.emod' }],
      });
    });

    it('sends no file name for a model with no open file', async () => {
      const store = hotelStore();
      store.currentFile = null;
      await mountWithStatus(configuredStatus(), store);
      await requestPanel();

      askQuestion(WHAT_RECORDS_A_HOLD);
      await flush();

      expect(sentToAsk().map((request) => ({ question: request.question, source: request.source, namesAFile: Boolean(request.filename) }))).toEqual([
        { question: WHAT_RECORDS_A_HOLD, source: HOTEL_SOURCE, namesAFile: false },
      ]);
    });

    it('shows the answer with a link for the name in the model and the mark for the name not in the model, and writes no file, reports no unsaved work and keeps the window title', async () => {
      const store = hotelStore();
      await mountWithStatus(configuredStatus(), store);
      await requestPanel();
      stub.calls.length = 0;
      runtime.calls.length = 0;

      askQuestion(WHAT_RECORDS_A_HOLD);
      await flush();

      expect({ shown: shownAnswer(), source: store.dom.sourceInput.value, calls: stub.calls.map((call) => call[0]).filter((name) => name !== 'Status'), runtime: runtime.calls }).toEqual({
        shown: { lines: ['A hold ends with RoomHeld, and housekeeping records RoomCleaned (not in the model).'], links: ['RoomHeld'] },
        source: HOTEL_SOURCE,
        calls: ['Ask'],
        runtime: [],
      });
    });

    it('adds the tokens of the answer to the session, and ends the statement about the host', async () => {
      askQuestion(WHAT_RECORDS_A_HOLD);
      await flush();

      expect(panelLines()).toEqual(['AI', 'openai · llama3.1 · localhost:11434', 'This session: 3120 input tokens, 240 output tokens']);
    });

    it.each([
      ['an envelope that refuses the question', () => { stub.answers.Ask = JSON.stringify({ error: 'the question is empty: write what to ask about the model' }); }, 'the question is empty: write what to ask about the model'],
      ['a call to Ask that fails', () => { stub.answers.Ask = new Error('the shell did not answer the question'); }, 'the shell did not answer the question'],
    ])('shows the error of %s', async (_, fail, error) => {
      fail();

      askQuestion(WHAT_RECORDS_A_HOLD);
      await flush();

      expect(shownAnswer()).toEqual({ lines: [error], links: [] });
    });

    it('sends no AIService.Ask when the status says AI is not configured, closes the panel, and says that the question was not sent', async () => {
      stub.answers.Status = JSON.stringify(notConfiguredStatus());

      askQuestion(WHAT_RECORDS_A_HOLD);
      await flush();

      expect({ asks: sentToAsk(), open: isPanelOpen(), lines: chatLines() }).toEqual({
        asks: [],
        open: false,
        lines: [expect.stringMatching(/not configured[\s\S]*question was not sent/)],
      });
    });

    it('a Cancel cancels the held AIService.Ask once, and its answer released after it shows nothing and adds no tokens to the session', async () => {
      const asked = heldAnswer();
      stub.answers.Ask = asked.promise;
      askQuestion(WHAT_RECORDS_A_HOLD);
      await flush();

      clickInPanel('Cancel');
      await flush();
      asked.release(JSON.stringify(CLEANED_ANSWER));
      await flush();

      expect({
        cancels: cancelsOf('Ask'),
        chat: chatLines(),
        tokens: panelLines().filter((line) => line.startsWith('This session')),
        links: shownAnswer().links,
      }).toEqual({ cancels: 1, chat: [expect.stringMatching(/stopped/i)], tokens: [], links: [] });
    });

    it('a Cancel while the panel waits on AIService.Status sends no AIService.Ask, and the panel keeps the statement about the host for the next call', async () => {
      const status = heldAnswer();
      stub.answers.Status = status.promise;
      askQuestion(WHAT_RECORDS_A_HOLD);
      await flush();

      clickInPanel('Cancel');
      status.release(JSON.stringify(configuredStatus()));
      await flush();
      await requestPanel();
      await requestPanel();

      expect({ asks: sentToAsk(), cancels: cancelsOf('Ask'), statement: panelLines().includes('Each AI call sends the model source to localhost:11434.') }).toEqual({
        asks: [],
        cancels: 0,
        statement: true,
      });
    });

    it('a question that ends with its answer is not cancelled, also by an Escape in the panel after it', async () => {
      askQuestion(WHAT_RECORDS_A_HOLD);
      await flush();

      document.querySelector('aside textarea').dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
      await flush();

      expect({ asks: sentToAsk().length, cancels: cancelsOf('Ask') }).toEqual({ asks: 1, cancels: 0 });
    });
  });
});

describe('Undo AI Change', () => {
  const HOTEL_GROUP_SOURCE = 'emod = 1\n\nmodel "Hotel Group" {\n}\n';
  const TYPED_SOURCE = HOTEL_GROUP_SOURCE + '\ncontext "Billing" {\n}\n';

  let freshStub;
  let freshRuntime;
  let freshBus;
  let freshPage;
  let applies;

  beforeEach(async () => {
    vi.resetModules();
    freshStub = await import('./bindings-stub.js');
    freshRuntime = await import('./wails-runtime-stub.js');
    freshBus = (await import('../static/bus.js')).bus;
    freshPage = await import('../desktop/platform.desktop.js');
    freshStub.answers.Status = JSON.stringify(configuredStatus());
    freshStub.answers.Edit = JSON.stringify({ source: HOTEL_GROUP_SOURCE, diff: '', changes: [], added: [], removed: [], converged: true, attempts: 1, notes: '', usage: { input_tokens: 1, output_tokens: 1 } });
    applies = [];
  });

  afterEach(() => {
    document.body.innerHTML = '';
  });

  function writeSourcePanel(store, text) {
    store.dom.sourceInput.value = text;
    freshBus.emit('source:changed', { store: store });
  }

  async function mountPage(store) {
    aiPanelPage();
    freshBus.on('ai:apply', (event) => {
      applies.push(event);
      writeSourcePanel(event.store, event.source);
    });
    await freshPage.mountAIPanel(store);
    await flush();
  }

  async function sendAndAccept() {
    sendInstruction('Rename the model to Hotel Group');
    await flush();
    [...document.querySelectorAll('aside button')].find((button) => button.textContent === 'Accept').click();
    await flush();
  }

  function told() {
    return freshStub.calls.filter((call) => call[0] === 'SetUndoAvailable').map((call) => call[1]);
  }

  describe('telling the shell whether Undo can go back', () => {
    it('a mount of the AI panel sends false, an Accept sends true, and two typed changes after it send one false', async () => {
      const store = hotelStore();
      await mountPage(store);
      const afterMount = told();
      await sendAndAccept();
      const afterAccept = told();

      writeSourcePanel(store, TYPED_SOURCE);
      writeSourcePanel(store, HOTEL_GROUP_SOURCE + '\ncontext "Billings" {\n}\n');
      await flush();

      expect({ afterMount: afterMount, afterAccept: afterAccept, afterTyping: told() }).toEqual({
        afterMount: [false],
        afterAccept: [false, true],
        afterTyping: [false, true, false],
      });
    });

    it('leaves the shell holding the last answer of the page when an earlier call is held and lands after it', async () => {
      let releaseFirst;
      freshStub.answers.SetUndoAvailable = new Promise((resolve) => { releaseFirst = resolve; });
      const store = hotelStore();
      await mountPage(store);
      freshStub.answers.SetUndoAvailable = undefined;
      await sendAndAccept();

      releaseFirst();
      await flush();

      expect(freshStub.undoAvailableLanded.at(-1)).toBe(true);
    });

    it('sends an answer again after a refused call, so the refusal does not stop it from reaching the shell', async () => {
      const store = hotelStore();
      await mountPage(store);
      freshStub.answers.SetUndoAvailable = new Error('the shell did not answer');
      await sendAndAccept();
      freshStub.answers.SetUndoAvailable = undefined;

      writeSourcePanel(store, HOTEL_GROUP_SOURCE);
      await flush();

      expect({ sent: told(), landed: freshStub.undoAvailableLanded }).toEqual({ sent: [false, true, true], landed: [false, true] });
    });
  });

  describe('the shell asking for an Undo', () => {
    function requestUndo() {
      return Promise.resolve(freshRuntime.listeners['ai:undo-requested']()).then(flush);
    }

    it('puts back the text from before the Accept through ai:apply, and tells the shell after it that Undo cannot go back', async () => {
      const store = hotelStore();
      await mountPage(store);
      await sendAndAccept();
      const toldBeforeUndo = told().length;

      await requestUndo();

      expect({ applies: applies, source: store.dom.sourceInput.value, toldAfterUndo: told().slice(toldBeforeUndo) }).toEqual({
        applies: [{ store: store, source: HOTEL_GROUP_SOURCE }, { store: store, source: HOTEL_SOURCE }],
        source: HOTEL_SOURCE,
        toldAfterUndo: [false],
      });
    });

    it('asks the viewer for no save, writes no file, opens no save dialog and asks the model nothing', async () => {
      const store = hotelStore();
      const saves = [];
      freshPage.onSaveRequested((request) => saves.push(request));
      await mountPage(store);
      await sendAndAccept();

      await requestUndo();

      expect({
        source: store.dom.sourceInput.value,
        saves: saves,
        writes: freshStub.calls.filter((call) => call[0] === 'Write'),
        saveDialogs: freshRuntime.calls.filter((call) => call[0] === 'Dialogs.SaveFile'),
        edits: freshStub.calls.filter((call) => call[0] === 'Edit').length,
      }).toEqual({ source: HOTEL_SOURCE, saves: [], writes: [], saveDialogs: [], edits: 1 });
    });

    it('changes nothing when Undo cannot go back', async () => {
      const store = hotelStore();
      await mountPage(store);
      await sendAndAccept();
      writeSourcePanel(store, TYPED_SOURCE);

      await requestUndo();

      expect({ applies: applies.map((applied) => applied.source), source: store.dom.sourceInput.value }).toEqual({
        applies: [HOTEL_GROUP_SOURCE],
        source: TYPED_SOURCE,
      });
    });

    it('throws nothing when no AI panel is mounted', () => {
      expect(() => freshRuntime.listeners['ai:undo-requested']()).not.toThrow();
    });
  });
});

describe('Review Model', () => {
  const TYPED_SOURCE = HOTEL_SOURCE + '\ncontext "Billing" {\n}\n';

  const REVIEW_REPORT = {
    findings: [{
      file: 'hotel.emod',
      line: 3,
      column: 7,
      severity: 'info',
      message: 'model "Hotel" has no context',
      rule_name: 'ai/missing-slice',
      confidence: 0.82,
      direction: 'add a context for the holds of rooms',
      evidence: 'the model declares no element',
      element: { kind: 'model', name: 'Hotel', scope: '' },
      node_line: 3,
      node_column: 7,
    }],
    threshold: 0.7,
    below_threshold: 1,
    usage: { input_tokens: 6100, output_tokens: 820 },
  };

  let freshStub;
  let freshRuntime;
  let freshBus;
  let freshPage;

  beforeEach(async () => {
    vi.resetModules();
    freshStub = await import('./bindings-stub.js');
    freshRuntime = await import('./wails-runtime-stub.js');
    freshBus = (await import('../static/bus.js')).bus;
    freshPage = await import('../desktop/platform.desktop.js');
    freshStub.answers.Status = JSON.stringify(configuredStatus());
    freshStub.answers.Review = JSON.stringify(REVIEW_REPORT);
  });

  afterEach(() => {
    document.body.innerHTML = '';
  });

  async function mountPage(store) {
    aiPanelPage();
    await freshPage.mountAIPanel(store);
    await flush();
  }

  async function mountOpenPage(store) {
    await mountPage(store);
    await freshRuntime.listeners['ai:panel-requested']();
    await flush();
  }

  function sentToReview() {
    return freshStub.calls.filter((call) => call[0] === 'Review').map((call) => JSON.parse(call[1]));
  }

  function cancelsOf(binding) {
    return freshStub.calls.filter((call) => call[0] === 'CancelCall' && call[1] === binding).length;
  }

  function clickInPanel(name) {
    [...document.querySelectorAll('aside button')].find((button) => button.textContent === name).click();
  }

  function heldAnswer() {
    let release;
    const promise = new Promise((resolve) => { release = resolve; });

    return { promise: promise, release: release };
  }

  describe('the Review button', () => {
    it('sends the text of the source panel and the name of the open file to AIService.Review after AIService.Status, and no AIService.Edit or AIService.Ask', async () => {
      const store = hotelStore();
      await mountOpenPage(store);
      store.dom.sourceInput.value = TYPED_SOURCE;
      freshStub.calls.length = 0;

      clickInPanel('Review');
      await flush();

      expect({ calls: freshStub.calls.map((call) => call[0]), reviews: sentToReview() }).toEqual({
        calls: ['Status', 'Review'],
        reviews: [{ source: TYPED_SOURCE, filename: 'hotel.emod' }],
      });
    });

    it('sends no file name for a model with no open file', async () => {
      const store = hotelStore();
      store.currentFile = null;
      await mountOpenPage(store);

      clickInPanel('Review');
      await flush();

      expect(sentToReview().map((request) => ({ source: request.source, namesAFile: Boolean(request.filename) }))).toEqual([
        { source: HOTEL_SOURCE, namesAFile: false },
      ]);
    });

    it('shows the count line of the review report in the panel, and writes no file, reports no unsaved work and keeps the window title', async () => {
      const store = hotelStore();
      await mountOpenPage(store);
      freshStub.calls.length = 0;
      freshRuntime.calls.length = 0;

      clickInPanel('Review');
      await flush();

      expect({ chat: chatLines(), source: store.dom.sourceInput.value, calls: freshStub.calls.map((call) => call[0]).filter((name) => name !== 'Status'), runtime: freshRuntime.calls }).toEqual({
        chat: ['1 finding (1 below the confidence threshold 0.70)'],
        source: HOTEL_SOURCE,
        calls: ['Review'],
        runtime: [],
      });
    });

    it('shows the findings of the review in the diagnostics panel of the page, with the label AI and the confidence', async () => {
      const store = hotelStore();
      await mountOpenPage(store);
      document.body.insertAdjacentHTML('beforeend',
        '<div id="diagnostics-badge" style="display:none"></div><div id="diagnostics-panel" class="hidden"><div id="diagnostics-list"></div></div>');
      store.dom.diagnosticsBadge = document.getElementById('diagnostics-badge');
      store.dom.diagnosticsPanel = document.getElementById('diagnostics-panel');
      store.dom.diagnosticsList = document.getElementById('diagnostics-list');

      clickInPanel('Review');
      await flush();

      const rows = [...store.dom.diagnosticsList.querySelectorAll('.diag-item')].map((row) => row.textContent);
      expect({ rows: rows.length, panelOpen: !store.dom.diagnosticsPanel.classList.contains('hidden') }).toEqual({ rows: 1, panelOpen: true });
      ['info', 'hotel.emod:3:7', 'AI', '[ai/missing-slice]', 'model "Hotel" has no context', 'confidence 0.82'].forEach((part) => expect(rows[0]).toContain(part));
    });

    it('after a review, a typed change sends the text, the file name and the findings to AIService.MoveFindings, and shows the findings that it answers', async () => {
      const store = hotelStore();
      await mountOpenPage(store);
      document.body.insertAdjacentHTML('beforeend',
        '<div id="diagnostics-badge" style="display:none"></div><div id="diagnostics-panel" class="hidden"><div id="diagnostics-list"></div></div>');
      store.dom.diagnosticsBadge = document.getElementById('diagnostics-badge');
      store.dom.diagnosticsPanel = document.getElementById('diagnostics-panel');
      store.dom.diagnosticsList = document.getElementById('diagnostics-list');
      clickInPanel('Review');
      await flush();
      const movedFinding = Object.assign({}, REVIEW_REPORT.findings[0], { line: 5 });
      freshStub.answers.MoveFindings = JSON.stringify({ findings: [movedFinding] });
      freshStub.calls.length = 0;

      store.dom.sourceInput.value = '# hotels\n# of the group\n' + HOTEL_SOURCE;
      freshBus.emit('source:changed', { store: store });
      await flush();

      const moves = freshStub.calls.filter((call) => call[0] === 'MoveFindings').map((call) => JSON.parse(call[1]));
      expect(moves).toEqual([{ source: '# hotels\n# of the group\n' + HOTEL_SOURCE, filename: 'hotel.emod', findings: REVIEW_REPORT.findings }]);
      const rows = [...store.dom.diagnosticsList.querySelectorAll('.diag-item')].map((row) => row.textContent);
      expect(rows).toHaveLength(1);
      expect(rows[0]).toContain('hotel.emod:5:7');
    });

    it('adds the tokens of the review report to the session, and ends the statement about the host', async () => {
      await mountOpenPage(hotelStore());

      clickInPanel('Review');
      await flush();

      expect(panelLines()).toEqual(['AI', 'openai · llama3.1 · localhost:11434', 'This session: 6100 input tokens, 820 output tokens']);
    });

    it('a Cancel cancels the held AIService.Review once, and its answer released after it shows nothing and adds no tokens to the session', async () => {
      await mountOpenPage(hotelStore());
      const review = heldAnswer();
      freshStub.answers.Review = review.promise;
      clickInPanel('Review');
      await flush();

      clickInPanel('Cancel');
      await flush();
      review.release(JSON.stringify(REVIEW_REPORT));
      await flush();

      expect({
        cancels: cancelsOf('Review'),
        chat: chatLines(),
        tokens: panelLines().filter((line) => line.startsWith('This session')),
      }).toEqual({ cancels: 1, chat: ['The call stopped. The model did not change.'], tokens: [] });
    });

    it('a review that ends with its answer is not cancelled, also by an Escape in the panel after it', async () => {
      await mountOpenPage(hotelStore());
      clickInPanel('Review');
      await flush();

      document.querySelector('aside textarea').dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
      await flush();

      expect({ reviews: sentToReview().length, cancels: cancelsOf('Review') }).toEqual({ reviews: 1, cancels: 0 });
    });
  });

  describe('the shell asking for a review', () => {
    function requestReview() {
      return Promise.resolve(freshRuntime.listeners['ai:review-requested']()).then(flush);
    }

    function cancelButton() {
      return [...document.querySelectorAll('aside button')].find((button) => button.textContent === 'Cancel');
    }

    it('asks AIService.Status, opens the closed panel, and sends the text of the source panel and the name of the open file to AIService.Review', async () => {
      const store = hotelStore();
      await mountPage(store);
      store.dom.sourceInput.value = TYPED_SOURCE;
      freshStub.calls.length = 0;
      const openBefore = isPanelOpen();

      await requestReview();

      expect({ openBefore: openBefore, open: isPanelOpen(), calls: freshStub.calls.map((call) => call[0]), reviews: sentToReview(), chat: chatLines() }).toEqual({
        openBefore: false,
        open: true,
        calls: ['Status', 'Review'],
        reviews: [{ source: TYPED_SOURCE, filename: 'hotel.emod' }],
        chat: ['1 finding (1 below the confidence threshold 0.70)'],
      });
    });

    it('puts the focus on Cancel, and Escape on it stops the review and cancels AIService.Review', async () => {
      await mountPage(hotelStore());
      freshStub.answers.Review = heldAnswer().promise;

      await requestReview();
      const focusOnCancel = document.activeElement === cancelButton();
      document.activeElement.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }));
      await flush();

      expect({ focusOnCancel: focusOnCancel, cancels: cancelsOf('Review'), chat: chatLines() }).toEqual({
        focusOnCancel: true,
        cancels: 1,
        chat: ['The call stopped. The model did not change.'],
      });
    });

    it.each([
      ['a review runs', async () => {
        freshStub.answers.Review = heldAnswer().promise;
        await requestReview();
        await freshRuntime.listeners['ai:panel-requested']();
      }],
      ['the diagram holds an edit that the source panel does not hold', (store) => {
        store.unappliedDiagramEdit = true;
        freshBus.emit('diagram-edit:changed', { store: store });
      }],
      ['the source panel holds no text', (store) => {
        store.dom.sourceInput.value = '';
        freshBus.emit('source:changed', { store: store });
      }],
    ])('while %s, opens the closed panel and sends nothing', async (_, prepare) => {
      const store = hotelStore();
      await mountPage(store);
      await prepare(store);
      await flush();
      const reviewsBefore = sentToReview().length;
      const openBefore = isPanelOpen();

      await requestReview();

      expect({ openBefore: openBefore, open: isPanelOpen(), newReviews: sentToReview().length - reviewsBefore }).toEqual({ openBefore: false, open: true, newReviews: 0 });
    });

    it('throws nothing when no AI panel is mounted', () => {
      expect(() => freshRuntime.listeners['ai:review-requested']()).not.toThrow();
    });
  });
});

describe('the shell reporting an attempt of an AI call', () => {
  const REPORT = {
    call_number: 1,
    attempt: 1,
    max_attempts: 4,
    added: [{ file: 'hotel.emod', line: 9, rule: 'command-past-tense', severity: 'warning', message: 'command "HoldExtended" appears to be past tense' }],
  };

  let answerEdit;

  beforeEach(() => {
    stub.answers.Edit = new Promise((resolve) => { answerEdit = resolve; });
  });

  afterEach(() => {
    answerEdit(JSON.stringify({ error: 'the test ended' }));
    stub.answers.Edit = '{}';
    document.body.innerHTML = '';
  });

  it('shows the line of the report that the shell emits for the call that the panel waits on', async () => {
    await mountWithStatus(configuredStatus());
    await requestPanel();
    sendInstruction('A guest can extend a hold once, by one more day');
    await flush();

    await Promise.resolve(runtime.listeners['ai:progress']({ data: JSON.stringify(REPORT) })).then(flush);

    expect(chatLines()).toEqual([
      expect.stringMatching(/model/i),
      'attempt 1 of 4: adds 1 finding',
      expect.stringContaining('command "HoldExtended" appears to be past tense'),
    ]);
  });

  it('throws nothing for a report when no AI panel is mounted', async () => {
    vi.resetModules();
    const unmountedRuntime = await import('./wails-runtime-stub.js');
    await import('../desktop/platform.desktop.js');

    expect(() => unmountedRuntime.listeners['ai:progress']({ data: JSON.stringify(REPORT) })).not.toThrow();
  });
});

describe('the shell asking for the AI settings', () => {
  function settingsAnswer(model) {
    const setting = (value, defaultValue) => ({ value: value, variable: '', default: defaultValue, defaults: { anthropic: defaultValue, openai: defaultValue } });

    return {
      provider: setting('openai', 'anthropic'),
      endpoint: setting('', ''),
      model: setting(model, ''),
      cheap_model: setting('', model),
      effort: setting('', 'medium'),
    };
  }

  function requestSettings() {
    return runtime.listeners['ai:settings-requested']();
  }

  function dialogs() {
    return document.querySelectorAll('[role="dialog"]');
  }

  function modelField() {
    return [...dialogs()[0].querySelectorAll('label')]
      .find((label) => label.textContent.startsWith('Model'))
      .querySelector('input');
  }

  function statusAnswer() {
    return { configured: true, provider: 'openai', model: 'llama3.1', host: 'the OpenAI API', tested_tier: false, api_key_sources: { anthropic: '', openai: '' } };
  }

  function buttonNamed(name) {
    return [...dialogs()[0].querySelectorAll('button')].find((button) => button.textContent === name);
  }

  function sentTo(binding) {
    return stub.calls.filter((call) => call[0] === binding).map((call) => JSON.parse(call[1]));
  }

  function keySourceAnswer(source) {
    return { source: source, variable: '', host: 'the OpenAI API' };
  }

  function keySourceText() {
    return [...dialogs()[0].querySelectorAll('label')]
      .find((label) => label.textContent.startsWith('API key'))
      .querySelector('[role="status"]').textContent;
  }

  beforeEach(() => {
    stub.answers.Status = JSON.stringify(statusAnswer());
    stub.answers.APIKeySource = JSON.stringify(keySourceAnswer(''));
  });

  afterEach(() => {
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
  });

  it('opens the dialog with the settings that the service answers at each request', async () => {
    stub.answers.Settings = JSON.stringify(settingsAnswer('llama3.1'));
    await requestSettings();
    expect(modelField().value).toBe('llama3.1');

    stub.answers.Settings = JSON.stringify(settingsAnswer('qwen2.5'));
    await requestSettings();

    expect(stub.calls.map((call) => call[0]).filter((name) => name === 'Settings' || name === 'Status').sort()).toEqual(['Settings', 'Settings', 'Status', 'Status']);
    expect(dialogs()).toHaveLength(1);
    expect(modelField().value).toBe('qwen2.5');
  });

  it('opens the dialog with the error of an error answer and no field', async () => {
    stub.answers.Settings = JSON.stringify({ error: 'config file /home/u/.config/emod/config holds EMOD_AI_API_KEY: remove the line' });

    await requestSettings();

    expect(dialogs()).toHaveLength(1);
    expect(dialogs()[0].textContent).toContain('config file /home/u/.config/emod/config holds EMOD_AI_API_KEY');
    expect(dialogs()[0].querySelectorAll('input, select')).toHaveLength(0);
  });

  it('opens the dialog with the reason when the call to the service fails', async () => {
    stub.answers.Settings = new Error('the shell did not answer');

    await requestSettings();

    expect(dialogs()[0].textContent).toContain('the shell did not answer');
  });

  describe('source of the API key', () => {
    it('asks the service for the source of the provider and the endpoint of the fields, and shows it at each open, also after a save', async () => {
      stub.answers.Settings = JSON.stringify(settingsAnswer('llama3.1'));
      stub.answers.SaveSettings = JSON.stringify(settingsAnswer('llama3.1'));
      stub.answers.APIKeySource = JSON.stringify(keySourceAnswer('the OS credential store'));
      await requestSettings();
      await flush();
      const beforeSave = keySourceText();

      buttonNamed('Save').click();
      await flush();
      stub.answers.APIKeySource = JSON.stringify(keySourceAnswer('/home/u/.config/emod/credentials.json'));
      await requestSettings();
      await flush();

      expect([beforeSave, keySourceText()]).toEqual(['from the OS credential store', 'from /home/u/.config/emod/credentials.json']);
      expect(sentTo('APIKeySource')).toEqual([
        { provider: { value: 'openai' }, endpoint: { value: '' } },
        { provider: { value: 'openai' }, endpoint: { value: '' } },
      ]);
    });

    it('shows the error of an envelope that refuses the source in the place of the source', async () => {
      stub.answers.Settings = JSON.stringify(settingsAnswer('llama3.1'));
      stub.answers.APIKeySource = JSON.stringify({ error: 'credentials file /home/u/.config/emod/credentials.json could not be parsed' });

      await requestSettings();
      await flush();

      expect(keySourceText()).toBe('credentials file /home/u/.config/emod/credentials.json could not be parsed');
    });

    it('shows the reason in the place of the source when the call to the source fails', async () => {
      stub.answers.Settings = JSON.stringify(settingsAnswer('llama3.1'));
      stub.answers.APIKeySource = new Error('the shell did not answer the source');

      await requestSettings();
      await flush();

      expect(keySourceText()).toBe('the shell did not answer the source');
    });

    it('shows the message of a status that refuses the settings, with the fields', async () => {
      stub.answers.Settings = JSON.stringify(settingsAnswer('llama3.1'));
      stub.answers.Status = JSON.stringify({ error: 'EMOD_AI_PROVIDER has an invalid value "bedrock"' });

      await requestSettings();

      expect(modelField().value).toBe('llama3.1');
      expect(dialogs()[0].textContent).toContain('EMOD_AI_PROVIDER has an invalid value "bedrock"');
    });

    it('shows the reason in the place of the source when the call to the status fails', async () => {
      stub.answers.Settings = JSON.stringify(settingsAnswer('llama3.1'));
      stub.answers.Status = new Error('the shell did not answer the status');

      await requestSettings();

      expect(modelField().value).toBe('llama3.1');
      expect(dialogs()[0].textContent).toContain('the shell did not answer the status');
    });
  });

  describe('clear', () => {
    afterEach(() => {
      document.body.innerHTML = '';
    });

    it('Clear sends the provider and the endpoint of the dialog to the service, saves nothing, and names the source of the answer', async () => {
      stub.answers.Settings = JSON.stringify(settingsAnswer('llama3.1'));
      stub.answers.ClearAPIKey = JSON.stringify({ source: '', variable: '', host: 'the OpenAI API' });
      await requestSettings();

      buttonNamed('Clear').click();
      await flush();

      expect(sentTo('ClearAPIKey')).toEqual([{ provider: { value: 'openai' }, endpoint: { value: '' } }]);
      expect(sentTo('SaveSettings')).toEqual([]);
      expect(keySourceText()).toBe('Type the API key for the OpenAI API.');
    });

    it('shows the error of an envelope that refuses the Clear, and keeps the dialog open', async () => {
      stub.answers.Settings = JSON.stringify(settingsAnswer('llama3.1'));
      stub.answers.ClearAPIKey = JSON.stringify({ error: 'credentials file /home/u/.config/emod/credentials.json could not be parsed' });
      await requestSettings();

      buttonNamed('Clear').click();
      await flush();

      expect(dialogs()).toHaveLength(1);
      expect(keySourceText()).toBe('credentials file /home/u/.config/emod/credentials.json could not be parsed');
    });

    it('shows the reason when the call to clear fails', async () => {
      stub.answers.Settings = JSON.stringify(settingsAnswer('llama3.1'));
      stub.answers.ClearAPIKey = new Error('the shell did not answer the clear');
      await requestSettings();

      buttonNamed('Clear').click();
      await flush();

      expect(keySourceText()).toBe('the shell did not answer the clear');
    });

    it('gives the AI panel the status after an accepted Clear, so a Clear that turns AI off closes the panel', async () => {
      await mountWithStatus(configuredStatus());
      await requestPanel();
      stub.answers.Settings = JSON.stringify(settingsAnswer('llama3.1'));
      stub.answers.ClearAPIKey = JSON.stringify({ source: '', variable: '', host: 'the Anthropic API' });
      await requestSettings();
      const beforeClear = isPanelOpen();

      stub.answers.Status = JSON.stringify(notConfiguredStatus());
      buttonNamed('Clear').click();
      await flush();

      expect({ beforeClear: beforeClear, afterClear: isPanelOpen() }).toEqual({ beforeClear: true, afterClear: false });
    });

    it('gives the AI panel no status after a Clear that the service refuses', async () => {
      await mountWithStatus(configuredStatus());
      await requestPanel();
      stub.answers.Settings = JSON.stringify(settingsAnswer('llama3.1'));
      stub.answers.ClearAPIKey = JSON.stringify({ error: 'credentials file /home/u/.config/emod/credentials.json could not be parsed' });
      await requestSettings();

      stub.answers.Status = JSON.stringify(notConfiguredStatus());
      buttonNamed('Clear').click();
      await flush();

      expect(isPanelOpen()).toBe(true);
    });
  });

  describe('check', () => {
    it('Check sends the values of the dialog to the service, saves nothing, and shows the answer with its tokens', async () => {
      stub.answers.Settings = JSON.stringify(settingsAnswer('llama3.1'));
      stub.answers.CheckSettings = JSON.stringify({ text: 'Hello there, friend.', input_tokens: 1207, output_tokens: 38 });
      await requestSettings();
      modelField().value = 'qwen2.5';

      buttonNamed('Check').click();
      await flush();

      expect(sentTo('CheckSettings')).toEqual([{
        provider: { value: 'openai' },
        endpoint: { value: '' },
        model: { value: 'qwen2.5' },
        cheap_model: { value: '' },
        effort: { value: '' },
        api_key: { value: '' },
      }]);
      expect(sentTo('SaveSettings')).toEqual([]);
      expect(dialogs()[0].textContent).toContain('Hello there, friend.');
      expect(dialogs()[0].textContent).toMatch(/1207 input[\s\S]*38 output/);
    });

    it('shows the error of an envelope that refuses the check', async () => {
      stub.answers.Settings = JSON.stringify(settingsAnswer('llama3.1'));
      stub.answers.CheckSettings = JSON.stringify({ error: 'an API key is required: set EMOD_AI_API_KEY or ANTHROPIC_API_KEY in the environment' });
      await requestSettings();

      buttonNamed('Check').click();
      await flush();

      expect(dialogs()[0].textContent).toContain('an API key is required: set EMOD_AI_API_KEY or ANTHROPIC_API_KEY in the environment');
    });

    it('shows the reason when the call to check fails', async () => {
      stub.answers.Settings = JSON.stringify(settingsAnswer('llama3.1'));
      stub.answers.CheckSettings = new Error('the shell did not answer the check');
      await requestSettings();

      buttonNamed('Check').click();
      await flush();

      expect(dialogs()[0].textContent).toContain('the shell did not answer the check');
    });

    describe('cancel', () => {
      function heldCheck() {
        let release;
        stub.answers.CheckSettings = new Promise((resolve) => { release = resolve; });

        return release;
      }

      function checkCancels() {
        return stub.calls.filter((call) => call[0] === 'CancelCall' && call[1] === 'CheckSettings').length;
      }

      it('Cancel cancels the held AIService.CheckSettings once, and the answer released after it shows nothing', async () => {
        stub.answers.Settings = JSON.stringify(settingsAnswer('llama3.1'));
        const release = heldCheck();
        await requestSettings();
        buttonNamed('Check').click();
        await flush();

        buttonNamed('Cancel').click();
        release(JSON.stringify({ text: 'Hello from the stopped check.', input_tokens: 5, output_tokens: 2 }));
        await flush();

        expect({ cancels: checkCancels(), text: dialogs()[0].textContent }).toEqual({ cancels: 1, text: expect.stringMatching(/check stopped/i) });
        expect(dialogs()[0].textContent).not.toContain('Hello from the stopped check.');
      });

      it.each([
        ['Close', () => buttonNamed('Close').click()],
        ['Escape', () => document.activeElement.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))],
      ])('a close of the dialog with %s cancels the held AIService.CheckSettings once', async (_, closeDialog) => {
        stub.answers.Settings = JSON.stringify(settingsAnswer('llama3.1'));
        heldCheck();
        await requestSettings();
        buttonNamed('Check').click();
        await flush();

        closeDialog();
        await flush();

        expect({ cancels: checkCancels(), dialogs: dialogs().length }).toEqual({ cancels: 1, dialogs: 0 });
      });

      it('a check that ends with its answer is not cancelled, also by a close of the dialog after it', async () => {
        stub.answers.Settings = JSON.stringify(settingsAnswer('llama3.1'));
        stub.answers.CheckSettings = JSON.stringify({ text: 'Hello there, friend.', input_tokens: 1207, output_tokens: 38 });
        await requestSettings();
        buttonNamed('Check').click();
        await flush();

        buttonNamed('Close').click();
        await flush();

        expect({ checks: sentTo('CheckSettings').length, cancels: checkCancels() }).toEqual({ checks: 1, cancels: 0 });
      });
    });

    describe('the AI panel', () => {
      afterEach(() => {
        document.body.innerHTML = '';
      });

      it('keeps the tokens of the session after a Check, which shows its own tokens', async () => {
        await mountWithStatus(configuredStatus());
        await requestPanel();
        stub.answers.Edit = JSON.stringify({ source: '', diff: '', changes: [], added: [], removed: [], converged: true, attempts: 1, notes: '', usage: { input_tokens: 14210, output_tokens: 5120 } });
        sendInstruction('Add a context for billing');
        await flush();
        stub.answers.Settings = JSON.stringify(settingsAnswer('llama3.1'));
        stub.answers.CheckSettings = JSON.stringify({ text: 'Hello there, friend.', input_tokens: 1207, output_tokens: 38 });
        await requestSettings();

        buttonNamed('Check').click();
        await flush();

        expect(panelLines()).toContain('This session: 14210 input tokens, 5120 output tokens');
      });

      it('still says that each AI call sends the model source to the host after a Check, which sends no part of the model', async () => {
        await mountWithStatus(configuredStatus());
        await requestPanel();
        stub.answers.Settings = JSON.stringify(settingsAnswer('llama3.1'));
        stub.answers.CheckSettings = JSON.stringify({ text: 'Hello there, friend.', input_tokens: 1207, output_tokens: 38 });
        await requestSettings();

        buttonNamed('Check').click();
        await flush();

        expect(panelLines()).toContain('Each AI call sends the model source to localhost:11434.');
      });
    });
  });

  describe('save', () => {
    function refusal() {
      return dialogs()[0].querySelector('[role="alert"]').textContent;
    }

    it('Save sends the values of the dialog to the service, and a save that the service accepts closes the dialog', async () => {
      stub.answers.Settings = JSON.stringify(settingsAnswer('llama3.1'));
      stub.answers.SaveSettings = JSON.stringify(settingsAnswer('qwen2.5'));
      await requestSettings();
      modelField().value = 'qwen2.5';

      buttonNamed('Save').click();
      await flush();

      expect(sentTo('SaveSettings')).toEqual([{
        provider: { value: 'openai' },
        endpoint: { value: '' },
        model: { value: 'qwen2.5' },
        cheap_model: { value: '' },
        effort: { value: '' },
        api_key: { value: '' },
      }]);
      expect(dialogs()).toHaveLength(0);
    });

    it('shows the error of an envelope that refuses the save, and keeps the dialog open', async () => {
      stub.answers.Settings = JSON.stringify(settingsAnswer('llama3.1'));
      stub.answers.SaveSettings = JSON.stringify({ error: 'EMOD_AI_EFFORT has an invalid value "ultra": accepted levels are low, medium, high, xhigh' });
      await requestSettings();

      buttonNamed('Save').click();
      await flush();

      expect(dialogs()).toHaveLength(1);
      expect(refusal()).toBe('EMOD_AI_EFFORT has an invalid value "ultra": accepted levels are low, medium, high, xhigh');
    });

    describe('the AI panel', () => {
      async function save() {
        stub.answers.Settings = JSON.stringify(settingsAnswer('llama3.1'));
        await requestSettings();
        buttonNamed('Save').click();
        await flush();
      }

      afterEach(() => {
        document.body.innerHTML = '';
      });

      it('opens after an accepted Save that turns AI on: the status at mount says AI is not configured, the status after the Save says it is', async () => {
        await mountWithStatus(notConfiguredStatus());
        stub.answers.SaveSettings = JSON.stringify(settingsAnswer('llama3.1'));
        stub.answers.Status = JSON.stringify(configuredStatus());

        await save();

        expect(isPanelOpen()).toBe(true);
      });

      it('stays closed after an accepted Save while AI was already configured', async () => {
        await mountWithStatus(configuredStatus());
        stub.answers.SaveSettings = JSON.stringify(settingsAnswer('llama3.1'));

        await save();

        expect(isPanelOpen()).toBe(false);
      });

      it('stays open after an accepted Save while AI was already configured', async () => {
        await mountWithStatus(configuredStatus());
        await requestPanel();
        stub.answers.SaveSettings = JSON.stringify(settingsAnswer('llama3.1'));

        await save();

        expect(isPanelOpen()).toBe(true);
      });

      it('names the model and the host of the status that the service answers after an accepted Save, in the header of the open panel and in the line that says where the model source goes', async () => {
        await mountWithStatus(configuredStatus());
        await requestPanel();
        stub.answers.Settings = JSON.stringify(settingsAnswer('llama3.1'));
        await requestSettings();
        stub.answers.SaveSettings = JSON.stringify(settingsAnswer('qwen2.5'));
        stub.answers.Status = JSON.stringify(Object.assign(configuredStatus(), { model: 'qwen2.5', host: 'openrouter.ai' }));

        buttonNamed('Save').click();
        await flush();

        expect({ open: isPanelOpen(), lines: panelLines() }).toEqual({
          open: true,
          lines: ['AI', 'openai · qwen2.5 · openrouter.ai', 'Each AI call sends the model source to openrouter.ai.'],
        });
      });

      it('stays closed after a Save that the service refuses, whatever the status says', async () => {
        await mountWithStatus(notConfiguredStatus());
        stub.answers.SaveSettings = JSON.stringify({ error: 'EMOD_AI_PROVIDER has an invalid value "bedrock"' });
        stub.answers.Status = JSON.stringify(configuredStatus());

        await save();

        expect(isPanelOpen()).toBe(false);
      });

      it('lets an accepted Save close the dialog when no AI panel is mounted', async () => {
        vi.resetModules();
        const unmountedStub = await import('./bindings-stub.js');
        const unmountedRuntime = await import('./wails-runtime-stub.js');
        await import('../desktop/platform.desktop.js');
        unmountedStub.answers.Settings = JSON.stringify(settingsAnswer('llama3.1'));
        unmountedStub.answers.SaveSettings = JSON.stringify(settingsAnswer('llama3.1'));
        unmountedStub.answers.Status = JSON.stringify(configuredStatus());
        await unmountedRuntime.listeners['ai:settings-requested']();

        buttonNamed('Save').click();
        await flush();

        expect(dialogs()).toHaveLength(0);
      });

      it('stays closed after a Save whose call fails, whatever the status says', async () => {
        await mountWithStatus(notConfiguredStatus());
        stub.answers.SaveSettings = new Error('the shell did not answer');
        stub.answers.Status = JSON.stringify(configuredStatus());

        await save();

        expect(isPanelOpen()).toBe(false);
      });
    });

    it('shows the reason when the call to save fails, and keeps the dialog open', async () => {
      stub.answers.Settings = JSON.stringify(settingsAnswer('llama3.1'));
      stub.answers.SaveSettings = new Error('the shell did not answer');
      await requestSettings();

      buttonNamed('Save').click();
      await flush();

      expect(dialogs()).toHaveLength(1);
      expect(refusal()).toBe('the shell did not answer');
    });
  });
});
