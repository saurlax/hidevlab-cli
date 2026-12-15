---
name: find-cann-community-task
description: Find and rank live Ascend Task Center bounties, including CANN and related Ascend projects, by submission blockers, upstream progress, deadline, suitability for agent-assisted work, and available compute. Use for task scouting, checking whether a slot is still available, or comparing candidates.
---

# Find Ascend Community Tasks

Start with the [Ascend Task Center](https://www.hiascend.com/activities/task-center). Apply the hard limits first, then rank the remaining tasks by the user's time and available compute. Prefer work with a short local test loop and a clearly scoped device acceptance run. Include adjacent ecosystem projects such as vLLM-Ascend, SGLang, and AscendNPU-IR when they fit the request.

## Screen the task center

1. Collect current listings and filter by enrollment and the actual deadline. Compare timestamps in the site's time zone. Check registration, submission, and merge deadlines separately when the rules specify them. Record the task ID, prize, deadline, registration count, and task page.
2. Read the task brief, acceptance criteria, rules, and activity for promising entries. Record registrations, participants who posted progress, and participants who submitted for acceptance separately. Check published eligibility, slot limits, exclusive claims versus first-to-pass awards, dependency tasks, and any explicit release or reopening.
3. Judge the remaining time against the whole delivery path. Account for environment setup, correctness and performance runs, review, revisions, and merge when required.

## Verify the actual claim and implementation

- Follow the brief to the canonical task pool, issue, and code repository. Check the latest maintainer comments for assignment, release, and reopening. A claim request, an empty assignee field, or an open issue leaves assignment unresolved.
- Check linked and unlinked PRs or MRs. Search the canonical repository by issue number, title, and affected component, including merged changes. Compare the actual scope, last meaningful activity, review state, and merge status. A stalled PR can indicate a possible handover. Require a maintainer's release or confirmation before calling that slot available.
- Use the task center for published enrollment and acceptance records, and upstream evidence for claim and implementation progress. Report inconsistencies explicitly. Zero registered or zero submitted can coexist with an assigned task, an in-review implementation, or a completed merge. Check the sequence of a reopening and any subsequent assignment or merge.

## Evaluate hard limits first

A hard limit removes the task from the actionable shortlist even if compute is available. Cite the evidence and state what event, if any, would reopen the path.

- **Claim or completion**. Exclude a task already assigned to someone else under exclusive rules, a task whose scope has landed, or an award already decided. For open competitions, an active overlapping implementation is a reason to pass on a late entry unless the evidence shows a realistic path to the award. A claim request or stalled PR alone does not establish a closed slot.
- **Deadline or eligibility**. Exclude closed enrollment, unmet participation rules, an unfinished prerequisite that blocks enrollment, or a deadline that leaves too little time for implementation, testing, review, revisions, and any required merge. Use the actual event rules and remaining time.
- **Upstream submission path**. Exclude an inactive or archived GitHub/GitCode project when the required submission or review path is effectively unavailable. Check recent maintainer replies and merged PRs or MRs in the relevant area, and check for a successor repository or official alternate submission route. Slow activity alone merits an uncertainty flag.

## Confirm soft limits and compute

- Start with a local laptop with **32 GB RAM** and a **100 NPU card-hour cap** on HiDevLab. Treat **Ascend 910B, 910C, and 950** as candidate device families. Verify account permission, remaining quota, exact chip, card count, image, and availability as needed. Use the lower of the 100 card-hour cap and the confirmed remaining quota. The repository documents read-only `hidevlab account permission`, `hidevlab account quota`, and `hidevlab catalog` queries for these checks.
- Record the required chip variant, memory, card count, topology, CANN and framework versions, and accuracy and performance checks. Explain which development and tests fit locally and which require a device. Estimate card-hours as cards allocated times hours allocated across setup, validation, and expected reruns. Eight cards for 12 hours consume 96 card-hours before additional runs.
- Mark any candidate that exceeds the default profile or depends on unverified capacity as **needs compute confirmation** and keep it out of the ready-to-start shortlist. State the specific shortfall. Reassess when the user confirms private compute, paid Huawei Cloud capacity, or another suitable resource. Count project CI or maintainer-provided testing only when it covers the actual acceptance requirements.
- Treat Huawei Cloud as an optional source of compute. Check live capacity when it would make a promising task feasible, and confirm that the user accepts the billing mode and budget before counting it toward the shortlist. Use the [Huawei Cloud lookup reference](references/huawei-cloud-availability.md) to check ModelArts and ECS separately.

## Report the decision

Lead with tasks that clear both checks. For each candidate, give the prize, deadline, latest claim and PR evidence, local test path, and acceptance hardware and estimated card-hours. List viable tasks that need additional compute with the specific confirmation required. Include hard exclusions when they explain a likely false lead or identify a reopening worth watching. Link the task page and decisive upstream records, and state the snapshot date and scope. A scouting request authorizes read-only research.

## Public listing and activity reads

For a bulk scan or when the page renders task data client-side, the public site has used GET requests under `https://www.hiascend.com/ascendgateway/ascendservice/developerReward/task/`. Verify these frontend endpoints against the live site when they change.

| Endpoint | Parameters and use |
| --- | --- |
| `getTaskMotivations` | `pageNo`, `pageSize`, `applyFlag=1` for the enrollment filter. Paginate to the reported total and check each `deadlineTime`. |
| `getTaskRewardDetail` | `taskId`. Read the task details and `taskDocumentLink`. The public detail URL is `https://www.hiascend.com/activities/task-center/details/<taskId>`. |
| `getTaskDynamics` | `taskId`, `pageNo`, `pageSize`. Count records with `progressSubmitTimes > 0` and records with a populated `submitTime` separately. Read the review state separately to determine the acceptance outcome. |

Use the Task Center URL as `Referer` for these public reads. Check application-level success, response shape, and pagination. Compare the number of retrieved activity records with the reported total and investigate mismatches with the listing count before using the numbers. Treat failed, missing, or incomplete activity data as unknown. Fall back to the official task page and upstream records when a frontend request stops working.
