# Standards Exceptions

An exception is required before violating a normative standard. Security
exceptions require approval from the repository security owner.

File name: `YYYY-MM-DD-short-requirement.md`.

```md
# Exception: requirement

- Profile and requirement:
- Scope:
- Status: proposed | accepted | expired | removed
- Responsible owner:
- Approval authority:
- Approving maintainer:
- Security-owner approval, when required:
- Evidence source:
- Verification status: owner-reviewed | independently-verified | none
- Fail-closed behavior:
- Created: YYYY-MM-DD
- Review by: YYYY-MM-DD
- Expires: YYYY-MM-DD

## Reason and evidence

## User, security, compatibility, and operational risk

## Compensating controls

## Replacement or removal path

## Verification
```

New and renewed records must complete the required fields. Existing historical
records are grandfathered until they are renewed or reviewed. Use `not approved`
or `none` only as defined below.

- Status: `proposed` is an unsigned draft that authorizes nothing; `accepted`
  means approved and within its review and expiry dates; `expired` means a
  review or expiry date has passed and the recorded fail-closed behavior applies;
  `removed` means the exception is retired and no longer applies.
- Scope: list the exact paths, routes, workspaces, data, environments, or
  operations covered, and the boundaries excluded. The exception covers nothing
  outside this list.
- Approval authority: the role or named person empowered to approve this class
  of exception; security exceptions name the repository security owner. Record
  the actual decision, approver, and date under Approving maintainer.
- Approving maintainer: named approver, date, and durable link or quote of the
  approval. A `proposed` draft records `not approved` until approval is granted.
- Security-owner approval, when required: security exceptions must name the
  repository security owner and record their approval date and durable link or
  quote. For non-security exceptions, state that the exception is not a security
  exception.
- Evidence source: durable links or paths for the evidence (issue, pull request,
  test, commit, or command output) with its date. Label owner-reported claims as
  owner-reported.
- Verification status: `owner-reviewed` means the responsible owner reviewed the
  evidence; `independently-verified` means a person other than the owner and
  author reproduced or checked it, named with date in Verification; `none` is
  allowed only for an unsigned `proposed` draft and means no verification was
  performed yet.
- Fail-closed behavior: state what the system or process does when the exception
  is proposed, expired, removed, or its evidence is missing or unmet. Name the
  safe default (for example, disable the affected path or keep conforming
  behavior); a record that is not `accepted` and in date authorizes nothing.
- Review by and Expires: both dates are required. Temporary exceptions must be
  reviewed within 90 days. At Review by the record must be re-reviewed or expire;
  at Expires it is non-conforming and the recorded fail-closed behavior applies.

Permanent architecture changes belong in an accepted decision and the final
architecture documentation.
