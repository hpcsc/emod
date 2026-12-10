import { describe, it, expect, beforeEach } from 'vitest';
import { installSVGGeometry } from './svg-env.js';
import { pathEnds, pointsAlong } from './arrow-geometry.js';

installSVGGeometry();

const { Layout } = await import('../static/layout.js');
const { Renderer } = await import('../static/renderer.js');
const { Model } = await import('../static/model.js');
const { L } = await import('../static/config.js');

function viewReadingThroughCopies() {
  return {
    nodes: [
      { id: 'ctx1', type: 'context', label: 'Payments' },
      { id: 'agg1', type: 'aggregate', label: 'Payment', parentId: 'ctx1' },
      { id: 'sl1', type: 'slice', label: 'Take Payment', parentId: 'agg1' },
      { id: 'shows1', type: 'shows', label: 'Till', parentId: 'sl1' },
      { id: 'cmd1', type: 'command', label: 'TakePayment', parentId: 'sl1' },
      { id: 'evt1', type: 'event', label: 'PaymentTaken', parentId: 'sl1' },
      { id: 'sl2', type: 'slice', label: 'Refund Payment To The Card It Came From', parentId: 'agg1' },
      { id: 'evt2', type: 'event', label: 'PaymentRefunded', parentId: 'sl2' },
      { id: 'sl3', type: 'slice', label: 'Review Payments', parentId: 'agg1' },
      { id: 'view1', type: 'view', label: 'PaymentsView', parentId: 'sl3' },
      { id: 'copy1', type: 'event_copy', label: 'PaymentTaken', parentId: 'sl3', copy_of: 'evt1' },
      { id: 'copy2', type: 'event_copy', label: 'PaymentRefunded', parentId: 'sl3', copy_of: 'evt2' },
    ],
    edges: [
      { source: 'cmd1', target: 'evt1', type: 'flow' },
      { source: 'copy1', target: 'view1', type: 'subscription' },
      { source: 'copy2', target: 'view1', type: 'subscription' },
    ],
  };
}

const fixtureByCopiedType = {
  event: {
    copyType: 'event_copy',
    original: { id: 'evt1', type: 'event', label: 'PaymentTaken' },
    joined: { id: 'view3', type: 'view', label: 'PaymentsView' },
    arrow: { source: 'copy1', target: 'view3', type: 'subscription' },
    sliceLine: 'from Take Payment At The Front Desk Till',
  },
  view: {
    copyType: 'view_copy',
    original: { id: 'view1', type: 'view', label: 'PaymentsView' },
    joined: { id: 'shows3', type: 'shows', label: 'RefundDesk' },
    arrow: { source: 'copy1', target: 'shows3', type: 'reads' },
    sliceLine: 'from Take Payment At The Front Desk Till',
  },
  command: {
    copyType: 'command_copy',
    original: { id: 'cmd1', type: 'command', label: 'TakePayment' },
    joined: { id: 'auto3', type: 'automation', label: 'RetryPayment' },
    arrow: { source: 'auto3', target: 'copy1', type: 'automation_command' },
    sliceLine: 'in Take Payment At The Front Desk Till',
  },
};

function joinedThroughCopy(copiedType) {
  const fixture = fixtureByCopiedType[copiedType];
  return {
    nodes: [
      { id: 'ctx1', type: 'context', label: 'Payments' },
      { id: 'agg1', type: 'aggregate', label: 'Payment', parentId: 'ctx1' },
      { id: 'sl1', type: 'slice', label: 'Take Payment At The Front Desk Till', parentId: 'agg1' },
      Object.assign({ parentId: 'sl1' }, fixture.original),
      { id: 'sl2', type: 'slice', label: 'Settle', parentId: 'agg1' },
      { id: 'sl3', type: 'slice', label: 'Review Payments', parentId: 'agg1' },
      Object.assign({ parentId: 'sl3' }, fixture.joined),
      { id: 'copy1', type: fixture.copyType, label: fixture.original.label, parentId: 'sl3', copy_of: fixture.original.id },
    ],
    edges: [fixture.arrow],
  };
}

