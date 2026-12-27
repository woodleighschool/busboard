import { useEffect, useState } from "react";

import { streamBoard, type BoardSnapshotEvent } from "@lib/api";

type BoardConnection = {
  data?: BoardSnapshotEvent;
  reconnecting: boolean;
};

const retryDelay = 3_000;
const heartbeatTimeout = 40_000;

export function useBoard() {
  const [state, setState] = useState<BoardConnection>({ reconnecting: false });

  useEffect(() => {
    let stopped = false;
    let connection: AbortController | undefined;
    let heartbeat: number;
    let retry: number;

    async function consume() {
      const controller = new AbortController();
      connection = controller;

      function waitForHeartbeat() {
        window.clearTimeout(heartbeat);
        heartbeat = window.setTimeout(() => controller.abort(), heartbeatTimeout);
      }

      waitForHeartbeat();
      try {
        const { stream } = await streamBoard({
          headers: { Accept: "text/event-stream" },
          signal: controller.signal,
          sseMaxRetryAttempts: 1,
        });

        for await (const event of stream) {
          if (controller.signal.aborted) break;
          waitForHeartbeat();
          if (event.type === "snapshot") {
            setState({ data: event, reconnecting: false });
          }
        }
      } catch {
        // Failed requests reconnect through the same path as a closed stream.
      } finally {
        window.clearTimeout(heartbeat);
        if (!stopped) {
          setState((current) =>
            current.reconnecting ? current : { ...current, reconnecting: true },
          );
          retry = window.setTimeout(() => void consume(), retryDelay);
        }
      }
    }

    void consume();
    return () => {
      stopped = true;
      window.clearTimeout(retry);
      window.clearTimeout(heartbeat);
      connection?.abort();
    };
  }, []);

  return state;
}
