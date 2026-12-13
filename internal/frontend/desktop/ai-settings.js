const PROVIDERS = ['anthropic', 'openai'];

const PROVIDER_FIELD = { key: 'provider', label: 'Provider', choices: PROVIDERS };

const FIELDS = [
  { key: 'endpoint', label: 'Endpoint', providers: PROVIDERS },
  { key: 'model', label: 'Model', providers: PROVIDERS },
  { key: 'cheap_model', label: 'Cheap model', providers: PROVIDERS },
  { key: 'effort', label: 'Effort', providers: PROVIDERS, choices: ['low', 'medium', 'high', 'xhigh'] },
  { key: 'credential_command', label: 'Credential command', providers: PROVIDERS },
];

const STYLE = `
.ai-settings-backdrop {
  position: fixed;
  inset: 0;
  z-index: 2500;
  display: flex;
  align-items: center;
  justify-content: center;
  background: rgba(0,0,0,0.35);
}
.ai-settings {
  width: min(440px, calc(100% - 32px));
  max-height: calc(100% - 32px);
  overflow: auto;
  box-sizing: border-box;
  padding: 16px 18px;
  border: 1px solid #d0d0d0;
  border-radius: 8px;
  background: #fff;
  color: #222;
  font-size: 13px;
  box-shadow: 0 8px 24px rgba(0,0,0,0.25);
}
.ai-settings:focus {
  outline: none;
}
.ai-settings h2 {
  margin: 0 0 14px;
  font-size: 15px;
}
.ai-settings label {
  display: grid;
  grid-template-columns: 96px 1fr;
  align-items: center;
  column-gap: 10px;
  margin-bottom: 10px;
}
.ai-settings label[hidden] {
  display: none;
}
.ai-settings input[readonly] {
  background: #f3f3f3;
  color: #555;
}
.ai-settings-variable,
.ai-settings-key-source {
  grid-column: 2;
  margin-top: 3px;
  color: #666;
  font-size: 11px;
  overflow-wrap: anywhere;
}
.ai-settings-key-source.failed {
  color: #922b21;
}
.ai-settings-variable code,
.ai-settings-key-source code {
  font-family: "SF Mono", "Fira Code", Menlo, Consolas, monospace;
}
.ai-settings-api-key-entry {
  display: flex;
  gap: 6px;
  min-width: 0;
}
.ai-settings-api-key-entry input {
  flex: 1;
}
.ai-settings-error {
  margin: 0;
  padding: 8px 10px;
  border: 1px solid #e6b0aa;
  border-radius: 4px;
  background: #fdedec;
  color: #922b21;
  overflow-wrap: anywhere;
}
.ai-settings input,
.ai-settings select {
  min-width: 0;
  padding: 4px 6px;
  border: 1px solid #c8c8c8;
  border-radius: 4px;
  background: #fff;
  color: inherit;
  font: inherit;
}
.ai-settings-note,
.ai-settings-answer {
  margin: 0 0 10px;
  padding: 8px 10px;
  border: 1px solid #d0d0d0;
  border-radius: 4px;
  background: #f5f5f5;
  color: #444;
  max-height: 9em;
  overflow: auto;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.ai-settings-answer {
  border-color: #b7d7c0;
  background: #eef7f0;
  color: #1e5631;
}
.ai-settings-actions {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  margin-top: 16px;
}
.ai-settings button {
  padding: 4px 16px;
  border: 1px solid #c8c8c8;
  border-radius: 4px;
  background: #f5f5f5;
  color: inherit;
  font: inherit;
  cursor: pointer;
}
.ai-settings button:hover {
  background: #ebebeb;
}
`;

let openedDialog = null;

function openDialog(settings, status, service) {
  if (openedDialog) {
    openedDialog.close();
  }
  openedDialog = addDialog(settings, status, service);
}

function addDialog(settings, status, service) {
  const focusBefore = document.activeElement;

  const backdrop = element('div', { className: 'ai-settings-backdrop' });
  backdrop.appendChild(element('style', { textContent: STYLE }));

  const dialog = element('div', { className: 'ai-settings', tabIndex: -1 });
  dialog.setAttribute('role', 'dialog');
  dialog.setAttribute('aria-modal', 'true');
  dialog.setAttribute('aria-labelledby', 'ai-settings-title');
  dialog.appendChild(element('h2', { id: 'ai-settings-title', textContent: 'AI settings' }));
  backdrop.appendChild(dialog);

  let controls = null;
  if (settings.error) {
    dialog.appendChild(element('p', { className: 'ai-settings-error', textContent: settings.error }));
  } else {
    const apiKey = apiKeyRow();
    controls = addFields(dialog, settings, apiKey);
    const showLatest = addAPIKeySource(dialog, status, controls, apiKey, service);
    addClearButton(apiKey, controls, service, showLatest);
  }

  const actions = element('div', { className: 'ai-settings-actions' });
  dialog.appendChild(actions);
  let stopCheck = function() {};
  if (controls) {
    stopCheck = addCheckButton(dialog, actions, controls, service);
    addSaveButton(dialog, actions, controls, service, close);
  }
  const closeButton = element('button', { type: 'button', textContent: 'Close' });
  closeButton.addEventListener('click', close);
  actions.appendChild(closeButton);

  function keepKey(event) {
    event.stopPropagation();
    if (event.key === 'Escape') {
      close();
    }
  }

  function keepFocus(event) {
    if (!backdrop.contains(event.target)) {
      dialog.focus();
    }
  }

  document.addEventListener('keydown', keepKey, true);
  document.addEventListener('focusin', keepFocus, true);
  document.body.appendChild(backdrop);
  (dialog.querySelector('input, select') || dialog).focus();

  let closed = false;

  function close() {
    if (closed) {
      return;
    }
    closed = true;
    stopCheck();
    document.removeEventListener('keydown', keepKey, true);
    document.removeEventListener('focusin', keepFocus, true);
    backdrop.remove();
    openedDialog = null;
    focusBefore.focus();
  }

  return { close: close };
}