function createStore({ nodes, edges }) {
  return {
    nodes: nodes,
    edges: edges,
    hiddenNodes: {},
    nodeOffsets: {},
    layoutPositions: {},
    nodeById: new Map(nodes.map((n) => [n.id, n])),
  };
}

function render(model) {
  const store = createStore(model);
  store.layoutPositions = Layout.computeLayout(store).positions;
  return { svg: Renderer.buildSVG(store), positions: store.layoutPositions };
}

function nodeGroup(svg, nodeId) {
  return svg.querySelector('.diagram-node[data-node-id="' + nodeId + '"]');
}

function boxOf(svg, nodeId) {
  return nodeGroup(svg, nodeId).querySelector('rect');
}

function drawnText(group) {
  return [...group.querySelectorAll('text')].map((el) => el.textContent);
}

function withoutNode(model, nodeId) {
  return { nodes: model.nodes.filter((n) => n.id !== nodeId), edges: model.edges };
}

beforeEach(() => {
  document.body.innerHTML = '';
});

describe('two copies of events under the view of their slice', () => {
  describe('laid out', () => {
    it('sit in a row under the view of their slice', () => {
      const { positions } = render(viewReadingThroughCopies());

      expect(positions.copy1.y).toBe(positions.copy2.y);
      expect(positions.copy1.x + positions.copy1.w).toBeLessThan(positions.copy2.x);
      expect(positions.copy1.y).toBeGreaterThan(positions.view1.y + positions.view1.h);
    });

    it('leave the view of their slice level with the command a screen stands over beside it', () => {
      const { positions } = render(viewReadingThroughCopies());

      expect(positions.view1.y).toBe(positions.cmd1.y);
    });

    it('sit level with the event under that command', () => {
      const { positions } = render(viewReadingThroughCopies());

      expect(positions.copy1.y).toBe(positions.evt1.y);
    });

    it('are each drawn wide enough for the slice they name', () => {
      const { positions } = render(viewReadingThroughCopies());

      expect([positions.copy1.w, positions.copy2.w]).toEqual([
        expect.toSatisfy((w) => w > Layout.textWidth('from Take Payment', L.copySliceLineSize)),
        expect.toSatisfy((w) => w > Layout.textWidth('from Refund Payment To The Card It Came From', L.copySliceLineSize)),
      ]);
    });
  });

  describe('drawn', () => {
    it('draw their arrows into the view from their own slice', () => {
      const { svg, positions } = render(viewReadingThroughCopies());
      const arrow = svg.querySelector('.arrow[data-source="copy1"][data-target="view1"]');
      const [start] = arrow.getAttribute('d').match(/-?[\d.]+,-?[\d.]+/g).map((pair) => pair.split(',').map(Number));

      expect(start).toEqual([positions.copy1.x + positions.copy1.w / 2, positions.copy1.y]);
    });
  });
});

