import { describe, it, expect, beforeEach, afterEach } from 'vitest';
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

function panels() {
  return document.querySelectorAll('aside');
}

function isOpen() {
  const shown = [...panels()].filter((panel) => getComputedStyle(panel).display !== 'none');

  return shown.length === 1;
}

function openPanel() {
  AIPanel.mount();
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
      AIPanel.mount();

      expect(panels().length).toBe(1);
      expect(panels()[0].textContent).toContain('AI');
      expect(isOpen()).toBe(false);
    });

    it('a second mount adds no second panel', () => {
      AIPanel.mount();
      AIPanel.mount();

      expect(panels().length).toBe(1);
    });
  });

  describe('toggle', () => {
    it('opens the closed panel after a status that says AI is configured, and the next toggle closes it', () => {
      AIPanel.mount();
      AIPanel.showStatus(configuredStatus());

      AIPanel.toggle();
      const afterFirst = isOpen();
      AIPanel.toggle();

      expect({ afterFirst: afterFirst, afterSecond: isOpen() }).toEqual({ afterFirst: true, afterSecond: false });
    });

    it('opens no panel when the panel holds no status', () => {
      AIPanel.mount();

      AIPanel.toggle();

      expect(isOpen()).toBe(false);
    });

    it('opens no panel after a status that says AI is not configured', () => {
      AIPanel.mount();
      AIPanel.showStatus(notConfiguredStatus());

      AIPanel.toggle();

      expect(isOpen()).toBe(false);
    });

    it('opens no panel after a status that holds an error', () => {
      AIPanel.mount();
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
      AIPanel.mount();

      AIPanel.showStatus(configuredStatus());

      expect(isOpen()).toBe(false);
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
