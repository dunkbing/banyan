# Software release process

## Release steps
Merge to main, wait for the tests to pass, deploy to staging, and ask QA to sign off. Production releases happen on Tuesday and Thursday before 15:00.

## Rollback
If errors rise after a release, the on-call engineer rolls back first and looks for the cause afterwards. A rollback needs no approval.

## Hotfix
A hotfix needs one reviewer and the approval of the team lead. Write a short incident note within 24 hours.
