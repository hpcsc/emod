import { AIChat } from './ai-chat.js';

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
  const notice = element('p', { className: 'ai-panel-notice' });
  header.appendChild(notice);
  panel.appendChild(header);
  const whereModelSourceGoes = element('p', { className: 'ai-panel-model-source' });
  panel.appendChild(whereModelSourceGoes);
  AIChat.mount(panel, store, function(request) {
    return editAfterStatus(service, request);
  });
  row.appendChild(panel);

  mounted = { row: row, panel: panel, providerModelHost: providerModelHost, notice: notice, whereModelSourceGoes: whereModelSourceGoes, status: null, callSent: false };
}

function editAfterStatus(service, request) {
  return service.status().then(function(status) {
    showStatus(status);
    if (!configured(status)) {
      return { error: status.error || 'AI is not configured, so the instruction was not sent.' };
    }
    mounted.callSent = true;
    showWhereModelSourceGoes(status);

    return service.edit(request);
  });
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
  toggle,
};
