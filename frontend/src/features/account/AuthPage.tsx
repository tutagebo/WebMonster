import React, { useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { api } from "../../api";
import { useApp } from "../../app/AppContext";
import { ErrorBox } from "../../components/ErrorBox";
import { Icon } from "../../Creature";

export function AuthPage({ register = false }: { register?: boolean }) {
  const { refresh, session } = useApp();
  const navigate = useNavigate();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  if (session.account)
    return (
      <div className="page narrow">
        <h1>おかえりなさい、{session.account.name}さん。</h1>
        <Link className="button" to="/me">
          研究員手帳を開く
        </Link>
      </div>
    );
  async function submit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setBusy(true);
    setError("");
    const fd = new FormData(e.currentTarget);
    try {
      await api(register ? "register" : "login", "POST", {
        email: fd.get("email"),
        password: fd.get("password"),
        name: register ? fd.get("name") : "",
      });
      await refresh();
      navigate("/me");
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  return (
    <div className="page narrow">
      <p className="eyebrow">RESEARCHER'S NOTEBOOK</p>
      <h1>{register ? "研究員になる。" : "おかえりなさい。"}</h1>
      <p>
        {register
          ? "自分たちの研究室をつくって、未知を育てよう。"
          : "手帳を開いて、研究の続きを。"}
      </p>
      <div className="form-window">
        <div className="window-title">
          <span>{register ? "研究員登録" : "ログイン"}</span>
          <Icon name="book" />
        </div>
        <form onSubmit={submit}>
          <ErrorBox message={error} />
          {register && (
            <label className="form-label">
              研究員の名前
              <input
                name="name"
                required
                maxLength={40}
                autoComplete="nickname"
                placeholder="名もなき研究員"
              />
            </label>
          )}
          <label className="form-label">
            メールアドレス
            <input
              type="email"
              name="email"
              required
              maxLength={254}
              autoComplete="email"
            />
          </label>
          <label className="form-label">
            パスワード
            <input
              type="password"
              name="password"
              required
              minLength={10}
              maxLength={72}
              pattern={"[\\x21-\\x7E]{10,72}"}
              title="10〜72文字の半角英数字・記号で入力してください（空白は使えません）。"
              aria-describedby="password-hint"
              autoCapitalize="none"
              spellCheck={false}
              autoComplete={register ? "new-password" : "current-password"}
            />
            <small id="password-hint">10〜72文字の半角英数字・記号（空白は使えません）</small>
          </label>
          {register && (
            <label className="consent">
              <input type="checkbox" required />
              <span>
                <Link to="/terms" target="_blank">
                  利用規約
                </Link>
                と
                <Link to="/privacy" target="_blank">
                  プライバシーポリシー
                </Link>
                に同意します
              </span>
            </label>
          )}
          <button className="button primary wide" disabled={busy}>
            {busy
              ? "接続しています…"
              : register
                ? "研究員として登録する"
                : "ログインする"}
          </button>
          <p className="form-switch">
            {register ? "すでに研究員の方は" : "はじめての方は"}{" "}
            <Link to={register ? "/login" : "/register"}>
              {register ? "ログイン" : "研究員登録"}
            </Link>
          </p>
        </form>
      </div>
      <p className="microcopy">
        お世話への参加は、登録しなくてもできます。
        <br />
        登録前のお世話ストックと回復タイマーは引き継がれます。
      </p>
    </div>
  );
}
