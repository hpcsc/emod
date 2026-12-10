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

const TESTED_TIER_NOTICE = 'Notice: emod tests its AI features on Claude through the anthropic provider. With this provider,\n' +
  'emod checks the structure of each answer, but it does not measure the quality of the judgement.';

function noHostStatus() {
  return Object.assign(configuredStatus(), { host: '' });
}

function outsideTestedTierStatus() {
  return Object.assign(configuredStatus(), { notice: TESTED_TIER_NOTICE });
}

function testedTierStatus() {
  return { configured: true, provider: 'anthropic', model: 'claude-opus-4-8', host: 'the Anthropic API', tested_tier: true, notice: '', api_key_sources: { anthropic: '', openai: '' } };
}

const HOTEL_SOURCE = 'emod = 1\n\nmodel "Hotel" {\n}\n';

function hotelStore() {
  const sourceInput = document.createElement('textarea');
  sourceInput.value = HOTEL_SOURCE;

  return { dom: { sourceInput: sourceInput }, currentFile: { name: 'hotel.emod', path: '/models/hotel.emod', content: HOTEL_SOURCE } };
}

function proposalAnswer() {
  return { source: HOTEL_SOURCE, diff: '', added: [], removed: [], converged: true, attempts: 1, notes: '', usage: { input_tokens: 14210, output_tokens: 5120 } };
}

function recordingService(editAnswer) {
  const edits = [];

  return {
    edits: edits,
    status: () => Promise.resolve(configuredStatus()),
    edit: (request) => {
      edits.push(request);

      return editAnswer instanceof Promise ? editAnswer : Promise.resolve(editAnswer);
    },
  };
}

function mountPanel(service) {
  AIPanel.mount(hotelStore(), service || recordingService(proposalAnswer()));
}

function panels() {
  return document.querySelectorAll('aside');
}

function sendInstruction(text) {
  const field = panels()[0].querySelector('textarea');
  field.value = text;
  field.dispatchEvent(new Event('input', { bubbles: true }));
  [...panels()[0].querySelectorAll('button')].find((button) => button.textContent === 'Send').click();
}

function flush() {
  return new Promise((resolve) => setTimeout(resolve, 0));
}

function linesIn(region) {
  return [...region.querySelectorAll('h2, p')]
    .filter((line) => getComputedStyle(line).display !== 'none' && line.textContent !== '')
    .map((line) => line.textContent);
}

function panelLines() {
  return linesIn(panels()[0]);
}

function headerLines() {
  return linesIn(panels()[0].querySelector('.ai-panel-header'));
}

function isOpen() {
  const shown = [...panels()].filter((panel) => getComputedStyle(panel).display !== 'none');

  return shown.length === 1;
}

