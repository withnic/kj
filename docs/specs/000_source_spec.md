# **kuji（籤 / kj）詳細仕様書**

本ドキュメントは、AIエージェント（Claude Code / Codex CLI / Antigravity / Gemini CLI 等）が人間との対話なし（非対話）で自律的に実装・テスト・検証を完走できるよう、`reifu 自律開発仕様書テンプレート` に準拠して定義した詳細仕様書である。

# **1\. プロジェクト概要と目的**

# **1.1 目的と背景**

* **プロダクト名**: `kuji`（漢字: **籤** / 短縮エイリアス: `kj`）  
* **概要**: Go 標準ライブラリのみ（外部依存ゼロ）で動作する、AI エージェント連携特化型のプロパティベーステスト（PBT）およびモデルベース状態遷移テストライブラリ。  
* **目的・背景**: 本プロジェクトは、`reifu` ワークフローにおいて `ast-grep` 等の構造ゲートと組み合わせ、**AI レビューを省略してトークン消費を削減する**ための決定論的検証ゲートとして開発される。既存の外部ライブラリ（`pgregory.net/rapid` 等）へのサプライチェーン依存を避け、コード全体を完全に把握でき、かつ失敗時の出力を最初から AI 向けに最小化（最小反例・再現シード・最小手順のみ）できる軽量ライブラリを実現する。

# **1.2 アーキテクチャ・技術スタック**

| レイヤー | 採用技術・ライブラリ | 補足 / 制限事項 |
| :---- | :---- | :---- |
| **言語 / ランタイム** | Go 1.23+ | 標準ライブラリのみ使用（外部依存ゼロ） |
| **パッケージ構成** | 単一パッケージ `kuji`（エイリアス推奨 `kj`） | `kuji.go`, `gen.go`, `statemachine.go`, `regression.go` |
| **乱数生成** | `math/rand/v2`（PCG 等） | 決定論的シード固定・再現性保証 |
| **パッケージ管理** | Go Modules（`go.mod`） | `require` ブロックは空（ゼロ依存）を維持 |
| **リンター / フォーマッタ** | `gofmt`, `go vet` | 静的解析フックで即時検証 |
| **テストフレームワーク** | `go test`（標準 `testing` パッケージ） | `-race -count=1` での検証を標準化 |

# **2\. 全体ワークフロー & 自律実行ルール**

# **2.1 開発フェーズ構成**

* **Phase 1: コアエンジン・ジェネレーター基盤構築**  
  * `go.mod` 初期化（ゼロ依存確認）、`kuji.go`（`Config`、環境変数読み込み、AI 向け出力フォーマッタ）、`gen.go`（決定論的 PRNG、`IntRange` / `String` / `SliceOf` / `Bool` ジェネレーターおよび境界値注入）。  
  * 単発 PBT 実行関数 `kuji.Check` と単純 shrinker（`0` / 空文字 / 長さ半分 / 1 要素削除）の実装。  
* **Phase 2: 状態遷移テスト・リグレッション永続化実装**  
  * `statemachine.go`（`Action[M]` 構造体、`Pre` / `Gen` / `Run`、`CheckInvariant`、コマンド列の Delta Debugging 相当 shrink）の実装。  
  * `regression.go`（`.kuji-regressions.json` のアトミック読み書き、`KUJI_ONLY_REGRESSIONS=1` モード、同一エラー連続検知のサーキットブレーカー）の実装。  
* **Phase 3: 結合テスト・ドキュメント整備・最終検証**  
  * 正常系・異常系（パニック捕捉、shrink 検証、シード再現性、リグレッション再実行、JSON 出力形式）の自己テスト一式を実装。  
  * `README.md` および `AGENTS.md`（正本）の更新と全検証コマンドのパス確認。

# **2.2 AIエージェント自律行動規範（厳守要件）**

* **非対話自律完走の徹底**: 実行中にユーザーへ質問・確認を求めたり、判断を仰ぐための選択肢を提示することを厳禁とする。仕様に明示のない細部は、ゼロ依存・セキュリティ・保守性を最優先した標準的設計を自律的に選択すること。  
* **テスト改ざんの禁止**: コンパイルエラーやテスト失敗を回避するために、既存のテストコードを削除・スキップ・アサーション緩和することを固く禁じる。  
* **作業スコープの遵守**: リポジトリ外のファイル操作、`git push`、許可されていない外部ネットワーク通信を行わないこと。  
* **外部依存追加の禁止**: `go.mod` に外部モジュールを追加してはならない。

