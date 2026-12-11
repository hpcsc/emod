import { bus } from '../static/bus.js';
import { Severity } from '../static/severity.js';

const STYLE = `
.ai-chat {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin-top: 12px;
}
.ai-chat textarea {
  box-sizing: border-box;
  width: 100%;
  min-height: 5em;
  resize: vertical;
  padding: 6px 8px;
  border: 1px solid #c8c8c8;
  border-radius: 4px;
  background: #fff;
  color: inherit;
  font: inherit;
}
.ai-chat-actions {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}
.ai-chat button {
  padding: 4px 16px;
  border: 1px solid #c8c8c8;
  border-radius: 4px;
  background: #f5f5f5;
  color: inherit;
  font: inherit;
  cursor: pointer;
}
.ai-chat button:hover:enabled {
  background: #ebebeb;
}
.ai-chat button:disabled {
  color: #999;
  cursor: default;
}
.ai-chat-running,
.ai-chat-stopped {
  margin: 0;
  color: #555;
}
.ai-chat-notice {
  margin: 0;
  color: #7d5a00;
}
.ai-chat-attempts p {
  margin: 0;
  overflow-wrap: anywhere;
}
.ai-chat-attempt {
  color: #555;
}
.ai-chat-attempt-finding {
  padding-left: 12px;
}
.ai-chat-error {
  margin: 0;
  padding: 8px 10px;
  border: 1px solid #e6b0aa;
  border-radius: 4px;
  background: #fdedec;
  color: #922b21;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.ai-chat h3 {
  margin: 8px 0 4px;
  font-size: 13px;
}
.ai-chat-focus {
  margin: 0;
  color: #555;
}
.ai-chat-notes {
  margin: 0;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.ai-chat-changes {
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.ai-chat-change {
  overflow-wrap: anywhere;
}
.ai-chat-change-outside {
  color: #9a4d00;
  font-weight: 600;
}
.ai-chat-check p {
  margin: 0 0 2px;
  overflow-wrap: anywhere;
}
.ai-chat-finding-error {
  color: #922b21;
}
.ai-chat-diff {
  overflow-x: auto;
  border: 1px solid #d0d0d0;
  border-radius: 4px;
  background: #fafafa;
  color: #444;
  font-family: "SF Mono", "Fira Code", Menlo, Consolas, monospace;
  font-size: 11px;
  line-height: 1.45;
}
.ai-chat-diff-lines {
  display: inline-block;
  min-width: 100%;
  padding: 4px 0;
}
.ai-chat-diff-lines > div {
  padding: 0 8px;
  white-space: pre;
}
.ai-chat-diff-hunk {
  color: #6f42c1;
  background: #f1f8ff;
}
.ai-chat-diff-added {
  color: #22863a;
  background: #e6ffed;
}
.ai-chat-diff-removed {
  color: #b31d28;
  background: #ffeef0;
}
.ai-chat-diff-no-newline {
  color: #6a737d;
  font-style: italic;
}
`;

const DIFF_LINE_KINDS = { '@': 'hunk', '+': 'added', '-': 'removed', '\\': 'no-newline' };

