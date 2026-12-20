import type { OpenSocket, PlatformSocket, SocketHandlers } from '@/streaming/connection/socket-transport';

function createFakeSocket(handlers: SocketHandlers) {
  const sent: unknown[] = [];
  let isClosed = false;
  return {
    /** The messages sent by the app, parsed. */
    sent,
    isClosed: () => isClosed,
    open: () => handlers.onOpen(),
    receive: (message: unknown) => handlers.onMessage(JSON.stringify(message)),
    receiveRaw: (data: unknown) => handlers.onMessage(data),
    /** The backend or the network ends the connection. */
    drop: () => handlers.onClose(),
    connection: {
      send: (text: string) => {
        sent.push(JSON.parse(text));
      },
      close: () => {
        isClosed = true;
      },
    },
  };
}

export type FakeSocket = ReturnType<typeof createFakeSocket>;

/** Sockets that do only what a test tells them to. */
export function createFakeSockets() {
  const sockets: FakeSocket[] = [];
  const openSocket: OpenSocket = (handlers) => {
    const socket = createFakeSocket(handlers);
    sockets.push(socket);
    return socket.connection;
  };
  /** The same sockets in the shape of the platform's WebSocket. */
  const createSocket = (_url: string): PlatformSocket => {
    const events = { onopen: null, onmessage: null, onclose: null };
    const fire = (name: keyof typeof events, event: unknown) =>
      (events as Record<string, ((event: unknown) => void) | null>)[name]?.(event);
    return Object.assign(
      events,
      openSocket({
        onOpen: () => fire('onopen', {}),
        onMessage: (data) => fire('onmessage', { data }),
        onClose: () => fire('onclose', {}),
      }),
    );
  };
  return {
    openSocket,
    createSocket,
    sockets,
    openCount: () => sockets.filter((socket) => !socket.isClosed()).length,
    latest(): FakeSocket {
      const socket = sockets.at(-1);
      if (socket === undefined) throw new Error('No socket was opened');
      return socket;
    },
  };
}
