import { useEffect, useState, type ReactNode } from "react";
import { Link, NavLink, useLocation } from "react-router-dom";
import { Icon } from "../Creature";
import { Modal } from "../components/Modal";
import { useApp } from "./AppContext";

function ScrollReset() {
  const { pathname } = useLocation();
  const { session } = useApp();
  useEffect(() => {
    window.scrollTo(0, 0);
    const title =
      pathname === "/"
        ? "みんなの未知の研究室"
        : pathname === "/me"
          ? "研究員手帳"
          : pathname === "/login"
            ? "ログイン"
            : pathname === "/register"
              ? "研究員登録"
              : pathname.endsWith("/history")
                ? "成長の記録"
                : pathname.endsWith("/manage")
                  ? "研究室の管理"
                  : pathname === "/rooms/new"
                    ? "新しい研究室"
                    : "観察室";
    document.title = title + " | " + session.appName;
  }, [pathname, session.appName]);
  return null;
}

export function AppLayout({ children }: { children: ReactNode }) {
  const { session, reduced, toggleMotion } = useApp();
  const [settings, setSettings] = useState(false);
  return <>
    <ScrollReset />
    <a href="#main" className="skip-link">
      本文へ移動
    </a>
    <header className="site-header">
      <div className="header-inner">
        <Link className="brand" to="/">
          <Icon name="egg" />
          <span>
            {session.appName}
            <small>みんなの未知の研究室</small>
          </span>
        </Link>
        <nav aria-label="メインナビゲーション">
          <NavLink to="/rooms/observatory">公式研究室</NavLink>
          <NavLink to="/me">マイ研究室</NavLink>
        </nav>
        <div className="header-actions">
          <button
            className="icon-button"
            onClick={() => setSettings(true)}
            aria-label="表示設定"
          >
            <Icon name="gear" />
          </button>
          <Link
            className="account-button"
            to={session.account ? "/me" : "/login"}
          >
            <Icon name="user" />
            <span>{session.account ? "研究員手帳" : "ログイン"}</span>
          </Link>
        </div>
      </div>
    </header>
    <main id="main">
      {children}
    </main>
    <footer className="site-footer">
      <Link className="footer-logo" to="/">
        {session.appName}
      </Link>
      <p>まだ知らない姿に、また明日。</p>
      <div>
        <Link to="/terms">利用規約</Link>
        <Link to="/privacy">プライバシー</Link>
        <button className="text-button" onClick={() => setSettings(true)}>
          表示設定
        </button>
      </div>
      <small>ORIGINAL PIXEL LIFE · {new Date().getFullYear()}</small>
    </footer>
    {settings && (
      <Modal title="研究室の表示設定" close={() => setSettings(false)}>
        <label className="toggle">
          <input type="checkbox" checked={reduced} onChange={toggleMotion} />
          アニメーションを軽減する
        </label>
        <p>
          生命体の動きや演出を控えめにします。設定はこのブラウザに保存されます。
        </p>
        <div className="note">
          <Icon name="clock" />
          <p>
            お世話は{session.recoveryHours}時間ごとに1回分回復し、最大
            {session.stockLimit}回分まで溜まります。残りがあれば続けて使えます。
          </p>
        </div>
      </Modal>
    )}

  </>;
}
