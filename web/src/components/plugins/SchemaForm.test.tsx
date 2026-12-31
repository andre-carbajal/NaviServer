import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'bun:test';

import { schemaDefaults } from '../../utils/pluginSchema';
import { SchemaForm } from './SchemaForm';

afterEach(cleanup);
describe('plugin declarative configuration', () => {
  it('renders non-Java fields and converts numeric/boolean inputs', () => {
    const onChange = vi.fn();
    render(
      <SchemaForm
        schema={{
          type: 'object',
          properties: {
            world: { type: 'string', title: 'World' },
            port: { type: 'integer', minimum: 1, maximum: 65535 },
            enabled: { type: 'boolean' },
          },
        }}
        value={{}}
        onChange={onChange}
      />,
    );
    expect(screen.queryByText('Java')).toBeNull();
    fireEvent.change(screen.getByLabelText('Port'), {
      target: { value: '19132' },
    });
    expect(onChange).toHaveBeenCalledWith({ port: 19132 });
    fireEvent.click(screen.getByLabelText('Enabled'));
    expect(onChange).toHaveBeenCalledWith({ enabled: true });
  });
  it('hides core-managed port mapping fields from schema forms', () => {
    const onChange = vi.fn();
    render(
      <SchemaForm
        schema={{
          type: 'object',
          properties: {
            gamePort: { type: 'integer', title: 'Game port' },
            maxPlayers: { type: 'integer', title: 'Maximum players' },
          },
        }}
        value={{ gamePort: 25565, maxPlayers: 10 }}
        onChange={onChange}
        hiddenKeys={['gamePort']}
      />,
    );

    expect(screen.queryByLabelText('Game port')).toBeNull();
    expect(screen.getByLabelText('Maximum players')).toBeTruthy();
  });
  it('never renders persisted secret values and preserves redacted value until replacement', () => {
    const onChange = vi.fn();
    render(
      <SchemaForm
        schema={{
          type: 'object',
          properties: { password: { type: 'string', secret: true } },
        }}
        value={{ password: '[REDACTED]' }}
        onChange={onChange}
      />,
    );
    const input = screen.getByLabelText('Password') as HTMLInputElement;
    expect(input.type).toBe('password');
    expect(input.value).toBe('');
    expect(input.placeholder).toContain('Unchanged');
    fireEvent.change(input, { target: { value: 'replacement' } });
    expect(onChange).toHaveBeenCalledWith({ password: 'replacement' });
  });
  it('clears a saved secret only after an explicit clear action', () => {
    const onChange = vi.fn();
    render(
      <SchemaForm
        schema={{
          type: 'object',
          properties: {
            token: { type: 'string', title: 'API token', secret: true },
          },
        }}
        value={{ token: '[REDACTED]' }}
        onChange={onChange}
      />,
    );

    fireEvent.click(
      screen.getByRole('button', { name: 'Clear saved value for API token' }),
    );

    expect(onChange).toHaveBeenCalledWith({ token: '' });
  });
  it('supports nested schemas and defaults without Java assumptions', () => {
    expect(
      schemaDefaults({
        type: 'object',
        properties: {
          world: { type: 'string', default: 'Earth' },
          nested: {
            type: 'object',
            properties: { enabled: { type: 'boolean', default: false } },
          },
        },
      }),
    ).toEqual({ world: 'Earth', nested: { enabled: false } });
  });
  it('renders labeled integer enums cleanly using enumLabels without NaN/string coercion bugs', () => {
    const onChange = vi.fn();
    render(
      <SchemaForm
        schema={{
          type: 'object',
          properties: {
            javaVersion: {
              type: 'integer',
              title: 'Java Version',
              default: 0,
              enum: [0, 8, 21, 25],
              enumLabels: {
                '0': 'Automatic (Java 25)',
                '8': 'Java 8',
                '21': 'Java 21',
                '25': 'Java 25',
              },
            },
          },
        }}
        value={{ javaVersion: 0 }}
        onChange={onChange}
      />,
    );

    const select = screen.getByLabelText('Java Version') as HTMLSelectElement;
    expect(
      screen.getByRole('option', { name: 'Automatic (Java 25)' }),
    ).toBeTruthy();
    expect(screen.queryByRole('option', { name: 'Select…' })).toBeNull();
    fireEvent.change(select, { target: { value: '21' } });
    expect(onChange).toHaveBeenCalledWith({ javaVersion: 21 });
  });
});
