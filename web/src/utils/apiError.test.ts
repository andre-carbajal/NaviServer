import { describe, expect, it } from 'bun:test';

import { ApiError, getApiErrorMessage } from './apiError';

describe('getApiErrorMessage', () => {
  it('uses a plain text response body', () => {
    const error = new ApiError('Request failed', 'ERR_BAD_REQUEST', {
      data: 'server must be stopped before deletion\n',
      status: 409,
      statusText: 'Conflict',
      headers: {},
    });

    expect(getApiErrorMessage(error, 'Fallback')).toBe(
      'server must be stopped before deletion',
    );
  });

  it('uses message or error fields from JSON responses', () => {
    const messageError = new ApiError('Request failed', 'ERR_BAD_REQUEST', {
      data: { message: 'Unable to start server' },
      status: 400,
      statusText: 'Bad Request',
      headers: {},
    });
    const errorField = new ApiError('Request failed', 'ERR_BAD_REQUEST', {
      data: { error: 'Permission denied' },
      status: 403,
      statusText: 'Forbidden',
      headers: {},
    });

    expect(getApiErrorMessage(messageError, 'Fallback')).toBe(
      'Unable to start server',
    );
    expect(getApiErrorMessage(errorField, 'Fallback')).toBe(
      'Permission denied',
    );
  });

  it('uses Error.message for standard Error instances', () => {
    expect(
      getApiErrorMessage(new Error('Unexpected failure'), 'Fallback'),
    ).toBe('Unexpected failure');
    expect(getApiErrorMessage(new Error('   '), 'Fallback')).toBe('Fallback');
  });

  it('uses trimmed string errors and falls back for unknown values', () => {
    expect(getApiErrorMessage('  Something broke  ', 'Fallback')).toBe(
      'Something broke',
    );
    expect(getApiErrorMessage('   ', 'Fallback')).toBe('Fallback');
    expect(getApiErrorMessage(null, 'Fallback')).toBe('Fallback');
    expect(getApiErrorMessage({ code: 500 }, 'Fallback')).toBe('Fallback');
  });
});
