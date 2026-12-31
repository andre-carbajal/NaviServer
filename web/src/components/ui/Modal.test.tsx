import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'bun:test';

import { Button } from './Button';
import { Modal } from './Modal';

afterEach(cleanup);

describe('Modal sizing and cascade behavior', () => {
  it('uses default max-width and max-height when contentClassName does not override them', () => {
    render(
      <Modal isOpen onClose={vi.fn()} title="Default Modal">
        <div>Body</div>
      </Modal>,
    );

    const dialog = screen.getByRole('dialog');
    const card = dialog.firstElementChild as HTMLElement;
    expect(card.className).toContain('tw:max-w-[min(500px,calc(100vw-2rem))]');
    expect(card.className).toContain('tw:max-h-[calc(100dvh-32px)]');
  });

  it('omits default max-w and max-h classes when custom ones are provided in contentClassName', () => {
    render(
      <Modal
        isOpen
        onClose={vi.fn()}
        title="Custom Modal"
        contentClassName="tw:max-w-[760px] tw:max-h-[80dvh]"
      >
        <div>Body</div>
      </Modal>,
    );

    const dialog = screen.getByRole('dialog');
    const card = dialog.firstElementChild as HTMLElement;
    expect(card.className).toContain('tw:max-w-[760px]');
    expect(card.className).toContain('tw:max-h-[80dvh]');
    expect(card.className).not.toContain('tw:max-w-[calc(100vw-2rem)]');
    expect(card.className).not.toContain(
      'tw:max-w-[min(500px,calc(100vw-2rem))]',
    );
    expect(card.className).not.toContain('tw:max-h-[calc(100dvh-32px)]');
  });
});

describe('Button responsive wrapping and consistent height', () => {
  it('allows wrapping on narrow viewports and applies consistent min-height for default buttons', () => {
    render(
      <>
        <Button>Save Plugin Update Settings</Button>
        <Button className="tw:max-[1025px]:!h-12 tw:max-[1025px]:!w-12">
          Responsive Share
        </Button>
        <Button className="tw:h-8 tw:px-2">Compact</Button>
        <Button className="tw:h-9! tw:w-9! tw:p-0!">Square</Button>
      </>,
    );

    const defaultBtn = screen.getByRole('button', {
      name: 'Save Plugin Update Settings',
    });
    expect(defaultBtn.className).toContain('tw:whitespace-normal');
    expect(defaultBtn.className).toContain('tw:sm:whitespace-nowrap');
    expect(defaultBtn.className).toContain('tw:min-h-[39px]');

    const responsiveBtn = screen.getByRole('button', {
      name: 'Responsive Share',
    });
    expect(responsiveBtn.className).toContain('tw:min-h-[39px]');

    const compactBtn = screen.getByRole('button', { name: 'Compact' });
    expect(compactBtn.className).not.toContain('tw:min-h-[39px]');

    const squareBtn = screen.getByRole('button', { name: 'Square' });
    expect(squareBtn.className).not.toContain('tw:min-h-[39px]');
  });
});
