# Phase 01 — 骨格と依存方向の検査
* **テスト**: small

## 参照範囲と引き継ぎ

- CORE.md
- docs/design/01_project_overview.md §3、docs/design/03_architecture.md §§1–3、docs/design/04_architecture_rules.md §3 A・§5 A
- docs/specs/001_initial_mvp.md §1
- Phase 0 で合意した kj の公開境界と go-cli の開発設定を確認する。

## 今回の実装（目安 15 分）

1. Go の最新安定版を公式情報で確認し、入力仕様の互換性下限を維持する。github.com/withnic/kj の go.mod、ルートの package kj と内部の最小ビルド対象を作る。CLI は作らない。
2. internal/archtest/arch_test.go で go/parser と go/ast を用い、機能内のファイルごとに依存を分類する。新しい本体ファイルも検査対象に含める。

## テスト

以下のテストを作成する。

- 単体 — 許可する純粋関数と Infra の例。
- 結合 — 実際のソースを走査し対象数が正になること。
- セキュリティ — 別名 import、標準出力、Core の OS 依存、公開層の外部プロセス依存の検出。

CORE.md の Development commands に従い、同一プロセスのメモリ・一時ディレクトリは Small、ローカル別プロセス・Git・サーバー・エミュレータは Medium に分類する。実外部ツール・ネットワーク・実機は Large とし、人が数分以内で手動確認する。実時間を待たず、時計やタイマーは差し替え可能にし、偽時計・モック・短い値を使う。

## 完了条件

- 実装中は変更モジュールの軽量テストだけを実行する。ビルドが通り、不要な成果物を残さず、仕上げに reifu hook verify を 1 回だけ通す。全体検証は最終フェーズの reifu に任せる。
- CORE.md の局所・構造・代替の 3 段階で各最大 3 回、計 9 回まで修復し、同一エラーの早期打ち切りに従う。テストの削除・スキップ・緩和は禁止。解決できなければ BLOCKED_REPORT.md に原因と試行結果を記録して停止する。

## 完了時の出力

変更ファイル一覧、テスト結果、次フェーズへの引き継ぎ（配置と本体ファイルの分類規則）を報告する。
