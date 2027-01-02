# インフラ構成

## 1. 構成

```
ブラウザ → salon-web（Cloud Run） → salon-api（Cloud Run） → Supabase（PostgreSQL 17）
```

| 役割 | サービス | 公開範囲 |
|---|---|---|
| 画面 | Cloud Run `salon-web`（Next.js） | 誰でも開ける |
| API | Cloud Run `salon-api`（Go） | `salon-web`からの呼び出しだけを受け付ける |
| DB | Supabase | Session pooler（5432番）、`sslmode=verify-full`。Data APIは無効 |
| イメージの保管 | Artifact Registry `salon` | 非公開 |
| 秘密情報 | Secret Manager | 3章のとおり |
| テストと公開 | GitHub Actions | `main`へのプッシュ時だけ公開する |

Cloud RunとSupabaseは、どちらも東京に置く。

APIを直接公開しないのは、個人情報を扱うAPIの入口を画面からの中継1つに絞るため。`salon-web`は、Cloud Runが発行するIDトークンを`X-Serverless-Authorization`ヘッダーに付けて呼び出す。`salon-api`の呼び出し権限（`roles/run.invoker`）は、`salon-web`のサービスアカウントだけが持つ。

## 2. 公開の流れ

`.github/workflows/ci.yml`で行う。1〜2はPRでも実行し、3以降は`main`へのプッシュ時だけ実行する。

1. backend：gofmt、go vet、PostgreSQLを使ったテスト
2. frontend：ESLint、ビルド
3. イメージを作り、Artifact Registryへ保存する
4. DBの変更（マイグレーション）を適用する
5. `salon-api`を公開する
6. `salon-web`を公開する
7. 次の3つを確認する
   - ログイン画面が200を返す
   - 画面を経由したAPIが、未ログインで401を返す
   - APIを直接呼ぶと403を返す

途中で失敗したら、それ以降は実行しない。Google Cloudへの認証はWorkload Identity Federationで行い、鍵ファイルは作らない。使えるのは、このリポジトリの`main`だけに限る。

依存パッケージの脆弱性は`.github/workflows/audit.yml`で検査する。公開の条件には含めない。

## 3. 秘密情報

| 名前 | 置き場所 | 読める相手 |
|---|---|---|
| `db-dsn` | Secret Manager | `salon-api`、公開作業用の`github-deployer` |
| `jwt-secret` | Secret Manager | `salon-api` |
| `seed-owner1-password` | Secret Manager | `salon-api`（seedの実行時に使う） |
| `LINE_URL` | GitHubのSecrets | GitHub Actions。公開時に`salon-web`の環境変数へ渡す |

### 環境変数

| 変数 | サービス | 説明 |
|---|---|---|
| `DEMO_MODE` | `salon-api` | `true`なら、管理画面のAPIが返す電話番号とメールアドレスの一部を隠す。`true`と`false`以外では起動しない（設定し忘れて、そのまま表示されるのを防ぐため） |
| `DEMO_MODE` | `salon-web` | `true`なら、デモの案内を出し、検索結果に出さない |

## 4. DB接続数

Session poolerの上限は15本。

| 状態 | 計算 | 本数 |
|---|---|---|
| 通常 | 最大2台 × 3本 | 6 |
| 公開の切り替え中 | 新旧4台 × 3本 | 12 |
| 残り（マイグレーション、seed） | 15 − 12 | 3 |

台数の上限は`ci.yml`の`--max-instances`、1台あたりの本数は`backend/internal/database/database.go`で決める。片方を変えるときは、もう片方も見直す。

## 5. イメージの軽量化

- 多段階ビルドにし、実行用イメージにビルド用の道具を入れない。
- APIは`distroless/static-debian12:nonroot`、画面はNext.jsのstandalone出力を使う。
- どちらも管理者（root）以外の権限で動かす。

## 6. 前の版への戻し方

戻す先のリビジョン名を調べる。

```sh
gcloud run revisions list --service=salon-api --region=asia-northeast1
```

そのリビジョンへ切り替える。

```sh
gcloud run services update-traffic salon-api --region=asia-northeast1 --to-revisions=リビジョン名=100
```

問題を直したら、次の公開の前に、最新版へ向く設定に戻す。戻さないと、公開しても古い版が使われ続ける。

```sh
gcloud run services update-traffic salon-api --region=asia-northeast1 --to-latest
```

画面を戻すときは`salon-api`を`salon-web`に替える。この操作でDBは戻らない。

施術記録の一時保存と毎回の問診がない版へ戻している間は、施術記録の保存、来店完了、来店完了の取り消しをしない。前の版は、これらを消さず、画面にも出さないため、後で古い一時保存が現れることがある。APIか画面を切り替えた後は、開いたままの管理画面をすべて読み込み直す。

DBのマイグレーションを`down`で戻すことはしない。足した列や表に保存した内容が消えるため。

## 7. DBの変更

- `backend/db/migrations/`に置く。APIの起動時には適用しない。
- 列や表の追加など、1つ前のプログラムでも動く形を基本にする。DBの変更が先に適用され、公開の途中は古いプログラムも動いているため。
- 列の削除や名前の変更は、使わなくなった版を公開した後に、別のPRで行う。
- 公開済みのファイルは書き換えず、新しいファイルで直す。

## 8. /healthz

APIの`/healthz`は、手元での動作確認に使う。DBへの接続は確かめない。Cloud Runでは末尾が`z`のパスの一部が予約されているため、外から開く確認には使わない。

APIは起動時にDBへ接続し、失敗したら終了する。DBにつながらない版は起動に失敗し、公開が止まる。
