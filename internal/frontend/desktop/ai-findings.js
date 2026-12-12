import { UI } from '../static/ui.js';
import { bus } from '../static/bus.js';

const LABEL = 'AI';

function mount(store, moveFindings) {
  let shown = null;
  let moving = false;

  bus.on('source:changed', moveToPanelText);

  function show(reviewReport, reviewed) {
    shown = { findings: reviewReport.findings, file: reviewed.file, placedIn: reviewed.source, refusedIn: null };
    UI.setAddedDiagnostics(store, shown.findings.map(addedDiagnosticOf));
    moveToPanelText();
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

  return { show: show };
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

export const AIFindings = {
  mount,
};
