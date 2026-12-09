import React, { useCallback, useEffect, useState } from "react";
import { Link, useParams } from "react-router-dom";
import { api } from "../../api";
import { CareRow } from "../../components/CareRow";
import { ErrorBox } from "../../components/ErrorBox";
import { Loading } from "../../components/Loading";
import { Creature, Icon } from "../../Creature";
import { formatDate } from "../../lib/formatDate";
import type { Care, Evolution, Room } from "../../types";

export function HistoryPage() {
  const { roomId } = useParams();
  const [room, setRoom] = useState<Room>();
  const [kind, setKind] = useState("evolution");
  const [items, setItems] = useState<(Evolution | Care)[]>([]);
  const [next, setNext] = useState(0);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const historyRequest = React.useRef(0);
  function chooseKind(value: string) {
    if (value === kind) return;
    historyRequest.current++;
    setItems([]);
    setNext(0);
    setKind(value);
  }
  const load = useCallback(
    async (before = 0) => {
      const request = ++historyRequest.current;
      setBusy(true);
      try {
        const result = await api<{ items: (Evolution | Care)[]; next: number }>(
          `rooms/${roomId}/history?kind=${kind}&before=${before}`,
        );
        if (request !== historyRequest.current) return;
        setItems((v) => (before ? [...v, ...result.items] : result.items));
        setNext(result.next);
        setError("");
      } catch (e) {
        if (request === historyRequest.current) setError((e as Error).message);
      } finally {
        if (request === historyRequest.current) setBusy(false);
      }
    },
    [roomId, kind],
  );
  useEffect(() => {
    api<Room>(`rooms/${roomId}`)
      .then(setRoom)
      .catch((e) => setError(e.message));
  }, [roomId]);
  useEffect(() => {
    setItems([]);
    void load();
  }, [load]);
  return (
    <div className="page history-page">
      <div className="breadcrumbs">
        <Link to={`/rooms/${roomId}`}>観察室に戻る</Link>
        <span>/</span>
        <span>成長の記録</span>
      </div>
      <p className="eyebrow">EVERY CHANGE TELLS A STORY.</p>
      <h1>この子だけの、ものがたり。</h1>
      <p>{room?.name}の観察記録。すべての姿が、大切な発見。</p>
      <div className="tabs">
        <button
          className={kind === "evolution" ? "active" : ""}
          onClick={() => chooseKind("evolution")}
        >
          姿の変化
        </button>
        <button
          className={kind === "care" ? "active" : ""}
          onClick={() => chooseKind("care")}
        >
          みんなのお世話
        </button>
      </div>
      <ErrorBox message={error} />
      {kind === "care" ? (
        <div className="recent-list">
          {(items as Care[]).map((c) => (
            <CareRow key={c.id} care={c} />
          ))}
        </div>
      ) : (
        <div className="timeline">
          {(items as Evolution[]).map((e) => (
            <article key={e.id} className="evolution">
              <div className="evolution-date">
                <Icon name="dna" />
                <time dateTime={e.at}>{formatDate(e.at)} JST</time>
                <span>誕生から{e.ageDays}日</span>
              </div>
              <div className="evolution-body">
                <div className="evolution-images">
                  <div>
                    <Creature gene={e.before} still />
                    <span>BEFORE</span>
                  </div>
                  <span className="change-symbol">✦</span>
                  <div>
                    <Creature gene={e.after} still />
                    <span>AFTER</span>
                  </div>
                </div>
                <div>
                  <h2>{e.description}</h2>
                  <p>{e.observation}</p>
                  <small>
                    累計お世話 {e.total.toLocaleString()}回 · 素材 v
                    {e.after.assetVersion} / 描画 v{e.after.rendererVersion}
                  </small>
                </div>
              </div>
            </article>
          ))}
        </div>
      )}
      {busy && <Loading />}
      {!busy && !items.length && (
        <div className="empty-note">
          <Icon name="egg" />
          <p>
            {kind === "evolution"
              ? "最初の変化は、これから。卵にお世話をしてみよう。"
              : "最初のお世話を待っています。"}
          </p>
        </div>
      )}
      {next > 0 && (
        <button
          className="button load-more"
          disabled={busy}
          onClick={() => load(next)}
        >
          もっと前の記録を読む
        </button>
      )}
    </div>
  );
}
