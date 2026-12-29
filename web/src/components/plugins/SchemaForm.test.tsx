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
});
