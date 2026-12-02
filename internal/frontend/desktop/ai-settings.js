const PROVIDERS = ['anthropic', 'openai'];

const PROVIDER_FIELD = { key: 'provider', label: 'Provider', choices: PROVIDERS };

const FIELDS = [
  { key: 'endpoint', label: 'Endpoint', providers: PROVIDERS },
  { key: 'model', label: 'Model', providers: PROVIDERS },
  { key: 'cheap_model', label: 'Cheap model', providers: PROVIDERS },
  { key: 'effort', label: 'Effort', providers: PROVIDERS, choices: ['low', 'medium', 'high', 'xhigh'] },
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
.ai-settings-actions {
  display: flex;
  justify-content: flex-end;
  margin-top: 16px;
}
.ai-settings-actions button {
  padding: 4px 16px;
  border: 1px solid #c8c8c8;
  border-radius: 4px;
  background: #f5f5f5;
  color: inherit;
  font: inherit;
  cursor: pointer;
}
.ai-settings-actions button:hover {
  background: #ebebeb;
}
`;

let shown = null;

function showSettingsDialog(settings) {
  if (shown) {
    shown.close();
  }
  shown = openDialog(settings);
}

function openDialog(settings) {
  const focusBefore = document.activeElement;

  const backdrop = element('div', { className: 'ai-settings-backdrop' });
  backdrop.appendChild(element('style', { textContent: STYLE }));

  const dialog = element('div', { className: 'ai-settings', tabIndex: -1 });
  dialog.setAttribute('role', 'dialog');
  dialog.setAttribute('aria-modal', 'true');
  dialog.setAttribute('aria-labelledby', 'ai-settings-title');
  dialog.appendChild(element('h2', { id: 'ai-settings-title', textContent: 'AI settings' }));
  backdrop.appendChild(dialog);

  if (settings.error) {
    dialog.appendChild(element('p', { className: 'ai-settings-error', textContent: settings.error }));
  } else {
    addFields(dialog, settings);
  }

  const actions = element('div', { className: 'ai-settings-actions' });
  const closeButton = element('button', { type: 'button', textContent: 'Close' });
  closeButton.addEventListener('click', close);
  actions.appendChild(closeButton);
  dialog.appendChild(actions);

  backdrop.addEventListener('keydown', function(event) {
    event.stopPropagation();
    if (event.key === 'Escape') {
      close();
    }
  });

  document.body.appendChild(backdrop);
  (dialog.querySelector('select') || dialog).focus();

  function close() {
    backdrop.remove();
    shown = null;
    focusBefore.focus();
  }

  return { close: close };
}

function addFields(dialog, settings) {
  const provider = control(PROVIDER_FIELD, settings.provider);
  dialog.appendChild(row(PROVIDER_FIELD, provider));

  const rows = FIELDS.map(function(field) {
    const fieldRow = row(field, control(field, settings[field.key]));
    dialog.appendChild(fieldRow);

    return { field: field, row: fieldRow };
  });

  function showFieldsOfChosenProvider() {
    const chosen = provider.value || settings.provider.default;
    rows.forEach(function(entry) {
      entry.row.hidden = entry.field.providers.indexOf(chosen) === -1;
    });
  }
  provider.addEventListener('change', showFieldsOfChosenProvider);
  showFieldsOfChosenProvider();
}

function row(field, fieldControl) {
  const label = element('label');
  label.appendChild(element('span', { textContent: field.label }));
  label.appendChild(fieldControl);

  return label;
}

function control(field, setting) {
  return field.choices ? choice(field, setting) : textField(field, setting);
}

function textField(field, setting) {
  return element('input', {
    type: 'text',
    name: field.key,
    value: setting.value,
    placeholder: setting.default,
    spellcheck: false,
    autocomplete: 'off',
  });
}

function choice(field, setting) {
  const select = element('select', { name: field.key });
  select.appendChild(element('option', { value: '', textContent: 'default (' + setting.default + ')' }));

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

export { showSettingsDialog };
