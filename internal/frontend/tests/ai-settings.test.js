import { describe, it, expect, afterEach } from 'vitest';
import { readFileSync } from 'fs';
import { resolve } from 'path';
import { AISettings } from '../desktop/ai-settings.js';

function openaiAnswer() {
  return {
    provider: { value: 'openai', variable: '', default: 'anthropic', defaults: { anthropic: 'anthropic', openai: 'anthropic' } },
    endpoint: { value: 'http://localhost:11434/v1', variable: '', default: '', defaults: { anthropic: '', openai: '' } },
    model: { value: 'llama3.1', variable: '', default: '', defaults: { anthropic: 'claude-opus-4-8', openai: '' } },
    cheap_model: { value: '', variable: '', default: 'llama3.1', defaults: { anthropic: 'claude-haiku-4-5', openai: 'llama3.1' } },
    effort: { value: 'high', variable: '', default: 'medium', defaults: { anthropic: 'medium', openai: 'medium' } },
  };
}

function emptyAnswer() {
  return {
    provider: { value: '', variable: '', default: 'anthropic', defaults: { anthropic: 'anthropic', openai: 'anthropic' } },
    endpoint: { value: '', variable: '', default: '', defaults: { anthropic: '', openai: '' } },
    model: { value: '', variable: '', default: 'claude-opus-4-8', defaults: { anthropic: 'claude-opus-4-8', openai: '' } },
    cheap_model: { value: '', variable: '', default: 'claude-haiku-4-5', defaults: { anthropic: 'claude-haiku-4-5', openai: '' } },
    effort: { value: '', variable: '', default: 'medium', defaults: { anthropic: 'medium', openai: 'medium' } },
  };
}

function statusAnswer() {
  return { configured: true, provider: 'openai', model: 'llama3.1', host: 'localhost:11434', tested_tier: false, api_key_sources: { anthropic: '', openai: '' } };
}

function dialogs() {
  return document.querySelectorAll('[role="dialog"]');
}

function dialogText() {
  return dialogs()[0].textContent;
}

function fieldLabelled(name) {
  const label = [...dialogs()[0].querySelectorAll('label')]
    .find((candidate) => candidate.textContent.trim().startsWith(name));

  return label && label.querySelector('input, select');
}

function keySourceText() {
  return fieldLabelled('API key').closest('label').querySelector('[role="status"]').textContent;
}

function shownFields() {
  return [...dialogs()[0].querySelectorAll('label')]
    .filter((label) => getComputedStyle(label).display !== 'none')
    .map((label) => label.firstChild.textContent);
}

function choicesOf(select) {
  return [...select.options].map((option) => option.value);
}

function selectedText(select) {
  return select.options[select.selectedIndex].textContent;
}

function choose(name, value) {
  const select = fieldLabelled(name);
  select.value = value;
  select.dispatchEvent(new Event('change', { bubbles: true }));
}

function press(key) {
  document.activeElement.dispatchEvent(new KeyboardEvent('keydown', { key: key, bubbles: true }));
}

function buttonNamed(name) {
  return [...dialogs()[0].querySelectorAll('button')].find((button) => button.textContent === name);
}

function openOverPage(service) {
  document.body.innerHTML = '<button id="canvas-control">Fit</button>';
  document.getElementById('canvas-control').focus();
  const before = { body: document.body.innerHTML, head: document.head.innerHTML };

  openDialog(openaiAnswer(), statusAnswer(), service);

  return before;
}

function type(name, value) {
  const input = fieldLabelled(name);
  input.value = value;
  input.dispatchEvent(new Event('input', { bubbles: true }));
}

function flush() {
  return new Promise((resolve) => setTimeout(resolve, 0));
}

function waitingService() {
  const service = { saves: [], pendingSaves: [], checks: [], checkSignals: [], pendingChecks: [], sources: [], pendingSources: [], clears: [], pendingClears: [] };
  service.saveSettings = (values) => {
    service.saves.push(values);
    return new Promise((resolve, reject) => service.pendingSaves.push({ resolve: resolve, reject: reject }));
  };
  service.checkSettings = (values, signal) => {
    service.checks.push(values);
    service.checkSignals.push(signal);
    return new Promise((resolve, reject) => service.pendingChecks.push({ resolve: resolve, reject: reject }));
  };
  service.apiKeySource = (values) => {
    service.sources.push(values);
    return new Promise((resolve, reject) => service.pendingSources.push({ resolve: resolve, reject: reject }));
  };
  service.clearAPIKey = (values) => {
    service.clears.push(values);
    return new Promise((resolve, reject) => service.pendingClears.push({ resolve: resolve, reject: reject }));
  };

  return service;
}

function openDialog(settings, status, service) {
  AISettings.openDialog(settings, status, service || waitingService());
}

function keySource(source, variable, host) {
  return { source: source, variable: variable, host: host };
}

function fieldValues() {
  return ['Provider', 'Endpoint', 'Model', 'Cheap model', 'Effort'].map((name) => fieldLabelled(name).value);
}

afterEach(() => {
  document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
  document.body.innerHTML = '';
});

