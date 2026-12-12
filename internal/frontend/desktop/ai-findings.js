import { UI } from '../static/ui.js';
import { bus } from '../static/bus.js';

const LABEL = 'AI';

function mount(store, moveFindings) {
  let reviewed = null;
  let shown = null;
  let moving = false;

  bus.on('source:changed', moveToPanelText);
  bus.on('model:updated', dropForAnotherModel);
  bus.on('model:saved', followSave);

  function recordReview(source) {
    reviewed = { source: source, file: store.currentFile };
  }

  function show(reviewReport) {
    if (!samePath(reviewed.file, store.currentFile)) {
      return;
    }
    shown = { findings: reviewReport.findings, file: reviewed.file, placedIn: reviewed.source, refusedIn: null };
    UI.setAddedDiagnostics(store, shown.findings.map(addedDiagnosticOf));
    UI.setAddedMarks(store, addedMarksOf(shown.findings));
    moveToPanelText();
  }

  function dropForAnotherModel() {
    if (shown && !samePath(shown.file, store.currentFile)) {
      shown = null;
      UI.setAddedDiagnostics(store, [], { reopen: false });
      UI.setAddedMarks(store, []);
    }
  }

  function followSave({ previousFile }) {
    if (reviewed && samePath(reviewed.file, previousFile)) {
      reviewed.file = store.currentFile;
    }
    if (shown) {
      shown.file = store.currentFile;
    }
  }

  function moveToPanelText() {
    const source = store.dom.sourceInput.value;
    if (moving || !shown || shown.findings.length === 0 || source === shown.placedIn || source === shown.refusedIn) {
      return;
    }
    const call = { shown: shown, source: source, file: shown.file, findings: shown.findings };
    moving = true;
    moveFindings(moveRequestOf(call)).then(function(moved) {
      followMove(call, moved);
    }, function(err) {
      followMove(call, { error: err.message || String(err) });
    });
  }

  function followMove(call, moved) {
    moving = false;
    if (call.shown === shown && store.dom.sourceInput.value === call.source) {
      if (moved.error) {
        shown.refusedIn = call.source;
      } else {
        shown.findings = moved.findings;
        shown.placedIn = call.source;
        UI.setAddedDiagnostics(store, shown.findings.map(addedDiagnosticOf), { reopen: false });
        UI.setAddedMarks(store, addedMarksOf(shown.findings));
      }
    }
    moveToPanelText();
  }

  function moveRequestOf(call) {
    return {
      source: call.source,
      filename: call.file ? call.file.name : undefined,
      findings: call.findings,
    };
  }

  return { recordReview: recordReview, show: show };
}

function addedDiagnosticOf(finding) {
  return {
    file: finding.file,
    line: finding.line,
    column: finding.column,
    severity: finding.severity,
    message: finding.message,
    rule_name: finding.rule_name,
    label: LABEL,
    detail: 'confidence ' + finding.confidence.toFixed(2),
  };
}

function addedMarksOf(findings) {
  const marks = [];
  findings.forEach(function(finding) {
    const marked = marks.some(function(mark) {
      return mark.line === finding.node_line && mark.column === finding.node_column;
    });
    if (!marked) {
      marks.push({ line: finding.node_line, column: finding.node_column, text: LABEL });
    }
  });

  return marks;
}

function samePath(a, b) {
  if (!a || !b) {
    return !a && !b;
  }

  return a.path === b.path;
}

export const AIFindings = {
  mount,
};