function addCheckButton(dialog, actions, controls, service) {
  const checkButton = element('button', { type: 'button', textContent: 'Check' });
  checkButton.addEventListener('click', check);
  actions.appendChild(checkButton);
  const cancelButton = element('button', { type: 'button', textContent: 'Cancel' });
  cancelButton.addEventListener('click', stopCheck);

  let runningCheck = null;
  let result = null;
  let edits = 0;

  dialog.addEventListener('input', fieldsChanged);
  dialog.addEventListener('change', fieldsChanged);

  function fieldsChanged() {
    edits++;
    if (!runningCheck && result) {
      result.remove();
      result = null;
    }
  }

  function check() {
    if (runningCheck) {
      return undefined;
    }
    const thisCheck = { controller: new AbortController() };
    runningCheck = thisCheck;
    checkButton.after(cancelButton);
    const editsAtCheck = edits;
    showResult('ai-settings-note', 'Checking the settings with one small request…');

    function ifRunning(follow) {
      return function(value) {
        if (runningCheck === thisCheck) {
          follow(value);
        }
      };
    }

    return service.checkSettings(valuesOf(controls), thisCheck.controller.signal).then(ifRunning(function(checked) {
      showResultOfCheck(editsAtCheck, 'ai-settings-answer', 'The model answered: ' + checked.text +
        '\nTokens: ' + checked.input_tokens + ' input, ' + checked.output_tokens + ' output.');
    }), ifRunning(function(err) {
      showResultOfCheck(editsAtCheck, 'ai-settings-error', err.message || String(err));
    })).finally(ifRunning(endCheck));
  }

  function stopCheck() {
    const stopped = runningCheck;
    if (!stopped) {
      return;
    }
    endCheck();
    showResult('ai-settings-note', 'The check stopped.');
    stopped.controller.abort();
  }

  function endCheck() {
    const cancelHadFocus = document.activeElement === cancelButton;
    runningCheck = null;
    cancelButton.remove();
    if (cancelHadFocus) {
      checkButton.focus();
    }
  }

  function showResultOfCheck(editsAtCheck, className, text) {
    if (edits !== editsAtCheck) {
      showResult('ai-settings-note', 'The fields changed while the check ran. Press Check to check them.');
      return;
    }
    showResult(className, text);
  }

  function showResult(className, text) {
    if (!result) {
      result = element('p', { role: 'status' });
      dialog.insertBefore(result, actions);
    }
    result.className = className;
    result.textContent = text;
  }

  return stopCheck;
}

function addSaveButton(dialog, actions, controls, service, close) {
  const saveButton = element('button', { type: 'button', textContent: 'Save' });
  saveButton.addEventListener('click', save);
  actions.appendChild(saveButton);

  let saving = false;
  let refusal = null;

  function save() {
    if (saving) {
      return undefined;
    }
    saving = true;

    return service.saveSettings(valuesOf(controls)).then(close, function(err) {
      showRefusal(err.message || String(err));
    }).finally(function() {
      saving = false;
    });
  }

  function showRefusal(message) {
    if (!refusal) {
      refusal = element('p', { className: 'ai-settings-error', role: 'alert' });
      dialog.insertBefore(refusal, actions);
    }
    refusal.textContent = message;
  }
}

function addFields(dialog, settings, apiKey) {
  const provider = fieldRow(PROVIDER_FIELD, settings.provider);
  dialog.appendChild(provider.row);

  const rows = FIELDS.map(function(field) {
    const added = fieldRow(field, settings[field.key]);
    dialog.appendChild(added.row);

    return { field: field, row: added.row, control: added.control };
  });

  dialog.appendChild(apiKey.row);

  function showFieldsOfChosenProvider() {
    const chosen = chosenProvider(provider.control, settings);
    rows.forEach(function(entry) {
      entry.row.hidden = entry.field.providers.indexOf(chosen) === -1;
      showDefault(entry.control, settings[entry.field.key].defaults[chosen]);
    });
    apiKey.row.hidden = PROVIDERS.indexOf(chosen) === -1;
  }
  provider.control.addEventListener('change', showFieldsOfChosenProvider);
  showFieldsOfChosenProvider();

  const controls = { provider: provider.control };
  rows.forEach(function(entry) {
    controls[entry.field.key] = entry.control;
  });
  controls.api_key = apiKey.control;

  return controls;
}

