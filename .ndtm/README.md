<!--
SPDX-FileCopyrightText: Copyright (c) 2026, NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: Apache-2.0
-->

# Run PR unit tests with NDTM

This local TestTask runs `go test ./...` on the pull request's head commit.

## Try it locally

[Deploy NDTM to kind](https://ndtm.docs.buildwithfern.com/ndtm/development/devspace). Assign the `local` Agent cluster to your NDTM Team. To use another cluster, assign it to the Team and set `spec.targetClusters.names` in the TestTask to that cluster's name.

Apply the worker resources to the selected Agent's Kubernetes context. On a single-cluster kind deployment, the Operator and Agent use the same context.

```sh
kubectl --context kind-ndtm-dev apply -f .ndtm/worker.yaml
```

[Configure ndtmctl](https://ndtm.docs.buildwithfern.com/ndtm/cli/quickstart) for your Operator URL and Team. Use your Team Member token to create the TestTask and trigger it with the number and full head SHA of a trusted PR.

```sh
ndtmctl testtask create -f .ndtm/fleet-unit-tests.yaml
PR_NUMBER=123
PR_SHA='replace-with-full-PR-head-SHA'
ndtmctl testtask trigger fleet-unit-tests -n fleet-ci \
  -p "pr-number=$PR_NUMBER" -p "commit=$PR_SHA"
```

Use the returned execution ID to find the result and logs in the NDTM Dashboard.

The TestTask verifies that the remote PR head still matches the requested SHA before running Go tests. If the PR has moved, use its latest head SHA for the next run.
