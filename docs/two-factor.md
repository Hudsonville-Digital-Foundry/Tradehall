# Two-factor sign-in

Anyone can turn on two-factor sign-in under Settings, Two-factor. It uses an authenticator app, or for client contacts a code sent by text, and gives eight single-use recovery codes.

## Codes by text

Client contacts can pick "Get codes by text" instead of an authenticator app once texting is set up (see [Text messages](text-messages.md)). The setup form fills in the phone from their contact record. Each sign-in texts a 6-digit code that works for 10 minutes and for five tries, and signs in once. "Send a new code" on the sign-in page sends another.

Texted codes are less secure than an app, since a phone number can be moved to another SIM, so staff always use an authenticator app.

- A number that replied STOP, or texting that isn't set up or fails, gets the code by email instead, and the sign-in page says why. Texting START to the business number turns texts back on.
- Codes go out at most once every 30 seconds and six times an hour for each person.
- Codes aren't kept on the Texts page.
- Turning two-factor off forgets the number. To change the number, turn it off and set it up again.

## Requiring it

Under Settings, Roles and permissions, "Require two-factor" makes everyone with that role set it up before they can do anything else. It works on the owner's role too.

## With single sign-on

Staff who sign in through a [single sign-on](single-sign-on.md) provider are still asked for their code, unless the owner marked the provider's sign-in as counting for two-factor.

## Lost phone

Someone with the `users.manage` permission can turn two-factor off for a person who lost their phone and their recovery codes.
