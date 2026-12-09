<!-- Entry for CHANGELOG.md, section Unreleased. It is folded into CHANGELOG.md when the next release is prepared. -->

### Fixed

- The Linux installer failed on hosts that mount `/tmp` with `noexec` (`sigstore_verification_failed` without detail): it now works below `/opt/myriarch`, never in `TMPDIR` or `/tmp`, and its messages name the exit status and the output of the verifier or the collector ([troubleshooting](docs/operations/troubleshooting.md#installing-a-host-from-the-server)).

### Upgrade notes

- `install-linux.sh` stops with `directory_unsafe` when `/opt/myriarch` or a directory above it belongs to another account than root or can be written by group or others.
