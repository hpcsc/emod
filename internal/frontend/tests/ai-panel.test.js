import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { AIPanel } from '../desktop/ai-panel.js';

function configuredStatus() {
  return { configured: true, provider: 'openai', model: 'llama3.1', host: 'localhost:11434', tested_tier: false, api_key_sources: { anthropic: '', openai: '' } };
}

function notConfiguredStatus() {
  return { configured: false, provider: '', model: '', host: '', tested_tier: false, api_key_sources: { anthropic: '', openai: '' } };
}

function errorStatus() {
  return { error: 'effort "extreme" is not one of low, medium, high, xhigh' };
}

function openRouterStatus() {
  return Object.assign(configuredStatus(), { model: 'qwen2.5', host: 'openrouter.ai' });
}

const OUTSIDE_TESTED_TIER_NOTICE = 'Notice: emod tests its AI features on Claude through the anthropic provider. With this provider,\n' +
  'emod checks the structure of each answer, but it does not measure the quality of the judgement.';

function outsideTestedTierStatus() {
  return Object.assign(configuredStatus(), { notice: OUTSIDE_TESTED_TIER_NOTICE });
}

function testedTierStatus() {
  return { configured: true, provider: 'anthropic', model: 'claude-opus-4-8', host: 'the Anthropic API', tested_tier: true, notice: '', api_key_sources: { anthropic: '', openai: '' } };
}

function panels() {
  return document.querySelectorAll('aside');
}

function panelLines() {
  return [...panels()[0].querySelectorAll('h2, p')]
    .filter((line) => getComputedStyle(line).display !== 'none' && line.textContent !== '')
    .map((line) => line.textContent);
}

function isOpen() {
  const shown = [...panels()].filter((panel) => getComputedStyle(panel).display !== 'none');

  return shown.length === 1;
}

function openPanel() {
  AIPanel.mount();
  AIPanel.showStatus(configuredStatus());
  AIPanel.toggle();
}

beforeEach(() => {
  document.body.innerHTML =
    '<header>Emod Diagram Viewer</header>' +
    '<div id="canvas-container"><svg id="diagram-canvas"></svg><div id="detail-panel"></div></div>' +
    '<div id="stats">Nodes: 0</div>';
});

afterEach(() => {
  document.body.innerHTML = '';
});

