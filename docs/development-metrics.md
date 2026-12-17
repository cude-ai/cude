# Development metrics

Open **Projects → Metrics** or switch there from History while a Runner is offline. The Hub computes the report from at most 30 consecutive revisions of one project. The first revision is a baseline. The displayed window uses UTC and excludes time since the last saved revision. Refresh reads only saved records. No calls to development providers are needed.

| Measurement | Definition |
| --- | --- |
| Review wait | Mean time from a newly observed move to review until approval or requested changes. A context reset cancels a pending interval. |
| Time to verified merge | Mean time from the first observed link to the first verified merge. Both events must occur inside the window and at different times. This includes any delay before a verification check. |
| Verified merges | New valid merge evidence, deduplicated by provider repository ID and request number across all scopes, tasks and subsequent checks. A merge observed on first link can count without providing a duration. |
| Failed checks | Distinct failed local syntax or text checks by task and current draft revision. A pending or unavailable check is excluded. |
| Reopened work | A task leaves accepted status, or a review returns to the backlog or receives a change request. Multiple reopenings of the same task are separate events. |
| Runner utilization | Time spent on recorded task runs for the project divided by the observation window, clipped to the window and bounded to one slot. No estimate is made for unrecorded, in-progress or lost work. |

One revision gives no changes to measure. Zero means the window includes at least one transition and no matching events. Durations without complete observations and utilization without valid run timing remain unavailable. The Hub returns a read error for unreadable evidence, nonconsecutive revisions or a reversed clock. The report omits code, identities, prompt text, file paths and request details. Avoid comparing different observation windows as if they covered the same time period.
