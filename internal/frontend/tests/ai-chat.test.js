import { describe, it, expect, beforeEach, afterEach } from 'vitest';
import { AIChat } from '../desktop/ai-chat.js';

const HOTEL_SOURCE = 'emod = 1\n\nmodel "Hotel" {\n}\n';

function pageStore(source, currentFile) {
  const sourceInput = document.createElement('textarea');
  sourceInput.value = source;

  return { dom: { sourceInput: sourceInput }, currentFile: currentFile };
}

function hotelStore() {
  return pageStore(HOTEL_SOURCE, { name: 'hotel.emod', path: '/models/hotel.emod', content: HOTEL_SOURCE });
}

function recordingEdit(answer) {
  const requests = [];
  const edit = (request) => {
    requests.push(request);

    return answer instanceof Error ? Promise.reject(answer) : Promise.resolve(answer);
  };

  return { requests: requests, edit: edit };
}

function heldEdit() {
  const requests = [];
  let release;
  const held = new Promise((resolve) => { release = resolve; });
  const edit = (request) => {
    requests.push(request);

    return held;
  };

  return { requests: requests, edit: edit, release: (answer) => release(answer) };
}

function chatIn() {
  return document.getElementById('chat-container');
}

function instructionField() {
  return chatIn().querySelector('textarea');
}

function sendButton() {
  return [...chatIn().querySelectorAll('button')].find((button) => button.textContent === 'Send');
}

function typeInstruction(text) {
  instructionField().value = text;
  instructionField().dispatchEvent(new Event('input', { bubbles: true }));
}

function pressInInstruction(key, modifiers) {
  const event = new KeyboardEvent('keydown', Object.assign({ key: key, bubbles: true, cancelable: true }, modifiers));

  return instructionField().dispatchEvent(event);
}

function chatLines() {
  return [...chatIn().querySelectorAll('p')].map((line) => line.textContent);
}

function flush() {
  return new Promise((resolve) => setTimeout(resolve, 0));
}

beforeEach(() => {
  document.body.innerHTML = '<div id="chat-container"></div>';
});

afterEach(() => {
  document.body.innerHTML = '';
});

