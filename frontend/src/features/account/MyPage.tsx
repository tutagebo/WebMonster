import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { api } from "../../api";
import { useApp } from "../../app/AppContext";
import { ErrorBox } from "../../components/ErrorBox";
import { Loading } from "../../components/Loading";
import { LoginPrompt } from "../../components/LoginPrompt";
import { Creature, Icon } from "../../Creature";
import type { MyRoom } from "../../types";

export function MyPage() {
  const { session, refresh } = useApp();
  const [rooms, setRooms] = useState<MyRoom[]>([]);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  useEffect(() => {
    if (session.account)
      api<MyRoom[]>("me")
        .then(setRooms)
        .catch((e) => setError(e.message))
        .finally(() => setLoading(false));
  }, [session.account]);
  if (!session.account) return <LoginPrompt />;
  return (
    <div className="page">
      <div className="section-heading">
        <div>
          <p className="eyebrow">RESEARCHER'S NOTEBOOK</p>
          <h1>{session.account.name}さんの研究員手帳</h1>
          <p>あなたの研究室と、お気に入りの未知たち。</p>
        </div>
        <Link className="button primary" to="/rooms/new">
          <Icon name="room" />
          研究室をつくる
        </Link>
      </div>
      <ErrorBox message={error} />
      {loading ? (
        <Loading />
      ) : rooms.length ? (
        <div className="my-rooms">
          {rooms.map((r) => (
            <Link key={r.id} className="my-room" to={`/rooms/${r.id}`}>
              <div className="window-title">
                <span>{r.owner ? "MY LAB" : "FAVORITE LAB"}</span>
                <Icon name={r.owner ? "room" : "star"} />
              </div>
              <Creature gene={r.gene} still />
              <h2>{r.name}</h2>
              <p>{r.creatureName}</p>
              <small>みんなのお世話 {r.total}回</small>
            </Link>
          ))}
        </div>
      ) : (
        <div className="empty-note">
          <Icon name="room" />
          <p>
            手帳はまだ、まっさらです。
            <br />
            新しい研究室をつくるか、お気に入りを保存してみよう。
          </p>
        </div>
      )}
      <button
        className="text-button logout"
        onClick={async () => {
          try {
            await api("logout", "POST", {});
            await refresh();
          } catch (e) {
            setError((e as Error).message);
          }
        }}
      >
        ログアウト
      </button>
    </div>
  );
}
