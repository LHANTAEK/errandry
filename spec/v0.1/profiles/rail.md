# Operation profile: rail booking (test profile)

Version 0.1 (draft). Used by the reference booking site. It shows how a real service would write
a profile. It is not a standard for rail tickets.

## Resource names

`rail:tickets`.

## Offers

The site never lets an agent state a price. A search returns **offers**. An offer has an id and
fixed terms and an expiry. Terms never change after the offer is created. An offer belongs to
the account it was shown to. A purchase names an offer id. This
is how "one KTX seat under 50,000 won today" stops being a sentence and becomes a check: the
facts come from the offer the site itself issued.

## Actions

| Action | HTTP | Args | Effects |
|---|---|---|---|
| `rail.search` | `GET /offers?from=&to=&date=` | `from`, `to`, `date` | `read` |
| `rail.purchase` | `POST /purchase` | `offer_id`, `seats` | `spend`, `irreversible` |

## Facts

For `rail.purchase`, from the stored offer and `args.seats`:

| Fact | Type | Value |
|---|---|---|
| `train_type` | string | `KTX`, `SRT`, `ITX` or `MUGUNGHWA` |
| `from`, `to` | string | Station codes |
| `departure_date` | string | `YYYY-MM-DD` in Asia/Seoul |
| `seats` | integer | `args.seats` |
| `total_krw` | integer | Unit price times seats, plus every fee. Tax included. This is the amount charged. |
| `refundable` | string | `yes` or `no` |

For `rail.search`: `from`, `to`, `departure_date`.

`args.seats` MUST be from 1 to 9. A purchase of an offer that is unknown, expired, or was shown
to another account is `no_permission`. The payee is always the service; the agent cannot choose it.

## Charges

`rail.search` charges `count` 1. `rail.purchase` charges `count` 1 and `krw` equal to `total_krw`. A failed purchase returns its
charges. A purchase with an unknown outcome keeps them.

## Rendering

A permission for `rail.purchase` with `train_type in [KTX]`, `seats max 1`, `total_krw max 49999`,
`departure_date eq 2026-12-19` and allowances `count 1` and `krw 49999` (per purchase 49,999) renders as:

> Buy train tickets: KTX only, at most 1 seat, total price at most 49,999 won including fees,
> departing 2026-12-19. At most 1 purchase. At most 49,999 won in total.