function mount(container, store, edit, setUndoAvailable) {
  const chat = element('div', { className: 'ai-chat' });
  chat.appendChild(element('style', { textContent: STYLE }));

  const instructionField = element('textarea', {
    rows: 4,
    placeholder: 'Describe the change to the model. Cmd-Enter or Ctrl-Enter sends it.',
  });
  instructionField.setAttribute('aria-label', 'Instruction');
  chat.appendChild(instructionField);

  const actions = element('div', { className: 'ai-chat-actions' });
  const sendButton = element('button', { type: 'button', textContent: 'Send', disabled: true });
  actions.appendChild(sendButton);
  chat.appendChild(actions);
  const cancelButton = element('button', { type: 'button', textContent: 'Cancel' });

  container.appendChild(chat);

  const diagramEditNotice = element('p', {
    className: 'ai-chat-notice',
    textContent: 'Resolve the diagram edit first: the diagram holds an edit that the source panel does not hold.',
  });
  const outOfDateNotice = element('p', {
    className: 'ai-chat-notice',
    textContent: 'Out of date: the source panel no longer holds the text or the file that this proposal was made from.',
  });
  const runAgainButton = button('Run again on the current text', focusCancelAfter(sendAgain));

  let runningCall = null;
  let lastCallNumber = 0;
  let callState = null;
  let latestCall = null;
  let shownAttempts = null;
  let shownProposal = null;
  const acceptedProposals = acceptedProposalsOf(store);

  instructionField.addEventListener('input', showWhichButtonsAreOn);
  instructionField.addEventListener('keydown', function(event) {
    if (event.key === 'Enter' && (event.metaKey || event.ctrlKey)) {
      event.preventDefault();
      sendTypedInstruction();
    }
  });
  sendButton.addEventListener('click', focusCancelAfter(sendTypedInstruction));
  cancelButton.addEventListener('click', stopRunningCall);
  container.addEventListener('keydown', function(event) {
    if (event.key === 'Escape' && runningCall) {
      event.stopPropagation();
      stopRunningCall();
    }
  });
  bus.on('diagram-edit:changed', forThisStore(followDiagramEdit));
  bus.on('source:changed', forThisStore(followSourceChange));
  bus.on('model:updated', forThisStore(followModelUpdate));
  bus.on('model:saved', forThisStore(followSave));

  function forThisStore(follow) {
    return function(event) {
      if (event.store === store) {
        follow(event);
      }
    };
  }

  function canSend() {
    return !runningCall && !diagramEditUnresolved() && instructionField.value.trim() !== '';
  }

  function diagramEditUnresolved() {
    return Boolean(store.unappliedDiagramEdit || store.conflict);
  }

  function showWhichButtonsAreOn() {
    sendButton.disabled = !canSend();
    if (shownProposal) {
      showWhichDecisionsAreOn();
    }
  }

  function showWhichDecisionsAreOn() {
    const outOfDate = shownProposalOutOfDate();
    if (outOfDate) {
      shownProposal.decisionRow.before(outOfDateNotice);
    } else {
      outOfDateNotice.remove();
    }
    if (shownProposal.tryAgainButton) {
      shownProposal.tryAgainButton.disabled = diagramEditUnresolved();
      return;
    }
    shownProposal.acceptButton.disabled = diagramEditUnresolved() || outOfDate;
    if (outOfDate) {
      shownProposal.acceptButton.after(runAgainButton);
      runAgainButton.disabled = diagramEditUnresolved();
    } else {
      runAgainButton.remove();
    }
  }

  function shownProposalOutOfDate() {
    return store.dom.sourceInput.value !== latestCall.source || !sameFile(store.currentFile, latestCall.file);
  }

  function followDiagramEdit() {
    if (diagramEditUnresolved()) {
      actions.after(diagramEditNotice);
    } else {
      diagramEditNotice.remove();
    }
    showWhichButtonsAreOn();
    tellUndoAvailable();
  }

  function followSourceChange() {
    showWhichButtonsAreOn();
    tellUndoAvailable();
  }

  function followModelUpdate() {
    acceptedProposals.endOtherFiles();
    showWhichButtonsAreOn();
    tellUndoAvailable();
  }

  function followSave({ previousFile }) {
    if (latestCall && sameFile(latestCall.file, previousFile)) {
      latestCall.file = store.currentFile;
    }
    acceptedProposals.followSave(previousFile);
    showWhichButtonsAreOn();
    tellUndoAvailable();
  }

  function sendTypedInstruction() {
    if (!canSend()) {
      return undefined;
    }
    return send(instructionField.value);
  }

  function focusCancelAfter(sendFrom) {
    return function() {
      sendFrom();
      cancelButton.focus();
    };
  }

  function send(instruction) {
    removeProposal();
    removeAttempts();
    const call = { number: ++lastCallNumber, instruction: instruction, source: store.dom.sourceInput.value, file: store.currentFile, focus: selectedFocus() };
    latestCall = call;

    return runCall(call, function(signal) {
      return edit(requestOf(call), signal);
    }, showProposal);
  }

  function runCall(call, start, showAnswer) {
    call.controller = new AbortController();
    runningCall = call;
    actions.appendChild(cancelButton);
    showWhichButtonsAreOn();
    showCallState('ai-chat-running', 'The model is working on the instruction…');

    function ifRunning(follow) {
      return function(value) {
        if (runningCall === call) {
          follow(value);
        }
      };
    }

    return new Promise(function(resolve) {
      resolve(start(call.controller.signal));
    }).then(ifRunning(function(answer) {
      if (answer.error) {
        showCallState('ai-chat-error', answer.error);
        return;
      }
      showAnswer(answer);
      removeCallState();
    }), ifRunning(function(err) {
      showCallState('ai-chat-error', err.message || String(err));
    })).catch(ifRunning(function(err) {
      showCallState('ai-chat-error', 'The chat cannot show the answer: ' + (err.message || String(err)));
    })).finally(ifRunning(endRunningCall));
  }

  function stopRunningCall() {
    const call = runningCall;
    endRunningCall();
    showCallState('ai-chat-stopped', 'The call stopped. The model did not change.');
    call.controller.abort();
  }

  function endRunningCall() {
    const cancelHadFocus = document.activeElement === cancelButton;
    runningCall = null;
    cancelButton.remove();
    showWhichButtonsAreOn();
    if (cancelHadFocus) {
      instructionField.focus();
    }
  }

  function requestOf(call) {
    return {
      call_number: call.number,
      instruction: call.instruction,
      source: call.source,
      filename: call.file ? call.file.name : undefined,
      focus: call.focus,
    };
  }

  function selectedFocus() {
    const node = store.nodeById.get(store.interaction.selectedNodeId);

    return node ? { kind: node.type, name: node.label } : undefined;
  }

  function showCallState(className, text) {
    if (!callState) {
      callState = element('p', { role: 'status' });
      chat.appendChild(callState);
    }
    callState.className = className;
    callState.textContent = text;
  }

  function removeCallState() {
    if (callState) {
      callState.remove();
      callState = null;
    }
  }

  function showProposal(proposal) {
    shownProposal = proposalView(proposal, latestCall.focus, {
      accept: function() { acceptProposal(proposal); },
      tryAgain: focusCancelAfter(sendAgain),
      reject: removeProposal,
    });
    chat.appendChild(shownProposal.view);
  }

  function acceptProposal(proposal) {
    if (diagramEditUnresolved() || shownProposalOutOfDate()) {
      showWhichButtonsAreOn();
      return;
    }
    removeProposal();
    const sourceBefore = store.dom.sourceInput.value;
    bus.emit('ai:apply', { store: store, source: proposal.source });
    acceptedProposals.add(sourceBefore, store.dom.sourceInput.value);
    tellUndoAvailable();
  }

  function undo() {
    if (!undoAvailable()) {
      return;
    }
    const undone = acceptedProposals.takeLast();
    bus.emit('ai:apply', { store: store, source: undone.sourceBefore });
  }

  function undoAvailable() {
    return !diagramEditUnresolved() && acceptedProposals.lastIsHeld();
  }

  function tellUndoAvailable() {
    if (setUndoAvailable) {
      setUndoAvailable(undoAvailable());
    }
  }

  function sendAgain() {
    if (!diagramEditUnresolved()) send(latestCall.instruction);
  }

  function removeProposal() {
    if (shownProposal) {
      shownProposal.view.remove();
      shownProposal = null;
    }
  }

  function showAttempt(report) {
    if (!latestCall || report.call_number !== latestCall.number || latestCall.controller.signal.aborted) {
      return;
    }
    if (!shownAttempts) {
      shownAttempts = element('div', { className: 'ai-chat-attempts' });
      if (shownProposal) {
        shownProposal.view.before(shownAttempts);
      } else {
        chat.appendChild(shownAttempts);
      }
    }
    shownAttempts.appendChild(attemptView(report));
  }

  function removeAttempts() {
    if (shownAttempts) {
      shownAttempts.remove();
      shownAttempts = null;
    }
  }

  tellUndoAvailable();

  return { showAttempt: showAttempt, undo: undo };
}

