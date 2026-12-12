import { UI } from '../static/ui.js';

const LABEL = 'AI';

function mount(store) {
  let reviewed = null;

  function show(reviewReport, sentForReview) {
    reviewed = sentForReview;
    UI.setAddedDiagnostics(store, reviewReport.findings.map(addedDiagnosticOf));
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
