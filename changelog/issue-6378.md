# (required) the semver level of this change, one of 'patch', 'minor', or 'major'
level: silent
# (required) the audience who this is applicable to, one of 'general', 'admins', 'deployers', 'users', or 'developers' (definied below)
audience: developers
# (optional) a reference to the bug or issue tracking this change ("bug xxxxxxx" or "issue xxx")
reference: issue 6378
---
Generic Worker and d2g now decode `json.RawMessage` union values (mount content, mount entries, and Docker Worker images) with a shared generic decoder (`internal/jsonunion`) instead of probing decoded JSON maps for distinguishing keys. This is an internal refactor with no change to payload handling behaviour.
