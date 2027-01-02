---
title: No connector yet? Your LLM writes it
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
Personio and AWS IAM are the first connectors, and more are on the way. For other systems, a skill guides your LLM to write one in TypeScript, test it and run it. Each one runs in its own WebAssembly sandbox.
