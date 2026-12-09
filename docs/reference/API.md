# APIリファレンス

APIの正本は [router.go](../../backend/internal/api/router.go)、公開型は [types.ts](../../frontend/src/types.ts) とGoのレスポンス定義です。
以下は現在の入口です。ベースパスは `/api`。JSONの日時はサーバーのUTC時刻で返します。

## セッションと通信

最初に `GET /api/session` を呼びます。未参加のブラウザには匿名ユーザー・セッションを作成し、HttpOnlyの `michica_session` Cookieを発行します。
更新系は同じCookie、正確な `Origin`、取得済みの `X-CSRF-Token`、JSON本文を送ります。登録・ログイン後はセッションを再取得してCSRFを更新します。
フロントからは `api.ts` を利用します。APIレスポンスは `Cache-Control: no-store`（healthを除く）です。研究室のGETも回復状態や選択肢を永続化するため、共有キャッシュを設けません。

| メソッド・パス | 条件 / 動作 | 成功時 |
|---|---|---|
| `GET /health` | DB疎通。セッション不要 | 200 `{"status":"ok"}`。DB不通は503 |
| `GET /session` | 匿名可。セッション情報取得 | 200 `Session` |
| `POST /register` | 匿名から研究員登録。同じIDを維持 | 201 `{"ok":true}` |
| `POST /login` | 既存アカウントへ認証・使用分統合 | 200 `{"ok":true}` |
| `POST /logout` | 認証解除。育成識別を維持 | 200 `{"ok":true}` |
| `GET /me` | ログイン必須。所有・お気に入り研究室 | 200 `MyRoom[]` |
| `POST /rooms` | ログイン必須。所有は最大20室 | 201 `{"id":"…"}` |
| `GET /rooms/{id}` | 匿名可。観察室と現在の4択 | 200 `Room` |
| `PATCH /rooms/{id}` | 所有者のみ。看板情報変更 | 200 `{"ok":true}` |
| `POST /rooms/{id}/care` | 匿名可。提示済みセットを1回消費 | 200 `{reaction,animation,mutation,share}` |
| `GET /rooms/{id}/history` | 匿名可。`kind=evolution` または `care`、`before`でページ送り | 200 `{items,next}` |
| `POST /rooms/{id}/favorite` | ログイン必須。追加 | 200 `{"ok":true}` |
| `DELETE /rooms/{id}/favorite` | ログイン必須。解除 | 200 `{"ok":true}` |

公式研究室IDは `observatory`。APIの `official` は同じ研究室を示す互換エイリアスです。
履歴は1回20件で、`next=0` なら続きはありません。`next` を次の `before` として渡します。

## 入力と公開データ

- 登録・ログイン：`{email,password,name}`。登録名は1〜40文字、有効なメールは254文字以内。パスワードは10〜72文字のASCII 0x21〜0x7E（空白を除く半角英数字・記号）。ログイン時のnameは未使用です。
- 研究室作成・管理：`{name,creatureName,description}`。前後空白を除去し、研究室名1〜60文字、生命体名1〜40文字、説明0〜600文字。
- 育成：`{offerId,actionId}`。取得済みの4択から1つだけを指定。残りの選択肢も無効になります。
- JSON入力：サイズ上限8192バイト、未知フィールドや複数のJSON値を拒否。
- `Room.allowance`：`{remaining,limit,ready,nextAt}`。`nextAt` は満タンならnull。残数がある間はタイマー中でも育成可能です。
- 公開アクション：`{id,name,description,icon,animation}`。内部効果・分類を含めません。

## エラー

本文は `{"error":"表示用メッセージ"}`。フロントの `APIError` はHTTPステータスとメッセージを保持します。

| ステータス | 主な意味 |
|---|---|
| 400 / 415 | 入力不正 / JSON以外 |
| 401 | ログインが必要、資格情報不一致、更新済みセッション |
| 403 | Origin/CSRF不一致、管理権限なし |
| 404 | 研究室・経路がない |
| 409 | 消費済み・別セット、ストックなし、重複登録、作成上限、セッション競合 |
| 429 | APIまたは認証レート制限 |
| 500 | 内部エラー。レスポンスにDB詳細を出さない |

## API以外の配信

`GET /og/{roomId}.png` は1200×630の現在の共有画像です。`GET /rooms/{roomId}` は研究室別OGPを含むHTMLを返します。
Nginx自身の疎通は `/nginx-health`、アプリとDBの疎通は `/api/health` で確認します。共有画像・HTMLの経路はNginx経由でも検証してください。
