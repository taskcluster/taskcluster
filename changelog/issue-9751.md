audience: deployers
level: minor
reference: issue 9751
---
Static clients' access tokens can now be rotated without downtime. Entries in the Auth service's `STATIC_CLIENTS` accept an optional `additionalAccessTokens` list of tokens that are valid alongside `accessToken`. See [the static clients documentation](https://docs.taskcluster.net/docs/manual/deploying/static-clients) for the rotation procedure. Complete the upgrade of the Auth service before using this: earlier versions ignore the field.

The Auth service now validates static clients against the tokens in its own `STATIC_CLIENTS` instead of those in the database, so changing a token no longer causes intermittent authentication failures between Auth service pods that have already restarted.
