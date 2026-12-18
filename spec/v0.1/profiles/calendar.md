# Operation profile: calendar

Version 0.1 (draft). Used by the local binding.

## Resource names

`calendar:` followed by a calendar name, for example `calendar:Work`. In a grant, the
profile-specific pattern `calendar:*` covers every calendar (core 4.2).

## Actions

| Action | Args | Effects |
|---|---|---|
| `calendar.read` | `calendar`, `date` | `read` |

0.1 defines reading only. Creating, changing and deleting events will be separate actions.

## Facts

| Fact | Type | Value |
|---|---|---|
| `calendar` | string | The calendar name as the system reports it. |
| `date` | string | `YYYY-MM-DD` in the machine's time zone. |
| `days_from_today` | integer | Calendar days from today's date to `date`, both in the machine's time zone, by the enforcer's clock. Counted on the civil calendar, so a daylight saving change does not alter it. |

"Today only" is `days_from_today eq 0`. "The next seven days" is `days_from_today between [0, 6]`.

## Charges

1 `count`.

## Source

An implementation states where events come from. The reference implementation reads `.ics`
files from a directory the owner names, so it can run on any system and in tests. A native
calendar source is an implementation choice and does not change this profile.
