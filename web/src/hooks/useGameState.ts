import {
  MessageTypeActionError,
  MessageTypeConnectionError,
  MessageTypeGameState,
  type ActionErrorMessage,
  type ActionMessage,
  type ConnectionErrorMessage,
  type GameState,
  type GameStateMessage,
  type Message,
  type MessageType,
} from "@types";
import { useWebSocket } from "./useWebSocket";
import { useState } from "react";

export function useGameState(
  gameId: string,
  playerId: string,
  onError: (error: Error) => void
) {
  const wsBaseUrl =
    (import.meta.env.VITE_BASE_URL_WS as string | undefined) ||
    (typeof window !== "undefined"
      ? `${window.location.protocol === "https:" ? "wss" : "ws"}://${
          window.location.host
        }`
      : "");

  const url = `${wsBaseUrl}/api/v1/play?game=${gameId}&player=${playerId}`;

  const [shouldReonnect, setShouldReconnect] = useState<boolean>(true);
  const [gameState, setGameState] = useState<GameState | null>(null);
  const [connectionError, setConnectionError] = useState<string | null>(null);
  const [connectionErrorType, setConnectionErrorType] = useState<number | null>(
    null
  );

  const {
    sendMessage: sendMessageRaw,
    isConnected,
    isConnecting,
    lastError,
  } = useWebSocket(url, {
    onMessage: (messageEvent) => {
      const data: Message = JSON.parse(messageEvent.data);

      if (!data || !data.base_message.type) {
        // TODO: log malformed messages
        onError(new Error("Malformed message"));
        return;
      }

      const messageType: MessageType = data.base_message.type;
      switch (messageType) {
        case MessageTypeActionError: {
          const errMessage: ActionErrorMessage = data;
          onError(new Error(errMessage.reason));
          break;
        }
        case MessageTypeGameState: {
          const gameStateMessage: GameStateMessage = data;
          setGameState(gameStateMessage.game_state);
          setConnectionError(null);
          setConnectionErrorType(null);
          break;
        }
        case MessageTypeConnectionError: {
          const connErrMessage: ConnectionErrorMessage = data;
          setShouldReconnect(false);
          setConnectionError(connErrMessage.reason);
          setConnectionErrorType(connErrMessage.error_type);
          break;
        }
        default:
          onError(new Error("Unexpected message type"));
          break;
      }
    },
    reconnect: shouldReonnect,
    // onError: onError,
  });

  function sendMessage(message: ActionMessage) {
    sendMessageRaw(JSON.stringify(message));
  }

  return {
    gameState,
    sendMessage,
    isConnected,
    isConnecting,
    connectionError,
    connectionErrorType,
    lastError,
  };
}
