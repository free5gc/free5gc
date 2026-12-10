# Configuration generator

`config/global-config.yaml` contains shared values followed by the complete
configuration of each NF. `run.sh` invokes the generator before starting any NF.
This is the single maintained input for the default deployment. The 16 default
`config/<nf>cfg.yaml` files (15 NFs and `webuicfg.yaml`) are generated locally, ignored by Git and not tracked.
Run `make generate-config` to build the generator and render them without
starting NFs; the root test entry scripts call this target automatically.
`GLOBAL_CONFIG` selects another input. Both this target and `run.sh` always
run strict application checks.
Omitted global fields preserve the corresponding NF values. An absent NF block
produces no file for that NF. Webconsole reads the generated
`config/webuicfg.yaml`: run `make generate-config` (or `./run.sh`) before
starting it from a clean checkout.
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
| `plmn` | AMF home identities/TAIs; SMF PLMN list; AUSF first PLMN; NRF default PLMN; NSSF entries and TAIs of the old home PLMN; N3IWF/TNGF identity and broadcast PLMNs; BSF registration list |
| `tac` | Existing AMF TAIs and N3IWF/TNGF supported TAs |
| `snssaiList` | Existing AMF, SMF, N3IWF and TNGF slice references; NSSF references to AMF's slices |
| `dnnList` | Existing AMF, SMF and UPF DNN references; PCF registration list |
| `nrf` | SBI clients' and WebUI's NRF URI; NSSF references using the old NRF prefix |
| `sbiScheme` | NFs with SBI; N3IWF/TNGF/UPF have no such field; WebUI `webServer.scheme` is browser-facing and kept |
| `mongodb` | NRF, UDR, PCF, CHF, BSF and WebUI; only fields provided globally |
| `logger` | All NFs; only fields provided globally |
| `timeouts` | SBI NFs; N3IWF/TNGF only support idle timeout; UPF and WebUI are unchanged |

Slice and DNN replacement maps each NF's i-th distinct existing value to the
i-th global value. Their counts must match; this renames existing references,
it does not create a new topology. SMF session and UPF references share the same
mapping. Keep the intended slice/DNN ordering consistent across NF blocks.
Foreign NRFs, roaming PLMNs, addresses, routes and other per-NF settings remain
in their NF blocks. Changing `global.nrf` also requires a matching NRF SBI block;
the generator rejects an inconsistent endpoint rather than changing bind addresses.

NSSF also holds demo slices, foreign TAs and roaming mappings, so it is not
mapped by its own distinct values. The AMF block is the anchor: its home PLMN
and its distinct slices, as written in the input, define what belongs to this
deployment. AMF's i-th slice becomes the i-th global slice in the NSSF home
supported list, `nsiList`, home-PLMN TAs (`taList`, `amfList`, `amfSetList`)
and the serving side of `mappingListFromPlmn`. Other slices are kept. The PLMN
is replaced only where it equals the old home PLMN; roaming partners
(`homePlmnId`, `restrictedSnssaiList`) and other PLMNs are kept.

Mapping can make NSSF entries collide with existing demo slices. Duplicate
entries in a slice list are removed and logged. Two `nsiList` entries for the
same slice stop generation, because NSSF would use only the first one; merge
them in the NSSF block or pick another slice.

The generator reports `[not applied] nssf: ...` when it cannot map safely: the
input has no AMF block, or a requested non-standard slice is missing from the
NSSF home supported list (AMF and NSSF blocks disagree). Without an AMF block
the NSSF home PLMN is its only `supportedPlmnList` entry; with several entries
the PLMN is also reported as not applied.
`./run.sh` and `make generate-config` fail before writing any file when a global
value is reported as not applied.
Roaming partner data (`homeSnssai`, partner PLMNs) stays in the NSSF block and
is maintained there.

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

The Go integration tests feed generated configs into all 15 real NF loaders
and the webconsole loader.
`test-run-sh` exercises startup ordering and failure handling with stub NF binaries;
it does not start a real core network or a UE.
