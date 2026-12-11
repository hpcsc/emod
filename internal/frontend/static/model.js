import { bus } from './bus.js';

function rebuildNodeIndex(store) {
  store.nodeById = new Map(store.nodes.map(function(n) { return [n.id, n]; }));
}

function generateNodeId(prefix, store) {
  let id;
  do {
    id = "_" + prefix + "_" + Date.now() + "_" + Math.random().toString(36).substr(2, 4);
  } while (store.nodeById.has(id));
  return id;
}

function generateLabel(prefix, existing) {
  return existing.length === 0 ? "new-" + prefix : "new-" + prefix + "-" + (existing.length + 1);
}

function setModelData(store, data) {
  loadModel(store, data, {}, {});
}

// Ids number each kind in document order, so an edit ahead of a node renumbers
// it: what the user arranged follows each node by what the source calls it.
function setModelDataInPlace(store, data) {
  const outgoing = nodeIdentities(store.nodes);
  const offsets = keyByIdentity(store.nodes, outgoing, store.nodeOffsets);
  const hidden = keyByIdentity(store.nodes, outgoing, store.hiddenNodes);
  const nodes = data.nodes || [];
  const incoming = nodeIdentities(nodes);

  loadModel(store, data, keyByNodeId(nodes, incoming, offsets), keyByNodeId(nodes, incoming, hidden));
}

function loadModel(store, data, nodeOffsets, hiddenNodes) {
  store.modelName = data.model_name || "";
  store.nodes = data.nodes || [];
  store.edges = data.edges || [];
  store.layoutPositions = {};
  store.nodeOffsets = nodeOffsets;
  store.hiddenNodes = hiddenNodes;
  store.arrowData = [];
  rebuildNodeIndex(store);

  bus.emit('model:updated', { store });
  bus.emit('data:changed', { store });
}

function matchNodeIds(outgoing, incoming) {
  const before = nodeIdentities(outgoing);
  const after = nodeIdentities(incoming);
  const idByIdentity = new Map(incoming.map(function(n) { return [after.get(n.id), n.id]; }));
  const ids = new Map();
  outgoing.forEach(function(n) {
    const id = idByIdentity.get(before.get(n.id));
    if (id) ids.set(n.id, id);
  });
  return ids;
}

function keyByIdentity(nodes, identities, valuesByNodeId) {
  const values = new Map();
  nodes.forEach(function(n) {
    if (Object.prototype.hasOwnProperty.call(valuesByNodeId, n.id)) {
      values.set(identities.get(n.id), valuesByNodeId[n.id]);
    }
  });
  return values;
}

function keyByNodeId(nodes, identities, valuesByIdentity) {
  const values = {};
  nodes.forEach(function(n) {
    const identity = identities.get(n.id);
    if (valuesByIdentity.has(identity)) {
      values[n.id] = valuesByIdentity.get(identity);
    }
  });
  return values;
}

function nodeIdentities(nodes) {
  const byId = new Map(nodes.map(function(n) { return [n.id, n]; }));
  const identities = new Map();
  const alike = new Map();

  function identityOf(node) {
    if (identities.has(node.id)) return identities.get(node.id);
    identities.set(node.id, "");
    const parent = byId.get(node.parentId);
    const named = (parent ? identityOf(parent) : "") + "\n" + node.type + "\t" + node.label;
    const count = (alike.get(named) || 0) + 1;
    alike.set(named, count);
    const identity = named + "\t" + count;
    identities.set(node.id, identity);
    return identity;
  }

  nodes.forEach(identityOf);
  return identities;
}

function moveSlice(nodes, sliceId, targetPos) {
  var sliceNode = null;
  for (var i = 0; i < nodes.length; i++) {
    if (nodes[i].id === sliceId) { sliceNode = nodes[i]; break; }
  }
  if (!sliceNode || sliceNode.type !== "slice") return false;

  var aggId = sliceNode.parentId;
  var sliceIndices = [];
  for (var j = 0; j < nodes.length; j++) {
    if (nodes[j].parentId === aggId && nodes[j].type === "slice") {
      sliceIndices.push(j);
    }
  }

  var currentPos = -1;
  for (var k = 0; k < sliceIndices.length; k++) {
    if (nodes[sliceIndices[k]].id === sliceId) { currentPos = k; break; }
  }
  if (currentPos === -1) return false;
  if (targetPos < 0) targetPos = 0;
  if (targetPos >= sliceIndices.length) targetPos = sliceIndices.length - 1;
  if (targetPos === currentPos) return false;

  if (currentPos < targetPos) {
    for (var p = currentPos; p < targetPos; p++) {
      var a = sliceIndices[p];
      var b = sliceIndices[p + 1];
      var temp = nodes[a];
      nodes[a] = nodes[b];
      nodes[b] = temp;
    }
  } else {
    for (var p = currentPos; p > targetPos; p--) {
      var a = sliceIndices[p];
      var b = sliceIndices[p - 1];
      var temp = nodes[a];
      nodes[a] = nodes[b];
      nodes[b] = temp;
    }
  }
  return true;
}

function readDiagramJson(source) {
  try {
    const parsed = JSON.parse(source);
    return parsed && (Array.isArray(parsed.nodes) || parsed.model) ? parsed : null;
  } catch (e) {
    return null;
  }
}

function moveToSlice(nodes, nodeId, sliceId) {
  const node = nodes.find(function(n) { return n.id === nodeId; });
  if (!node) return [];
  const fromSlice = node.parentId;
  const nested = nestedEventNames(nodes, fromSlice);
  const refused = (node.type === "shows" && nodes.some(function(n) { return n.type === "shows" && n.parentId === sliceId && n.label === node.label; })) ||
    (node.type === "event" && nested[node.label]) ||
    isCopy(node);
  if (refused) return [];

  const moving = [node];
  if (node.type === "translation" && node.event && node.event.name) {
    nodes.forEach(function(n) {
      if (n.type === "event" && n.parentId === fromSlice && n.label === node.event.name) moving.push(n);
    });
  }
  moving.forEach(function(n) { n.parentId = sliceId; });
  return moving.map(function(n) { return n.id; });
}