# **2.3 エラー処理**

`reifu` のリトライフローに準ずる。テストやビルド、検証フックが失敗した場合、エージェントは直ちに諦めず、以下の 9 回上限の修復ループを適用して自律修正する。

```
[検証失敗] ──> Level 1: 局所デバッグ (試行 1〜3 回)
                  │
                  ├──> 解決しない場合 ──> Level 2: 構造・環境差異修正 (試行 4〜6 回)
                                            │
                                            ├──> 解決しない場合 ──> Level 3: 方針ピボット (試行 7〜9 回)
                                                                      │
                                                                      └──> 9回失敗時 ──> BLOCKED_REPORT.md 生成して停止
```

* **Level 1（試行 1〜3回目）**: 該当関数・型不整合・構文エラーの局所的デバッグと修正。  
* **Level 2（試行 4〜6回目）**: OS 差異（Windows / macOS / Linux パス・改行コード・文字コード）、並列テスト競合、アトミック書き込み等の周辺構造修正。  
* **Level 3（試行 7〜9回目）**: 受け入れ基準を満たすよりシンプルな代替設計・アルゴリズムへのピボット実装。  
* **エスカレーション限界**: 9 回試行しても解決しない場合のみ、根本原因と検証結果を `BLOCKED_REPORT.md` に詳細に記録して処理を安全停止する。

# **2.4 オフライン環境準備・事前ライブラリ取得手順（ユーザー協力事項）**

本プロジェクトは Go 標準ライブラリのみ（外部依存ゼロ）のため、追加の外部パッケージ取得は不要である。Go 1.23+ ツールチェーンがローカルにインストールされていることを確認するだけで、完全オフライン環境下でビルド・テスト・静的解析を完走できる。

# **2.5 仕様書事前検証プロセス（プレチェックフロー）**

本仕様書確定後、自律開発の着手前に以下の事前検証プロセスを適用する。

* **Markdown形式でのダウンロードと取り込み**: 本仕様書を `SPEC.md` として対象リポジトリ直下に配置する。  
* **ローカルAIエージェントによる自動プレチェック**: 実装開始前に本仕様書と実コードベースの整合性チェック（不備・矛盾・制約違反・既存ディレクトリ構成との乖離）を実施する。  
* **不整合検出時のユーザー通知と修正**: 実現不可能性や重大な矛盾が検出された場合は、自動開発を停止して検出結果と推奨修正案をユーザーに通知する。

# **3\. スコープ定義**

# **3.1 MVPスコープ（In-Scope）**

* **単発プロパティベーステスト（`Check`）**:  
  * シード固定可能な決定論的 PRNG を備えた `Gen` をコールバックに渡し、`error` を返すまで指定回数（デフォルト 100 回）実行する。  
  * パニックは内部で `recover` し、失敗（`error`）として扱って shrink へ進む。  
* **基本ジェネレーターと境界値注入（`gen.go`）**:  
  * `IntRange(name string, min, max int) int`（境界値: `min`, `max`, `0`, `min+1`, `max-1` を高確率で注入）  
  * `Bool(name string) bool`  
  * `String(name string, maxLen int) string`（境界値: 空文字 `""`, ASCII, 制御文字 `\x00`, マルチバイト文字を注入）  
  * `SliceOf[T](g *Gen, name string, maxLen int, elem func(*Gen) T) []T`（境界値: 空スライス, 長さ 1, 長さ `maxLen` を注入）  
* **モデルベース状態遷移テスト（`CheckStateMachine`）**:  
  * `Model` 初期化関数、`[]Action[M]`（`Name`, `Pre`, `Gen`, `Run`）、毎ステップ後の `Invariant` チェック関数を受け取る。  
  * コマンド列実行で失敗した場合、手順の半分化および 1 ステップ削除による単純 shrink（Delta Debugging 相当、上限 `maxShrinkSteps`）を実行し、最小再現手順を特定する。  
* **AI 連携出力・環境変数制御**:  
  * `KUJI_SEED=<int64>`: 指定シードでピンポイント再実行  
  * `KUJI_ONLY_REGRESSIONS=1`: `.kuji-regressions.json` に保存された反例のみを再実行  
  * `KUJI_FORMAT=json`: 失敗時に 1 行 JSON 形式で出力（デフォルトは最小テキスト形式）  
  * 成功時は完全サイレント（追加ログ出力なし）。  
  * 失敗時は `seed`, `runs`, `shrink_steps`, `minimal_input` または `minimal_steps`, `error`, `rerun` のみを出力する。  
