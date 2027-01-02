---
title: A failed check never looks clean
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
If a system cannot be read, the run fails and tells you why. You never get an empty list that only looks clean. After an interruption, the run continues from the last saved step.