describe.each([['an event', 'event'], ['a view', 'view'], ['a command', 'command']])('a copy of %s', (_, copiedType) => {
  const { original, sliceLine } = fixtureByCopiedType[copiedType];

  describe('laid out', () => {
    it('stays inside its slice', () => {
      const { positions } = render(joinedThroughCopy(copiedType));
      const slice = positions.sl3;

      expect(positions.copy1.x).toBeGreaterThanOrEqual(slice.x);
      expect(positions.copy1.x + positions.copy1.w).toBeLessThanOrEqual(slice.x + slice.w);
      expect(positions.copy1.y + positions.copy1.h).toBeLessThanOrEqual(slice.y + slice.h);
    });

    it('is drawn wide enough for the slice it names', () => {
      const { positions } = render(joinedThroughCopy(copiedType));

      expect(positions.copy1.w).toBeGreaterThan(Layout.textWidth(sliceLine, L.copySliceLineSize));
    });
  });

  describe('drawn', () => {
    it(`is outlined in the stroke of the ${copiedType} it copies`, () => {
      const { svg } = render(joinedThroughCopy(copiedType));

      expect(boxOf(svg, 'copy1').getAttribute('stroke')).toBe(boxOf(svg, original.id).getAttribute('stroke'));
    });

    it('is filled white', () => {
      const { svg } = render(joinedThroughCopy(copiedType));

      expect(boxOf(svg, 'copy1').getAttribute('fill')).toBe('#ffffff');
    });

    it(`is outlined dashed where the ${copiedType} it copies is not`, () => {
      const { svg } = render(joinedThroughCopy(copiedType));

      expect(boxOf(svg, original.id).hasAttribute('stroke-dasharray')).toBe(false);
      expect(boxOf(svg, 'copy1').getAttribute('stroke-dasharray')).toBe('5,3');
    });

    it(`writes the slice that declares the ${copiedType} under its name`, () => {
      const { svg } = render(joinedThroughCopy(copiedType));
      const [name, slice] = [...nodeGroup(svg, 'copy1').querySelectorAll('text')];

      expect(drawnText(nodeGroup(svg, 'copy1'))).toEqual([original.label, sliceLine]);
      expect(Number(slice.getAttribute('y'))).toBeGreaterThan(Number(name.getAttribute('y')));
    });

    it(`writes the name alone once the diagram no longer holds the ${copiedType} it copies`, () => {
      const { svg } = render(withoutNode(joinedThroughCopy(copiedType), original.id));

      expect(drawnText(nodeGroup(svg, 'copy1'))).toEqual([original.label]);
    });

    it('draws no port to connect from', () => {
      const { svg } = render(joinedThroughCopy(copiedType));

      expect(nodeGroup(svg, 'copy1').querySelectorAll('[data-port]')).toHaveLength(0);
      expect(nodeGroup(svg, original.id).querySelectorAll('[data-port]').length).toBeGreaterThan(0);
    });
  });

  describe('moved', () => {
    it('stays in its slice when it is dropped on another', () => {
      const { nodes } = joinedThroughCopy(copiedType);

      const moved = Model.moveToSlice(nodes, 'copy1', 'sl1');

      expect(moved).toEqual([]);
      expect(nodes.find((n) => n.id === 'copy1').parentId).toBe('sl3');
    });
  });
});

// Enter Phase moves an outreach on through a translation and an automation. Each
// reads a view that a slice far away declares, through a copy, and the command
// produces an event that a slice far away declares, through a copy. The copies
// come in the order the exporter writes them: the flow's, the automation's, then
// the translation's.
function enterPhase() {
  return {
    nodes: [
      { id: 'ctx1', type: 'context', label: 'Outreach' },
      { id: 'agg1', type: 'aggregate', label: 'Outreach', parentId: 'ctx1' },
      { id: 'sl1', type: 'slice', label: 'Start Outreach', parentId: 'agg1' },
      { id: 'evt1', type: 'event', label: 'OutreachAttemptPlanned', parentId: 'sl1' },
      { id: 'sl2', type: 'slice', label: 'View Current Phases', parentId: 'agg1' },
      { id: 'view2', type: 'view', label: 'CurrentPhasesView', parentId: 'sl2' },
      { id: 'sl4', type: 'slice', label: 'Enter Phase', parentId: 'agg1' },
      { id: 'cmd4', type: 'command', label: 'MoveOutreachToPhase', parentId: 'sl4' },
      { id: 'evt4', type: 'event', label: 'OutreachPhaseEntered', parentId: 'sl4' },
      { id: 'auto4', type: 'automation', label: 'TimeLimitRunner', every: '1m', parentId: 'sl4' },
      { id: 'trans4', type: 'translation', label: 'SignalTranslator', external_system: 'Collect events', parentId: 'sl4' },
      { id: 'copyPlanned', type: 'event_copy', label: 'OutreachAttemptPlanned', parentId: 'sl4', copy_of: 'evt1' },
      { id: 'copyDue', type: 'view_copy', label: 'DueTimeLimitsView', parentId: 'sl4', copy_of: 'view6' },
      { id: 'copyPhases', type: 'view_copy', label: 'CurrentPhasesView', parentId: 'sl4', copy_of: 'view2' },
      { id: 'sl6', type: 'slice', label: 'View Due Time Limits', parentId: 'agg1' },
      { id: 'view6', type: 'view', label: 'DueTimeLimitsView', parentId: 'sl6' },
    ],
    edges: [
      { source: 'cmd4', target: 'copyPlanned', type: 'flow' },
      { source: 'copyDue', target: 'auto4', type: 'reads' },
      { source: 'auto4', target: 'cmd4', type: 'automation_command' },
      { source: 'copyPhases', target: 'trans4', type: 'reads' },
      { source: 'trans4', target: 'cmd4', type: 'translation_command' },
      { source: 'cmd4', target: 'evt4', type: 'flow' },
    ],
  };
}

