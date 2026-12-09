import { Link } from "react-router-dom";
import { Icon } from "../Creature";

export function LoginPrompt() {
  return (
    <div className="page narrow">
      <Icon name="book" />
      <h1>あなただけの研究員手帳。</h1>
      <p>
        研究室の作成・管理とお気に入りの保存には、研究員登録が必要です。お世話は登録なしで参加できます。
      </p>
      <div className="form-actions">
        <Link className="button primary" to="/register">
          研究員登録
        </Link>
        <Link className="button" to="/login">
          ログイン
        </Link>
      </div>
      <Link to="/rooms/observatory">公式研究室を見にいく</Link>
    </div>
  );
}