* **リグレッション永続化とサーキットブレーカー（`regression.go`）**:  
  * 失敗時に `.kuji-regressions.json` へテスト名・`seed`・`error`・連続失敗回数 `count` をアトミック保存する。  
  * 同一 `test` \+ `error` の連続失敗回数が閾値（デフォルト 3 回）に達した場合、`status: "spec_conflict_or_stuck"` を出力して AI へのエスカレーションを示す。  
* **エラーハンドリング**:  
  * 仕様書外の共通エラー処理方針に準拠し、パニック捕捉時はスタックトレースを自リポジトリ内の数行に制限して出力トークン爆発を防ぐ。

# **3.2 スコープ外（Out-of-Scope / Non-Goals）**

* Hypothesis / `rapid` 同等の完全な統合 shrinker（tape ベース shrinker）  
* 他言語向けの CLI プロトコル（NDJSON によるプロセス間通信アダプター）  
* リモートサーバー同期・Web UI・外部認証インフラ  
* `go.mod` へのサードパーティ外部パッケージ追加

# **3.3 データモデル & モジュールインターフェース要件**

```
{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "title": "KujiFailureReport",
  "type": "object",
  "properties": {
    "status": {
      "type": "string",
      "enum": ["fail", "spec_conflict_or_stuck"]
    },
    "test": { "type": "string", "description": "テスト識別名" },
    "seed": { "type": "integer", "description": "再現用PRNGシード" },
    "runs": { "type": "integer", "description": "失敗までの試行回数" },
    "shrink_steps": { "type": "integer", "description": "shrink試行回数" },
    "minimal_input": { "description": "単発PBTの最小反例" },
    "minimal_steps": {
      "type": "array",
      "items": { "type": "string" },
      "description": "状態遷移PBTの最小再現手順"
    },
    "error": { "type": "string", "description": "失敗理由（1行要約）" },
    "rerun": { "type": "string", "description": "ピンポイント再実行コマンド" }
  },
  "required": ["status", "test", "seed", "runs", "shrink_steps", "error", "rerun"]
}
```

## **コア Go インターフェース定義**

* `type Config struct { Iterations int; Seed int64; HasSeed bool; MaxShrinkSteps int; RegressionFile string; Format string }`  
* `type SMConfig struct { Iterations int; MaxSteps int; Seed int64; HasSeed bool; MaxShrinkSteps int; RegressionFile string; Format string }`  
* `type Action[M any] struct { Name string; Pre func(M) bool; Gen func(*Gen) any; Run func(M, any) error }`  
* `func Check(t *testing.T, name string, cfg Config, fn func(*Gen) error)`  
* `func CheckStateMachine[M any](t *testing.T, name string, cfg SMConfig, initModel func() M, actions []Action[M], invariant func(M) error)`

# **4\. 非機能要件・受け入れ基準**

# **4.1 非機能要件（品質・性能・セキュリティ）**

* **応答・パフォーマンス要件**: 100 イテレーションの通常単発テストは 50ms 以内、状態遷移テスト（最大 30 ステップ）は 200ms 以内を目安とする。  
* **セキュリティ・パストラバーサル防止**: リグレッションファイル（`.kuji-regressions.json`）の読み書きは、カレントパッケージ配下であることを検証し、領域外へのアクセスを拒否する。  
* **ファイル操作のアトミック性**: `.kuji-regressions.json` の更新は、一時ファイル作成 ──\> `Sync()` ──\> `os.Rename()` のアトミック処理で行い、途中破損を防ぐ。  
* **文字コード・改行標準**: すべての生成・編集ファイルは **UTF-8（BOMなし） / LF（\\n）** に統一する。

# **4.2 自動検証フック（reifu Verification Hooks）**

```
gofmt -l . 1>&2 && go vet ./... 1>&2 && go test -race -count=1 ./... 1>&2 || exit 2
```

# **4.3 最終完了条件（Exit Criteria）**

* **静的解析・リンター確認**: `gofmt -l .` の出力が空かつ `go vet ./...` がエラー・警告ゼロ（exit code 0）であること。  
* **単体・結合テストの全パス**: `go test -race -count=1 ./...` が全テストパスすること。  
* **ゼロ依存の維持**: `go.mod` に外部モジュール依存が含まれないこと。  
* **ドキュメント・設定整合性**: `AGENTS.md`（正本）およびエージェント別設定が非破壊で更新・同期されていること。  
* **`BLOCKED_REPORT.md` 未生成**: エスカレーション上限に達せず自律的に全タスクを完了していること。

