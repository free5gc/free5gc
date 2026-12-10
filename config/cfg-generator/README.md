# Configuration generator

`config/global-config.yaml` contains shared values followed by the complete
configuration of each NF. `run.sh` invokes the generator before starting any NF.
This is the single maintained input for the default deployment. The 15 default
`config/<nf>cfg.yaml` files are generated locally, ignored by Git and not tracked.
Run `make generate-config` to build the generator and render them without
starting NFs; the root test entry scripts call this target automatically.
`GLOBAL_CONFIG` selects another input; `GLOBAL_CONFIG_STRICT=1` enables strict
application checks for both this target and `run.sh`.
Omitted global fields preserve the corresponding NF values. An absent NF block
produces no file for that NF. Webconsole still reads `config/webuicfg.yaml`.
The `.test.yaml`, multi-AMF and multi-UPF files are scenario-specific test
fixtures, not additional default-deployment inputs users must maintain.

## Companion NF branches

The submodule commits intentionally use these unmerged PR branches:

| NF | PR | Generator integration |
|---|---|---|
| NRF | [#114](https://github.com/free5gc/nrf/pull/114) | `configuration.mongodb.name/url` |
| N3IWF | [#76](https://github.com/free5gc/n3iwf/pull/76) | `plmnId` |
| TNGF | [#51](https://github.com/free5gc/tngf/pull/51) | `plmnId`, `mcc/mnc`, `sst/sd`; SST is still a hex string |
| PCF | [#107](https://github.com/free5gc/pcf/pull/107) | global DNNs become `configuration.dnnList` |
| BSF | [#16](https://github.com/free5gc/bsf/pull/16) | global PLMN becomes `configuration.plmnList` |

The NF source changes live in their own PRs. This repository pins their commits
and supplies matching generator code and sample YAML; it does not require those
PRs to be merged for development or tests. Build the matching NF binaries before
deploying generated configs. Update the pins to the final commits after merge.
PCF/BSF registration fields advertise capabilities; subscriber provisioning and
SMF/UPF topology remain separate configuration.

## Shared values and limits

| Global field | Applied to |
|---|---|
| `plmn` | AMF home identities/TAIs; SMF PLMN list; AUSF first PLMN; NRF default PLMN; NSSF home PLMN lists; N3IWF/TNGF identity and broadcast PLMNs; BSF registration list |
| `tac` | Existing AMF TAIs and N3IWF/TNGF supported TAs |
| `snssaiList` | Existing AMF, SMF, N3IWF and TNGF slice references |
| `dnnList` | Existing AMF, SMF and UPF DNN references; PCF registration list |
| `nrf` | SBI clients' NRF URI and NSSF references using the old NRF prefix |
| `sbiScheme` | NFs with SBI; N3IWF/TNGF/UPF have no such field |
| `mongodb` | NRF, UDR, PCF, CHF and BSF; only fields provided globally |
| `logger` | All NFs; only fields provided globally |
| `timeouts` | SBI NFs; N3IWF/TNGF only support idle timeout; UPF is unchanged |

Slice and DNN replacement maps each NF's i-th distinct existing value to the
i-th global value. Their counts must match; this renames existing references,
it does not create a new topology. SMF session and UPF references share the same
mapping. Keep the intended slice/DNN ordering consistent across NF blocks.
Foreign NRFs, roaming PLMNs, addresses, routes and other per-NF settings remain
in their NF blocks. Changing `global.nrf` also requires a matching NRF SBI block;
the generator rejects an inconsistent endpoint rather than changing bind addresses.

NSSF has richer slice and roaming mappings. The generator keeps those references
as written in the NSSF block. If a requested global slice is absent from a NSSF
supported-PLMN list, it reports `[not applied] nssf: snssaiList`.
Update the NSSF block's supported slices and its NSI/TA/roaming mappings together.
`GLOBAL_CONFIG_STRICT=1 ./run.sh` fails before writing any file when a global
value is reported as not applied. Without strict mode the reason is printed and
the unchanged NSSF configuration is published with the other NF configs.
This check does not prove that the operator's NSI/TA/roaming mappings are correct.

## YAML and output

`internal/yamlutil` owns file reads, strict envelope decoding, lenient NF decoding,
encoding and cloning for validation. It uses the existing yaml.v2 dependency.
Typed NF models preserve leading-zero identifiers such as `001`, `01`, `010203`.
NF validation runs on a copy so generated files do not freeze runtime instance IDs.
Serialization excludes the embedded mutex; publication validates all files before
writing, stages output, and backs up existing hand-written files.

## Validation

Run on Linux from `config/cfg-generator` after checking out the NF submodules:

```sh
go test ./...
go build ./...
make test-run-sh
```

The Go integration tests feed generated configs into all 15 real NF loaders.
`test-run-sh` exercises startup ordering and failure handling with stub NF binaries;
it does not start a real core network or a UE.
