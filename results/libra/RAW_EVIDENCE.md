# Raw evidence retention

Large generated artifacts remain at their existing project-relative paths under
`results/libra/p05/` and `results/libra/p06/`, including P6's authoritative cohort
`validated-authoritative/`. They are deliberately excluded from the P5/P6 Git
checkpoint. Small final manifests, verification metadata, command inventories and
summary tables are committed, preserving SHA256 identities and exact commands.

Do not move, regenerate over, or delete historical cohorts. The local workspace is
the present retention location; Git alone does not back up the excluded raw files.
For transfer, copy these directories with their relative paths and verify the
committed artifact manifests. A durable external backup has not been created or
claimed. Choose a user-approved artifact store before removing this workspace.
Existing verifier scripts are historical producers and may overwrite their old
outputs; independently check their manifests instead of rerunning them in place.

Phase 7 results are retained separately in `p07/`; no Phase 7 commit is implied.
