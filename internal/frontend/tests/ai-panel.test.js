import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { AIPanel } from '../desktop/ai-panel.js';
import { CtxActions } from '../static/ctx-actions.js';
import { bus } from '../static/bus.js';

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

  return {
    dom: { sourceInput: sourceInput, svg: document.createElementNS('http://www.w3.org/2000/svg', 'svg') },
    currentFile: { name: 'hotel.emod', path: '/models/hotel.emod', content: HOTEL_SOURCE },
    interaction: { selectedNodeId: null },
    nodeById: new Map(),
    addedItemsForContexts: [],
    addedDiagnostics: [],
    addedMarks: [],
  };
}

function proposalAnswer() {
  return { source: HOTEL_SOURCE, diff: '', changes: [], added: [], removed: [], converged: true, attempts: 1, notes: '', usage: { input_tokens: 14210, output_tokens: 5120 } };
}

function questionAnswer() {
  return {
    parts: [
      { text: 'RoomHeld', kind: 'event', name: 'RoomHeld', in_model: true },
      { text: ' records each hold of a room.', kind: '', name: '', in_model: false },
    ],
    usage: { input_tokens: 3120, output_tokens: 240 },
  };
}

function reviewReport() {
  return {
    findings: [{
      file: 'hotel.emod',
      line: 3,
      column: 7,
      severity: 'info',
      message: 'model "Hotel" has no context',
      rule_name: 'ai/missing-slice',
      confidence: 0.82,
      direction: 'add a context for the holds of rooms',
      evidence: 'the model declares no element',
      element: { kind: 'model', name: 'Hotel', scope: '' },
      node_line: 3,
      node_column: 7,
    }],
    threshold: 0.7,
    below_threshold: 0,
    usage: { input_tokens: 6100, output_tokens: 820 },
  };
}

