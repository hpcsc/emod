import { describe, it, expect, afterEach, beforeAll, beforeEach } from 'vitest';
import { readFileSync } from 'fs';
import { resolve } from 'path';
import { showSettingsDialog } from '../desktop/ai-settings.js';

function openaiAnswer() {
  return {
    provider: { value: 'openai', variable: '', default: 'anthropic' },
    endpoint: { value: 'http://localhost:11434/v1', variable: '', default: '' },
    model: { value: 'llama3.1', variable: '', default: '' },
    cheap_model: { value: '', variable: '', default: 'llama3.1' },
    effort: { value: 'high', variable: '', default: 'medium' },
  };
}

function emptyAnswer() {
  return {
    provider: { value: '', variable: '', default: 'anthropic' },
    endpoint: { value: '', variable: '', default: '' },
    model: { value: '', variable: '', default: 'claude-opus-4-8' },
    cheap_model: { value: '', variable: '', default: 'claude-haiku-4-5' },
    effort: { value: '', variable: '', default: 'medium' },
  };
}

function dialogs() {
  return document.querySelectorAll('[role="dialog"]');
}

function fieldLabelled(name) {
  const label = [...dialogs()[0].querySelectorAll('label')]
    .find((candidate) => candidate.textContent.trim().startsWith(name));

  return label && label.querySelector('input, select');
}

function shownFields() {
  return [...dialogs()[0].querySelectorAll('label')]
    .filter((label) => label.closest('[hidden]') === null)
    .map((label) => label.querySelector('input, select').name);
}

function choicesOf(select) {
  return [...select.options].map((option) => option.value);
}

function selectedText(select) {
  return select.options[select.selectedIndex].textContent;
}

function press(key) {
  document.activeElement.dispatchEvent(new KeyboardEvent('keydown', { key: key, bubbles: true }));
}

function buttonNamed(name) {
  return [...dialogs()[0].querySelectorAll('button')].find((button) => button.textContent === name);
}

afterEach(() => {
  document.body.innerHTML = '';
});

