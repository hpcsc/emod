let isReady = false;
let readyResolve;
let readyReject;

const ready = new Promise((resolve, reject) => {
  readyResolve = resolve;
  readyReject = reject;
});

let worker;
let lastCall = 0;
const waitingCalls = new Map();

function startWorker() {
  try {
    worker = new Worker(new URL('./wasm-worker.js', import.meta.url), { type: 'module' });
  } catch (err) {
    readyReject(new Error('WASM initialization failed: ' + (err.message || err)));
    return;
  }

  worker.onmessage = function(e) {
    const message = e.data;
    if (message.id === undefined) {
      if (message.started) {
        isReady = true;
        readyResolve();
      } else {
        readyReject(new Error('WASM initialization failed: ' + message.error));
      }
      return;
    }
    const waiting = waitingCalls.get(message.id);
    waitingCalls.delete(message.id);
    if (message.error !== undefined) {
      waiting.reject(new Error(message.error));
    } else {
      waiting.resolve(message.output);
    }
  };

  worker.onerror = function(e) {
    readyReject(new Error('WASM initialization failed: ' + (e.message || 'the worker did not load')));
  };
}

startWorker();

function callWasm(name, input) {
  return new Promise(function(resolve, reject) {
    lastCall++;
    waitingCalls.set(lastCall, { resolve: resolve, reject: reject });
    worker.postMessage({ id: lastCall, name: name, input: input });
  }).then(function(output) {
    return JSON.parse(output);
  });
}

function parseEmod(source, filename) {
  if (!isReady) {
    return Promise.reject(new Error('WASM not ready yet'));
  }
  return callWasm('parseEmod', JSON.stringify({ source: source, filename: filename }));
}

function exportEmod(diagram) {
  if (!isReady) {
    return Promise.reject(new Error('WASM not ready yet'));
  }
  return callWasm('exportEmod', JSON.stringify(diagram)).then(function(result) {
    if (result.error) {
      throw new Error(result.error);
    }
    return result.emod;
  });
}

function applyDiagram(source, filename, diagram) {
  if (!isReady) {
    return Promise.reject(new Error('WASM not ready yet'));
  }
  return callWasm('applyDiagram', JSON.stringify({ source: source, filename: filename, diagram: diagram })).then(function(result) {
    if (result.error) {
      throw new Error(result.error);
    }
    return result;
  });
}

function tokenizeEmod(source) {
  if (!isReady) {
    return Promise.reject(new Error('WASM not ready yet'));
  }
  return callWasm('tokenizeEmod', JSON.stringify({ source: source })).then(function(result) {
    if (result.error) {
      throw new Error(result.error);
    }
    return result;
  });
}

// Naming the files and reading one are separate so a caller can refuse a drop
// by name without paying for its contents, and every file is answered because
// which of them to open is the caller's choice.
//
// A read answers the same thing a host that opened a file answers — the file, or
// the reason there is none — so one routine opens a dropped model and a chosen
// one. It never rejects, because a reason is one of the answers. path is always
// empty here: a file the browser hands over through a drop is content without a
// location, which is why the browser build can only ever offer a model back as a
// download.
function droppedFiles(dataTransfer) {
  return Array.from(dataTransfer.files).map(function(file) {
    return {
      name: file.name,
      read: function() {
        return new Promise(function(resolve) {
          const reader = new FileReader();
          reader.onload = function(e) {
            resolve({ name: file.name, path: '', content: e.target.result });
          };
          reader.onerror = function() { resolve({ error: 'Failed to read file' }); };
          reader.readAsText(file);
        });
      },
    };
  });
}

// A browser can only offer the file back as a download, so suggestedName is
// all the say the caller gets over where it lands and the returned promise
// says the download started, never that it was kept. A host able to write to a
// path is handed one; there is none here, which is why the answer names no file
// for the caller to adopt as its own.
function saveFile(suggestedName, content) {
  const url = URL.createObjectURL(new Blob([content], { type: "text/plain" }));
  const a = document.createElement("a");
  a.href = url;
  a.download = suggestedName;
  document.body.appendChild(a);
  a.click();
  document.body.removeChild(a);
  URL.revokeObjectURL(url);
  return Promise.resolve();
}

function setWindowTitle(title) {
  document.title = title;
}

// A page has no window of its own to mark, and marking the tab would announce
// work the browser viewer offers no way to keep: it cannot write back to the
// file a drop came from, only offer the model as a download.
function setWindowModified() {}

// A page keeps no list of what it has opened: nothing in a browser can open a
// file by its location, and a file a drop hands over carries none to remember.
// The registration is accepted and does nothing, the way the marker is.
function rememberOpenedFile() {
  return Promise.resolve();
}

// Nor does a page have a file to watch: no file it opens has a location, so no
// other program's write to one can ever be found. The request is accepted and
// does nothing, the way the recording is.
function watchOpenFile() {
  return Promise.resolve();
}

// Nothing here can offer a Save that writes where the edits came from, so there
// is no question worth asking: the answer is the one the browser viewer has
// always acted on, and a drop replaces the model exactly as it did.
function resolveUnsavedEdits() {
  return Promise.resolve('discard');
}

// Nor is this question ever reached, because nothing here reports a change on
// disk. Were it reached, keeping the page's version is the answer that loses
// nothing: the file on disk is still there.
function resolveExternalChange() {
  return Promise.resolve('keep');
}

// Nothing in a browser opens a file on the user's behalf. What a page can reach
// arrives through the drop handler, which yields contents and never a location,
// so this registers a handler that stays uncalled rather than being unfinished.
function onFileOpened() {}

// Nor does anything push a drop at the page: a browser delivers one to the
// page's own listener, which reads it through droppedFiles. As with
// onFileOpened the handler is accepted and never called, so the shared viewer
// registers the same way whatever it runs on.
function onFilesDropped() {}

// Nor does anything in a browser ask the page to save: there is no menu bar and
// no shell behind one. As with onFileOpened the handler is accepted and never
// called, so the shared viewer registers the same way whatever it runs on.
function onSaveRequested() {}

// Closing a tab is the browser's to refuse, through its own unload prompt, and
// a page cannot answer one asynchronously — so nothing here ever asks.
function onLeaveRequested() {}

// Nor is anything watched here for another program's writes, because no file
// a page opens has a location. As with onFileOpened the handler is accepted and
// never called, so the shared viewer registers the same way whatever it runs on.
function onOpenFileChanged() {}

// The CLI's server substitutes this global into the page before the frontend
// loads, so it is already there by the time anything asks; the promise is for
// the hosts that have to go and fetch their state instead.
function initialState() {
  if (typeof INITIAL_DATA === 'undefined' || INITIAL_DATA === null) {
    return Promise.resolve(null);
  }
  return Promise.resolve(INITIAL_DATA);
}

function mountAiPanel() {}

export { parseEmod, exportEmod, applyDiagram, tokenizeEmod, droppedFiles, saveFile, setWindowTitle, setWindowModified, rememberOpenedFile, watchOpenFile, resolveUnsavedEdits, resolveExternalChange, onFileOpened, onFilesDropped, onSaveRequested, onLeaveRequested, onOpenFileChanged, initialState, mountAiPanel, ready, isReady };
