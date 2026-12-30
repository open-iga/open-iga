---
title: Let your LLM write and test the connector
scene:
  coreLabel: Core
  sandboxLabel: WASM sandbox
  connectors:
    - name: HR
      label: Personio
    - name: Cloud
      label: AWS IAM
    - name: Yours
      label: Your own tool
---
Your agent writes it in TypeScript and compiles it to WebAssembly. Core has the sandbox: each connector runs in its own, with no direct network access.
