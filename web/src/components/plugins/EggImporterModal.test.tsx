import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { api } from '../../services/api';
import { EggImporterModal } from './EggImporterModal';

vi.mock('../../services/api', () => ({
  api: {
    importEgg: vi.fn(),
  },
}));

describe('EggImporterModal', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
  });

  it('converts pasted Egg JSON, displays converted fields, warnings, and Recipe v2 JSON preview', async () => {
    vi.mocked(api.importEgg).mockResolvedValue({
      data: {
        recipe: {
          schemaVersion: 2,
          id: 'minecraft.paper',
          name: 'Paper',
        },
        converted_fields: ['name', 'startup', 'variables'],
        warnings: ['script_install was omitted and must be reviewed manually.'],
      },
    } as never);

    render(<EggImporterModal isOpen={true} onClose={vi.fn()} />);

    fireEvent.change(screen.getByLabelText('Egg Content'), {
      target: { value: '{"name":"Paper","startup":"java -jar server.jar"}' },
    });
    fireEvent.click(
      screen.getByRole('button', { name: 'Convert to Recipe v2' }),
    );

    await waitFor(() => {
      expect(api.importEgg).toHaveBeenCalledWith({
        content: '{"name":"Paper","startup":"java -jar server.jar"}',
      });
    });

    expect(await screen.findByText('Converted Fields')).toBeTruthy();
    expect(screen.getByText('startup')).toBeTruthy();
    expect(
      screen.getByText(
        'script_install was omitted and must be reviewed manually.',
      ),
    ).toBeTruthy();
    expect(screen.getByText(/"id": "minecraft\.paper"/)).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Copy JSON' })).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Download JSON' })).toBeTruthy();
  });

  it('shows validation error when submitted with empty content', () => {
    render(<EggImporterModal isOpen={true} onClose={vi.fn()} />);

    fireEvent.click(
      screen.getByRole('button', { name: 'Convert to Recipe v2' }),
    );

    expect(screen.getByRole('alert').textContent).toContain(
      'Please paste or upload an Egg file first.',
    );
    expect(api.importEgg).not.toHaveBeenCalled();
  });

  it('passes explicit format selection when converting YAML', async () => {
    vi.mocked(api.importEgg).mockResolvedValue({
      data: {
        recipe: { id: 'valheim.dedicated' },
        converted_fields: ['name'],
        warnings: [],
      },
    } as never);

    render(<EggImporterModal isOpen={true} onClose={vi.fn()} />);

    fireEvent.change(screen.getByLabelText('Input Format'), {
      target: { value: 'yaml' },
    });
    fireEvent.change(screen.getByLabelText('Egg Content'), {
      target: { value: 'name: Valheim' },
    });
    fireEvent.click(
      screen.getByRole('button', { name: 'Convert to Recipe v2' }),
    );

    await waitFor(() => {
      expect(api.importEgg).toHaveBeenCalledWith({
        content: 'name: Valheim',
        format: 'yaml',
      });
    });
  });
});
