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
`;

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
    showCallState('ai-chat-running', 'The model is working on the instruction…');

    return new Promise(function(resolve) {
      resolve(edit(requestOf(instructionField.value)));
    }).then(function(answer) {
      if (answer.error) {
        showCallState('ai-chat-error', answer.error);
        return;
      }
      removeCallState();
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
    };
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
}

function element(tag, properties) {
  return Object.assign(document.createElement(tag), properties);
}

export const AIChat = {
  mount,
};
