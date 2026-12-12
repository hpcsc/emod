import { AIChat } from './ai-chat.js';
import { AIFindings } from './ai-findings.js';
import { CtxActions } from '../static/ctx-actions.js';

const STYLE = `
.ai-panel-row {
  --ai-panel-width: 360px;
  flex: 1 1 auto;
  display: flex;
  min-height: 0;
}
.ai-panel-row > #canvas-container {
  min-width: 0;
}
.ai-panel-row.ai-panel-open #detail-panel {
  right: calc(var(--ai-panel-width) + 24px);
}
.ai-panel {
  flex: 0 0 var(--ai-panel-width);
  display: flex;
  flex-direction: column;
  box-sizing: border-box;
  min-height: 0;
  overflow: auto;
  padding: 12px 16px;
  border-left: 1px solid #d0d0d0;
  background: #fff;
  color: #222;
  font-size: 13px;
}
.ai-panel[hidden] {
  display: none;
}
.ai-panel h2 {
  margin: 0;
  font-size: 15px;
}
.ai-panel-header p {
  margin: 4px 0 0;
  overflow-wrap: anywhere;
}
.ai-panel-header p:empty {
  display: none;
}
.ai-panel-notice {
  color: #555;
  font-size: 12px;
}
.ai-panel-model-source {
  margin: 12px 0 0;
  padding: 8px 10px;
  border-radius: 4px;
  background: #f4f6f8;
  overflow-wrap: anywhere;
}
.ai-panel-model-source:empty {
  display: none;
}
`;

let mounted = null;

function mount(store, service) {
  if (isMounted()) {
    return;
  }

  const canvas = document.getElementById('canvas-container');
  const row = element('div', { className: 'ai-panel-row' });
  row.appendChild(element('style', { textContent: STYLE }));
  canvas.parentNode.insertBefore(row, canvas);
  row.appendChild(canvas);

  const panel = element('aside', { className: 'ai-panel', hidden: true });
  panel.setAttribute('aria-labelledby', 'ai-panel-title');
  const header = element('div', { className: 'ai-panel-header' });
  header.appendChild(element('h2', { id: 'ai-panel-title', textContent: 'AI' }));
  const providerModelHost = element('p');
  header.appendChild(providerModelHost);
  const sessionTokensLine = element('p');
  header.appendChild(sessionTokensLine);
  const notice = element('p', { className: 'ai-panel-notice' });
  header.appendChild(notice);
  panel.appendChild(header);
  const whereModelSourceGoes = element('p', { className: 'ai-panel-model-source' });
  panel.appendChild(whereModelSourceGoes);
  const findings = AIFindings.mount(store, service.moveFindings);
  const chat = AIChat.mount(panel, store, function(request, signal) {
    return callAfterStatus(service, signal, 'AI is not configured, so the instruction was not sent.', function() {
      return service.edit(request, signal);
    });
  }, service.setUndoAvailable, function(request, signal) {
    return callAfterStatus(service, signal, 'AI is not configured, so the question was not sent.', function() {
      return service.ask(request, signal);
    });
  }, function(request, signal) {
    const reviewed = { source: request.source, file: store.currentFile };

    return callAfterStatus(service, signal, 'AI is not configured, so the review was not started.', function() {
      return service.review(request, signal).then(function(reviewReport) {
        if (!reviewReport.error && !signal.aborted) {
          findings.show(reviewReport, reviewed);
        }

        return reviewReport;
      });
    });
  });
  row.appendChild(panel);

  mounted = {
    row: row,
    panel: panel,
    chat: chat,
    providerModelHost: providerModelHost,
    sessionTokensLine: sessionTokensLine,
    notice: notice,
    whereModelSourceGoes: whereModelSourceGoes,
    status: null,
    callSent: false,
    sessionTokens: { input: 0, output: 0 },
  };

  CtxActions.addItemForContexts(store, {
    action: 'convert-to-dcb',
    label: 'Convert to DCB',
    offeredFor: function(context) {
      return configured(mounted.status) && AIChat.canConvertToDCB(context);
    },
    run: function(context) {
      setOpen(true);
      chat.convertToDCB(context.label);
    },
  });
}

function callAfterStatus(service, signal, refusal, start) {
  return service.status().then(function(status) {
    showStatus(status);
    signal.throwIfAborted();
    if (!configured(status)) {
      return { error: status.error || refusal };
    }
    mounted.callSent = true;
    showWhereModelSourceGoes(status);

    return start().then(function(answer) {
      addTokens(answer.usage);

      return answer;
    });
  });
}

function addTokens(usage) {
  if (!usage) {
    return;
  }
  mounted.sessionTokens.input += usage.input_tokens;
  mounted.sessionTokens.output += usage.output_tokens;
  if (mounted.sessionTokens.input + mounted.sessionTokens.output > 0) {
    mounted.sessionTokensLine.textContent = 'This session: ' + mounted.sessionTokens.input + ' input tokens, ' + mounted.sessionTokens.output + ' output tokens';
  }
}

function showStatus(status) {
  if (!isMounted()) {
    return;
  }
  mounted.status = status;
  showHeader(status);
  showWhereModelSourceGoes(status);
  if (!configured(status)) {
    setOpen(false);
  }
}

function showStatusAfterSave(status) {
  if (!isMounted()) {
    return;
  }
  const turnedOn = !configured(mounted.status) && configured(status);
  showStatus(status);
  if (turnedOn) {
    setOpen(true);
  }
}

function showAttempt(report) {
  if (!isMounted()) {
    return;
  }
  mounted.chat.showAttempt(report);
}

function undo() {
  if (!isMounted()) {
    return;
  }
  mounted.chat.undo();
}

function review() {
  if (!isMounted()) {
    return;
  }
  setOpen(true);
  mounted.chat.review();
}

function toggle() {
  if (!isMounted()) {
    return;
  }
  setOpen(mounted.panel.hidden && configured(mounted.status));
}

function showHeader(status) {
  mounted.providerModelHost.textContent = [status.provider, status.model, status.host || 'no host in the endpoint'].join(' · ');
  mounted.notice.textContent = status.notice;
}

function showWhereModelSourceGoes(status) {
  if (!status.host) {
    mounted.whereModelSourceGoes.textContent = 'No AI call can reach a server with this endpoint. The endpoint must have the form http://host:port/path.';
  } else if (mounted.callSent) {
    mounted.whereModelSourceGoes.textContent = '';
  } else {
    mounted.whereModelSourceGoes.textContent = 'Each AI call sends the model source to ' + status.host + '.';
  }
}

function setOpen(open) {
  mounted.panel.hidden = !open;
  mounted.row.classList.toggle('ai-panel-open', open);
}

function isMounted() {
  return Boolean(mounted && mounted.panel.isConnected);
}

function configured(status) {
  return Boolean(status && status.configured);
}

function element(tag, properties) {
  return Object.assign(document.createElement(tag), properties);
}

export const AIPanel = {
  mount,
  showStatus,
  showStatusAfterSave,
  showAttempt,
  undo,
  review,
  toggle,
};
