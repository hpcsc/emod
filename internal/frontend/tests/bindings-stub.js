// Stands in for the bindings `wails3 generate bindings` writes into the desktop
// app's assembled frontend. platform.desktop.js reaches them at ../bindings/,
// which resolves only once the build has copied that module into static/ with
// the generated tree beside it — so from the source tree the module cannot load
// at all without this. vitest.config.js aliases the generated path here.
// Tests drive these: whatever a test assigns to `answers` is what the binding
// returns, and `calls` records what the desktop platform sent across.
export const calls = [];
export const answers = {
  ParseEmod: '{}', ExportJSON: '{}', ExportEmod: '{}', ApplyDiagram: '{}', TokenizeEmod: '{}', Read: '{}', Write: '{}',
  SetModified: undefined, Record: undefined, Open: '{}', Take: '', Watch: undefined, Stop: undefined, Settings: '{}', SaveSettings: '{}', Status: '{}', CheckSettings: '{}',
  APIKeySource: '{}', ClearAPIKey: '{}', Edit: '{}', Ask: '{}', Review: '{}', MoveFindings: '{}', SetUndoAvailable: undefined,
};

export const ModelService = {
  ParseEmod: (arg) => { calls.push(['ParseEmod', arg]); return Promise.resolve(answers.ParseEmod); },
  ExportJSON: (arg) => { calls.push(['ExportJSON', arg]); return Promise.resolve(answers.ExportJSON); },
  ExportEmod: (arg) => { calls.push(['ExportEmod', arg]); return Promise.resolve(answers.ExportEmod); },
  ApplyDiagram: (arg) => { calls.push(['ApplyDiagram', arg]); return Promise.resolve(answers.ApplyDiagram); },
  TokenizeEmod: (arg) => { calls.push(['TokenizeEmod', arg]); return Promise.resolve(answers.TokenizeEmod); },
};

export const FileService = {
  Read: (arg) => { calls.push(['Read', arg]); return Promise.resolve(answers.Read); },
  Write: (path, content) => { calls.push(['Write', path, content]); return Promise.resolve(answers.Write); },
};

// Take stays out of `calls` because it is asked rather than sent: every other
// entry there is a gesture reaching the shell, and the two describes that drive
// Take assert on what was delivered and what was read. An Error rejects the take
// the way the other bindings reject theirs.
export const OpenRequests = {
  Take: () => (answers.Take instanceof Error
    ? Promise.reject(answers.Take)
    : Promise.resolve(answers.Take)),
};

// SetModified is driven through the same bag as every other binding, the way
// the sibling runtime stub does: an Error rejects the call, a promise holds it
// open until the test releases it, and anything else resolves at once.
// `calls` records what was sent, which for a binding is not the same question
// as what arrived: the shell serves each call its own goroutine, so two in
// flight at once land in whichever order they finish. `landed` is that second
// order, and it is the only one a test can hold the frontend to.
export const landed = [];

export const WindowService = {
  SetModified: (modified) => {
    calls.push(['SetModified', modified]);
    const answer = answers.SetModified;
    if (answer instanceof Error) {
      return Promise.reject(answer);
    }
    const held = answer instanceof Promise ? answer : Promise.resolve();

    return held.then(() => { landed.push(modified); });
  },
};

// Record is driven the same way as SetModified, and for the same reason keeps
// its own landing order: `recorded` is the sequence of paths as the shell would
// hold them, which is the only order a test can hold the frontend to.
export const recorded = [];

export const RecentFiles = {
  Open: (path) => {
    calls.push(['Open', path]);
    return answers.Open instanceof Error ? Promise.reject(answers.Open) : Promise.resolve(answers.Open);
  },
  Record: (path) => {
    calls.push(['Record', path]);
    const answer = answers.Record;
    if (answer instanceof Error) {
      return Promise.reject(answer);
    }
    const held = answer instanceof Promise ? answer : Promise.resolve();

    return held.then(() => { recorded.push(path); });
  },
};

// Watch and Stop are driven the same way as Record, and keep their own landing
// order for the same reason: `watched` is the sequence of requests as the shell
// would hold them, a path for a Watch and '' for a Stop.
export const watched = [];

function watchRequest(name, request, answer) {
  calls.push(request === '' ? [name] : [name, request]);
  if (answer instanceof Error) {
    return Promise.reject(answer);
  }
  const held = answer instanceof Promise ? answer : Promise.resolve();

  return held.then(() => { watched.push(request); });
}

export const OpenFileWatch = {
  Watch: (path) => watchRequest('Watch', path, answers.Watch),
  Stop: () => watchRequest('Stop', '', answers.Stop),
};

export const undoAvailableLanded = [];

// Wails rejects a cancelled binding call at once and drops its late answer.
function cancellableCall(name, arg) {
  calls.push([name, arg]);
  const answer = answers[name];
  let rejectCall;
  const call = new Promise((resolve, reject) => {
    rejectCall = reject;
    (answer instanceof Error ? Promise.reject(answer) : Promise.resolve(answer)).then(resolve, reject);
  });
  call.cancel = () => {
    calls.push(['CancelCall', name]);
    rejectCall(new Error('the binding call was cancelled'));
  };

  return call;
}

export const AIService = {
  SetUndoAvailable: (available) => {
    calls.push(['SetUndoAvailable', available]);
    const answer = answers.SetUndoAvailable;
    if (answer instanceof Error) {
      return Promise.reject(answer);
    }
    const held = answer instanceof Promise ? answer : Promise.resolve();

    return held.then(() => { undoAvailableLanded.push(available); });
  },
  Settings: () => {
    calls.push(['Settings']);
    return answers.Settings instanceof Error ? Promise.reject(answers.Settings) : Promise.resolve(answers.Settings);
  },
  SaveSettings: (arg) => {
    calls.push(['SaveSettings', arg]);
    return answers.SaveSettings instanceof Error ? Promise.reject(answers.SaveSettings) : Promise.resolve(answers.SaveSettings);
  },
  Status: () => {
    calls.push(['Status']);
    return answers.Status instanceof Error ? Promise.reject(answers.Status) : Promise.resolve(answers.Status);
  },
  CheckSettings: (arg) => cancellableCall('CheckSettings', arg),
  APIKeySource: (arg) => {
    calls.push(['APIKeySource', arg]);
    return answers.APIKeySource instanceof Error ? Promise.reject(answers.APIKeySource) : Promise.resolve(answers.APIKeySource);
  },
  ClearAPIKey: (arg) => {
    calls.push(['ClearAPIKey', arg]);
    return answers.ClearAPIKey instanceof Error ? Promise.reject(answers.ClearAPIKey) : Promise.resolve(answers.ClearAPIKey);
  },
  Edit: (arg) => cancellableCall('Edit', arg),
  Ask: (arg) => cancellableCall('Ask', arg),
  Review: (arg) => cancellableCall('Review', arg),
  MoveFindings: (arg) => {
    calls.push(['MoveFindings', arg]);
    return answers.MoveFindings instanceof Error ? Promise.reject(answers.MoveFindings) : Promise.resolve(answers.MoveFindings);
  },
};
