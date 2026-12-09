# Hypotheses

HDD: not Hype Driven, but Hypothesis Driven Development.

IGA is a security product, and people only use security products they trust.
Trust is hard to earn for a solo project with no distribution. Getting anyone to adopt it will be very hard.

So before building full write-mode IGA, I want to test a simpler way to earn trust and lower the effort to try it.

## Hypothesis 1

- **Read-only first.** Nobody will give write access to an unknown solo project. If alpha runs in read-only shadow mode, and the WASM host blocks any non-read egress, teams can try it on real systems without risking changes.
- **Useful before writes.** Matching HRIS or CSV identities against real app accounts and permissions should catch orphaned, unowned, or over-privileged accounts, and show what offboarding would revoke. That alone should be useful enough to earn trust.
- **Connectors on demand.** I cannot compete with incumbents on connector count. With the CLI and LLM tooling, developers can write and test connectors for their internal tools quickly, and the egress sandbox limits what that code can call.
- **Easy to start.** A simple local setup, with an LLM guiding configuration, should let someone get real results in minutes.

### What proves this right

I will consider this hypothesis validated if 2 or more external teams (IT, security, or vCISOs):

1. Run read-only shadow mode against real production data.
2. Find orphaned, unowned, or over-privileged accounts they did not know about.
3. Check the dry-run revocation plan, trust it, and ask for write mode.

If people get stuck during setup, do not trust the scanner, or find nothing useful, I will fix that before adding write mode or more connectors.
