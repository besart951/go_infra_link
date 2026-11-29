# Sign-in and project access

The entry URL opens the workspace. A first verified OpenID Connect identity without an invitation receives a personal demo company and project. A verified invitee joins the inviting project. Later sign-ins open the sole company or ask the person to select a company. The issuer and subject identify the account. The verified email binds an invitation at acceptance.

Configure the API with `INFRALINK_PUBLIC_ORIGIN` (the browser origin), `INFRALINK_OIDC_ISSUER`, `INFRALINK_OIDC_CLIENT_ID` and `INFRALINK_OIDC_CLIENT_SECRET`. Register the exact callback `<public origin>/api/auth/callback`. Use HTTPS and proxy `/api` on the browser origin. The local harness also supports literal loopback HTTP origins. Keep client secrets in the deployment's secret store.

The authorization-code flow uses PKCE, a nonce and a one-use state bound to a browser cookie for ten minutes. The API validates the ID token and verified email. Its opaque application session expires after twelve hours and can be revoked by deleting the session record. Logout revokes the current application session. The identity provider controls its own single-sign-on session.

The Go service resolves memberships, selected company and project grants from PostgreSQL. Project owners may invite editors and readers for 48 hours. The invitation is bound to one verified email, company and project. Revocation prevents later acceptance. Reusing an accepted invitation requires the same identity and continuing project access. Project membership changes take effect on subsequent operations. A per-phase grant can narrow the project role to read-only. An explicitly restricted member with no matching grant cannot see the project.

The development command starts a disposable Dex provider alongside PostgreSQL. Sign in as `alice@example.test` using the temporary password file printed at startup. `bob@example.test` is available for a separate browser profile. All test identities and session data live only for the duration of that stack. Set `INFRALINK_OIDC_PORT` if the default local port 5556 is occupied.
