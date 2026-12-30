---
title: Only declared requests get out
scene:
  destination: hr.example.com
  gateLabel: Egress
  wallLabel: Not declared
  connector:
    name: HR connector
    declared: 'Declared: GET /people'
  allowed: GET /people
  blocked:
    - DELETE /people
    - POST evil.example
---
A connector lists the addresses it needs, and you see them first. The core blocks everything else, even when an LLM wrote the code.