function arrowBetween(svg, source, target) {
  return svg.querySelector('.arrow[data-source="' + source + '"][data-target="' + target + '"]');
}

function boxesCrossed(model, svg, positions, sliceId, source, target) {
  const route = pointsAlong(arrowBetween(svg, source, target), 200);
  const inside = (p, box) => p.x > box.x && p.x < box.x + box.w && p.y > box.y && p.y < box.y + box.h;
  return model.nodes
    .filter((n) => n.parentId === sliceId && n.id !== source && n.id !== target)
    .filter((n) => route.some((p) => inside(p, positions[n.id])))
    .map((n) => n.id);
}

// Make Contact Attempt produces its own event, which a view in the next slice
// reads, and an event that a slice far away declares, through a copy.
function makeContactAttempt() {
  return {
    nodes: [
      { id: 'ctx1', type: 'context', label: 'Outreach' },
      { id: 'agg1', type: 'aggregate', label: 'Outreach', parentId: 'ctx1' },
      { id: 'sl1', type: 'slice', label: 'Start Outreach', parentId: 'agg1' },
      { id: 'evt1', type: 'event', label: 'OutreachAttemptPlanned', parentId: 'sl1' },
      { id: 'sl2', type: 'slice', label: 'Make Contact Attempt', parentId: 'agg1' },
      { id: 'cmd2', type: 'command', label: 'MakeContactAttempt', parentId: 'sl2' },
      { id: 'evt2', type: 'event', label: 'OutreachAttemptMade', parentId: 'sl2' },
      { id: 'copyPlanned', type: 'event_copy', label: 'OutreachAttemptPlanned', parentId: 'sl2', copy_of: 'evt1' },
      { id: 'sl3', type: 'slice', label: 'View Messages to Send', parentId: 'agg1' },
      { id: 'view3', type: 'view', label: 'MessagesToSendView', parentId: 'sl3' },
    ],
    edges: [
      { source: 'cmd2', target: 'evt2', type: 'flow' },
      { source: 'cmd2', target: 'copyPlanned', type: 'flow' },
      { source: 'evt2', target: 'view3', type: 'subscription' },
    ],
  };
}

describe('a copy of an event beside an event that a view in the next slice reads', () => {
  it('sits before the event, so the arrow of the event to the next slice runs through no box of the slice', () => {
    const model = makeContactAttempt();
    const { svg, positions } = render(model);

    expect(boxesCrossed(model, svg, positions, 'sl2', 'evt2', 'view3')).toEqual([]);
  });
});