function recordingService(editAnswer, statusAnswer) {
  const edits = [];
  const service = {
    edits: edits,
    editAnswer: editAnswer,
    asks: [],
    askAnswer: questionAnswer(),
    reviews: [],
    reviewAnswer: reviewReport(),
    statusAnswer: statusAnswer || configuredStatus(),
    headerAtEdit: [],
    headerAtAsk: [],
    headerAtReview: [],
    signals: [],
    undoAvailable: [],
    status: () => Promise.resolve(service.statusAnswer),
    setUndoAvailable: (available) => { service.undoAvailable.push(available); },
    edit: (request, signal) => {
      edits.push(request);
      service.signals.push(signal);
      service.headerAtEdit.push(headerLines());

      return service.editAnswer instanceof Promise ? service.editAnswer : Promise.resolve(service.editAnswer);
    },
    ask: (request, signal) => {
      service.asks.push(request);
      service.signals.push(signal);
      service.headerAtAsk.push(headerLines());

      return service.askAnswer instanceof Promise ? service.askAnswer : Promise.resolve(service.askAnswer);
    },
    review: (request, signal) => {
      service.reviews.push(request);
      service.signals.push(signal);
      service.headerAtReview.push(headerLines());

      return service.reviewAnswer instanceof Promise ? service.reviewAnswer : Promise.resolve(service.reviewAnswer);
    },
    moves: [],
    moveFindings: (request) => {
      service.moves.push(request);

      return Promise.resolve({ findings: request.findings });
    },
  };

  return service;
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

const WHAT_RECORDS_A_HOLD = 'What records the hold of a room?';

function askQuestion(text) {
  [...panels()[0].querySelectorAll('label')].find((label) => label.textContent === 'Ask').querySelector('input').click();
  sendInstruction(text);
}

function clickReview() {
  [...panels()[0].querySelectorAll('button')].find((button) => button.textContent === 'Review').click();
}

function clickCancel() {
  [...panels()[0].querySelectorAll('button')].find((button) => button.textContent === 'Cancel').click();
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
  return [...panels()[0].querySelectorAll('h2, p')]
    .filter((line) => !line.closest('.ai-chat') && getComputedStyle(line).display !== 'none' && line.textContent !== '')
    .map((line) => line.textContent);
}

function headerLines() {
  return linesIn(panels()[0].querySelector('.ai-panel-header'));
}

function chatLines() {
  return [...panels()[0].querySelectorAll('.ai-chat p')].map((line) => line.textContent);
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

    it('with no panel mounted, a status, a status after a save, a toggle and a review add no panel', async () => {
      vi.resetModules();
      const { AIPanel: unmounted } = await import('../desktop/ai-panel.js');

      unmounted.showStatus(configuredStatus());
      unmounted.showStatusAfterSave(configuredStatus());
      unmounted.toggle();
      unmounted.review();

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

    describe('after the first call of the session', () => {
      it('the panel holds the statement before the first call, and not after it', async () => {
        openPanel();
        const beforeCall = panelLines();

        sendInstruction('A guest can extend a hold once, by one more day');
        await flush();

        expect({ beforeCall: beforeCall, afterCall: panelLines() }).toEqual({
          beforeCall: ['AI', 'openai · llama3.1 · localhost:11434', 'Each AI call sends the model source to localhost:11434.'],
          afterCall: ['AI', 'openai · llama3.1 · localhost:11434', 'This session: 14210 input tokens, 5120 output tokens'],
        });
      });

      it('the first question of the session ends the statement, as the first change does', async () => {
        openPanel();
        const beforeQuestion = panelLines();

        askQuestion(WHAT_RECORDS_A_HOLD);
        await flush();

        expect({ beforeQuestion: beforeQuestion, afterQuestion: panelLines() }).toEqual({
          beforeQuestion: ['AI', 'openai · llama3.1 · localhost:11434', 'Each AI call sends the model source to localhost:11434.'],
          afterQuestion: ['AI', 'openai · llama3.1 · localhost:11434', 'This session: 3120 input tokens, 240 output tokens'],
        });
      });

      it('the first review of the session ends the statement, as the first change does', async () => {
        openPanel();
        const beforeReview = panelLines();

        clickReview();
        await flush();

        expect({ beforeReview: beforeReview, afterReview: panelLines() }).toEqual({
          beforeReview: ['AI', 'openai · llama3.1 · localhost:11434', 'Each AI call sends the model source to localhost:11434.'],
          afterReview: ['AI', 'openai · llama3.1 · localhost:11434', 'This session: 6100 input tokens, 820 output tokens'],
        });
      });

      it('the statement ends when the call leaves, before its answer', async () => {
        openPanel(recordingService(new Promise(() => {})));

        sendInstruction('A guest can extend a hold once, by one more day');
        await flush();

        expect(panelLines()).not.toContain('Each AI call sends the model source to localhost:11434.');
      });

      it('shows no empty line in the place of the statement', async () => {
        openPanel();

        sendInstruction('A guest can extend a hold once, by one more day');
        await flush();

        const shownEmpty = [...panels()[0].querySelectorAll('p')]
          .filter((line) => getComputedStyle(line).display !== 'none' && line.textContent.trim() === '');
        expect(shownEmpty).toEqual([]);
      });

      it('a status, as at a Show AI Panel, does not bring the statement back', async () => {
        openPanel();
        sendInstruction('A guest can extend a hold once, by one more day');
        await flush();

        AIPanel.showStatus(openRouterStatus());

        expect(panelLines()).toEqual(['AI', 'openai · qwen2.5 · openrouter.ai', 'This session: 14210 input tokens, 5120 output tokens']);
      });

      it('a status after a save does not bring the statement back', async () => {
        openPanel();
        sendInstruction('A guest can extend a hold once, by one more day');
        await flush();

        AIPanel.showStatusAfterSave(openRouterStatus());

        expect(panelLines()).toEqual(['AI', 'openai · qwen2.5 · openrouter.ai', 'This session: 14210 input tokens, 5120 output tokens']);
      });

      it('a status after a save that turns AI off and then on again does not bring the statement back', async () => {
        openPanel();
        sendInstruction('A guest can extend a hold once, by one more day');
        await flush();

        AIPanel.showStatusAfterSave(notConfiguredStatus());
        AIPanel.showStatusAfterSave(configuredStatus());

        expect(panelLines()).toEqual(['AI', 'openai · llama3.1 · localhost:11434', 'This session: 14210 input tokens, 5120 output tokens']);
      });

      it('with a status that names no host, the text that the endpoint names no host stays after a call', async () => {
        const service = recordingService(proposalAnswer(), noHostStatus());
        mountPanel(service);
        AIPanel.showStatus(noHostStatus());
        AIPanel.toggle();

        sendInstruction('A guest can extend a hold once, by one more day');
        await flush();

        expect(panelLines()).toEqual([
          'AI',
          'openai · llama3.1 · no host in the endpoint',
          'This session: 14210 input tokens, 5120 output tokens',
          'No AI call can reach a server with this endpoint. The endpoint must have the form http://host:port/path.',
        ]);
      });

      it('a status with no host after the first call shows the text that the endpoint names no host, and a status with a host removes it', async () => {
        openPanel();
        sendInstruction('A guest can extend a hold once, by one more day');
        await flush();

        AIPanel.showStatusAfterSave(noHostStatus());
        const noHost = panelLines();
        AIPanel.showStatusAfterSave(configuredStatus());

        expect({ noHost: noHost, withHost: panelLines() }).toEqual({
          noHost: [
            'AI',
            'openai · llama3.1 · no host in the endpoint',
            'This session: 14210 input tokens, 5120 output tokens',
            'No AI call can reach a server with this endpoint. The endpoint must have the form http://host:port/path.',
          ],
          withHost: ['AI', 'openai · llama3.1 · localhost:11434', 'This session: 14210 input tokens, 5120 output tokens'],
        });
      });
    });
  });

  describe('the status before a call', () => {
    it('Send asks for the status, and the header names the host of that status when the request leaves', async () => {
      const service = recordingService(proposalAnswer());
      openPanel(service);
      service.statusAnswer = openRouterStatus();

      sendInstruction('A guest can extend a hold once, by one more day');
      await flush();

      expect(service.headerAtEdit).toEqual([['AI', 'openai · qwen2.5 · openrouter.ai']]);
    });

    it('a status that says AI is not configured sends no request, closes the panel, and keeps the statement for the next call', async () => {
      const service = recordingService(proposalAnswer());
      openPanel(service);
      service.statusAnswer = notConfiguredStatus();

      sendInstruction('A guest can extend a hold once, by one more day');
      await flush();
      const afterRefusal = { open: isOpen(), edits: service.edits.length };
      service.statusAnswer = configuredStatus();
      AIPanel.showStatus(configuredStatus());
      AIPanel.toggle();

      expect(afterRefusal).toEqual({ open: false, edits: 0 });
      expect(panelLines()).toContain('Each AI call sends the model source to localhost:11434.');
    });

    it('a Cancel while the panel waits on the status sends no request, and keeps the statement for the next call', async () => {
      const service = recordingService(proposalAnswer());
      openPanel(service);
      let release;
      service.statusAnswer = new Promise((resolve) => { release = resolve; });
      sendInstruction('A guest can extend a hold once, by one more day');
      await flush();

      [...panels()[0].querySelectorAll('button')].find((button) => button.textContent === 'Cancel').click();
      release(configuredStatus());
      await flush();
      AIPanel.showStatus(configuredStatus());

      expect({ edits: service.edits.length, open: isOpen() }).toEqual({ edits: 0, open: true });
      expect(panelLines()).toContain('Each AI call sends the model source to localhost:11434.');
    });

    it('the edit of the service gets the signal of the call, which a Cancel after the status aborts', async () => {
      const service = recordingService(new Promise(() => {}));
      openPanel(service);
      sendInstruction('A guest can extend a hold once, by one more day');
      await flush();
      const abortedBeforeCancel = service.signals[0].aborted;

      [...panels()[0].querySelectorAll('button')].find((button) => button.textContent === 'Cancel').click();

      expect({ edits: service.edits.length, abortedBeforeCancel: abortedBeforeCancel, abortedAfterCancel: service.signals[0].aborted }).toEqual({
        edits: 1,
        abortedBeforeCancel: false,
        abortedAfterCancel: true,
      });
    });

    it('a status that holds an error sends no request, and closes the panel', async () => {
      const service = recordingService(proposalAnswer());
      openPanel(service);
      service.statusAnswer = errorStatus();

      sendInstruction('A guest can extend a hold once, by one more day');
      await flush();

      expect({ open: isOpen(), edits: service.edits.length }).toEqual({ open: false, edits: 0 });
    });

    it('a status that holds an error shows the error in the chat, and Send is on again', async () => {
      const service = recordingService(proposalAnswer());
      openPanel(service);
      service.statusAnswer = errorStatus();

      sendInstruction('A guest can extend a hold once, by one more day');
      await flush();

      const send = [...panels()[0].querySelectorAll('button')].find((button) => button.textContent === 'Send');
      expect({ lines: chatLines(), sendOn: !send.disabled }).toEqual({
        lines: ['effort "extreme" is not one of low, medium, high, xhigh'],
        sendOn: true,
      });
    });

    it('a status that says AI is not configured says in the chat that the instruction was not sent', async () => {
      const service = recordingService(proposalAnswer());
      openPanel(service);
      service.statusAnswer = notConfiguredStatus();

      sendInstruction('A guest can extend a hold once, by one more day');
      await flush();

      expect(chatLines()).toEqual([expect.stringMatching(/not configured[\s\S]*not sent/)]);
    });

    it('a question asks for the status, and the header names the host of that status when the question leaves', async () => {
      const service = recordingService(proposalAnswer());
      openPanel(service);
      service.statusAnswer = openRouterStatus();

      askQuestion(WHAT_RECORDS_A_HOLD);
      await flush();

      expect({ asks: service.asks.map((request) => request.question), headerAtAsk: service.headerAtAsk, edits: service.edits.length }).toEqual({
        asks: [WHAT_RECORDS_A_HOLD],
        headerAtAsk: [['AI', 'openai · qwen2.5 · openrouter.ai']],
        edits: 0,
      });
    });

    it('a status that says AI is not configured sends no question, closes the panel, says in the chat that the question was not sent, and keeps the statement for the next call', async () => {
      const service = recordingService(proposalAnswer());
      openPanel(service);
      service.statusAnswer = notConfiguredStatus();

      askQuestion(WHAT_RECORDS_A_HOLD);
      await flush();
      const afterRefusal = { open: isOpen(), asks: service.asks.length, chat: chatLines() };
      AIPanel.showStatus(configuredStatus());
      AIPanel.toggle();

      expect(afterRefusal).toEqual({ open: false, asks: 0, chat: [expect.stringMatching(/not configured[\s\S]*question was not sent/)] });
      expect(panelLines()).toContain('Each AI call sends the model source to localhost:11434.');
    });

    it('a Cancel while the panel waits on the status sends no question, and keeps the statement for the next call', async () => {
      const service = recordingService(proposalAnswer());
      openPanel(service);
      let release;
      service.statusAnswer = new Promise((resolve) => { release = resolve; });
      askQuestion(WHAT_RECORDS_A_HOLD);
      await flush();

      clickCancel();
      release(configuredStatus());
      await flush();
      AIPanel.showStatus(configuredStatus());

      expect({ asks: service.asks.length, open: isOpen() }).toEqual({ asks: 0, open: true });
      expect(panelLines()).toContain('Each AI call sends the model source to localhost:11434.');
    });

    it('the ask of the service gets the signal of the call, which a Cancel after the status aborts', async () => {
      const service = recordingService(proposalAnswer());
      service.askAnswer = new Promise(() => {});
      openPanel(service);
      askQuestion(WHAT_RECORDS_A_HOLD);
      await flush();
      const abortedBeforeCancel = service.signals[0].aborted;

      clickCancel();

      expect({ asks: service.asks.length, abortedBeforeCancel: abortedBeforeCancel, abortedAfterCancel: service.signals[0].aborted }).toEqual({
        asks: 1,
        abortedBeforeCancel: false,
        abortedAfterCancel: true,
      });
    });

    it('a review asks for the status, and the header names the host of that status when the review leaves', async () => {
      const service = recordingService(proposalAnswer());
      openPanel(service);
      service.statusAnswer = openRouterStatus();

      clickReview();
      await flush();

      expect({ reviews: service.reviews, headerAtReview: service.headerAtReview, edits: service.edits.length, asks: service.asks.length, chat: chatLines() }).toEqual({
        reviews: [{ source: HOTEL_SOURCE, filename: 'hotel.emod' }],
        headerAtReview: [['AI', 'openai · qwen2.5 · openrouter.ai']],
        edits: 0,
        asks: 0,
        chat: ['1 finding (0 below the confidence threshold 0.70)'],
      });
    });

    it('a status that says AI is not configured starts no review, closes the panel, says in the chat that the review was not started, and keeps the statement for the next call', async () => {
      const service = recordingService(proposalAnswer());
      openPanel(service);
      service.statusAnswer = notConfiguredStatus();

      clickReview();
      await flush();
      const afterRefusal = { open: isOpen(), reviews: service.reviews.length, chat: chatLines() };
      AIPanel.showStatus(configuredStatus());
      AIPanel.toggle();

      expect(afterRefusal).toEqual({ open: false, reviews: 0, chat: ['AI is not configured, so the review was not started.'] });
      expect(panelLines()).toContain('Each AI call sends the model source to localhost:11434.');
    });

    it('the review of the service gets the signal of the call, which a Cancel after the status aborts', async () => {
      const service = recordingService(proposalAnswer());
      service.reviewAnswer = new Promise(() => {});
      openPanel(service);
      clickReview();
      await flush();
      const abortedBeforeCancel = service.signals[0].aborted;

      clickCancel();

      expect({ reviews: service.reviews.length, abortedBeforeCancel: abortedBeforeCancel, abortedAfterCancel: service.signals[0].aborted }).toEqual({
        reviews: 1,
        abortedBeforeCancel: false,
        abortedAfterCancel: true,
      });
    });
  });

  describe('tokens of the session', () => {
    async function sendAnswered(service, answer) {
      service.editAnswer = answer;
      sendInstruction('A guest can extend a hold once, by one more day');
      await flush();
    }

    it('adds the input tokens and the output tokens of each answer, and shows both sums below the provider, the model and the host', async () => {
      const service = recordingService(proposalAnswer());
      openPanel(service);

      await sendAnswered(service, Object.assign(proposalAnswer(), { usage: { input_tokens: 14210, output_tokens: 5120 } }));
      await sendAnswered(service, Object.assign(proposalAnswer(), { usage: { input_tokens: 3000, output_tokens: 800 } }));

      expect(headerLines()).toEqual(['AI', 'openai · llama3.1 · localhost:11434', 'This session: 17210 input tokens, 5920 output tokens']);
    });

    it('a failure that answers tokens adds them', async () => {
      const service = recordingService(proposalAnswer());
      openPanel(service);

      await sendAnswered(service, Object.assign(proposalAnswer(), { usage: { input_tokens: 14210, output_tokens: 5120 } }));
      await sendAnswered(service, { error: 'the provider did not answer in 10m0s', usage: { input_tokens: 2000, output_tokens: 300 } });

      expect(headerLines()).toContain('This session: 16210 input tokens, 5420 output tokens');
    });

    it.each([
      ['an edit', (service) => sendAnswered(service, { error: 'the shell did not answer the edit' }), 'the shell did not answer the edit'],
      ['a review', async (service) => {
        service.reviewAnswer = { error: 'the provider did not answer in 5m0s' };
        clickReview();
        await flush();
      }, 'the provider did not answer in 5m0s'],
    ])('a failure of %s with no tokens adds nothing', async (_, fail, error) => {
      const service = recordingService(proposalAnswer());
      openPanel(service);
      await sendAnswered(service, Object.assign(proposalAnswer(), { usage: { input_tokens: 14210, output_tokens: 5120 } }));

      await fail(service);

      expect({
        tokens: headerLines().filter((line) => line.startsWith('This session')),
        chat: chatLines(),
      }).toEqual({
        tokens: ['This session: 14210 input tokens, 5120 output tokens'],
        chat: [error],
      });
    });

    it('before the first call that answers tokens the header has no line of tokens, also after a failure with no tokens', async () => {
      const service = recordingService(proposalAnswer());
      openPanel(service);
      const beforeCall = headerLines();

      await sendAnswered(service, { error: 'an API key is required: set EMOD_AI_API_KEY or ANTHROPIC_API_KEY in the environment' });
      await sendAnswered(service, { error: 'the provider refused the call', usage: { input_tokens: 0, output_tokens: 0 } });

      expect({ beforeCall: beforeCall, afterFailures: headerLines() }).toEqual({
        beforeCall: ['AI', 'openai · llama3.1 · localhost:11434'],
        afterFailures: ['AI', 'openai · llama3.1 · localhost:11434'],
      });
    });

    it('a call that its status refuses adds no tokens', async () => {
      const service = recordingService(Object.assign(proposalAnswer(), { usage: { input_tokens: 14210, output_tokens: 5120 } }), notConfiguredStatus());
      openPanel(service);

      await sendAnswered(service, service.editAnswer);
      service.statusAnswer = configuredStatus();
      AIPanel.showStatus(configuredStatus());
      AIPanel.toggle();

      expect(headerLines()).toEqual(['AI', 'openai · llama3.1 · localhost:11434']);
    });

    it('a status, a status after a save and a toggle of the panel keep the count', async () => {
      const service = recordingService(proposalAnswer());
      openPanel(service);
      await sendAnswered(service, Object.assign(proposalAnswer(), { usage: { input_tokens: 14210, output_tokens: 5120 } }));

      AIPanel.showStatus(openRouterStatus());
      AIPanel.showStatusAfterSave(openRouterStatus());
      AIPanel.toggle();
      AIPanel.toggle();

      expect(headerLines()).toEqual(['AI', 'openai · qwen2.5 · openrouter.ai', 'This session: 14210 input tokens, 5120 output tokens']);
    });

    it('a status after a save that turns AI off and on again keeps the count', async () => {
      const service = recordingService(proposalAnswer());
      openPanel(service);
      await sendAnswered(service, Object.assign(proposalAnswer(), { usage: { input_tokens: 14210, output_tokens: 5120 } }));

      AIPanel.showStatusAfterSave(notConfiguredStatus());
      AIPanel.showStatusAfterSave(configuredStatus());

      expect(headerLines()).toContain('This session: 14210 input tokens, 5120 output tokens');
    });

    it('adds the tokens of the answer to a question to the tokens of a change', async () => {
      const service = recordingService(proposalAnswer());
      openPanel(service);
      await sendAnswered(service, Object.assign(proposalAnswer(), { usage: { input_tokens: 14210, output_tokens: 5120 } }));

      service.askAnswer = Object.assign(questionAnswer(), { usage: { input_tokens: 3120, output_tokens: 240 } });
      askQuestion(WHAT_RECORDS_A_HOLD);
      await flush();

      expect(headerLines()).toEqual(['AI', 'openai · llama3.1 · localhost:11434', 'This session: 17330 input tokens, 5360 output tokens']);
    });

    it('adds the tokens of a review report to the tokens of a change', async () => {
      const service = recordingService(proposalAnswer());
      openPanel(service);
      await sendAnswered(service, Object.assign(proposalAnswer(), { usage: { input_tokens: 14210, output_tokens: 5120 } }));

      clickReview();
      await flush();

      expect(headerLines()).toEqual(['AI', 'openai · llama3.1 · localhost:11434', 'This session: 20310 input tokens, 5940 output tokens']);
    });

    it('a question that its status refuses adds no tokens', async () => {
      const service = recordingService(proposalAnswer(), notConfiguredStatus());
      openPanel(service);

      askQuestion(WHAT_RECORDS_A_HOLD);
      await flush();
      service.statusAnswer = configuredStatus();
      AIPanel.showStatus(configuredStatus());
      AIPanel.toggle();

      expect(headerLines()).toEqual(['AI', 'openai · llama3.1 · localhost:11434']);
    });

    it('shows the tokens above the notice of the header', async () => {
      const service = recordingService(proposalAnswer(), outsideTestedTierStatus());
      mountPanel(service);
      AIPanel.showStatus(outsideTestedTierStatus());
      AIPanel.toggle();

      await sendAnswered(service, Object.assign(proposalAnswer(), { usage: { input_tokens: 14210, output_tokens: 5120 } }));

      expect(headerLines()).toEqual(['AI', 'openai · llama3.1 · localhost:11434', 'This session: 14210 input tokens, 5120 output tokens', TESTED_TIER_NOTICE]);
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

    it('tells the service whether Undo can go back: false at the mount, and true after an Accept', async () => {
      const service = recordingService(proposalAnswer());
      openPanel(service);
      sendInstruction('Rename the model to Hotel Group');
      await flush();

      [...panels()[0].querySelectorAll('button')].find((button) => button.textContent === 'Accept').click();

      expect(service.undoAvailable).toEqual([false, true]);
    });
  });

  describe('a review from outside the panel', () => {
    function cancelButton() {
      return [...panels()[0].querySelectorAll('button')].find((button) => button.textContent === 'Cancel');
    }

    it('opens the closed panel and starts the review of the text of the source panel, with the focus on Cancel', async () => {
      const service = recordingService(proposalAnswer());
      service.reviewAnswer = new Promise(() => {});
      mountPanel(service);
      AIPanel.showStatus(configuredStatus());
      const openBefore = isOpen();

      AIPanel.review();
      await flush();

      expect({ openBefore: openBefore, open: isOpen(), reviews: service.reviews, focusOnCancel: document.activeElement === cancelButton() }).toEqual({
        openBefore: false,
        open: true,
        reviews: [{ source: HOTEL_SOURCE, filename: 'hotel.emod' }],
        focusOnCancel: true,
      });
    });

    it('opens the panel before the focus moves to Cancel, because WebKit gives no focus to a control in a hidden panel', () => {
      const service = recordingService(proposalAnswer());
      service.reviewAnswer = new Promise(() => {});
      mountPanel(service);
      AIPanel.showStatus(configuredStatus());
      const openWhenTheFocusMoved = [];
      panels()[0].addEventListener('focusin', () => openWhenTheFocusMoved.push(isOpen()));

      AIPanel.review();

      expect(openWhenTheFocusMoved).toEqual([true]);
    });

    it('while a call runs, opens the closed panel and starts nothing', async () => {
      const service = recordingService(proposalAnswer());
      service.askAnswer = new Promise(() => {});
      openPanel(service);
      askQuestion(WHAT_RECORDS_A_HOLD);
      await flush();
      AIPanel.toggle();
      const openBefore = isOpen();

      AIPanel.review();
      await flush();

      expect({ openBefore: openBefore, open: isOpen(), reviews: service.reviews, asks: service.asks.length }).toEqual({ openBefore: false, open: true, reviews: [], asks: 1 });
    });
  });

  describe('the findings of a review', () => {
    function storeWithDiagnosticsPanel() {
      document.body.insertAdjacentHTML('beforeend',
        '<div id="diagnostics-badge" style="display:none"></div><div id="diagnostics-panel" class="hidden"><div id="diagnostics-list"></div></div>');
      const store = hotelStore();
      store.dom.diagnosticsBadge = document.getElementById('diagnostics-badge');
      store.dom.diagnosticsPanel = document.getElementById('diagnostics-panel');
      store.dom.diagnosticsList = document.getElementById('diagnostics-list');

      return store;
    }

    function diagnosticsRows(store) {
      return [...store.dom.diagnosticsList.querySelectorAll('.diag-item')].map((row) => row.textContent);
    }

    function openPanelOn(store, service) {
      AIPanel.mount(store, service);
      AIPanel.showStatus(configuredStatus());
      AIPanel.toggle();
    }

    function otherReviewReport() {
      const report = reviewReport();
      report.findings[0].message = 'model "Hotel" names no room';

      return report;
    }

    it('shows the findings of a review that answers in the diagnostics panel, with the label AI and the confidence', async () => {
      const store = storeWithDiagnosticsPanel();
      openPanelOn(store, recordingService(proposalAnswer()));

      clickReview();
      await flush();

      const rows = diagnosticsRows(store);
      expect(rows).toHaveLength(1);
      ['AI', '[ai/missing-slice]', 'model "Hotel" has no context', 'confidence 0.82'].forEach((part) => expect(rows[0]).toContain(part));
    });

    it('hands the findings the text that the review was sent for, so a review of a text that changed while it ran moves at once', async () => {
      const store = storeWithDiagnosticsPanel();
      const service = recordingService(proposalAnswer());
      let release;
      service.reviewAnswer = new Promise((resolve) => { release = resolve; });
      openPanelOn(store, service);
      clickReview();
      await flush();

      store.dom.sourceInput.value = HOTEL_SOURCE + '\ncontext "Rooms" {\n}\n';
      release(reviewReport());
      await flush();

      expect(service.moves.map((request) => ({ source: request.source, filename: request.filename }))).toEqual([
        { source: HOTEL_SOURCE + '\ncontext "Rooms" {\n}\n', filename: 'hotel.emod' },
      ]);
    });

    it('shows the findings of a review that answers after a Save As of the reviewed model while it ran, and keeps them across the next redraw', async () => {
      const store = storeWithDiagnosticsPanel();
      const service = recordingService(proposalAnswer());
      let release;
      service.reviewAnswer = new Promise((resolve) => { release = resolve; });
      openPanelOn(store, service);
      clickReview();
      await flush();

      const previousFile = store.currentFile;
      store.currentFile = { name: 'hotel-v2.emod', path: '/models/hotel-v2.emod', content: HOTEL_SOURCE };
      bus.emit('model:saved', { store: store, previousFile: previousFile });
      release(reviewReport());
      await flush();
      bus.emit('model:updated', { store: store });

      expect(diagnosticsRows(store)).toHaveLength(1);
    });

    it('a review that answers an error shows the error in the chat and leaves the findings of the last review as they are', async () => {
      const store = storeWithDiagnosticsPanel();
      const service = recordingService(proposalAnswer());
      openPanelOn(store, service);
      clickReview();
      await flush();
      const rowsBefore = diagnosticsRows(store);

      service.reviewAnswer = { error: 'the provider is unavailable' };
      clickReview();
      await flush();

      expect({ rowsBefore: rowsBefore.length, rows: diagnosticsRows(store), chat: chatLines() }).toEqual({
        rowsBefore: 1,
        rows: rowsBefore,
        chat: ['the provider is unavailable'],
      });
    });

    it.each([
      ['a review that is stopped', async (service) => {
        let release;
        service.reviewAnswer = new Promise((resolve) => { release = resolve; });
        clickReview();
        await flush();
        clickCancel();
        await flush();
        release(otherReviewReport());
        await flush();
      }],
      ['a review that is refused because AI is not configured', async (service) => {
        service.statusAnswer = notConfiguredStatus();
        service.reviewAnswer = otherReviewReport();
        clickReview();
        await flush();
      }],
    ])('%s leaves the findings of the last review as they are', async (_, reviewAgain) => {
      const store = storeWithDiagnosticsPanel();
      const service = recordingService(proposalAnswer());
      openPanelOn(store, service);
      clickReview();
      await flush();
      const rowsBefore = diagnosticsRows(store);

      await reviewAgain(service);

      expect(rowsBefore).toHaveLength(1);
      expect(diagnosticsRows(store)).toEqual(rowsBefore);
    });
  });

  describe('Convert to DCB', () => {
    const RESERVATIONS = { id: 'context-1', type: 'context', label: 'Reservations' };

    function storeWithContext(context) {
      const store = hotelStore();
      store.nodeById.set(context.id, context);
      store.interaction.ctxMenu = { targetCtxId: context.id };

      return store;
    }

    function itemLabelsFor(store, context) {
      store.nodeById.set(context.id, context);
      store.interaction.ctxMenu = { targetCtxId: context.id };

      return CtxActions.addedItemsOfMenu(store).map((item) => item.label);
    }

    it('after a status that says AI is configured, a context with no mode or in mode aggregate gets the item, and a context in mode dcb or mixed does not', () => {
      const store = hotelStore();
      AIPanel.mount(store, recordingService(proposalAnswer()));
      AIPanel.showStatus(configuredStatus());

      expect({
        noMode: itemLabelsFor(store, RESERVATIONS),
        aggregate: itemLabelsFor(store, Object.assign({}, RESERVATIONS, { mode: 'aggregate' })),
        dcb: itemLabelsFor(store, Object.assign({}, RESERVATIONS, { mode: 'dcb' })),
        mixed: itemLabelsFor(store, Object.assign({}, RESERVATIONS, { mode: 'mixed' })),
      }).toEqual({ noMode: ['Convert to DCB'], aggregate: ['Convert to DCB'], dcb: [], mixed: [] });
    });

    it.each([
      ['no status', () => {}],
      ['a status that says AI is not configured', () => AIPanel.showStatus(notConfiguredStatus())],
      ['a status that holds an error', () => AIPanel.showStatus(errorStatus())],
      ['a status that says AI is configured, then one that says it is not', () => {
        AIPanel.showStatus(configuredStatus());
        AIPanel.showStatus(notConfiguredStatus());
      }],
    ])('with %s, no context gets the item', (_, showStatuses) => {
      const store = hotelStore();
      AIPanel.mount(store, recordingService(proposalAnswer()));

      showStatuses();

      expect(itemLabelsFor(store, RESERVATIONS)).toEqual([]);
    });

    it('running the item on a hidden panel opens the panel and sends one conversion of the context through the service, whose tokens add to the session', async () => {
      const store = storeWithContext(RESERVATIONS);
      const service = recordingService(proposalAnswer());
      AIPanel.mount(store, service);
      AIPanel.showStatus(configuredStatus());
      const openBefore = isOpen();

      const ran = CtxActions.runAddedItem(store, 'convert-to-dcb');
      await flush();

      expect({ openBefore: openBefore, ran: ran, open: isOpen(), edits: service.edits, tokens: headerLines().find((line) => line.startsWith('This session')) }).toEqual({
        openBefore: false,
        ran: true,
        open: true,
        edits: [{
          call_number: 1,
          instruction: 'Convert context "Reservations" to mode dcb.',
          source: HOTEL_SOURCE,
          filename: 'hotel.emod',
          focus: { kind: 'context', name: 'Reservations' },
          convert_to_dcb: true,
        }],
        tokens: 'This session: 14210 input tokens, 5120 output tokens',
      });
    });

    it('when the status at the call says AI is not configured, running the item shows the refusal of a change and sends no edit', async () => {
      const store = storeWithContext(RESERVATIONS);
      const service = recordingService(proposalAnswer());
      AIPanel.mount(store, service);
      AIPanel.showStatus(configuredStatus());
      service.statusAnswer = notConfiguredStatus();

      CtxActions.runAddedItem(store, 'convert-to-dcb');
      await flush();

      expect({ edits: service.edits, lines: chatLines() }).toEqual({
        edits: [],
        lines: ['AI is not configured, so the instruction was not sent.'],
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
