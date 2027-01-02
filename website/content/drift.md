---
title: Who left, but still has access?
note: OpenIGA sends nothing to an LLM. If your agent runs the check, it reads the names and emails in the result, so use an LLM your company allows.
scene:
  callout: Bob left. Still open.
  detail: bob@acme.com, iam-user
---
OpenIGA compares the people in HR with the enabled accounts in your apps. It shows accounts whose owner left, and accounts that match nobody in HR. It matches by email, so check each finding before you act.
