# Scale Sets

Scale sets are an alternative to webhook-driven pools. Instead of relying on webhooks to know when jobs are queued, GARM subscribes to a GitHub message queue and receives runner requests directly from GitHub.

Scale sets were introduced by GitHub to improve the reliability and efficiency of runner scheduling. While webhooks work well most of the time, under heavy load they may not fire, or they may fire while the auto scaler is offline, leading to lost messages. Recovering from missed webhooks requires listing all workflow runs across repos -- infeasible at org or enterprise scale. Scale sets solve this by letting GARM subscribe to a message queue via HTTP long poll, receiving messages for that specific scale set. This reduces API calls, improves message delivery reliability, and allows GitHub to handle scheduling directly.

## Scale sets vs pools

| Feature | Pools | Scale Sets |
| --------- | ------- | ------------ |
| Job delivery | Webhooks (push) | Message queue (long poll) |
| Webhook setup required | Yes | No |
| Scheduling | GARM picks the pool | GitHub picks the scale set |
| Runner groups | Limited ([group not in webhook payload](https://github.com/orgs/community/discussions/158000)) | Full support |
| Missed events | Possible if GARM is down | Queued until GARM reconnects |
| Identifier | Labels (tags) | Scale set name + optional labels |

### When to use scale sets

- You want to eliminate the webhook endpoint from your security surface
- You need reliable runner group support
- You want guaranteed job delivery even during GARM restarts
- You're on GitHub.com or GHES 3.10+

### When to use pools

- You're using Gitea (scale sets are GitHub-only)
- You need simple label-based routing across multiple pools
- Your setup is already working well with webhooks

## Creating a scale set

```bash
garm-cli scaleset add \
  --repo <REPO_ID> \
  --provider-name incus \
  --image ubuntu:22.04 \
  --name my-scale-set \
  --flavor default \
  --enabled \
  --min-idle-runners=0 \
  --max-runners=20 \
  --labels=ubuntu,generic
```

Scale sets require a `--name` that must be unique within a runner group. Since GitHub handles scheduling for scale sets, the name is what workflows use to target a specific scale set (unlike pools where labels are used). You can also assign custom labels with `--labels`:

```bash
--labels=ubuntu,generic,gpu
```

Change the labels later with `garm-cli scaleset update <SCALESET_ID> --labels=ubuntu,gpu`. The list replaces the old one, and an empty value (`--labels=""`) removes all labels. The name of the scale set always stays a label. GitHub sets labels only when a scale set is created, so GARM replaces the scale set on GitHub when its labels or its name change. For that the scale set must be disabled (`garm-cli scaleset update <SCALESET_ID> --enabled=false`) and have no runners.

Scale sets can be attached to `--repo`, `--org`, or `--enterprise`, just like pools.

## Managing scale sets

### List scale sets

```bash
garm-cli scaleset list --repo <REPO_ID>
```

### Show scale set details

```bash
garm-cli scaleset show <SCALESET_ID>
```

### Update a scale set

```bash
garm-cli scaleset update <SCALESET_ID> --max-runners=10
```

To limit what all scale sets on one provider run together, see [Limiting what runs on a provider](providers.md#limiting-what-runs-on-a-provider).

### List runners in a scale set

```bash
garm-cli scaleset runner list <SCALESET_ID>
```

### Runners whose instance is gone

Every 5 minutes GARM compares the runners of a scale set with the instances its provider lists. A runner whose instance was removed outside GARM is removed from GitHub and from GARM, and a new one is made if a job still waits. An instance that GARM does not know is removed from the provider.

### Rotate idle runners

Replace all idle runners with fresh instances:

```bash
garm-cli scaleset runner rotate <SCALESET_ID>
```

### Delete a scale set

```bash
garm-cli scaleset delete <SCALESET_ID>
```

If GitHub can no longer delete it, for example after a repository transfer, `--bypass-github-errors` removes it from GARM only:

```bash
garm-cli scaleset delete --bypass-github-errors <SCALESET_ID>
```

## Targeting a scale set in workflows

Use the scale set name in `runs-on`:

```yaml
jobs:
  build:
    runs-on: my-scale-set
    steps:
      - uses: actions/checkout@v4
      - run: echo "Running on a GARM scale set runner!"
```

## Sharing jobs evenly

Several scale sets of one repository, organization or enterprise can have the same labels, for example one on each of three servers. GitHub does not spread the jobs over them. It fills one scale set, and uses the next only when the first is full.

To share the jobs evenly, set this in the configuration of GARM and restart it:

```toml
[default]
share_jobs_evenly = true
```

The scale sets then take turns. Only the one whose turn it is offers GitHub a free place. Its turn ends when it gets a job, or after 15 seconds without one.

- Scale sets take turns when they belong to the same repository, organization or enterprise and have the same flavor, OS type, OS architecture and runner group.
- A scale set that has reached its maximum, or whose [provider has no room](providers.md#limiting-what-runs-on-a-provider), is passed over. When only one has room, it takes all jobs.
- A job that only one of them can run, for example because it asks for a label that the others do not have, waits for that scale set's turn: 15 seconds for each other scale set at most.