function openPanel(service) {
  mountPanel(service);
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
      mountPanel();

      expect(panels().length).toBe(1);
      expect(panels()[0].textContent).toContain('AI');
      expect(isOpen()).toBe(false);
    });

    it('a second mount adds no second panel', () => {
      mountPanel();
      mountPanel();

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
      mountPanel();
      AIPanel.showStatus(configuredStatus());

      AIPanel.toggle();
      const afterFirst = isOpen();
      AIPanel.toggle();

      expect({ afterFirst: afterFirst, afterSecond: isOpen() }).toEqual({ afterFirst: true, afterSecond: false });
    });

    it('opens no panel when the panel holds no status', () => {
      mountPanel();

      AIPanel.toggle();

      expect(isOpen()).toBe(false);
    });

    it('opens no panel after a status that says AI is not configured', () => {
      mountPanel();
      AIPanel.showStatus(notConfiguredStatus());

      AIPanel.toggle();

      expect(isOpen()).toBe(false);
    });

    it('opens no panel after a status that holds an error', () => {
      mountPanel();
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
      mountPanel();

      AIPanel.showStatus(configuredStatus());

      expect(isOpen()).toBe(false);
    });
  });

  describe('status after a save', () => {
    it('a status that turns AI on opens the closed panel', () => {
      mountPanel();
      AIPanel.showStatus(notConfiguredStatus());

      AIPanel.showStatusAfterSave(configuredStatus());

      expect(isOpen()).toBe(true);
    });

    it('a status that says AI is configured, after one that said it is, leaves the closed panel closed', () => {
      mountPanel();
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
      mountPanel();
      AIPanel.showStatus(notConfiguredStatus());

      AIPanel.showStatusAfterSave(errorStatus());

      expect(isOpen()).toBe(false);
    });

    it('holds the status after the save, so a toggle opens the panel again after a toggle closes it', () => {
      mountPanel();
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

      expect(headerLines()).toEqual(['AI', 'openai · llama3.1 · localhost:11434']);
    });

    it('each status replaces the header of the open panel', () => {
      openPanel();

      AIPanel.showStatus(openRouterStatus());

      expect(headerLines()).toEqual(['AI', 'openai · qwen2.5 · openrouter.ai']);
    });

    it('a status after a save replaces the header of the open panel', () => {
      openPanel();

      AIPanel.showStatusAfterSave(openRouterStatus());

      expect(headerLines()).toEqual(['AI', 'openai · qwen2.5 · openrouter.ai']);
    });

    it('a status after a save that turns AI on opens the panel with the header of that status', () => {
      mountPanel();
      AIPanel.showStatus(notConfiguredStatus());

      AIPanel.showStatusAfterSave(configuredStatus());

      expect({ open: isOpen(), lines: headerLines() }).toEqual({ open: true, lines: ['AI', 'openai · llama3.1 · localhost:11434'] });
    });

    it('says that the endpoint names no host for a status with an empty host', () => {
      mountPanel();
      AIPanel.showStatus(noHostStatus());
      AIPanel.toggle();

      expect(headerLines()).toEqual(['AI', 'openai · llama3.1 · no host in the endpoint']);
    });
  });

  describe('notice', () => {
    it('shows the notice of a status below the line of the provider, the model and the host', () => {
      mountPanel();
      AIPanel.showStatus(outsideTestedTierStatus());
      AIPanel.toggle();

      expect(headerLines()).toEqual(['AI', 'openai · llama3.1 · localhost:11434', TESTED_TIER_NOTICE]);
    });

    it('shows no notice for a status with an empty notice', () => {
      mountPanel();
      AIPanel.showStatus(testedTierStatus());
      AIPanel.toggle();

      expect(headerLines()).toEqual(['AI', 'anthropic · claude-opus-4-8 · the Anthropic API']);
    });

    it('a status after a save into the tested tier removes the notice, and one out of it adds the notice again', () => {
      mountPanel();
      AIPanel.showStatus(outsideTestedTierStatus());
      AIPanel.toggle();

      AIPanel.showStatusAfterSave(testedTierStatus());
      const intoTestedTier = headerLines();
      AIPanel.showStatusAfterSave(outsideTestedTierStatus());

      expect({ intoTestedTier: intoTestedTier, outOfTestedTier: headerLines() }).toEqual({
        intoTestedTier: ['AI', 'anthropic · claude-opus-4-8 · the Anthropic API'],
        outOfTestedTier: ['AI', 'openai · llama3.1 · localhost:11434', TESTED_TIER_NOTICE],
      });
    });
  });

  describe('where the model source goes', () => {
    it('states below the header that each AI call sends the model source to the host of the status', () => {
      openPanel();

      expect(panelLines()).toEqual(['AI', 'openai · llama3.1 · localhost:11434', 'Each AI call sends the model source to localhost:11434.']);
    });

    it('stays below the notice of the header', () => {
      mountPanel();
      AIPanel.showStatus(outsideTestedTierStatus());
      AIPanel.toggle();

      expect(panelLines()).toEqual(['AI', 'openai · llama3.1 · localhost:11434', TESTED_TIER_NOTICE, expect.stringMatching(/model source to localhost:11434\.$/)]);
    });

    it('a status after a save that changes the endpoint names the new host', () => {
      openPanel();

      AIPanel.showStatusAfterSave(openRouterStatus());

      expect(panelLines()).toEqual(['AI', 'openai · qwen2.5 · openrouter.ai', expect.stringMatching(/model source to openrouter\.ai\.$/)]);
    });

    it('says that no AI call can reach a server, and names no host, for a status with an empty host', () => {
      mountPanel();
      AIPanel.showStatus(noHostStatus());
      AIPanel.toggle();

      expect(panelLines()).toEqual([
        'AI',
        'openai · llama3.1 · no host in the endpoint',
        'No AI call can reach a server with this endpoint. The endpoint must have the form http://host:port/path.',
      ]);
    });

    it('a status after a save that gives the endpoint a host names that host again', () => {
      mountPanel();
      AIPanel.showStatus(noHostStatus());
      AIPanel.toggle();

      AIPanel.showStatusAfterSave(configuredStatus());

      expect(panelLines()).toEqual(['AI', 'openai · llama3.1 · localhost:11434', 'Each AI call sends the model source to localhost:11434.']);
    });
  });

  describe('chat', () => {
    it('shows the instruction field and Send below the statement of where the model source goes', () => {
      openPanel();

      const statement = [...panels()[0].querySelectorAll('p')].find((line) => line.textContent === 'Each AI call sends the model source to localhost:11434.');
      const field = panels()[0].querySelector('textarea');
      const send = [...panels()[0].querySelectorAll('button')].find((button) => button.textContent === 'Send');

      expect([field, send].map((control) => Boolean(statement.compareDocumentPosition(control) & Node.DOCUMENT_POSITION_FOLLOWING))).toEqual([true, true]);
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
