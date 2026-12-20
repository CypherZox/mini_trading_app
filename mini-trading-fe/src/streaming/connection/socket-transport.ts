/** The parts of a WebSocket that the app uses. */
export type PlatformSocket = Pick<
  WebSocket,
  'onopen' | 'onmessage' | 'onclose' | 'send' | 'close'
>;

export interface SocketHandlers {
  onOpen(): void;
  onMessage(data: unknown): void;
  /** Also called when the socket fails. May still be called after `close()`. */
  onClose(): void;
}

export interface SocketConnection {
  /** Only after `onOpen`: React Native throws before it. */
  send(text: string): void;
  close(): void;
}

/** Throws when the platform refuses to create a socket. */
export type OpenSocket = (handlers: SocketHandlers) => SocketConnection;

export interface SocketTransportDependencies {
  readonly createSocket: (url: string) => PlatformSocket;
  readonly url: string;
}

export function createSocketTransport({
  createSocket,
  url,
}: SocketTransportDependencies): OpenSocket {
  return (handlers) => {
    const socket = createSocket(url);
    socket.onopen = () => handlers.onOpen();
    socket.onmessage = ({ data }) => handlers.onMessage(data);
    // No onerror: every platform sends a close event after an error.
    socket.onclose = () => handlers.onClose();
    return {
      send: (text) => socket.send(text),
      close: () => socket.close(),
    };
  };
}