describe('copies in a slice with a translation, an automation and a command', () => {
  describe('laid out', () => {
    it('put each copy of a view in the row of the command', () => {
      const { positions } = render(enterPhase());

      expect([positions.copyDue.y, positions.copyPhases.y]).toEqual([positions.cmd4.y, positions.cmd4.y]);
    });

    it('put the copy of an event in the row of the event of the slice', () => {
      const { positions } = render(enterPhase());

      expect(positions.copyPlanned.y).toBe(positions.evt4.y);
    });

    it('overlap no other box of their slice', () => {
      const { positions } = render(enterPhase());
      const model = enterPhase();
      const boxes = model.nodes.filter((n) => n.parentId === 'sl4').map((n) => [n.id, positions[n.id]]);
      const overlaps = (a, b) => a.x < b.x + b.w && b.x < a.x + a.w && a.y < b.y + b.h && b.y < a.y + a.h;

      const overlapping = [];
      boxes.forEach(([id, box], i) => {
        boxes.slice(i + 1).forEach(([other, otherBox]) => {
          if (overlaps(box, otherBox)) overlapping.push(id + ' over ' + other);
        });
      });
      expect(overlapping).toEqual([]);
    });

    it('make the slice wide enough for each box in a row with a copy to be as wide as the copy needs', () => {
      const { positions } = render(enterPhase());
      const needed = Layout.textWidth('from View Due Time Limits', L.copySliceLineSize);

      expect(['cmd4', 'copyDue', 'copyPhases', 'evt4', 'copyPlanned'].filter((id) => positions[id].w <= needed)).toEqual([]);
    });
  });

  describe('drawn', () => {
    it('draw the reads arrow from each copy of a view through no other box of the slice', () => {
      const model = enterPhase();
      const { svg, positions } = render(model);

      expect({
        copyDue: boxesCrossed(model, svg, positions, 'sl4', 'copyDue', 'auto4'),
        copyPhases: boxesCrossed(model, svg, positions, 'sl4', 'copyPhases', 'trans4'),
      }).toEqual({ copyDue: [], copyPhases: [] });
    });

    it('draw the flow arrow into the copy of an event through no other box of the slice', () => {
      const model = enterPhase();
      const { svg, positions } = render(model);

      expect(boxesCrossed(model, svg, positions, 'sl4', 'cmd4', 'copyPlanned')).toEqual([]);
    });

    it('draw no two arrows between the translation, the automation and the row under them across each other', () => {
      const { svg } = render(enterPhase());
      const arrows = [
        ['copyDue', 'auto4'], ['auto4', 'cmd4'], ['copyPhases', 'trans4'], ['trans4', 'cmd4'],
      ].map(([source, target]) => ({ name: source + ' to ' + target, ...pathEnds(arrowBetween(svg, source, target)) }));

      const crossings = [];
      arrows.forEach((a, i) => {
        arrows.slice(i + 1).forEach((b) => {
          if (segmentsCross(a, b)) crossings.push(a.name + ' across ' + b.name);
        });
      });
      expect(crossings).toEqual([]);
    });
  });

  describe('ordered', () => {
    it('put each copy of a view under the translation or the automation that reads it, and the command they both issue between the copies', () => {
      const { positions } = render(enterPhase());
      const leftToRight = (ids) => [...ids].sort((a, b) => positions[a].x - positions[b].x);

      expect({
        processors: leftToRight(['auto4', 'trans4']),
        commandRow: leftToRight(['copyDue', 'cmd4', 'copyPhases']),
      }).toEqual({
        processors: ['trans4', 'auto4'],
        commandRow: ['copyPhases', 'cmd4', 'copyDue'],
      });
    });
  });
});

// Whether two straight arrows cross each other at a point that is not an end
// of either.
function segmentsCross(a, b) {
  const turn = (p, q, r) => Math.sign((q.x - p.x) * (r.y - p.y) - (q.y - p.y) * (r.x - p.x));
  return turn(a.start, a.end, b.start) * turn(a.start, a.end, b.end) < 0 &&
    turn(b.start, b.end, a.start) * turn(b.start, b.end, a.end) < 0;
}

