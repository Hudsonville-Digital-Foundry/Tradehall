# Single sign-on

Staff can sign in through an OpenID Connect provider, such as [Pocket ID](https://pocket-id.org), Google, or Microsoft Entra ID, with a "Sign in with …" button on the login page. Passwords and two-factor keep working beside it, so nobody is locked out if the provider is down.

Single sign-on is for staff only. Client contacts sign in to the portal with their passwords.

## Who can sign in

A provider sign-in only reaches a staff account that already exists here. Nobody gets an account by signing in: add or invite the person under Settings > Users first.

- **First sign-in.** Tradehall matches the provider's email to a staff account and links the two. The provider must not say the email is unverified. A person who hadn't accepted their invitation yet is signed in, and their invitation link stops working.
- **Later sign-ins.** Tradehall finds the person by the provider's own ID for them, not by email, so changing an email on either side can't hand the account to someone else. An account already linked to one provider account can't be reached by another with the same email.
- **Deactivated accounts** stay out, as with a password.

Under Settings > Users, a linked person's page has **Unlink single sign-on**, for someone whose provider account was recreated or linked by mistake. Their next provider sign-in matches them by email again.

## Setting it up with Pocket ID

1. In Pocket ID, open **OIDC Clients** and add a client named Tradehall.
2. Set its callback URL to your Tradehall address followed by `/login/sso/callback`, such as `https://portal.example.com/login/sso/callback`. The Settings > Integrations card shows the exact address once connected.
3. Leave it a confidential client (not public), save, and copy the client ID and secret. Pocket ID shows the secret once.
4. Optionally, under the client's allowed groups, pick the groups that may use Tradehall. Everyone else is refused by Pocket ID before reaching Tradehall.
5. In Tradehall, open **Settings > Integrations > Single sign-on** and enter:
   - **Issuer address**: the address you open Pocket ID at, such as `https://id.example.com`.
   - **Client ID** and **Client secret** from step 3.
   - **Button name**: `Pocket ID`.
6. Connect. Tradehall reads Pocket ID's discovery document and signing keys, and refuses to save if they don't check out.

Other providers work the same way: create an OIDC client (web application) with that callback URL and the `openid`, `email`, and `profile` scopes, then enter the provider's issuer address. For Google it's `https://accounts.google.com`; for Microsoft Entra ID, `https://login.microsoftonline.com/<tenant ID>/v2.0`.

A public client, with no secret, works too: leave the secret empty, and Tradehall relies on PKCE alone. Every sign-in uses PKCE, a state, and a nonce either way.

## Two-factor

By default, someone with Tradehall two-factor on is still asked for their code after signing in through the provider.

Tick **The provider's sign-in counts as two-factor** when the provider already asks for a passkey or second factor, as Pocket ID does. Then a provider sign-in goes straight in, and a role that requires two-factor doesn't send them to set up Tradehall's own. A password sign-in still needs Tradehall's two-factor as before.

## The environment

`SSO_ISSUER`, `SSO_CLIENT_ID`, `SSO_CLIENT_SECRET`, `SSO_LABEL`, and `SSO_TRUSTS_TWO_FACTOR=true` set the provider in the environment instead. They win over the card and lock it, as with other [integrations](integrations.md).

## What's recorded

The [audit log](audit-log.md) records each provider sign-in (`user.sso_signed_in`, noting the first one that linked the account), each refused one with the reason (`user.sso_refused`), and each unlink (`user.sso_unlinked`). Connecting, changing, and disconnecting the provider are recorded like any integration.

For Claude and agents, `users_list` says who is linked (`sso_linked`), and `integrations_list` shows whether single sign-on is connected. Setting it up and unlinking people stay with a person in Settings.
