> このディレクトリは元の PowerID 用です。MICHICA の API・データ形式には未移植で、MICHICA の検証結果には使いません。現在の起動手順は [res/main](../README.md) を参照してください。

# PowerID 負荷測定

ComposeとK3sの条件を揃える場合は [比較実験用構成](../../comparison/README.md) を使います。サーバーPC上で共通条件を準備し、このランナーを呼び出せます。

120秒・10/50/100 req/s・各3回を両環境でまとめて測る場合は、`bash res/comparison/suite.sh all` を使います。切り替えを含む実行条件・準備済み設定の更新方法は上記リンクを参照してください。環境・負荷・試行番号を付けた結果と `index.tsv` を保存します。

TypeScript の k6 スクリプトです。公開GETまたは認証付きの履歴GETを、指定したレートで送ります。測定中にアプリのデータを書き換えません。
1 iteration = 1 HTTP request なので RATE は目標リクエスト数/秒です。同時利用人数ではありません。

## 実行環境

[k6 の公式インストール手順](https://grafana.com/docs/k6/latest/set-up/install-k6/)で k6 を導入してください。
TypeScript を直接実行できる k6 v0.57 以降が必要です。動作確認バージョンは v2.4.0 です。
実行に Node.js・npm・事前ビルドは不要です。npm は任意の型検査にだけ使います。

## 最初の測定

アプリの起動と管理画面での動作確認後、リポジトリのルートから実行します。

```bash
# 5 リクエスト/秒、1分間。start.sh の port-forward を別ターミナルで維持する
bash res/main/loadtest/run.sh

# 短い疎通確認
RATE=1 DURATION=10s bash res/main/loadtest/run.sh

# 検証先 URL を指定し、20 リクエスト/秒、5分間
BASE_URL=https://test.example.com RATE=20 DURATION=5m bash res/main/loadtest/run.sh
```

別PCから負荷を送ると、ミニPCに負荷生成処理のCPU・メモリ使用量が混ざりません。
start.sh の 8088 番はミニPCの localhost にだけ待ち受けるため、ミニPCのIP:8088へ直接は接続できません。
手元PCで次の SSH トンネルを維持すると、そのPCの localhost:8088 経由で測れます。接続先は置き換えてください。

```bash
ssh -N -L 8088:127.0.0.1:8088 user@MINIPC_IP
```

この場合、結果は SSH と kubectl port-forward の経路を含みます。Ingress を測る場合と分けて記録してください。
フロントの測定は HTML 1リクエストのみで、画像・JavaScript の取得やブラウザ描画は行いません。

## CPU・メモリと割り当て設定を一緒に記録する

LinuxでPython 3を使います。追加のPythonパッケージやNode.jsは不要です。`RESOURCE_TARGET` で記録対象を明示してください。未指定時は従来どおりHTTP負荷試験だけを実行します。

```bash
# K3s/main。start.sh のport-forwardを維持する
RESOURCE_TARGET=k8s BASE_URL=http://127.0.0.1:8088 \
  RATE=10 DURATION=1m bash res/main/loadtest/run.sh

# Compose
RESOURCE_TARGET=compose BASE_URL=http://127.0.0.1:18088 \
  RATE=10 DURATION=1m bash res/main/loadtest/run.sh

# k3s-simple のNamespaceを測る場合
RESOURCE_TARGET=k8s RESOURCE_NAMESPACE=powerid-k3s \
  RATE=10 DURATION=1m bash res/main/loadtest/run.sh
```

URLから実行基盤を自動判定しません。`BASE_URL` と `RESOURCE_TARGET` / Namespace / Composeプロジェクトが同じ対象を指していることを確認してください。

K3sが同じPCにある場合は、ローカルのkubeconfigとAPIに接続します。一般ユーザーでは最初にsudo認証を行い、取得中のコマンドは `sudo -n` で実行します。K3sがない場合は通常の `kubectl` を使います。KubernetesのMetrics API（metrics-server）と、対象NamespaceのPod・Deployment・StatefulSet、Node情報・メトリクスを読める権限が必要です。取得できない場合は負荷試験を開始せず、エラーにします。

Composeは実行中のコンテナをプロジェクトラベルで選びます。このリポジトリの既定名は `binbin-muscle-club` です。コンテナにアクセスできるDocker CLIとCompose v2が必要です。`compose config --no-interpolate --no-env-resolution` を使うので、K3sの認証情報を再利用して起動したComposeも、記録のために再度 `--env-file` を渡す必要はありません。

### 記録する内容

| 対象 | 使用量の時系列 | 開始・終了時の設定 |
| --- | --- | --- |
| K8s | Namespace内のコンテナ、配置先NodeのCPU・メモリ | Deployment/StatefulSetのレプリカ数、各コンテナとinit containerのrequests/limits、実Podの設定・イメージID・再起動回数、Nodeのcapacity/allocatable |
| Compose | プロジェクト内の実行中コンテナのCPU・メモリ | YAMLのCPU/メモリ設定・deploy.resources、実コンテナのCPU quota・メモリ上限・予約値・CPU shares/cpuset・イメージID・再起動回数、DockerホストのCPU数・メモリ容量 |
| 負荷生成PC | Linux全体のCPU、使用/利用可能メモリ、swap、I/O待ち割合 | CPUモデル・論理CPU数・CPU affinity・メモリ容量 |

コンテナCPUはコア数に揃えます。`0.1` は100m、`1.0` は論理CPU 1コア分です。DockerのCPU 100%はこの表記の1.0に相当します。負荷生成PC全体のCPU割合は `cpuPercentOfMachine`（PC全体で100%）として別に記録します。

メモリはバイト数で保存し、画面にはMiBで平均・最大を表示します。K8sはworking set、DockerはCLIのキャッシュ差引き後の値です。両者の算出方法は完全には一致しません。Composeの `effectiveCpuLimitCores` / `effectiveMemoryLimitBytes` が `null` なら、そのコンテナにCPU時間quota / メモリ上限が明示されていません。CPU sharesは相対的な重みで、CPU上限とは別の項目です。cpusetなどの設定は `hostConfig` に保持します。

負荷生成PCの使用量にはk6や記録処理、同じPCの他プロセスも含まれます。別PCから実行する場合、この欄はサーバー全体の使用量ではありません。K8sのNode使用量は接続先クラスタ、Composeのコンテナ使用量とDockerホスト容量は接続先Docker daemonのものです。

環境変数、Secret、Pod annotation、Compose設定全体、`docker inspect` 全体は保存しません。必要な項目だけを抽出します。

### 保存先と集計

同じ実行IDで以下を `res/main/.local/loadtest/` に保存します。

```text
<実行ID>.json             # 従来のk6結果 + resourceRecordingで下記ファイルへ紐づけ
<実行ID>.resources.json   # 開始・終了時の割り当て、使用量の平均・最大、収集状態・エラー
<実行ID>.samples.jsonl    # 取得時刻ごとのCPU・メモリ、メトリクスの元の時刻・window
<実行ID>.conditions.json  # 比較用ランナー利用時の共通条件のコピー
```

単独実行で保存先を指定する場合は `LOADTEST_RESULT_DIR`、ファイル名の拡張子前を指定する場合は `LOADTEST_RESULT_NAME` を使います。名前は英数字から始まる英数字・`.`・`_`・`-`に限定し、既存の結果は上書きしません。一括測定スクリプトはこの仕組みで名前を揃えています。

ファイルは権限600で保存します。`resources.json` の `allocationStart` / `allocationEnd` が割り当て設定、`aggregates` がコンテナ・Node・負荷生成PCごとの集計です。K8sのrequests/limitsは元の値と正規化したCPUコア数・メモリバイト数を両方保持します。Composeの `declaredServiceResources` は環境変数の展開前の記述、`containers[].hostConfig` はDockerに実際に適用された値です。

既定の取得間隔は5秒です。K8sのCPUはMetrics APIの `window` 内の平均値で、API側の更新間隔より細かくポーリングしても独立した測定値は増えません。集計では、負荷開始以前のK8s測定値と、同じコンテナ/Nodeの同一時刻の重複値を除きます。負荷開始前の確認用サンプルも平均・最大には含めません。

平均は取得値の単純平均、最大は取得できた値の最大です。瞬間的なピークを保証するものではありません。取得に時間がかかる場合は設定間隔を超えるため、実際の取得時刻と `collectionSeconds` も記録します。

収集が途中で失敗した場合や、試験が短すぎて新しいK8sメトリクスがない場合は `status: partial` として記録します。k6が成功していても、その場合の終了コードは2です。k6の失敗コード（例: 99）や中断コードは優先してそのまま返します。`passed: true` と資源収集の成否は別々に確認してください。

### 資源収集の設定

| 変数 | 既定値 | 意味 |
| --- | --- | --- |
| RESOURCE_TARGET | none | none / k8s / compose |
| RESOURCE_INTERVAL | 5 | 取得間隔の目安（秒）。1以上 |
| RESOURCE_NAMESPACE | powerid-local | K8sの測定対象Namespace |
| RESOURCE_KUBECTL | ローカルK3s、なければkubectl | kubectlコマンドと引数。シェル構文は実行しない |
| RESOURCE_COMPOSE_PROJECT | COMPOSE_PROJECT_NAME、なければComposeファイルのname | 稼働中のComposeプロジェクト名 |
| RESOURCE_COMPOSE_FILE | リポジトリのcompose.yaml | 割り当て設定を読むComposeファイル |
| RESOURCE_DOCKER | docker | Dockerコマンドと引数 |

これらは `k6 -e` ではなく、上の例のようにシェルの環境変数として指定します。Docker contextやkubectl contextを指定する場合も、負荷を送る接続先と一致させてください。

```bash
RESOURCE_TARGET=k8s RESOURCE_NAMESPACE=powerid-local \
  RESOURCE_KUBECTL='kubectl --context research' \
  RATE=50 DURATION=3m bash res/main/loadtest/run.sh
```

参考: [KubernetesのMetrics API](https://kubernetes.io/docs/tasks/debug/debug-cluster/resource-metrics-pipeline/)、[Docker stats](https://docs.docker.com/reference/cli/docker/container/stats/)、[Compose config](https://docs.docker.com/reference/cli/docker/compose/config/)。

## 負荷の種類

| WORKLOAD | 内容 |
|---|---|
| events（既定） | GET /api/v1/events。APIからMySQLへの一覧クエリを含む |
| frontend | GET /。NginxのHTML配信 |
| mixed | events を4回、frontend を1回の割合で繰り返す |
| history | 複数ユーザーの参加集計・参加履歴・運動集計・運動記録を読み出す |

```bash
WORKLOAD=mixed RATE=10 DURATION=5m bash res/main/loadtest/run.sh

# 同じ条件のデータで段階的に測る。基準を満たさなかったらそこで止める
for rate in 1 5 10 20 50; do
  RATE="$rate" DURATION=5m bash res/main/loadtest/run.sh || break
done
```

イベント0件の測定は空の一覧処理です。実際に近いデータ件数を用意し、変更前後で件数を揃えてください。
公開シナリオにはログイン・認証済み操作は含まれません。全シナリオで書き込み・メール送信を行いません。

## 中規模データでCompose / K3sを各3回比較する

事前に [データ生成](../../testdata/README.md) で、ComposeとK3sの各DBへユーザー1,000人・90日・10イベント・シード42・同じ基準日のデータを投入し、各DB用のセッションJSONを発行します。生成レコード合計は278,313件です。小規模が投入済みの場合も `seed.py --reset` で同じDBを中規模に作り直せます。`--reset --sessions-file PATH` を併用すれば、セッションJSONも同じパスで更新できます。再生成中は測定を停止し、更新後のファイルを使って再開してください。

`history` は1リクエストごとにユーザーを切り替え、一巡するまで同じユーザーに戻りません。参加集計・基準月の参加履歴・全期間の運動集計・運動記録の4種類を順に読み、一巡ごとにユーザーに割り当てるAPIをずらします。ユーザーID・メール・トークンをメトリクスのタグや測定結果へ保存しません。JSON内のデータ条件・反復番号・実験ラベルは保存します。期限切れ・不正なセッションファイルは開始前に拒否します。

```bash
# Composeのみ起動した条件。URLとプロジェクト名を実環境に合わせる
RESOURCE_TARGET=compose BASE_URL=http://127.0.0.1:8088 \
  WORKLOAD=history SESSIONS_FILE="$PWD/res/main/.local/loadtest/compose-sessions.json" \
  EXPERIMENT_LABEL=compose-medium RATE=20 DURATION=5m \
  bash res/main/loadtest/repeat.sh

# K3sのみ起動した条件。start.shのport-forwardを維持する
RESOURCE_TARGET=k8s RESOURCE_NAMESPACE=powerid-local BASE_URL=http://127.0.0.1:8088 \
  WORKLOAD=history SESSIONS_FILE="$PWD/res/main/.local/loadtest/k3s-sessions.json" \
  EXPERIMENT_LABEL=k3s-medium RATE=20 DURATION=5m \
  bash res/main/loadtest/repeat.sh
```

負荷生成を同じ物理PCで行う場合は、比較対象を順番に測り、k6の設定・他プロセスの稼働状態・CPU/メモリ割り当て・データ条件を揃えます。負荷生成側の使用量も記録されるため、コンテナの使用量と区別してください。上のK3s経路にはport-forwardの負荷が含まれ、Composeの公開ポートとは経路が異なります。基盤差の評価では経路を揃えるか、この差を条件として記録してください。ウォームアップを行う場合は両構成で同じ方法と時間にし、本測定とは別の実行IDにします。

既定は3回で、`REPEATS` で変更できます。各回を個別のJSONとして保存し、失敗した回で停止します。結果JSONの `configuration.repeatIndex` / `repeatCount` / `experimentLabel` で識別します。各回の平均応答時間・p95・実測RPS・エラー率、CPUとメモリの平均/最大を比較します。各回のp95を平均しても全リクエストを合算したp95にはなりません。

ログインAPIの性能はこのシナリオに含めません。事前発行したセッションで認証処理と履歴読み出しを測ります。集計結果が投入条件と一致しない場合も検証失敗とするため、測定中にテストユーザーの参加・運動履歴を編集しないでください。

## 調整できる環境変数

| 変数 | 既定値 | 意味 |
|---|---|---|
| BASE_URL | http://127.0.0.1:8088 | 接続先。認証情報・クエリ・フラグメントは指定しない |
| WORKLOAD | events | events / frontend / mixed / history |
| RATE | 5 | 目標リクエスト数/秒。正の整数 |
| DURATION | 1m | 測定時間 |
| REQUEST_TIMEOUT | 5s | 1リクエストのタイムアウト |
| PRE_ALLOCATED_VUS | 20 | 最初に確保する仮想ユーザー数 |
| MAX_VUS | 200 | 仮想ユーザー数の上限。PRE_ALLOCATED_VUS 以上 |
| P95_MS | 500 | 成功応答のp95上限。ms単位 |
| MAX_ERROR_RATE | 0.01 | HTTP失敗・レスポンス検証失敗の許容率 |
| SESSIONS_FILE | 未指定 | history必須。seed.pyで発行したセッションJSONの絶対パス |
| EXPERIMENT_LABEL | 空文字列 | 保存する実験条件名（例: compose-medium） |
| REPEATS | 3 | repeat.shの反復回数。1～99 |

レート指定は k6 の [constant-arrival-rate](https://grafana.com/docs/k6/latest/using-k6/scenarios/executors/constant-arrival-rate/) を使います。
応答が遅くなっても目標レートを維持しようとします。VUs不足などで送れなかった分は dropped_iterations に出ます。
dropped_iterations が0でない場合は不合格です。サーバーの遅延と、負荷生成PCのCPU・VUs上限の両方を調べてください。

## 結果と判定

run.sh は res/main/.local/loadtest/ に、実行ごとの JSON を保存します（Git対象外）。
接続先・負荷条件・実行時刻・Gitコミット・作業ツリーの変更有無・k6の集計を含みます。
HTTPレスポンス本文やパスワードは保存しません。

既定の仮の合格基準は次のとおりです。研究上の目標に合わせて変更してください。

- 各種類の成功応答のp95が500ms以下
- HTTP失敗率が1%以下
- HTTP 200と期待する本文（イベント一覧・HTML、または履歴/集計）の一致率が99%以上
- dropped_iterations が0、HTTPリクエスト数が1以上

平均・p95応答時間は各APIのHTTP 200応答について表示します。JSONには従来のp99等も保持します。本文の妥当性は別のcheckなので、HTTP 200で不正な本文の応答も時間の集計には含まれます。

`request_errors` がHTTP失敗または本文検証失敗の割合で、評価用のエラー率です。HTTP失敗率・チェック成功率も併記します。HTTP 429、その他の4xx、5xx、通信失敗、不正な本文を別々に数えます。これにより、認証期限切れ（401）や仕様・設定上のエラー（その他の4xx）、試行制限（429）、サーバーエラー（5xx）を確認できます。429や5xxが過負荷によるものかはログと資源記録で判断してください。リダイレクトは追跡せず、HTTP 200以外を失敗として数えます。
基準違反時の終了コードは k6 の99をそのまま返します。
実測RPSは実行終了時の待ち時間などにより目標値と少し異なることがあります。

ミニPC側でも同じ時間帯の資源使用量とPodの再起動を記録します。productionならnamespaceをpoweridに変更します。

```bash
sudo k3s kubectl top nodes
sudo k3s kubectl top pods -n powerid-local --containers
sudo k3s kubectl get pods -n powerid-local
```

CPUスロットリング・ディスクごとの詳細なI/O・温度は収集しません。資源記録を有効にした場合、CPU・メモリの時系列と負荷生成PCのI/O待ち割合は記録します。
API、DB、ネットワーク経路のどれが原因かは、これらの記録と合わせて調べます。

## 型検査・直接実行

```bash
cd res/main/loadtest
npm ci
npm run typecheck
```

run.sh を使わず k6 run res/main/loadtest/load.ts でも実行できます。
その場合は既定では画面表示のみです。SUMMARY_JSON に既存ディレクトリ内の出力先を指定すれば JSON も保存します。
Windowsで直接実行する場合は、PowerShellの環境変数設定（例: $env:RATE='10'）を使ってください。

## 資源記録の検証

```bash
# 実クラスタなしで、K8s/Composeの取得・設定抽出・秘密情報の除外・中断を検証
python3 res/main/loadtest/tests/test_monitor.py

# Dockerが使える環境で、実コンテナの制限とstatsも検証
# mysql:8.4.13イメージを使用。一時コンテナはネットワーク無効で作成し、終了時に削除
POWERID_MONITOR_DOCKER_TEST=1 python3 res/main/loadtest/tests/test_monitor.py

# ローカルHTTPフィクスチャと実際のk6で履歴シナリオ・エラー分類・反復を検証
python3 res/main/loadtest/tests/test_load.py
# k6をインストールせず、Dockerを使う場合（イメージを事前取得する）
POWERID_K6_IMAGE=grafana/k6:2.4.0 python3 res/main/loadtest/tests/test_load.py
```
