import { useCallback, useEffect, useRef, useState } from "react";
import { api } from "../../api";
import type { Room } from "../../types";

// Owns room refresh, server-clock recovery, and care submission for the observation page.
export function useRoomCare(roomId: string) {
  const [room, setRoom] = useState<Room>();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [reaction, setReaction] = useState("");
  const [result, setResult] = useState<{
    reaction: string;
    mutation: string;
    share: boolean;
  } | null>(null);
  const [now, setNow] = useState(Date.now());
  const [offset, setOffset] = useState(0);
  const roomRequest = useRef(0);
  const reload = useCallback(async () => {
    const request = ++roomRequest.current;
    const r = await api<Room>(`rooms/${roomId}`);
    if (request !== roomRequest.current) return;
    setRoom(r);
    setOffset(new Date(r.serverTime).getTime() - Date.now());
    setNow(Date.now());
    setError("");
  }, [roomId]);
  useEffect(() => {
    setRoom(undefined);
    setResult(null);
    setReaction("");
    reload().catch((e) => setError(e.message));
    const timer = setInterval(() => {
      if (!document.hidden) reload().catch((e) => setError(e.message));
    }, 20000);
    const focus = () => reload().catch((e) => setError(e.message));
    window.addEventListener("focus", focus);
    return () => {
      clearInterval(timer);
      window.removeEventListener("focus", focus);
    };
  }, [reload]);
  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(timer);
  }, []);
  const seconds = room?.allowance.nextAt
    ? Math.max(
      0,
      Math.ceil(
        (new Date(room.allowance.nextAt).getTime() - now - offset) / 1000,
      ),
    )
    : 0;
  useEffect(() => {
    if (room?.allowance.nextAt && seconds === 0)
      reload().catch((e) => setError(e.message));
  }, [seconds, room?.allowance.nextAt, reload]);
  async function care(actionId: string) {
    if (!room || busy) return;
    setBusy(true);
    setError("");
    try {
      const res = await api<{
        reaction: string;
        mutation: string;
        animation: string;
        share: boolean;
      }>(`rooms/${roomId}/care`, "POST", { offerId: room.offerId, actionId });
      setReaction(res.animation);
      setResult(res);
      await reload();
      setTimeout(() => setReaction(""), 2800);
    } catch (e) {
      await reload().catch(() => { });
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }

  return { room, error, setError, busy, reaction, result, seconds, reload, care };
}
