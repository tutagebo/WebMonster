import { useEffect, useState } from "react";
import { Link, useParams } from "react-router-dom";
import { api } from "../../api";
import { useApp } from "../../app/AppContext";
import { CareRow } from "../../components/CareRow";
import { ErrorBox } from "../../components/ErrorBox";
import { Loading } from "../../components/Loading";
import { Modal } from "../../components/Modal";
import { Scene } from "../../components/Scene";
import { Icon } from "../../Creature";
import { ShareModal } from "./ShareModal";
import { useRoomCare } from "./useRoomCare";

export function RoomPage() {
  const { roomId = "observatory" } = useParams();
  const { session } = useApp();
  const { room, error, setError, busy, reaction, result, seconds, reload, care } = useRoomCare(roomId);
  const [share, setShare] = useState(false);
  const [help, setHelp] = useState(false);
  useEffect(() => {
    if (room) document.title = room.name + " | " + session.appName;
  }, [room?.name, session.appName]);
  if (!room)
    return (
      <div className="page">
        {error ? (
          <>
            <ErrorBox message={error} />
            <Link to="/">入口に戻る</Link>
          </>
        ) : (
          <Loading />
        )}
      </div>
    );
  const hours = String(Math.floor(seconds / 3600)).padStart(2, "0"),
    minutes = String(Math.floor((seconds % 3600) / 60)).padStart(2, "0"),
    secs = String(seconds % 60).padStart(2, "0");
  return (
    <div className="page room-page">
      <div className="breadcrumbs">
        <Link to="/">研究所の入口</Link>
        <span>/</span>
        <span>{room.official ? "公式研究室" : "みんなの研究室"}</span>
      </div>
      <div className="room-heading">
        <div>
          <p className="eyebrow">
            {room.official ? "PUBLIC LABORATORY" : "OUR LITTLE LABORATORY"}
          </p>
          <h1>{room.name}</h1>
          <p>{room.description}</p>
        </div>
        <div className="room-tools">
          <button
            className={
              "icon-button favorite " + (room.favorite ? "selected" : "")
            }
            aria-label={
              room.favorite ? "お気に入りから外す" : "お気に入りに保存"
            }
            onClick={async () => {
              if (!session.account) {
                setError("お気に入りの保存にはログインが必要です。");
                return;
              }
              try {
                await api(
                  `rooms/${room.id}/favorite`,
                  room.favorite ? "DELETE" : "POST",
                );
                await reload();
              } catch (e) {
                setError((e as Error).message);
              }
            }}
          >
            <Icon name="star" />
          </button>
          {room.owner && (
            <Link
              className="icon-button"
              to={`/rooms/${room.id}/manage`}
              aria-label="研究室の管理"
            >
              <Icon name="gear" />
            </Link>
          )}
          <button className="button small" onClick={() => setShare(true)}>
            <Icon name="share" />
            招待する
          </button>
        </div>
      </div>
      <ErrorBox message={error} />
      <a className="mobile-care-shortcut" href="#care">
        <Icon name="hand" />
        <strong>
          {room.allowance.ready ? "お世話をする" : "回復時間を確認"}
        </strong>
        <span>残り {room.allowance.remaining} 回</span>
      </a>
      <div className="room-grid">
        <section className="habitat">
          <div className="window-title">
            <span>
              <Icon name="eye" />
              いまの観察室
            </span>
            <span>LIVE</span>
          </div>
          <Scene gene={room.gene} reaction={reaction} sleep={room.dormant} />
          <div className="specimen-info">
            <div>
              <span className="specimen-caption">UNKNOWN LIFE</span>
              <h2>{room.creatureName}</h2>
            </div>
            <span className="age-badge">
              誕生から <strong>{room.ageDays}</strong> 日
            </span>
          </div>
          <div className="observation" aria-live="polite">
            <span className="observation-label">
              <Icon name="book" />
              観察メモ
            </span>
            <p>
              {room.dormant
                ? "すやすや休眠中。お世話をすると、また目を覚まします。"
                : room.observation}
            </p>
          </div>
          <div className="specimen-stats">
            <span>
              みんなのお世話 <strong>{room.total.toLocaleString()}</strong> 回
            </span>
            <span>
              姿の変化 <strong>{room.gene.mutations.toLocaleString()}</strong>{" "}
              回
            </span>
          </div>
        </section>
        <section className="care-panel" id="care" tabIndex={-1}>
          <div className="care-heading">
            <h2>
              <Icon name="hand" />
              お世話のストック
            </h2>
            <button
              className="help-button"
              aria-label="お世話のルール"
              onClick={() => setHelp(true)}
            >
              ?
            </button>
          </div>
          <div className="energy">
            <div
              className="hearts"
              aria-label={`お世話ストック残り${room.allowance.remaining}回`}
            >
              {Array.from({ length: room.allowance.limit }, (_, i) => (
                <Icon
                  key={i}
                  name="heart"
                  className={i >= room.allowance.remaining ? "spent" : ""}
                />
              ))}
            </div>
            <span>
              残り <strong>{room.allowance.remaining}</strong> /{" "}
              {room.allowance.limit} 回
            </span>
          </div>
          <div
            className={"care-status " + (room.allowance.ready ? "ready" : "")}
          >
            <Icon name={room.allowance.ready ? "star" : "clock"} />
            <div>
              <strong>
                {room.allowance.ready ? "お世話できます" : "ストックを回復しています"}
              </strong>
              <span>
                {room.allowance.nextAt
                  ? "次の1回分まで"
                  : "ストックは満タンです"}
              </span>
            </div>
            {room.allowance.nextAt && (
              <b className="countdown" aria-label={`次の1回分まで${hours}時間${minutes}分${secs}秒`}>
                {hours}:{minutes}:{secs}
              </b>
            )}
          </div>
          {room.allowance.ready ? (
            <>
              {result && <p className="care-feedback" role="status">{result.reaction}</p>}
              <div className="choice-caption">
                <span>この子に、何をしてあげる？</span>
                <span>CHOOSE ONE</span>
              </div>
              <div className="choices">
                {room.choices.map((a) => (
                  <button
                    key={a.id}
                    className="action-card"
                    disabled={busy}
                    onClick={() => care(a.id)}
                  >
                    <Icon name={a.icon} />
                    <strong>{a.name}</strong>
                    <span>{a.description}</span>
                  </button>
                ))}
              </div>
              <p className="choice-footnote">
                {busy
                  ? "生命体の反応を観察しています…"
                  : "選べるのはひとつだけ。どんな反応をするかな。"}
              </p>
            </>
          ) : (
            <div className="resting">
              <Icon name="moon" />
              <h3>
                {result ? "お世話、ありがとう。" : "待つ時間も、育つ時間。"}
              </h3>
              <p aria-live="polite">
                {result?.reaction ||
                  "みんなの観察記録を読んだり、友だちを研究室に招待してみよう。"}
              </p>
              <Link className="button small" to={`/rooms/${room.id}/history`}>
                <Icon name="book" />
                成長の記録を読む
              </Link>
            </div>
          )}
          {result?.share && (
            <div className="discovery">
              <Icon name="dna" />
              <div>
                <strong>新しい発見！</strong>
                <p>
                  {result.mutation ||
                    "いっしょに過ごした時間が、また少し増えました。"}
                </p>
                <button className="text-button" onClick={() => setShare(true)}>
                  この姿を友だちに見せる
                </button>
              </div>
            </div>
          )}
          <div className="care-rule">
            <Icon name="clock" />
            <p>
              {session.recoveryHours}時間ごとに1回分回復。最大{room.allowance.limit}回分まで。
              <br />
              ストックがある間は、続けてお世話できます。
            </p>
          </div>
        </section>
      </div>
      <section className="recent-section">
        <div className="section-heading">
          <h2>
            <Icon name="book" />
            みんなの観察ノート
          </h2>
          <Link to={`/rooms/${room.id}/history`}>成長・進化の記録</Link>
        </div>
        {room.recent.length ? (
          <div className="recent-list">
            {room.recent.map((c) => (
              <CareRow key={c.id} care={c} />
            ))}
          </div>
        ) : (
          <div className="empty-note">
            <Icon name="egg" />
            <p>
              まだ、まっさらな観察ノート。
              <br />
              最初のお世話が、この子の歴史になります。
            </p>
          </div>
        )}
      </section>
      {share && <ShareModal room={room} close={() => setShare(false)} />}
      {help && (
        <Modal title="お世話のルール" close={() => setHelp(false)}>
          <p>
            この研究室のお世話は、最大{room.allowance.limit}回分まで溜まります。
            初めての参加では満タンで始まり、残りがあれば続けて使えます。
          </p>
          <p>
            満タンでなくなると{session.recoveryHours}時間ごとに1回分ずつ回復します。
            途中でお世話をしてもタイマーは延びません。満タンになったら回復は止まり、次に使ったときから再び始まります。
            日付が変わっても残数やタイマーはリセットされません。
          </p>
          <p>
            選択肢は、あなたに届いた4つだけ。ページを開き直しても変わりません。どの選択にも、この子なりの未来があります。
          </p>
        </Modal>
      )}
    </div>
  );
}
