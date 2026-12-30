import { afterEach, beforeEach, describe, expect, it, vi } from 'bun:test';

const captureNetworkEvents = () => {
  const events: string[] = [];
  const onError = () => events.push('error');
  const onRecovered = () => events.push('recovered');

  window.addEventListener('network-error', onError);
  window.addEventListener('network-recovered', onRecovered);

  return {
    events,
    cleanup: () => {
      window.removeEventListener('network-error', onError);
      window.removeEventListener('network-recovered', onRecovered);
    },
  };
};

describe('API fetch client & network recovery notifications', () => {
  const originalFetch = globalThis.fetch;
  const originalXhr = globalThis.XMLHttpRequest;

  beforeEach(() => {
    vi.useFakeTimers();
    vi.setSystemTime(0);
  });

  afterEach(() => {
    globalThis.fetch = originalFetch;
    globalThis.XMLHttpRequest = originalXhr;
    vi.clearAllTimers();
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  it('ignores an intermittent failure recovered before the grace period', async () => {
    vi.resetModules();
    const fetchMock = vi
      .fn()
      .mockRejectedValueOnce(new TypeError('Failed to fetch'))
      .mockResolvedValueOnce(
        new Response('[]', {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        }),
      );
    globalThis.fetch = fetchMock as unknown as typeof fetch;

    const { api } = await import('./api');
    const networkEvents = captureNetworkEvents();

    await expect(api.getServers()).rejects.toMatchObject({
      code: 'ERR_NETWORK',
    });
    vi.advanceTimersByTime(7999);
    await api.getServers();
    vi.advanceTimersByTime(1);

    expect(networkEvents.events).toEqual([]);
    networkEvents.cleanup();
  });

  it('announces a sustained outage and its first recovery only once', async () => {
    vi.resetModules();
    const fetchMock = vi
      .fn()
      .mockRejectedValueOnce(new TypeError('Failed to fetch'))
      .mockImplementation(() =>
        Promise.resolve(
          new Response('[]', {
            status: 200,
            headers: { 'Content-Type': 'application/json' },
          }),
        ),
      );
    globalThis.fetch = fetchMock as unknown as typeof fetch;

    const { api } = await import('./api');
    const networkEvents = captureNetworkEvents();

    await expect(api.getServers()).rejects.toMatchObject({
      code: 'ERR_NETWORK',
    });
    vi.advanceTimersByTime(8000);
    expect(networkEvents.events).toEqual(['error']);

    await api.getServers();
    await api.getServers();
    expect(networkEvents.events).toEqual(['error', 'recovered']);

    networkEvents.cleanup();
  });

  it('bounds upload requests so a stalled chunk cannot block the queue forever', async () => {
    vi.resetModules();
    const timeoutSpy = vi.spyOn(AbortSignal, 'timeout');
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ id: 'upload-1', status: 'processing' }), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      }),
    );
    globalThis.fetch = fetchMock as unknown as typeof fetch;

    let capturedXhr: {
      method: string;
      url: string;
      timeout: number;
      withCredentials: boolean;
      headers: Record<string, string>;
      body: unknown;
    } | null = null;

    class MockXMLHttpRequest {
      timeout = 0;
      withCredentials = false;
      status = 200;
      statusText = 'OK';
      responseText = JSON.stringify({
        id: 'upload-1',
        status: 'ready',
        receivedBytes: 3,
        totalBytes: 3,
        progress: 100,
      });
      upload: {
        onprogress: ((event: ProgressEvent) => void) | null;
      } = { onprogress: null };
      onload: (() => void) | null = null;
      onerror: (() => void) | null = null;
      ontimeout: (() => void) | null = null;
      onabort: (() => void) | null = null;
      private method = '';
      private url = '';
      private headers: Record<string, string> = {};

      open(method: string, url: string) {
        this.method = method;
        this.url = url;
      }

      setRequestHeader(key: string, value: string) {
        this.headers[key] = value;
      }

      getAllResponseHeaders() {
        return 'content-type: application/json\r\n';
      }

      send(body: unknown) {
        capturedXhr = {
          method: this.method,
          url: this.url,
          timeout: this.timeout,
          withCredentials: this.withCredentials,
          headers: { ...this.headers },
          body,
        };
        this.upload.onprogress?.({
          loaded: 2,
          total: 3,
          lengthComputable: true,
        } as ProgressEvent);
        this.onload?.();
      }
    }

    globalThis.XMLHttpRequest =
      MockXMLHttpRequest as unknown as typeof XMLHttpRequest;

    const { api } = await import('./api');
    const progressEvents: number[] = [];

    await api.uploadChunk('upload-1', 0, 3, 3, new Blob(['abc']), (event) => {
      progressEvents.push(event.loaded);
    });
    await api.completeUpload('upload-1');

    expect(capturedXhr).toMatchObject({
      method: 'PUT',
      timeout: 60000,
      withCredentials: true,
      headers: {
        'Content-Type': 'application/octet-stream',
        'Content-Range': 'bytes 0-2/3',
      },
    });
    expect(capturedXhr!.url).toContain('/uploads/upload-1/chunk');
    expect(capturedXhr!.body).toBeInstanceOf(Blob);
    expect(progressEvents).toEqual([2]);

    expect(timeoutSpy).toHaveBeenCalledWith(30000);
    expect(fetchMock).toHaveBeenCalledWith(
      expect.stringContaining('/uploads/upload-1/complete'),
      expect.objectContaining({
        method: 'POST',
        credentials: 'include',
        body: undefined,
      }),
    );
  });
});
