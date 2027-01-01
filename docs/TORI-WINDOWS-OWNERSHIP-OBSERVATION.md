# Windows installer ownership observation (fixture only)

The Windows native payload verifier and assembly remain disabled. The
existing NSIS blueprint remains intentionally non-compilable pending a
reviewed signed installation broker. This independently owned, read-only
fixture exercises **one** prerequisite for that broker on a native x64 host.
It is not a package verifier, install path resolver, signed install contract,
lease or installer.

The tests create only a new nonce-named directory under the explicit owned
GitHub runner temporary directory, with a new protected owner DACL at object
creation; two ordinary dummy files and their parent directories have
independently known bytes. Test code never discovers LOCALAPPDATA,
APPDATA, a production Tori/Alma root, registry, credentials, update feed
or a real app binary. It opens no unexpected leaf contents.

The synthetic observer holds the fixed local NTFS drive and DOS canonical
ancestor chain; uses descriptor-relative, single-component native opens with
no reparse following and no delete sharing; checks exact normalized handle
paths and the 128-bit file ID with volume identity for every distinct object;
rejects aliases, unexpected members, linked/nonregular objects,
and unreviewed owner/DACL. The generated protected fixture DACL must contain
exactly the three full-access owner, SYSTEM and Administrators entries with
the expected directory/file inheritance flags (no duplicates or additional
entries). Regular-file contents are read only through held handles with
no write/delete sharing, the single unnamed data stream, exact size and
SHA-256. Directory alternate streams are not verified by this fixture. It checks a second directory
inventory and retained identities/metadata before closing the handles.
Reparse, hardlink, foreign ACL, unknown item, case alias and wrong hash are
required to fail; no real installer mutation is attempted.

The descriptor-relative open and protected-ACL patterns adapt the reviewed
server-go/internal/torifts/windows_boundary_windows.go native fixture,
not a generic path fallback. Primary contracts: [NtCreateFile](https://learn.microsoft.com/en-us/windows/win32/api/winternl/nf-winternl-ntcreatefile),
[FileIdInfo](https://learn.microsoft.com/en-us/windows/win32/api/winbase/ns-winbase-file_id_info),
[FileStreamInfo](https://learn.microsoft.com/en-us/windows/win32/api/winbase/ns-winbase-file_stream_info)
and [GetSecurityInfo](https://learn.microsoft.com/en-us/windows/win32/api/aclapi/nf-aclapi-getsecurityinfo).
Unsupported filesystem, native API, privileges or fixture conditions fail
closed instead of broadening ownership checks. Positive observation failures
report only a constant operation-phase label; no paths, raw errors, contents,
ACL details or credentials. Only narrowly bounded
synthetic file sizes/names are admitted, and this is not an observation of
a complete distribution tree or a hostile same-user mutation guarantee.

The owned-repository CI workflow is read-only on Windows Server 2022 and
requires an explicit successful native observation, not a skipped test.
It pins the existing desktop Go toolchain and x/sys module. It never
publishes artifacts or changes permissions/secrets. Linux portable tests or
cross-compilation alone provide no actual Windows proof.

Even a successful actual native observation releases all held descriptors
and conveys **zero** authority to install/update/uninstall. Future release
work must still bind a complete independently verified Tori-only package,
authentic signatures and source/build receipts, resolve approved versioned
known-folder roots in a native signed broker, verify directory stream policy
and complete payload metadata, keep handles through
exclusive create/write/verify/commit, reject pre-existing or conflicting
ownership, and prove uninstall removes only manifest-owned leaves without
touching user data, adjacent installs or Alma. The app/runtime/signing/
installer/release gates remain false.
