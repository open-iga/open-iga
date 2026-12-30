---
title: Interrupted? It picks up again
scene:
  steps:
    - name: Read people
      detail: Done
      status: done
    - name: Read accounts
      detail: Done
      status: done
    - name: Compare
      detail: Picked up after a restart
      status: active
    - name: Report
      detail: Up next
      status: pending
---
Workflows turn governance into steps, and save each one. If a step fails, you get an error, never a half-true result.