describe('the settings dialog', () => {
  describe('fields', () => {
    it('shows each of the five settings of the answer in its field', () => {
      showSettingsDialog(openaiAnswer());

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
        showSettingsDialog(answer);

        expect(choicesOf(fieldLabelled('Provider'))).toEqual(['', 'anthropic', 'openai']);
        expect(choicesOf(fieldLabelled('Effort'))).toEqual(['', 'low', 'medium', 'high', 'xhigh']);
      }
    });

    it('shows a value that is not one of the choices as its own choice', () => {
      const answer = openaiAnswer();
      answer.provider.value = 'bedrock';
      answer.effort.value = 'ultra';

      showSettingsDialog(answer);

      expect(fieldLabelled('Provider').value).toBe('bedrock');
      expect(fieldLabelled('Effort').value).toBe('ultra');
    });
  });

  describe('defaults', () => {
    it('shows the default of an empty text field as its placeholder', () => {
      showSettingsDialog(emptyAnswer());

      expect(fieldLabelled('Model').placeholder).toBe('claude-opus-4-8');
      expect(fieldLabelled('Cheap model').placeholder).toBe('claude-haiku-4-5');
    });

    it('shows the default of an empty choice in the choice that stands for none', () => {
      showSettingsDialog(emptyAnswer());

      expect(fieldLabelled('Provider').value).toBe('');
      expect(selectedText(fieldLabelled('Provider'))).toContain('anthropic');
      expect(fieldLabelled('Effort').value).toBe('');
      expect(selectedText(fieldLabelled('Effort'))).toContain('medium');
    });

    it('shows the default that the answer gives for the provider of the answer', () => {
      showSettingsDialog(openaiAnswer());

      expect(fieldLabelled('Cheap model').placeholder).toBe('llama3.1');
    });
  });

  describe('fields of a provider', () => {
    it('shows the five fields for each provider, because each provider uses each setting', () => {
      for (const provider of ['anthropic', 'openai', '']) {
        const answer = openaiAnswer();
        answer.provider.value = provider;

        showSettingsDialog(answer);

        expect(shownFields()).toEqual(['provider', 'endpoint', 'model', 'cheap_model', 'effort']);
      }
    });

    it('shows only the provider for a provider that uses no field', () => {
      const answer = openaiAnswer();
      answer.provider.value = 'bedrock';

      showSettingsDialog(answer);

      expect(shownFields()).toEqual(['provider']);
    });

    it('shows the fields of the provider that the user chooses', () => {
      const answer = openaiAnswer();
      answer.provider.value = 'bedrock';
      showSettingsDialog(answer);

      const provider = fieldLabelled('Provider');
      provider.value = 'anthropic';
      provider.dispatchEvent(new Event('change', { bubbles: true }));

      expect(shownFields()).toEqual(['provider', 'endpoint', 'model', 'cheap_model', 'effort']);
    });
  });

  describe('close', () => {
    function openOverPage() {
      document.body.innerHTML = '<button id="canvas-control">Fit</button>';
      document.getElementById('canvas-control').focus();
      const before = { body: document.body.innerHTML, head: document.head.innerHTML };

      showSettingsDialog(openaiAnswer());

      return before;
    }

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

      showSettingsDialog(openaiAnswer());
      press('Escape');

      expect(document.activeElement).toBe(other);
    });

    it('takes the focus to the provider when it opens', () => {
      openOverPage();

      expect(document.activeElement).toBe(fieldLabelled('Provider'));
    });

    it('keeps the keys pressed in the dialog from the page', () => {
      openOverPage();
      const reached = [];
      document.addEventListener('keydown', (event) => reached.push(event.key));
      document.body.dispatchEvent(new KeyboardEvent('keydown', { key: 'F', bubbles: true }));

      press('Backspace');
      press('Escape');

      expect(reached).toEqual(['F']);
    });
  });

  describe('open', () => {
    it('a second open while the dialog shows leaves one dialog, with the second answer', () => {
      showSettingsDialog(openaiAnswer());
      const second = openaiAnswer();
      second.model.value = 'qwen2.5';

      showSettingsDialog(second);

      expect(dialogs()).toHaveLength(1);
      expect(fieldLabelled('Model').value).toBe('qwen2.5');
    });
  });

  describe('the AI menu', () => {
    let stub;
    let runtime;
    beforeAll(async () => {
      stub = await import('./bindings-stub.js');
      runtime = await import('./wails-runtime-stub.js');
      await import('../desktop/platform.desktop.js');
    });

    beforeEach(() => {
      stub.calls.length = 0;
    });

    function requestSettings() {
      return runtime.listeners['ai:settings-requested']();
    }

    it('Settings… opens the dialog with the settings that the service answers at that time', async () => {
      stub.answers.Settings = JSON.stringify(openaiAnswer());
      await requestSettings();
      expect(fieldLabelled('Model').value).toBe('llama3.1');

      const changed = openaiAnswer();
      changed.model.value = 'qwen2.5';
      stub.answers.Settings = JSON.stringify(changed);
      await requestSettings();

      expect(stub.calls).toEqual([['Settings'], ['Settings']]);
      expect(dialogs()).toHaveLength(1);
      expect(fieldLabelled('Model').value).toBe('qwen2.5');
    });

    it('an error answer opens the dialog with the error in it and no field', async () => {
      stub.answers.Settings = JSON.stringify({ error: 'config file /home/u/.config/emod/config holds EMOD_AI_API_KEY: remove the line' });

      await requestSettings();

      expect(dialogs()).toHaveLength(1);
      expect(dialogs()[0].textContent).toContain('config file /home/u/.config/emod/config holds EMOD_AI_API_KEY');
      expect(dialogs()[0].querySelectorAll('input, select')).toHaveLength(0);
    });

    it('a call to the service that fails opens the dialog with the reason', async () => {
      stub.answers.Settings = new Error('the shell did not answer');

      await requestSettings();

      expect(dialogs()[0].textContent).toContain('the shell did not answer');
    });

    it('the error answer can be closed like the settings', async () => {
      stub.answers.Settings = JSON.stringify({ error: 'reading config file /x: is a directory' });
      await requestSettings();

      press('Escape');

      expect(dialogs()).toHaveLength(0);
    });
  });

  describe('imports', () => {
    function importsOf(file) {
      const source = readFileSync(resolve(import.meta.dirname, '../desktop', file), 'utf8');

      return source.match(/^import\b.*$/gm) || [];
    }

    it('imports neither the Wails runtime nor the generated bindings', () => {
      const runtimeOrBindings = (line) => line.includes('/wails/') || line.includes('bindings');

      expect(importsOf('platform.desktop.js').filter(runtimeOrBindings)).toHaveLength(2);
      expect(importsOf('ai-settings.js').filter(runtimeOrBindings)).toEqual([]);
    });
  });
});