function apiKeyRow() {
  const label = element('label');
  label.appendChild(element('span', { textContent: 'API key' }));
  const entry = element('span', { className: 'ai-settings-api-key-entry' });
  const fieldControl = element('input', {
    type: 'password',
    name: 'api_key',
    value: '',
    spellcheck: false,
    autocomplete: 'off',
  });
  entry.appendChild(fieldControl);
  label.appendChild(entry);
  const sourceLine = element('span', { className: 'ai-settings-key-source' });
  sourceLine.setAttribute('role', 'status');
  label.appendChild(sourceLine);

  return { row: label, entry: entry, control: fieldControl, sourceLine: sourceLine };
}

function addAPIKeySource(dialog, status, controls, apiKey, service) {
  let asked = 0;

  function showLatest(call) {
    asked++;
    const askedAt = asked;

    return call.then(function(keySource) {
      if (askedAt === asked) {
        showKeySource(keySource);
      }
    }, function(err) {
      if (askedAt === asked) {
        apiKey.sourceLine.className = 'ai-settings-key-source failed';
        apiKey.sourceLine.textContent = err.message || String(err);
      }
    });
  }

  function askSource() {
    return showLatest(service.apiKeySource(providerAndEndpoint(controls)));
  }

  function showKeySource(keySource) {
    const sourceLine = apiKey.sourceLine;
    sourceLine.className = 'ai-settings-key-source';
    apiKey.control.readOnly = Boolean(keySource.variable);
    if (keySource.variable) {
      apiKey.control.value = '';
      sourceLine.textContent = 'from ';
      sourceLine.appendChild(element('code', { textContent: keySource.variable }));
    } else if (keySource.source) {
      sourceLine.textContent = 'from ' + keySource.source;
    } else if (keySource.host) {
      sourceLine.textContent = 'Type the API key for ' + keySource.host + '.';
    } else {
      sourceLine.textContent = 'Type the API key.';
    }
  }

  if (status.error) {
    dialog.appendChild(element('p', { className: 'ai-settings-error', textContent: status.error }));
    return showLatest;
  }
  controls.provider.addEventListener('change', askSource);
  controls.endpoint.addEventListener('input', askSource);
  askSource();

  return showLatest;
}

function addClearButton(apiKey, controls, service, showLatest) {
  const clearButton = element('button', { type: 'button', textContent: 'Clear' });
  clearButton.addEventListener('click', clear);
  apiKey.entry.appendChild(clearButton);

  let clearing = false;

  function clear() {
    if (clearing) {
      return undefined;
    }
    clearing = true;
    const typedAtClear = apiKey.control.value;

    return showLatest(service.clearAPIKey(providerAndEndpoint(controls)).then(function(keySource) {
      if (apiKey.control.value === typedAtClear) {
        apiKey.control.value = '';
      }
      return keySource;
    })).finally(function() {
      clearing = false;
    });
  }
}

function providerAndEndpoint(controls) {
  return { provider: { value: controls.provider.value }, endpoint: { value: controls.endpoint.value } };
}

function chosenProvider(providerControl, settings) {
  return providerControl.value || settings.provider.default;
}

function valuesOf(controls) {
  const values = {};
  Object.keys(controls).forEach(function(key) {
    values[key] = { value: controls[key].value };
  });

  return values;
}

function fieldRow(field, setting) {
  const label = element('label');
  label.appendChild(element('span', { textContent: field.label }));

  let fieldControl;
  if (setting.variable) {
    fieldControl = element('input', { type: 'text', name: field.key, value: setting.value, readOnly: true });
    label.appendChild(fieldControl);
    const note = element('span', { className: 'ai-settings-variable', textContent: 'from ' });
    note.appendChild(element('code', { textContent: setting.variable }));
    label.appendChild(note);
  } else {
    fieldControl = field.choices ? selectField(field, setting) : textField(field, setting);
    label.appendChild(fieldControl);
  }

  return { row: label, control: fieldControl };
}

function showDefault(fieldControl, value) {
  if (fieldControl.tagName === 'SELECT') {
    fieldControl.options[0].textContent = defaultLabel(value);
  } else {
    fieldControl.placeholder = value;
  }
}

function defaultLabel(value) {
  return 'default (' + value + ')';
}

function textField(field, setting) {
  return element('input', {
    type: 'text',
    name: field.key,
    value: setting.value,
    spellcheck: false,
    autocomplete: 'off',
  });
}

function selectField(field, setting) {
  const select = element('select', { name: field.key });
  select.appendChild(element('option', { value: '', textContent: defaultLabel(setting.default) }));

  const values = field.choices.slice();
  if (setting.value !== '' && values.indexOf(setting.value) === -1) {
    values.push(setting.value);
  }
  values.forEach(function(value) {
    select.appendChild(element('option', { value: value, textContent: value }));
  });
  select.value = setting.value;

  return select;
}

function element(tag, properties) {
  return Object.assign(document.createElement(tag), properties);
}

export const AISettings = {
  openDialog,
};
