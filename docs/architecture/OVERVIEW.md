# 構成と責務

MICHICAはReact / TypeScript / Vite、Go REST API、MySQL 8.4 LTS、Nginxで構成する共同育成ゲームです。
画像・フォントを同梱し、Redisや外部認証・画像生成サービスには依存しません。

```mermaid
flowchart LR
  Browser[ブラウザ] --> Nginx[Nginx :8080]
  Nginx --> UI[React / Canvas / PNG]
  Nginx --> API[Go REST API :8081]
  API --> Game[DB非依存の育成ルール]
  API --> DB[(MySQL 8.4)]
  DB --> Volume[mysql_data]
```

Composeでホストに公開するのはNginxのみです。APIとDBは内部ネットワークで接続し、DBを共有する複数APIでも育成状態を整合させます。
接続元IPの扱い、公開Origin、Cookieは [設定リファレンス](../reference/CONFIGURATION.md) を参照してください。

## Kubernetes 実行基盤

`res/main/k8s/` は共通 Web/API、MySQL・Ingress の Component、MICHICA 固有の環境設定、local / production overlay を管理します。単一ノード K3s 向けのビルド・イメージ取込・Secret 保持・配置は `res/main/start.sh` です。
Kubernetes では `frontend:80` → `backend:8081` → `db:3306` と接続し、DB は PVC を使用します。公開入口と設定は [Kubernetes 手順](../../res/main/README.md) を参照してください。

## フロントエンド

| 配置 | 担当 |
|---|---|
| `src/main.tsx` | ReactとBrowserRouterの起動、CSS読込 |
| `src/App.tsx` | ルートと画面の対応 |
| `src/app/AppContext.tsx` | セッション取得・再試行、CSRF設定、表示設定 |
| `src/app/AppLayout.tsx` | ヘッダー・フッター・設定ダイアログ、画面遷移時のタイトル |
| `src/features/home/` | 入口と公式研究室プレビュー |
| `src/features/rooms/` | 観察室、育成、作成・管理、招待 |
| `src/features/rooms/useRoomCare.ts` | 定期取得・フォーカス復帰・サーバー時計補正・回復・育成送信 |
| `src/features/history/` | 育成・進化履歴の切替、カーソルによる追加取得 |
| `src/features/account/` | 登録・ログイン・研究員手帳 |
| `src/features/legal/` | 既存の規約・プライバシー表示 |
| `src/components/` | 複数画面で使うダイアログ・描画シーン・記録行・状態表示 |
| `src/Creature.tsx` | Canvas合成・生命体の描画、素材アイコン |
| `src/api.ts` / `src/types.ts` | JSON通信・CSRF・通信エラーと公開型 |
| `src/lib/formatDate.ts` | JSTの日付表示 |

依存の向きは画面→共通部品・共通通信です。共通部品から画面をimportしません。画面固有の状態はその機能内に保持します。
APIが育成の正本で、画面のタイマーは残時間表示と再取得のきっかけだけを担当します。

`src/styles.css` はCSSの入口です。`styles/` に基礎、共通枠、ホーム、研究室、履歴、フォーム、アカウント、規約、ダイアログ、フッター、動き、レスポンシブを分けています。
元のCSS順序を維持しており、末尾の `responsive.css` には画面幅・モーション設定による上書きがあります。新しいルールは対象のファイルへ追加し、PCとモバイルの両方でカスケードを確認してください。

## バックエンド

| 配置 | 担当 |
|---|---|
| `cmd/server` | 環境変数、依存の接続、HTTP起動・終了 |
| `cmd/healthcheck` / `cmd/maintenance` | ヘルス確認 / 期限切れ運用データの削除 |
| `internal/api/server.go` / `router.go` | HTTPハンドラー・共通ヘッダー / API振分けとOrigin/CSRF検証 |
| `internal/api/http.go` / `tokens.go` | JSON入出力・入力検証 / トークンとハッシュ |
| `internal/api/session.go` / `auth.go` | 匿名識別・Cookie・セッションロック / 登録・ログイン・使用分統合 |
| `internal/api/ratelimit.go` | MySQLを共有する接続元別レート制限 |
| `internal/api/rooms.go` / `care.go` | 研究室・参加情報のロックと取得 / 育成トランザクション |
| `internal/api/room_management.go` / `history.go` | 作成・管理・お気に入り・一覧 / 公開履歴 |
| `internal/api/og.go` | v1素材合成・OGP PNG・研究室別HTML |
| `internal/game/types.go` / `state.go` | 遺伝子・行動・状態の型 / 初期化・コピー・遺伝子検証 |
| `internal/game/stock.go` / `clock.go` | 回復・消費・統合 / JST日付 |
| `internal/game/actions.go` / `evolution.go` | 解放条件・4択抽選 / 成長・部分変異 |
| `internal/store/store.go` | DB接続・接続プール・初期化失敗時の解放 |
| `internal/store/bootstrap.go` / `stock.go` | 排他付きスキーマ初期化・初期データ同期 / 旧形式からの移行 |
| `internal/store/actions.go` | JSONカタログの読込と検証 |

Goパッケージは既存の `api` / `game` / `store` を維持します。HTTPの認可とDB更新が一体の処理は、現在はAPI内に置いてトランザクション境界を明確にしています。
バッチや別の入口から同じ処理を使う必要が出た時点で、トランザクション単位のサービスを抽出します。

## 維持するゲーム仕様

参加者×研究室ごとに最大4回分。初回は満タンで、4時間ごとに1回ずつ回復します。残数があれば続けて使え、日次上限や午前0時リセットはありません。
満タンになると回復が止まり、次の消費から新しいタイマーを始めます。途中の消費・閲覧で進行中のタイマーは延ばしません。

届く選択肢は重複なしの4つで、負または未知の刺激を含みます。提示セットと当時の定義をDBに保存し、再読込や再起動で変えません。
公開型 `PublicAction` に内部分類・効果・重み・解放条件を含めません。セットIDとアクションIDを検証し、一度だけ消費します。

3回で孵化し、その後は最近の傾向・経過時間・偶然で身体の一部を変えます。累計と有界・減衰する傾向を分離し、成長上限・死亡・最終進化を設けません。
変化の最短間隔は6時間で、多人数のお世話の寄与を逓減します。7日を超えて放置すると休眠表示になり、お世話で戻ります。

進化履歴に前後の遺伝子・素材バージョン・描画バージョンを残します。既存のv1素材と描画規則を上書きしません。
DBの詳細は [DATA](DATA.md)、追加手順は [CONTRIBUTING](../development/CONTRIBUTING.md) にあります。
