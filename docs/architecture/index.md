---
title: Architecture Index
type: index
status: active
tags:
  - architecture
---

# Architecture Index

These notes map the implemented foundation and distinguish it from planned email architecture. Confirmed choices and unresolved recommendations are recorded separately in the decisions category.

- [Connection and mail foundation](provider-connections.md): current neutral base and exact implemented/planned boundary.
- [System overview](system-overview.md)
- [Repository layout](repository-layout.md)
- [Backend structure](backend.md)
- [Frontend structure](frontend.md)
- [Internationalization](internationalization.md): implemented English-default and Brazilian Portuguese support.
- [HTTP API](http-api.md)
- [Data model](data-model.md)
- [Local mail data model](mail-data-model.md): implemented mail tables, constraints, indexes, snapshots, and concurrency rules.
- [PostgreSQL search and optional Meilisearch](email-search.md): implemented projection/indexing, bounded typo correction, frequent-word retrieval, signed pagination, measured synthetic workload, and future optional integration.

Return to [Documentation Home](../index.md).