describe('the settings dialog', () => {
  describe('fields', () => {
    it('shows each of the five settings of the answer in its field', () => {
      openDialog(openaiAnswer(), statusAnswer());

      expect({
        provider: fieldLabelled('Provider').value,
        endpoint: fieldLabelled('Endpoint').value,
        model: fieldLabelled('Model').value,
        cheapModel: fieldLabelled('Cheap model').value,
        effort: fieldLabelled('Effort').value,
      }).toEqual({
        provider: 'openai',
        endpoint: 'http://localhost:11434/v1',
        model: 'llama3.1',
        cheapModel: '',
        effort: 'high',
      });
    });

    it('offers anthropic and openai as providers, and the effort levels or none for the default', () => {
      for (const answer of [openaiAnswer(), emptyAnswer()]) {
        openDialog(answer, statusAnswer());

        expect(choicesOf(fieldLabelled('Provider'))).toEqual(['', 'anthropic', 'openai']);
        expect(choicesOf(fieldLabelled('Effort'))).toEqual(['', 'low', 'medium', 'high', 'xhigh']);
      }
    });

    it('shows a value that is not one of the choices as its own choice', () => {
      const answer = openaiAnswer();
      answer.provider.value = 'bedrock';
      answer.effort.value = 'ultra';

      openDialog(answer, statusAnswer());

      expect(fieldLabelled('Provider').value).toBe('bedrock');
      expect(fieldLabelled('Effort').value).toBe('ultra');
    });
  });

  describe('defaults', () => {
    it('shows the default of an empty text field as its placeholder', () => {
      openDialog(emptyAnswer(), statusAnswer());

      expect(fieldLabelled('Model').placeholder).toBe('claude-opus-4-8');
      expect(fieldLabelled('Cheap model').placeholder).toBe('claude-haiku-4-5');
    });

    it('shows the default of an empty select field in the choice that stands for none', () => {
      openDialog(emptyAnswer(), statusAnswer());

      expect(fieldLabelled('Provider').value).toBe('');
      expect(selectedText(fieldLabelled('Provider'))).toContain('anthropic');
      expect(fieldLabelled('Effort').value).toBe('');
      expect(selectedText(fieldLabelled('Effort'))).toContain('medium');
    });

    it('shows the defaults of the provider of the answer', () => {
      openDialog(openaiAnswer(), statusAnswer());

      expect(fieldLabelled('Model').placeholder).toBe('');
      expect(fieldLabelled('Cheap model').placeholder).toBe('llama3.1');
    });

    it('shows the defaults of the provider that the user chooses', () => {
      const answer = emptyAnswer();
      answer.effort.defaults.openai = 'low';
      openDialog(answer, statusAnswer());

      choose('Provider', 'openai');
      const openai = [fieldLabelled('Model').placeholder, fieldLabelled('Cheap model').placeholder, selectedText(fieldLabelled('Effort'))];
      choose('Provider', 'anthropic');
      const anthropic = [fieldLabelled('Model').placeholder, fieldLabelled('Cheap model').placeholder, selectedText(fieldLabelled('Effort'))];

      expect(openai).toEqual(['', '', 'default (low)']);
      expect(anthropic).toEqual(['claude-opus-4-8', 'claude-haiku-4-5', 'default (medium)']);
    });
  });

  describe('fields of a provider', () => {
    it('shows the five fields and the API key for each provider, because each provider uses each setting', () => {
      for (const provider of ['anthropic', 'openai', '']) {
        const answer = openaiAnswer();
        answer.provider.value = provider;

        openDialog(answer, statusAnswer());

        expect(shownFields()).toEqual(['Provider', 'Endpoint', 'Model', 'Cheap model', 'Effort', 'API key']);
      }
    });

    it('shows only the provider for a provider that uses no field', () => {
      const answer = openaiAnswer();
      answer.provider.value = 'bedrock';

      openDialog(answer, statusAnswer());

      expect(shownFields()).toEqual(['Provider']);
    });

    it('shows the fields of the provider that the user chooses', () => {
      const answer = openaiAnswer();
      answer.provider.value = 'bedrock';
      openDialog(answer, statusAnswer());

      choose('Provider', 'anthropic');

      expect(shownFields()).toEqual(['Provider', 'Endpoint', 'Model', 'Cheap model', 'Effort', 'API key']);
    });
  });

  describe('read-only', () => {
    const SETTINGS = [
      { key: 'provider', label: 'Provider', variable: 'EMOD_AI_PROVIDER' },
      { key: 'endpoint', label: 'Endpoint', variable: 'EMOD_AI_ENDPOINT' },
      { key: 'model', label: 'Model', variable: 'EMOD_AI_MODEL' },
      { key: 'cheap_model', label: 'Cheap model', variable: 'EMOD_AI_MODEL_CHEAP' },
      { key: 'effort', label: 'Effort', variable: 'EMOD_AI_EFFORT' },
    ];

    function canChange(control) {
      return control.tagName === 'SELECT' ? !control.disabled : !control.readOnly && !control.disabled;
    }

    function rowText(name) {
      return fieldLabelled(name).closest('label').textContent;
    }

    function rowTextBeside(name) {
      const control = fieldLabelled(name);

      return control.closest('label').textContent.replace(control.textContent, '');
    }

    it('a field whose setting a variable gives cannot be changed and names the variable, and only that field', () => {
      for (const given of SETTINGS) {
        const answer = openaiAnswer();
        answer[given.key].variable = given.variable;

        openDialog(answer, statusAnswer());

        expect(SETTINGS.map((setting) => ({
          label: setting.label,
          canChange: canChange(fieldLabelled(setting.label)),
          namesVariable: rowText(setting.label).includes(setting.variable),
        }))).toEqual(SETTINGS.map((setting) => ({
          label: setting.label,
          canChange: setting !== given,
          namesVariable: setting === given,
        })));
      }
    });

    it('a field that the config file gives, or that no source gives, can be changed and names no variable', () => {
      openDialog(openaiAnswer(), statusAnswer());

      for (const setting of SETTINGS) {
        expect(canChange(fieldLabelled(setting.label))).toBe(true);
        expect(rowTextBeside(setting.label)).toBe(setting.label);
      }
    });

    it('keeps the value that the variable gives in a field that cannot be changed', () => {
      const answer = openaiAnswer();
      answer.provider.variable = 'EMOD_AI_PROVIDER';
      answer.effort.variable = 'EMOD_AI_EFFORT';

      openDialog(answer, statusAnswer());

      expect(fieldLabelled('Provider').value).toBe('openai');
      expect(fieldLabelled('Effort').value).toBe('high');
    });

  });

  describe('API key', () => {
    function apiKeyField() {
      return fieldLabelled('API key');
    }


    it('shows an empty password field with no spelling check and no autocomplete, at each open', () => {
      openDialog(openaiAnswer(), statusAnswer());
      type('API key', 'sk-typed-4417');
      press('Escape');

      openDialog(openaiAnswer(), statusAnswer());

      expect({
        type: apiKeyField().type,
        value: apiKeyField().value,
        spellcheck: apiKeyField().spellcheck,
        autocomplete: apiKeyField().autocomplete,
      }).toEqual({ type: 'password', value: '', spellcheck: false, autocomplete: 'off' });
    });

    it('names the source that the service answers for the provider and the endpoint of the fields at open', async () => {
      for (const answered of [keySource('the OS credential store', '', 'localhost:11434'), keySource('/home/u/.config/emod/credentials.json', '', 'localhost:11434')]) {
        const service = waitingService();
        openDialog(openaiAnswer(), statusAnswer(), service);

        service.pendingSources[0].resolve(answered);
        await flush();

        expect(service.sources).toEqual([{ provider: { value: 'openai' }, endpoint: { value: 'http://localhost:11434/v1' } }]);
        expect(keySourceText()).toBe('from ' + answered.source);
      }
    });

    it('asks for the source of an empty provider, which the service takes as the default', () => {
      const service = waitingService();

      openDialog(emptyAnswer(), statusAnswer(), service);

      expect(service.sources).toEqual([{ provider: { value: '' }, endpoint: { value: '' } }]);
    });

    it('asks for the key of the host by its name after a change of the endpoint to a host whose key no source gives', async () => {
      const service = waitingService();
      openDialog(openaiAnswer(), statusAnswer(), service);
      service.pendingSources[0].resolve(keySource('the OS credential store', '', 'localhost:11434'));
      await flush();

      type('Endpoint', 'https://gateway.example.com/v1');
      service.pendingSources[1].resolve(keySource('', '', 'gateway.example.com'));
      await flush();

      expect(service.sources[1]).toEqual({ provider: { value: 'openai' }, endpoint: { value: 'https://gateway.example.com/v1' } });
      expect(keySourceText()).toBe('Type the API key for gateway.example.com.');
    });

    it('asks for the key with no host name when the endpoint has no host', async () => {
      const service = waitingService();
      openDialog(openaiAnswer(), statusAnswer(), service);

      service.pendingSources[0].resolve(keySource('', '', ''));
      await flush();

      expect(keySourceText()).toBe('Type the API key.');
    });

    it('names the source of the provider that the user chooses', async () => {
      const service = waitingService();
      openDialog(openaiAnswer(), statusAnswer(), service);
      service.pendingSources[0].resolve(keySource('', '', 'localhost:11434'));
      await flush();

      choose('Provider', 'anthropic');
      service.pendingSources[1].resolve(keySource('the OS credential store', '', 'the Anthropic API'));
      await flush();

      expect(service.sources[1]).toEqual({ provider: { value: 'anthropic' }, endpoint: { value: 'http://localhost:11434/v1' } });
      expect(keySourceText()).toBe('from the OS credential store');
    });

    it('does not show an answer for values that the fields no longer hold over the answer for the newer values', async () => {
      const service = waitingService();
      openDialog(openaiAnswer(), statusAnswer(), service);
      type('Endpoint', 'https://gateway.example.com/v1');

      service.pendingSources[1].resolve(keySource('', '', 'gateway.example.com'));
      await flush();
      service.pendingSources[0].resolve(keySource('the OS credential store', '', 'localhost:11434'));
      await flush();

      expect(keySourceText()).toBe('Type the API key for gateway.example.com.');
    });

    it('does not show the failure of a source call for values that the fields no longer hold', async () => {
      const service = waitingService();
      openDialog(openaiAnswer(), statusAnswer(), service);
      type('Endpoint', 'https://gateway.example.com/v1');

      service.pendingSources[1].resolve(keySource('the OS credential store', '', 'gateway.example.com'));
      await flush();
      service.pendingSources[0].reject(new Error('the shell did not answer the source'));
      await flush();

      expect(keySourceText()).toBe('from the OS credential store');
    });

    it('shows the reason in the place of the source when the source call fails', async () => {
      const service = waitingService();
      openDialog(openaiAnswer(), statusAnswer(), service);

      service.pendingSources[0].reject(new Error('credentials file /home/u/.config/emod/credentials.json could not be parsed'));
      await flush();

      expect(keySourceText()).toBe('credentials file /home/u/.config/emod/credentials.json could not be parsed');
    });

    it('a key that a variable gives makes the field read-only, empty, and named by the variable', async () => {
      const service = waitingService();
      openDialog(openaiAnswer(), statusAnswer(), service);
      type('API key', 'sk-typed-4417');

      service.pendingSources[0].resolve(keySource('OPENAI_API_KEY', 'OPENAI_API_KEY', 'localhost:11434'));
      await flush();

      expect([apiKeyField().readOnly, apiKeyField().value, keySourceText()]).toEqual([true, '', 'from OPENAI_API_KEY']);
    });

    it('a field that no variable gives can be changed again after a change of the provider', async () => {
      const service = waitingService();
      openDialog(openaiAnswer(), statusAnswer(), service);
      service.pendingSources[0].resolve(keySource('OPENAI_API_KEY', 'OPENAI_API_KEY', 'localhost:11434'));
      await flush();

      choose('Provider', 'anthropic');
      service.pendingSources[1].resolve(keySource('the OS credential store', '', 'the Anthropic API'));
      await flush();

      expect(apiKeyField().readOnly).toBe(false);
    });

    it('shows the message of a configuration that refuses the settings in the place of the source, and asks for no source', () => {
      const service = waitingService();

      openDialog(openaiAnswer(), { error: 'EMOD_AI_PROVIDER has an invalid value "bedrock": accepted providers are anthropic and openai' }, service);

      expect(dialogText()).toMatch(/Effort[\s\S]*API key[\s\S]*EMOD_AI_PROVIDER has an invalid value "bedrock": accepted providers are anthropic and openai[\s\S]*Close/);
      expect(service.sources).toEqual([]);
    });

    it('a dialog with the error of the settings shows that error once, and no API key', () => {
      const message = 'config file /home/u/.config/emod/config holds EMOD_AI_API_KEY: remove the line';

      openDialog({ error: message }, { error: message });

      expect(dialogText().split(message)).toHaveLength(2);
      expect(dialogText()).not.toContain('API key');
    });
  });

  describe('clear', () => {
    it('Clear sends the provider and the endpoint in the fields, also values that are not saved, and saves no setting', () => {
      const service = waitingService();
      openDialog(openaiAnswer(), statusAnswer(), service);
      choose('Provider', 'anthropic');
      type('Endpoint', 'https://gateway.example.com/anthropic');
      type('API key', 'sk-typed-4417');

      buttonNamed('Clear').click();

      expect(service.clears).toEqual([{ provider: { value: 'anthropic' }, endpoint: { value: 'https://gateway.example.com/anthropic' } }]);
      expect(service.saves).toEqual([]);
    });

    it('after an accepted Clear the field is empty and the dialog names the source that the answer gives', async () => {
      for (const answered of [keySource('OPENAI_API_KEY', 'OPENAI_API_KEY', 'localhost:11434'), keySource('/home/u/.config/emod/credentials.json', '', 'localhost:11434')]) {
        const service = waitingService();
        openDialog(openaiAnswer(), statusAnswer(), service);
        service.pendingSources[0].resolve(keySource('the OS credential store', '', 'localhost:11434'));
        await flush();
        type('API key', 'sk-typed-4417');

        buttonNamed('Clear').click();
        service.pendingClears[0].resolve(answered);
        await flush();

        expect([fieldLabelled('API key').value, keySourceText()]).toEqual(['', 'from ' + answered.source]);
      }
    });

    it('after an accepted Clear the dialog asks for the key of the host when no source gives one', async () => {
      const service = waitingService();
      openDialog(openaiAnswer(), statusAnswer(), service);
      service.pendingSources[0].resolve(keySource('the OS credential store', '', 'localhost:11434'));
      await flush();

      buttonNamed('Clear').click();
      service.pendingClears[0].resolve(keySource('', '', 'localhost:11434'));
      await flush();

      expect(keySourceText()).toBe('Type the API key for localhost:11434.');
      expect(dialogs()).toHaveLength(1);
    });

    it('a refused Clear shows the error, keeps the dialog open, and the fields keep their values', async () => {
      const service = waitingService();
      openDialog(openaiAnswer(), statusAnswer(), service);
      service.pendingSources[0].resolve(keySource('the OS credential store', '', 'localhost:11434'));
      await flush();
      type('Model', 'qwen2.5');
      type('API key', 'sk-typed-4417');

      buttonNamed('Clear').click();
      service.pendingClears[0].reject(new Error('credentials file /home/u/.config/emod/credentials.json could not be parsed'));
      await flush();

      expect(dialogs()).toHaveLength(1);
      expect(keySourceText()).toBe('credentials file /home/u/.config/emod/credentials.json could not be parsed');
      expect([...fieldValues(), fieldLabelled('API key').value]).toEqual(['openai', 'http://localhost:11434/v1', 'qwen2.5', '', 'high', 'sk-typed-4417']);
    });

    it('a Clear pressed again while a Clear runs sends no second request, and Clear sends again once the Clear is answered', async () => {
      const service = waitingService();
      openDialog(openaiAnswer(), statusAnswer(), service);

      buttonNamed('Clear').click();
      buttonNamed('Clear').click();
      const whileRunning = service.clears.length;
      service.pendingClears[0].reject(new Error('the shell did not answer the clear'));
      await flush();
      buttonNamed('Clear').click();

      expect([whileRunning, service.clears.length]).toEqual([1, 2]);
    });

    it('does not show the answer of a Clear over the source of values that the user typed while it ran', async () => {
      const service = waitingService();
      openDialog(openaiAnswer(), statusAnswer(), service);
      buttonNamed('Clear').click();
      type('Endpoint', 'https://gateway.example.com/v1');

      service.pendingSources[1].resolve(keySource('the OS credential store', '', 'gateway.example.com'));
      await flush();
      service.pendingClears[0].resolve(keySource('', '', 'localhost:11434'));
      await flush();

      expect(keySourceText()).toBe('from the OS credential store');
    });

    it('keeps a key that the user typed while the Clear ran', async () => {
      const service = waitingService();
      openDialog(openaiAnswer(), statusAnswer(), service);
      type('API key', 'sk-typed-before-4417');

      buttonNamed('Clear').click();
      type('API key', 'sk-typed-after-6658');
      service.pendingClears[0].resolve(keySource('', '', 'localhost:11434'));
      await flush();

      expect(fieldLabelled('API key').value).toBe('sk-typed-after-6658');
    });

    it('does not show the answer of a source call asked before the Clear over the answer of the Clear', async () => {
      const service = waitingService();
      openDialog(openaiAnswer(), statusAnswer(), service);
      buttonNamed('Clear').click();

      service.pendingClears[0].resolve(keySource('', '', 'localhost:11434'));
      await flush();
      service.pendingSources[0].resolve(keySource('the OS credential store', '', 'localhost:11434'));
      await flush();

      expect(keySourceText()).toBe('Type the API key for localhost:11434.');
    });

    it('a dialog whose configuration refuses the settings offers Clear and names the source that its answer gives', async () => {
      const service = waitingService();
      openDialog(openaiAnswer(), { error: 'EMOD_AI_EFFORT has an invalid value "ultra"' }, service);

      buttonNamed('Clear').click();
      service.pendingClears[0].resolve(keySource('', '', 'localhost:11434'));
      await flush();

      expect(keySourceText()).toBe('Type the API key for localhost:11434.');
    });

    it('a dialog with the error of the settings offers no Clear', () => {
      openDialog({ error: 'reading config file /x: is a directory' }, statusAnswer(), waitingService());

      expect(buttonNamed('Clear')).toBeUndefined();
      expect(buttonNamed('Close')).toBeDefined();
    });
  });

  describe('open', () => {
    it('takes the focus to the provider, also when a variable gives it', () => {
      for (const variable of ['', 'EMOD_AI_PROVIDER']) {
        const answer = openaiAnswer();
        answer.provider.variable = variable;

        openDialog(answer, statusAnswer());

        expect(document.activeElement).toBe(fieldLabelled('Provider'));
      }
    });

    it('a second open while the dialog shows leaves one dialog, with the second answer', () => {
      openDialog(openaiAnswer(), statusAnswer());
      const second = openaiAnswer();
      second.model.value = 'qwen2.5';

      openDialog(second, statusAnswer());

      expect(dialogs()).toHaveLength(1);
      expect(fieldLabelled('Model').value).toBe('qwen2.5');
    });
  });

  describe('keys and focus', () => {
    it('keeps the keys pressed in the dialog from the page until it closes', () => {
      const reached = [];
      document.addEventListener('keydown', (event) => reached.push(event.key));
      document.body.dispatchEvent(new KeyboardEvent('keydown', { key: 'F', bubbles: true }));
      openOverPage();

      press('Backspace');
      press('Escape');
      document.body.dispatchEvent(new KeyboardEvent('keydown', { key: 'G', bubbles: true }));

      expect(reached).toEqual(['F', 'G']);
    });

    it('keeps the keys from the page and closes on Escape also when the focus left the dialog', () => {
      openOverPage();
      const reached = [];
      document.addEventListener('keydown', (event) => reached.push(event.key));
      document.activeElement.blur();

      document.body.dispatchEvent(new KeyboardEvent('keydown', { key: 'Backspace', bubbles: true }));
      document.body.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));

      expect(reached).toEqual([]);
      expect(dialogs()).toHaveLength(0);
    });

    it('takes the focus back into the dialog when it moves to the page', () => {
      openOverPage();

      document.getElementById('canvas-control').focus();

      expect(dialogs()[0].contains(document.activeElement)).toBe(true);
    });
  });

  describe('close', () => {
    it('Close removes the dialog and leaves the page as it was', () => {
      const before = openOverPage();

      buttonNamed('Close').click();

      expect(dialogs()).toHaveLength(0);
      expect({ body: document.body.innerHTML, head: document.head.innerHTML }).toEqual(before);
      expect(document.activeElement.id).toBe('canvas-control');
    });

    it('Escape removes the dialog and leaves the page as it was', () => {
      const before = openOverPage();
      expect(dialogs()).toHaveLength(1);

      press('Escape');

      expect(dialogs()).toHaveLength(0);
      expect({ body: document.body.innerHTML, head: document.head.innerHTML }).toEqual(before);
      expect(document.activeElement.id).toBe('canvas-control');
    });

    it('gives the focus back to the element that had it when the dialog opened again', () => {
      openOverPage();
      buttonNamed('Close').click();
      const other = document.createElement('input');
      document.body.appendChild(other);
      other.focus();

      openDialog(openaiAnswer(), statusAnswer());
      press('Escape');

      expect(document.activeElement).toBe(other);
    });

    it('closes a dialog with an error like a dialog with settings', () => {
      openDialog({ error: 'reading config file /x: is a directory' }, statusAnswer());

      press('Escape');

      expect(dialogs()).toHaveLength(0);
    });
  });

  describe('save', () => {
    it('Save sends the value of each field to the service, and an empty API key field sends an empty key', () => {
      const service = waitingService();
      openDialog(openaiAnswer(), statusAnswer(), service);

      type('Model', 'qwen2.5');
      choose('Effort', 'low');
      buttonNamed('Save').click();

      expect(service.saves).toEqual([{
        provider: { value: 'openai' },
        endpoint: { value: 'http://localhost:11434/v1' },
        model: { value: 'qwen2.5' },
        cheap_model: { value: '' },
        effort: { value: 'low' },
        api_key: { value: '' },
      }]);
    });

    it('Save sends the typed key with the values of the other fields', () => {
      const service = waitingService();
      openDialog(openaiAnswer(), statusAnswer(), service);

      type('API key', 'sk-typed-4417');
      buttonNamed('Save').click();

      expect(service.saves).toEqual([{
        provider: { value: 'openai' },
        endpoint: { value: 'http://localhost:11434/v1' },
        model: { value: 'llama3.1' },
        cheap_model: { value: '' },
        effort: { value: 'high' },
        api_key: { value: 'sk-typed-4417' },
      }]);
    });

    it('a save that writes the file closes the dialog and gives the focus back', async () => {
      const service = waitingService();
      const before = openOverPage(service);

      buttonNamed('Save').click();
      service.pendingSaves[0].resolve(openaiAnswer());
      await flush();

      expect(dialogs()).toHaveLength(0);
      expect({ body: document.body.innerHTML, head: document.head.innerHTML }).toEqual(before);
      expect(document.activeElement.id).toBe('canvas-control');
    });

    it('a refused save shows the error of the configuration, and the fields keep the values that the user typed', async () => {
      const service = waitingService();
      openDialog(openaiAnswer(), statusAnswer(), service);
      type('Model', '');
      type('Cheap model', 'typed-cheap-model');

      buttonNamed('Save').click();
      service.pendingSaves[0].reject(new Error('EMOD_AI_MODEL is required for the openai provider'));
      await flush();

      expect(dialogs()).toHaveLength(1);
      expect(dialogs()[0].querySelector('[role="alert"]').textContent).toBe('EMOD_AI_MODEL is required for the openai provider');
      expect([fieldLabelled('Provider').value, fieldLabelled('Model').value, fieldLabelled('Cheap model').value])
        .toEqual(['openai', '', 'typed-cheap-model']);
    });

    it('a second refused save shows its error in the place of the first', async () => {
      const service = waitingService();
      openDialog(openaiAnswer(), statusAnswer(), service);

      buttonNamed('Save').click();
      service.pendingSaves[0].reject(new Error('EMOD_AI_EFFORT has an invalid value "ultra"'));
      await flush();
      buttonNamed('Save').click();
      service.pendingSaves[1].reject(new Error('EMOD_AI_PROVIDER has an invalid value "bedrock"'));
      await flush();

      expect([...dialogs()[0].querySelectorAll('[role="alert"]')].map((line) => line.textContent))
        .toEqual(['EMOD_AI_PROVIDER has an invalid value "bedrock"']);
    });

    it('a Save pressed again while a save runs sends no second request, and Save sends again once the save is answered', async () => {
      const service = waitingService();
      openDialog(openaiAnswer(), statusAnswer(), service);

      buttonNamed('Save').click();
      buttonNamed('Save').click();
      const whileRunning = service.saves.length;
      service.pendingSaves[0].reject(new Error('EMOD_AI_MODEL is required for the openai provider'));
      await flush();
      buttonNamed('Save').click();

      expect([whileRunning, service.saves.length]).toEqual([1, 2]);
    });

    it('a save answered after its dialog closed leaves the dialog opened since then as the one dialog', async () => {
      const first = waitingService();
      openDialog(openaiAnswer(), statusAnswer(), first);
      buttonNamed('Save').click();
      press('Escape');
      openDialog(openaiAnswer(), statusAnswer(), waitingService());

      first.pendingSaves[0].resolve(openaiAnswer());
      await flush();
      openDialog(openaiAnswer(), statusAnswer(), waitingService());

      expect(dialogs()).toHaveLength(1);
    });

    it('a dialog with an error offers no Save', () => {
      openDialog({ error: 'reading config file /x: is a directory' }, statusAnswer(), waitingService());

      expect(buttonNamed('Save')).toBeUndefined();
      expect(buttonNamed('Close')).toBeDefined();
    });
  });

  describe('check', () => {
    function checkAnswer(text, inputTokens, outputTokens) {
      return { text: text, input_tokens: inputTokens, output_tokens: outputTokens };
    }

    it('Check sends the value of each field and the typed key to the service, also values that are not saved', () => {
      const service = waitingService();
      openDialog(openaiAnswer(), statusAnswer(), service);

      type('Model', 'qwen2.5');
      choose('Effort', 'low');
      type('API key', 'sk-typed-4417');
      buttonNamed('Check').click();

      expect(service.checks).toEqual([{
        provider: { value: 'openai' },
        endpoint: { value: 'http://localhost:11434/v1' },
        model: { value: 'qwen2.5' },
        cheap_model: { value: '' },
        effort: { value: 'low' },
        api_key: { value: 'sk-typed-4417' },
      }]);
      expect(service.saves).toEqual([]);
    });

    it('shows the text of the answer with its input tokens and its output tokens', async () => {
      const service = waitingService();
      openDialog(openaiAnswer(), statusAnswer(), service);

      buttonNamed('Check').click();
      service.pendingChecks[0].resolve(checkAnswer('Hello there, friend.', 1207, 38));
      await flush();

      expect(dialogText()).toContain('Hello there, friend.');
      expect(dialogText()).toMatch(/1207 input[\s\S]*38 output/);
    });

    it('shows the error of an answer that holds one, and keeps the dialog open', async () => {
      const service = waitingService();
      openDialog(openaiAnswer(), statusAnswer(), service);

      buttonNamed('Check').click();
      service.pendingChecks[0].reject(new Error('http://localhost:11434/v1/chat/completions answered 404 Not Found: model "qwen9" not found'));
      await flush();

      expect(dialogs()).toHaveLength(1);
      expect(dialogText()).toContain('model "qwen9" not found');
    });

    it('shows that the check runs until its answer arrives', async () => {
      const service = waitingService();
      openDialog(openaiAnswer(), statusAnswer(), service);

      buttonNamed('Check').click();
      const whileRunning = dialogText();
      service.pendingChecks[0].resolve(checkAnswer('Hello.', 5, 2));
      await flush();

      expect(whileRunning).toContain('Checking');
      expect(dialogText()).not.toContain('Checking');
    });

    it('a second check shows its result in the place of the first', async () => {
      const service = waitingService();
      openDialog(openaiAnswer(), statusAnswer(), service);

      buttonNamed('Check').click();
      service.pendingChecks[0].reject(new Error('model "qwen9" not found'));
      await flush();
      buttonNamed('Check').click();
      service.pendingChecks[1].resolve(checkAnswer('Hello.', 5, 2));
      await flush();

      expect(dialogText()).toContain('Hello.');
      expect(dialogText()).not.toContain('qwen9');
    });

    it('Check leaves the fields as they are', async () => {
      const service = waitingService();
      openDialog(openaiAnswer(), statusAnswer(), service);
      type('Model', 'qwen2.5');
      type('Cheap model', 'typed-cheap-model');
      const before = fieldValues();

      buttonNamed('Check').click();
      service.pendingChecks[0].resolve(checkAnswer('Hello.', 5, 2));
      await flush();

      expect(fieldValues()).toEqual(before);
      expect(before).toEqual(['openai', 'http://localhost:11434/v1', 'qwen2.5', 'typed-cheap-model', 'high']);
    });

    it('a Check pressed again while a check runs sends no second request, and Check sends again once the check is answered', async () => {
      const service = waitingService();
      openDialog(openaiAnswer(), statusAnswer(), service);

      buttonNamed('Check').click();
      buttonNamed('Check').click();
      const whileRunning = service.checks.length;
      service.pendingChecks[0].reject(new Error('model "qwen9" not found'));
      await flush();
      buttonNamed('Check').click();

      expect([whileRunning, service.checks.length]).toEqual([1, 2]);
    });

    it('shows the text of an answer as text, also when it holds markup', async () => {
      const service = waitingService();
      openDialog(openaiAnswer(), statusAnswer(), service);
      const markup = '<img src="x" onerror="window.injected = true"> & <b>bold</b>';

      buttonNamed('Check').click();
      service.pendingChecks[0].resolve(checkAnswer(markup, 5, 2));
      await flush();

      expect(dialogText()).toContain(markup);
      expect(dialogs()[0].querySelector('img, b')).toBeNull();
    });

    it('says that the fields changed, and shows no answer, when a field changes while the check runs', async () => {
      const service = waitingService();
      openDialog(openaiAnswer(), statusAnswer(), service);

      buttonNamed('Check').click();
      type('Model', 'qwen2.5');
      service.pendingChecks[0].resolve(checkAnswer('Hello from llama3.1.', 5, 2));
      await flush();

      expect(dialogText()).toContain('The fields changed while the check ran');
      expect(dialogText()).not.toContain('Hello from llama3.1.');
    });

    it('says that the fields changed, and shows no error, when a field changes while a check that fails runs', async () => {
      const service = waitingService();
      openDialog(openaiAnswer(), statusAnswer(), service);

      buttonNamed('Check').click();
      choose('Effort', 'low');
      service.pendingChecks[0].reject(new Error('model "llama3.1" not found'));
      await flush();

      expect(dialogText()).toContain('The fields changed while the check ran');
      expect(dialogText()).not.toContain('model "llama3.1" not found');
    });

    it('a change to a field removes the answer of the check before it', async () => {
      const service = waitingService();
      openDialog(openaiAnswer(), statusAnswer(), service);
      buttonNamed('Check').click();
      service.pendingChecks[0].resolve(checkAnswer('Hello from llama3.1.', 5, 2));
      await flush();
      const beforeChange = dialogText();

      type('Model', 'qwen2.5');

      expect(beforeChange).toContain('Hello from llama3.1.');
      expect(dialogText()).not.toContain('Hello from llama3.1.');
    });

    it('a dialog with an error offers no Check', () => {
      openDialog({ error: 'reading config file /x: is a directory' }, statusAnswer(), waitingService());

      expect(buttonNamed('Check')).toBeUndefined();
      expect(buttonNamed('Close')).toBeDefined();
    });

    describe('cancel', () => {
      it('shows Cancel while a check runs, and no Cancel before the first Check or after the answer', async () => {
        const service = waitingService();
        openDialog(openaiAnswer(), statusAnswer(), service);
        const beforeCheck = Boolean(buttonNamed('Cancel'));

        buttonNamed('Check').click();
        const whileRunning = Boolean(buttonNamed('Cancel'));
        service.pendingChecks[0].resolve(checkAnswer('Hello.', 5, 2));
        await flush();

        expect({ beforeCheck: beforeCheck, whileRunning: whileRunning, afterAnswer: Boolean(buttonNamed('Cancel')) }).toEqual({
          beforeCheck: false,
          whileRunning: true,
          afterAnswer: false,
        });
      });

      it('Cancel aborts the signal of the check, and the dialog says that the check stopped, with no line that the check runs, also after the answer of the stopped check arrives', async () => {
        const service = waitingService();
        openDialog(openaiAnswer(), statusAnswer(), service);
        buttonNamed('Check').click();

        buttonNamed('Cancel').click();
        const afterCancel = { aborted: service.checkSignals[0].aborted, text: dialogText(), cancelShown: Boolean(buttonNamed('Cancel')) };
        service.pendingChecks[0].resolve(checkAnswer('Hello from the stopped check.', 5, 2));
        await flush();

        expect(afterCancel).toEqual({ aborted: true, text: expect.stringMatching(/check stopped/i), cancelShown: false });
        expect(afterCancel.text).not.toContain('Checking');
        expect(dialogText()).toMatch(/check stopped/i);
        expect(dialogText()).not.toContain('Hello from the stopped check.');
      });

      it('the signal of a check that ends with its answer is not aborted', async () => {
        const service = waitingService();
        openDialog(openaiAnswer(), statusAnswer(), service);

        buttonNamed('Check').click();
        service.pendingChecks[0].resolve(checkAnswer('Hello.', 5, 2));
        await flush();

        expect({ aborted: service.checkSignals[0].aborted, answerShown: dialogText().includes('Hello.') }).toEqual({ aborted: false, answerShown: true });
      });

      it.each([
        ['an answer', (pending) => pending.resolve(checkAnswer('Hello from the stopped check.', 5, 2))],
        ['an error', (pending) => pending.reject(new Error('Hello from the stopped check: model not found'))],
      ])('right after Cancel Check sends a new request, %s of the stopped check shows nothing, and the newer check shows its own answer', async (_, answerLate) => {
        const service = waitingService();
        openDialog(openaiAnswer(), statusAnswer(), service);
        buttonNamed('Check').click();
        buttonNamed('Cancel').click();

        buttonNamed('Check').click();
        answerLate(service.pendingChecks[0]);
        await flush();
        const afterLateAnswer = { checks: service.checks.length, text: dialogText(), cancelShown: Boolean(buttonNamed('Cancel')) };
        service.pendingChecks[1].resolve(checkAnswer('Hello.', 5, 2));
        await flush();

        expect(afterLateAnswer).toEqual({ checks: 2, text: expect.stringContaining('Checking'), cancelShown: true });
        expect(afterLateAnswer.text).not.toContain('Hello from the stopped check');
        expect(dialogText()).toContain('Hello.');
        expect(dialogText()).not.toContain('Hello from the stopped check');
      });

      it('Cancel sends no save, and the fields keep their values', () => {
        const service = waitingService();
        openDialog(openaiAnswer(), statusAnswer(), service);
        type('Model', 'qwen2.5');
        const before = fieldValues();

        buttonNamed('Check').click();
        buttonNamed('Cancel').click();

        expect({ aborted: service.checkSignals[0].aborted, saves: service.saves, fields: fieldValues() }).toEqual({ aborted: true, saves: [], fields: before });
        expect(before).toEqual(['openai', 'http://localhost:11434/v1', 'qwen2.5', '', 'high']);
      });

      it('a Cancel that holds the focus gives it to Check', () => {
        openDialog(openaiAnswer(), statusAnswer(), waitingService());
        buttonNamed('Check').click();
        buttonNamed('Cancel').focus();

        buttonNamed('Cancel').click();

        expect(document.activeElement).toBe(buttonNamed('Check'));
      });

      it('the answer of a check leaves the focus where it is when Cancel does not hold it', async () => {
        const service = waitingService();
        openDialog(openaiAnswer(), statusAnswer(), service);
        buttonNamed('Check').click();
        fieldLabelled('Model').focus();

        service.pendingChecks[0].resolve(checkAnswer('Hello.', 5, 2));
        await flush();

        expect(document.activeElement).toBe(fieldLabelled('Model'));
      });

      it.each([
        ['Close', async () => buttonNamed('Close').click()],
        ['Escape', async () => press('Escape')],
        ['an accepted Save', async (service) => {
          buttonNamed('Save').click();
          service.pendingSaves[0].resolve(openaiAnswer());
          await flush();
        }],
        ['a second open of the dialog', async () => openDialog(openaiAnswer(), statusAnswer(), waitingService())],
      ])('%s aborts the signal of the check that runs', async (_, closeDialog) => {
        const service = waitingService();
        openDialog(openaiAnswer(), statusAnswer(), service);
        buttonNamed('Check').click();

        await closeDialog(service);

        expect(service.checkSignals[0].aborted).toBe(true);
      });

      it('a refused Save leaves the check running, and its answer shows', async () => {
        const service = waitingService();
        openDialog(openaiAnswer(), statusAnswer(), service);
        buttonNamed('Check').click();

        buttonNamed('Save').click();
        service.pendingSaves[0].reject(new Error('EMOD_AI_MODEL is required for the openai provider'));
        await flush();
        const abortedAfterRefusal = service.checkSignals[0].aborted;
        service.pendingChecks[0].resolve(checkAnswer('Hello.', 5, 2));
        await flush();

        expect({ abortedAfterRefusal: abortedAfterRefusal, answerShown: dialogText().includes('Hello.') }).toEqual({ abortedAfterRefusal: false, answerShown: true });
      });
    });
  });

  describe('imports', () => {
    function specifiersOf(file) {
      const source = readFileSync(resolve(import.meta.dirname, '../desktop', file), 'utf8');

      return [...source.matchAll(/\bfrom\s*['"]([^'"]+)['"]|\bimport\s*\(?\s*['"]([^'"]+)['"]/g)]
        .map((match) => match[1] || match[2]);
    }

    it('imports neither the Wails runtime nor the generated bindings', () => {
      const runtimeOrBindings = (specifier) => specifier === '/wails/runtime.js' || specifier.includes('/bindings/');

      expect(specifiersOf('platform.desktop.js').filter(runtimeOrBindings))
        .toEqual(['/wails/runtime.js', '../bindings/github.com/hpcsc/emod/internal/desktop/index.js']);
      expect(specifiersOf('ai-settings.js').filter(runtimeOrBindings)).toEqual([]);
    });
  });
});
