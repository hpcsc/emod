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
.ai-chat-running {
  margin: 0;
  color: #555;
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

function mount(container, store, edit) {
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

  container.appendChild(chat);

  let calling = false;
  let callState = null;
  let shownProposal = null;

  instructionField.addEventListener('input', showWhetherSendIsOn);
  instructionField.addEventListener('keydown', function(event) {
    if (event.key === 'Enter' && (event.metaKey || event.ctrlKey)) {
      event.preventDefault();
      send();
    }
  });
  sendButton.addEventListener('click', send);

  function canSend() {
    return !calling && instructionField.value.trim() !== '';
  }

  function showWhetherSendIsOn() {
    sendButton.disabled = !canSend();
  }

  function send() {
    if (!canSend()) {
      return undefined;
    }
    calling = true;
    showWhetherSendIsOn();
    removeProposal();
    showCallState('ai-chat-running', 'The model is working on the instruction…');
    const request = requestOf(instructionField.value);

    return new Promise(function(resolve) {
      resolve(edit(request));
    }).then(function(answer) {
      if (answer.error) {
        showCallState('ai-chat-error', answer.error);
        return;
      }
      removeCallState();
      showProposal(answer, request.focus);
    }, function(err) {
      showCallState('ai-chat-error', err.message || String(err));
    }).finally(function() {
      calling = false;
      showWhetherSendIsOn();
    });
  }

  function requestOf(instruction) {
    return {
      instruction: instruction,
      source: store.dom.sourceInput.value,
      filename: store.currentFile ? store.currentFile.name : undefined,
      focus: selectedFocus(),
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

  function showProposal(proposal, focus) {
    shownProposal = proposalView(proposal, focus, removeProposal);
    chat.appendChild(shownProposal);
  }

  function removeProposal() {
    if (shownProposal) {
      shownProposal.remove();
      shownProposal = null;
    }
  }
}

function proposalView(proposal, focus, reject) {
  const view = element('div');
  if (focus) {
    view.appendChild(element('p', { className: 'ai-chat-focus', textContent: 'Focus: ' + focus.kind + ' ' + focus.name }));
  }
  view.appendChild(element('h3', { textContent: 'Notes' }));
  const notes = proposal.notes.trim();
  view.appendChild(element('p', { className: 'ai-chat-notes', textContent: notes || 'The model gave no notes.' }));

  view.appendChild(element('h3', { textContent: changesHeading(proposal.changes, focus) }));
  view.appendChild(changesView(proposal.changes));

  const decision = element('div', { className: 'ai-chat-actions' });
  const rejectButton = element('button', { type: 'button', textContent: 'Reject' });
  rejectButton.addEventListener('click', reject);
  decision.appendChild(rejectButton);
  view.appendChild(decision);

  view.appendChild(element('h3', { textContent: 'Diff' }));
  view.appendChild(diffView(proposal.diff));

  return view;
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

function element(tag, properties) {
  return Object.assign(document.createElement(tag), properties);
}

export const AIChat = {
  mount,
};