function acceptedProposalsOf(store) {
  let accepted = [];

  return {
    add: function(sourceBefore, sourceAfter) {
      accepted.push({ sourceBefore: sourceBefore, sourceAfter: sourceAfter, file: store.currentFile });
    },
    lastIsHeld: function() {
      const last = accepted[accepted.length - 1];

      return last !== undefined && store.dom.sourceInput.value === last.sourceAfter && sameFile(store.currentFile, last.file);
    },
    takeLast: function() {
      return accepted.pop();
    },
    followSave: function(previousFile) {
      accepted.forEach(function(acceptedProposal) {
        if (sameFile(acceptedProposal.file, previousFile)) {
          acceptedProposal.file = store.currentFile;
        }
      });
    },
    endOtherFiles: function() {
      accepted = accepted.filter(function(acceptedProposal) { return sameFile(acceptedProposal.file, store.currentFile); });
    },
  };
}

function attemptView(report) {
  const view = element('div');
  view.appendChild(element('p', { className: 'ai-chat-attempt', textContent: attemptSummary(report) }));
  report.added.forEach(function(finding) {
    view.appendChild(element('p', { className: 'ai-chat-attempt-finding ai-chat-finding-' + Severity.of(finding), textContent: findingText(finding) }));
  });

  return view;
}

function attemptSummary(report) {
  const attempt = 'attempt ' + report.attempt + ' of ' + report.max_attempts + ': ';
  const findings = report.added.length;
  if (findings === 0) {
    return attempt + 'passes the check';
  }

  return attempt + 'adds ' + findings + (findings === 1 ? ' finding' : ' findings');
}

