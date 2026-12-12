import { PROSE_KINDS, DRAG_THRESHOLD } from './config.js';
import { Severity } from './severity.js';
import { Renderer } from './renderer.js';
import { Layout } from './layout.js';
import { Model } from './model.js';
import { bus } from './bus.js';
import { CtxActions } from './ctx-actions.js';

// ─── Tooltip ─────────────────────────────────────────────────
// A comment reaches the viewer as the source spells it, hash and all, because
// the same text has to go back into the file on a save.
function buildCommentLines(node) {
  return (node.comments || []).map(function(comment) {
    return String(comment.text || '').replace(/^#[ ]?/, '');
  });
}

function buildHeadingHtml(node) {
  return '<div class="tt-header">' + Renderer.esc(node.label) + '</div>';
}

function buildDescriptionHtml(node) {
  if (!node.description) return '';
  return '<div class="tt-description">' + Renderer.esc(node.description) + '</div>';
}

function buildCommentsHtml(node) {
  return buildCommentLines(node).map(function(line) {
    return '<div class="tt-comment">' + Renderer.esc(line) + '</div>';
  }).join('');
}

function buildFieldsHtml(node) {
  const fields = node.fields || [];
  if (fields.length === 0) return '';

  let html = '<table><thead><tr><th>Field</th><th>Type</th><th></th></tr></thead><tbody>';
  fields.forEach(function(f) {
    const mod = f.modifier ? '<span class="tf-modifier">(' + Renderer.esc(f.modifier) + ')</span>' : '';
    html += '<tr><td class="tf-name">' + Renderer.esc(f.name) + '</td><td class="tf-type">' + Renderer.esc(f.type) + '</td><td>' + mod + '</td></tr>';
  });
  return html + '</tbody></table>';
}

const proseBuilders = {
  description: buildDescriptionHtml,
  comments: buildCommentsHtml,
};

function buildProseHtml(node) {
  return PROSE_KINDS.map(function(kind) { return proseBuilders[kind](node); }).join('');
}

function buildBodyHtml(node, marker) {
  if (!marker) return buildProseHtml(node) + buildFieldsHtml(node);
  const build = proseBuilders[marker];
  return build ? build(node) : '';
}

function showTooltip(store, html, evt) {
  const el = store.dom.tooltip;
  if (!el) return;

  el.innerHTML = html;
  el.style.display = "block";
  positionTooltip(store, evt.clientX, evt.clientY);
}

function hideTooltip(store) {
  const el = store.dom.tooltip;
  if (el) el.style.display = "none";
}

function hoveredNode(store, target) {
  const nodeId = target.dataset.nodeId;
  const node = nodeId ? store.nodeById.get(nodeId) : null;
  if (!node || node === fieldEditorNode(store)) return null;
  return node;
}

function tooltipHtmlFor(store, target) {
  const node = hoveredNode(store, target);
  if (!node) return "";
  if (Model.isCopy(node)) return buildCopyHtml(store, node);

  const body = buildBodyHtml(node, target.dataset.marker);
  return body ? buildHeadingHtml(node) + body : "";
}

function buildCopyHtml(store, copy) {
  const copiedType = Model.copiedType(copy);
  const slice = Model.sliceDeclaring(store, copy);
  if (!slice) {
    const article = copiedType === "event" ? "an " : "a ";
    return buildHeadingHtml(copy) + '<div class="tt-copy">A copy of ' + article + copiedType + ' the diagram no longer holds</div>';
  }
  return buildHeadingHtml(copy) +
    '<div class="tt-copy">A copy of the ' + copiedType + ' in ' + Renderer.esc(slice.label) + '. Click to show that ' + copiedType + '.</div>' +
    buildBodyHtml(store.nodeById.get(copy.copy_of));
}

function markOriginalOf(store, node) {
  store.dom.svg.querySelectorAll(".copy-original").forEach(function(el) {
    el.classList.remove("copy-original");
  });
  if (!Model.isCopy(node)) return;
  const original = store.dom.svg.querySelector('.diagram-node[data-node-id="' + node.copy_of + '"]');
  if (original) original.classList.add("copy-original");
}

function dimArrowsNotTouching(store, nodeId) {
  const svgEl = store.dom.svg;
  svgEl.querySelectorAll(".full-strength").forEach(function(el) {
    el.classList.remove("full-strength");
  });
  if (!nodeId || !store.nodeById.has(nodeId)) {
    svgEl.classList.remove("dims-arrows");
    return;
  }
  arrowsTouching(store, nodeId).forEach(function(arrow) {
    svgEl.querySelectorAll('[data-edge-id="' + arrow.getAttribute("data-edge-id") + '"]').forEach(function(el) {
      el.classList.add("full-strength");
    });
  });
  svgEl.classList.add("dims-arrows");
}

function arrowsTouching(store, nodeId) {
  const svgEl = store.dom.svg;
  const arrows = [];
  Model.originalAndCopies(store, nodeId).forEach(function(id) {
    svgEl.querySelectorAll('.arrow[data-source="' + id + '"], .arrow[data-target="' + id + '"]').forEach(function(arrow) {
      arrows.push(arrow);
    });
  });
  return arrows;
}

function highlightSelection(store, node) {
  const ids = Model.originalAndCopies(store, node.id);
  if (node.type === "shows") {
    Model.appearancesOf(store, node.label).forEach(function(appearance) { ids.push(appearance.id); });
  }
  arrowsTouching(store, node.id).forEach(function(arrow) {
    ids.push(arrow.getAttribute("data-source"), arrow.getAttribute("data-target"));
  });
  highlightElements(store, ids);
}

function selectNode(store, nodeId) {
  const node = store.nodeById.get(nodeId);
  const selected = Model.isCopy(node) ? store.nodeById.get(node.copy_of) : node;
  if (!selected || fieldEditorHoldsFocus(store)) return false;
  const editing = fieldEditorNode(store);
  if (!editing || editing.id !== selected.id) hideDetailPanel(store);
  showSelection(store, selected);
  return true;
}

function showSelection(store, node) {
  store.interaction.selectedNodeId = node.id;
  highlightSelection(store, node);
  dimArrowsNotTouching(store, node.id);
}

function showOriginalOf(store, copy) {
  if (selectNode(store, copy.id)) bus.emit('node:show', { store, nodeId: copy.copy_of });
}

function updateTooltipFor(store, target, evt) {
  const html = tooltipHtmlFor(store, target);
  if (!html) {
    hideTooltip(store);
    return;
  }
  showTooltip(store, html, evt);
}

function positionTooltip(store, cx, cy) {
  const el = store.dom.tooltip;
  if (!el || el.style.display === "none") return;
  const rect = el.getBoundingClientRect();
  let x = cx + 14;
  let y = cy + 14;
  if (x + rect.width > window.innerWidth - 8) {
    x = cx - rect.width - 14;
  }
  if (y + rect.height > window.innerHeight - 8) {
    y = cy - rect.height - 14;
  }
  el.style.left = Math.max(4, x) + "px";
  el.style.top = Math.max(4, y) + "px";
}

// A marker sits inside the block it documents, so it is matched first: closest()
// walks up from the pointer and stops at whichever comes nearer. A slice's
// marker has no block around it at all and is only reachable this way.
const HOVER_TARGETS = "[data-marker], .diagram-node";

// ─── Visibility panel ───────────────────────────────────────────
const VISIBILITY_TYPES = { context: true, aggregate: true, slice: true };

function buildVisibilityTree(nodes) {
  const childrenOf = {};
  nodes.forEach(function(n) {
    if (!VISIBILITY_TYPES[n.type] || !n.parentId) return;
    (childrenOf[n.parentId] = childrenOf[n.parentId] || []).push(n);
  });

  const rows = [];
  const descendantsOf = {};
  const parentOf = {};

  function walk(node, depth) {
    rows.push({ node: node, depth: depth });
    const ids = [];
    (childrenOf[node.id] || []).forEach(function(child) {
      parentOf[child.id] = node.id;
      walk(child, depth + 1);
      ids.push(child.id);
      Array.prototype.push.apply(ids, descendantsOf[child.id]);
    });
    descendantsOf[node.id] = ids;
  }

  nodes.forEach(function(n) { if (n.type === "context") walk(n, 0); });

  function ancestorsOf(id) {
    const ids = [];
    let cur = parentOf[id];
    while (cur) {
      ids.push(cur);
      cur = parentOf[cur];
    }
    return ids;
  }

  return { rows: rows, descendantsOf: descendantsOf, ancestorsOf: ancestorsOf };
}

function updateVisibilityTree(store) {
  const treeEl = store.dom.visibilityTree;
  if (!treeEl) return;
  const tree = buildVisibilityTree(store.nodes);
  if (tree.rows.length === 0) {
    treeEl.innerHTML = '<div class="visibility-item" style="color:#999">No contexts</div>';
    return;
  }

  let html = '';
  tree.rows.forEach(function(row) {
    const id = row.node.id;
    html += '<div class="visibility-item vis-' + row.node.type + '" data-node-id="' + id + '"';
    html += ' style="padding-left:' + (12 + row.depth * 16) + 'px">';
    html += '<input type="checkbox" id="vis-cb-' + id + '"' + (store.hiddenNodes[id] ? '' : ' checked') + '>';
    html += '<label for="vis-cb-' + id + '">' + Renderer.esc(row.node.label) + '</label>';
    html += '</div>';
  });
  treeEl.innerHTML = html;

  treeEl.querySelectorAll('.visibility-item input[type="checkbox"]').forEach(function(cb) {
    const id = cb.closest('.visibility-item').getAttribute('data-node-id');
    const descendants = tree.descendantsOf[id] || [];
    const hiddenDescendants = descendants.filter(function(d) { return store.hiddenNodes[d]; });

    // A property, not an attribute — checked already covers "all visible", so
    // this is the only way to show a context whose slices are partly hidden.
    cb.indeterminate = !store.hiddenNodes[id] && hiddenDescendants.length > 0;

    cb.addEventListener('change', function() {
      if (this.checked) {
        [id].concat(descendants, tree.ancestorsOf(id)).forEach(function(n) {
          delete store.hiddenNodes[n];
        });
      } else {
        [id].concat(descendants).forEach(function(n) { store.hiddenNodes[n] = true; });
      }
      bus.emit('data:changed', { store });
      updateVisibilityTree(store);
    });
  });
}

function toggleVisibilityPanel(store, show) {
  const panelEl = store.dom.visibilityPanel;
  const toggleEl = store.dom.visibilityToggle;
  if (show === undefined) {
    panelEl.classList.toggle("hidden");
  } else if (show) {
    panelEl.classList.remove("hidden");
  } else {
    panelEl.classList.add("hidden");
  }
  const isHidden = panelEl.classList.contains("hidden");
  toggleEl.classList.toggle("active", !isHidden);
  if (!isHidden) updateVisibilityTree(store);
}

// ─── Diagnostics panel ──────────────────────────────────────────
function updateDiagnosticsPanel(store, diagnostics, options) {
  const badgeEl = store.dom.diagnosticsBadge;
  const panelEl = store.dom.diagnosticsPanel;
  const listEl = store.dom.diagnosticsList;
  if (!badgeEl || !panelEl || !listEl) return;

  if (!options || options.reopen !== false) {
    store.interaction.diagnosticsClosed = false;
  }

  const parsed = diagnostics || [];
  const added = store.addedDiagnostics;
  const listed = parsed.concat(added);
  if (listed.length === 0) {
    badgeEl.style.display = "none";
    badgeEl.textContent = "";
    panelEl.classList.add("hidden");
    listEl.innerHTML = "";
    return;
  }

  // An explicit value, not "", because the stylesheet's own rule for the badge
  // is display:none — clearing the inline style just falls back to that and
  // the badge stays invisible.
  badgeEl.style.display = "inline-block";
  badgeEl.textContent = Severity.buildCountText(listed);
  badgeEl.dataset.severity = Severity.mostSevere(listed);

  listEl.innerHTML =
    parsed.map(function(d, idx) { return buildDiagnosticRowHtml(d, "data-diagnostics-idx", idx); }).join("") +
    added.map(function(d, idx) { return buildDiagnosticRowHtml(d, "data-added-diagnostics-idx", idx); }).join("");

  if (!store.interaction.diagnosticsClosed) {
    panelEl.classList.remove("hidden");
  }
  badgeEl.classList.toggle("active", !panelEl.classList.contains("hidden"));
}

function setAddedDiagnostics(store, diagnostics, options) {
  store.addedDiagnostics = diagnostics;
  updateDiagnosticsPanel(store, store.diagnostics, options);
}

function buildDiagnosticRowHtml(diagnostic, indexAttribute, idx) {
  const sev = Severity.of(diagnostic);
  let html = '<div class="diag-item" ' + indexAttribute + '="' + idx + '">';
  html += '<span class="diag-severity ' + sev + '">' + Renderer.esc(sev) + '</span>';
  html += '<span class="diag-location">' + Renderer.esc(buildLocationText(diagnostic)) + '</span>';
  if (diagnostic.label) {
    html += '<span class="diag-label">' + Renderer.esc(diagnostic.label) + '</span>';
  }
  html += '<span class="diag-message">';
  if (diagnostic.rule_name) {
    html += '<span class="diag-rule">[' + Renderer.esc(diagnostic.rule_name) + ']</span> ';
  }
  html += Renderer.esc(diagnostic.message) + '</span>';
  if (diagnostic.detail) {
    html += '<span class="diag-detail">' + Renderer.esc(diagnostic.detail) + '</span>';
  }
  return html + '</div>';
}

function diagnosticOfRow(store, item) {
  const added = item.hasAttribute('data-added-diagnostics-idx');
  const list = added ? store.addedDiagnostics : store.diagnostics;
  const idx = parseInt(item.getAttribute(added ? 'data-added-diagnostics-idx' : 'data-diagnostics-idx'));
  if (isNaN(idx) || !list || idx >= list.length) return null;
  return list[idx];
}

function buildLocationText(diagnostic) {
  if (!diagnostic.line) {
    return diagnostic.file ? diagnostic.file + " (whole file)" : "whole file";
  }
  const lineText = (diagnostic.file || "?") + ":" + diagnostic.line;
  return diagnostic.column ? lineText + ":" + diagnostic.column : lineText;
}

function handleDiagnosticClick(store, evt) {
  const item = evt.target.closest('.diag-item');
  if (!item) return;

  // Reset not-rendered on all items
  store.dom.diagnosticsList.querySelectorAll('.diag-item.not-rendered').forEach(function(el) {
    el.classList.remove('not-rendered');
  });

  const d = diagnosticOfRow(store, item);
  if (!d) return;

  bus.emit('diagnostic:clicked', { store, diagnostic: d });
  const file = d.file;
  const line = d.line;

  // Can't match without a specific file and line
  if (!file || !line) {
    item.classList.add('not-rendered');
    return;
  }

  if (store.diagramStale) {
    clearHighlightsUnlessSelected(store);
    item.classList.add('not-rendered');
    return;
  }

  const addedRow = item.hasAttribute('data-added-diagnostics-idx');
  const matchingIds = [];
  for (var i = 0; i < store.nodes.length; i++) {
    var node = store.nodes[i];
    if (node.position && (addedRow || node.position.filename === file) && node.position.line === line) {
      matchingIds.push(node.id);
    }
  }

  if (matchingIds.length > 0) {
    if (store.interaction.selectedNodeId) hideDetailPanel(store);
    highlightElements(store, matchingIds);
  } else {
    item.classList.add('not-rendered');
  }
}

function initDiagnosticsDelegation(store) {
  const listEl = store.dom.diagnosticsList;
  if (!listEl) return;
  listEl.addEventListener('click', function(evt) {
    handleDiagnosticClick(store, evt);
  });
}

function toggleDiagnosticsPanel(store) {
  const panelEl = store.dom.diagnosticsPanel;
  const badgeEl = store.dom.diagnosticsBadge;
  if (!panelEl || !badgeEl) return;
  panelEl.classList.toggle("hidden");
  store.interaction.diagnosticsClosed = panelEl.classList.contains("hidden");
  badgeEl.classList.toggle("active", !panelEl.classList.contains("hidden"));
}

function hideDiagnosticsPanel(store) {
  const panelEl = store.dom.diagnosticsPanel;
  const badgeEl = store.dom.diagnosticsBadge;
  if (!panelEl || !badgeEl) return;
  panelEl.classList.add("hidden");
  store.interaction.diagnosticsClosed = true;
  badgeEl.classList.remove("active");
  clearHighlightsUnlessSelected(store);
  // Reset not-rendered markers on all items
  if (store.dom.diagnosticsList) {
    store.dom.diagnosticsList.querySelectorAll('.diag-item.not-rendered').forEach(function(el) {
      el.classList.remove('not-rendered');
    });
  }
}

// ─── Stale diagram ──────────────────────────────────────────────
function showDiagramStale(store, why) {
  store.diagramStale = true;
  if (store.dom.staleNotice) {
    store.dom.staleNotice.textContent = "Diagram out of date — " + why;
    store.dom.staleNotice.classList.remove("hidden");
  }
  store.dom.svg.classList.add("stale");
}

function hideDiagramStale(store) {
  store.diagramStale = false;
  if (store.dom.staleNotice) store.dom.staleNotice.classList.add("hidden");
  store.dom.svg.classList.remove("stale");
}

// ─── Conflict ───────────────────────────────────────────────────
function showConflict(store, reason) {
  store.conflict = true;
  if (!store.dom.conflictNotice) return;
  store.dom.conflictMessage.textContent = reason
    ? "The diagram edits could not be applied — " + reason
    : "The diagram and the source panel disagree — each has edits the other does not show";
  store.dom.conflictMessage.title = store.dom.conflictMessage.textContent;
  store.dom.conflictNotice.classList.remove("hidden");
}

function hideConflict(store) {
  store.conflict = false;
  if (store.dom.conflictNotice) store.dom.conflictNotice.classList.add("hidden");
}

// ─── Stats ──────────────────────────────────────────────────────
function updateStats(store, dims) {
  if (store.dom.statNodes) store.dom.statNodes.textContent = store.nodes.length;
  if (store.dom.statEdges) store.dom.statEdges.textContent = store.edges.length;
  if (store.dom.statCanvas && dims) store.dom.statCanvas.textContent = dims.width + " × " + dims.height;
  if (store.dom.statFile && store.dom.statFilePath) {
    const path = store.currentFile ? store.currentFile.path : "";
    store.dom.statFilePath.textContent = path;
    store.dom.statFile.classList.toggle("hidden", !path);
    store.dom.statFile.title = path;
  }
}

// ─── Detail panel ───────────────────────────────────────────────
function isDeletableNodeType(type) {
  return type === "command" || type === "event" || type === "shows" ||
         type === "view" || type === "automation" || type === "translation";
}

const fieldBlurListeners = new WeakMap();

function showDetailPanel(store, node) {
  const el = store.dom.detailPanel;
  const content = store.dom.dpContent;
  if (!el || !content) return;

  showSelection(store, node);

  const deletable = isDeletableNodeType(node.type);
  let html = '<div class="dp-header">' + Renderer.esc(node.label) + ' <span class="dp-type">(' + node.type + ')</span></div>';
  if (deletable) {
    html += '<button class="dp-delete-btn" title="Delete node">Delete</button>';
  }

  if (node.description) {
    html += '<div class="dp-section">';
    html += '<div class="dp-section-title">Description</div>';
    html += '<div class="dp-description">' + Renderer.esc(node.description) + '</div>';
    html += '</div>';
  }

  const isFieldNode = (node.type === 'command' || node.type === 'event');
  const showFields = isFieldNode || (node.fields && node.fields.length > 0);

  if (showFields) {
    html += '<div class="dp-section">';
    html += '<div class="dp-section-title">Fields</div>';
    const fields = node.fields || [];
    if (isFieldNode) {
      html += '<table><thead><tr><th>Field</th><th>Type</th><th>Modifier</th><th></th></tr></thead><tbody>';
      fields.forEach(function(f, i) {
        html += '<tr>';
        html += '<td><input class="dp-field-input dp-field-name-input" value="' + Renderer.esc(f.name) + '" data-idx="' + i + '" data-field="name"></td>';
        html += '<td><input class="dp-field-input dp-field-type-input" value="' + Renderer.esc(f.type) + '" data-idx="' + i + '" data-field="type"></td>';
        html += '<td><input class="dp-field-input dp-field-modifier-input" value="' + Renderer.esc(f.modifier || '') + '" data-idx="' + i + '" data-field="modifier"></td>';
        html += '<td><button class="dp-field-delete" data-idx="' + i + '" title="Delete field">×</button></td>';
        html += '</tr>';
      });
      if (fields.length === 0) {
        html += '<tr><td colspan="4" style="color:#999;font-style:italic;padding:8px 0;text-align:center;">No fields defined</td></tr>';
      }
      html += '</tbody></table>';
      html += '<button class="dp-add-field">+ Add Field</button>';
    } else {
      html += '<table><thead><tr><th>Field</th><th>Type</th><th></th></tr></thead><tbody>';
      fields.forEach(function(f) {
        const mod = f.modifier ? ' <span class="dp-field-modifier">(' + Renderer.esc(f.modifier) + ')</span>' : '';
        html += '<tr><td class="dp-field-name">' + Renderer.esc(f.name) + '</td><td class="dp-field-type">' + Renderer.esc(f.type) + '</td><td>' + mod + '</td></tr>';
      });
      html += '</tbody></table>';
    }
    html += '</div>';
  }

  if (node.type === 'shows') {
    html += '<div class="dp-section">';
    html += '<div class="dp-section-title">Screen</div>';
    html += '<table><tbody>';
    html += '<tr><th>Reads</th><td>' + Renderer.esc([].concat(node.reads || []).join(', ') || '—') + '</td></tr>';
    html += '<tr><th>Commands</th><td>' + Renderer.esc([].concat(node.command || []).join(', ') || '—') + '</td></tr>';
    html += '<tr><th>Image</th><td>' + Renderer.esc(node.image || '—') + '</td></tr>';
    html += '</tbody></table>';
    html += '</div>';

    html += '<div class="dp-section">';
    html += '<div class="dp-section-title">Shown in</div>';
    html += '<ul class="dp-shown-in">';
    Model.appearancesOf(store, node.label).forEach(function(appearance) {
      const slice = store.nodeById.get(appearance.parentId);
      html += '<li><button class="dp-shown-in-slice" data-appearance-id="' + Renderer.esc(appearance.id) + '">' +
        Renderer.esc(slice ? slice.label : '') + '</button></li>';
    });
    html += '</ul>';
    html += '</div>';
  }

  if (node.type === 'view') {
    if (node.subscribes && node.subscribes.length > 0) {
      html += '<div class="dp-section">';
      html += '<div class="dp-section-title">Subscribes To</div>';
      html += '<div>' + node.subscribes.map(function(s) { return Renderer.esc(s); }).join(', ') + '</div>';
      html += '</div>';
    }
  }

  if (node.type === 'automation') {
    html += '<div class="dp-section">';
    html += '<div class="dp-section-title">Automation</div>';
    html += '<table><tbody>';
    html += '<tr><th>On Event</th><td>' + Renderer.esc(node.on_event || '—') + '</td></tr>';
    html += '<tr><th>Every</th><td>' + Renderer.esc(node.every || '—') + '</td></tr>';
    html += '<tr><th>After</th><td>' + Renderer.esc(node.after || '—') + '</td></tr>';
    html += '<tr><th>Reads</th><td>' + Renderer.esc(node.reads || '—') + '</td></tr>';
    html += '<tr><th>Command</th><td>' + Renderer.esc(node.command || '—') + '</td></tr>';
    html += '<tr><th>Target Context</th><td>' + Renderer.esc(node.target_context || '—') + '</td></tr>';
    html += '</tbody></table>';
    html += '</div>';
  }

  if (node.type === 'translation') {
    html += '<div class="dp-section">';
    html += '<div class="dp-section-title">Translation</div>';
    html += '<table><tbody>';
    html += '<tr><th>External System</th><td>' + Renderer.esc(node.external_system || '—') + '</td></tr>';
    html += '<tr><th>Reads</th><td>' + Renderer.esc(node.reads || '—') + '</td></tr>';
    html += '<tr><th>Command</th><td>' + Renderer.esc(node.command || '—') + '</td></tr>';
    if (node.event) {
      html += '<tr><th>Event</th><td>' + Renderer.esc(node.event.name || '—') + '</td></tr>';
    }
    html += '</tbody></table>';
    html += '</div>';
  }

  if (node.position) {
    html += '<div class="dp-section">';
    html += '<div class="dp-section-title">Source</div>';
    html += '<div class="dp-source">' + Renderer.esc(node.position.filename || '?') + ':' + (node.position.line || '?') + '</div>';
    html += '</div>';
  }

  // Chrome blurs the focused input that the rebuild removes, and that blur
  // must not save a half-typed value.
  const previousBlurListeners = fieldBlurListeners.get(content);
  if (previousBlurListeners) previousBlurListeners.abort();
  const blurListeners = new AbortController();
  fieldBlurListeners.set(content, blurListeners);
  content.innerHTML = html;

  // A field edit is not a diagram edit that redraws: the canvas draws no fields,
  // and a redraw would close this editor.
  if (isFieldNode) {
    content.querySelectorAll('.dp-field-input').forEach(function(input) {
      input.addEventListener('blur', function() {
        const idx = parseInt(this.dataset.idx);
        const field = this.dataset.field;
        const n = store.nodeById.get( store.interaction.selectedNodeId);
        if (!n || !n.fields || !n.fields[idx]) return;
        const row = n.fields[idx];
        if ((row[field] || '') === this.value) return;
        const wasField = Boolean(row.name);
        row[field] = this.value;
        if (wasField || row.name) bus.emit('fields:edited', { store });
      }, { signal: blurListeners.signal });
    });

    content.querySelectorAll('.dp-field-delete').forEach(function(btn) {
      btn.addEventListener('click', function(evt) {
        evt.stopPropagation();
        const idx = parseInt(this.dataset.idx);
        const n = store.nodeById.get( store.interaction.selectedNodeId);
        if (!n || !n.fields) return;
        const removed = n.fields.splice(idx, 1)[0];
        showDetailPanel(store, n);
        if (removed && removed.name) bus.emit('fields:edited', { store });
      });
    });

    const addBtn = content.querySelector('.dp-add-field');
    if (addBtn) {
      addBtn.addEventListener('click', function(evt) {
        evt.stopPropagation();
        const n = store.nodeById.get( store.interaction.selectedNodeId);
        if (!n) return;
        if (!n.fields) n.fields = [];
        n.fields.push({name: '', type: 'string', modifier: ''});
        showDetailPanel(store, n);
        const added = content.querySelector('.dp-field-name-input[data-idx="' + (n.fields.length - 1) + '"]');
        if (added) added.focus();
      });
    }
  }

  content.querySelectorAll('.dp-shown-in-slice').forEach(function(entry) {
    entry.addEventListener('click', function() {
      const appearance = store.nodeById.get(this.dataset.appearanceId);
      showDetailPanel(store, appearance);
      bus.emit('node:show', { store, nodeId: appearance.id });
    });
  });

  const delBtn = content.querySelector('.dp-delete-btn');
  if (delBtn) {
    delBtn.addEventListener('click', function(evt) {
      evt.stopPropagation();
      const nodeId = store.interaction.selectedNodeId;
      if (!nodeId) return;
      const found = store.nodeById.get( nodeId);
      if (found && isDeletableNodeType(found.type)) {
        bus.emit('node:delete', { store, nodeId });
      }
    });
  }

  el.style.display = "block";
  hideTooltip(store);
}

function fieldEditorNode(store) {
  const panel = store.dom.detailPanel;
  if (!panel || panel.style.display !== "block") return null;
  return store.nodeById.get(store.interaction.selectedNodeId) || null;
}

function fieldEditorHoldsFocus(store) {
  const active = document.activeElement;
  return Boolean(fieldEditorNode(store) && active && store.dom.dpContent.contains(active) &&
    (active.tagName === "INPUT" || active.tagName === "SELECT"));
}

function readFieldEditor(store) {
  const node = fieldEditorNode(store);
  if (!node) return null;

  const rows = node.fields || [];
  const active = document.activeElement;
  let focused = null;
  if (active && store.dom.dpContent.contains(active) && active.classList.contains("dp-field-input")) {
    const row = rows[parseInt(active.dataset.idx)];
    const alike = rows.filter(function(r) { return Boolean(r.name) === Boolean(row && row.name); });
    focused = {
      named: Boolean(row && row.name),
      ordinal: alike.indexOf(row),
      field: active.dataset.field,
      value: active.value,
      start: active.selectionStart,
      end: active.selectionEnd,
    };
  }
  return {
    nodeId: node.id,
    unnamed: rows.filter(function(r) { return !r.name; }).map(function(r) { return Object.assign({}, r); }),
    focused: focused,
  };
}

function restoreFieldEditor(store, editor, ids) {
  if (!editor) return;
  const node = store.nodeById.get(ids.get(editor.nodeId));
  if (!node) return;

  const named = (node.fields || []).length;
  if (editor.unnamed.length > 0) {
    node.fields = (node.fields || []).concat(editor.unnamed);
  }
  showDetailPanel(store, node);
  if (!editor.focused) return;
  const idx = editor.focused.named ? editor.focused.ordinal : named + editor.focused.ordinal;
  const input = store.dom.dpContent.querySelector(
    '.dp-field-input[data-idx="' + idx + '"][data-field="' + editor.focused.field + '"]');
  if (!input) return;
  input.value = editor.focused.value;
  input.focus();
  input.setSelectionRange(editor.focused.start, editor.focused.end);
}

function followNodeIds(store, ids) {
  const interaction = store.interaction;
  if (interaction.inlineEdit && !followIds(interaction.inlineEdit, ["nodeId"], ids)) {
    cancelInlineEdit(store);
  }
  const menuKeys = ["targetNodeId", "targetSliceId", "targetAggId", "targetCtxId", "edgeSource", "edgeTarget"];
  if (interaction.ctxMenu && !followIds(interaction.ctxMenu, menuKeys, ids)) {
    hideContextMenu(store);
  }
  if (interaction.selectedEdge && !followIds(interaction.selectedEdge, ["source", "target"], ids)) {
    interaction.selectedEdge = null;
  }
  if (interaction.connect && !followIds(interaction.connect, ["sourceId", "edgeSource", "edgeTarget"], ids)) {
    interaction.connect = null;
  }
}

function followIds(gesture, keys, ids) {
  const named = keys.filter(function(key) { return gesture[key]; });
  if (!named.every(function(key) { return ids.has(gesture[key]); })) return false;
  named.forEach(function(key) { gesture[key] = ids.get(gesture[key]); });
  return true;
}

function showEdgeDetail(store) {
  var edge = store.interaction.selectedEdge;
  if (!edge) return;
  var srcNode = store.nodeById.get(edge.source);
  var tgtNode = store.nodeById.get(edge.target);
  var el = store.dom.detailPanel;
  var content = store.dom.dpContent;
  if (!el || !content) return;

  store.interaction.selectedNodeId = null;
  clearHighlights(store);
  dimArrowsNotTouching(store, null);

  var srcLabel = srcNode ? Renderer.esc(srcNode.label) : edge.source;
  var tgtLabel = tgtNode ? Renderer.esc(tgtNode.label) : edge.target;

  var html = '<div class="dp-header">Arrow: ' + Renderer.esc(edge.type) + ' <span class="dp-type">(edge)</span></div>';
  html += '<table><tbody>';
  html += '<tr><th>Source</th><td>' + srcLabel + '</td></tr>';
  html += '<tr><th>Target</th><td>' + tgtLabel + '</td></tr>';
  html += '<tr><th>Type</th><td>' + Renderer.esc(edge.type) + '</td></tr>';
  html += '</tbody></table>';
  html += '<button class="dp-delete-btn" id="dp-delete-edge" title="Delete arrow">Delete arrow</button>';
  content.innerHTML = html;

  var delBtn = content.querySelector('#dp-delete-edge');
  if (delBtn) {
    delBtn.addEventListener('click', function(evt) {
      evt.stopPropagation();
      var e = store.interaction.selectedEdge;
      if (e) {
        Model.removeEdge(store, e.source, e.target);
        store.interaction.selectedEdge = null;
        hideDetailPanel(store);
        bus.emit('diagram:edited', { store });
      }
    });
  }

  el.style.display = "block";
  hideTooltip(store);
}

function hideDetailPanel(store) {
  const el = store.dom.detailPanel;
  if (el) el.style.display = "none";
  store.interaction.selectedNodeId = null;
  store.interaction.selectedEdge = null;
  clearHighlights(store);
  dimArrowsNotTouching(store, null);
}

// ─── Added marks ───────────────────────────────────────────────
function setAddedMarks(store, marks) {
  store.addedMarks = marks;
  drawAddedMarks(store);
}

function drawAddedMarks(store) {
  const svg = store.dom.svg;
  if (!svg.querySelector("#viewport-group")) return;
  svg.querySelectorAll(".added-marks").forEach(function(el) { el.remove(); });

  const layer = Renderer.buildAddedMarks(store);
  if (!layer.hasChildNodes()) return;
  svg.appendChild(layer);
  applyViewportToAddedMarks(store);
}

function applyViewportToAddedMarks(store) {
  const svg = store.dom.svg;
  const layer = svg.querySelector(".added-marks");
  const transform = layer && svg.querySelector("#viewport-group").getAttribute("transform");
  if (transform) layer.setAttribute("transform", transform);
}

// ─── Highlighting ──────────────────────────────────────────────
function clearHighlights(store) {
  store.interaction.highlighted = {};
  const svgEl = store.dom.svg;
  svgEl.querySelectorAll(".hl").forEach(function(el) {
    el.classList.remove("hl");
  });
  svgEl.classList.remove("has-highlights");
}

function addHighlight(store, nodeId) {
  store.interaction.highlighted[nodeId] = true;
  const el = store.dom.svg.querySelector('[data-node-id="' + nodeId + '"]');
  if (el) el.classList.add("hl");
  store.dom.svg.classList.add("has-highlights");
}

function clearHighlightsUnlessSelected(store) {
  if (!store.interaction.selectedNodeId) clearHighlights(store);
}

function highlightElements(store, ids) {
  clearHighlights(store);
  ids.forEach(function(id) { addHighlight(store, id); });
}

// ─── Inline rename ─────────────────────────────────────────────
function startInlineEdit(store, nodeId) {
  const node = store.nodeById.get( nodeId);
  if (!node) return;

  cancelInlineEdit(store);

  hideDetailPanel(store);
  clearHighlights(store);

  const svgEl = store.dom.svg;
  let el = null;
  const nType = node.type;
  if (nType === "command" || nType === "event" || nType === "shows" ||
      nType === "view" || nType === "automation" || nType === "translation") {
    el = svgEl.querySelector('[data-node-id="' + nodeId + '"]');
  } else if (nType === "context") {
    el = svgEl.querySelector('.ctx-label[data-ctx-id="' + nodeId + '"]');
  } else if (nType === "aggregate") {
    el = svgEl.querySelector('.agg-label[data-agg-id="' + nodeId + '"]');
  } else if (nType === "slice") {
    el = svgEl.querySelector('.slice-header[data-slice-id="' + nodeId + '"]');
  }
  if (!el) return;

  const rect = el.getBoundingClientRect();

  const input = document.createElement("input");
  input.type = "text";
  input.value = node.label;
  input.style.position = "fixed";
  input.style.zIndex = "999";
  input.style.border = "2px solid #3498db";
  input.style.borderRadius = "4px";
  input.style.outline = "none";
  input.style.background = "#fff";
  input.style.fontFamily = "sans-serif";
  input.style.fontSize = "13px";
  input.style.padding = "2px 6px";
  input.style.boxSizing = "border-box";
  input.style.left = Math.max(4, rect.left - 4) + "px";
  input.style.top = Math.max(4, rect.top - 4) + "px";
  input.style.width = Math.max(rect.width + 8, 60) + "px";

  const isBlock = (nType === "command" || nType === "event" || nType === "shows" ||
                   nType === "view" || nType === "automation" || nType === "translation");
  if (isBlock) {
    const bw = Math.max(rect.width * 0.8, 80);
    input.style.left = Math.max(4, rect.left + (rect.width - bw) / 2) + "px";
    input.style.top = Math.max(4, rect.top + (rect.height - 28) / 2) + "px";
    input.style.width = bw + "px";
  }
  input.style.height = "28px";

  store.interaction.inlineEdit = {
    nodeId: nodeId,
    originalLabel: node.label,
    inputEl: input,
  };

  input.addEventListener("keydown", function(evt) {
    if (evt.key === "Enter") {
      evt.preventDefault();
      if (!store.interaction.inlineEdit) return;
      const renamed = commitInlineEdit(store, input);
      bus.emit(renamed ? 'diagram:edited' : 'data:changed', { store });
    } else if (evt.key === "Escape") {
      evt.preventDefault();
      cancelInlineEdit(store);
    }
  });

  input.addEventListener("blur", function() {
    const edit = store.interaction.inlineEdit;
    if (!edit) return;
    setTimeout(function() {
      if (store.interaction.inlineEdit !== edit) return;
      const renamed = commitInlineEdit(store, input);
      bus.emit(renamed ? 'diagram:edited' : 'data:changed', { store });
    }, 0);
  });

  document.body.appendChild(input);
  input.focus();
  input.select();
}

function commitInlineEdit(store, input) {
  const newLabel = input.value.trim() || store.interaction.inlineEdit.originalLabel;
  const n = store.nodeById.get(store.interaction.inlineEdit.nodeId);
  const renamed = Boolean(n) && newLabel !== n.label;
  if (renamed) {
    n.label = newLabel;
  }
  document.body.removeChild(input);
  store.interaction.inlineEdit = null;
  return renamed;
}

function cancelInlineEdit(store) {
  if (!store.interaction.inlineEdit) return;
  document.body.removeChild(store.interaction.inlineEdit.inputEl);
  store.interaction.inlineEdit = null;
}

// ─── Context menu ──────────────────────────────────────────────
// target names what the menu was opened over: one of { nodeId }, { aggOrCtxId }
// or { sliceId }. Each kind gets its own items and records its own id, which is
// what the action then applies to.
function showContextMenu(store, x, y, target) {
  const el = store.dom.ctxMenu;
  if (!el) return;
  if (target.nodeId) {
    store.interaction.ctxMenu = { targetNodeId: target.nodeId };
    el.innerHTML = '<div class="ctx-menu-item" data-action="open-field-editor">Open field editor</div>';
  } else if (target.aggOrCtxId) {
    const node = store.nodeById.get(target.aggOrCtxId);
    if (node && node.type === "context") {
      store.interaction.ctxMenu = { targetCtxId: target.aggOrCtxId };
    } else {
      store.interaction.ctxMenu = { targetAggId: target.aggOrCtxId };
    }
    el.innerHTML = '<div class="ctx-menu-item" data-action="add-slice">Add Slice</div>';
    appendAddedItems(el, CtxActions.addedItemsOfMenu(store));
  } else if (target.sliceId) {
    store.interaction.ctxMenu = { targetSliceId: target.sliceId };
    el.innerHTML = [
      '<div class="ctx-menu-item" data-action="add-command">Add Command</div>',
      '<div class="ctx-menu-item" data-action="add-event">Add Event</div>',
      '<div class="ctx-menu-item" data-action="add-flow">Add Flow</div>',
      '<div class="ctx-menu-divider"></div>',
      '<div class="ctx-menu-item" data-action="move-slice-left">Move Left</div>',
      '<div class="ctx-menu-item" data-action="move-slice-right">Move Right</div>',
    ].join('');
  }
  el.style.left = x + "px";
  el.style.top = y + "px";
  el.style.display = "block";
}

function appendAddedItems(el, items) {
  items.forEach(function(item) {
    const row = document.createElement("div");
    row.className = "ctx-menu-item";
    row.setAttribute("data-action", item.action);
    row.textContent = item.label;
    el.appendChild(row);
  });
}

function hideContextMenu(store) {
  const el = store.dom.ctxMenu;
  if (el) el.style.display = "none";
  store.interaction.ctxMenu = null;
}

function firstAggregateIdIn(store, ctxId) {
  const agg = store.nodes.find(function(n) {
    return n.type === "aggregate" && n.parentId === ctxId;
  });
  return agg ? agg.id : null;
}

function ownerIdAt(target, attr) {
  const owner = target.closest("[" + attr + "]");
  return owner ? owner.getAttribute(attr) : null;
}

// Every part of a container's chrome names the container it belongs to — the
// band, the label drawn on it and any mark standing beside that label — so the
// menu is reached by that id. Matching the band classes instead would leave
// whatever is painted over them a patch that answers nothing.
function containerMenuIdAt(store, target) {
  const aggId = ownerIdAt(target, "data-agg-id");
  if (aggId) return aggId;

  const ctxId = ownerIdAt(target, "data-ctx-id");
  if (!ctxId) return null;
  return firstAggregateIdIn(store, ctxId) || ctxId;
}

// ─── SVG event delegation (click, dblclick, contextmenu, tooltip) ─
function initDelegation(store) {
  const svgEl = store.dom.svg;

  // Tooltip delegation
  let hovered = null;

  svgEl.addEventListener("pointerover", function(evt) {
    const target = evt.target.closest(HOVER_TARGETS);
    if (target === hovered) return;
    hovered = target;
    if (target) updateTooltipFor(store, target, evt);
  });

  svgEl.addEventListener("pointerout", function(evt) {
    const target = evt.target.closest(HOVER_TARGETS);
    if (!target) return;
    const arriving = evt.relatedTarget ? evt.relatedTarget.closest(HOVER_TARGETS) : null;
    if (arriving === target) return;
    hovered = null;
    hideTooltip(store);
  });

  svgEl.addEventListener("pointermove", function(evt) {
    if (hovered) positionTooltip(store, evt.clientX, evt.clientY);
  });

  svgEl.addEventListener("pointerover", function(evt) {
    const block = evt.target.closest(".diagram-node");
    const node = block ? store.nodeById.get(block.getAttribute("data-node-id")) : null;
    markOriginalOf(store, node);
    dimArrowsNotTouching(store, node && node.type === "view" ? node.id : store.interaction.selectedNodeId);
  });

  svgEl.addEventListener("pointerleave", function() {
    markOriginalOf(store, null);
    dimArrowsNotTouching(store, store.interaction.selectedNodeId);
  });

  // Arrow handle visibility on hover
  var arrowHovered = null;

  function setArrowHovered(store, edgeId) {
    if (edgeId === arrowHovered) return;
    var svg = store.dom.svg;
    if (arrowHovered) {
      svg.querySelectorAll('[data-edge-id="' + arrowHovered + '"]').forEach(function(el) {
        el.classList.remove("visible", "arrow-hover");
      });
    }
    arrowHovered = edgeId;
    if (edgeId) showArrowHandles(svg, edgeId);
  }

  function showArrowHandles(svg, edgeId) {
    svg.querySelectorAll('.arrow-handle[data-edge-id="' + edgeId + '"]').forEach(function(h) {
      h.classList.add("visible");
    });
    var arrowEl = svg.querySelector('path.arrow[data-edge-id="' + edgeId + '"]');
    if (arrowEl) arrowEl.classList.add("arrow-hover");
  }

  // A redraw replaces the handles of the arrow under the pointer with hidden
  // ones, and no pointerover shows them while the pointer stays on that arrow.
  bus.on('diagram:rendered', function({ store: s }) {
    if (s === store && arrowHovered) showArrowHandles(s.dom.svg, arrowHovered);
  });

  svgEl.addEventListener("pointerover", function(evt) {
    var arrow = evt.target.closest(".arrow-hit");
    if (arrow) {
      setArrowHovered(store, arrow.getAttribute("data-edge-id"));
    } else if (evt.target.closest('.arrow-handle, [data-port]')) {
      // Neither the handles nor the connection port they are drawn over may put
      // the arrow away: a handle is only grabbable while it is showing, and the
      // port covers the last few pixels before the pointer reaches it.
    } else {
      setArrowHovered(store, null);
    }
  });

  let pressedAt = null;

  svgEl.addEventListener("mousedown", function(evt) {
    pressedAt = { x: evt.clientX, y: evt.clientY };
  });

  svgEl.addEventListener("click", function(evt) {
    const press = pressedAt;
    pressedAt = null;
    if (press && Math.hypot(evt.clientX - press.x, evt.clientY - press.y) >= DRAG_THRESHOLD) return;

    let target = evt.target;
    let interactive = false;

    const ctxLabel = target.closest(".ctx-label");
    if (ctxLabel) {
      const ctxId = ctxLabel.getAttribute("data-ctx-id");
      if (ctxId) {
        interactive = true;
        const ids = Layout.getDescendantIds(store.nodes, ctxId);
        if (store.interaction.selectedNodeId) hideDetailPanel(store);
        highlightElements(store, ids);
      }
    }

    if (!interactive) {
      const aggLabel = target.closest(".agg-label");
      if (aggLabel) {
        const aggId = aggLabel.getAttribute("data-agg-id");
        if (aggId) {
          interactive = true;
          const ids = Layout.getDescendantIds(store.nodes, aggId);
          if (store.interaction.selectedNodeId) hideDetailPanel(store);
          highlightElements(store, ids);
        }
      }
    }

    if (!interactive) {
      const arrow = target.closest(".arrow-hit");
      if (arrow) {
        interactive = true;
        const src = arrow.getAttribute("data-source");
        const tgt = arrow.getAttribute("data-target");
        if (src && tgt) {
          if (store.interaction.selectedNodeId) hideDetailPanel(store);
          highlightElements(store, [src, tgt]);
          // Find edge type
          for (let i = 0; i < store.edges.length; i++) {
            const e = store.edges[i];
            if (e.source === src && e.target === tgt) {
              store.interaction.selectedEdge = { source: e.source, target: e.target, type: e.type };
              break;
            }
          }
          showEdgeDetail(store);
        }
      }
    }

    if (!interactive) {
      const block = target.closest(".diagram-node");
      const node = block && store.nodeById.get(block.getAttribute("data-node-id"));
      if (block) {
        interactive = true;
        if (Model.isCopy(node)) {
          showOriginalOf(store, node);
        } else if (node) {
          selectNode(store, node.id);
        }
      }
    }

    if (!interactive && !fieldEditorHoldsFocus(store)) {
      hideDetailPanel(store);
      clearHighlights(store);
    }
  });

  svgEl.addEventListener("dblclick", function(evt) {
    const target = evt.target;

    const block = target.closest(".diagram-node");
    if (block) {
      const nodeId = block.getAttribute("data-node-id");
      if (nodeId) { evt.preventDefault(); startInlineEdit(store, nodeId); return; }
    }

    const ctxLabel = target.closest(".ctx-label");
    if (ctxLabel) {
      const ctxId = ctxLabel.getAttribute("data-ctx-id");
      if (ctxId) { evt.preventDefault(); startInlineEdit(store, ctxId); return; }
    }

    const aggLabel = target.closest(".agg-label");
    if (aggLabel) {
      const aggId = aggLabel.getAttribute("data-agg-id");
      if (aggId) { evt.preventDefault(); startInlineEdit(store, aggId); return; }
    }

    const sliceHeader = target.closest(".slice-header");
    if (sliceHeader) {
      const sliceId = sliceHeader.getAttribute("data-slice-id");
      if (sliceId) { evt.preventDefault(); startInlineEdit(store, sliceId); return; }
    }
  });

  svgEl.addEventListener("contextmenu", function(evt) {
    const target = evt.target;

    // Check for arrow right-click
    const arrow = target.closest(".arrow-hit");
    if (arrow) {
      evt.preventDefault();
      const src = arrow.getAttribute("data-source");
      const tgt = arrow.getAttribute("data-target");
      if (src && tgt) {
        store.interaction.ctxMenu = { edgeSource: src, edgeTarget: tgt };
        const el = store.dom.ctxMenu;
        if (el) {
          el.innerHTML = '<div class="ctx-menu-item" data-action="delete-arrow">Delete arrow</div>';
          el.style.left = evt.clientX + "px";
          el.style.top = evt.clientY + "px";
          el.style.display = "block";
        }
      }
      return;
    }

    const sliceHeader = target.closest(".slice-header");
    if (sliceHeader) {
      const sliceId = sliceHeader.getAttribute("data-slice-id");
      if (sliceId) {
        evt.preventDefault();
        showContextMenu(store, evt.clientX, evt.clientY, { sliceId: sliceId });
        return;
      }
    }

    const sliceArea = target.closest(".slice-area");
    if (sliceArea) {
      const sliceId = sliceArea.getAttribute("data-slice-id");
      if (sliceId) {
        evt.preventDefault();
        showContextMenu(store, evt.clientX, evt.clientY, { sliceId: sliceId });
        return;
      }
    }

    const block = target.closest(".diagram-node");
    if (block) {
      const nodeId = block.getAttribute("data-node-id");
      if (nodeId) {
        evt.preventDefault();
        if (!Model.isCopy(store.nodeById.get(nodeId))) {
          showContextMenu(store, evt.clientX, evt.clientY, { nodeId: nodeId });
        }
      }
      return;
    }

    const containerId = containerMenuIdAt(store, target);
    if (containerId) {
      evt.preventDefault();
      showContextMenu(store, evt.clientX, evt.clientY, { aggOrCtxId: containerId });
    }
  });
}

// ─── Keyboard handler ──────────────────────────────────────────
const TEXT_INPUT_TYPES = ["text", "search", "url", "email", "password", "tel", "number"];

function isTextField(el) {
  return el.tagName === "TEXTAREA" || (el.tagName === "INPUT" && TEXT_INPUT_TYPES.indexOf(el.type) !== -1);
}

function initKeyboard(store) {
  document.addEventListener("keydown", function(evt) {
    if (evt.key === "Escape") {
      if (fieldEditorHoldsFocus(store)) {
        document.activeElement.blur();
        return;
      }
      if (store.interaction.inlineEdit) {
        cancelInlineEdit(store);
      } else if (store.interaction.ctxMenu) {
        hideContextMenu(store);
      } else {
        hideDetailPanel(store);
        clearHighlights(store);
      }
    } else if ((evt.key === "Delete" || evt.key === "Backspace") && !isTextField(evt.target)) {
      if (store.interaction.selectedEdge) {
        evt.preventDefault();
        var edge = store.interaction.selectedEdge;
        Model.removeEdge(store, edge.source, edge.target);
        store.interaction.selectedEdge = null;
        hideDetailPanel(store);
        bus.emit('diagram:edited', { store });
      } else {
        const editing = fieldEditorNode(store);
        if (editing && isDeletableNodeType(editing.type)) {
          evt.preventDefault();
          bus.emit('node:delete', { store, nodeId: editing.id });
        }
      }
    }
  });
}

export const UI = {
  hideTooltip,
  positionTooltip,
  updateVisibilityTree,
  toggleVisibilityPanel,
  updateDiagnosticsPanel,
  setAddedDiagnostics,
  setAddedMarks,
  drawAddedMarks,
  applyViewportToAddedMarks,
  handleDiagnosticClick,
  initDiagnosticsDelegation,
  toggleDiagnosticsPanel,
  hideDiagnosticsPanel,
  showDiagramStale,
  hideDiagramStale,
  showConflict,
  hideConflict,
  updateStats,
  selectNode,
  showDetailPanel,
  readFieldEditor,
  restoreFieldEditor,
  followNodeIds,
  showEdgeDetail,
  hideDetailPanel,
  clearHighlights,
  addHighlight,
  highlightElements,
  startInlineEdit,
  cancelInlineEdit,
  showContextMenu,
  hideContextMenu,
  initDelegation,
  initKeyboard,
  isDeletableNodeType,
};
