import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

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
    fireEvent.change(screen.getByLabelText('port'), {
      target: { value: '19132' },
    });
    expect(onChange).toHaveBeenCalledWith({ port: 19132 });
    fireEvent.click(screen.getByLabelText('enabled'));
    expect(onChange).toHaveBeenCalledWith({ enabled: true });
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
    const input = screen.getByLabelText('password') as HTMLInputElement;
    expect(input.type).toBe('password');
    expect(input.value).toBe('');
    expect(input.placeholder).toContain('Unchanged');
    fireEvent.change(input, { target: { value: 'replacement' } });
    expect(onChange).toHaveBeenCalledWith({ password: 'replacement' });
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
