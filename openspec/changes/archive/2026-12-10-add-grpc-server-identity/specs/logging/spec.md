## ADDED Requirements

### Requirement: Secret fields are stripped

`logging.Redact(v any) string` SHALL return compact JSON without HTML escaping. A
`proto.Message` goes through `protosanitizer.StripSecrets` (csi-lib-utils). Its `csi_secret`
fields become `***stripped***` and its keys are the proto snake_case names. Any other value is
encoded with `encoding/json`. No secret value may appear anywhere in the result.

#### Scenario: Plain secrets field
- **WHEN** `Redact(&csi.CreateVolumeRequest{Name: "n", Secrets: map[string]string{"k": "s3cr3t"}})` is called
- **THEN** the result contains `"name":"n"` and does not contain `s3cr3t`

### Requirement: Secret-named fields are redacted

After stripping, `Redact` SHALL replace the value of every top-level key that contains `secret`
(case-sensitive) with the string `redacted`. Ported from `bin/democratic-csi`
`requestHandlerProxy` (`key.includes("secret")`).

#### Scenario: Node stage secrets
- **WHEN** `Redact(&csi.NodeStageVolumeRequest{VolumeId: "v1", Secrets: map[string]string{"password": "hunter2"}})` is called
- **THEN** the result contains `"volume_id":"v1"` and `"secrets":"redacted"`, and does not contain `hunter2`

#### Scenario: Custom field containing secret
- **WHEN** `Redact(map[string]any{"custom_secret_field": "x-token-9", "name": "n"})` is called
- **THEN** the result is `{"custom_secret_field":"redacted","name":"n"}`
