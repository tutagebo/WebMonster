import React, { useEffect, useState } from "react";
import { useNavigate, useParams } from "react-router-dom";
import { api } from "../../api";
import { useApp } from "../../app/AppContext";
import { ErrorBox } from "../../components/ErrorBox";
import { Loading } from "../../components/Loading";
import { LoginPrompt } from "../../components/LoginPrompt";
import { Icon } from "../../Creature";
import type { Room } from "../../types";

export function RoomForm({ manage = false }: { manage?: boolean }) {
  const { session } = useApp();
  const { roomId } = useParams();
  const navigate = useNavigate();
  const [room, setRoom] = useState<Room>();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    if (manage)
      api<Room>(`rooms/${roomId}`)
        .then(setRoom)
        .catch((e) => setError(e.message));
  }, [manage, roomId]);
  if (!session.account) return <LoginPrompt />;
  if (manage && !room)
    return (
      <div className="page">
        <ErrorBox message={error} />
        {!error && <Loading />}
      </div>
    );
  if (manage && !room?.owner)
    return (
      <div className="page">
        <ErrorBox message="この研究室を管理する権限がありません。" />
      </div>
    );
  async function submit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setBusy(true);
    setError("");
    const fd = new FormData(e.currentTarget);
    try {
      const result = await api<{ id: string }>(
        manage ? `rooms/${roomId}` : "rooms",
        manage ? "PATCH" : "POST",
        {
          name: fd.get("name"),
          creatureName: fd.get("creatureName"),
          description: fd.get("description"),
        },
      );
      navigate(`/rooms/${manage ? roomId : result.id}`);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  return (
    <div className="page narrow">
      <p className="eyebrow">OUR LITTLE LABORATORY</p>
      <h1>{manage ? "研究室の看板を整える。" : "新しい未知を、迎えよう。"}</h1>
      <p>
        {manage
          ? "名前や紹介文は、いつでも変えられます。"
          : "はじまりは、小さな卵。どんな姿に育つかな。"}
      </p>
      <div className="form-window">
        <div className="window-title">
          <span>{manage ? "研究室の管理" : "研究室の新設"}</span>
          <Icon name="room" />
        </div>
        <form onSubmit={submit}>
          <ErrorBox message={error} />
          <label className="form-label">
            研究室の名前
            <input
              name="name"
              defaultValue={room?.name}
              required
              maxLength={60}
              placeholder="放課後のひみつ研究室"
            />
          </label>
          <label className="form-label">
            生命体の名前
            <input
              name="creatureName"
              defaultValue={room?.creatureName}
              required
              maxLength={40}
              placeholder="まだ名もないきみ"
            />
          </label>
          <label className="form-label">
            研究室の紹介
            <textarea
              name="description"
              defaultValue={room?.description}
              maxLength={600}
              rows={4}
              placeholder="どんな仲間と、どんな未知を育てる？"
            />
          </label>
          <div className="note">
            <Icon name="share" />
            <p>
              URLを知っている人は、誰でも閲覧・参加できます。個人情報や秘密の情報は書かないでください。
            </p>
          </div>
          <button className="button primary wide" disabled={busy}>
            {busy
              ? "準備しています…"
              : manage
                ? "看板を更新する"
                : "卵を迎えて、研究をはじめる"}
          </button>
        </form>
      </div>
    </div>
  );
}
