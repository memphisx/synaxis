[Manual](../README.md#installation) / Installation

# Accounts and access

Create the owner account, give teammates access or issue a read-only API key.

[First sign-in](#first-sign-in) · [Invite a viewer or reviewer](#invite-a-viewer-or-reviewer) · [Read-only integrations](#read-only-integrations) · [Upgrade from an operator key](#upgrade-from-an-operator-key)

## First sign-in

Open Synaxis and create your operator account with a username and a password of at least 12 characters. **The first successful setup gets control of all clients.** Keep access restricted to the person performing setup until it finishes. Setup creates a single owner. New installations need no operator key. Worker registration uses separate client keys and can be configured later.

Sign in with your username and password on subsequent visits. The browser keeps its session token in memory. Sign out to revoke it. Sessions expire after 12 hours. The standalone server stores the salted password hash in `.operator.json` in its history volume. PostgreSQL replicas share the account and active sign-ins. Keep the account store in backups.

## Invite a viewer or reviewer

Open **Settings → Operator access**. The owner can add up to 32 named accounts and API keys in total.

| Role | Access |
| --- | --- |
| Viewer | All dashboard data, including terminal output, project notes and Git previews |
| Reviewer | Viewer access plus approving or rejecting tasks and declining questions |
| Owner | Full access, including running commands, editing instructions, managing accounts and answering tool permission requests |

Approval can release work to an MCP client. Share access only with people trusted to see the entire workspace.

Removing an account blocks subsequent requests and disconnects active dashboard streams on their next authorization check. Existing local exports and browser data remain. To change a member’s role or password, remove and recreate that member. Finish upgrading every replica before using scoped accounts.

## Read-only integrations

For a reporting integration, choose **Issue a read-only API key**. A history key allows `GET /history`, including session paths, usage and labels. A board key allows `POST /tasks` with `{"Action":"list"}`, including operator notes, task descriptions and results. Neither grants live terminal access. Use the key as a bearer token over HTTPS. Choose 1–90 days and save the key when issued. The server stores a digest only. Remove the entry to revoke access or free a slot after expiry.

## Upgrade from an operator key

Keep the existing `SYNAXIS_ADMIN` or `SYNAXIS_ADMIN_FILE` configuration. Enter the old key once to authorize creating your account. **Use operator key** remains available for legacy access while configured. After verifying password sign-in, remove that setting to disable key access. For PostgreSQL, follow the [cluster key transition](../../deploy/HA.md#dashboard-accounts-and-cluster-key-transition) first. An existing deployment without an account must retain its original admin setting during setup.
