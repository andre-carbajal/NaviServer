import { act, cleanup, render } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'bun:test';

import ConsoleView from './ConsoleView';

const terminalMocks = vi.hoisted(() => ({
  loadAddon: vi.fn(),
  open: vi.fn(),
  writeln: vi.fn(),
  clear: vi.fn(),
  scrollToBottom: vi.fn(),
  dispose: vi.fn(),
  fit: vi.fn(),
}));

vi.mock('@xterm/xterm', () => ({
  Terminal: class {
    loadAddon = terminalMocks.loadAddon;
    open = terminalMocks.open;
    writeln = terminalMocks.writeln;
    clear = terminalMocks.clear;
    scrollToBottom = terminalMocks.scrollToBottom;
    dispose = terminalMocks.dispose;
  },
}));

vi.mock('@xterm/addon-fit', () => ({
  FitAddon: class {
    fit = terminalMocks.fit;
  },
}));

describe('ConsoleView', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.useFakeTimers();
    Object.defineProperty(HTMLElement.prototype, 'clientWidth', {
      configurable: true,
      value: 800,
    });
    Object.defineProperty(HTMLElement.prototype, 'clientHeight', {
      configurable: true,
      value: 400,
    });
    globalThis.ResizeObserver = class {
      observe() {}
      disconnect() {}
      unobserve() {}
    } as unknown as typeof ResizeObserver;
  });

  afterEach(() => {
    cleanup();
    vi.useRealTimers();
  });

  it('clears terminal and resets log cursor when logs are cleared or shrink', () => {
    const { rerender } = render(
      <ConsoleView logs={['line 1', 'line 2']} emptyMessage="No logs" />,
    );

    act(() => {
      vi.advanceTimersByTime(60);
    });

    expect(terminalMocks.writeln).toHaveBeenCalledTimes(2);
    expect(terminalMocks.writeln).toHaveBeenNthCalledWith(1, 'line 1');
    expect(terminalMocks.writeln).toHaveBeenNthCalledWith(2, 'line 2');

    rerender(<ConsoleView logs={[]} emptyMessage="No logs" />);
    expect(terminalMocks.clear).toHaveBeenCalledTimes(1);

    rerender(<ConsoleView logs={['fresh line']} emptyMessage="No logs" />);
    expect(terminalMocks.writeln).toHaveBeenCalledTimes(3);
    expect(terminalMocks.writeln).toHaveBeenNthCalledWith(3, 'fresh line');
  });
});
