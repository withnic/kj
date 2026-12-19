# ADR-001: Go 標準ライブラリで kj を公開する

Date: 2026-12-19

## Status

Accepted

## Context

Go テストから直接使い、オフラインでも検証したい。外部 PBT ライブラリは依存監査の負担が増える。

## Decision

github.com/withnic/kj のルートを唯一の公開パッケージとし、内部を機能別に分割する。開発には Go の検証を備える go-cli を選ぶ。

## Consequences

利用者は kj.Check と書ける。実行ファイルは提供せず、生成・縮小と依存検査を自前で保守する。
