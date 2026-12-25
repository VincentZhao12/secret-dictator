import { useEffect, useRef, useState, useCallback } from "react";

type Options = {
  onOpen?: (event: Event) => void;
  onClose?: (event: CloseEvent) => void;
  onError?: (event: Event) => void;
  onMessage?: (event: MessageEvent) => void;
  reconnect?: boolean; // auto-reconnect on close?
  reconnectInterval?: number; // ms
};

export function useWebSocket(url: string, options: Options = {}) {
  const {
    onOpen,
    onClose,
    onError,
    onMessage,
    reconnect = true,
    reconnectInterval = 2000,
  } = options;

  const ws = useRef<WebSocket | null>(null);
  const reconnectTimeout = useRef<number | null>(null);

  // Store the latest callbacks in refs to avoid re-creating the connection on each render
  const onOpenRef = useRef<typeof onOpen>(onOpen);
  const onCloseRef = useRef<typeof onClose>(onClose);
  const onErrorRef = useRef<typeof onError>(onError);
  const onMessageRef = useRef<typeof onMessage>(onMessage);

  useEffect(() => {
    onOpenRef.current = onOpen;
  }, [onOpen]);

  useEffect(() => {
    onCloseRef.current = onClose;
  }, [onClose]);

  useEffect(() => {
    onErrorRef.current = onError;
  }, [onError]);

  useEffect(() => {
    onMessageRef.current = onMessage;
  }, [onMessage]);

  const [isConnected, setIsConnected] = useState(false);
  const [isConnecting, setIsConnecting] = useState(true);
  const [lastError, setLastError] = useState<Event | null>(null);

  useEffect(() => {
    function connect() {
      const socket = new WebSocket(url);
      ws.current = socket;
      setIsConnecting(true);
      socket.onopen = (event) => {
        setIsConnected(true);
        setIsConnecting(false);
        setLastError(null);
        onOpenRef.current?.(event);
      };
      socket.onclose = (event) => {
        setIsConnected(false);
        setIsConnecting(false);
        onCloseRef.current?.(event);
        if (reconnect) {
          reconnectTimeout.current = window.setTimeout(connect, reconnectInterval);
        }
      };
      socket.onerror = (event) => {
        setLastError(event);
        setIsConnecting(false);
        onErrorRef.current?.(event);
      };
      socket.onmessage = (event) => onMessageRef.current?.(event);
    }
    connect();
    return () => {
      if (reconnectTimeout.current !== null) clearTimeout(reconnectTimeout.current);
      const socket = ws.current;
      if (socket) {
        socket.onopen = socket.onclose = socket.onerror = socket.onmessage = null;
        socket.close();
      }
    };
  }, [url, reconnect, reconnectInterval]);

  const sendMessage = useCallback((message: string | object) => {
    if (ws.current && ws.current.readyState === WebSocket.OPEN) {
      ws.current.send(
        typeof message === "string" ? message : JSON.stringify(message)
      );
    }
  }, []);

  return { sendMessage, isConnected, isConnecting, lastError };
}
