import { describe, it, expect, beforeEach, afterEach, onTestFinished, vi } from 'vitest';
import { AIChat } from '../desktop/ai-chat.js';
import { bus } from '../static/bus.js';

const HOTEL_SOURCE = 'emod = 1\n\nmodel "Hotel" {\n}\n';

function pageStore(source, currentFile) {
  const sourceInput = document.createElement('textarea');
  sourceInput.value = source;

  return { dom: { sourceInput: sourceInput }, currentFile: currentFile, interaction: { selectedNodeId: null }, nodeById: new Map() };
}

function openDetailPanelOf(store, node) {
  store.nodeById.set(node.id, node);
  store.interaction.selectedNodeId = node.id;
}

function closeDetailPanel(store) {
  store.interaction.selectedNodeId = null;
}

const ROOM_HELD = { id: 'node-event-room-held', type: 'event', label: 'RoomHeld' };
const HOLD_ROOM = { id: 'node-command-hold-room', type: 'command', label: 'HoldRoom' };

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

function heldCalls() {
  const calls = [];
  const start = (request, signal) => new Promise((resolve, reject) => {
    calls.push({ request: request, signal: signal, resolve: resolve, reject: reject });
  });

  return { calls: calls, edit: start, ask: start, review: start };
}

function cancelButton() {
  return [...chatIn().querySelectorAll('button')].find((button) => button.textContent === 'Cancel');
}

function pressEscapeIn(target) {
  return target.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }));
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

function headings() {
  return [...chatIn().querySelectorAll('h3')].map((heading) => heading.textContent);
}

function buttonNames() {
  return [...chatIn().querySelectorAll('button')].map((shown) => shown.textContent);
}

function modeOption(name) {
  return [...chatIn().querySelectorAll('label')].find((label) => label.textContent === name).querySelector('input');
}

function switchTo(name) {
  modeOption(name).click();
}

function checkedMode() {
  return ['Change', 'Ask'].filter((name) => modeOption(name).checked);
}

function flush() {
  return new Promise((resolve) => setTimeout(resolve, 0));
}

const HOTEL_GROUP_SOURCE = 'emod = 1\n\nmodel "Hotel Group" {\n  # the group of hotels\n}\n';

const HOTEL_DIFF = [
  '@@ -1,4 +1,5 @@',
  ' emod = 1',
  ' ',
  '-model "Hotel" {',
  '+model "Hotel Group" {',
  '+  # the group of hotels',
  ' }',
  '@@ -9,2 +10,1 @@',
  '-  # a draft of the hold rules',
  '-  # the hold rules',
  '\\ No newline at end of file',
  '',
].join('\n');

const HOTEL_NOTES = 'UnreleasedHoldsView does not subscribe to HoldExtended, so ExpiredHoldReleaser\nstill releases a hold 24 hours after RoomHeld.';

function hotelProposal(overrides) {
  return Object.assign({
    source: HOTEL_GROUP_SOURCE,
    diff: HOTEL_DIFF,
    changes: [],
    added: [],
    removed: [],
    converged: true,
    attempts: 2,
    notes: HOTEL_NOTES,
    usage: { input_tokens: 14210, output_tokens: 5120 },
  }, overrides);
}

function shownText() {
  return [...chatIn().querySelectorAll('h3, p, div')]
    .filter((shown) => shown.children.length === 0 && getComputedStyle(shown).display !== 'none')
    .map((shown) => shown.textContent);
}

function diffLine(text) {
  return [...chatIn().querySelectorAll('div')].find((line) => line.children.length === 0 && line.textContent === text);
}

async function sendFor(answer, store) {
  const recorded = recordingEdit(answer);
  AIChat.mount(chatIn(), store || hotelStore(), recorded.edit);
  typeInstruction('Rename the model to Hotel Group');
  sendButton().click();
  await flush();

  return recorded;
}

const UNKNOWN_EVENT = { file: '', line: 12, rule: 'known-event', severity: 'error', message: 'unknown event HoldExtnded' };

function namedButton(name) {
  return [...chatIn().querySelectorAll('button')].find((button) => button.textContent.startsWith(name));
}

const TYPED_SOURCE = HOTEL_SOURCE + '\ncontext "Billing" {\n}\n';

function writeSourcePanel(store, text) {
  store.dom.sourceInput.value = text;
  bus.emit('source:changed', { store: store });
}

function openFile(store, file) {
  writeSourcePanel(store, file.content);
  store.currentFile = file;
  bus.emit('model:updated', { store: store });
}

function saveAt(store, file) {
  const previousFile = store.currentFile;
  store.currentFile = file;
  bus.emit('model:saved', { store: store, previousFile: previousFile });
}

function showDiagramEdit(store, state) {
  Object.assign(store, state);
  bus.emit('diagram-edit:changed', { store: store });
}

let applies = [];
const recordApply = (event) => applies.push(event);

beforeEach(() => {
  document.body.innerHTML = '<div id="chat-container"></div>';
  applies = [];
  bus.on('ai:apply', recordApply);
});

afterEach(() => {
  bus.off('ai:apply', recordApply);
  document.body.innerHTML = '';
});