function proposalView(proposal, focus, decisions) {
  const view = element('div');
  if (focus) {
    view.appendChild(element('p', { className: 'ai-chat-focus', textContent: 'Focus: ' + focus.kind + ' ' + focus.name }));
  }
  view.appendChild(element('h3', { textContent: 'Notes' }));
  const notes = proposal.notes.trim();
  view.appendChild(element('p', { className: 'ai-chat-notes', textContent: notes || 'The model gave no notes.' }));

  if (proposal.source !== '') {
    view.appendChild(element('h3', { textContent: changesHeading(proposal.changes, focus) }));
    view.appendChild(changesView(proposal.changes));
  }

  const newFindings = proposal.added;
  const newErrors = newFindings.filter(function(finding) { return Severity.of(finding) === 'error'; });
  view.appendChild(element('h3', { textContent: 'Check' }));
  view.appendChild(checkView(newFindings, newErrors));

  const tryAgainButton = newErrors.length > 0 ? button('Try Again', decisions.tryAgain) : null;
  const acceptButton = tryAgainButton ? null : button(acceptLabel(newFindings.length), decisions.accept);
  const decisionRow = element('div', { className: 'ai-chat-actions' });
  decisionRow.appendChild(tryAgainButton || acceptButton);
  decisionRow.appendChild(button('Reject', decisions.reject));
  view.appendChild(decisionRow);

  if (proposal.source !== '') {
    view.appendChild(element('h3', { textContent: 'Diff' }));
    view.appendChild(diffView(proposal.diff));
  }

  return { view: view, decisionRow: decisionRow, acceptButton: acceptButton, tryAgainButton: tryAgainButton };
}

function changesHeading(changes, focus) {
  if (!focus || changes.length === 0) {
    return 'Changes';
  }
  const outside = changes.filter(function(change) { return !change.in_focus; }).length;

  return outside === 0 ? 'Changes (all in focus)' : 'Changes (' + outside + ' outside the focus)';
}

function changesView(changes) {
  if (changes.length === 0) {
    return element('p', { textContent: 'The proposal changes no element of the model.' });
  }

  const list = element('div', { className: 'ai-chat-changes' });
  changes.forEach(function(change) {
    const text = change.action + ' ' + change.kind + ' ' + shownName(change.name);
    list.appendChild(change.in_focus
      ? element('div', { className: 'ai-chat-change', textContent: text })
      : element('div', { className: 'ai-chat-change ai-chat-change-outside', textContent: text + ' (outside the focus)' }));
  });

  return list;
}

function shownName(name) {
  return /\s/.test(name) ? '"' + name + '"' : name;
}

function checkView(newFindings, newErrors) {
  const check = element('div', { className: 'ai-chat-check' });
  if (newFindings.length === 0) {
    check.appendChild(element('p', { textContent: 'Passes the check.' }));
    return check;
  }

  const listed = newErrors.length > 0 ? newErrors : newFindings;
  const summary = newErrors.length > 0
    ? 'The proposal adds ' + Severity.buildCountText(newErrors) + ', so it cannot be accepted. Try Again asks the model again.'
    : 'New findings: ' + Severity.buildCountText(newFindings) + '.';
  check.appendChild(element('p', { textContent: summary }));
  Severity.sortMostSevereFirst(listed).forEach(function(finding) {
    check.appendChild(element('p', { className: 'ai-chat-finding-' + Severity.of(finding), textContent: findingText(finding) }));
  });

  return check;
}

function findingText(finding) {
  const where = [finding.line ? 'Line ' + finding.line : '', Severity.of(finding), finding.rule].filter(Boolean).join(' · ');

  return where + ': ' + finding.message;
}

function acceptLabel(newFindings) {
  if (newFindings === 0) {
    return 'Accept';
  }

  return 'Accept with ' + newFindings + (newFindings === 1 ? ' new finding' : ' new findings');
}

function button(name, onClick) {
  const created = element('button', { type: 'button', textContent: name });
  created.addEventListener('click', onClick);

  return created;
}

function diffView(diff) {
  const lines = diff.split('\n');
  if (lines[lines.length - 1] === '') {
    lines.pop();
  }
  if (lines.length === 0) {
    return element('p', { textContent: 'The proposal changes no line of the model source.' });
  }

  const shown = element('div', { className: 'ai-chat-diff' });
  const linesView = element('div', { className: 'ai-chat-diff-lines' });
  lines.forEach(function(line) {
    linesView.appendChild(element('div', { className: 'ai-chat-diff-' + (DIFF_LINE_KINDS[line[0]] || 'context'), textContent: line }));
  });
  shown.appendChild(linesView);

  return shown;
}

function sameFile(a, b) {
  if (!a || !b) {
    return !a && !b;
  }

  return a.path === b.path && a.name === b.name;
}

function element(tag, properties) {
  return Object.assign(document.createElement(tag), properties);
}

export const AIChat = {
  mount,
};
