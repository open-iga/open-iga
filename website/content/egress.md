---
title: See where a connector can go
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
Each connector lists the hosts, methods and paths it needs. You see the list before you add it, and can use it for your own firewall rules. OpenIGA blocks every other host, method and path, and private addresses.