function nestedEventNames(nodes, sliceId) {
  const names = {};
  nodes.forEach(function(n) {
    if (n.type === "translation" && n.parentId === sliceId && n.event && n.event.name) {
      names[n.event.name] = true;
    }
  });
  return names;
}

function sendParse(store, source, statusEl, filename) {
  if (!source || !source.trim()) {
    if (statusEl) {
      statusEl.textContent = "✗ Paste some .emod content first";
      statusEl.className = "status error";
    }
    return Promise.reject(new Error("no source"));
  }
  if (statusEl) {
    statusEl.textContent = "⏳ Parsing...";
    statusEl.className = "";
  }

  const diagramJson = readDiagramJson(source);
  if (diagramJson) {
    return Promise.resolve({ diagnostics: diagramJson.diagnostics || [], diagram: diagramJson });
  }

  // Raw .emod source. Reached through a dynamic import so this module can be
  // loaded without the platform — a static import here would make every
  // consumer of model.js pull the host implementation in too. It defers no
  // work in the app itself: viewer.js imports the platform statically.
  return import('./platform.js').then(function(platform) {
    return platform.ready.then(function() {
      return platform.parseEmod(source, filename);
    });
  }).then(function(data) {
    if (data.error) {
      throw new Error(data.error);
    }
    if (!data.diagram || !data.diagram.nodes || !data.diagram.edges) {
      throw new Error('invalid diagram response');
    }
    return data;
  });
}

const COPIED_TYPE = { event_copy: "event", view_copy: "view", command_copy: "command" };

// The exporter decides which slices hold a copy, so the viewer never moves,
// connects or edits one: each of those is an edit of what it copies.
function isCopy(node) {
  return Boolean(node) && Object.hasOwn(COPIED_TYPE, node.type);
}

function copiedType(copy) {
  return COPIED_TYPE[copy.type];
}

// The slice that declares the element a copy stands for, or null once the
// diagram no longer holds that element.
function sliceDeclaring(store, copy) {
  const original = store.nodeById.get(copy.copy_of);
  return (original && store.nodeById.get(original.parentId)) || null;
}

function originalAndCopies(store, nodeId) {
  const node = store.nodeById.get(nodeId);
  if (!node) return [];
  const originalId = isCopy(node) ? node.copy_of : node.id;
  const ids = store.nodeById.has(originalId) ? [originalId] : [];
  store.nodeById.forEach(function(n) {
    if (isCopy(n) && n.copy_of === originalId) ids.push(n.id);
  });
  return ids;
}

function appearancesOf(store, screen) {
  const sliceOrder = new Map();
  store.nodes.forEach(function(n, i) {
    if (n.type === "slice") sliceOrder.set(n.id, i);
  });
  return store.nodes
    .filter(function(n) { return n.type === "shows" && n.label === screen; })
    .sort(function(a, b) { return sliceOrder.get(a.parentId) - sliceOrder.get(b.parentId); });
}

// Callers pass the kinds of internal/query, so each name must stay as that package spells it.
const NODE_TYPE_KINDS = ["command", "event", "view", "automation", "translation"];

function nodeNamed(store, kind, name) {
  const drawn = function(n) { return drawnIdOf(store, n.id) !== null; };
  if (kind === "screen") return appearancesOf(store, name).find(drawn) || null;
  if (NODE_TYPE_KINDS.indexOf(kind) === -1) return null;
  return store.nodes.find(function(n) { return n.type === kind && n.label === name && drawn(n); }) || null;
}

function drawnIdOf(store, nodeId) {
  return originalAndCopies(store, nodeId).find(function(id) { return Boolean(store.layoutPositions[id]); }) || null;
}

function addEdge(store, source, target, type) {
  store.edges.push({ source: source, target: target, type: type });
}

function removeEdge(store, source, target) {
  var found = -1;
  for (var i = 0; i < store.edges.length; i++) {
    var e = store.edges[i];
    if (e.source === source && e.target === target) {
      found = i;
      break;
    }
  }
  if (found !== -1) {
    store.edges.splice(found, 1);
  }
}

// The direction each edge type runs in, keyed source>target. These must match
// the directions the exporter writes, because that is what the importer reads
// back: a subscription runs event to view, so an arrow drawn view to event is
// not a subscription and would be dropped on export.
var EDGE_TYPE_BY_ENDS = {
  "command>event": "flow",
  "shows>command": "shows_command",
  "event>view": "subscription",
  "event>automation": "automation_trigger",
  "automation>command": "automation_command",
  "view>translation": "reads",
  "view>shows": "reads",
  "view>automation": "reads",
  "translation>command": "translation_command",
};

function autoDetectEdgeType(store, sourceId, targetId) {
  var src = store.nodeById.get(sourceId);
  var tgt = store.nodeById.get(targetId);
  if (!src || !tgt) return "flow";

  return EDGE_TYPE_BY_ENDS[src.type + ">" + tgt.type] || "flow";
}

export const Model = {
  rebuildNodeIndex,
  generateNodeId,
  generateLabel,
  setModelData,
  setModelDataInPlace,
  matchNodeIds,
  sendParse,
  readDiagramJson,
  moveSlice,
  moveToSlice,
  isCopy,
  copiedType,
  sliceDeclaring,
  originalAndCopies,
  appearancesOf,
  nodeNamed,
  drawnIdOf,
  addEdge,
  removeEdge,
  autoDetectEdgeType,
};