describe('copies of every kind in one slice', () => {
  function oneOfEachKind() {
    return {
      nodes: [
        { id: 'ctx1', type: 'context', label: 'Payments' },
        { id: 'agg1', type: 'aggregate', label: 'Payment', parentId: 'ctx1' },
        { id: 'sl1', type: 'slice', label: 'Take Payment', parentId: 'agg1' },
        { id: 'cmd1', type: 'command', label: 'TakePayment', parentId: 'sl1' },
        { id: 'evt1', type: 'event', label: 'PaymentTaken', parentId: 'sl1' },
        { id: 'view1', type: 'view', label: 'PaymentsView', parentId: 'sl1' },
        { id: 'sl2', type: 'slice', label: 'Settle', parentId: 'agg1' },
        { id: 'sl3', type: 'slice', label: 'Chase Payment', parentId: 'agg1' },
        { id: 'auto3', type: 'automation', label: 'RetryPayment', parentId: 'sl3' },
        { id: 'copyE', type: 'event_copy', label: 'PaymentTaken', parentId: 'sl3', copy_of: 'evt1' },
        { id: 'copyV', type: 'view_copy', label: 'PaymentsView', parentId: 'sl3', copy_of: 'view1' },
        { id: 'copyC', type: 'command_copy', label: 'TakePayment', parentId: 'sl3', copy_of: 'cmd1' },
      ],
      edges: [
        { source: 'copyE', target: 'auto3', type: 'automation_trigger' },
        { source: 'copyV', target: 'auto3', type: 'reads' },
        { source: 'auto3', target: 'copyC', type: 'automation_command' },
      ],
    };
  }

  it('sit side by side in one row under the automation that all their arrows join', () => {
    const { positions } = render(oneOfEachKind());
    const [e, v, c] = ['copyE', 'copyV', 'copyC'].map((id) => positions[id]);
    const automation = positions.auto3;

    expect([v.y, c.y]).toEqual([e.y, e.y]);
    expect(e.x + e.w).toBeLessThan(v.x);
    expect(v.x + v.w).toBeLessThan(c.x);
    expect(e.y).toBeGreaterThan(automation.y + automation.h);
  });

  it('stay inside their slice', () => {
    const { positions } = render(oneOfEachKind());
    const slice = positions.sl3;

    expect(['copyE', 'copyV', 'copyC'].filter((id) => {
      const p = positions[id];
      return p.x < slice.x || p.x + p.w > slice.x + slice.w || p.y + p.h > slice.y + slice.h;
    })).toEqual([]);
  });
});

// Choose Attempt Time issues its own command, which produces its own event. Its
// automation activates on an event that a slice far away declares, through a
// copy.
function chooseAttemptTime() {
  return {
    nodes: [
      { id: 'ctx1', type: 'context', label: 'Outreach' },
      { id: 'agg1', type: 'aggregate', label: 'Outreach', parentId: 'ctx1' },
      { id: 'sl1', type: 'slice', label: 'Start Outreach', parentId: 'agg1' },
      { id: 'evt1', type: 'event', label: 'OutreachAttemptPlanned', parentId: 'sl1' },
      { id: 'sl2', type: 'slice', label: 'Choose Attempt Time', parentId: 'agg1' },
      { id: 'cmd2', type: 'command', label: 'ChooseAttemptTime', parentId: 'sl2' },
      { id: 'evt2', type: 'event', label: 'OutreachAttemptTimeChosen', parentId: 'sl2' },
      { id: 'auto2', type: 'automation', label: 'AttemptTimer', on_event: 'OutreachAttemptPlanned', parentId: 'sl2' },
      { id: 'copyPlanned', type: 'event_copy', label: 'OutreachAttemptPlanned', parentId: 'sl2', copy_of: 'evt1' },
    ],
    edges: [
      { source: 'cmd2', target: 'evt2', type: 'flow' },
      { source: 'copyPlanned', target: 'auto2', type: 'automation_trigger' },
      { source: 'auto2', target: 'cmd2', type: 'automation_command' },
    ],
  };
}

describe('a copy of the event that an automation activates on, in a slice with a command and an event of its own', () => {
  it('sits in the row of the command', () => {
    const { positions } = render(chooseAttemptTime());

    expect(positions.copyPlanned.y).toBe(positions.cmd2.y);
  });

  it('draws its arrow into the automation through no other box of the slice', () => {
    const model = chooseAttemptTime();
    const { svg, positions } = render(model);

    expect(boxesCrossed(model, svg, positions, 'sl2', 'copyPlanned', 'auto2')).toEqual([]);
  });
});
