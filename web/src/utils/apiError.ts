export interface ApiErrorResponse<T = unknown> {
  data: T;
  status: number;
  statusText: string;
  headers: Record<string, string>;
}

export class ApiError<T = unknown> extends Error {
  readonly isApiError = true;
  code?: string;
  response?: ApiErrorResponse<T>;

  constructor(message: string, code?: string, response?: ApiErrorResponse<T>) {
    super(message);
    this.name = 'ApiError';
    this.code = code;
    this.response = response;
  }
}

export const isApiError = <T = unknown>(error: unknown): error is ApiError<T> =>
  error instanceof ApiError ||
  (typeof error === 'object' &&
    error !== null &&
    (error as { isApiError?: unknown }).isApiError === true);

export const getApiErrorMessage = (
  error: unknown,
  fallback: string,
): string => {
  if (isApiError(error)) {
    const data: unknown = error.response?.data;
    if (typeof data === 'string' && data.trim()) {
      return data.trim();
    }

    if (data && typeof data === 'object') {
      const record = data as Record<string, unknown>;
      for (const key of ['message', 'error']) {
        const value = record[key];
        if (typeof value === 'string' && value.trim()) {
          return value.trim();
        }
      }
    }

    return error.message?.trim() || fallback;
  }

  if (error instanceof Error) {
    return error.message.trim() || fallback;
  }

  if (typeof error === 'string') {
    return error.trim() || fallback;
  }

  return fallback;
};
