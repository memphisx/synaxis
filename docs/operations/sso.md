[Manual](../README.md#operations) / Operations

# Owner single sign-on

OpenID Connect (OIDC) is optional. It lets one identity sign in as the existing Synaxis owner. First complete local account setup and verify password access. Local password sign-in remains available. This option does not provision accounts or grant access to other users from the same organization.

The dashboard offers this method only on the configured HTTPS origin, with no legacy operator key and no local owner authenticator enrolled. Enabling [owner two-step verification](maintenance.md#owner-two-step-verification) hides the option and blocks OIDC callbacks. Use the system browser on Android.

## Configure the provider

Register a confidential web application with authorization code flow and PKCE. For a dashboard at `https://synaxis.example.org`, register `https://synaxis.example.org/auth/oidc/callback` as the exact redirect URI. The provider must support discovery, HTTPS endpoints, signed ID tokens and the openid scope.

Configure all replicas identically. Preserve the original Host header at the HTTPS ingress. Supply the secret through a mounted file readable by the server user. Do not put it in the repository.

| Variable | Value |
| --- | --- |
| SYNAXIS_OIDC_ORIGIN | Dashboard HTTPS origin without a trailing slash |
| SYNAXIS_OIDC_ISSUER | Exact issuer from the provider, including any tenant path |
| SYNAXIS_OIDC_CLIENT_ID | Registered application ID |
| SYNAXIS_OIDC_CLIENT_SECRET_FILE | Path to the mounted application secret inside the server |
| SYNAXIS_OIDC_SUBJECT | Exact subject claim for the owner in this application |

Obtain the subject from your provider for this specific application. An email address or display name is insufficient. The selected identity receives full owner privileges.

## Verify access

Restart the control plane. In a private browser window, select **Continue with single sign-on**. Confirm you reach the dashboard with the approved account. Check that a second account is refused. If verification fails, sign in with the owner password and check the redirect URI, issuer, subject, audience, clock and TLS trust. The sign-in attempt expires after five minutes.

Removing the configuration prevents new OIDC sign-ins. [Changing the owner password](maintenance.md#change-the-owner-password) revokes existing dashboard sessions.
