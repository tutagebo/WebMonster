import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { api } from "../../api";
import { useApp } from "../../app/AppContext";
import { ErrorBox } from "../../components/ErrorBox";
import { Loading } from "../../components/Loading";
import { Scene } from "../../components/Scene";
import { Icon } from "../../Creature";
import type { Room } from "../../types";

export function HomePage() {
  const [room, setRoom] = useState<Room>();
  const [error, setError] = useState("");
  useEffect(() => {
    api<Room>("rooms/observatory")
      .then(setRoom)
      .catch((e) => setError(e.message));
  }, []);
  return (
    <div className="page home">
      <section className="home-hero">
        <div className="hero-copy">
          <p className="eyebrow">A LITTLE UNKNOWN, TOGETHER.</p>
          <h1>
            小さな未知を、
            <br />
            いっしょに。
          </h1>
          <p className="hero-description">
            みんなで育てる、ひとつの生命。
            <br />
            かわいくなる？ ふしぎになる？
            <br />
            未来の姿は、まだ誰も知らない。
          </p>
          <Link className="button primary" to="/rooms/observatory">
            <Icon name="egg" />
            公式研究室でお世話する
          </Link>
          <p className="microcopy">登録不要・すぐに参加できます</p>
        </div>
        <div className="hero-window">
          <div className="window-title">
            <span>はじまりの研究室</span>
            <span className="window-dots">■ ■ ×</span>
          </div>
          {room ? (
            <Scene gene={room.gene} sleep={room.dormant} />
          ) : error ? (
            <ErrorBox message={error} />
          ) : (
            <Loading />
          )}
          <div className="hero-window-bottom">
            <span>みんなの「次は？」が、この子を変える。</span>
            <Icon name="dna" />
          </div>
        </div>
      </section>
      <section className="intro-strip">
        <div>
          <Icon name="heart" />
          <p>
            <strong>最大{useApp().session.stockLimit}回分、溜められる。</strong>
            <span>ちょっとの時間が、進化のきっかけ。</span>
          </p>
        </div>
        <div>
          <Icon name="box" />
          <p>
            <strong>届く選択肢は、4つ。</strong>
            <span>気になるひとつを、選んでみよう。</span>
          </p>
        </div>
        <div>
          <Icon name="share" />
          <p>
            <strong>URLが、研究室の合鍵。</strong>
            <span>友だちと、同じ未知を育てよう。</span>
          </p>
        </div>
      </section>
      <section className="home-bottom">
        <div>
          <p className="eyebrow">NO FINAL FORM.</p>
          <h2>正解の育て方は、ありません。</h2>
          <p>
            なでても、びっくりさせても、謎のキノコをあげても。
            <br />
            ひとつひとつの選択が、この子だけの歴史になります。
            <br />
            進化に終わりはありません。休んだって、大丈夫。
          </p>
          <Link className="button" to="/rooms/new">
            <Icon name="room" />
            自分たちの研究室をつくる
          </Link>
        </div>
        <div className="field-note">
          <span className="tape" />
          <Icon name="book" />
          <h3>研究員へのメモ</h3>
          <p>
            いい子に育てようと
            <br />
            しなくても、いいんです。
            <br />
            どんな変化も、発見だから。
          </p>
          <small>— MICHICA LAB.</small>
        </div>
      </section>
    </div>
  );
}
