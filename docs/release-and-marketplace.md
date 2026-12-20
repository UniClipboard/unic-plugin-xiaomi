# Packaging

Run `sh scripts/verify.sh` before packaging. Run `make package` to build
the six desktop archives and print the corresponding manifest entries.
Keep the binary at the archive root and include both license notices.
Review the release revision, version, checksums and platform results before
publishing. A passing simulator run leaves live interoperability unverified.
