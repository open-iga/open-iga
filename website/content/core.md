---
title: Skills guide. The CLI does the work.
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
Your LLM follows a skill, and the CLI does each step with fixed commands and JSON output. The same binary is also the server, and its docs work offline. You bring PostgreSQL.
