import { createSocketTransport, type PlatformSocket } from '@/streaming/connection/socket-transport';

function setUp() {
  const socket = {
    onopen: null,
    onmessage: null,
    onclose: null,
    send: jest.fn(),
    close: jest.fn(),
  } as PlatformSocket & { send: jest.Mock; close: jest.Mock };
  const createSocket = jest.fn((_url: string) => socket);
  const handlers = { onOpen: jest.fn(), onMessage: jest.fn(), onClose: jest.fn() };
  const connection = createSocketTransport({ createSocket, url: 'wss://api.test/v1/stream' })(
    handlers,
  );
  return { socket, createSocket, handlers, connection };
}

describe('createSocketTransport', () => {
  it('opens the configured URL with nothing added', () => {
    expect(setUp().createSocket.mock.calls).toEqual([['wss://api.test/v1/stream']]);
  });

  it('passes on events and message data', () => {
    const { socket, handlers } = setUp();
    const events = socket as unknown as Record<string, (event: unknown) => void>;

    events.onopen?.({});
    events.onmessage?.({ data: 'text' });
    events.onclose?.({});

    expect(handlers.onOpen).toHaveBeenCalledTimes(1);
    expect(handlers.onMessage.mock.calls).toEqual([['text']]);
    expect(handlers.onClose).toHaveBeenCalledTimes(1);
  });

  it('sends and closes', () => {
    const { socket, connection } = setUp();
    connection.send('hello');
    connection.close();
    expect(socket.send).toHaveBeenCalledWith('hello');
    expect(socket.close).toHaveBeenCalledTimes(1);
  });
});