describe('the chat of the AI panel', () => {
  describe('send', () => {
    it('Send sends the instruction, the text of the source panel and the name of the open file', async () => {
      const recorded = recordingEdit({ source: HOTEL_SOURCE, diff: '', changes: [], notes: '', usage: { input_tokens: 1, output_tokens: 1 } });
      AIChat.mount(chatIn(), hotelStore(), recorded.edit);
      typeInstruction('A guest can extend a hold once, by one more day');

      sendButton().click();
      await flush();

      expect(recorded.requests).toEqual([
        { call_number: 1, instruction: 'A guest can extend a hold once, by one more day', source: HOTEL_SOURCE, filename: 'hotel.emod' },
      ]);
    });

    it('sends the text that the source panel holds at the Send, not the text of the open file', async () => {
      const recorded = recordingEdit({ source: '', diff: '', changes: [], notes: '', usage: { input_tokens: 0, output_tokens: 0 } });
      const store = hotelStore();
      AIChat.mount(chatIn(), store, recorded.edit);
      store.dom.sourceInput.value = 'emod = 1\n\nmodel "Hotel Group" {\n}\n';
      typeInstruction('Add a context for billing');

      sendButton().click();
      await flush();

      expect(recorded.requests.map((request) => request.source)).toEqual(['emod = 1\n\nmodel "Hotel Group" {\n}\n']);
    });

    it('Cmd-Enter in the instruction field sends one request, and the field gets no new line', async () => {
      const recorded = recordingEdit({ source: '', diff: '', changes: [], notes: '', usage: { input_tokens: 0, output_tokens: 0 } });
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
      const recorded = recordingEdit({ source: '', diff: '', changes: [], notes: '', usage: { input_tokens: 0, output_tokens: 0 } });
      AIChat.mount(chatIn(), hotelStore(), recorded.edit);
      typeInstruction('Rename the event RoomHeld to HoldPlaced');

      pressInInstruction('Enter', { ctrlKey: true });
      await flush();

      expect(recorded.requests.map((request) => request.instruction)).toEqual(['Rename the event RoomHeld to HoldPlaced']);
    });

    it('Enter alone sends nothing, and leaves the key to the field, which adds a line', async () => {
      const recorded = recordingEdit({ source: '', diff: '', changes: [], notes: '', usage: { input_tokens: 0, output_tokens: 0 } });
      AIChat.mount(chatIn(), hotelStore(), recorded.edit);
      typeInstruction('Rename the event RoomHeld to HoldPlaced');

      const notCancelled = pressInInstruction('Enter', {});
      await flush();

      expect({ notCancelled: notCancelled, requests: recorded.requests }).toEqual({ notCancelled: true, requests: [] });
    });

    it('a model with no open file sends no file name', async () => {
      const recorded = recordingEdit({ source: '', diff: '', changes: [], notes: '', usage: { input_tokens: 0, output_tokens: 0 } });
      AIChat.mount(chatIn(), pageStore(HOTEL_SOURCE, null), recorded.edit);
      typeInstruction('Add a context for billing');

      sendButton().click();
      await flush();

      expect(recorded.requests.map((request) => ({ instruction: request.instruction, source: request.source, namesAFile: Boolean(request.filename) }))).toEqual([
        { instruction: 'Add a context for billing', source: HOTEL_SOURCE, namesAFile: false },
      ]);
    });

    it('the instruction stays in its field after Send', async () => {
      const recorded = recordingEdit({ source: '', diff: '', changes: [], notes: '', usage: { input_tokens: 0, output_tokens: 0 } });
      AIChat.mount(chatIn(), hotelStore(), recorded.edit);
      typeInstruction('Add a context for billing');

      sendButton().click();
      await flush();

      expect(instructionField().value).toBe('Add a context for billing');
    });
  });

  describe('focus', () => {
    function focusLines() {
      return shownText().filter((line) => /^focus\b/i.test(line));
    }

    it('sends the type and the label of the node whose detail panel is open at each Send as the focus, and no focus after the detail panel closes', async () => {
      const recorded = recordingEdit(hotelProposal());
      const store = hotelStore();
      AIChat.mount(chatIn(), store, recorded.edit);
      typeInstruction('A guest can extend a hold once, by one more day');

      openDetailPanelOf(store, ROOM_HELD);
      sendButton().click();
      await flush();
      openDetailPanelOf(store, HOLD_ROOM);
      sendButton().click();
      await flush();
      closeDetailPanel(store);
      sendButton().click();
      await flush();

      expect(recorded.requests.map((request) => request.focus)).toEqual([{ kind: 'event', name: 'RoomHeld' }, { kind: 'command', name: 'HoldRoom' }, undefined]);
    });

    it('shows the focus of the call of the shown proposal, also when the selection changes while the call runs', async () => {
      const held = heldEdit();
      const store = hotelStore();
      openDetailPanelOf(store, ROOM_HELD);
      AIChat.mount(chatIn(), store, held.edit);
      typeInstruction('A guest can extend a hold once, by one more day');
      sendButton().click();
      await flush();

      openDetailPanelOf(store, HOLD_ROOM);
      held.release(hotelProposal());
      await flush();

      expect(focusLines()).toEqual([expect.stringContaining('event RoomHeld')]);
    });

    it('shows no focus for the proposal of a call with no focus', async () => {
      const recorded = recordingEdit(hotelProposal());
      const store = hotelStore();
      openDetailPanelOf(store, ROOM_HELD);
      AIChat.mount(chatIn(), store, recorded.edit);
      typeInstruction('A guest can extend a hold once, by one more day');
      sendButton().click();
      await flush();
      const withFocus = focusLines();

      closeDetailPanel(store);
      sendButton().click();
      await flush();

      expect({ withFocus: withFocus, withoutFocus: focusLines() }).toEqual({ withFocus: [expect.stringContaining('event RoomHeld')], withoutFocus: [] });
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
      const recorded = recordingEdit({ source: '', diff: '', changes: [], notes: '', usage: { input_tokens: 0, output_tokens: 0 } });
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
      held.release({ source: '', diff: '', changes: [], notes: '', usage: { input_tokens: 0, output_tokens: 0 } });
      await flush();

      expect(whileRunning).toEqual({ disabled: true, lines: [expect.stringMatching(/model/i)] });
      expect({ disabled: sendButton().disabled, runningLineShown: chatLines().includes(whileRunning.lines[0]) }).toEqual({ disabled: false, runningLineShown: false });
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
      const recorded = recordingEdit({ source: '', diff: '', changes: [], notes: '', usage: { input_tokens: 0, output_tokens: 0 } });
      AIChat.mount(chatIn(), hotelStore(), recorded.edit);
      typeInstruction('Add a context for billing');

      sendButton().click();
      await flush();
      sendButton().click();
      await flush();

      expect(recorded.requests.map((request) => request.instruction)).toEqual(['Add a context for billing', 'Add a context for billing']);
    });
  });

  describe('cancel', () => {
    function documentKeys() {
      const heard = [];
      const hear = (event) => heard.push(event.key);
      document.addEventListener('keydown', hear);
      onTestFinished(() => document.removeEventListener('keydown', hear));

      return heard;
    }

    async function sendHeldCall(store) {
      const held = heldCalls();
      const chat = AIChat.mount(chatIn(), store || hotelStore(), held.edit);
      typeInstruction('A guest can extend a hold once, by one more day');
      sendButton().click();
      await flush();

      return { held: held, chat: chat };
    }

    it('shows Cancel while a call runs, and no Cancel before the first Send or after the answer', async () => {
      const held = heldCalls();
      AIChat.mount(chatIn(), hotelStore(), held.edit);
      typeInstruction('A guest can extend a hold once, by one more day');
      const beforeSend = Boolean(cancelButton());

      sendButton().click();
      await flush();
      const whileRunning = Boolean(cancelButton());
      held.calls[0].resolve(hotelProposal());
      await flush();

      expect({ beforeSend: beforeSend, whileRunning: whileRunning, afterAnswer: Boolean(cancelButton()) }).toEqual({
        beforeSend: false,
        whileRunning: true,
        afterAnswer: false,
      });
    });

    it('Cancel aborts the signal of its call, and the chat says that the call stopped and the model did not change, with no line that the model works', async () => {
      const { held } = await sendHeldCall();
      const runningLine = chatLines()[0];

      cancelButton().click();

      expect({ aborted: held.calls[0].signal.aborted, lines: chatLines(), runningLineShown: chatLines().includes(runningLine) }).toEqual({
        aborted: true,
        lines: [expect.stringMatching(/stopped.*did not change/i)],
        runningLineShown: false,
      });
    });

    it('the signal of a call that ends with its answer is not aborted', async () => {
      const { held } = await sendHeldCall();

      held.calls[0].resolve(hotelProposal());
      await flush();

      expect({ aborted: held.calls[0].signal.aborted, notesShown: shownText().includes('Notes') }).toEqual({ aborted: false, notesShown: true });
    });

    it('Escape in the instruction field while a call runs stops the call, and a keydown listener on the document does not hear it', async () => {
      const { held } = await sendHeldCall();
      const heard = documentKeys();

      pressEscapeIn(instructionField());

      expect({ aborted: held.calls[0].signal.aborted, lines: chatLines(), heard: heard, cancelShown: Boolean(cancelButton()) }).toEqual({
        aborted: true,
        lines: [expect.stringMatching(/stopped/i)],
        heard: [],
        cancelShown: false,
      });
    });

    it('Escape while no call runs aborts nothing, and a keydown listener on the document hears it', async () => {
      const { held } = await sendHeldCall();
      held.calls[0].resolve(hotelProposal());
      await flush();
      const heard = documentKeys();

      pressEscapeIn(instructionField());

      expect({ aborted: held.calls[0].signal.aborted, heard: heard, notesShown: shownText().includes('Notes') }).toEqual({
        aborted: false,
        heard: ['Escape'],
        notesShown: true,
      });
    });

    it('after a click of Send the focus is on Cancel, and Escape then stops the call', async () => {
      const { held } = await sendHeldCall();
      const focusedAfterClick = document.activeElement === cancelButton();

      pressEscapeIn(document.activeElement);

      expect({ focusedAfterClick: focusedAfterClick, aborted: held.calls[0].signal.aborted }).toEqual({ focusedAfterClick: true, aborted: true });
    });

    it('after Cmd-Enter the focus stays in the instruction field', async () => {
      const held = heldCalls();
      AIChat.mount(chatIn(), hotelStore(), held.edit);
      typeInstruction('A guest can extend a hold once, by one more day');
      instructionField().focus();

      pressInInstruction('Enter', { metaKey: true });
      await flush();

      expect({ calls: held.calls.length, focusInField: document.activeElement === instructionField() }).toEqual({ calls: 1, focusInField: true });
    });

    it('after the answer of a call that a click of Send started, the focus is in the instruction field', async () => {
      const { held } = await sendHeldCall();

      held.calls[0].resolve(hotelProposal());
      await flush();

      expect(document.activeElement).toBe(instructionField());
    });

    it('the answer of a call leaves the focus where it is when Cancel does not hold it', async () => {
      const store = hotelStore();
      document.body.appendChild(store.dom.sourceInput);
      const { held } = await sendHeldCall(store);
      store.dom.sourceInput.focus();

      held.calls[0].resolve(hotelProposal());
      await flush();

      expect(document.activeElement).toBe(store.dom.sourceInput);
    });

    it('after an Escape that stops the call, the focus that Cancel held is in the instruction field', async () => {
      await sendHeldCall();

      pressEscapeIn(document.activeElement);

      expect(document.activeElement).toBe(instructionField());
    });

    it.each([
      ['a proposal', (call) => call.resolve(hotelProposal())],
      ['an error', (call) => call.resolve({ error: 'the provider did not answer in 10m0s', usage: { input_tokens: 0, output_tokens: 0 } })],
      ['a rejection', (call) => call.reject(new Error('the shell did not answer the edit'))],
    ])('right after Cancel Send sends a new request, and a late answer with %s of the stopped call shows nothing and changes nothing of the new call', async (_, answerLate) => {
      const { held } = await sendHeldCall();
      cancelButton().click();
      const sendOnAfterCancel = !sendButton().disabled;

      sendButton().click();
      await flush();
      answerLate(held.calls[0]);
      await flush();

      expect({
        sendOnAfterCancel: sendOnAfterCancel,
        requests: held.calls.map((call) => call.request.call_number),
        lines: chatLines(),
        applies: applies,
        cancelShown: Boolean(cancelButton()),
        sendOff: sendButton().disabled,
        newSignalAborted: held.calls[1].signal.aborted,
      }).toEqual({
        sendOnAfterCancel: true,
        requests: [1, 2],
        lines: [expect.stringMatching(/model is working/i)],
        applies: [],
        cancelShown: true,
        sendOff: true,
        newSignalAborted: false,
      });
    });

    it('a report of the stopped call after the Cancel shows nothing, and the attempt lines from before the Cancel stay until the next Send', async () => {
      const { chat } = await sendHeldCall();
      chat.showAttempt({ call_number: 1, attempt: 1, max_attempts: 4, added: [] });

      cancelButton().click();
      chat.showAttempt({ call_number: 1, attempt: 2, max_attempts: 4, added: [] });
      const afterCancel = chatLines();
      sendButton().click();
      await flush();

      expect({ afterCancel: afterCancel, afterNextSend: chatLines().filter((line) => line.startsWith('attempt ')) }).toEqual({
        afterCancel: [expect.stringMatching(/stopped/i), 'attempt 1 of 4: passes the check'],
        afterNextSend: [],
      });
    });

    it.each([
      ['Try Again', hotelProposal({ added: [UNKNOWN_EVENT] }), () => {}],
      ['Run again on the current text', hotelProposal(), (store) => writeSourcePanel(store, TYPED_SOURCE)],
    ])('Cancel stops a call that %s starts, and the focus is on Cancel after its click', async (name, proposal, makeOutOfDate) => {
      const store = hotelStore();
      const { held } = await sendHeldCall(store);
      held.calls[0].resolve(proposal);
      await flush();
      makeOutOfDate(store);

      namedButton(name).click();
      await flush();
      const focusOnCancel = document.activeElement === cancelButton();
      cancelButton().click();

      expect({ calls: held.calls.length, focusOnCancel: focusOnCancel, aborted: held.calls[1].signal.aborted, lines: chatLines() }).toEqual({
        calls: 2,
        focusOnCancel: true,
        aborted: true,
        lines: [expect.stringMatching(/stopped/i)],
      });
    });

    it('after a Cancel the source panel holds its text from before the Send, no ai:apply is emitted, and the last answer that the chat told about Undo is the one from before the Send', async () => {
      const store = hotelStore();
      const told = [];
      const held = heldCalls();
      AIChat.mount(chatIn(), store, held.edit, (available) => told.push(available));
      const viewerStandIn = (event) => writeSourcePanel(store, event.source);
      bus.on('ai:apply', viewerStandIn);
      onTestFinished(() => bus.off('ai:apply', viewerStandIn));
      typeInstruction('Rename the model to Hotel Group');
      sendButton().click();
      await flush();
      held.calls[0].resolve(hotelProposal());
      await flush();
      namedButton('Accept').click();
      const toldBeforeSend = told[told.length - 1];

      sendButton().click();
      await flush();
      cancelButton().click();
      held.calls[1].resolve(hotelProposal({ source: TYPED_SOURCE }));
      await flush();

      expect({
        source: store.dom.sourceInput.value,
        applies: applies.map((applied) => applied.source),
        toldBeforeSend: toldBeforeSend,
        lastTold: told[told.length - 1],
        lines: chatLines(),
        acceptShown: Boolean(namedButton('Accept')),
      }).toEqual({
        source: HOTEL_GROUP_SOURCE,
        applies: [HOTEL_GROUP_SOURCE],
        toldBeforeSend: true,
        lastTold: true,
        lines: [expect.stringMatching(/stopped/i)],
        acceptShown: false,
      });
    });
  });

  describe('the attempts of a call', () => {
    const PAST_TENSE = { file: 'hotel.emod', line: 9, rule: 'command-past-tense', severity: 'warning', message: 'command "HoldExtended" appears to be past tense' };
    const NO_REJECTION = { file: 'hotel.emod', line: 14, rule: 'no-rejection-path', severity: 'warning', message: 'command "ExtendHold" is exercised by specs but none states a rejection' };

    function attemptReport(callNumber, attempt, added) {
      return { call_number: callNumber, attempt: attempt, max_attempts: 4, added: added };
    }

    async function sendHeld(store) {
      const held = heldEdit();
      const chat = AIChat.mount(chatIn(), store || hotelStore(), held.edit);
      typeInstruction('A guest can extend a hold once, by one more day');
      sendButton().click();
      await flush();

      return { held: held, chat: chat };
    }

    it('each Send gives its call the next number', async () => {
      const recorded = recordingEdit(hotelProposal());
      AIChat.mount(chatIn(), hotelStore(), recorded.edit);
      typeInstruction('A guest can extend a hold once, by one more day');

      sendButton().click();
      await flush();
      sendButton().click();
      await flush();
      sendButton().click();
      await flush();

      expect(recorded.requests.map((request) => request.call_number)).toEqual([1, 2, 3]);
    });

    it('two reports of the call that the chat waits on show attempt 1 of 4 with its finding, then attempt 2 of 4 that passes the check', async () => {
      const { chat } = await sendHeld();

      chat.showAttempt(attemptReport(1, 1, [PAST_TENSE]));
      chat.showAttempt(attemptReport(1, 2, []));

      expect(chatLines()).toEqual([
        expect.stringMatching(/model/i),
        'attempt 1 of 4: adds 1 finding',
        expect.stringMatching(/9.*command-past-tense.*command "HoldExtended" appears to be past tense/),
        'attempt 2 of 4: passes the check',
      ]);
    });

    it('an attempt that adds two findings shows the count and each finding', async () => {
      const { chat } = await sendHeld();

      chat.showAttempt(attemptReport(1, 1, [PAST_TENSE, NO_REJECTION]));

      expect(chatLines().slice(1)).toEqual([
        'attempt 1 of 4: adds 2 findings',
        expect.stringMatching(/9.*command-past-tense.*command "HoldExtended" appears to be past tense/),
        expect.stringMatching(/14.*no-rejection-path.*command "ExtendHold" is exercised by specs but none states a rejection/),
      ]);
    });

    it('shows a finding of an attempt as text, also when it holds markup', async () => {
      const { chat } = await sendHeld();
      const markup = { file: 'hotel.emod', line: 3, rule: 'slice-without-flow', severity: 'warning', message: 'slice "<img src=x onerror=window.injected=true>" has no flow' };

      chat.showAttempt(attemptReport(1, 1, [markup]));

      expect({ images: chatIn().querySelectorAll('img').length, lines: chatLines().slice(1) }).toEqual({
        images: 0,
        lines: ['attempt 1 of 4: adds 1 finding', expect.stringContaining('slice "<img src=x onerror=window.injected=true>" has no flow')],
      });
    });

    it('a report before any Send shows nothing', () => {
      const chat = AIChat.mount(chatIn(), hotelStore(), recordingEdit(hotelProposal()).edit);

      chat.showAttempt(attemptReport(1, 1, [PAST_TENSE]));

      expect(chatLines()).toEqual([]);
    });

    it('a report of an earlier call that arrives after the next Send shows nothing, and a report of the next call shows', async () => {
      const recorded = recordingEdit(hotelProposal());
      const chat = AIChat.mount(chatIn(), hotelStore(), (request) => (request.call_number === 1 ? recorded.edit(request) : new Promise(() => {})));
      typeInstruction('A guest can extend a hold once, by one more day');
      sendButton().click();
      await flush();
      sendButton().click();
      await flush();

      chat.showAttempt(attemptReport(1, 1, [PAST_TENSE]));
      const afterEarlierReport = chatLines().filter((line) => line.startsWith('attempt '));
      chat.showAttempt(attemptReport(2, 1, []));

      expect({ afterEarlierReport: afterEarlierReport, afterReport: chatLines().filter((line) => line.startsWith('attempt ')) }).toEqual({
        afterEarlierReport: [],
        afterReport: ['attempt 1 of 4: passes the check'],
      });
    });

    it('the lines stay above the proposal of their call, and the next Send clears them', async () => {
      const { held, chat } = await sendHeld();
      chat.showAttempt(attemptReport(1, 1, [PAST_TENSE]));
      chat.showAttempt(attemptReport(1, 2, []));

      held.release(hotelProposal());
      await flush();
      const withProposal = shownText();
      sendButton().click();
      await flush();

      expect({
        attemptsBeforeNotes: withProposal.indexOf('attempt 2 of 4: passes the check') < withProposal.indexOf('Notes'),
        attemptsWithProposal: withProposal.filter((line) => line.startsWith('attempt ')),
        attemptsAfterNextSend: chatLines().filter((line) => line.startsWith('attempt ')),
      }).toEqual({
        attemptsBeforeNotes: true,
        attemptsWithProposal: ['attempt 1 of 4: adds 1 finding', 'attempt 2 of 4: passes the check'],
        attemptsAfterNextSend: [],
      });
    });

    it('a report of the call that arrives after its proposal shows above the proposal', async () => {
      const { held, chat } = await sendHeld();
      held.release(hotelProposal());
      await flush();

      chat.showAttempt(attemptReport(1, 1, []));

      const shown = shownText();
      expect(shown.indexOf('attempt 1 of 4: passes the check')).toBeGreaterThan(-1);
      expect(shown.indexOf('attempt 1 of 4: passes the check')).toBeLessThan(shown.indexOf('Notes'));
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

  describe('a proposal', () => {
    it('shows the notes of the model under a heading, then the list of changes, then the diff, each line in its order and with its first character', async () => {
      await sendFor(hotelProposal());

      expect(shownText()).toEqual([
        'Notes',
        HOTEL_NOTES,
        'Changes',
        expect.stringMatching(/no element/),
        'Check',
        'Passes the check.',
        'Diff',
        '@@ -1,4 +1,5 @@',
        ' emod = 1',
        ' ',
        '-model "Hotel" {',
        '+model "Hotel Group" {',
        '+  # the group of hotels',
        ' }',
        '@@ -9,2 +10,1 @@',
        '-  # a draft of the hold rules',
        '-  # the hold rules',
        '\\ No newline at end of file',
      ]);
    });

    it('shows the notes and the lines of the diff as text, also when they hold markup', async () => {
      const markup = '<img src="x" onerror="window.injected = true"> & <b>bold</b>';

      await sendFor(hotelProposal({ notes: markup, diff: '@@ -3,1 +3,1 @@\n-model "Hotel" {\n+  description = "' + markup + '"\n' }));

      expect(shownText()).toEqual(['Notes', markup, 'Changes', expect.stringMatching(/no element/), 'Check', 'Passes the check.', 'Diff', '@@ -3,1 +3,1 @@', '-model "Hotel" {', '+  description = "' + markup + '"']);
      expect(chatIn().querySelector('img, b')).toBeNull();
    });

    it('a proposal with empty notes says that the model gave no notes', async () => {
      await sendFor(hotelProposal({ notes: '' }));

      expect(shownText().slice(0, 3)).toEqual(['Notes', 'The model gave no notes.', 'Changes']);
    });

    it('a proposal with notes of spaces and new lines says that the model gave no notes', async () => {
      await sendFor(hotelProposal({ notes: '\n  \n' }));

      expect(shownText().slice(0, 3)).toEqual(['Notes', 'The model gave no notes.', 'Changes']);
    });

    it('a proposal with an empty diff says that it changes no line', async () => {
      await sendFor(hotelProposal({ diff: '' }));

      expect(shownText()).toEqual(['Notes', HOTEL_NOTES, 'Changes', expect.stringMatching(/no element/), 'Check', 'Passes the check.', 'Diff', 'The proposal changes no line of the model source.']);
    });

    it('an added line, a removed line, a line of context and the header of a hunk each have a style of their own', async () => {
      await sendFor(hotelProposal());

      const styles = ['+model "Hotel Group" {', '-model "Hotel" {', ' emod = 1', '@@ -1,4 +1,5 @@'].map((text) => {
        const style = getComputedStyle(diffLine(text));

        return style.color + ' on ' + style.backgroundColor;
      });
      expect(new Set(styles).size).toBe(4);
    });

    it('two added lines share a style, and two removed lines share a style', async () => {
      await sendFor(hotelProposal());

      const colourOf = (text) => getComputedStyle(diffLine(text)).backgroundColor;
      expect([colourOf('+model "Hotel Group" {'), colourOf('-model "Hotel" {')]).toEqual([
        colourOf('+  # the group of hotels'),
        colourOf('-  # the hold rules'),
      ]);
    });

    it('after the proposal shows, the source panel holds the text that it held before Send', async () => {
      const store = hotelStore();

      await sendFor(hotelProposal(), store);

      expect(store.dom.sourceInput.value).toBe(HOTEL_SOURCE);
    });

    it('a new Send removes the proposal of the last answer while its call runs', async () => {
      const proposed = recordingEdit(hotelProposal());
      const held = heldEdit();
      let edit = proposed.edit;
      AIChat.mount(chatIn(), hotelStore(), (request) => edit(request));
      typeInstruction('Rename the model to Hotel Group');
      sendButton().click();
      await flush();

      edit = held.edit;
      sendButton().click();
      await flush();

      expect(shownText()).toEqual([expect.stringMatching(/model/i)]);
    });

    it('an error answer after a proposal shows the error and no proposal', async () => {
      const proposed = recordingEdit(hotelProposal());
      const failed = recordingEdit({ error: 'the provider did not answer in 10m0s', usage: { input_tokens: 0, output_tokens: 0 } });
      let edit = proposed.edit;
      AIChat.mount(chatIn(), hotelStore(), (request) => edit(request));
      typeInstruction('Rename the model to Hotel Group');
      sendButton().click();
      await flush();

      edit = failed.edit;
      sendButton().click();
      await flush();

      expect(shownText()).toEqual(['the provider did not answer in 10m0s']);
    });
  });

  describe('the list of changes', () => {
    const EXTEND_HOLD_CHANGES = [
      { action: 'added', kind: 'invariant', name: 'HoldExtendedOnce', in_focus: true },
      { action: 'added', kind: 'slice', name: 'Extend a Hold', in_focus: true },
      { action: 'added', kind: 'command', name: 'ExtendHold', in_focus: true },
      { action: 'added', kind: 'event', name: 'HoldExtended', in_focus: true },
      { action: 'added', kind: 'spec', name: 'extends an outstanding hold', in_focus: true },
      { action: 'added', kind: 'spec', name: 'refuses a second extension', in_focus: true },
    ];

    const CHANGES_IN_TWO_CONTEXTS = [
      { action: 'added', kind: 'invariant', name: 'HoldExtendedOnce', in_focus: true },
      { action: 'changed', kind: 'command', name: 'VoidInvoice', in_focus: false },
      { action: 'changed', kind: 'command', name: 'ReserveRoom', in_focus: true },
      { action: 'removed', kind: 'event', name: 'InvoiceVoided', in_focus: false },
    ];

    function sendWithFocusFor(changes) {
      const store = hotelStore();
      openDetailPanelOf(store, ROOM_HELD);

      return sendFor(hotelProposal({ changes: changes }), store);
    }

    function changesSection() {
      const shown = shownText();
      const start = shown.findIndex((line) => /^changes\b/i.test(line));
      const end = shown.findIndex((line, index) => index > start && (line === 'Check' || line === 'Diff'));

      return start < 0 ? [] : shown.slice(start, end);
    }

    function changeLine(pattern) {
      return [...chatIn().querySelectorAll('div')].find((line) => line.children.length === 0 && pattern.test(line.textContent));
    }

    it('an added invariant HoldExtendedOnce, an added slice Extend a Hold and its children show with no mark, under a heading that says that all are in focus', async () => {
      await sendWithFocusFor(EXTEND_HOLD_CHANGES);

      const [heading, ...lines] = changesSection();
      expect({ heading: heading, lines: lines }).toEqual({
        heading: expect.stringMatching(/all in focus/i),
        lines: [
          expect.stringMatching(/added.*invariant.*HoldExtendedOnce/),
          expect.stringMatching(/added.*slice "Extend a Hold"/),
          expect.stringMatching(/added.*command.*ExtendHold/),
          expect.stringMatching(/added.*event.*HoldExtended/),
          expect.stringMatching(/added.*spec "extends an outstanding hold"/),
          expect.stringMatching(/added.*spec "refuses a second extension"/),
        ],
      });
      expect(lines.filter((line) => /outside/i.test(line))).toEqual([]);
    });

    it('a change outside the focus carries a mark in its text, and the heading counts the changes outside the focus', async () => {
      await sendWithFocusFor(CHANGES_IN_TWO_CONTEXTS);

      const [heading, ...lines] = changesSection();
      expect({ heading: heading, marked: lines.map((line) => /outside the focus/i.test(line)) }).toEqual({
        heading: expect.stringMatching(/\b2 outside the focus/i),
        marked: [false, true, false, true],
      });
    });

    it('a change outside the focus has a style of its own, which the changes outside the focus share', async () => {
      await sendWithFocusFor(CHANGES_IN_TWO_CONTEXTS);

      const styleOf = (pattern) => {
        const style = getComputedStyle(changeLine(pattern));

        return style.color + ' ' + style.fontWeight;
      };
      const inFocus = [styleOf(/HoldExtendedOnce/), styleOf(/ReserveRoom/)];
      const outside = [styleOf(/VoidInvoice/), styleOf(/InvoiceVoided/)];
      expect({ inFocusShared: inFocus[0] === inFocus[1], outsideShared: outside[0] === outside[1], apart: inFocus[0] !== outside[0] }).toEqual({
        inFocusShared: true,
        outsideShared: true,
        apart: true,
      });
    });

    it('removed and changed elements show their action', async () => {
      await sendWithFocusFor(CHANGES_IN_TWO_CONTEXTS);

      expect(changesSection().slice(1)).toEqual([
        expect.stringMatching(/added.*invariant.*HoldExtendedOnce/),
        expect.stringMatching(/changed.*command.*VoidInvoice/),
        expect.stringMatching(/changed.*command.*ReserveRoom/),
        expect.stringMatching(/removed.*event.*InvoiceVoided/),
      ]);
    });

    it('a proposal with no change says that it changes no element', async () => {
      await sendWithFocusFor([]);

      expect(changesSection()).toEqual([expect.stringMatching(/^changes$/i), expect.stringMatching(/no element/)]);
    });

    it('the heading of the changes of a call with no focus names no focus', async () => {
      await sendFor(hotelProposal({ changes: EXTEND_HOLD_CHANGES }));

      const [heading, ...lines] = changesSection();
      expect({ heading: heading, lines: lines.length }).toEqual({ heading: expect.not.stringMatching(/focus/i), lines: 6 });
    });
  });

  describe('reject', () => {
    function rejectButton() {
      return [...chatIn().querySelectorAll('button')].find((button) => button.textContent === 'Reject');
    }

    it('a shown proposal has Reject, and the chat has no Reject before an answer or after a failure', async () => {
      const held = heldEdit();
      AIChat.mount(chatIn(), hotelStore(), held.edit);
      const beforeSend = Boolean(rejectButton());
      typeInstruction('Rename the model to Hotel Group');
      sendButton().click();
      await flush();
      const whileRunning = Boolean(rejectButton());
      held.release(hotelProposal());
      await flush();
      const withProposal = Boolean(rejectButton());

      document.body.innerHTML = '<div id="chat-container"></div>';
      await sendFor({ error: 'the provider did not answer in 10m0s', usage: { input_tokens: 0, output_tokens: 0 } });

      expect({ beforeSend: beforeSend, whileRunning: whileRunning, withProposal: withProposal, afterFailure: Boolean(rejectButton()) }).toEqual({
        beforeSend: false,
        whileRunning: false,
        withProposal: true,
        afterFailure: false,
      });
    });

    it('Reject removes the proposal from the chat, and the source panel holds the text that it held before Send', async () => {
      const store = hotelStore();
      await sendFor(hotelProposal(), store);

      rejectButton().click();

      expect({ shown: shownText(), source: store.dom.sourceInput.value }).toEqual({ shown: [], source: HOTEL_SOURCE });
    });

    it('Reject sends no request', async () => {
      const recorded = await sendFor(hotelProposal());

      rejectButton().click();
      await flush();

      expect(recorded.requests).toHaveLength(1);
    });

    it('the instruction stays in its field after Reject', async () => {
      await sendFor(hotelProposal());

      rejectButton().click();

      expect(instructionField().value).toBe('Rename the model to Hotel Group');
    });

    it('after Reject, Send sends the instruction again', async () => {
      const recorded = await sendFor(hotelProposal());

      rejectButton().click();
      sendButton().click();
      await flush();

      expect(recorded.requests.map((request) => request.instruction)).toEqual(['Rename the model to Hotel Group', 'Rename the model to Hotel Group']);
    });

    it('shows Reject after the notes and before the diff', async () => {
      await sendFor(hotelProposal());

      const notes = [...chatIn().querySelectorAll('p')].find((line) => line.textContent === HOTEL_NOTES);
      const firstDiffLine = diffLine('@@ -1,4 +1,5 @@');
      expect([
        Boolean(notes.compareDocumentPosition(rejectButton()) & Node.DOCUMENT_POSITION_FOLLOWING),
        Boolean(rejectButton().compareDocumentPosition(firstDiffLine) & Node.DOCUMENT_POSITION_FOLLOWING),
      ]).toEqual([true, true]);
    });
  });

  describe('the check result', () => {
    const UNREAD_EVENT = { file: '', line: 7, rule: 'event-without-reader', severity: 'warning', message: 'the event HoldExtended has no reader' };
    const NO_DESCRIPTION = { file: '', line: 3, rule: 'context-description', severity: 'info', message: 'the context Stays has no description' };
    function shownButtons() {
      return [...chatIn().querySelectorAll('button')].map((button) => button.textContent).filter((name) => name !== 'Send' && name !== 'Review');
    }

    it('a proposal with no new finding passes the check and has Accept', async () => {
      await sendFor(hotelProposal());

      expect({ shown: shownText(), buttons: shownButtons() }).toEqual({
        shown: expect.arrayContaining(['Passes the check.']),
        buttons: ['Accept', 'Reject'],
      });
    });

    it('a proposal with a new warning shows the warning with its line and its rule, and Accept with 1 new finding', async () => {
      await sendFor(hotelProposal({ added: [UNREAD_EVENT] }));

      const finding = shownText().find((line) => line.includes(UNREAD_EVENT.message));
      expect({ finding: finding, buttons: shownButtons() }).toEqual({
        finding: expect.stringMatching(/7.*event-without-reader/),
        buttons: ['Accept with 1 new finding', 'Reject'],
      });
    });

    it('a proposal with a new warning and a new info finding shows each of them, and Accept with 2 new findings', async () => {
      await sendFor(hotelProposal({ added: [UNREAD_EVENT, NO_DESCRIPTION] }));

      expect({
        warning: shownText().some((line) => line.includes(UNREAD_EVENT.message)),
        info: shownText().some((line) => line.includes(NO_DESCRIPTION.message) && line.includes('context-description')),
        buttons: shownButtons(),
      }).toEqual({ warning: true, info: true, buttons: ['Accept with 2 new findings', 'Reject'] });
    });

    it('a proposal with a new error and a new warning shows the error and Try Again, and no Accept', async () => {
      await sendFor(hotelProposal({ added: [UNREAD_EVENT, UNKNOWN_EVENT] }));

      expect({
        error: shownText().some((line) => line.includes(UNKNOWN_EVENT.message) && line.includes('12')),
        buttons: shownButtons(),
      }).toEqual({ error: true, buttons: ['Try Again', 'Reject'] });
    });

    it('a diagnostic that the proposal removes is no new finding', async () => {
      await sendFor(hotelProposal({ removed: [UNREAD_EVENT, UNKNOWN_EVENT] }));

      expect({ passes: shownText().includes('Passes the check.'), buttons: shownButtons() }).toEqual({
        passes: true,
        buttons: ['Accept', 'Reject'],
      });
    });

    it('a proposal with no source shows its error and Try Again, with no Accept, no list of changes and no diff', async () => {
      const noSource = { file: '', line: 1, severity: 'error', message: 'the answer holds no emod source' };

      await sendFor(hotelProposal({
        source: '',
        converged: false,
        added: [noSource],
        changes: [
          { action: 'removed', kind: 'context', name: 'Reservations', in_focus: true },
          { action: 'removed', kind: 'command', name: 'ReserveRoom', in_focus: true },
        ],
        diff: '@@ -1,4 +0,0 @@\n-emod = 1\n-\n-model "Hotel" {\n-}\n',
      }));

      expect({
        error: shownText().some((line) => line.includes('the answer holds no emod source')),
        changes: shownText().some((line) => /^changes\b/i.test(line) || line.includes('ReserveRoom')),
        diff: shownText().some((line) => line === 'Diff' || line === '-model "Hotel" {'),
        buttons: shownButtons(),
      }).toEqual({ error: true, changes: false, diff: false, buttons: ['Try Again', 'Reject'] });
    });
  });

  describe('accept', () => {
    it('Accept emits one ai:apply with the store and the source of the proposal, and the proposal leaves the chat', async () => {
      const store = hotelStore();
      await sendFor(hotelProposal(), store);

      namedButton('Accept').click();

      expect({ applies: applies, shown: shownText() }).toEqual({
        applies: [{ store: store, source: HOTEL_GROUP_SOURCE }],
        shown: [],
      });
    });

    it('Accept with new findings emits the source of the proposal too', async () => {
      const store = hotelStore();
      await sendFor(hotelProposal({ added: [{ file: '', line: 3, rule: 'context-description', severity: 'info', message: 'the context Stays has no description' }] }), store);

      namedButton('Accept').click();

      expect(applies).toEqual([{ store: store, source: HOTEL_GROUP_SOURCE }]);
    });

    it('Accept sends no request, and the instruction stays in its field', async () => {
      const recorded = await sendFor(hotelProposal());

      namedButton('Accept').click();
      await flush();

      expect({ requests: recorded.requests.length, instruction: instructionField().value }).toEqual({
        requests: 1,
        instruction: 'Rename the model to Hotel Group',
      });
    });
  });

  describe('undo', () => {
    const HOTEL_GROUP_WITH_BILLING = HOTEL_GROUP_SOURCE + '\ncontext "Billing" {\n}\n';
    const HOTEL_GROUP_WITH_PAYMENTS = HOTEL_GROUP_WITH_BILLING + '\ncontext "Payments" {\n}\n';

    let viewerStandIn = null;

    afterEach(() => {
      bus.off('ai:apply', viewerStandIn);
    });

    function writeEachApplyInto(store) {
      viewerStandIn = (event) => {
        if (event.store === store) {
          writeSourcePanel(store, event.source);
        }
      };
      bus.on('ai:apply', viewerStandIn);
    }

    function chatAnswering(store, sources) {
      const requests = [];
      const told = [];
      const answers = sources.slice();
      writeEachApplyInto(store);
      const chat = AIChat.mount(chatIn(), store, (request) => {
        requests.push(request);

        return Promise.resolve(hotelProposal({ source: answers.shift() }));
      }, (available) => told.push(available));
      typeInstruction('Rename the model to Hotel Group');

      return { chat: chat, requests: requests, lastTold: () => told[told.length - 1] };
    }

    async function sendAndClick(decision) {
      sendButton().click();
      await flush();
      namedButton(decision).click();
    }

    function appliedSources() {
      return applies.map((applied) => applied.source);
    }

    it('puts back the text that the source panel held before the Accept, through one ai:apply with the store', async () => {
      const store = hotelStore();
      const { chat } = chatAnswering(store, [HOTEL_GROUP_SOURCE]);
      await sendAndClick('Accept');

      chat.undo();

      expect({ applies: applies, source: store.dom.sourceInput.value }).toEqual({
        applies: [{ store: store, source: HOTEL_GROUP_SOURCE }, { store: store, source: HOTEL_SOURCE }],
        source: HOTEL_SOURCE,
      });
    });

    it('three Undo after three Accepts put back the texts from before the third, the second and the first Accept, and a fourth Undo emits nothing', async () => {
      const store = hotelStore();
      const { chat } = chatAnswering(store, [HOTEL_GROUP_SOURCE, HOTEL_GROUP_WITH_BILLING, HOTEL_GROUP_WITH_PAYMENTS]);
      await sendAndClick('Accept');
      await sendAndClick('Accept');
      await sendAndClick('Accept');

      chat.undo();
      chat.undo();
      chat.undo();
      chat.undo();

      expect(appliedSources()).toEqual([
        HOTEL_GROUP_SOURCE, HOTEL_GROUP_WITH_BILLING, HOTEL_GROUP_WITH_PAYMENTS,
        HOTEL_GROUP_WITH_BILLING, HOTEL_GROUP_SOURCE, HOTEL_SOURCE,
      ]);
    });

    it('after a typed change Undo emits nothing, and when the source panel holds the text of the Accept again Undo puts back the text from before it', async () => {
      const store = hotelStore();
      const { chat } = chatAnswering(store, [HOTEL_GROUP_SOURCE]);
      await sendAndClick('Accept');

      writeSourcePanel(store, TYPED_SOURCE);
      chat.undo();
      const afterTyping = { applies: appliedSources(), source: store.dom.sourceInput.value };
      writeSourcePanel(store, HOTEL_GROUP_SOURCE);
      chat.undo();

      expect({ afterTyping: afterTyping, applies: appliedSources() }).toEqual({
        afterTyping: { applies: [HOTEL_GROUP_SOURCE], source: TYPED_SOURCE },
        applies: [HOTEL_GROUP_SOURCE, HOTEL_SOURCE],
      });
    });

    it.each([
      ['an unapplied diagram edit', { unappliedDiagramEdit: true, conflict: false }],
      ['a conflict', { unappliedDiagramEdit: false, conflict: true }],
    ])('during %s Undo emits nothing, and when the diagram edit resolves with the text of the Accept in the source panel Undo puts back the text from before it', async (_, state) => {
      const store = hotelStore();
      const { chat } = chatAnswering(store, [HOTEL_GROUP_SOURCE]);
      await sendAndClick('Accept');

      showDiagramEdit(store, state);
      chat.undo();
      const during = appliedSources();
      showDiagramEdit(store, { unappliedDiagramEdit: false, conflict: false });
      chat.undo();

      expect({ during: during, applies: appliedSources() }).toEqual({
        during: [HOTEL_GROUP_SOURCE],
        applies: [HOTEL_GROUP_SOURCE, HOTEL_SOURCE],
      });
    });

    it('Undo can go back right after an Accept whose source writes its line breaks another way than the source panel holds them', async () => {
      const store = hotelStore();
      const carriageReturns = HOTEL_GROUP_SOURCE.replace(/\n/g, '\r\n');
      const { chat } = chatAnswering(store, [carriageReturns]);
      await sendAndClick('Accept');
      const held = store.dom.sourceInput.value;

      chat.undo();

      expect({ held: held, applies: appliedSources() }).toEqual({ held: HOTEL_GROUP_SOURCE, applies: [carriageReturns, HOTEL_SOURCE] });
    });

    it('a Reject between two Accepts leaves both accepted proposals', async () => {
      const store = hotelStore();
      const { chat } = chatAnswering(store, [HOTEL_GROUP_SOURCE, HOTEL_GROUP_WITH_BILLING, HOTEL_GROUP_WITH_PAYMENTS]);
      await sendAndClick('Accept');
      await sendAndClick('Reject');
      await sendAndClick('Accept');

      chat.undo();
      chat.undo();

      expect(appliedSources()).toEqual([HOTEL_GROUP_SOURCE, HOTEL_GROUP_WITH_PAYMENTS, HOTEL_GROUP_SOURCE, HOTEL_SOURCE]);
    });

    it('an Accept after an Undo goes on top of the accepted proposals that remain, and the undone proposal does not come back', async () => {
      const store = hotelStore();
      const { chat } = chatAnswering(store, [HOTEL_GROUP_SOURCE, HOTEL_GROUP_WITH_BILLING, HOTEL_GROUP_WITH_PAYMENTS]);
      await sendAndClick('Accept');
      await sendAndClick('Accept');
      chat.undo();
      await sendAndClick('Accept');

      chat.undo();
      chat.undo();
      chat.undo();

      expect(appliedSources()).toEqual([
        HOTEL_GROUP_SOURCE, HOTEL_GROUP_WITH_BILLING, HOTEL_GROUP_SOURCE,
        HOTEL_GROUP_WITH_PAYMENTS, HOTEL_GROUP_SOURCE, HOTEL_SOURCE,
      ]);
    });

    it('Undo sends no request, and emits only ai:apply, which the viewer answers with a write of the source panel', async () => {
      const store = hotelStore();
      const { chat, requests } = chatAnswering(store, [HOTEL_GROUP_SOURCE]);
      await sendAndClick('Accept');
      const emit = vi.spyOn(bus, 'emit');
      let events;

      try {
        chat.undo();
        await flush();
        events = emit.mock.calls.map(([name]) => name);
      } finally {
        emit.mockRestore();
      }

      expect({ requests: requests.length, events: events }).toEqual({
        requests: 1,
        events: ['ai:apply', 'source:changed'],
      });
    });

    it('after a Save As to another folder, Undo puts back the text from before the Accept', async () => {
      const store = hotelStore();
      const { chat } = chatAnswering(store, [HOTEL_GROUP_SOURCE]);
      await sendAndClick('Accept');

      saveAt(store, { name: 'hotel-copy.emod', path: '/archive/hotel-copy.emod', content: HOTEL_GROUP_SOURCE });
      chat.undo();

      expect(appliedSources()).toEqual([HOTEL_GROUP_SOURCE, HOTEL_SOURCE]);
    });

    it('after a first save of pasted source, Undo puts back the text from before the Accept', async () => {
      const store = pageStore(HOTEL_SOURCE, null);
      const { chat } = chatAnswering(store, [HOTEL_GROUP_SOURCE]);
      await sendAndClick('Accept');

      saveAt(store, { name: 'hotel.emod', path: '/models/hotel.emod', content: HOTEL_GROUP_SOURCE });
      chat.undo();

      expect(appliedSources()).toEqual([HOTEL_GROUP_SOURCE, HOTEL_SOURCE]);
    });

    it('after a Save to the same path, Undo puts back the text from before the Accept', async () => {
      const store = hotelStore();
      const { chat } = chatAnswering(store, [HOTEL_GROUP_SOURCE]);
      await sendAndClick('Accept');

      saveAt(store, { name: 'hotel.emod', path: '/models/hotel.emod', content: HOTEL_GROUP_SOURCE });
      chat.undo();

      expect(appliedSources()).toEqual([HOTEL_GROUP_SOURCE, HOTEL_SOURCE]);
    });

    it('after a reload of the open file with other text Undo emits nothing, and the reload keeps the accepted proposal for when the source panel holds its text again', async () => {
      const store = hotelStore();
      const { chat } = chatAnswering(store, [HOTEL_GROUP_SOURCE]);
      await sendAndClick('Accept');

      openFile(store, { name: 'hotel.emod', path: '/models/hotel.emod', content: TYPED_SOURCE });
      chat.undo();
      const afterReload = appliedSources();
      writeSourcePanel(store, HOTEL_GROUP_SOURCE);
      chat.undo();

      expect({ afterReload: afterReload, applies: appliedSources() }).toEqual({
        afterReload: [HOTEL_GROUP_SOURCE],
        applies: [HOTEL_GROUP_SOURCE, HOTEL_SOURCE],
      });
    });

    it('after an open of another file that holds the text of the Accept Undo emits nothing, and still emits nothing when the first file opens again with that text', async () => {
      const store = hotelStore();
      const { chat } = chatAnswering(store, [HOTEL_GROUP_SOURCE]);
      await sendAndClick('Accept');

      openFile(store, { name: 'hotels.emod', path: '/archive/hotels.emod', content: HOTEL_GROUP_SOURCE });
      chat.undo();
      openFile(store, { name: 'hotel.emod', path: '/models/hotel.emod', content: HOTEL_GROUP_SOURCE });
      chat.undo();

      expect(appliedSources()).toEqual([HOTEL_GROUP_SOURCE]);
    });

    it('while another file is open with no event that says so Undo emits nothing, also after a save of that file', async () => {
      const store = hotelStore();
      const { chat } = chatAnswering(store, [HOTEL_GROUP_SOURCE]);
      await sendAndClick('Accept');

      store.currentFile = { name: 'hotels.emod', path: '/archive/hotels.emod', content: HOTEL_GROUP_SOURCE };
      chat.undo();
      saveAt(store, { name: 'hotels.emod', path: '/archive/hotels.emod', content: HOTEL_GROUP_SOURCE });
      chat.undo();

      expect(appliedSources()).toEqual([HOTEL_GROUP_SOURCE]);
    });

    describe('the answer that the chat tells', () => {
      it('is that Undo cannot go back when the chat mounts', () => {
        const told = [];

        AIChat.mount(chatIn(), hotelStore(), recordingEdit(hotelProposal()).edit, (available) => told.push(available));

        expect(told).toEqual([false]);
      });

      it('is true after an Accept, false after a typed change, true when the source panel holds the text of the Accept again, and false after the Undo of the only accepted proposal', async () => {
        const store = hotelStore();
        const { chat, lastTold } = chatAnswering(store, [HOTEL_GROUP_SOURCE]);
        await sendAndClick('Accept');
        const afterAccept = lastTold();
        writeSourcePanel(store, TYPED_SOURCE);
        const afterTyping = lastTold();
        writeSourcePanel(store, HOTEL_GROUP_SOURCE);
        const withTextOfAccept = lastTold();

        chat.undo();

        expect({ afterAccept: afterAccept, afterTyping: afterTyping, withTextOfAccept: withTextOfAccept, afterUndo: lastTold() }).toEqual({
          afterAccept: true,
          afterTyping: false,
          withTextOfAccept: true,
          afterUndo: false,
        });
      });

      it('is true after one Undo of two accepted proposals', async () => {
        const store = hotelStore();
        const { chat, lastTold } = chatAnswering(store, [HOTEL_GROUP_SOURCE, HOTEL_GROUP_WITH_BILLING]);
        await sendAndClick('Accept');
        await sendAndClick('Accept');

        chat.undo();
        const afterOneUndo = lastTold();
        chat.undo();

        expect({ afterOneUndo: afterOneUndo, afterTwoUndo: lastTold() }).toEqual({ afterOneUndo: true, afterTwoUndo: false });
      });

      it.each([
        ['an unapplied diagram edit', { unappliedDiagramEdit: true, conflict: false }],
        ['a conflict', { unappliedDiagramEdit: false, conflict: true }],
      ])('is false during %s, and true when the diagram edit resolves with the text of the Accept in the source panel', async (_, state) => {
        const store = hotelStore();
        const { lastTold } = chatAnswering(store, [HOTEL_GROUP_SOURCE]);
        await sendAndClick('Accept');

        showDiagramEdit(store, state);
        const during = lastTold();
        showDiagramEdit(store, { unappliedDiagramEdit: false, conflict: false });

        expect({ during: during, resolved: lastTold() }).toEqual({ during: false, resolved: true });
      });

      it('is true after a Save As, and false after an open of another file', async () => {
        const store = hotelStore();
        const { lastTold } = chatAnswering(store, [HOTEL_GROUP_SOURCE]);
        await sendAndClick('Accept');

        saveAt(store, { name: 'hotel-copy.emod', path: '/archive/hotel-copy.emod', content: HOTEL_GROUP_SOURCE });
        const afterSaveAs = lastTold();
        openFile(store, { name: 'hotels.emod', path: '/archive/hotels.emod', content: HOTEL_GROUP_SOURCE });

        expect({ afterSaveAs: afterSaveAs, afterOpen: lastTold() }).toEqual({ afterSaveAs: true, afterOpen: false });
      });

      it('is false after a save of another file that opened with no event that says so', async () => {
        const store = hotelStore();
        const { lastTold } = chatAnswering(store, [HOTEL_GROUP_SOURCE]);
        await sendAndClick('Accept');
        const afterAccept = lastTold();

        store.currentFile = { name: 'hotels.emod', path: '/archive/hotels.emod', content: HOTEL_GROUP_SOURCE };
        saveAt(store, { name: 'hotels.emod', path: '/archive/hotels.emod', content: HOTEL_GROUP_SOURCE });

        expect({ afterAccept: afterAccept, afterSave: lastTold() }).toEqual({ afterAccept: true, afterSave: false });
      });
    });

    it('an Undo while a call runs puts back the text, and the answer of the call then shows out of date', async () => {
      const store = hotelStore();
      const held = heldEdit();
      let edit = recordingEdit(hotelProposal()).edit;
      writeEachApplyInto(store);
      const chat = AIChat.mount(chatIn(), store, (request) => edit(request));
      typeInstruction('Rename the model to Hotel Group');
      await sendAndClick('Accept');
      edit = held.edit;
      sendButton().click();
      await flush();

      chat.undo();
      held.release(hotelProposal({ source: HOTEL_GROUP_WITH_BILLING }));
      await flush();

      expect({
        source: store.dom.sourceInput.value,
        outOfDate: shownText().some((line) => /out of date/i.test(line)),
        accept: namedButton('Accept').disabled,
      }).toEqual({ source: HOTEL_SOURCE, outOfDate: true, accept: true });
    });
  });

  describe('try again', () => {
    it('Try Again sends one request with the instruction of the proposal and the text that the source panel holds then', async () => {
      const recorded = recordingEdit(hotelProposal({ added: [UNKNOWN_EVENT] }));
      const store = hotelStore();
      AIChat.mount(chatIn(), store, recorded.edit);
      typeInstruction('Rename the model to Hotel Group');
      sendButton().click();
      await flush();
      typeInstruction('Add a context for billing');
      store.dom.sourceInput.value = HOTEL_GROUP_SOURCE;

      namedButton('Try Again').click();
      await flush();

      expect(recorded.requests.slice(1)).toEqual([
        { call_number: 2, instruction: 'Rename the model to Hotel Group', source: HOTEL_GROUP_SOURCE, filename: 'hotel.emod' },
      ]);
    });

    it('Try Again removes the proposal while its call runs', async () => {
      const failed = recordingEdit(hotelProposal({ added: [UNKNOWN_EVENT] }));
      const held = heldEdit();
      let edit = failed.edit;
      AIChat.mount(chatIn(), hotelStore(), (request) => edit(request));
      typeInstruction('Rename the model to Hotel Group');
      sendButton().click();
      await flush();

      edit = held.edit;
      namedButton('Try Again').click();
      await flush();

      expect({ shown: shownText(), send: sendButton().disabled }).toEqual({ shown: [expect.stringMatching(/model/i)], send: true });
    });
  });

  describe('a diagram edit that the source panel does not hold', () => {
    function saysToResolveTheDiagramEdit() {
      return chatLines().some((line) => /resolve the diagram edit first/i.test(line));
    }

    async function nothingSentWhile(state) {
      const recorded = recordingEdit(hotelProposal());
      const store = hotelStore();
      AIChat.mount(chatIn(), store, recorded.edit);
      typeInstruction('Rename the model to Hotel Group');
      showDiagramEdit(store, state);
      const disabled = sendButton().disabled;

      sendButton().disabled = false;
      sendButton().click();
      pressInInstruction('Enter', { metaKey: true });
      pressInInstruction('Enter', { ctrlKey: true });
      await flush();

      return { disabled: disabled, requests: recorded.requests, notice: saysToResolveTheDiagramEdit() };
    }

    it('with an unapplied diagram edit, Send, Cmd-Enter and Ctrl-Enter send nothing, and the chat says to resolve the diagram edit first', async () => {
      expect(await nothingSentWhile({ unappliedDiagramEdit: true, conflict: false })).toEqual({ disabled: true, requests: [], notice: true });
    });

    it('with a conflict, Send, Cmd-Enter and Ctrl-Enter send nothing, and the chat says to resolve the diagram edit first', async () => {
      expect(await nothingSentWhile({ unappliedDiagramEdit: false, conflict: true })).toEqual({ disabled: true, requests: [], notice: true });
    });

    it('when the diagram edit and the conflict clear, Send is on again and the message is gone', async () => {
      const recorded = recordingEdit(hotelProposal());
      const store = hotelStore();
      AIChat.mount(chatIn(), store, recorded.edit);
      typeInstruction('Rename the model to Hotel Group');
      showDiagramEdit(store, { unappliedDiagramEdit: true, conflict: true });
      showDiagramEdit(store, { unappliedDiagramEdit: true, conflict: false });
      const withEditOnly = { disabled: sendButton().disabled, notice: saysToResolveTheDiagramEdit() };

      showDiagramEdit(store, { unappliedDiagramEdit: false, conflict: false });
      sendButton().click();
      await flush();

      expect({ withEditOnly: withEditOnly, disabled: sendButton().disabled, notice: saysToResolveTheDiagramEdit(), requests: recorded.requests.length }).toEqual({
        withEditOnly: { disabled: true, notice: true },
        disabled: false,
        notice: false,
        requests: 1,
      });
    });

    it('a diagram edit on the store of another page changes nothing', async () => {
      AIChat.mount(chatIn(), hotelStore(), recordingEdit(hotelProposal()).edit);
      typeInstruction('Rename the model to Hotel Group');

      showDiagramEdit(hotelStore(), { unappliedDiagramEdit: true, conflict: true });

      expect({ disabled: sendButton().disabled, notice: saysToResolveTheDiagramEdit() }).toEqual({ disabled: false, notice: false });
    });

    it('Accept of a shown proposal is off during the diagram edit and emits nothing, and is on after it', async () => {
      const store = hotelStore();
      await sendFor(hotelProposal(), store);

      showDiagramEdit(store, { unappliedDiagramEdit: true, conflict: false });
      const during = namedButton('Accept').disabled;
      namedButton('Accept').disabled = false;
      namedButton('Accept').click();
      const appliesDuring = applies.length;
      showDiagramEdit(store, { unappliedDiagramEdit: false, conflict: false });
      const after = namedButton('Accept').disabled;
      namedButton('Accept').click();

      expect({ during: during, appliesDuring: appliesDuring, after: after, applies: applies }).toEqual({
        during: true,
        appliesDuring: 0,
        after: false,
        applies: [{ store: store, source: HOTEL_GROUP_SOURCE }],
      });
    });

    it('a proposal that arrives during a conflict shows Accept off', async () => {
      const held = heldEdit();
      const store = hotelStore();
      AIChat.mount(chatIn(), store, held.edit);
      typeInstruction('Rename the model to Hotel Group');
      sendButton().click();
      await flush();

      showDiagramEdit(store, { unappliedDiagramEdit: false, conflict: true });
      held.release(hotelProposal());
      await flush();

      expect({ accept: namedButton('Accept').disabled, notice: saysToResolveTheDiagramEdit() }).toEqual({ accept: true, notice: true });
    });

    it('Try Again is off during a conflict and sends nothing, and is on after it', async () => {
      const store = hotelStore();
      const recorded = await sendFor(hotelProposal({ added: [UNKNOWN_EVENT] }), store);

      showDiagramEdit(store, { unappliedDiagramEdit: false, conflict: true });
      const during = namedButton('Try Again').disabled;
      namedButton('Try Again').disabled = false;
      namedButton('Try Again').click();
      await flush();
      const requestsDuring = recorded.requests.length;
      showDiagramEdit(store, { unappliedDiagramEdit: false, conflict: false });

      expect({ during: during, requestsDuring: requestsDuring, after: namedButton('Try Again').disabled }).toEqual({
        during: true,
        requestsDuring: 1,
        after: false,
      });
    });
  });

  describe('a proposal out of date', () => {
    function shownState() {
      return {
        outOfDate: shownText().some((line) => /out of date/i.test(line)),
        accept: namedButton('Accept').disabled ? 'off' : 'on',
        runAgain: Boolean(namedButton('Run again on the current text')),
      };
    }

    const OUT_OF_DATE = { outOfDate: true, accept: 'off', runAgain: true };
    const CURRENT = { outOfDate: false, accept: 'on', runAgain: false };

    it('a proposal whose source panel holds the sent text in the same file is current', async () => {
      await sendFor(hotelProposal());

      expect(shownState()).toEqual(CURRENT);
    });

    it('typing in the source panel while the call runs shows the answer out of date, with Accept off', async () => {
      const held = heldEdit();
      const store = hotelStore();
      AIChat.mount(chatIn(), store, held.edit);
      typeInstruction('Rename the model to Hotel Group');
      sendButton().click();
      await flush();

      writeSourcePanel(store, TYPED_SOURCE);
      held.release(hotelProposal());
      await flush();

      expect(shownState()).toEqual(OUT_OF_DATE);
    });

    it('a reload of the file from disk after the answer makes the proposal out of date', async () => {
      const store = hotelStore();
      await sendFor(hotelProposal(), store);

      openFile(store, { name: 'hotel.emod', path: '/models/hotel.emod', content: TYPED_SOURCE });

      expect(shownState()).toEqual(OUT_OF_DATE);
    });

    it('an open of a file with the same text as the pasted source of the call makes the proposal out of date', async () => {
      const store = pageStore(HOTEL_SOURCE, null);
      await sendFor(hotelProposal(), store);

      openFile(store, { name: 'hotel.emod', path: '/models/hotel.emod', content: HOTEL_SOURCE });

      expect(shownState()).toEqual(OUT_OF_DATE);
    });

    it('a proposal for pasted source with no open file is current, and Accept emits it', async () => {
      const store = pageStore(HOTEL_SOURCE, null);
      await sendFor(hotelProposal(), store);
      const shown = shownState();

      namedButton('Accept').click();

      expect({ shown: shown, applies: applies }).toEqual({ shown: CURRENT, applies: [{ store: store, source: HOTEL_GROUP_SOURCE }] });
    });

    it('a first save of pasted source keeps the proposal current, and Accept emits it', async () => {
      const store = pageStore(HOTEL_SOURCE, null);
      await sendFor(hotelProposal(), store);

      saveAt(store, { name: 'hotel.emod', path: '/models/hotel.emod', content: HOTEL_SOURCE });
      const shown = shownState();
      namedButton('Accept').click();

      expect({ shown: shown, applies: applies }).toEqual({ shown: CURRENT, applies: [{ store: store, source: HOTEL_GROUP_SOURCE }] });
    });

    it('a Save As to another folder keeps the proposal current, and Accept emits it', async () => {
      const store = hotelStore();
      await sendFor(hotelProposal(), store);

      saveAt(store, { name: 'hotel-copy.emod', path: '/archive/hotel-copy.emod', content: HOTEL_SOURCE });
      const shown = shownState();
      namedButton('Accept').click();

      expect({ shown: shown, applies: applies }).toEqual({ shown: CURRENT, applies: [{ store: store, source: HOTEL_GROUP_SOURCE }] });
    });

    it('a Save As while the call runs keeps its answer current', async () => {
      const held = heldEdit();
      const store = hotelStore();
      AIChat.mount(chatIn(), store, held.edit);
      typeInstruction('Rename the model to Hotel Group');
      sendButton().click();
      await flush();

      saveAt(store, { name: 'hotel-copy.emod', path: '/archive/hotel-copy.emod', content: HOTEL_SOURCE });
      held.release(hotelProposal());
      await flush();

      expect(shownState()).toEqual(CURRENT);
    });

    it('a save of an opened file over the path of the call makes the proposal current again', async () => {
      const store = hotelStore();
      await sendFor(hotelProposal(), store);
      openFile(store, { name: 'hotels.emod', path: '/archive/hotels.emod', content: HOTEL_SOURCE });

      saveAt(store, { name: 'hotel.emod', path: '/models/hotel.emod', content: HOTEL_SOURCE });

      expect(shownState()).toEqual(CURRENT);
    });

    it('a save of another file after an open keeps the proposal out of date', async () => {
      const store = hotelStore();
      await sendFor(hotelProposal(), store);
      openFile(store, { name: 'hotels.emod', path: '/archive/hotels.emod', content: HOTEL_SOURCE });

      saveAt(store, { name: 'hotels.emod', path: '/archive/hotels.emod', content: HOTEL_SOURCE });

      expect(shownState()).toEqual(OUT_OF_DATE);
    });

    it.each([
      ['another name and another folder', { name: 'hotel.emod', path: '/models/hotel.emod' }, { name: 'hotels.emod', path: '/archive/hotels.emod' }],
      ['the same name in another folder', { name: 'hotel.emod', path: '/models/hotel.emod' }, { name: 'hotel.emod', path: '/archive/hotel.emod' }],
      ['another name with no path, as a dropped file has', { name: 'hotel.emod', path: '' }, { name: 'hotels.emod', path: '' }],
    ])('an open of a file with %s and the same text makes the proposal out of date', async (_, sent, opened) => {
      const store = pageStore(HOTEL_SOURCE, Object.assign({ content: HOTEL_SOURCE }, sent));
      await sendFor(hotelProposal(), store);

      openFile(store, Object.assign({ content: HOTEL_SOURCE }, opened));

      expect(shownState()).toEqual(OUT_OF_DATE);
    });

    it('a save of the open file keeps the proposal current, and Accept emits it', async () => {
      const store = hotelStore();
      await sendFor(hotelProposal(), store);

      saveAt(store, { name: 'hotel.emod', path: '/models/hotel.emod', content: HOTEL_SOURCE });
      const shown = shownState();
      namedButton('Accept').click();

      expect({ shown: shown, applies: applies }).toEqual({ shown: CURRENT, applies: [{ store: store, source: HOTEL_GROUP_SOURCE }] });
    });

    it('a save on the store of another page leaves the proposal out of date', async () => {
      const store = hotelStore();
      await sendFor(hotelProposal(), store);
      openFile(store, { name: 'hotels.emod', path: '/archive/hotels.emod', content: HOTEL_SOURCE });

      saveAt(hotelStore(), { name: 'hotels.emod', path: '/archive/hotels.emod', content: HOTEL_SOURCE });

      expect(shownState()).toEqual(OUT_OF_DATE);
    });

    it('typing that puts back the sent text makes the proposal current again', async () => {
      const store = hotelStore();
      await sendFor(hotelProposal(), store);
      writeSourcePanel(store, TYPED_SOURCE);

      writeSourcePanel(store, HOTEL_SOURCE);

      expect(shownState()).toEqual(CURRENT);
    });

    it('Run again on the current text sends one request with the instruction and the text that the source panel holds now, and its answer is current', async () => {
      const store = hotelStore();
      const recorded = await sendFor(hotelProposal(), store);
      typeInstruction('Add a context for billing');
      writeSourcePanel(store, TYPED_SOURCE);

      namedButton('Run again on the current text').click();
      await flush();

      expect({ requests: recorded.requests.slice(1), shown: shownState() }).toEqual({
        requests: [{ call_number: 2, instruction: 'Rename the model to Hotel Group', source: TYPED_SOURCE, filename: 'hotel.emod' }],
        shown: CURRENT,
      });
    });

    it('Accept of an out-of-date proposal emits nothing, also when no event said that the file changed, and shows it out of date', async () => {
      const store = hotelStore();
      await sendFor(hotelProposal(), store);
      store.currentFile = { name: 'hotels.emod', path: '/archive/hotels.emod', content: HOTEL_SOURCE };

      namedButton('Accept').click();

      expect({ applies: applies, shown: shownState() }).toEqual({ applies: [], shown: OUT_OF_DATE });
    });

    it('Run again is off during a diagram edit and sends nothing', async () => {
      const store = hotelStore();
      const recorded = await sendFor(hotelProposal(), store);
      writeSourcePanel(store, TYPED_SOURCE);
      store.conflict = true;
      bus.emit('diagram-edit:changed', { store: store });

      const disabled = namedButton('Run again on the current text').disabled;
      namedButton('Run again on the current text').disabled = false;
      namedButton('Run again on the current text').click();
      await flush();

      expect({ disabled: disabled, requests: recorded.requests.length }).toEqual({ disabled: true, requests: 1 });
    });

    it('a proposal with a new error keeps Try Again on when it is out of date', async () => {
      const store = hotelStore();
      await sendFor(hotelProposal({ added: [UNKNOWN_EVENT] }), store);

      writeSourcePanel(store, TYPED_SOURCE);

      expect({
        outOfDate: shownText().some((line) => /out of date/i.test(line)),
        tryAgain: namedButton('Try Again').disabled,
      }).toEqual({ outOfDate: true, tryAgain: false });
    });
  });

  describe('an answer that the chat cannot show', () => {
    it('shows an error, turns Send on again, and leaves no unhandled rejection', async () => {
      const unhandled = [];
      const recordUnhandled = (reason) => unhandled.push(reason);
      process.on('unhandledRejection', recordUnhandled);
      try {
        await sendFor({ source: HOTEL_GROUP_SOURCE, diff: HOTEL_DIFF, usage: { input_tokens: 1, output_tokens: 1 } });
        await flush();
      } finally {
        process.off('unhandledRejection', recordUnhandled);
      }

      expect({ unhandled: unhandled.length, lines: chatLines(), send: sendButton().disabled }).toEqual({
        unhandled: 0,
        lines: [expect.stringMatching(/cannot show/)],
        send: false,
      });
    });
  });

  describe('a conversion to DCB', () => {
    const CONVERSION = 'Convert context "Reservations" to mode dcb.';
    const RESERVATIONS = { kind: 'context', name: 'Reservations' };
    function withContext(store, label, mode) {
      const id = 'node-context-' + label.toLowerCase().replace(/\s+/g, '-');
      store.nodeById.set(id, { id: id, type: 'context', label: label, mode: mode });

      return store;
    }

    function reservationsStore(mode) {
      return withContext(hotelStore(), 'Reservations', mode);
    }

    function reservationsNode(store) {
      return store.nodeById.get('node-context-reservations');
    }

    function notSentNotices() {
      return chatLines().filter((line) => /no context Reservations in aggregate mode/.test(line));
    }

    const NOT_SENT = 'The diagram has no context Reservations in aggregate mode, so the conversion was not sent.';

    function conversionOf(source, focus) {
      return { call_number: expect.any(Number), instruction: CONVERSION, source: source, filename: 'hotel.emod', focus: focus || RESERVATIONS, convert_to_dcb: true };
    }

    function saysToResolveTheDiagramEdit() {
      return chatLines().some((line) => /resolve the diagram edit first/i.test(line));
    }

    function noQuestion() {
      return Promise.reject(new Error('the chat asked a question'));
    }

    it('sends one change with the instruction to convert the context, the text of the source panel, the open file, the context as the focus and convert_to_dcb', async () => {
      const recorded = recordingEdit(hotelProposal());
      const store = reservationsStore();
      openDetailPanelOf(store, ROOM_HELD);
      const chat = AIChat.mount(chatIn(), store, recorded.edit);
      store.dom.sourceInput.value = TYPED_SOURCE;

      chat.convertToDCB('Reservations');
      await flush();

      expect(recorded.requests).toEqual([
        { call_number: 1, instruction: CONVERSION, source: TYPED_SOURCE, filename: 'hotel.emod', focus: RESERVATIONS, convert_to_dcb: true },
      ]);
    });

    it.each([
      ['Reservations', /conversion of context Reservations to mode dcb/i],
      ['Room Holds', /conversion of context "Room Holds" to mode dcb/i],
    ])('names the conversion of %s in the line of the running call', async (name, line) => {
      const held = heldCalls();
      const chat = AIChat.mount(chatIn(), withContext(reservationsStore(), 'Room Holds'), held.edit);

      chat.convertToDCB(name);
      await flush();

      expect(chatLines()).toEqual([expect.stringMatching(line)]);
    });

    it('shows the proposal as for a typed instruction, Accept emits ai:apply, and Undo takes it back', async () => {
      const store = reservationsStore();
      const written = (event) => {
        if (event.store === store) writeSourcePanel(store, event.source);
      };
      bus.on('ai:apply', written);
      onTestFinished(() => bus.off('ai:apply', written));
      const recorded = recordingEdit(hotelProposal({
        changes: [{ action: 'added', kind: 'event', name: 'RoomHeld', in_focus: true }],
        added: [{ file: '', line: 3, rule: 'context-description', severity: 'info', message: 'the context Reservations has no description' }],
      }));
      const chat = AIChat.mount(chatIn(), store, recorded.edit);

      chat.convertToDCB('Reservations');
      await flush();
      const shown = shownText();
      const buttons = [...chatIn().querySelectorAll('button')].map((shownButton) => shownButton.textContent);
      namedButton('Accept').click();
      chat.undo();

      expect({ shown: shown, buttons: buttons, applied: applies.map((applied) => applied.source) }).toEqual({
        shown: [
          'Focus: context Reservations',
          'Notes',
          HOTEL_NOTES,
          'Changes (all in focus)',
          'added event RoomHeld',
          'Check',
          'New findings: 1 info.',
          'Line 3 · info · context-description: the context Reservations has no description',
          'Diff',
          ...HOTEL_DIFF.split('\n').slice(0, -1),
        ],
        buttons: ['Send', 'Review', 'Accept with 1 new finding', 'Reject'],
        applied: [HOTEL_GROUP_SOURCE, HOTEL_SOURCE],
      });
    });

    it('switches the chat from the ask mode to the change mode, so the field takes an instruction', async () => {
      const recorded = recordingEdit(hotelProposal());
      const chat = AIChat.mount(chatIn(), reservationsStore(), recorded.edit, undefined, noQuestion);
      switchTo('Ask');

      chat.convertToDCB('Reservations');
      await flush();

      expect({ mode: checkedMode(), field: instructionField().getAttribute('aria-label'), edits: recorded.requests }).toEqual({
        mode: ['Change'],
        field: 'Instruction',
        edits: [conversionOf(HOTEL_SOURCE)],
      });
    });

    it('sends the conversion and leaves the text that the user typed in the field', async () => {
      const recorded = recordingEdit(hotelProposal());
      const chat = AIChat.mount(chatIn(), reservationsStore(), recorded.edit);
      typeInstruction('Add a context for billing');

      chat.convertToDCB('Reservations');
      await flush();

      expect({ field: instructionField().value, edits: recorded.requests }).toEqual({
        field: 'Add a context for billing',
        edits: [conversionOf(HOTEL_SOURCE)],
      });
    });

    it.each([
      ['a typed instruction', (chat) => {
        typeInstruction('Add a context for billing');
        sendButton().click();
      }],
      ['a conversion', (chat) => chat.convertToDCB('Rooms')],
    ])('starts no second call while %s runs', async (_, start) => {
      const held = heldCalls();
      const chat = AIChat.mount(chatIn(), withContext(reservationsStore(), 'Rooms'), held.edit);
      start(chat);
      await flush();

      chat.convertToDCB('Reservations');
      await flush();

      expect(held.calls.map((call) => call.request.instruction)).toHaveLength(1);
      expect(held.calls[0].request.instruction).not.toBe(CONVERSION);
    });

    it.each([
      ['an unapplied diagram edit', { unappliedDiagramEdit: true, conflict: false }],
      ['a conflict', { unappliedDiagramEdit: false, conflict: true }],
    ])('with %s, starts no call and the chat says to resolve the diagram edit first, and starts one once it clears', async (_, state) => {
      const recorded = recordingEdit(hotelProposal());
      const store = reservationsStore();
      const chat = AIChat.mount(chatIn(), store, recorded.edit);
      showDiagramEdit(store, state);

      chat.convertToDCB('Reservations');
      await flush();
      const during = { requests: recorded.requests.length, notice: saysToResolveTheDiagramEdit() };
      showDiagramEdit(store, { unappliedDiagramEdit: false, conflict: false });
      chat.convertToDCB('Reservations');
      await flush();

      expect({ during: during, requests: recorded.requests }).toEqual({
        during: { requests: 0, notice: true },
        requests: [conversionOf(HOTEL_SOURCE)],
      });
    });

    it('Try Again after a conversion that adds an error sends the conversion again with its context as the focus, while another node is selected', async () => {
      const recorded = recordingEdit(hotelProposal({ added: [UNKNOWN_EVENT] }));
      const store = reservationsStore('aggregate');
      const chat = AIChat.mount(chatIn(), store, recorded.edit);
      chat.convertToDCB('Reservations');
      await flush();
      openDetailPanelOf(store, ROOM_HELD);
      store.dom.sourceInput.value = TYPED_SOURCE;

      namedButton('Try Again').click();
      await flush();

      expect(recorded.requests).toEqual([
        { call_number: 1, instruction: CONVERSION, source: HOTEL_SOURCE, filename: 'hotel.emod', focus: RESERVATIONS, convert_to_dcb: true },
        { call_number: 2, instruction: CONVERSION, source: TYPED_SOURCE, filename: 'hotel.emod', focus: RESERVATIONS, convert_to_dcb: true },
      ]);
    });

    it('Run again on the current text after the source changed sends the conversion again with its context as the focus, while another node is selected', async () => {
      const recorded = recordingEdit(hotelProposal());
      const store = reservationsStore();
      const chat = AIChat.mount(chatIn(), store, recorded.edit);
      chat.convertToDCB('Reservations');
      await flush();
      openDetailPanelOf(store, ROOM_HELD);
      writeSourcePanel(store, TYPED_SOURCE);

      namedButton('Run again on the current text').click();
      await flush();

      expect(recorded.requests).toEqual([conversionOf(HOTEL_SOURCE), conversionOf(TYPED_SOURCE)]);
    });

    it.each([
      ['in mode dcb', () => reservationsStore('dcb')],
      ['in mode mixed', () => reservationsStore('mixed')],
      ['missing from the diagram', () => withContext(hotelStore(), 'Billing', 'aggregate')],
    ])('starts no call for a context %s, and the chat says that the conversion was not sent', async (_, makeStore) => {
      const recorded = recordingEdit(hotelProposal());
      const chat = AIChat.mount(chatIn(), makeStore(), recorded.edit, undefined, noQuestion);
      switchTo('Ask');

      chat.convertToDCB('Reservations');
      await flush();

      expect({ requests: recorded.requests, notice: notSentNotices(), mode: checkedMode() }).toEqual({ requests: [], notice: [NOT_SENT], mode: ['Ask'] });
    });

    it('removes the line that a conversion was not sent at the next call', async () => {
      const recorded = recordingEdit(hotelProposal());
      const store = reservationsStore('dcb');
      const chat = AIChat.mount(chatIn(), store, recorded.edit);
      chat.convertToDCB('Reservations');
      const before = notSentNotices();

      reservationsNode(store).mode = 'aggregate';
      chat.convertToDCB('Reservations');
      await flush();

      expect({ before: before, after: notSentNotices(), requests: recorded.requests }).toEqual({ before: [NOT_SENT], after: [], requests: [conversionOf(HOTEL_SOURCE)] });
    });

    it.each([
      ['Try Again', 'the context is in mode dcb now', hotelProposal({ added: [UNKNOWN_EVENT] }), (store) => { reservationsNode(store).mode = 'dcb'; }],
      ['Try Again', 'the diagram has no such context now', hotelProposal({ added: [UNKNOWN_EVENT] }), (store) => {
        store.nodeById.delete('node-context-reservations');
        withContext(store, 'Billing', 'aggregate');
      }],
      ['Run again on the current text', 'the context is in mode mixed now', hotelProposal(), (store) => {
        reservationsNode(store).mode = 'mixed';
        writeSourcePanel(store, TYPED_SOURCE);
      }],
      ['Run again on the current text', 'the diagram has no such context now', hotelProposal(), (store) => {
        store.nodeById.delete('node-context-reservations');
        withContext(store, 'Billing', 'aggregate');
        writeSourcePanel(store, TYPED_SOURCE);
      }],
    ])('%s sends nothing when %s, and the chat says that the conversion was not sent', async (decision, _, answer, changeModel) => {
      const recorded = recordingEdit(answer);
      const store = reservationsStore('aggregate');
      const chat = AIChat.mount(chatIn(), store, recorded.edit);
      chat.convertToDCB('Reservations');
      await flush();
      changeModel(store);

      namedButton(decision).click();
      await flush();

      expect({ requests: recorded.requests.length, notice: notSentNotices() }).toEqual({ requests: 1, notice: [NOT_SENT] });
    });

    it('a typed instruction after a conversion sends no convert_to_dcb key and keeps the selection as its focus, and so does Try Again after it', async () => {
      const recorded = recordingEdit(hotelProposal({ added: [UNKNOWN_EVENT] }));
      const store = reservationsStore();
      const chat = AIChat.mount(chatIn(), store, recorded.edit);
      chat.convertToDCB('Reservations');
      await flush();
      openDetailPanelOf(store, ROOM_HELD);
      typeInstruction('Rename the model to Hotel Group');

      sendButton().click();
      await flush();
      namedButton('Try Again').click();
      await flush();

      expect(recorded.requests.map((request) => ({ conversion: 'convert_to_dcb' in request, focus: request.focus }))).toEqual([
        { conversion: true, focus: RESERVATIONS },
        { conversion: false, focus: { kind: 'event', name: 'RoomHeld' } },
        { conversion: false, focus: { kind: 'event', name: 'RoomHeld' } },
      ]);
    });

    it.each([
      ['Cancel', () => cancelButton().click()],
      ['Escape right after the conversion starts', () => pressEscapeIn(document.activeElement)],
    ])('%s stops a conversion that runs, and the chat says that the call stopped', async (_, stop) => {
      const held = heldCalls();
      const chat = AIChat.mount(chatIn(), reservationsStore(), held.edit);
      chat.convertToDCB('Reservations');
      await flush();

      stop();

      expect({ aborted: held.calls[0].signal.aborted, lines: chatLines() }).toEqual({
        aborted: true,
        lines: [expect.stringMatching(/stopped.*did not change/i)],
      });
    });
  });

  describe('the ask mode', () => {
    const WHERE_IS_A_ROOM_HELD = 'Which command holds a room, and what does it record?';

    const ROOM_HELD_ANSWER = {
      parts: [
        { text: 'A guest holds a room with ', kind: '', name: '', in_model: false },
        { text: 'HoldRoom', kind: 'command', name: 'HoldRoom', in_model: true },
        { text: ', and the hold records ', kind: '', name: '', in_model: false },
        { text: 'RoomHeld', kind: 'event', name: 'RoomHeld', in_model: true },
        { text: '.\n\nNothing else records a hold.', kind: '', name: '', in_model: false },
      ],
      usage: { input_tokens: 3120, output_tokens: 240 },
    };

    const ROOM_HELD_ANSWER_TEXT = 'A guest holds a room with HoldRoom, and the hold records RoomHeld.\n\nNothing else records a hold.';

    function recordingAsk(answer) {
      const requests = [];
      const signals = [];
      const ask = (request, signal) => {
        requests.push(request);
        signals.push(signal);

        return answer instanceof Error ? Promise.reject(answer) : Promise.resolve(answer);
      };

      return { requests: requests, signals: signals, ask: ask };
    }

    function typeQuestion(text) {
      typeInstruction(text);
    }

    function mountInAskMode(store, ask, edit, setUndoAvailable) {
      const chat = AIChat.mount(chatIn(), store, edit || recordingEdit(hotelProposal()).edit, setUndoAvailable, ask);
      switchTo('Ask');

      return chat;
    }

    async function askFor(answer, store) {
      const asked = recordingAsk(answer);
      mountInAskMode(store || hotelStore(), asked.ask);
      typeQuestion(WHERE_IS_A_ROOM_HELD);
      sendButton().click();
      await flush();

      return asked;
    }

    async function askHeld(store) {
      const held = heldCalls();
      mountInAskMode(store || hotelStore(), held.ask);
      typeQuestion(WHERE_IS_A_ROOM_HELD);
      sendButton().click();
      await flush();

      return held;
    }

    function viewerStandIn() {
      const selects = [];
      const select = (event) => {
        selects.push(event);
        const type = event.kind === 'screen' ? 'shows' : event.kind;
        const node = [...event.store.nodeById.values()].find((drawn) => drawn.type === type && drawn.label === event.name);
        if (node) {
          event.store.interaction.selectedNodeId = node.id;
        }
      };
      bus.on('node:select', select);
      onTestFinished(() => bus.off('node:select', select));

      return selects;
    }

    function links() {
      return [...chatIn().querySelectorAll('p button')];
    }

    function link(name) {
      return links().find((shown) => shown.textContent === name);
    }

    function cannotSelectLines() {
      return chatLines().filter((line) => /cannot select/i.test(line));
    }

    describe('the mode', () => {
      it('at its mount the chat is in the change mode, and Send sends an edit and no question', async () => {
        const edited = recordingEdit(hotelProposal());
        const asked = recordingAsk(ROOM_HELD_ANSWER);
        AIChat.mount(chatIn(), hotelStore(), edited.edit, undefined, asked.ask);
        const modeAtMount = checkedMode();
        typeInstruction('Rename the model to Hotel Group');

        sendButton().click();
        await flush();

        expect({ modeAtMount: modeAtMount, edits: edited.requests, questions: asked.requests }).toEqual({
          modeAtMount: ['Change'],
          edits: [{ call_number: 1, instruction: 'Rename the model to Hotel Group', source: HOTEL_SOURCE, filename: 'hotel.emod' }],
          questions: [],
        });
      });

      it('the field asks for a question in the ask mode, and for an instruction again in the change mode', () => {
        AIChat.mount(chatIn(), hotelStore(), recordingEdit(hotelProposal()).edit, undefined, recordingAsk(ROOM_HELD_ANSWER).ask);
        const fieldIn = () => ({ name: instructionField().getAttribute('aria-label'), placeholder: instructionField().placeholder });
        const atMount = fieldIn();

        switchTo('Ask');
        const inAskMode = { mode: checkedMode(), field: fieldIn() };
        switchTo('Change');

        expect({ atMount: atMount, inAskMode: inAskMode, inChangeMode: { mode: checkedMode(), field: fieldIn() } }).toEqual({
          atMount: { name: 'Instruction', placeholder: expect.stringMatching(/describe the change/i) },
          inAskMode: { mode: ['Ask'], field: { name: 'Question', placeholder: expect.stringMatching(/ask a question/i) } },
          inChangeMode: { mode: ['Change'], field: atMount },
        });
      });
    });

    describe('send', () => {
      it.each([
        ['Send', () => sendButton().click()],
        ['Cmd-Enter', () => pressInInstruction('Enter', { metaKey: true })],
        ['Ctrl-Enter', () => pressInInstruction('Enter', { ctrlKey: true })],
      ])('%s sends the question, the text that the source panel holds at the Send and the name of the open file, with the signal of the call, and no edit', async (_, sendQuestion) => {
        const store = hotelStore();
        openDetailPanelOf(store, ROOM_HELD);
        const edited = recordingEdit(hotelProposal());
        const asked = recordingAsk(ROOM_HELD_ANSWER);
        mountInAskMode(store, asked.ask, edited.edit);
        typeQuestion(WHERE_IS_A_ROOM_HELD);
        store.dom.sourceInput.value = TYPED_SOURCE;

        sendQuestion();
        await flush();

        expect({ questions: asked.requests, signals: asked.signals.map((signal) => signal instanceof AbortSignal && !signal.aborted), edits: edited.requests }).toEqual({
          questions: [{ question: WHERE_IS_A_ROOM_HELD, source: TYPED_SOURCE, filename: 'hotel.emod' }],
          signals: [true],
          edits: [],
        });
      });

      it('a question about a model with no open file sends no file name', async () => {
        const asked = await askFor(ROOM_HELD_ANSWER, pageStore(HOTEL_SOURCE, null));

        expect(asked.requests.map((request) => ({ question: request.question, source: request.source, namesAFile: Boolean(request.filename) }))).toEqual([
          { question: WHERE_IS_A_ROOM_HELD, source: HOTEL_SOURCE, namesAFile: false },
        ]);
      });

      it('after the answer, Send asks the question again', async () => {
        const asked = await askFor(ROOM_HELD_ANSWER);

        sendButton().click();
        await flush();

        expect(asked.requests.map((request) => request.question)).toEqual([WHERE_IS_A_ROOM_HELD, WHERE_IS_A_ROOM_HELD]);
      });
    });

    describe('a question that runs', () => {
      it('while a question runs the chat shows Cancel and the line that the model works on the question, and Send is off', async () => {
        await askHeld();

        expect({ cancelShown: Boolean(cancelButton()), lines: chatLines(), sendOff: sendButton().disabled }).toEqual({
          cancelShown: true,
          lines: [expect.stringMatching(/model is working on the question/i)],
          sendOff: true,
        });
      });

      it.each([
        ['Cancel', () => cancelButton().click()],
        ['Escape in the panel', () => pressEscapeIn(instructionField())],
      ])('%s stops a question: its signal aborts, and the chat says that the call stopped', async (_, stop) => {
        const held = await askHeld();

        stop();

        expect({ aborted: held.calls[0].signal.aborted, lines: chatLines(), cancelShown: Boolean(cancelButton()), sendOff: sendButton().disabled }).toEqual({
          aborted: true,
          lines: [expect.stringMatching(/stopped/i)],
          cancelShown: false,
          sendOff: false,
        });
      });

      it.each([
        ['an answer', (call) => call.resolve(ROOM_HELD_ANSWER)],
        ['an error', (call) => call.resolve({ error: 'the provider did not answer in 5m0s', usage: { input_tokens: 0, output_tokens: 0 } })],
        ['a rejection', (call) => call.reject(new Error('the shell did not answer the question'))],
      ])('a late %s of a stopped question shows nothing', async (_, answerLate) => {
        const held = await askHeld();
        cancelButton().click();

        answerLate(held.calls[0]);
        await flush();

        expect({ lines: chatLines(), headings: headings() }).toEqual({ lines: [expect.stringMatching(/stopped/i)], headings: [] });
      });

      it('the signal of a question that ends with its answer is not aborted', async () => {
        const held = await askHeld();

        held.calls[0].resolve(ROOM_HELD_ANSWER);
        await flush();

        expect({ aborted: held.calls[0].signal.aborted, headings: headings() }).toEqual({ aborted: false, headings: ['Answer'] });
      });
    });

    describe('the answer', () => {
      it('shows the text of the parts in order under its heading, with no Accept, Reject, check or diff', async () => {
        await askFor(ROOM_HELD_ANSWER);

        expect({ headings: headings(), lines: chatLines(), buttons: buttonNames() }).toEqual({
          headings: ['Answer'],
          lines: [ROOM_HELD_ANSWER_TEXT],
          buttons: ['Send', 'Review', 'HoldRoom', 'RoomHeld'],
        });
      });

      it('shows the text of the answer as text, also when it holds markup', async () => {
        const markup = '<img src="x" onerror="window.injected = true"> & <b>bold</b>';

        await askFor({ parts: [{ text: markup, kind: '', name: '', in_model: false }], usage: { input_tokens: 1, output_tokens: 1 } });

        expect({ lines: chatLines(), markup: chatIn().querySelector('img, b') }).toEqual({ lines: [markup], markup: null });
      });

      it.each([
        ['no part', []],
        ['only text parts of white space', [{ text: '\n\n', kind: '', name: '', in_model: false }, { text: '  \n', kind: '', name: '', in_model: false }]],
      ])('an answer with %s says that the model gave no answer', async (_, parts) => {
        await askFor({ parts: parts, usage: { input_tokens: 3120, output_tokens: 0 } });

        expect({ headings: headings(), lines: chatLines() }).toEqual({ headings: ['Answer'], lines: ['The model gave no answer.'] });
      });

      it('an answer with a text part of white space between two names shows its text', async () => {
        await askFor({
          parts: [
            { text: 'RoomHeld', kind: 'event', name: 'RoomHeld', in_model: true },
            { text: '\n', kind: '', name: '', in_model: false },
            { text: 'HoldRoom', kind: 'command', name: 'HoldRoom', in_model: true },
          ],
          usage: { input_tokens: 3120, output_tokens: 12 },
        });

        expect(chatLines()).toEqual(['RoomHeld\nHoldRoom']);
      });

      it.each([
        ['an error envelope', { error: 'an API key is required: set EMOD_AI_API_KEY or ANTHROPIC_API_KEY in the environment', usage: { input_tokens: 0, output_tokens: 0 } }, 'an API key is required: set EMOD_AI_API_KEY or ANTHROPIC_API_KEY in the environment'],
        ['a rejected call', new Error('the shell did not answer the question'), 'the shell did not answer the question'],
      ])('%s shows its error and no answer, and Send is on again', async (_, failure, error) => {
        await askFor(failure);

        expect({ lines: chatLines(), headings: headings(), sendOff: sendButton().disabled }).toEqual({ lines: [error], headings: [], sendOff: false });
      });
    });

    describe('the text of the model', () => {
      it('after a question and its answer the source panel holds its text from before the Send, no ai:apply is emitted, and the last answer that the chat told about Undo is the one from before the Send', async () => {
        const store = hotelStore();
        const told = [];
        const asked = recordingAsk(ROOM_HELD_ANSWER);
        AIChat.mount(chatIn(), store, recordingEdit(hotelProposal()).edit, (available) => told.push(available), asked.ask);
        const applyToSourcePanel = (event) => writeSourcePanel(store, event.source);
        bus.on('ai:apply', applyToSourcePanel);
        onTestFinished(() => bus.off('ai:apply', applyToSourcePanel));
        typeInstruction('Rename the model to Hotel Group');
        sendButton().click();
        await flush();
        namedButton('Accept').click();
        const toldBeforeSend = told[told.length - 1];
        const toldCountBeforeSend = told.length;

        switchTo('Ask');
        typeQuestion(WHERE_IS_A_ROOM_HELD);
        sendButton().click();
        await flush();

        expect({
          source: store.dom.sourceInput.value,
          file: store.currentFile.name,
          applies: applies.map((applied) => applied.source),
          toldBeforeSend: toldBeforeSend,
          toldSinceSend: told.slice(toldCountBeforeSend),
          lines: chatLines(),
        }).toEqual({
          source: HOTEL_GROUP_SOURCE,
          file: 'hotel.emod',
          applies: [HOTEL_GROUP_SOURCE],
          toldBeforeSend: true,
          toldSinceSend: [],
          lines: [ROOM_HELD_ANSWER_TEXT],
        });
      });
    });

    describe('one result at a time', () => {
      it('a question removes the proposal that the chat shows and the attempt lines of its call', async () => {
        const held = heldCalls();
        const chat = AIChat.mount(chatIn(), hotelStore(), held.edit, undefined, held.ask);
        typeInstruction('A guest can extend a hold once, by one more day');
        sendButton().click();
        await flush();
        chat.showAttempt({ call_number: 1, attempt: 1, max_attempts: 4, added: [] });
        held.calls[0].resolve(hotelProposal());
        await flush();
        const beforeQuestion = headings();

        switchTo('Ask');
        typeQuestion(WHERE_IS_A_ROOM_HELD);
        sendButton().click();
        await flush();

        expect({ beforeQuestion: beforeQuestion, shown: shownText(), buttons: buttonNames() }).toEqual({
          beforeQuestion: ['Notes', 'Changes', 'Check', 'Diff'],
          shown: [expect.stringMatching(/model is working on the question/i)],
          buttons: ['Send', 'Review', 'Cancel'],
        });
      });

      it('a report of an earlier change that arrives while a question runs shows no attempt line', async () => {
        const held = heldCalls();
        const chat = AIChat.mount(chatIn(), hotelStore(), held.edit, undefined, held.ask);
        typeInstruction('A guest can extend a hold once, by one more day');
        sendButton().click();
        await flush();
        held.calls[0].resolve(hotelProposal());
        await flush();
        switchTo('Ask');
        typeQuestion(WHERE_IS_A_ROOM_HELD);
        sendButton().click();
        await flush();

        chat.showAttempt({ call_number: 1, attempt: 2, max_attempts: 4, added: [] });

        expect(chatLines()).toEqual([expect.stringMatching(/model is working on the question/i)]);
      });

      it('a change removes the answer that the chat shows', async () => {
        const held = heldCalls();
        mountInAskMode(hotelStore(), recordingAsk(ROOM_HELD_ANSWER).ask, held.edit);
        typeQuestion(WHERE_IS_A_ROOM_HELD);
        sendButton().click();
        await flush();
        const beforeChange = headings();

        switchTo('Change');
        typeInstruction('Rename the model to Hotel Group');
        sendButton().click();
        await flush();

        expect({ beforeChange: beforeChange, lines: chatLines(), headings: headings() }).toEqual({
          beforeChange: ['Answer'],
          lines: [expect.stringMatching(/model is working on the instruction/i)],
          headings: [],
        });
      });

      it('a switch to the ask mode keeps the proposal that the chat shows, with its Accept', async () => {
        await sendFor(hotelProposal());

        switchTo('Ask');

        expect({ headings: headings(), accept: namedButton('Accept').disabled }).toEqual({ headings: ['Notes', 'Changes', 'Check', 'Diff'], accept: false });
      });

      it('a switch to the change mode keeps the answer that the chat shows', async () => {
        await askFor(ROOM_HELD_ANSWER);

        switchTo('Change');

        expect({ headings: headings(), lines: chatLines() }).toEqual({ headings: ['Answer'], lines: [ROOM_HELD_ANSWER_TEXT] });
      });

      it('a switch of the mode while a question runs keeps the call: Cancel stays, the signal is not aborted, and the answer shows', async () => {
        const held = await askHeld();

        switchTo('Change');
        const cancelShown = Boolean(cancelButton());
        held.calls[0].resolve(ROOM_HELD_ANSWER);
        await flush();

        expect({ cancelShown: cancelShown, aborted: held.calls[0].signal.aborted, headings: headings(), lines: chatLines() }).toEqual({
          cancelShown: true,
          aborted: false,
          headings: ['Answer'],
          lines: [ROOM_HELD_ANSWER_TEXT],
        });
      });

      it('a switch of the mode while a change runs keeps the call: Cancel stays, the signal is not aborted, and the proposal shows', async () => {
        const held = heldCalls();
        AIChat.mount(chatIn(), hotelStore(), held.edit, undefined, held.ask);
        typeInstruction('Rename the model to Hotel Group');
        sendButton().click();
        await flush();

        switchTo('Ask');
        const cancelShown = Boolean(cancelButton());
        held.calls[0].resolve(hotelProposal());
        await flush();

        expect({ cancelShown: cancelShown, aborted: held.calls[0].signal.aborted, headings: headings() }).toEqual({
          cancelShown: true,
          aborted: false,
          headings: ['Notes', 'Changes', 'Check', 'Diff'],
        });
      });
    });

    describe('a link', () => {
      const AVAILABILITY_SHOWN = { id: 'node-shows-room-availability-2', type: 'shows', label: 'Room Availability' };

      const AVAILABILITY_VIEW = { id: 'node-view-room-availability', type: 'view', label: 'Room Availability' };

      const HOLD_ANSWER = {
        parts: [
          { text: 'A guest sees ', kind: '', name: '', in_model: false },
          { text: 'Room Availability', kind: 'screen', name: 'Room Availability', in_model: true },
          { text: ', and ', kind: '', name: '', in_model: false },
          { text: 'HoldExtendedOnce', kind: 'invariant', name: 'HoldExtendedOnce', in_model: true },
          { text: ' allows one ', kind: '', name: '', in_model: false },
          { text: 'HoldExtended', kind: 'event', name: 'HoldExtended', in_model: true },
          { text: ' after ', kind: '', name: '', in_model: false },
          { text: 'RoomHeld', kind: 'event', name: 'RoomHeld', in_model: true },
          { text: '.', kind: '', name: '', in_model: false },
        ],
        usage: { input_tokens: 2980, output_tokens: 180 },
      };

      function drawnHotelStore(drawn) {
        const store = hotelStore();
        (drawn || [ROOM_HELD, HOLD_ROOM, AVAILABILITY_SHOWN]).forEach((node) => store.nodeById.set(node.id, node));

        return store;
      }

      function pressEnterOn(target) {
        // jsdom has no default action for a key, and a browser clicks a focused button on Enter.
        if (target.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true })) && target.matches('button')) {
          target.click();
        }
      }

      it('an element part in the model shows as a link with its name, and a text part shows as text', async () => {
        await askFor(ROOM_HELD_ANSWER);

        expect({ links: links().map((shown) => shown.textContent), lines: chatLines() }).toEqual({
          links: ['HoldRoom', 'RoomHeld'],
          lines: [ROOM_HELD_ANSWER_TEXT],
        });
      });

      it('a click on each link emits node:select once, with the store of the chat and the kind and the name of its element', async () => {
        const store = drawnHotelStore();
        const selects = viewerStandIn();
        await askFor(ROOM_HELD_ANSWER, store);

        link('RoomHeld').click();
        link('HoldRoom').click();

        expect(selects.map((event) => ({ storeOfTheChat: event.store === store, kind: event.kind, name: event.name }))).toEqual([
          { storeOfTheChat: true, kind: 'event', name: 'RoomHeld' },
          { storeOfTheChat: true, kind: 'command', name: 'HoldRoom' },
        ]);
      });

      it.each([
        ['an event', 'RoomHeld', ROOM_HELD.id],
        ['a screen, whose selected node is an appearance with the screen name as its label', 'Room Availability', AVAILABILITY_SHOWN.id],
      ])('when the viewer selects the node of %s, the chat shows no line about it', async (_, name, selectedNodeId) => {
        const store = drawnHotelStore();
        viewerStandIn();
        await askFor(HOLD_ANSWER, store);

        link(name).click();

        expect({ selectedNodeId: store.interaction.selectedNodeId, lines: cannotSelectLines() }).toEqual({ selectedNodeId: selectedNodeId, lines: [] });
      });

      const AVAILABILITY_VIEW_ANSWER = {
        parts: [
          { text: 'Room Availability', kind: 'view', name: 'Room Availability', in_model: true },
          { text: ' lists the rooms that no hold blocks.', kind: '', name: '', in_model: false },
        ],
        usage: { input_tokens: 2100, output_tokens: 60 },
      };

      it.each([
        ['an invariant, which the diagram draws no node for', HOLD_ANSWER, [ROOM_HELD, HOLD_ROOM], HOLD_ROOM, 'HoldExtendedOnce', /invariant HoldExtendedOnce/],
        ['an event that the diagram does not draw, with another event selected', HOLD_ANSWER, [ROOM_HELD, HOLD_ROOM], ROOM_HELD, 'HoldExtended', /event HoldExtended\b/],
        ['a screen that the diagram does not draw, with a view of the same name selected', HOLD_ANSWER, [ROOM_HELD, AVAILABILITY_VIEW], AVAILABILITY_VIEW, 'Room Availability', /screen "Room Availability"/],
        ['a view that the diagram does not draw, with an appearance of a screen of the same name selected', AVAILABILITY_VIEW_ANSWER, [ROOM_HELD, AVAILABILITY_SHOWN], AVAILABILITY_SHOWN, 'Room Availability', /view "Room Availability"/],
      ])('when nothing selects a node of %s, the chat shows one line that names its kind and its name, and the selection stays as it was', async (_, answer, drawn, selectedBefore, name, line) => {
        const store = drawnHotelStore(drawn);
        store.interaction.selectedNodeId = selectedBefore.id;
        viewerStandIn();
        await askFor(answer, store);

        link(name).click();

        expect({ selectedNodeId: store.interaction.selectedNodeId, lines: cannotSelectLines() }).toEqual({
          selectedNodeId: selectedBefore.id,
          lines: [expect.stringMatching(line)],
        });
      });

      it('a click with no listener of node:select shows the line', async () => {
        await askFor(HOLD_ANSWER, drawnHotelStore());

        link('RoomHeld').click();

        expect(cannotSelectLines()).toEqual([expect.stringMatching(/event RoomHeld/)]);
      });

      it('a second click that does not select shows one line, not two, and a click that selects after it removes the line', async () => {
        const store = drawnHotelStore();
        viewerStandIn();
        await askFor(HOLD_ANSWER, store);

        link('HoldExtendedOnce').click();
        link('HoldExtendedOnce').click();
        const afterTwoClicks = cannotSelectLines();
        link('RoomHeld').click();

        expect({ afterTwoClicks: afterTwoClicks, afterSelect: cannotSelectLines() }).toEqual({
          afterTwoClicks: [expect.stringMatching(/invariant HoldExtendedOnce/)],
          afterSelect: [],
        });
      });

      it('the next Send removes the line', async () => {
        const store = drawnHotelStore();
        viewerStandIn();
        await askFor(HOLD_ANSWER, store);
        link('HoldExtendedOnce').click();
        const beforeSend = cannotSelectLines();

        sendButton().click();
        await flush();

        expect({ beforeSend: beforeSend, afterSend: cannotSelectLines() }).toEqual({ beforeSend: [expect.stringMatching(/HoldExtendedOnce/)], afterSend: [] });
      });

      it('a click on a link emits no ai:apply, calls neither the edit nor the ask function, and leaves the source panel as it was', async () => {
        const store = drawnHotelStore();
        viewerStandIn();
        const edited = recordingEdit(hotelProposal());
        const asked = recordingAsk(ROOM_HELD_ANSWER);
        mountInAskMode(store, asked.ask, edited.edit);
        typeQuestion(WHERE_IS_A_ROOM_HELD);
        sendButton().click();
        await flush();

        link('RoomHeld').click();
        link('HoldRoom').click();
        await flush();

        expect({ applies: applies, edits: edited.requests.length, questions: asked.requests.length, source: store.dom.sourceInput.value }).toEqual({
          applies: [],
          edits: 0,
          questions: 1,
          source: HOTEL_SOURCE,
        });
      });

      it('a link is a button, which Tab reaches by the rule of Send in WebKit, and Enter on it selects as a click does', async () => {
        const store = drawnHotelStore();
        const selects = viewerStandIn();
        await askFor(ROOM_HELD_ANSWER, store);

        const control = { tag: link('RoomHeld').tagName, type: link('RoomHeld').type, tabIndex: link('RoomHeld').tabIndex };
        pressEnterOn(link('RoomHeld'));

        expect({ control: control, selects: selects.map((event) => event.name), selectedNodeId: store.interaction.selectedNodeId }).toEqual({
          control: { tag: 'BUTTON', type: 'button', tabIndex: 0 },
          selects: ['RoomHeld'],
          selectedNodeId: ROOM_HELD.id,
        });
      });
    });

    describe('a name not in the model', () => {
      const CLEANED_ANSWER = {
        parts: [
          { text: 'A hold ends with ', kind: '', name: '', in_model: false },
          { text: 'RoomHeld', kind: 'event', name: 'RoomHeld', in_model: true },
          { text: ', and housekeeping records ', kind: '', name: '', in_model: false },
          { text: 'RoomCleaned', kind: 'event', name: 'RoomCleaned', in_model: false },
          { text: '.', kind: '', name: '', in_model: false },
        ],
        usage: { input_tokens: 2400, output_tokens: 90 },
      };

      const CLEANED_ANSWER_TEXT = 'A hold ends with RoomHeld, and housekeeping records RoomCleaned (not in the model).';

      function markedNames() {
        return [...chatIn().querySelectorAll('*')].filter((shown) => shown.children.length === 0 && /\(not in the model\)$/.test(shown.textContent));
      }

      it('an element part that the model does not declare shows its name and the mark not in the model, and no link', async () => {
        await askFor({ parts: [CLEANED_ANSWER.parts[3]], usage: CLEANED_ANSWER.usage });

        expect({ lines: chatLines(), links: links() }).toEqual({ lines: ['RoomCleaned (not in the model)'], links: [] });
      });

      it('in an answer that cites one element in the model and one not, only the second has the mark, and only the first is a link', async () => {
        await askFor(CLEANED_ANSWER);

        expect({ lines: chatLines(), links: links().map((shown) => shown.textContent) }).toEqual({
          lines: [CLEANED_ANSWER_TEXT],
          links: ['RoomHeld'],
        });
      });

      it('a click on a name not in the model emits no node:select and shows no line', async () => {
        const selects = viewerStandIn();
        await askFor(CLEANED_ANSWER);

        markedNames()[0].click();

        expect({ selects: selects, lines: cannotSelectLines() }).toEqual({ selects: [], lines: [] });
      });

      it('the mark comes only from in_model: an element part in the model whose node the diagram does not draw is a link with no mark', async () => {
        await askFor({
          parts: [
            { text: 'HoldExtendedOnce', kind: 'invariant', name: 'HoldExtendedOnce', in_model: true },
            { text: ' limits each hold.', kind: '', name: '', in_model: false },
          ],
          usage: { input_tokens: 1900, output_tokens: 40 },
        });

        expect({ lines: chatLines(), links: links().map((shown) => shown.textContent) }).toEqual({
          lines: ['HoldExtendedOnce limits each hold.'],
          links: ['HoldExtendedOnce'],
        });
      });

      it('a name not in the model has a style of its own, apart from the text and the links of the answer', async () => {
        await askFor(CLEANED_ANSWER);

        const answerText = [...chatIn().querySelectorAll('p')].find((line) => line.textContent === CLEANED_ANSWER_TEXT);
        const colours = [markedNames()[0], link('RoomHeld'), answerText].map((shown) => getComputedStyle(shown).color);
        expect(new Set(colours).size).toBe(3);
      });
    });

    describe('Send off', () => {
      it('Send is off while a question runs, and a second Send, Cmd-Enter or Ctrl-Enter sends nothing', async () => {
        const held = await askHeld();
        const sendOff = sendButton().disabled;

        sendButton().disabled = false;
        sendButton().click();
        pressInInstruction('Enter', { metaKey: true });
        pressInInstruction('Enter', { ctrlKey: true });
        await flush();

        expect({ sendOff: sendOff, questions: held.calls.length }).toEqual({ sendOff: true, questions: 1 });
      });

      it('Send is off with an empty field or a field of spaces and new lines, and Send, Cmd-Enter and Ctrl-Enter send nothing', async () => {
        const asked = recordingAsk(ROOM_HELD_ANSWER);
        mountInAskMode(hotelStore(), asked.ask);
        const emptyOff = sendButton().disabled;
        typeQuestion('   \n  ');
        const spacesOff = sendButton().disabled;

        sendButton().disabled = false;
        sendButton().click();
        pressInInstruction('Enter', { metaKey: true });
        pressInInstruction('Enter', { ctrlKey: true });
        await flush();

        expect({ emptyOff: emptyOff, spacesOff: spacesOff, questions: asked.requests }).toEqual({ emptyOff: true, spacesOff: true, questions: [] });
      });

      it.each([
        ['an unapplied diagram edit', { unappliedDiagramEdit: true, conflict: false }],
        ['a conflict', { unappliedDiagramEdit: false, conflict: true }],
      ])('with %s Send is off, Send, Cmd-Enter and Ctrl-Enter send nothing, and the chat says to resolve the diagram edit first', async (_, state) => {
        const store = hotelStore();
        const asked = recordingAsk(ROOM_HELD_ANSWER);
        mountInAskMode(store, asked.ask);
        typeQuestion(WHERE_IS_A_ROOM_HELD);
        showDiagramEdit(store, state);
        const sendOff = sendButton().disabled;

        sendButton().disabled = false;
        sendButton().click();
        pressInInstruction('Enter', { metaKey: true });
        pressInInstruction('Enter', { ctrlKey: true });
        await flush();

        expect({ sendOff: sendOff, questions: asked.requests, notice: chatLines().some((line) => /resolve the diagram edit first/i.test(line)) }).toEqual({
          sendOff: true,
          questions: [],
          notice: true,
        });
      });
    });
  });

  describe('a review', () => {
    const WORKING_ON_THE_REVIEW = 'The model is working on the review…';

    function reviewFinding(line, kind, name, message) {
      return {
        file: 'hotel.emod',
        line: line,
        column: 11,
        severity: 'warning',
        message: message,
        rule_name: 'ai/missing-event',
        confidence: 0.9,
        direction: 'add an event for a hold that fails',
        evidence: 'a hold can fail, and no event records it',
        element: { kind: kind, name: name, scope: '' },
      };
    }

    function reviewReportOf(findings, belowThreshold, threshold) {
      return { findings: findings, threshold: threshold, below_threshold: belowThreshold, usage: { input_tokens: 6100, output_tokens: 820 } };
    }

    const HOLD_ROOM_FINDING = reviewFinding(6, 'command', 'HoldRoom', 'command HoldRoom has only the success event RoomHeld');
    const ROOM_HELD_FINDING = reviewFinding(9, 'event', 'RoomHeld', 'event RoomHeld names a step of the code');
    const HOLDS_FINDING = reviewFinding(12, 'aggregate', 'Hold', 'aggregate Hold holds the rules of two contexts');
    const THREE_FINDINGS = reviewReportOf([HOLD_ROOM_FINDING, ROOM_HELD_FINDING, HOLDS_FINDING], 0, 0.7);

    function recordingCalls(answer) {
      const requests = [];
      const signals = [];
      const start = (request, signal) => {
        requests.push(request);
        signals.push(signal);

        return answer instanceof Error ? Promise.reject(answer) : Promise.resolve(answer);
      };

      return { requests: requests, signals: signals, edit: start, ask: start, review: start };
    }

    function mountForReview(store, calls) {
      return AIChat.mount(chatIn(), store, calls.edit, undefined, calls.ask, calls.review);
    }

    function reviewButton() {
      return [...chatIn().querySelectorAll('button')].find((shown) => shown.textContent === 'Review');
    }

    async function reviewFor(answer, store) {
      const recorded = recordingCalls(answer);
      mountForReview(store || hotelStore(), recorded);
      reviewButton().click();
      await flush();

      return recorded;
    }

    async function reviewHeld(store) {
      const held = heldCalls();
      const chat = mountForReview(store || hotelStore(), held);
      reviewButton().click();
      await flush();

      return { held: held, chat: chat };
    }

    describe('send', () => {
      it.each([
        ['the change mode', () => {}],
        ['the ask mode', () => switchTo('Ask')],
      ])('in %s Review follows Send, and a click on it sends only the text that the source panel holds and the name of the open file, with the signal of the call', async (_, enterMode) => {
        const store = hotelStore();
        const recorded = recordingCalls(THREE_FINDINGS);
        mountForReview(store, recorded);
        enterMode();
        typeInstruction('Rename the model to Hotel Group');
        store.dom.sourceInput.value = TYPED_SOURCE;
        const shownButtons = buttonNames();

        reviewButton().click();
        await flush();

        expect({
          buttons: shownButtons,
          requests: recorded.requests,
          signals: recorded.signals.map((signal) => signal instanceof AbortSignal && !signal.aborted),
        }).toStrictEqual({
          buttons: ['Send', 'Review'],
          requests: [{ source: TYPED_SOURCE, filename: 'hotel.emod' }],
          signals: [true],
        });
      });

      it('a review of a model with no open file sends no file name', async () => {
        const recorded = await reviewFor(THREE_FINDINGS, pageStore(HOTEL_SOURCE, null));

        expect(recorded.requests.map((request) => ({ source: request.source, namesAFile: Boolean(request.filename) }))).toEqual([
          { source: HOTEL_SOURCE, namesAFile: false },
        ]);
      });

      it('the review function of the chat starts the review as a click on Review does, with the focus on Cancel, so that Escape on it stops the review', async () => {
        const held = heldCalls();
        const chat = mountForReview(hotelStore(), held);

        chat.review();
        await flush();
        const focusOnCancel = document.activeElement === cancelButton();
        pressEscapeIn(document.activeElement);

        expect({ requests: held.calls.map((call) => call.request), focusOnCancel: focusOnCancel, aborted: held.calls[0].signal.aborted, lines: chatLines() }).toEqual({
          requests: [{ source: HOTEL_SOURCE, filename: 'hotel.emod' }],
          focusOnCancel: true,
          aborted: true,
          lines: ['The call stopped. The model did not change.'],
        });
      });
    });

    describe('a review that runs', () => {
      it('while a review runs the chat says that the model works on the review, Send and Review are off, and Cancel shows with the focus', async () => {
        const held = heldCalls();
        mountForReview(hotelStore(), held);
        typeInstruction('Rename the model to Hotel Group');

        reviewButton().click();
        await flush();

        expect({
          lines: chatLines(),
          sendOff: sendButton().disabled,
          reviewOff: reviewButton().disabled,
          focusOnCancel: document.activeElement === cancelButton(),
        }).toEqual({ lines: [WORKING_ON_THE_REVIEW], sendOff: true, reviewOff: true, focusOnCancel: true });
      });

      it.each([
        ['Cancel', () => cancelButton().click()],
        ['Escape in the panel', () => pressEscapeIn(instructionField())],
      ])('%s stops a review: its signal aborts, the chat says that the call stopped, and Review is on again', async (_, stop) => {
        const { held } = await reviewHeld();

        stop();

        expect({ aborted: held.calls[0].signal.aborted, lines: chatLines(), cancelShown: Boolean(cancelButton()), reviewOff: reviewButton().disabled }).toEqual({
          aborted: true,
          lines: ['The call stopped. The model did not change.'],
          cancelShown: false,
          reviewOff: false,
        });
      });

      it.each([
        ['a review report', (call) => call.resolve(THREE_FINDINGS)],
        ['an error', (call) => call.resolve({ error: 'the provider did not answer in 5m0s' })],
        ['a rejection', (call) => call.reject(new Error('the shell did not answer the review'))],
      ])('%s that arrives after the review stopped shows nothing', async (_, answerLate) => {
        const { held } = await reviewHeld();
        cancelButton().click();

        answerLate(held.calls[0]);
        await flush();

        expect(chatLines()).toEqual(['The call stopped. The model did not change.']);
      });
    });

    describe('the review report', () => {
      it.each([
        ['three findings, none below the threshold 0.7', THREE_FINDINGS, '3 findings (0 below the confidence threshold 0.70)'],
        ['one finding, two below the threshold 0.75', reviewReportOf([ROOM_HELD_FINDING], 2, 0.75), '1 finding (2 below the confidence threshold 0.75)'],
        ['no finding, one below the threshold 0.7', reviewReportOf([], 1, 0.7), '0 findings (1 below the confidence threshold 0.70)'],
      ])('a review report with %s shows one line with the count', async (_, reviewReport, line) => {
        await reviewFor(reviewReport);

        expect({ lines: chatLines(), headings: headings(), cancelShown: Boolean(cancelButton()), reviewOff: reviewButton().disabled }).toEqual({
          lines: [line],
          headings: [],
          cancelShown: false,
          reviewOff: false,
        });
      });

      it.each([
        ['an error envelope', { error: 'billing.emod:9: command takes 1 name(s), not 0\nbilling.emod:15: event takes 1 name(s), not 0' }, 'billing.emod:9: command takes 1 name(s), not 0\nbilling.emod:15: event takes 1 name(s), not 0'],
        ['a rejected call', new Error('the shell did not answer the review'), 'the shell did not answer the review'],
      ])('%s shows its error and no count, and Review is on again', async (_, failure, error) => {
        await reviewFor(failure);

        expect({ lines: chatLines(), reviewOff: reviewButton().disabled }).toEqual({ lines: [error], reviewOff: false });
      });
    });

    describe('Review off', () => {
      it.each([
        ['a change', () => {
          typeInstruction('Rename the model to Hotel Group');
          sendButton().click();
        }, (call) => call.resolve(hotelProposal())],
        ['a question', () => {
          switchTo('Ask');
          typeInstruction('Which command holds a room?');
          sendButton().click();
        }, (call) => call.resolve({ parts: [], usage: { input_tokens: 1, output_tokens: 1 } })],
        ['a review', (chat) => chat.review(), (call) => call.resolve(THREE_FINDINGS)],
      ])('Review is off while %s runs, a review then sends nothing, and Review is on again after the answer', async (_, start, answer) => {
        const held = heldCalls();
        const chat = mountForReview(hotelStore(), held);
        start(chat);
        await flush();
        const offWhileRunning = reviewButton().disabled;

        chat.review();
        await flush();
        const calls = held.calls.length;
        answer(held.calls[0]);
        await flush();

        expect({ offWhileRunning: offWhileRunning, calls: calls, offAfterAnswer: reviewButton().disabled }).toEqual({ offWhileRunning: true, calls: 1, offAfterAnswer: false });
      });

      it.each([
        ['an unapplied diagram edit', { unappliedDiagramEdit: true, conflict: false }],
        ['a conflict', { unappliedDiagramEdit: false, conflict: true }],
      ])('with %s Review is off and a review sends nothing, and Review is on again once it clears', async (_, state) => {
        const recorded = recordingCalls(THREE_FINDINGS);
        const store = hotelStore();
        const chat = mountForReview(store, recorded);
        showDiagramEdit(store, state);
        const offWithTheEdit = reviewButton().disabled;

        chat.review();
        await flush();
        const requestsWithTheEdit = recorded.requests.length;
        showDiagramEdit(store, { unappliedDiagramEdit: false, conflict: false });

        expect({ offWithTheEdit: offWithTheEdit, requestsWithTheEdit: requestsWithTheEdit, offAfterTheEdit: reviewButton().disabled }).toEqual({
          offWithTheEdit: true,
          requestsWithTheEdit: 0,
          offAfterTheEdit: false,
        });
      });

      it.each([
        ['at the mount, with an empty source panel', '', () => {}],
        ['after the text of the source panel is removed', HOTEL_SOURCE, (store) => writeSourcePanel(store, '')],
        ['after the source panel holds only spaces and new lines', HOTEL_SOURCE, (store) => writeSourcePanel(store, '  \n\t\n')],
      ])('Review is off %s, a review sends nothing, and Review is on again when the source panel holds text', async (_, sourceAtMount, emptySourcePanel) => {
        const recorded = recordingCalls(THREE_FINDINGS);
        const store = pageStore(sourceAtMount, null);
        const chat = mountForReview(store, recorded);
        emptySourcePanel(store);
        const offWithNoText = reviewButton().disabled;

        chat.review();
        await flush();
        const requestsWithNoText = recorded.requests.length;
        writeSourcePanel(store, TYPED_SOURCE);

        expect({ offWithNoText: offWithNoText, requestsWithNoText: requestsWithNoText, offWithText: reviewButton().disabled }).toEqual({
          offWithNoText: true,
          requestsWithNoText: 0,
          offWithText: false,
        });
      });

      it('Review is on at the mount when the source panel holds text, with no instruction typed', () => {
        mountForReview(hotelStore(), heldCalls());

        expect({ reviewOff: reviewButton().disabled, sendOff: sendButton().disabled }).toEqual({ reviewOff: false, sendOff: true });
      });
    });

    describe('one result at a time', () => {
      it('a review removes the proposal that the chat shows and the attempt lines of its change', async () => {
        const held = heldCalls();
        const chat = mountForReview(hotelStore(), held);
        typeInstruction('A guest can extend a hold once, by one more day');
        sendButton().click();
        await flush();
        chat.showAttempt({ call_number: 1, attempt: 1, max_attempts: 4, added: [] });
        held.calls[0].resolve(hotelProposal());
        await flush();
        const beforeReview = headings();

        reviewButton().click();
        await flush();

        expect({ beforeReview: beforeReview, shown: shownText(), buttons: buttonNames() }).toEqual({
          beforeReview: ['Notes', 'Changes', 'Check', 'Diff'],
          shown: [WORKING_ON_THE_REVIEW],
          buttons: ['Send', 'Review', 'Cancel'],
        });
      });

      it('a review removes the answer that the chat shows', async () => {
        const held = heldCalls();
        mountForReview(hotelStore(), held);
        switchTo('Ask');
        typeInstruction('Which command holds a room?');
        sendButton().click();
        await flush();
        held.calls[0].resolve({ parts: [{ text: 'HoldRoom holds a room.', kind: '', name: '', in_model: false }], usage: { input_tokens: 1, output_tokens: 1 } });
        await flush();
        const beforeReview = headings();

        reviewButton().click();
        await flush();

        expect({ beforeReview: beforeReview, headings: headings(), lines: chatLines() }).toEqual({ beforeReview: ['Answer'], headings: [], lines: [WORKING_ON_THE_REVIEW] });
      });

      it.each([
        ['a change', /model is working on the instruction/i, () => {}],
        ['a question', /model is working on the question/i, () => switchTo('Ask')],
      ])('%s removes the count line of a review', async (_, workingLine, enterMode) => {
        const held = heldCalls();
        mountForReview(hotelStore(), held);
        reviewButton().click();
        await flush();
        held.calls[0].resolve(THREE_FINDINGS);
        await flush();
        const beforeSend = chatLines();

        enterMode();
        typeInstruction('Rename the model to Hotel Group');
        sendButton().click();
        await flush();

        expect({ beforeSend: beforeSend, lines: chatLines() }).toEqual({
          beforeSend: ['3 findings (0 below the confidence threshold 0.70)'],
          lines: [expect.stringMatching(workingLine)],
        });
      });

      it('a second review removes the count line of the first', async () => {
        const held = heldCalls();
        mountForReview(hotelStore(), held);
        reviewButton().click();
        await flush();
        held.calls[0].resolve(THREE_FINDINGS);
        await flush();

        reviewButton().click();
        await flush();

        expect(chatLines()).toEqual([WORKING_ON_THE_REVIEW]);
      });

      it('a report of an earlier change that arrives while a review runs shows no attempt line', async () => {
        const held = heldCalls();
        const chat = mountForReview(hotelStore(), held);
        typeInstruction('A guest can extend a hold once, by one more day');
        sendButton().click();
        await flush();
        held.calls[0].resolve(hotelProposal());
        await flush();
        reviewButton().click();
        await flush();

        chat.showAttempt({ call_number: 1, attempt: 2, max_attempts: 4, added: [] });

        expect(chatLines()).toEqual([WORKING_ON_THE_REVIEW]);
      });
    });
  });
});
