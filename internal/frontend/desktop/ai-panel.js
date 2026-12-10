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
`;

let mounted = null;

function mount() {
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
  panel.appendChild(element('h2', { id: 'ai-panel-title', textContent: 'AI' }));
  row.appendChild(panel);

  mounted = { row: row, panel: panel, status: null };
}

function showStatus(status) {
  if (!isMounted()) {
    return;
  }
  mounted.status = status;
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
