---
title: Built for LLMs, not retrofitted
scene:
  title: Core
  subtitle: open-iga, one binary
  modules:
    - name: CLI
      detail: JSON output
    - name: Skills
      detail: Guides for your LLM
    - name: Docs
      detail: Work offline
    - name: WASM sandbox
      detail: Runs each connector
    - name: Egress
      detail: Only declared requests
    - name: Secrets
      detail: Scoped per connector
    - name: Workflows
      detail: Every step is saved, and continues after a restart
  database:
    name: PostgreSQL
    detail: Your own database
---
Core is one binary with everything in it: a CLI, skills and docs for your LLM, workflows, and a WASM sandbox with egress control. A connector gets only the secrets it declares. You just bring PostgreSQL.
