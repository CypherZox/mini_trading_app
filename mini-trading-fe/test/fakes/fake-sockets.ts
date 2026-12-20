import type { OpenSocket, SocketHandlers } from '@/streaming/connection/socket-transport';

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
  return {
    openSocket,
    sockets,
    openCount: () => sockets.filter((socket) => !socket.isClosed()).length,
    latest(): FakeSocket {
      const socket = sockets.at(-1);
      if (socket === undefined) throw new Error('No socket was opened');
      return socket;
    },
  };
}