describe('the AI panel', () => {
  describe('mount', () => {
    it('adds one panel with the title AI, closed', () => {
      AIPanel.mount();

      expect(panels().length).toBe(1);
      expect(panels()[0].textContent).toContain('AI');
      expect(isOpen()).toBe(false);
    });

    it('a second mount adds no second panel', () => {
      AIPanel.mount();
      AIPanel.mount();

      expect(panels().length).toBe(1);
    });

    it('with no panel mounted, a status, a status after a save and a toggle add no panel', async () => {
      vi.resetModules();
      const { AIPanel: unmounted } = await import('../desktop/ai-panel.js');

      unmounted.showStatus(configuredStatus());
      unmounted.showStatusAfterSave(configuredStatus());
      unmounted.toggle();

      expect(panels().length).toBe(0);
    });
  });

  describe('toggle', () => {
    it('opens the closed panel after a status that says AI is configured, and the next toggle closes it', () => {
      AIPanel.mount();
      AIPanel.showStatus(configuredStatus());

      AIPanel.toggle();
      const afterFirst = isOpen();
      AIPanel.toggle();

      expect({ afterFirst: afterFirst, afterSecond: isOpen() }).toEqual({ afterFirst: true, afterSecond: false });
    });

    it('opens no panel when the panel holds no status', () => {
      AIPanel.mount();

      AIPanel.toggle();

      expect(isOpen()).toBe(false);
    });

    it('opens no panel after a status that says AI is not configured', () => {
      AIPanel.mount();
      AIPanel.showStatus(notConfiguredStatus());

      AIPanel.toggle();

      expect(isOpen()).toBe(false);
    });

    it('opens no panel after a status that holds an error', () => {
      AIPanel.mount();
      AIPanel.showStatus(errorStatus());

      AIPanel.toggle();

      expect(isOpen()).toBe(false);
    });
  });

  describe('status', () => {
    it('a status that says AI is not configured closes the open panel', () => {
      openPanel();

      AIPanel.showStatus(notConfiguredStatus());

      expect(isOpen()).toBe(false);
    });

    it('a status that holds an error closes the open panel', () => {
      openPanel();

      AIPanel.showStatus(errorStatus());

      expect(isOpen()).toBe(false);
    });

    it('a status that says AI is configured leaves the open panel open', () => {
      openPanel();

      AIPanel.showStatus(configuredStatus());

      expect(isOpen()).toBe(true);
    });

    it('a status that says AI is configured does not open the closed panel', () => {
      AIPanel.mount();

      AIPanel.showStatus(configuredStatus());

      expect(isOpen()).toBe(false);
    });
  });

  describe('status after a save', () => {
    it('a status that turns AI on opens the closed panel', () => {
      AIPanel.mount();
      AIPanel.showStatus(notConfiguredStatus());

      AIPanel.showStatusAfterSave(configuredStatus());

      expect(isOpen()).toBe(true);
    });

    it('a status that says AI is configured, after one that said it is, leaves the closed panel closed', () => {
      AIPanel.mount();
      AIPanel.showStatus(configuredStatus());

      AIPanel.showStatusAfterSave(configuredStatus());

      expect(isOpen()).toBe(false);
    });

    it('a status that says AI is configured, after one that said it is, leaves the open panel open', () => {
      openPanel();

      AIPanel.showStatusAfterSave(configuredStatus());

      expect(isOpen()).toBe(true);
    });

    it('a status that holds an error, after one that said AI is not configured, opens no panel', () => {
      AIPanel.mount();
      AIPanel.showStatus(notConfiguredStatus());

      AIPanel.showStatusAfterSave(errorStatus());

      expect(isOpen()).toBe(false);
    });

    it('holds the status after the save, so a toggle opens the panel again after a toggle closes it', () => {
      AIPanel.mount();
      AIPanel.showStatus(notConfiguredStatus());
      AIPanel.showStatusAfterSave(configuredStatus());

      AIPanel.toggle();
      AIPanel.toggle();

      expect(isOpen()).toBe(true);
    });
  });

  describe('header', () => {
    it('names the provider, the model and the host of the status, in that order, with a middle dot between each two', () => {
      openPanel();

      expect(panelLines()).toEqual(['AI', 'openai · llama3.1 · localhost:11434']);
    });

    it('names the API of the provider as the host of a status with no endpoint', () => {
      AIPanel.mount();
      AIPanel.showStatus({ configured: true, provider: 'anthropic', model: 'claude-opus-4-8', host: 'the Anthropic API', tested_tier: true, api_key_sources: { anthropic: '', openai: '' } });
      AIPanel.toggle();

      expect(panelLines()).toEqual(['AI', 'anthropic · claude-opus-4-8 · the Anthropic API']);
    });

    it('each status replaces the header of the open panel', () => {
      openPanel();

      AIPanel.showStatus(openRouterStatus());

      expect(panelLines()).toEqual(['AI', 'openai · qwen2.5 · openrouter.ai']);
    });

    it('a status after a save replaces the header of the open panel', () => {
      openPanel();

      AIPanel.showStatusAfterSave(openRouterStatus());

      expect(panelLines()).toEqual(['AI', 'openai · qwen2.5 · openrouter.ai']);
    });

    it('a status after a save that turns AI on opens the panel with the header of that status', () => {
      AIPanel.mount();
      AIPanel.showStatus(notConfiguredStatus());

      AIPanel.showStatusAfterSave(configuredStatus());

      expect(panelLines()).toEqual(['AI', 'openai · llama3.1 · localhost:11434']);
    });
  });

  describe('notice', () => {
    it('shows the notice of a status below the line of the provider, the model and the host', () => {
      AIPanel.mount();
      AIPanel.showStatus(outsideTestedTierStatus());
      AIPanel.toggle();

      expect(panelLines()).toEqual(['AI', 'openai · llama3.1 · localhost:11434', OUTSIDE_TESTED_TIER_NOTICE]);
    });

    it('shows no notice for a status with an empty notice', () => {
      AIPanel.mount();
      AIPanel.showStatus(testedTierStatus());
      AIPanel.toggle();

      expect(panelLines()).toEqual(['AI', 'anthropic · claude-opus-4-8 · the Anthropic API']);
    });

    it('a status after a save into the tested tier removes the notice, and one out of it adds the notice again', () => {
      AIPanel.mount();
      AIPanel.showStatus(outsideTestedTierStatus());
      AIPanel.toggle();

      AIPanel.showStatusAfterSave(testedTierStatus());
      const intoTestedTier = panelLines();
      AIPanel.showStatusAfterSave(outsideTestedTierStatus());

      expect({ intoTestedTier: intoTestedTier, outOfTestedTier: panelLines() }).toEqual({
        intoTestedTier: ['AI', 'anthropic · claude-opus-4-8 · the Anthropic API'],
        outOfTestedTier: ['AI', 'openai · llama3.1 · localhost:11434', OUTSIDE_TESTED_TIER_NOTICE],
      });
    });
  });

  describe('layout', () => {
    it('puts the open panel at the right of the diagram, in one row between the header bar and the status bar', () => {
      openPanel();

      const panel = panels()[0];
      const canvas = document.getElementById('canvas-container');
      const row = panel.parentElement;

      expect(canvas.parentElement).toBe(row);
      expect(getComputedStyle(row).display).toBe('flex');
      expect([...row.children].filter((child) => child.tagName !== 'STYLE')).toEqual([canvas, panel]);
      expect([...document.body.children].map((child) => child.tagName)).toEqual(['HEADER', 'DIV', 'DIV']);
      expect(document.body.children[1]).toBe(row);
      expect(document.body.children[2].id).toBe('stats');
    });
  });
});