describe('the chat of the AI panel', () => {
  describe('send', () => {
    it('Send sends the instruction, the text of the source panel and the name of the open file', async () => {
      const recorded = recordingEdit({ source: HOTEL_SOURCE, diff: '', notes: '', usage: { input_tokens: 1, output_tokens: 1 } });
      AIChat.mount(chatIn(), hotelStore(), recorded.edit);
      typeInstruction('A guest can extend a hold once, by one more day');

      sendButton().click();
      await flush();

      expect(recorded.requests).toEqual([
        { instruction: 'A guest can extend a hold once, by one more day', source: HOTEL_SOURCE, filename: 'hotel.emod' },
      ]);
    });

    it('sends the text that the source panel holds at the Send, not the text of the open file', async () => {
      const recorded = recordingEdit({ source: '', diff: '', notes: '', usage: { input_tokens: 0, output_tokens: 0 } });
      const store = hotelStore();
      AIChat.mount(chatIn(), store, recorded.edit);
      store.dom.sourceInput.value = 'emod = 1\n\nmodel "Hotel Group" {\n}\n';
      typeInstruction('Add a context for billing');

      sendButton().click();
      await flush();

      expect(recorded.requests.map((request) => request.source)).toEqual(['emod = 1\n\nmodel "Hotel Group" {\n}\n']);
    });

    it('Cmd-Enter in the instruction field sends one request, and the field gets no new line', async () => {
      const recorded = recordingEdit({ source: '', diff: '', notes: '', usage: { input_tokens: 0, output_tokens: 0 } });
      AIChat.mount(chatIn(), hotelStore(), recorded.edit);
      typeInstruction('Rename the event RoomHeld to HoldPlaced');

      const notCancelled = pressInInstruction('Enter', { metaKey: true });
      await flush();

      expect({ notCancelled: notCancelled, requests: recorded.requests.map((request) => request.instruction) }).toEqual({
        notCancelled: false,
        requests: ['Rename the event RoomHeld to HoldPlaced'],
      });
    });

    it('Ctrl-Enter in the instruction field sends one request', async () => {
      const recorded = recordingEdit({ source: '', diff: '', notes: '', usage: { input_tokens: 0, output_tokens: 0 } });
      AIChat.mount(chatIn(), hotelStore(), recorded.edit);
      typeInstruction('Rename the event RoomHeld to HoldPlaced');

      pressInInstruction('Enter', { ctrlKey: true });
      await flush();

      expect(recorded.requests.map((request) => request.instruction)).toEqual(['Rename the event RoomHeld to HoldPlaced']);
    });

    it('Enter alone sends nothing, and leaves the key to the field, which adds a line', async () => {
      const recorded = recordingEdit({ source: '', diff: '', notes: '', usage: { input_tokens: 0, output_tokens: 0 } });
      AIChat.mount(chatIn(), hotelStore(), recorded.edit);
      typeInstruction('Rename the event RoomHeld to HoldPlaced');

      const notCancelled = pressInInstruction('Enter', {});
      await flush();

      expect({ notCancelled: notCancelled, requests: recorded.requests }).toEqual({ notCancelled: true, requests: [] });
    });

    it('a model with no open file sends no file name', async () => {
      const recorded = recordingEdit({ source: '', diff: '', notes: '', usage: { input_tokens: 0, output_tokens: 0 } });
      AIChat.mount(chatIn(), pageStore(HOTEL_SOURCE, null), recorded.edit);
      typeInstruction('Add a context for billing');

      sendButton().click();
      await flush();

      expect(recorded.requests.map((request) => ({ instruction: request.instruction, source: request.source, namesAFile: Boolean(request.filename) }))).toEqual([
        { instruction: 'Add a context for billing', source: HOTEL_SOURCE, namesAFile: false },
      ]);
    });

    it('the instruction stays in its field after Send', async () => {
      const recorded = recordingEdit({ source: '', diff: '', notes: '', usage: { input_tokens: 0, output_tokens: 0 } });
      AIChat.mount(chatIn(), hotelStore(), recorded.edit);
      typeInstruction('Add a context for billing');

      sendButton().click();
      await flush();

      expect(instructionField().value).toBe('Add a context for billing');
    });
  });

  describe('an instruction with no text', () => {
    it('Send is off before the user types', () => {
      AIChat.mount(chatIn(), hotelStore(), recordingEdit({}).edit);

      expect(sendButton().disabled).toBe(true);
    });

    it('Send is on for an instruction with text, and off again when the user removes the text', () => {
      AIChat.mount(chatIn(), hotelStore(), recordingEdit({}).edit);

      typeInstruction('Add a context for billing');
      const withText = sendButton().disabled;
      typeInstruction('');

      expect({ withText: withText, withoutText: sendButton().disabled }).toEqual({ withText: false, withoutText: true });
    });

    it('an instruction of spaces and new lines keeps Send off, and Send, Cmd-Enter and Ctrl-Enter send nothing', async () => {
      const recorded = recordingEdit({ source: '', diff: '', notes: '', usage: { input_tokens: 0, output_tokens: 0 } });
      AIChat.mount(chatIn(), hotelStore(), recorded.edit);
      typeInstruction('   \n  ');

      sendButton().click();
      pressInInstruction('Enter', { metaKey: true });
      pressInInstruction('Enter', { ctrlKey: true });
      await flush();

      expect({ disabled: sendButton().disabled, requests: recorded.requests }).toEqual({ disabled: true, requests: [] });
    });
  });

  describe('a call that runs', () => {
    it('says that a call runs, and Send is off until the answer', async () => {
      const held = heldEdit();
      AIChat.mount(chatIn(), hotelStore(), held.edit);
      typeInstruction('Add a context for billing');

      sendButton().click();
      await flush();
      const whileRunning = { disabled: sendButton().disabled, lines: chatLines() };
      held.release({ source: '', diff: '', notes: '', usage: { input_tokens: 0, output_tokens: 0 } });
      await flush();

      expect(whileRunning).toEqual({ disabled: true, lines: [expect.stringMatching(/model/i)] });
      expect({ disabled: sendButton().disabled, lines: chatLines() }).toEqual({ disabled: false, lines: [] });
    });

    it('a second Send, Cmd-Enter or Ctrl-Enter while a call runs sends nothing', async () => {
      const held = heldEdit();
      AIChat.mount(chatIn(), hotelStore(), held.edit);
      typeInstruction('Add a context for billing');

      sendButton().click();
      await flush();
      sendButton().disabled = false;
      sendButton().click();
      pressInInstruction('Enter', { metaKey: true });
      pressInInstruction('Enter', { ctrlKey: true });
      await flush();

      expect(held.requests).toHaveLength(1);
    });

    it('an edit of the instruction while a call runs keeps Send off', async () => {
      const held = heldEdit();
      AIChat.mount(chatIn(), hotelStore(), held.edit);
      typeInstruction('Add a context for billing');

      sendButton().click();
      await flush();
      typeInstruction('Add a context for payments');

      expect(sendButton().disabled).toBe(true);
    });

    it('after the answer, Send sends the instruction again', async () => {
      const recorded = recordingEdit({ source: '', diff: '', notes: '', usage: { input_tokens: 0, output_tokens: 0 } });
      AIChat.mount(chatIn(), hotelStore(), recorded.edit);
      typeInstruction('Add a context for billing');

      sendButton().click();
      await flush();
      sendButton().click();
      await flush();

      expect(recorded.requests.map((request) => request.instruction)).toEqual(['Add a context for billing', 'Add a context for billing']);
    });
  });

  describe('a failure', () => {
    it('an error answer shows its message, and Send is on again', async () => {
      const recorded = recordingEdit({ error: 'an API key is required: set EMOD_AI_API_KEY or ANTHROPIC_API_KEY in the environment', usage: { input_tokens: 0, output_tokens: 0 } });
      AIChat.mount(chatIn(), hotelStore(), recorded.edit);
      typeInstruction('Add a context for billing');

      sendButton().click();
      await flush();

      expect({ disabled: sendButton().disabled, lines: chatLines() }).toEqual({
        disabled: false,
        lines: ['an API key is required: set EMOD_AI_API_KEY or ANTHROPIC_API_KEY in the environment'],
      });
    });

    it('a rejected call shows its reason, and Send is on again', async () => {
      const recorded = recordingEdit(new Error('the shell did not answer the edit'));
      AIChat.mount(chatIn(), hotelStore(), recorded.edit);
      typeInstruction('Add a context for billing');

      sendButton().click();
      await flush();

      expect({ disabled: sendButton().disabled, lines: chatLines() }).toEqual({ disabled: false, lines: ['the shell did not answer the edit'] });
    });

    it('the next Send replaces the message of a failure with the line that says that a call runs', async () => {
      const failed = recordingEdit({ error: 'the provider did not answer in 10m0s', usage: { input_tokens: 0, output_tokens: 0 } });
      const held = heldEdit();
      let edit = failed.edit;
      AIChat.mount(chatIn(), hotelStore(), (request) => edit(request));
      typeInstruction('Add a context for billing');
      sendButton().click();
      await flush();

      edit = held.edit;
      sendButton().click();
      await flush();

      expect(chatLines()).toEqual([expect.not.stringContaining('10m0s')]);
      expect(chatLines()).toHaveLength(1);
    });
  });

  describe('the page', () => {
    it('shows a message of a failure in a colour of its own, apart from the line that says that a call runs', async () => {
      const held = heldEdit();
      AIChat.mount(chatIn(), hotelStore(), held.edit);
      typeInstruction('Add a context for billing');
      sendButton().click();
      await flush();
      const runningColour = getComputedStyle(chatIn().querySelector('p')).color;

      held.release({ error: 'the provider did not answer in 10m0s', usage: { input_tokens: 0, output_tokens: 0 } });
      await flush();

      expect(getComputedStyle(chatIn().querySelector('p')).color).not.toBe(runningColour);
    });
  });
});
