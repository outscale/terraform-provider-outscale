---
page_title: "OUTSCALE: outscale_profile_explain"
description: |-
  [Displays the source and value of profile fields.]
---

# outscale_profile_explain Action

For each client (OUTSCALE API, OKS, and OOS), this action lists the fields in the profile along with their sources and values.

Sensitive values are redacted by default. To display them in plain text, set `sanitize = false` in the provider configuration.

## Example Usage

```hcl
action "outscale_profile_explain" "explain" {}
```

The action uses the default configuration of the provider. To select an aliased configuration, set `provider = outscale.<alias>` in the action block.

To display the profile explanation, invoke the action from the Terraform CLI:

```console
$ terraform apply -invoke=action.outscale_profile_explain.explain
```
